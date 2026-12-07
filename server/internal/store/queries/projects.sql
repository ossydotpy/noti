-- name: CreateProject :one
INSERT INTO projects (name, slug)
VALUES (sqlc.arg(name), sqlc.arg(slug))
RETURNING *;

-- name: GetProjectBySlug :one
SELECT * FROM projects WHERE slug = sqlc.arg(slug);

-- name: ListProjects :many
SELECT * FROM projects ORDER BY slug ASC;

-- name: CountProjects :one
SELECT count(*)::int AS count FROM projects;

-- name: UpdateProjectName :one
UPDATE projects SET name = sqlc.arg(name) WHERE id = sqlc.arg(id) RETURNING *;
