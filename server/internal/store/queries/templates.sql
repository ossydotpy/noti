-- name: GetTemplateByIDForSend :one
SELECT * FROM templates
WHERE id = sqlc.arg(id) AND project_id = sqlc.arg(project_id) AND is_active = true AND archived_at IS NULL;

-- name: GetLatestTemplateByName :one
SELECT * FROM templates
WHERE name = sqlc.arg(name) AND project_id = sqlc.arg(project_id) AND is_active = true AND archived_at IS NULL
ORDER BY version DESC, created_at DESC
LIMIT 1;

-- name: CreateTemplate :one
INSERT INTO templates (project_id, name, channel, description, content, variables)
VALUES (
    sqlc.arg(project_id),
    sqlc.arg(name),
    sqlc.arg(channel),
    sqlc.narg(description)::text,
    sqlc.arg(content)::jsonb,
    sqlc.arg(variables)::jsonb
)
RETURNING *;

-- name: UpdateTemplateVersioned :one
UPDATE templates
SET channel = sqlc.arg(channel),
    description = sqlc.narg(description)::text,
    content = sqlc.arg(content)::jsonb,
    variables = sqlc.arg(variables)::jsonb,
    version = version + 1
WHERE id = sqlc.arg(id) AND project_id = sqlc.arg(project_id)
RETURNING *;

-- name: ListTemplatesByProject :many
SELECT * FROM templates
WHERE project_id = sqlc.arg(project_id)
ORDER BY name ASC, version DESC, created_at DESC;

-- name: UpdateTemplateDescription :one
UPDATE templates
SET description = sqlc.narg(description)::text
WHERE id = sqlc.arg(id) AND project_id = sqlc.arg(project_id)
RETURNING *;
