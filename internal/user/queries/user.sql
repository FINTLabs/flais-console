-- name: UpsertUser :one
INSERT INTO public.users (tenant_id, object_id, display_name, email)
VALUES ($1, $2, $3, $4)
ON CONFLICT (tenant_id, object_id) DO UPDATE SET
    display_name = EXCLUDED.display_name,
    email = EXCLUDED.email,
    updated_at = CASE WHEN (users.display_name, users.email) IS DISTINCT FROM
        (EXCLUDED.display_name, EXCLUDED.email) THEN now() ELSE users.updated_at END
RETURNING *;

-- name: GetUserByEntraIdentity :one
SELECT * FROM public.users
WHERE tenant_id = $1 AND object_id = $2;

-- name: Get :one
SELECT * FROM public.users
WHERE id = $1;

-- name: GetByEmail :many
SELECT * FROM public.users
WHERE lower(email) = lower(@email)
LIMIT 2;
