package entra

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/policy"
)

const (
	dev    = "00000000-0000-0000-0000-000000000001"
	admin  = "00000000-0000-0000-0000-000000000002"
	guest  = "00000000-0000-0000-0000-000000000003"
	member = `{"@odata.type":"#microsoft.graph.user","id":"` + guest + `"}`
	page   = `{"value":[` + member + `]}`
	more   = `{"value":[` + member + `],"@odata.nextLink":"https://graph.microsoft.com/next?skip=abc%2B"}`
)

type credential struct{ t *testing.T }

func (c credential) GetToken(_ context.Context, o policy.TokenRequestOptions) (azcore.AccessToken, error) {
	if len(o.Scopes) != 1 || o.Scopes[0] != graph+"/.default" {
		c.t.Error("unexpected scopes")
	}
	return azcore.AccessToken{Token: "test"}, nil
}

type localTransport struct{ server *httptest.Server }

func (l localTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Host != "graph.microsoft.com" || r.URL.Scheme != "https" {
		panic("unsafe request")
	}
	req := r.Clone(r.Context())
	req.URL.Host = l.server.Listener.Addr().String()
	req.URL.Scheme = "http"
	return http.DefaultTransport.RoundTrip(req)
}

func fake(t *testing.T, h http.HandlerFunc) *Client {
	server := httptest.NewServer(h)
	t.Cleanup(server.Close)
	d, _ := UUID(dev)
	a, _ := UUID(admin)
	c := New(credential{t}, d, a)
	c.http.Transport = localTransport{server}
	return c
}

func TestDirectMembership(t *testing.T) {
	var reads atomic.Int32
	c := fake(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test" {
			t.Error("missing token")
		}
		switch r.RequestURI {
		case "/v1.0/groups/" + dev + "/members?$select=id":
			fmt.Fprint(w, more)
		case "/next?skip=abc%2B":
			fmt.Fprint(w, `{"value":[`+member+`,{"@odata.type":"#microsoft.graph.group","id":"`+admin+`"},{"@odata.type":"#microsoft.graph.device","id":"`+dev+`"},{"@odata.type":"#microsoft.graph.servicePrincipal","id":"`+dev+`"}]}`)
		case "/v1.0/groups/" + admin + "/members?$select=id":
			fmt.Fprint(w, page)
		case "/v1.0/users/" + guest + "?$select=id,displayName,mail,accountEnabled":
			reads.Add(1)
			fmt.Fprint(w, `{"id":"`+guest+`","mail":null,"accountEnabled":true,"userType":"Guest"}`)
		default:
			t.Error("unexpected request")
			w.WriteHeader(404)
		}
	})
	s, err := c.Fetch(t.Context())
	id, _ := UUID(guest)
	if err != nil || len(s.Developers) != 1 || reads.Load() != 1 || !s.Administrators[id] || !s.Developers[id].Enabled || s.Developers[id].Email != nil {
		t.Fatal("incorrect snapshot", err)
	}
}

func TestRejectPartial(t *testing.T) {
	for _, tc := range []struct {
		name, first, profile string
		status               int
	}{
		{"missing", "{}", "", 200}, {"null", `{"value":null}`, "", 200}, {"broken", page + "!", "", 200},
		{"missing type", `{"value":[{"id":"` + guest + `"}]}`, "", 200},
		{"bad link", `{"value":[],"@odata.nextLink":"https://foreign.test/"}`, "", 200},
		{"http", `{"value":[],"@odata.nextLink":"http://graph.microsoft.com/"}`, "", 200},
		{"cycle", more, "", 200}, {"second page", more, "", 403},
		{"forbidden", "", "", 403}, {"missing group", "", "", 404}, {"redirect", "", "", 302},
		{"missing status", page, `{"id":"` + guest + `"}`, 200}, {"null status", page, `{"id":"` + guest + `","accountEnabled":null}`, 200},
		{"wrong id", page, `{"id":"` + admin + `","accountEnabled":true}`, 200},
		{"missing user", page, "", 404},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := fake(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/v1.0/users/"+guest {
					if tc.profile == "" {
						w.WriteHeader(404)
					} else {
						fmt.Fprint(w, tc.profile)
					}
					return
				}
				if tc.status != 200 && (tc.first == "" || r.URL.Path == "/next") {
					w.Header().Set("Location", "https://foreign.test")
					w.WriteHeader(tc.status)
					return
				}
				fmt.Fprint(w, tc.first)
			})
			ctx, cancel := context.WithTimeout(t.Context(), time.Second)
			defer cancel()
			s, err := c.Fetch(ctx)
			if err == nil || s.Developers != nil || ctx.Err() != nil {
				t.Fatal("expected rejection")
			}
		})
	}
}

func TestRetry(t *testing.T) {
	for _, mode := range []string{"throttled", "exhausted", "cancel"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			var calls atomic.Int32
			c := fake(t, func(w http.ResponseWriter, r *http.Request) {
				n := calls.Add(1)
				if mode == "exhausted" {
					w.WriteHeader(503)
					return
				}
				if mode == "cancel" {
					cancel()
				}
				if n == 1 {
					w.Header().Set("Retry-After", "1")
					w.WriteHeader(429)
					return
				}
				fmt.Fprint(w, `{"value":[]}`)
			})
			start := time.Now()
			_, err := c.Fetch(ctx)
			switch mode {
			case "throttled":
				if err != nil || calls.Load() != 3 || time.Since(start) < time.Second {
					t.Fatal("ignored Retry-After")
				}
			case "exhausted":
				if err == nil || calls.Load() != 4 {
					t.Fatal("retry budget")
				}
			case "cancel":
				if err == nil || calls.Load() != 1 {
					t.Fatal("ignored cancellation")
				}
			}
		})
	}
}
