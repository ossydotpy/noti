-- name: CreateSubscriberRefreshToken :one
INSERT INTO subscriber_refresh_tokens (
    project_id,
    subscriber_id,
    token_hash,
    expires_at,
    metadata
)
VALUES (
    sqlc.arg(project_id),
    sqlc.arg(subscriber_id),
    sqlc.arg(token_hash),
    sqlc.arg(expires_at)::timestamptz,
    sqlc.arg(metadata)::jsonb
)
RETURNING *;

-- name: RotateSubscriberRefreshToken :one
UPDATE subscriber_refresh_tokens
SET revoked_at = sqlc.arg(now)::timestamptz,
    last_used_at = sqlc.arg(now)::timestamptz
WHERE token_hash = sqlc.arg(token_hash)
  AND revoked_at IS NULL
  AND expires_at > sqlc.arg(now)::timestamptz
  AND EXISTS (
      SELECT 1 FROM subscribers s
      WHERE s.id = subscriber_refresh_tokens.subscriber_id
        AND s.project_id = subscriber_refresh_tokens.project_id
        AND s.is_active
        AND s.archived_at IS NULL
  )
RETURNING *;

-- name: RevokeAllSubscriberRefreshTokens :execrows
UPDATE subscriber_refresh_tokens
SET revoked_at = sqlc.arg(now)::timestamptz
WHERE project_id = sqlc.arg(project_id)
  AND subscriber_id = sqlc.arg(subscriber_id)
  AND revoked_at IS NULL;
