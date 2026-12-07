-- name: CreateDelivery :one
INSERT INTO deliveries (
    project_id,
    notification_id,
    subscriber_id,
    device_id,
    channel,
    target_address,
    status,
    provider_id,
    provider_msg_id,
    error_code,
    error_message,
    retry_count,
    sent_at,
    delivered_at,
    failed_at
)
VALUES (
    sqlc.arg(project_id),
    sqlc.arg(notification_id),
    sqlc.arg(subscriber_id),
    sqlc.narg(device_id)::uuid,
    sqlc.arg(channel),
    sqlc.narg(target_address)::text,
    sqlc.arg(status),
    sqlc.narg(provider_id)::uuid,
    sqlc.narg(provider_msg_id)::text,
    sqlc.narg(error_code)::text,
    sqlc.narg(error_message)::text,
    sqlc.arg(retry_count)::int,
    sqlc.narg(sent_at)::timestamptz,
    sqlc.narg(delivered_at)::timestamptz,
    sqlc.narg(failed_at)::timestamptz
)
RETURNING *;

-- name: GetDeliveryByID :one
SELECT * FROM deliveries
WHERE id = sqlc.arg(id) AND project_id = sqlc.arg(project_id);

-- name: MarkDeliverySent :one
UPDATE deliveries
SET status = 'sent',
    sent_at = sqlc.narg(sent_at)::timestamptz,
    provider_msg_id = sqlc.narg(provider_msg_id)::text,
    error_code = NULL,
    error_message = NULL,
    updated_at = now()
WHERE id = sqlc.arg(id) AND project_id = sqlc.arg(project_id)
RETURNING *;

-- name: MarkDeliveryFailed :one
UPDATE deliveries
SET status = 'failed',
    provider_msg_id = sqlc.narg(provider_msg_id)::text,
    error_code = sqlc.narg(error_code)::text,
    error_message = sqlc.narg(error_message)::text,
    failed_at = sqlc.narg(failed_at)::timestamptz,
    retry_count = sqlc.arg(retry_count)::int,
    updated_at = now()
WHERE id = sqlc.arg(id) AND project_id = sqlc.arg(project_id)
RETURNING *;

-- name: UpdateDeliveryRetryCount :one
UPDATE deliveries
SET retry_count = sqlc.arg(retry_count)::int,
    updated_at = now()
WHERE id = sqlc.arg(id) AND project_id = sqlc.arg(project_id)
RETURNING *;
