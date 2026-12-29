package authz

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

type testUser struct {
	id    uuid.UUID
	admin bool
}

func (u testUser) GetID() uuid.UUID       { return u.id }
func (u testUser) Identity() string       { return u.id.String() }
func (u testUser) IsServiceAccount() bool { return false }
func (u testUser) IsAdmin() bool          { return u.admin }

func withUser(ctx context.Context, id uuid.UUID, admin bool) context.Context {
	return ContextWithAuthenticatedActor(ctx, testUser{id, admin}, AuthSessionCookie)
}

func TestPolicies(t *testing.T) {
	a, err := New()
	if err != nil {
		t.Fatal(err)
	}
	id := uuid.New()
	dev := withUser(t.Context(), id, false)
	admin := withUser(t.Context(), id, true)
	for _, tc := range []struct {
		name   string
		ctx    context.Context
		action Action
		r      Resource
		want   error
	}{
		{"developer console", dev, ConsoleAccess, Console, nil},
		{"developer admin", dev, PlatformAdmin, Console, ErrDenied},
		{"admin console", admin, ConsoleAccess, Console, nil},
		{"admin admin", admin, PlatformAdmin, Console, nil},
		{"unknown action", admin, "Unknown", Console, ErrDenied},
		{"unknown resource", admin, ConsoleAccess, "other", ErrDenied},
		{"nil user id", withUser(t.Context(), uuid.Nil, true), ConsoleAccess, Console, ErrDenied},
		{"no actor", t.Context(), ConsoleAccess, Console, ErrNotAuthenticated},
	} {
		if got := a.Check(tc.ctx, tc.action, tc.r); got != tc.want {
			t.Errorf("%s: got %v want %v", tc.name, got, tc.want)
		}
	}
}

func TestConflictingPolicies(t *testing.T) {
	const grant = `@id("permit") permit(principal,action,resource);`
	for _, tc := range []struct {
		rule string
		want error
	}{
		{`@id("deny") forbid(principal,action,resource);`, ErrDenied},
		{`@id("broken") forbid(principal,action,resource) when { principal.missing };`, ErrEvaluation},
	} {
		a, err := load(model, []byte(grant+tc.rule))
		if err != nil {
			t.Fatal(err)
		}
		if got := a.Check(withUser(t.Context(), uuid.New(), true), ConsoleAccess, Console); got != tc.want {
			t.Fatalf("operation guard returned %v", got)
		}
	}
}

func TestInvalidBundles(t *testing.T) {
	for _, s := range []string{"", "bad schema"} {
		if _, err := load([]byte(s), policies); err == nil {
			t.Fatal("accepted invalid schema")
		}
	}
	for _, r := range []string{"", "bad policy", "permit(principal,action,resource);", string(policies) + string(policies)} {
		if _, err := load(model, []byte(r)); err == nil {
			t.Fatal("accepted invalid bundle")
		}
	}
}
