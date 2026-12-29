package session

import (
	"context"
	"time"

	"github.com/FINTLabs/flais-console/internal/session/sessionsql"
	"github.com/google/uuid"
)

const (
	sessionLength    = time.Minute * 30
	maxSessionLength = time.Hour * 8
)

func Create(ctx context.Context, userID uuid.UUID) (*Session, error) {
	r, err := db(ctx).Create(ctx, sessionsql.CreateParams{
		UserID:  userID,
		Expires: time.Now().Add(sessionLength),
	})
	if err != nil {
		return nil, err
	}
	return &Session{
		ID:        r.ID,
		UserID:    r.UserID,
		Expires:   r.Expires,
		CreatedAt: r.CreatedAt,
	}, nil
}

func Get(ctx context.Context, sessionID uuid.UUID) (*Session, error) {
	r, err := db(ctx).Get(ctx, sessionID)
	if err != nil {
		return nil, err
	}

	return &Session{
		ID:        r.ID,
		UserID:    r.UserID,
		Expires:   r.Expires,
		CreatedAt: r.CreatedAt,
	}, nil
}

func Delete(ctx context.Context, sessionID uuid.UUID) error {
	return db(ctx).Delete(ctx, sessionID)
}

func Extend(ctx context.Context, sessionID uuid.UUID) (*Session, error) {
	r, err := db(ctx).SetExpires(ctx, sessionsql.SetExpiresParams{
		Expires: time.Now().Add(sessionLength),
		ID:      sessionID,
	})
	if err != nil {
		return nil, err
	}
	return &Session{
		ID:        r.ID,
		UserID:    r.UserID,
		Expires:   r.Expires,
		CreatedAt: r.CreatedAt,
	}, nil
}
