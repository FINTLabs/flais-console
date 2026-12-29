package httpserver

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/FINTLabs/flais-console/internal/auth/authz"
	"github.com/FINTLabs/flais-console/internal/user"
	"github.com/google/uuid"
)

type decisions map[authz.Action]error

func (d decisions) Check(ctx context.Context, action authz.Action, _ authz.Resource) error {
	if authz.ActorFromContext(ctx) == nil {
		return authz.ErrNotAuthenticated
	}
	return d[action]
}

func TestMe(t *testing.T) {
	name := "Directory"
	u := &user.User{ID: uuid.New(), Name: &name}
	for _, tc := range []struct {
		name   string
		actor  bool
		policy decisions
		status int
		admin  bool
	}{
		{"no actor", false, decisions{}, 401, false},
		{"denied", true, decisions{authz.ConsoleAccess: authz.ErrDenied}, 403, false},
		{"evaluation error", true, decisions{authz.ConsoleAccess: authz.ErrEvaluation}, 500, false},
		{"admin evaluation error", true, decisions{authz.PlatformAdmin: authz.ErrEvaluation}, 500, false},
		{"developer", true, decisions{authz.PlatformAdmin: authz.ErrDenied}, 200, false},
		{"admin", true, decisions{}, 200, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", "/api/me", nil)
			if tc.actor {
				r = r.WithContext(authz.ContextWithAuthenticatedActor(r.Context(), u, authz.AuthSessionCookie))
			}
			w := httptest.NewRecorder()
			NewConsoleHandler(tc.policy).ServeHTTP(w, r)
			if w.Code != tc.status {
				t.Fatalf("status %d", w.Code)
			}
			if tc.status != 200 {
				return
			}
			var got struct {
				ID    uuid.UUID `json:"id"`
				Name  *string   `json:"displayName"`
				Email *string   `json:"email"`
				Admin bool      `json:"isAdmin"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || got.ID != u.ID || *got.Name != name || got.Email != nil || got.Admin != tc.admin {
				t.Fatalf("unexpected profile %s", w.Body.String())
			}
		})
	}
}
