//go:build integration

package middleware_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/FINTLabs/flais-console/internal/auth/authn"
	"github.com/FINTLabs/flais-console/internal/auth/authz"
	"github.com/FINTLabs/flais-console/internal/auth/middleware"
	"github.com/FINTLabs/flais-console/internal/database"
	"github.com/FINTLabs/flais-console/internal/session"
	"github.com/FINTLabs/flais-console/internal/user"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type recordingHandler struct {
	authn.Handler
	extended []*session.Session
}

func (h *recordingHandler) SetSessionCookie(_ http.ResponseWriter, s *session.Session) {
	h.extended = append(h.extended, s)
}

func TestOauth2Authentication(t *testing.T) {
	cfg, err := database.ParseConfig(os.Getenv("CONSOLE_TEST_URL"))
	if err != nil {
		t.Fatal("use mise run test-integration")
	}

	setup := func(t *testing.T) (context.Context, *pgxpool.Pool) {
		pool, err := pgxpool.NewWithConfig(t.Context(), cfg)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(pool.Close)
		ctx := session.NewLoaderContext(t.Context(), pool)
		ctx = user.NewLoaderContext(ctx, pool)
		return ctx, pool
	}

	insertUser := func(t *testing.T, ctx context.Context, pool *pgxpool.Pool) uuid.UUID {
		var id uuid.UUID
		stmt := "INSERT INTO public.users (tenant_id, object_id, display_name, email) VALUES ($1, $2, 'User 1', 'user1@example.com') RETURNING id"
		if err := pool.QueryRow(ctx, stmt, uuid.New(), uuid.New()).Scan(&id); err != nil {
			t.Fatalf("failed to insert user: %v", err)
		}
		return id
	}

	noActor := func(t *testing.T) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if actor := authz.ActorFromContext(r.Context()); actor != nil {
				t.Errorf("unexpected actor: %v", actor)
			}
		})
	}

	serve := func(ctx context.Context, h authn.Handler, next http.Handler, cookie string) {
		req := httptest.NewRequest(http.MethodGet, "/api/me", nil).WithContext(ctx)
		if cookie != "" {
			req.AddCookie(&http.Cookie{Name: authn.SessionCookieName, Value: cookie})
		}
		middleware.Oauth2Authentication(h)(next).ServeHTTP(httptest.NewRecorder(), req)
	}

	t.Run("No cookie in request", func(t *testing.T) {
		ctx, _ := setup(t)
		serve(ctx, &recordingHandler{}, noActor(t), "")
	})

	t.Run("Invalid cookie value", func(t *testing.T) {
		ctx, _ := setup(t)
		serve(ctx, &recordingHandler{}, noActor(t), "unknown-session-key")
	})

	t.Run("Valid cookie, no session in store", func(t *testing.T) {
		ctx, _ := setup(t)
		serve(ctx, &recordingHandler{}, noActor(t), uuid.NewString())
	})

	t.Run("Valid cookie with matching session", func(t *testing.T) {
		ctx, pool := setup(t)
		userID := insertUser(t, ctx, pool)

		sessionID := uuid.New()
		expires := time.Now().Add(10 * time.Minute)
		stmt := "INSERT INTO public.sessions (id, user_id, expires) VALUES ($1, $2, $3)"
		if _, err := pool.Exec(ctx, stmt, sessionID, userID, expires); err != nil {
			t.Fatalf("failed to insert session: %v", err)
		}

		h := &recordingHandler{}
		called := false
		serve(ctx, h, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			called = true
			actor := authz.ActorFromContext(r.Context())
			if actor == nil {
				t.Fatalf("expected actor, got nil")
			}
			if actor.AuthMethod != authz.AuthSessionCookie {
				t.Errorf("unexpected auth method %q", actor.AuthMethod)
			}
			if actor.User.GetID() != userID {
				t.Errorf("expected user ID %q, got %q", userID, actor.User.GetID())
			}
		}), sessionID.String())

		if !called {
			t.Fatal("next handler not called")
		}
		if len(h.extended) != 1 || h.extended[0].ID != sessionID || !h.extended[0].Expires.After(expires) {
			t.Fatalf("session not extended: %#v", h.extended)
		}
	})

	t.Run("Valid cookie with matching expired session", func(t *testing.T) {
		ctx, pool := setup(t)
		userID := insertUser(t, ctx, pool)

		sessionID := uuid.New()
		expires := time.Now().Add(-10 * time.Second)
		stmt := "INSERT INTO public.sessions (id, user_id, expires) VALUES ($1, $2, $3)"
		if _, err := pool.Exec(ctx, stmt, sessionID, userID, expires); err != nil {
			t.Fatalf("failed to insert session: %v", err)
		}

		serve(ctx, &recordingHandler{}, noActor(t), sessionID.String())

		if _, err := session.Get(ctx, sessionID); err == nil {
			t.Fatalf("expected error, got nil")
		}
	})

	t.Run("Session is revoked when the user is deleted", func(t *testing.T) {
		ctx, pool := setup(t)
		userID := insertUser(t, ctx, pool)
		s, err := session.Create(ctx, userID)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, "DELETE FROM public.users WHERE id = $1", userID); err != nil {
			t.Fatal(err)
		}
		serve(ctx, &recordingHandler{}, noActor(t), s.ID.String())
	})
}

func TestSessionRollback(t *testing.T) {
	cfg, err := database.ParseConfig(os.Getenv("CONSOLE_TEST_URL"))
	if err != nil {
		t.Fatal("use mise run test-integration")
	}
	pool, err := pgxpool.NewWithConfig(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	var gone bool
	if err := pool.QueryRow(t.Context(), "SELECT to_regclass('public.sessions') IS NULL").Scan(&gone); err != nil || !gone {
		t.Fatal("sessions table remains after rollback", err)
	}
}
