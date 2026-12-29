package authz

import "errors"

var (
	ErrNotAuthenticated = errors.New("not authenticated")
	ErrDenied           = errors.New("access denied")
	ErrEvaluation       = errors.New("authorization failed")
)
