-- name: InsertIdempotencyClaim :one
INSERT INTO idempotency_keys (project_id, key, request_hash, expires_at)
VALUES (sqlc.arg(project_id), sqlc.arg(key), sqlc.arg(request_hash), sqlc.arg(expires_at))
ON CONFLICT (project_id, key) DO NOTHING
RETURNING *;

-- name: GetIdempotencyClaim :one
SELECT * FROM idempotency_keys
WHERE project_id = sqlc.arg(project_id) AND key = sqlc.arg(key);

-- name: CompleteIdempotencyClaim :one
UPDATE idempotency_keys
SET response_status = sqlc.arg(response_status), response_body = sqlc.arg(response_body)
WHERE project_id = sqlc.arg(project_id) AND key = sqlc.arg(key)
RETURNING *;

-- name: DeleteIdempotencyClaim :exec
DELETE FROM idempotency_keys
WHERE project_id = sqlc.arg(project_id) AND key = sqlc.arg(key);

-- name: DeleteExpiredIdempotencyKeys :execrows
DELETE FROM idempotency_keys
WHERE expires_at <= now();
