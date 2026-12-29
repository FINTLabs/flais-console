// Package entra reads direct Graph group memberships and developer profiles.
package entra

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/policy"
	"github.com/FINTLabs/flais-console/internal/usersync/usersyncer"
	"github.com/google/uuid"
	"golang.org/x/sync/errgroup"
)

const graph = "https://graph.microsoft.com"

var invalid = errors.New("invalid Graph response")

type Client struct {
	credential                 azcore.TokenCredential
	http                       *http.Client
	developers, administrators uuid.UUID
}

func New(credential azcore.TokenCredential, developers, administrators uuid.UUID) *Client {
	return &Client{credential: credential, developers: developers, administrators: administrators, http: &http.Client{
		Timeout:       15 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

func UUID(raw string) (uuid.UUID, error) {
	id, err := uuid.Parse(raw)
	if len(raw) != 36 || err != nil || id == uuid.Nil {
		return uuid.Nil, errors.New("expected nonzero UUID")
	}
	return id, nil
}

func (c *Client) Fetch(ctx context.Context) (usersyncer.Snapshot, error) {
	var empty usersyncer.Snapshot
	developers, err := c.members(ctx, c.developers)
	if err != nil {
		return empty, err
	}
	admins, err := c.members(ctx, c.administrators)
	if err != nil {
		return empty, err
	}
	profiles := make(map[uuid.UUID]usersyncer.Profile, len(developers))
	var mu sync.Mutex
	group, ctx := errgroup.WithContext(ctx)
	group.SetLimit(8)
	for id := range developers {
		if ctx.Err() != nil {
			break
		}
		group.Go(func() error {
			var user struct {
				ID                string
				DisplayName, Mail *string
				AccountEnabled    *bool
			}
			if err := c.get(ctx, graph+"/v1.0/users/"+id.String()+"?$select=id,displayName,mail,accountEnabled", &user); err != nil {
				return err
			}
			actual, err := UUID(user.ID)
			if err != nil || actual != id || user.AccountEnabled == nil {
				return invalid
			}
			mu.Lock()
			profiles[id] = usersyncer.Profile{Name: user.DisplayName, Email: user.Mail, Enabled: *user.AccountEnabled}
			mu.Unlock()
			return nil
		})
	}
	if err := group.Wait(); err != nil {
		return empty, err
	}
	if len(profiles) != len(developers) {
		return empty, invalid
	}
	return usersyncer.Snapshot{Developers: profiles, Administrators: admins}, nil
}

func (c *Client) members(ctx context.Context, group uuid.UUID) (map[uuid.UUID]bool, error) {
	next := graph + "/v1.0/groups/" + group.String() + "/members?$select=id"
	seen := map[string]bool{}
	ids := map[uuid.UUID]bool{}
	for {
		if seen[next] {
			return nil, invalid
		}
		seen[next] = true
		var page struct {
			Value []struct {
				ID   string
				Type string `json:"@odata.type"`
			}
			Next json.RawMessage `json:"@odata.nextLink"`
		}
		if err := c.get(ctx, next, &page); err != nil {
			return nil, err
		}
		if page.Value == nil {
			return nil, invalid
		}
		for _, item := range page.Value {
			id, err := UUID(item.ID)
			if err != nil {
				return nil, invalid
			}
			switch item.Type {
			case "#microsoft.graph.user":
				ids[id] = true
			case "#microsoft.graph.group", "#microsoft.graph.device", "#microsoft.graph.servicePrincipal", "#microsoft.graph.orgContact":
			default:
				return nil, invalid
			}
		}
		if page.Next == nil {
			return ids, nil
		}
		if json.Unmarshal(page.Next, &next) != nil || next == "" {
			return nil, invalid
		}
	}
}

func (c *Client) get(ctx context.Context, link string, out any) error {
	u, err := url.Parse(link)
	if err != nil || u.Scheme != "https" || u.Host != "graph.microsoft.com" || u.User != nil || u.Fragment != "" {
		return invalid
	}
	for attempt := 0; attempt < 4; attempt++ {
		delay, retry, err := c.request(ctx, link, out)
		if !retry || attempt == 3 {
			return err
		}
		delay = max(delay, 250*time.Millisecond<<attempt)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(delay):
		}
	}
	return invalid
}

func (c *Client) request(ctx context.Context, link string, out any) (time.Duration, bool, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	token, err := c.credential.GetToken(ctx, policy.TokenRequestOptions{Scopes: []string{graph + "/.default"}})
	if err != nil {
		return 0, true, errors.New("workload identity unavailable")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
	if err != nil {
		return 0, false, invalid
	}
	req.Header.Set("Authorization", "Bearer "+token.Token)
	res, err := c.http.Do(req)
	if err != nil {
		return 0, true, errors.New("Graph unavailable")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		retry := res.StatusCode == 429 || res.StatusCode == 408 || res.StatusCode >= 500
		after := res.Header.Get("Retry-After")
		var delay time.Duration
		if seconds, err := strconv.ParseUint(after, 10, 32); err == nil {
			delay = time.Duration(seconds) * time.Second
		} else if date, err := http.ParseTime(after); err == nil {
			delay = time.Until(date)
		}
		return delay, retry, errors.New("Graph request failed")
	}
	const limit = 8 << 20
	body, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil {
		return 0, true, errors.New("Graph read failed")
	}
	if len(body) > limit || json.Unmarshal(body, out) != nil {
		return 0, false, invalid
	}
	return 0, false, nil
}
