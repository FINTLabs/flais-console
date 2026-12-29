package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/FINTLabs/flais-console/internal/auth/authz"
	"github.com/FINTLabs/flais-console/internal/session"
)

type fakeAuthHandler struct{ called string }

func (f *fakeAuthHandler) Login(w http.ResponseWriter, _ *http.Request)    { f.called = "login" }
func (f *fakeAuthHandler) Callback(w http.ResponseWriter, _ *http.Request) { f.called = "callback" }
func (f *fakeAuthHandler) Logout(w http.ResponseWriter, _ *http.Request)   { f.called = "logout" }
func (f *fakeAuthHandler) SetSessionCookie(http.ResponseWriter, *session.Session) {
}
func (f *fakeAuthHandler) DeleteCookie(http.ResponseWriter, string) {}

type allowAll struct{}

func (allowAll) Check(context.Context, authz.Action, authz.Resource) error { return nil }

func TestConsoleRouter(t *testing.T) {
	noDependencies := func(next http.Handler) http.Handler { return next }
	for _, tc := range []struct {
		method, path, called string
		status               int
	}{
		{"GET", "/oauth2/login", "login", 200},
		{"GET", "/oauth2/callback", "callback", 200},
		{"GET", "/oauth2/logout", "logout", 200},
		{"POST", "/oauth2/login", "", 405},
		{"GET", "/api/me", "", 401},
		{"GET", "/unknown", "", 404},
	} {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			auth := &fakeAuthHandler{}
			w := httptest.NewRecorder()
			newConsoleRouter(auth, allowAll{}, noDependencies).ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
			if w.Code != tc.status || auth.called != tc.called {
				t.Fatalf("status %d, called %q", w.Code, auth.called)
			}
		})
	}
}
