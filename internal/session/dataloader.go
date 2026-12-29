package session

import (
	"context"

	"github.com/FINTLabs/flais-console/internal/session/sessionsql"
	"github.com/jackc/pgx/v5/pgxpool"
)

type ctxKey int

const loadersKey ctxKey = iota

func NewLoaderContext(ctx context.Context, pool *pgxpool.Pool) context.Context {
	return context.WithValue(ctx, loadersKey, &loaders{
		internalQuerier: sessionsql.New(pool),
	})
}

func fromContext(ctx context.Context) *loaders {
	return ctx.Value(loadersKey).(*loaders)
}

type loaders struct {
	internalQuerier *sessionsql.Queries
}

func db(ctx context.Context) *sessionsql.Queries {
	return fromContext(ctx).internalQuerier
}
