//go:build integration

package database_test

import (
	_ "embed"
	"errors"
	"net/http/httptest"
	"os"
	"reflect"
	"sync"
	"testing"

	"github.com/FINTLabs/flais-console/internal/database"
	"github.com/FINTLabs/flais-console/internal/httpserver"
	"github.com/FINTLabs/flais-console/internal/user/usersql"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed testdata/users_absent.sql
var usersAbsentSQL string

//go:embed testdata/count_users.sql
var countUsersSQL string

//go:embed testdata/count_identity.sql
var countIdentitySQL string

//go:embed testdata/before_sync.sql
var beforeSyncSQL string

func testPool(t *testing.T) *pgxpool.Pool {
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
	rec := httptest.NewRecorder()
	handler := httpserver.NewHandler(pool.Ping, nil)
	handler.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), "GET", "/readyz", nil))
	if rec.Code != 200 {
		t.Fatalf("readiness returned %d, want 200", rec.Code)
	}
	return pool
}

func TestUnmigrated(t *testing.T) {
	pool := testPool(t)
	var absent bool
	if err := pool.QueryRow(t.Context(), usersAbsentSQL).Scan(&absent); err != nil || !absent {
		t.Fatal("expected users table to be absent")
	}
}

func TestUsers(t *testing.T) {
	pool := testPool(t)
	ctx := t.Context()
	q := usersql.New(pool)
	var count int
	if err := pool.QueryRow(ctx, countUsersSQL).Scan(&count); err != nil || count != 0 {
		t.Fatal("expected empty users table")
	}
	profile := usersql.UpsertUserParams{
		TenantID: uuid.UUID{1}, ObjectID: uuid.UUID{2},
		DisplayName: new("First"), Email: new("shared@example.test"),
	}
	key := usersql.GetUserByEntraIdentityParams{TenantID: profile.TenantID, ObjectID: profile.ObjectID}
	insert := func(p usersql.UpsertUserParams) usersql.User {
		t.Helper()
		user, err := q.UpsertUser(ctx, p)
		if err != nil || user.ID == uuid.Nil || user.CreatedAt.IsZero() || user.UpdatedAt.IsZero() ||
			user.TenantID != p.TenantID || user.ObjectID != p.ObjectID || !reflect.DeepEqual(user.Email, p.Email) || !reflect.DeepEqual(user.DisplayName, p.DisplayName) {
			t.Fatal("upsert did not return the requested snapshot")
		}
		return user
	}
	first := insert(profile)
	other := profile
	other.TenantID = uuid.UUID{3}
	if insert(other).ID == first.ID {
		t.Fatal("distinct tenants shared a user")
	}
	if got, err := q.GetUserByEntraIdentity(ctx, key); err != nil || !reflect.DeepEqual(got, first) {
		t.Fatal("incorrect identity lookup")
	}
	missing := key
	missing.ObjectID = uuid.UUID{4}
	if _, err := q.GetUserByEntraIdentity(ctx, missing); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatal("expected pgx.ErrNoRows")
	}
	profile.DisplayName, profile.Email = new("Updated"), new("new@example.test")
	updated := insert(profile)
	if updated.ID != first.ID || updated.CreatedAt != first.CreatedAt || !updated.UpdatedAt.After(first.UpdatedAt) {
		t.Fatal("incorrect identity or timestamps after update")
	}
	profile.DisplayName, profile.Email = nil, nil
	if cleared := insert(profile); cleared.ID != first.ID || cleared.CreatedAt != first.CreatedAt {
		t.Fatal("clearing profile fields changed identity")
	}

	profile.ObjectID = missing.ObjectID
	var ids [12]uuid.UUID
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
		if id == uuid.Nil || id != ids[0] {
			t.Fatal("concurrent upserts returned inconsistent IDs")
		}
	}
	err := pool.QueryRow(ctx, countIdentitySQL,
		profile.TenantID, profile.ObjectID).Scan(&count)
	if err != nil || count != 1 {
		t.Fatal("expected exactly one row for concurrent upserts")
	}
}

func TestBeforeSync(t *testing.T) {
	pool := testPool(t)
	var restored bool
	if err := pool.QueryRow(t.Context(), beforeSyncSQL).Scan(&restored); err != nil || !restored {
		t.Fatal("expected the original users schema after rolling back sync")
	}
}

//go:embed testdata/rollback_deletion.sql
var rollbackDeletionSQL string

//go:embed testdata/migrate_deletion.sql
var migrateDeletionSQL string

// The profile tests create unsynced users, and reconciliation creates synced users.
func TestRollbackDeletion(t *testing.T) {
	pool := testPool(t)
	var restored bool
	if err := pool.QueryRow(t.Context(), rollbackDeletionSQL).Scan(&restored); err != nil || !restored {
		t.Fatal("expected restored eligibility and sync metadata")
	}
}

func TestMigrateDeletion(t *testing.T) {
	pool := testPool(t)
	var preserved bool
	if err := pool.QueryRow(t.Context(), migrateDeletionSQL).Scan(&preserved); err != nil || !preserved {
		t.Fatal("expected only provisioned users after migration")
	}
}
