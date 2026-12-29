// Package authz holds the authenticated actor and evaluates the embedded Cedar console policies.
package authz

import (
	"bytes"
	"context"
	_ "embed"
	"errors"
	"log/slog"

	"github.com/cedar-policy/cedar-go"
	"github.com/cedar-policy/cedar-go/x/exp/schema"
	"github.com/google/uuid"
)

//go:embed schema.cedarschema
var model []byte

//go:embed policies/console.cedar
var policies []byte

type Action string
type Resource string

const (
	ConsoleAccess Action   = "ConsoleAccess"
	PlatformAdmin Action   = "PlatformAdmin"
	Console       Resource = "flais"
)

type Authorizer struct{ set *cedar.PolicySet }

func New() (*Authorizer, error) { return load(model, policies) }

func load(raw, rules []byte) (*Authorizer, error) {
	var s schema.Schema
	if len(bytes.TrimSpace(raw)) == 0 || s.UnmarshalCedar(raw) != nil {
		return nil, errors.New("invalid Cedar schema")
	}
	if _, err := s.Resolve(); err != nil {
		return nil, errors.New("unresolved Cedar schema")
	}
	list, err := cedar.NewPolicyListFromBytes("console.cedar", rules)
	if err != nil || len(list) == 0 {
		return nil, errors.New("invalid Cedar policies")
	}
	set := cedar.NewPolicySet()
	for _, policy := range list {
		id := cedar.PolicyID(policy.Annotations()["id"])
		if id == "" || !set.Add(id, policy) {
			return nil, errors.New("missing or duplicate policy ID")
		}
	}
	return &Authorizer{set}, nil
}

// Check evaluates the embedded Cedar policies for the actor in the context.
// Anything not explicitly permitted is denied.
func (a *Authorizer) Check(ctx context.Context, action Action, r Resource) error {
	actor := ActorFromContext(ctx)
	if actor == nil || actor.User == nil {
		return ErrNotAuthenticated
	}
	var ids []cedar.PolicyID
	err := a.evaluate(actor.User, action, r, &ids)
	if err != nil || action == PlatformAdmin {
		outcome := "allow"
		switch {
		case errors.Is(err, ErrDenied):
			outcome = "deny"
		case err != nil:
			outcome = "error"
		}
		slog.InfoContext(ctx, "authorization", "action", action, "resource", r, "outcome", outcome, "policies", ids)
	}
	return err
}

func (a *Authorizer) evaluate(user AuthenticatedUser, action Action, r Resource, ids *[]cedar.PolicyID) error {
	if (action != ConsoleAccess && action != PlatformAdmin) || r != Console {
		return ErrDenied
	}
	id := user.GetID()
	if id == uuid.Nil {
		return ErrDenied
	}
	uid := cedar.NewEntityUID("User", cedar.String(id.String()))
	console := cedar.NewEntityUID("Console", cedar.String(r))
	// Sync deletes ineligible accounts, so every authenticated user is active.
	entities := cedar.EntityMap{
		uid:     {UID: uid, Attributes: cedar.NewRecord(cedar.RecordMap{"active": cedar.Boolean(true), "isAdmin": cedar.Boolean(user.IsAdmin())})},
		console: {UID: console},
	}
	decision, d := cedar.Authorize(a.set, entities, cedar.Request{
		Principal: uid, Action: cedar.NewEntityUID("Action", cedar.String(action)), Resource: console, Context: cedar.NewRecord(nil),
	})
	for _, reason := range d.Reasons {
		*ids = append(*ids, reason.PolicyID)
	}
	for _, failure := range d.Errors {
		*ids = append(*ids, failure.PolicyID)
	}
	if len(d.Errors) > 0 {
		return ErrEvaluation
	}
	if decision != cedar.Allow {
		return ErrDenied
	}
	return nil
}
