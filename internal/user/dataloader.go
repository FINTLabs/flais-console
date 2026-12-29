package user

import (
	"context"

	"github.com/FINTLabs/flais-console/internal/user/usersql"
	"github.com/jackc/pgx/v5/pgxpool"
)

type ctxKey int

const loadersKey ctxKey = iota

func NewLoaderContext(ctx context.Context, pool *pgxpool.Pool) context.Context {
	return context.WithValue(ctx, loadersKey, &loaders{
		internalQuerier: usersql.New(pool),
	})
}

func fromContext(ctx context.Context) *loaders {
	return ctx.Value(loadersKey).(*loaders)
}

type loaders struct {
	internalQuerier *usersql.Queries
}

func db(ctx context.Context) *usersql.Queries {
	return fromContext(ctx).internalQuerier
}
