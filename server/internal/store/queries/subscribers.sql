-- name: UpsertSubscriber :one
INSERT INTO subscribers (
    project_id,
    external_id,
    email,
    first_name,
    last_name,
    phone_number,
    timezone,
    locale,
    data,
    is_active
)
VALUES (
    sqlc.arg(project_id),
    sqlc.arg(external_id),
    CASE WHEN sqlc.arg(set_email)::boolean THEN sqlc.narg(email)::text ELSE NULL END,
    CASE WHEN sqlc.arg(set_first_name)::boolean THEN sqlc.narg(first_name)::text ELSE NULL END,
    CASE WHEN sqlc.arg(set_last_name)::boolean THEN sqlc.narg(last_name)::text ELSE NULL END,
    CASE WHEN sqlc.arg(set_phone_number)::boolean THEN sqlc.narg(phone_number)::text ELSE NULL END,
    CASE WHEN sqlc.arg(set_timezone)::boolean THEN sqlc.narg(timezone)::text ELSE 'UTC' END,
    CASE WHEN sqlc.arg(set_locale)::boolean THEN sqlc.narg(locale)::text ELSE '' END,
    CASE WHEN sqlc.arg(set_data)::boolean THEN sqlc.narg(data)::jsonb ELSE '{}'::jsonb END,
    CASE WHEN sqlc.arg(set_is_active)::boolean THEN sqlc.narg(is_active)::boolean ELSE true END
)
ON CONFLICT (project_id, external_id) DO UPDATE SET
    email = CASE WHEN sqlc.arg(set_email)::boolean THEN sqlc.narg(email)::text ELSE subscribers.email END,
    first_name = CASE WHEN sqlc.arg(set_first_name)::boolean THEN sqlc.narg(first_name)::text ELSE subscribers.first_name END,
    last_name = CASE WHEN sqlc.arg(set_last_name)::boolean THEN sqlc.narg(last_name)::text ELSE subscribers.last_name END,
    phone_number = CASE WHEN sqlc.arg(set_phone_number)::boolean THEN sqlc.narg(phone_number)::text ELSE subscribers.phone_number END,
    timezone = CASE WHEN sqlc.arg(set_timezone)::boolean THEN sqlc.narg(timezone)::text ELSE subscribers.timezone END,
    locale = CASE WHEN sqlc.arg(set_locale)::boolean THEN sqlc.narg(locale)::text ELSE subscribers.locale END,
    data = CASE WHEN sqlc.arg(set_data)::boolean THEN sqlc.narg(data)::jsonb ELSE subscribers.data END,
    is_active = CASE WHEN sqlc.arg(set_is_active)::boolean THEN sqlc.narg(is_active)::boolean ELSE subscribers.is_active END,
    updated_at = now()
RETURNING *, (xmax = 0) AS inserted;

-- name: GetSubscriberByID :one
SELECT * FROM subscribers
WHERE id = sqlc.arg(id) AND project_id = sqlc.arg(project_id) AND archived_at IS NULL;

-- name: GetSubscriberByIDIncludingArchived :one
SELECT * FROM subscribers
WHERE id = sqlc.arg(id) AND project_id = sqlc.arg(project_id);

-- name: GetSubscriberByExternalID :one
SELECT * FROM subscribers
WHERE project_id = sqlc.arg(project_id) AND external_id = sqlc.arg(external_id) AND archived_at IS NULL AND is_active;

-- name: GetSubscriberByExternalIDIncludingArchived :one
SELECT * FROM subscribers
WHERE project_id = sqlc.arg(project_id) AND external_id = sqlc.arg(external_id);

-- name: CountSubscribersByProject :one
SELECT count(*)::int AS count FROM subscribers
WHERE archived_at IS NULL
  AND (sqlc.narg(project_id)::uuid IS NULL OR project_id = sqlc.narg(project_id)::uuid);

-- name: ListSubscribersCursor :many
SELECT * FROM subscribers
WHERE project_id = sqlc.arg(project_id)
  AND archived_at IS NULL
  AND (NOT sqlc.arg(has_external_id)::boolean OR lower(external_id) = lower(sqlc.narg(external_id)::text))
  AND (NOT sqlc.arg(has_email)::boolean OR (email IS NOT NULL AND lower(email) = lower(sqlc.narg(email)::text)))
  AND (NOT sqlc.arg(has_phone_number)::boolean OR (phone_number IS NOT NULL AND lower(phone_number) = lower(sqlc.narg(phone_number)::text)))
  AND (NOT sqlc.arg(has_cursor)::boolean OR (created_at, id) < (sqlc.narg(cursor_created_at)::timestamptz, sqlc.narg(cursor_id)::uuid))
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(limit_count)::int;
