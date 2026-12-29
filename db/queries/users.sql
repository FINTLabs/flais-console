-- name: UpsertUser :one
INSERT INTO public.users (tenant_id, object_id, display_name, email)
VALUES ($1, $2, $3, $4)
ON CONFLICT (tenant_id, object_id) DO UPDATE SET
    display_name = EXCLUDED.display_name,
    email = EXCLUDED.email,
    updated_at = now()
RETURNING *;

-- name: GetUserByEntraIdentity :one
SELECT * FROM public.users
WHERE tenant_id = $1 AND object_id = $2;
