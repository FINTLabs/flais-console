-- +goose Up
-- Only provisioned users may remain once row presence determines eligibility.
DELETE FROM public.users WHERE NOT active;

ALTER TABLE public.users
    DROP CONSTRAINT admin_requires_active,
    DROP COLUMN active,
    DROP COLUMN last_synced_at,
    DROP COLUMN deactivated_at;

-- +goose Down
-- Deleted rows cannot be recovered. Restore sync metadata for surviving users.
ALTER TABLE public.users
    ADD COLUMN active boolean NOT NULL DEFAULT false,
    ADD COLUMN last_synced_at timestamptz,
    ADD COLUMN deactivated_at timestamptz;

UPDATE public.users u
SET active = true, last_synced_at = s.last_success_at
FROM public.user_sync_state s
WHERE u.tenant_id = s.tenant_id;

UPDATE public.users SET is_admin = false WHERE NOT active AND is_admin;

ALTER TABLE public.users
    ADD CONSTRAINT admin_requires_active CHECK (active OR NOT is_admin);
