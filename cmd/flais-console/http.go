package main

import (
	"net/http"

	"github.com/FINTLabs/flais-console/internal/auth/authn"
	"github.com/FINTLabs/flais-console/internal/auth/middleware"
	"github.com/FINTLabs/flais-console/internal/httpserver"
	"github.com/FINTLabs/flais-console/internal/session"
	"github.com/FINTLabs/flais-console/internal/user"
	"github.com/jackc/pgx/v5/pgxpool"
)

func newConsoleRouter(
	authHandler authn.Handler,
	authorizer httpserver.Authorizer,
	contextDependencies func(http.Handler) http.Handler,
) http.Handler {
	router := http.NewServeMux()

	api := httpserver.NewConsoleHandler(authorizer)
	middlewares := []func(http.Handler) http.Handler{
		contextDependencies,
		middleware.Oauth2Authentication(authHandler),
		middleware.RequireAuthenticatedUser(),
	}
	router.Handle("/api/", chain(api, middlewares...))

	router.Handle("GET /oauth2/login", contextDependencies(http.HandlerFunc(authHandler.Login)))
	router.Handle("GET /oauth2/logout", contextDependencies(http.HandlerFunc(authHandler.Logout)))
	router.Handle("GET /oauth2/callback", contextDependencies(http.HandlerFunc(authHandler.Callback)))

	return router
}

// chain applies middlewares so that the first one runs first.
func chain(h http.Handler, middlewares ...func(http.Handler) http.Handler) http.Handler {
	for i := len(middlewares) - 1; i >= 0; i-- {
		h = middlewares[i](h)
	}
	return h
}

func contextDependencies(pool *pgxpool.Pool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := r.Context()
			ctx = session.NewLoaderContext(ctx, pool)
			ctx = user.NewLoaderContext(ctx, pool)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}
