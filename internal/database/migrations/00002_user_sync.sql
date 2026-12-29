-- +goose Up
ALTER TABLE public.users
    ADD COLUMN active boolean NOT NULL DEFAULT false,
    ADD COLUMN is_admin boolean NOT NULL DEFAULT false,
    ADD COLUMN last_synced_at timestamptz,
    ADD COLUMN deactivated_at timestamptz,
    ADD CONSTRAINT admin_requires_active CHECK (active OR NOT is_admin);

CREATE TABLE public.user_sync_state (
    tenant_id uuid PRIMARY KEY,
    last_success_at timestamptz NOT NULL,
    developer_count bigint NOT NULL CHECK (developer_count >= 0)
);

-- +goose Down
DROP TABLE public.user_sync_state;
ALTER TABLE public.users
    DROP CONSTRAINT admin_requires_active,
    DROP COLUMN active,
    DROP COLUMN is_admin,
    DROP COLUMN last_synced_at,
    DROP COLUMN deactivated_at;
