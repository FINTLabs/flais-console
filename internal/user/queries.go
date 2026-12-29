package user

import (
	"context"
	"errors"

	"github.com/google/uuid"
)

var ErrNotFound = errors.New("user not found")

func Get(ctx context.Context, id uuid.UUID) (*User, error) {
	row, err := db(ctx).Get(ctx, id)
	if err != nil {
		return nil, err
	}
	u := FromSQL(row)
	return &u, nil
}

// GetByEmail returns the only user with the email address. Email is not
// unique, so an ambiguous match is treated as not found.
func GetByEmail(ctx context.Context, email string) (*User, error) {
	rows, err := db(ctx).GetByEmail(ctx, email)
	if err != nil {
		return nil, err
	}
	if len(rows) != 1 {
		return nil, ErrNotFound
	}
	u := FromSQL(rows[0])
	return &u, nil
}
