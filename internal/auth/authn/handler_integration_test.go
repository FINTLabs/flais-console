//go:build integration

package authn

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/FINTLabs/flais-console/internal/database"
	"github.com/FINTLabs/flais-console/internal/session"
	"github.com/FINTLabs/flais-console/internal/user"
	"github.com/go-jose/go-jose/v4"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// fakeIssuer serves discovery, keys and a token endpoint that signs an ID
// token for whatever email is stored in the authorization code.
func fakeIssuer(t *testing.T) string {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	var issuer string
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"issuer":                                issuer,
			"authorization_endpoint":                issuer + "/authorize",
			"token_endpoint":                        issuer + "/token",
			"jwks_uri":                              issuer + "/keys",
			"id_token_signing_alg_values_supported": []string{"RS256"},
		})
	})
	mux.HandleFunc("/keys", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: &key.PublicKey, Use: "sig", Algorithm: "RS256"}}})
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		now := time.Now()
		token, err := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{
			"iss": issuer, "aud": "console", "sub": "subject", "email": r.PostFormValue("code"),
			"iat": now.Unix(), "exp": now.Add(time.Hour).Unix(),
		}).SignedString(key)
		if err != nil {
			t.Error(err)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"access_token": "discard", "id_token": token, "token_type": "Bearer"})
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	issuer = server.URL
	return issuer
}

func TestCallback(t *testing.T) {
	cfg, err := database.ParseConfig(os.Getenv("CONSOLE_TEST_URL"))
	if err != nil {
		t.Fatal("use mise run test-integration")
	}
	pool, err := pgxpool.NewWithConfig(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	ctx := session.NewLoaderContext(t.Context(), pool)
	ctx = user.NewLoaderContext(ctx, pool)

	oidc, err := NewOIDC(t.Context(), fakeIssuer(t), "console", "secret", "https://console.example.org/oauth2/callback", nil)
	if err != nil {
		t.Fatal(err)
	}
	h := New(oidc, slog.New(slog.NewTextHandler(io.Discard, nil)))

	email := "Callback-" + uuid.NewString() + "@example.org"
	var userID uuid.UUID
	stmt := "INSERT INTO public.users (tenant_id, object_id, email) VALUES ($1, $2, $3) RETURNING id"
	if err := pool.QueryRow(ctx, stmt, uuid.New(), uuid.New(), email).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	duplicate := "duplicate-" + uuid.NewString() + "@example.org"
	for range 2 {
		if _, err := pool.Exec(ctx, "INSERT INTO public.users (tenant_id, object_id, email) VALUES ($1, $2, $3)", uuid.New(), uuid.New(), duplicate); err != nil {
			t.Fatal(err)
		}
	}

	callback := func(code, state, cookieState, redirect string) *httptest.ResponseRecorder {
		q := url.Values{"code": {code}, "state": {state}}
		r := httptest.NewRequest(http.MethodGet, "/oauth2/callback?"+q.Encode(), nil).WithContext(ctx)
		if cookieState != "" {
			r.AddCookie(&http.Cookie{Name: OAuthStateCookie, Value: cookieState})
		}
		if redirect != "" {
			r.AddCookie(&http.Cookie{Name: RedirectURICookie, Value: url.QueryEscape(redirect)})
		}
		w := httptest.NewRecorder()
		h.Callback(w, r)
		return w
	}
	sessionCookie := func(w *httptest.ResponseRecorder) *http.Cookie {
		for _, c := range w.Result().Cookies() {
			if c.Name == SessionCookieName {
				return c
			}
		}
		return nil
	}

	for _, tc := range []struct {
		name, code, state, cookieState, redirect, location string
	}{
		{"missing state cookie", strings.ToUpper(email), "s", "", "", "/?error=invalid-state"},
		{"state mismatch", strings.ToUpper(email), "s", "other", "", "/?error=invalid-state"},
		{"unknown user", "unknown@example.org", "s", "s", "", "/?error=unknown-user"},
		{"ambiguous email", duplicate, "s", "s", "", "/?error=unknown-user"},
		{"open redirect ignored", strings.ToUpper(email), "s", "s", "//evil.example.org", "/"},
		{"signed in", strings.ToUpper(email), "s", "s", "/teams", "/teams"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := callback(tc.code, tc.state, tc.cookieState, tc.redirect)
			if w.Code != http.StatusFound || w.Header().Get("Location") != tc.location {
				t.Fatalf("status %d location %q", w.Code, w.Header().Get("Location"))
			}
			c := sessionCookie(w)
			if strings.HasPrefix(tc.location, "/?error") {
				if c != nil {
					t.Fatal("session cookie set on failure")
				}
				return
			}
			if c == nil || !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode {
				t.Fatalf("session cookie %#v", c)
			}
			s, err := session.Get(ctx, uuid.MustParse(c.Value))
			if err != nil || s.UserID != userID {
				t.Fatal("session not stored for user", err)
			}
		})
	}

	t.Run("logout deletes session", func(t *testing.T) {
		s, err := session.Create(ctx, userID)
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest(http.MethodGet, "/oauth2/logout", nil).WithContext(ctx)
		r.AddCookie(&http.Cookie{Name: SessionCookieName, Value: s.ID.String()})
		w := httptest.NewRecorder()
		h.Logout(w, r)
		if w.Code != http.StatusFound {
			t.Fatalf("status %d", w.Code)
		}
		if _, err := session.Get(ctx, s.ID); err == nil {
			t.Fatal("session remains after logout")
		}
	})
}
