-- name: UpsertDevice :one
INSERT INTO devices (project_id, subscriber_id, push_token, platform)
VALUES (sqlc.arg(project_id), sqlc.arg(subscriber_id), sqlc.arg(push_token), sqlc.arg(platform))
ON CONFLICT (project_id, push_token) DO UPDATE SET
    subscriber_id = EXCLUDED.subscriber_id,
    platform = EXCLUDED.platform,
    is_active = true,
    archived_at = NULL,
    updated_at = now()
RETURNING *, (xmax = 0) AS inserted;

-- name: GetDeviceByID :one
SELECT * FROM devices
WHERE id = sqlc.arg(id) AND project_id = sqlc.arg(project_id);

-- name: ListDevicesBySubscriber :many
SELECT * FROM devices
WHERE subscriber_id = sqlc.arg(subscriber_id) AND project_id = sqlc.arg(project_id) AND archived_at IS NULL
ORDER BY created_at ASC, id ASC;

-- name: ListActiveDevicesBySubscriber :many
SELECT * FROM devices
WHERE subscriber_id = sqlc.arg(subscriber_id) AND project_id = sqlc.arg(project_id) AND archived_at IS NULL AND is_active = true
ORDER BY created_at ASC, id ASC;

-- name: DeactivateDevice :one
UPDATE devices
SET is_active = false, archived_at = now(), updated_at = now()
WHERE id = sqlc.arg(id) AND project_id = sqlc.arg(project_id)
RETURNING *;

-- name: SoftDeleteDevice :one
UPDATE devices
SET archived_at = now(), is_active = false, updated_at = now()
WHERE id = sqlc.arg(id) AND project_id = sqlc.arg(project_id) AND archived_at IS NULL
RETURNING *;
