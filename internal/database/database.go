package database

import (
	"context"
	"errors"
	"net/url"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func ParseConfig(raw string) (*pgxpool.Config, error) {
	invalid := errors.New("invalid DATABASE_URL: expected a PostgreSQL URL with a host")
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") || u.Hostname() == "" {
		return nil, invalid
	}
	cfg, err := pgxpool.ParseConfig(raw)
	if err != nil {
		return nil, invalid
	}
	cfg.MaxConns = 5
	cfg.ConnConfig.ConnectTimeout = 2 * time.Second
	return cfg, nil
}

func Readiness(pool *pgxpool.Pool) func(context.Context) error {
	return func(ctx context.Context) error {
		_, err := pool.Exec(ctx, "SELECT id FROM public.users LIMIT 0")
		return err
	}
}
