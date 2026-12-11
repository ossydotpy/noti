-- name: ListActiveProvidersForChannel :many
SELECT * FROM providers
WHERE project_id = sqlc.arg(project_id) AND channel = sqlc.arg(channel) AND is_active = true
ORDER BY priority ASC, created_at ASC, id ASC;

-- name: GetProviderByID :one
SELECT * FROM providers
WHERE id = sqlc.arg(id) AND project_id = sqlc.arg(project_id);

-- name: GetProviderByNaturalKey :one
SELECT * FROM providers
WHERE project_id = sqlc.arg(project_id) AND provider_type = sqlc.arg(provider_type) AND name = sqlc.arg(name);

-- name: CreateProvider :one
INSERT INTO providers (project_id, provider_type, name, channel, priority, is_active, config, secret_env_refs)
VALUES (
    sqlc.arg(project_id),
    sqlc.arg(provider_type),
    sqlc.arg(name),
    sqlc.arg(channel),
    sqlc.arg(priority)::int,
    sqlc.arg(is_active),
    sqlc.arg(config)::jsonb,
    sqlc.arg(secret_env_refs)::jsonb
)
RETURNING *;

-- name: UpdateProviderByNaturalKey :one
UPDATE providers
SET channel = sqlc.arg(channel),
    priority = sqlc.arg(priority)::int,
    is_active = sqlc.arg(is_active),
    config = sqlc.arg(config)::jsonb,
    secret_env_refs = sqlc.arg(secret_env_refs)::jsonb
WHERE project_id = sqlc.arg(project_id) AND provider_type = sqlc.arg(provider_type) AND name = sqlc.arg(name)
RETURNING *;

-- name: DeleteProvider :execrows
DELETE FROM providers
WHERE project_id = sqlc.arg(project_id) AND provider_type = sqlc.arg(provider_type) AND name = sqlc.arg(name);

-- name: ListProvidersByProject :many
SELECT * FROM providers
WHERE project_id = sqlc.arg(project_id)
ORDER BY provider_type ASC, name ASC;
