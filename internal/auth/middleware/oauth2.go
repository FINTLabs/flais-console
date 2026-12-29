// Package middleware authenticates API requests and attaches the actor.
package middleware

import (
	"net/http"

	"github.com/FINTLabs/flais-console/internal/auth/authn"
	"github.com/FINTLabs/flais-console/internal/auth/authz"
	"github.com/FINTLabs/flais-console/internal/session"
	"github.com/FINTLabs/flais-console/internal/user"
	"github.com/google/uuid"
)

// Oauth2Authentication If the request has a session cookie, look up the session from the store, and if it exists, try
// to load the user stored in the session.
func Oauth2Authentication(authHandler authn.Handler) func(next http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		fn := func(w http.ResponseWriter, r *http.Request) {
			cookie, err := r.Cookie(authn.SessionCookieName)
			if err != nil {
				next.ServeHTTP(w, r)
				return
			}

			sessionID, err := uuid.Parse(cookie.Value)
			if err != nil {
				next.ServeHTTP(w, r)
				return
			}

			ctx := r.Context()

			sess, err := session.Get(ctx, sessionID)
			if err != nil {
				next.ServeHTTP(w, r)
				return
			}

			if sess.HasExpired() {
				_ = session.Delete(ctx, sessionID)
				next.ServeHTTP(w, r)
				return
			}

			u, err := user.Get(ctx, sess.UserID)
			if err != nil {
				_ = session.Delete(ctx, sessionID)
				next.ServeHTTP(w, r)
				return
			}

			// extend the session every time the user does something
			extended, err := session.Extend(ctx, sessionID)
			if err != nil {
				_ = session.Delete(ctx, sessionID)
				next.ServeHTTP(w, r)
				return
			}

			authHandler.SetSessionCookie(w, extended)
			next.ServeHTTP(w, r.WithContext(authz.ContextWithAuthenticatedActor(ctx, u, authz.AuthSessionCookie)))
		}
		return http.HandlerFunc(fn)
	}
}
