//go:build integration

package database_test

import (
	"errors"
	"net/http/httptest"
	"os"
	"sync"
	"testing"

	"github.com/FINTLabs/flais-console/internal/database"
	"github.com/FINTLabs/flais-console/internal/database/dbgen"
	"github.com/FINTLabs/flais-console/internal/httpserver"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

func testPool(t *testing.T, wantStatus int) *pgxpool.Pool {
	t.Helper()
	cfg, err := database.ParseConfig(os.Getenv("CONSOLE_TEST_URL"))
	if err != nil {
		t.Fatal("use mise run test-integration to create a disposable database")
	}
	pool, err := pgxpool.NewWithConfig(t.Context(), cfg)
	if err != nil {
		t.Fatal("could not create pool")
	}
	t.Cleanup(pool.Close)
	if err := pool.Ping(t.Context()); err != nil {
		t.Fatal("disposable PostgreSQL is unreachable")
	}
	rec := httptest.NewRecorder()
	handler := httpserver.NewHandler(database.Readiness(pool))
	handler.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), "GET", "/readyz", nil))
	if rec.Code != wantStatus {
		t.Fatalf("readiness returned %d, want %d", rec.Code, wantStatus)
	}
	return pool
}

func TestUnmigrated(t *testing.T) {
	pool := testPool(t, 503)
	var absent bool
	if err := pool.QueryRow(t.Context(), "SELECT to_regclass('public.users') IS NULL").Scan(&absent); err != nil || !absent {
		t.Fatal("expected users table to be absent")
	}
}

func TestUsers(t *testing.T) {
	pool := testPool(t, 200)
	ctx := t.Context()
	q := dbgen.New(pool)
	var count int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM public.users").Scan(&count); err != nil || count != 0 {
		t.Fatal("expected empty users table")
	}
	uuid := func(n byte) pgtype.UUID { return pgtype.UUID{Bytes: [16]byte{n}, Valid: true} }
	text := func(s string) pgtype.Text { return pgtype.Text{String: s, Valid: true} }
	profile := dbgen.UpsertUserParams{
		TenantID: uuid(1), ObjectID: uuid(2),
		DisplayName: text("First"), Email: text("shared@example.test"),
	}
	key := dbgen.GetUserByEntraIdentityParams{TenantID: profile.TenantID, ObjectID: profile.ObjectID}
	insert := func(p dbgen.UpsertUserParams) dbgen.User {
		t.Helper()
		user, err := q.UpsertUser(ctx, p)
		if err != nil || !user.ID.Valid || !user.CreatedAt.Valid || !user.UpdatedAt.Valid ||
			user.TenantID != p.TenantID || user.ObjectID != p.ObjectID || user.Email != p.Email || user.DisplayName != p.DisplayName {
			t.Fatal("upsert did not return the requested snapshot")
		}
		return user
	}
	first := insert(profile)
	other := profile
	other.TenantID = uuid(3)
	if insert(other).ID == first.ID {
		t.Fatal("distinct tenants shared a user")
	}
	if got, err := q.GetUserByEntraIdentity(ctx, key); err != nil || got != first {
		t.Fatal("incorrect identity lookup")
	}
	missing := key
	missing.ObjectID = uuid(4)
	if _, err := q.GetUserByEntraIdentity(ctx, missing); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatal("expected pgx.ErrNoRows")
	}
	profile.DisplayName, profile.Email = text("Updated"), text("new@example.test")
	updated := insert(profile)
	if updated.ID != first.ID || updated.CreatedAt != first.CreatedAt || !updated.UpdatedAt.Time.After(first.UpdatedAt.Time) {
		t.Fatal("incorrect identity or timestamps after update")
	}
	profile.DisplayName, profile.Email = pgtype.Text{}, pgtype.Text{}
	if cleared := insert(profile); cleared.ID != first.ID || cleared.CreatedAt != first.CreatedAt {
		t.Fatal("clearing profile fields changed identity")
	}

	profile.ObjectID = missing.ObjectID
	var ids [12]pgtype.UUID
	var wg sync.WaitGroup
	for i := range ids {
		wg.Go(func() {
			user, err := q.UpsertUser(ctx, profile)
			if err != nil {
				t.Error("concurrent upsert failed")
				return
			}
			ids[i] = user.ID
		})
	}
	wg.Wait()
	for _, id := range ids {
		if !id.Valid || id != ids[0] {
			t.Fatal("concurrent upserts returned inconsistent IDs")
		}
	}
	err := pool.QueryRow(ctx, "SELECT count(*) FROM public.users WHERE tenant_id=$1 AND object_id=$2",
		profile.TenantID, profile.ObjectID).Scan(&count)
	if err != nil || count != 1 {
		t.Fatal("expected exactly one row for concurrent upserts")
	}
}
