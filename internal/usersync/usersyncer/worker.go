// Package usersyncer reconciles complete directory snapshots for one tenant.
package usersyncer

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/FINTLabs/flais-console/internal/usersync/usersyncsql"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Directory interface {
	Fetch(context.Context) (Snapshot, error)
}

type Snapshot struct {
	Developers     map[uuid.UUID]Profile
	Administrators map[uuid.UUID]bool
}

type Profile struct {
	Name, Email *string
	Enabled     bool
}

type Worker struct {
	Pool      *pgxpool.Pool
	Tenant    uuid.UUID
	Directory Directory
	Interval  time.Duration
	Log       *slog.Logger
}

func (w Worker) Run(ctx context.Context) {
	for ctx.Err() == nil {
		w.SyncOnce(ctx)
		select {
		case <-ctx.Done():
			return
		case <-time.After(w.Interval):
		}
	}
}

type counts struct {
	created, changed, deleted, roles, excluded, before, after int
}

// SyncOnce reconciles the tenant if its last successful snapshot is due for refresh.
func (w Worker) SyncOnce(parent context.Context) {
	start := time.Now()
	ctx, cancel := context.WithTimeout(parent, 4*time.Minute)
	defer cancel()
	var last time.Time
	var n counts
	outcome := "database"
	defer func() {
		level := slog.LevelError
		switch outcome {
		case "success":
			level = slog.LevelInfo
		case "busy", "fresh":
			level = slog.LevelDebug
		default:
			if ctx.Err() != nil {
				outcome = ctx.Err().Error()
			}
		}
		var timestamp any
		if !last.IsZero() {
			timestamp = last
		}
		w.Log.Log(parent, level, "user sync", "result", outcome, "duration", time.Since(start), "last_success", timestamp,
			"created", n.created, "changed", n.changed, "deleted", n.deleted,
			"role_changes", n.roles, "excluded_administrators", n.excluded, "active", n.after)
	}()

	conn, err := w.Pool.Acquire(ctx)
	if err != nil {
		return
	}
	// An interrupted acquisition may have taken the session lock on the server.
	queries := usersyncsql.New(conn)
	locked, err := queries.TrySyncLock(ctx, w.Tenant.String())
	if err != nil {
		discard(conn)
		return
	}
	if !locked {
		conn.Release()
		outcome = "busy"
		return
	}
	defer func() {
		cleanup, stop := context.WithTimeout(context.Background(), 2*time.Second)
		defer stop()
		released, err := queries.ReleaseSyncLock(cleanup, w.Tenant.String())
		if err != nil || !released {
			discard(conn)
			w.Log.Error("user sync connection discarded", "reason", "unlock")
			return
		}
		conn.Release()
	}()

	state, err := queries.SyncState(ctx, w.Tenant)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return
	}
	last = state.LastSuccessAt
	if !last.IsZero() && state.CheckedAt.Sub(last) < w.Interval {
		outcome = "fresh"
		return
	}
	snap, err := w.Directory.Fetch(ctx)
	if err != nil || snap.Developers == nil || snap.Administrators == nil {
		outcome = "directory"
		return
	}
	if len(snap.Developers) == 0 && state.DeveloperCount > 0 {
		confirm, err := w.Directory.Fetch(ctx)
		if err != nil || confirm.Developers == nil || confirm.Administrators == nil || len(confirm.Developers) != 0 {
			outcome = "empty_unconfirmed"
			return
		}
		snap = confirm
		w.Log.Error("user sync confirmed empty developer group")
	}
	var changes counts
	var success time.Time
	err = pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
		q := usersyncsql.New(tx)
		var err error
		changes, err = w.apply(ctx, q, snap)
		if err != nil {
			return err
		}
		success, err = q.RecordSuccess(ctx, usersyncsql.RecordSuccessParams{TenantID: w.Tenant, DeveloperCount: int64(len(snap.Developers))})
		return err
	})
	if err != nil {
		return
	}
	last, n, outcome = success, changes, "success"
	if n.before > 0 && 2*n.after <= n.before {
		w.Log.Error("user sync active population dropped by at least half", "previous", n.before, "active", n.after)
	}
}

func discard(conn *pgxpool.Conn) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = conn.Hijack().Close(ctx)
}

func sameText(a, b *string) bool {
	return a == b || (a != nil && b != nil && *a == *b)
}

func (w Worker) apply(ctx context.Context, q usersyncsql.Querier, s Snapshot) (counts, error) {
	var n counts
	rows, err := q.TenantUsers(ctx, w.Tenant)
	if err != nil {
		return n, err
	}
	existing := make(map[uuid.UUID]usersyncsql.TenantUsersRow, len(rows))
	var removed []uuid.UUID
	n.before = len(rows)
	for _, row := range rows {
		if !s.Developers[row.ObjectID].Enabled {
			removed = append(removed, row.ObjectID)
			continue
		}
		existing[row.ObjectID] = row
	}
	for id := range s.Administrators {
		if _, ok := s.Developers[id]; !ok {
			n.excluded++
		}
	}
	var batch []usersyncsql.SyncUserParams
	for id, p := range s.Developers {
		if !p.Enabled {
			continue
		}
		u := usersyncsql.SyncUserParams{TenantID: w.Tenant, ObjectID: id, DisplayName: p.Name, Email: p.Email, IsAdmin: s.Administrators[id]}
		batch = append(batch, u)
		old, ok := existing[id]
		if !ok {
			n.created++
			continue
		}
		if old.IsAdmin != u.IsAdmin {
			n.roles++
		}
		if old.IsAdmin != u.IsAdmin || !sameText(old.Email, u.Email) || !sameText(old.DisplayName, u.DisplayName) {
			n.changed++
		}
	}
	n.after = len(batch)
	if len(batch) > 0 {
		if err := q.SyncUser(ctx, batch).Close(); err != nil {
			return n, err
		}
	}
	if len(removed) > 0 {
		total, err := q.DeleteUsers(ctx, usersyncsql.DeleteUsersParams{TenantID: w.Tenant, Removed: removed})
		if err != nil {
			return n, err
		}
		n.deleted = int(total)
	}
	return n, nil
}
