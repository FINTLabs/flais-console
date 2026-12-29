-- name: SyncState :one
SELECT last_success_at, developer_count, now()::timestamptz AS checked_at
FROM public.user_sync_state WHERE tenant_id = $1;

-- name: RecordSuccess :one
INSERT INTO public.user_sync_state (tenant_id, developer_count, last_success_at)
VALUES ($1, $2, clock_timestamp())
ON CONFLICT (tenant_id) DO UPDATE SET
    developer_count = EXCLUDED.developer_count,
    last_success_at = EXCLUDED.last_success_at
RETURNING last_success_at;

-- name: TenantUsers :many
SELECT object_id, display_name, email, is_admin
FROM public.users WHERE tenant_id = $1 FOR UPDATE;

-- name: SyncUser :batchexec
INSERT INTO public.users (tenant_id, object_id, display_name, email, is_admin)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (tenant_id, object_id) DO UPDATE SET
    display_name = EXCLUDED.display_name,
    email = EXCLUDED.email,
    is_admin = EXCLUDED.is_admin,
    updated_at = now()
WHERE (users.display_name, users.email, users.is_admin)
    IS DISTINCT FROM (EXCLUDED.display_name, EXCLUDED.email, EXCLUDED.is_admin);

-- name: DeleteUsers :execrows
DELETE FROM public.users
WHERE tenant_id = $1 AND object_id = ANY(sqlc.arg(removed)::uuid[]);

-- name: TrySyncLock :one
SELECT pg_try_advisory_lock(hashtextextended(sqlc.arg(tenant_id)::text, 0))::boolean;

-- name: ReleaseSyncLock :one
SELECT pg_advisory_unlock(hashtextextended(sqlc.arg(tenant_id)::text, 0))::boolean;
