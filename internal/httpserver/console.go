package httpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/FINTLabs/flais-console/internal/auth/authz"
	"github.com/FINTLabs/flais-console/internal/user"
	"github.com/google/uuid"
)

type Authorizer interface {
	Check(context.Context, authz.Action, authz.Resource) error
}

// NewConsoleHandler serves the console API. Authentication middleware must
// attach the actor; every operation checks the Cedar policies.
func NewConsoleHandler(authorizer Authorizer) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/me", func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		if err := authorizer.Check(ctx, authz.ConsoleAccess, authz.Console); err != nil {
			writeError(w, err)
			return
		}
		u, ok := authz.ActorFromContext(ctx).User.(*user.User)
		if !ok {
			writeError(w, authz.ErrDenied)
			return
		}
		err := authorizer.Check(ctx, authz.PlatformAdmin, authz.Console)
		if err != nil && !errors.Is(err, authz.ErrDenied) {
			writeError(w, err)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(struct {
			ID    uuid.UUID `json:"id"`
			Name  *string   `json:"displayName"`
			Email *string   `json:"email"`
			Admin bool      `json:"isAdmin"`
		}{u.ID, u.Name, u.Email, err == nil})
	})
	return mux
}

func writeError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	switch {
	case errors.Is(err, authz.ErrNotAuthenticated):
		status = http.StatusUnauthorized
	case errors.Is(err, authz.ErrDenied):
		status = http.StatusForbidden
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = fmt.Fprintf(w, `{"errors": [{"message": %q}]}`+"\n", http.StatusText(status))
}
