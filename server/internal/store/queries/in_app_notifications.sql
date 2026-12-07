-- name: CreateInAppNotification :one
INSERT INTO in_app_notifications (
    project_id,
    subscriber_id,
    notification_id,
    title,
    body,
    data_payload,
    category,
    action_url,
    image_url,
    expires_at
)
VALUES (
    sqlc.arg(project_id),
    sqlc.arg(subscriber_id),
    sqlc.arg(notification_id),
    sqlc.arg(title),
    sqlc.arg(body),
    sqlc.arg(data_payload)::jsonb,
    sqlc.arg(category),
    sqlc.narg(action_url)::text,
    sqlc.narg(image_url)::text,
    sqlc.narg(expires_at)::timestamptz
)
RETURNING *;

-- name: ListInAppFeed :many
SELECT * FROM in_app_notifications
WHERE project_id = sqlc.arg(project_id)
  AND subscriber_id = sqlc.arg(subscriber_id)
  AND archived_at IS NULL
  AND (expires_at IS NULL OR expires_at > sqlc.arg(now)::timestamptz)
  AND (NOT sqlc.arg(has_read)::boolean OR (read_at IS NOT NULL) = sqlc.narg(read)::boolean)
  AND (NOT sqlc.arg(has_cursor)::boolean OR (created_at, id) < (sqlc.narg(cursor_created_at)::timestamptz, sqlc.narg(cursor_id)::uuid))
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(limit_count)::int;

-- name: CountUnreadInApp :one
SELECT count(*)::int AS count FROM in_app_notifications
WHERE project_id = sqlc.arg(project_id)
  AND subscriber_id = sqlc.arg(subscriber_id)
  AND read_at IS NULL
  AND archived_at IS NULL
  AND (expires_at IS NULL OR expires_at > sqlc.arg(now)::timestamptz);

-- name: GetInAppByIDForSubscriber :one
SELECT * FROM in_app_notifications
WHERE id = sqlc.arg(id)
  AND project_id = sqlc.arg(project_id)
  AND subscriber_id = sqlc.arg(subscriber_id)
  AND archived_at IS NULL;

-- name: MarkInAppRead :one
UPDATE in_app_notifications
SET read_at = COALESCE(read_at, sqlc.arg(now)::timestamptz),
    seen_at = COALESCE(seen_at, sqlc.arg(now)::timestamptz)
WHERE id = sqlc.arg(id)
  AND project_id = sqlc.arg(project_id)
  AND subscriber_id = sqlc.arg(subscriber_id)
  AND archived_at IS NULL
RETURNING *;

-- name: ArchiveExpiredInAppNotifications :execrows
UPDATE in_app_notifications
SET archived_at = now()
WHERE archived_at IS NULL
  AND ((expires_at IS NOT NULL AND expires_at < now())
       OR (expires_at IS NULL AND created_at < now() - make_interval(days => sqlc.arg(days)::int)));
