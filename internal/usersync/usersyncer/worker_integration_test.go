//go:build integration

package usersyncer

import (
	"bytes"
	"context"
	_ "embed"
	"errors"
	"log/slog"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/FINTLabs/flais-console/internal/database"
	"github.com/FINTLabs/flais-console/internal/user/usersql"
	"github.com/FINTLabs/flais-console/internal/usersync/usersyncsql"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed testdata/fail_sync.sql
var failSyncSQL string

//go:embed testdata/restore_sync.sql
var restoreSyncSQL string

type source func(context.Context) (Snapshot, error)

func (f source) Fetch(ctx context.Context) (Snapshot, error) { return f(ctx) }
func id(n byte) uuid.UUID                                    { return uuid.UUID{n} }

func setup(t *testing.T, tenant byte) (Worker, *bytes.Buffer) {
	cfg, err := database.ParseConfig(os.Getenv("CONSOLE_TEST_URL"))
	if err != nil {
		t.Fatal("run mise run test-integration")
	}
	pool, err := pgxpool.NewWithConfig(t.Context(), cfg)
	if err != nil {
		t.Fatal("pool")
	}
	t.Cleanup(pool.Close)
	buf := new(bytes.Buffer)
	return Worker{Pool: pool, Tenant: id(tenant), Interval: time.Nanosecond, Log: slog.New(slog.NewJSONHandler(buf, nil))}, buf
}

func TestReconciliation(t *testing.T) {
	ctx := t.Context()
	w, log := setup(t, 10)
	q := usersyncsql.New(w.Pool)
	users := usersql.New(w.Pool)
	a, b, c, d := id(1), id(2), id(3), id(4)
	email := "same@example.test"
	enabled := Profile{Enabled: true, Email: &email}
	snap := Snapshot{map[uuid.UUID]Profile{a: enabled, b: enabled, c: {}}, map[uuid.UUID]bool{a: true, c: true, d: true}}
	w.Directory = source(func(context.Context) (Snapshot, error) { return snap, nil })
	other := w
	other.Tenant = id(11)
	other.SyncOnce(ctx)
	log.Reset()
	w.SyncOnce(ctx)
	user := func(tenant, key uuid.UUID) usersql.User {
		t.Helper()
		u, err := users.GetUserByEntraIdentity(ctx, usersql.GetUserByEntraIdentityParams{TenantID: tenant, ObjectID: key})
		if err != nil {
			t.Fatal(err)
		}
		return u
	}
	assertDeleted := func(key uuid.UUID) {
		t.Helper()
		_, err := users.GetUserByEntraIdentity(ctx, usersql.GetUserByEntraIdentityParams{TenantID: w.Tenant, ObjectID: key})
		if !errors.Is(err, pgx.ErrNoRows) {
			t.Fatal("expected absent user")
		}
	}
	state := func() time.Time {
		s, err := q.SyncState(ctx, w.Tenant)
		if err != nil {
			t.Fatal(err)
		}
		return s.LastSuccessAt
	}
	first := user(w.Tenant, a)
	rows, err := q.TenantUsers(ctx, w.Tenant)
	if err != nil || len(rows) != 2 || !first.IsAdmin || user(w.Tenant, b).IsAdmin || !strings.Contains(log.String(), `"excluded_administrators":1`) {
		t.Fatal(log.String())
	}
	log.Reset()
	w.SyncOnce(ctx)
	if !strings.Contains(log.String(), `"changed":0`) {
		t.Fatal("unchanged profile counted as changed")
	}
	repeat := user(w.Tenant, a)
	if repeat.ID != first.ID || repeat.UpdatedAt != first.UpdatedAt {
		t.Fatal("repeat changed profile")
	}
	clear(snap.Administrators)
	w.SyncOnce(ctx)
	if got := user(w.Tenant, a); got.IsAdmin {
		t.Fatal("demotion")
	}
	name := "renamed"
	snap.Developers[a] = Profile{Enabled: true, Name: &name}
	snap.Developers[b] = Profile{}
	w.SyncOnce(ctx)
	if got := user(w.Tenant, a); got.DisplayName == nil || *got.DisplayName != name || got.Email != nil || got.UpdatedAt == repeat.UpdatedAt {
		t.Fatal("profile update")
	}
	assertDeleted(b)
	if !strings.Contains(log.String(), `"deleted":1`) || !strings.Contains(log.String(), "dropped by at least half") {
		t.Fatal("disabled")
	}
	snap.Administrators[a] = true
	w.SyncOnce(ctx)
	before := user(w.Tenant, a)
	last := state()
	original := w.Directory
	empty := Snapshot{map[uuid.UUID]Profile{}, map[uuid.UUID]bool{}}
	w.Directory = source(func(context.Context) (Snapshot, error) { return empty, errors.New("private directory data") })
	w.SyncOnce(ctx)
	if state() != last || !reflect.DeepEqual(user(w.Tenant, a), before) || strings.Contains(log.String(), "private") {
		t.Fatal("partial snapshot")
	}
	calls := 0
	w.Directory = source(func(context.Context) (Snapshot, error) {
		calls++
		if calls == 1 {
			return empty, nil
		}
		return snap, nil
	})
	w.SyncOnce(ctx)
	if calls != 2 || state() != last || !reflect.DeepEqual(user(w.Tenant, a), before) {
		t.Fatal("inconsistent empty")
	}
	exec := func(sql string) {
		if _, err := w.Pool.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	// Fail the final write after a successful upsert and deletion.
	exec(failSyncSQL)
	w.Directory = original
	snap.Developers = map[uuid.UUID]Profile{b: enabled}
	w.SyncOnce(ctx)
	if state() != last || !reflect.DeepEqual(user(w.Tenant, a), before) {
		t.Fatal("rollback failed")
	}
	assertDeleted(b)
	exec(restoreSyncSQL)
	w.SyncOnce(ctx)
	assertDeleted(a)
	if user(w.Tenant, b).IsAdmin {
		t.Fatal("unexpected admin")
	}
	snap = empty
	w.SyncOnce(ctx)
	assertDeleted(b)
	if !strings.Contains(log.String(), "confirmed empty") {
		t.Fatal("empty confirmation")
	}
	snap.Developers[a] = enabled
	w.SyncOnce(ctx)
	if got := user(w.Tenant, a); got.IsAdmin || got.ID == first.ID || got.DisplayName != nil {
		t.Fatal("expected a new developer account")
	}
	if got := user(other.Tenant, a); !got.IsAdmin || got.ID == first.ID {
		t.Fatal("tenant isolation")
	}
}

func TestReplicas(t *testing.T) {
	first, _ := setup(t, 20)
	second, _ := setup(t, 20)
	entered := make(chan struct{})
	first.Directory = source(func(ctx context.Context) (Snapshot, error) {
		close(entered)
		<-ctx.Done()
		return Snapshot{}, ctx.Err()
	})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan struct{})
	go func() { defer close(done); first.Run(ctx) }()
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("startup")
	}
	calls := 0
	second.Directory = source(func(context.Context) (Snapshot, error) {
		calls++
		return Snapshot{map[uuid.UUID]Profile{}, map[uuid.UUID]bool{}}, nil
	})
	second.Interval = time.Hour
	second.SyncOnce(t.Context())
	if calls != 0 {
		t.Fatal("contending replica fetched")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("shutdown")
	}
	second.SyncOnce(t.Context())
	if calls != 1 {
		t.Fatal("lock not released")
	}
	first.Interval = time.Hour
	first.Directory = second.Directory
	first.SyncOnce(t.Context())
	if calls != 1 {
		t.Fatal("fresh run repeated")
	}
}
