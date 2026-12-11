-- name: CreateBroadcast :one
INSERT INTO broadcasts (
    project_id,
    admin_key_id,
    audience_type,
    channels,
    priority,
    fallback_to_sms,
    title,
    body,
    data_payload,
    image_url,
    template_id,
    template_variables,
    scheduled_at,
    in_app_category,
    in_app_action_url,
    in_app_expires_at,
    expected_count
)
VALUES (
    sqlc.arg(project_id),
    sqlc.narg(admin_key_id),
    sqlc.arg(audience_type),
    sqlc.arg(channels)::jsonb,
    sqlc.arg(priority),
    sqlc.arg(fallback_to_sms),
    sqlc.narg(title)::text,
    sqlc.narg(body)::text,
    sqlc.arg(data_payload)::jsonb,
    sqlc.narg(image_url)::text,
    sqlc.narg(template_id)::uuid,
    sqlc.arg(template_variables)::jsonb,
    sqlc.narg(scheduled_at)::timestamptz,
    sqlc.narg(in_app_category)::text,
    sqlc.narg(in_app_action_url)::text,
    sqlc.narg(in_app_expires_at)::timestamptz,
    sqlc.arg(expected_count)::int
)
RETURNING *;

-- name: GetBroadcastByID :one
SELECT * FROM broadcasts
WHERE id = sqlc.arg(id) AND project_id = sqlc.arg(project_id);

-- name: GetBroadcastByIDForUpdate :one
SELECT * FROM broadcasts
WHERE id = sqlc.arg(id) AND project_id = sqlc.arg(project_id)
FOR UPDATE;

-- name: CountBroadcastRecipientsAll :one
SELECT count(*)::int AS count FROM subscribers s
WHERE s.project_id = sqlc.arg(project_id)
  AND s.is_active
  AND (sqlc.narg(audience_cutoff_at)::timestamptz IS NULL OR s.created_at <= sqlc.narg(audience_cutoff_at)::timestamptz)
  AND (
    sqlc.arg(has_in_app)::boolean
    OR (sqlc.arg(has_sms)::boolean AND s.phone_number IS NOT NULL AND s.phone_number <> '')
    OR (sqlc.arg(has_push)::boolean AND EXISTS (SELECT 1 FROM devices d WHERE d.project_id = s.project_id AND d.subscriber_id = s.id AND d.is_active))
  );

-- name: ListBroadcastRecipientsAllBatch :many
SELECT s.* FROM subscribers s
WHERE s.project_id = sqlc.arg(project_id)
  AND s.is_active
  AND s.created_at <= sqlc.arg(audience_cutoff_at)::timestamptz
  AND (
    sqlc.arg(has_in_app)::boolean
    OR (sqlc.arg(has_sms)::boolean AND s.phone_number IS NOT NULL AND s.phone_number <> '')
    OR (sqlc.arg(has_push)::boolean AND EXISTS (SELECT 1 FROM devices d WHERE d.project_id = s.project_id AND d.subscriber_id = s.id AND d.is_active))
  )
  AND (NOT sqlc.arg(has_cursor)::boolean OR (s.created_at, s.id) > (sqlc.narg(cursor_created_at)::timestamptz, sqlc.narg(cursor_id)::uuid))
ORDER BY s.created_at ASC, s.id ASC
LIMIT sqlc.arg(batch_size)::int;

-- name: UpdateBroadcastProgress :one
UPDATE broadcasts
SET status = sqlc.arg(status),
    expected_count = sqlc.arg(expected_count)::int,
    created_count = created_count + sqlc.arg(created_delta)::int,
    cursor_created_at = sqlc.narg(cursor_created_at)::timestamptz,
    cursor_id = sqlc.narg(cursor_id)::uuid,
    audience_cutoff_at = sqlc.narg(audience_cutoff_at)::timestamptz,
    completed_at = sqlc.narg(completed_at)::timestamptz,
    updated_at = now()
WHERE id = sqlc.arg(id) AND project_id = sqlc.arg(project_id)
RETURNING *;

-- name: CancelBroadcast :one
UPDATE broadcasts
SET status = 'cancelled',
    completed_at = now(),
    updated_at = now()
WHERE id = sqlc.arg(id) AND project_id = sqlc.arg(project_id)
  AND status IN ('pending', 'fanning_out')
RETURNING *;

-- name: MarkBroadcastFailed :exec
UPDATE broadcasts
SET status = 'failed',
    completed_at = now(),
    updated_at = now()
WHERE id = sqlc.arg(id) AND project_id = sqlc.arg(project_id)
  AND status IN ('pending', 'fanning_out');

-- name: ListStuckBroadcasts :many
SELECT * FROM broadcasts
WHERE status IN ('pending', 'fanning_out')
  AND (scheduled_at IS NULL OR scheduled_at <= sqlc.arg(stuck_before)::timestamptz)
  AND updated_at < sqlc.arg(stuck_before)::timestamptz
  AND NOT EXISTS (
    SELECT 1 FROM river_job j
    WHERE j.kind = 'broadcast_fan_out'
      AND j.args->>'broadcast_id' = broadcasts.id::text
      AND j.state IN ('available', 'running', 'scheduled', 'retryable')
  )
ORDER BY updated_at ASC, id ASC
LIMIT sqlc.arg(limit_count)::int;

-- name: ListBroadcastsCursor :many
SELECT * FROM broadcasts
WHERE project_id = sqlc.arg(project_id)
  AND (NOT sqlc.arg(has_cursor)::boolean OR (created_at, id) < (sqlc.narg(cursor_created_at)::timestamptz, sqlc.narg(cursor_id)::uuid))
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(limit_count)::int;

-- name: ListAdminBroadcastsCursor :many
SELECT sqlc.embed(b), ak.name AS admin_key_name
FROM broadcasts b
LEFT JOIN admin_keys ak ON ak.id = b.admin_key_id
WHERE b.project_id = sqlc.arg(project_id)
  AND (NOT sqlc.arg(has_cursor)::boolean OR (b.created_at, b.id) < (sqlc.narg(cursor_created_at)::timestamptz, sqlc.narg(cursor_id)::uuid))
ORDER BY b.created_at DESC, b.id DESC
LIMIT sqlc.arg(limit_count)::int;

-- name: GetAdminBroadcastByID :one
SELECT sqlc.embed(b), ak.name AS admin_key_name
FROM broadcasts b
LEFT JOIN admin_keys ak ON ak.id = b.admin_key_id
WHERE b.id = sqlc.arg(id) AND b.project_id = sqlc.arg(project_id);
