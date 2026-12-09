-- name: GetAPIKeyByHash :one
SELECT * FROM api_keys WHERE key_hash = sqlc.arg(key_hash);

-- name: TouchAPIKeyLastUsed :exec
UPDATE api_keys SET last_used_at = sqlc.arg(at), updated_at = now() WHERE id = sqlc.arg(id);

-- name: CreateAPIKey :one
INSERT INTO api_keys (project_id, key_hash, key_prefix, name, expires_at, revoked_at)
VALUES (sqlc.arg(project_id), sqlc.arg(key_hash), sqlc.arg(key_prefix), sqlc.arg(name), sqlc.arg(expires_at), sqlc.arg(revoked_at))
RETURNING *;

-- name: ListAPIKeysByProject :many
SELECT * FROM api_keys
WHERE project_id = sqlc.arg(project_id)
ORDER BY created_at DESC, id DESC;

-- name: ListAPIKeysByPrefix :many
SELECT * FROM api_keys
WHERE project_id = sqlc.arg(project_id) AND key_prefix = sqlc.arg(key_prefix)
ORDER BY created_at DESC, id DESC;

-- name: RevokeAPIKeyByID :execrows
UPDATE api_keys
SET revoked_at = now()
WHERE id = sqlc.arg(id) AND project_id = sqlc.arg(project_id) AND revoked_at IS NULL;

-- name: CountAPIKeysLive :one
SELECT count(*)::int AS count FROM api_keys
WHERE revoked_at IS NULL
  AND (expires_at IS NULL OR expires_at > now())
  AND (sqlc.narg(project_id)::uuid IS NULL OR project_id = sqlc.narg(project_id)::uuid);

-- name: CountAPIKeysRevoked :one
SELECT count(*)::int AS count FROM api_keys
WHERE revoked_at IS NOT NULL
  AND (sqlc.narg(project_id)::uuid IS NULL OR project_id = sqlc.narg(project_id)::uuid);
