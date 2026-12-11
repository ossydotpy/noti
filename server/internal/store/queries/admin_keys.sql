-- name: GetAdminKeyByHash :one
SELECT * FROM admin_keys WHERE key_hash = sqlc.arg(key_hash);

-- name: TouchAdminKeyLastUsed :exec
UPDATE admin_keys SET last_used_at = sqlc.arg(at), updated_at = now() WHERE id = sqlc.arg(id);

-- name: CreateAdminKey :one
INSERT INTO admin_keys (key_hash, key_prefix, name, scope, expires_at, revoked_at)
VALUES (sqlc.arg(key_hash), sqlc.arg(key_prefix), sqlc.arg(name), sqlc.arg(scope), sqlc.arg(expires_at), sqlc.arg(revoked_at))
RETURNING *;

-- name: ListAdminKeys :many
SELECT * FROM admin_keys
ORDER BY created_at DESC, id DESC;

-- name: ListAdminKeysByPrefix :many
SELECT * FROM admin_keys
WHERE key_prefix = sqlc.arg(key_prefix)
ORDER BY created_at DESC, id DESC;

-- name: RevokeAdminKeyByID :execrows
UPDATE admin_keys
SET revoked_at = now()
WHERE id = sqlc.arg(id) AND revoked_at IS NULL;
