-- name: CreateNotification :one
INSERT INTO notifications (
    project_id,
    subscriber_id,
    channels,
    priority,
    status,
    fallback_to_sms,
    title,
    body,
    data_payload,
    image_url,
    scheduled_at,
    template_id,
    in_app_category,
    in_app_action_url,
    in_app_expires_at
)
VALUES (
    sqlc.arg(project_id),
    sqlc.arg(subscriber_id),
    sqlc.arg(channels)::jsonb,
    sqlc.arg(priority),
    sqlc.arg(status),
    sqlc.arg(fallback_to_sms),
    sqlc.narg(title)::text,
    sqlc.narg(body)::text,
    sqlc.arg(data_payload)::jsonb,
    sqlc.narg(image_url)::text,
    sqlc.narg(scheduled_at)::timestamptz,
    sqlc.narg(template_id)::uuid,
    sqlc.narg(in_app_category)::text,
    sqlc.narg(in_app_action_url)::text,
    sqlc.narg(in_app_expires_at)::timestamptz
)
RETURNING *;

-- name: CreateBroadcastNotification :one
INSERT INTO notifications (
    project_id,
    subscriber_id,
    broadcast_id,
    channels,
    priority,
    status,
    fallback_to_sms,
    title,
    body,
    data_payload,
    image_url,
    scheduled_at,
    template_id,
    in_app_category,
    in_app_action_url,
    in_app_expires_at
)
VALUES (
    sqlc.arg(project_id),
    sqlc.arg(subscriber_id),
    sqlc.arg(broadcast_id),
    sqlc.arg(channels)::jsonb,
    sqlc.arg(priority),
    sqlc.arg(status),
    sqlc.arg(fallback_to_sms),
    sqlc.narg(title)::text,
    sqlc.narg(body)::text,
    sqlc.arg(data_payload)::jsonb,
    sqlc.narg(image_url)::text,
    sqlc.narg(scheduled_at)::timestamptz,
    sqlc.narg(template_id)::uuid,
    sqlc.narg(in_app_category)::text,
    sqlc.narg(in_app_action_url)::text,
    sqlc.narg(in_app_expires_at)::timestamptz
)
ON CONFLICT (broadcast_id, subscriber_id) WHERE broadcast_id IS NOT NULL DO NOTHING
RETURNING *;

-- name: GetNotificationByID :one
SELECT * FROM notifications
WHERE id = sqlc.arg(id) AND project_id = sqlc.arg(project_id);

-- name: GetNotificationByIDForUpdate :one
SELECT * FROM notifications
WHERE id = sqlc.arg(id) AND project_id = sqlc.arg(project_id)
FOR UPDATE;

-- name: SetNotificationProcessing :exec
UPDATE notifications
SET status = 'processing', updated_at = now()
WHERE id = sqlc.arg(id) AND project_id = sqlc.arg(project_id);

-- name: UpdateNotificationRollup :exec
UPDATE notifications
SET status = sqlc.arg(status),
    delivery_count = sqlc.arg(delivery_count)::int,
    success_count = sqlc.arg(success_count)::int,
    failure_count = sqlc.arg(failure_count)::int,
    completed_at = sqlc.narg(completed_at)::timestamptz,
    updated_at = now()
WHERE id = sqlc.arg(id) AND project_id = sqlc.arg(project_id);

-- name: ClaimDueScheduledNotifications :many
SELECT id, project_id FROM notifications
WHERE status = 'scheduled'
  AND scheduled_at IS NOT NULL
  AND scheduled_at <= now()
ORDER BY scheduled_at ASC, id ASC
LIMIT 500
FOR UPDATE SKIP LOCKED;

-- name: SetNotificationPending :execrows
UPDATE notifications
SET status = 'pending', updated_at = now()
WHERE id = sqlc.arg(id) AND project_id = sqlc.arg(project_id) AND status = 'scheduled';

-- name: ListDeliveriesByNotification :many
SELECT * FROM deliveries
WHERE notification_id = sqlc.arg(notification_id) AND project_id = sqlc.arg(project_id)
ORDER BY created_at ASC, id ASC;

-- name: DeliveryStatusCounts :many
SELECT status, count(*)::int AS count FROM deliveries
WHERE notification_id = sqlc.arg(notification_id) AND project_id = sqlc.arg(project_id)
GROUP BY status;

-- name: NotificationStatusCounts :many
SELECT status, count(*)::int AS count FROM notifications
WHERE (sqlc.narg(project_id)::uuid IS NULL OR project_id = sqlc.narg(project_id)::uuid)
GROUP BY status
ORDER BY status ASC;

-- name: CountFailedDeliveries :one
SELECT count(*)::int AS count FROM deliveries
WHERE status = 'failed'
  AND (sqlc.narg(project_id)::uuid IS NULL OR project_id = sqlc.narg(project_id)::uuid);
