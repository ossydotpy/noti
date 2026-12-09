-- name: GetTopicBySlug :one
SELECT * FROM topics
WHERE project_id = sqlc.arg(project_id) AND slug = sqlc.arg(slug);

-- name: ListTopicRecipients :many
SELECT s.* FROM topic_subscriptions ts
JOIN subscribers s ON s.id = ts.subscriber_id
WHERE ts.project_id = sqlc.arg(project_id)
  AND ts.topic_id = sqlc.arg(topic_id)
  AND ts.unsubscribed_at IS NULL
  AND s.archived_at IS NULL
  AND s.is_active
ORDER BY s.created_at ASC, s.id ASC;

-- name: GetActiveTopicBySlug :one
SELECT * FROM topics
WHERE project_id = sqlc.arg(project_id) AND slug = sqlc.arg(slug) AND is_active;

-- name: ListSubscriberTopics :many
SELECT t.* FROM topics t
JOIN topic_subscriptions ts ON ts.topic_id = t.id AND ts.project_id = t.project_id
WHERE t.project_id = sqlc.arg(project_id)
  AND ts.subscriber_id = sqlc.arg(subscriber_id)
  AND ts.unsubscribed_at IS NULL
  AND t.is_active
  AND (NOT sqlc.arg(has_cursor)::boolean OR (t.created_at, t.id) < (sqlc.narg(cursor_created_at)::timestamptz, sqlc.narg(cursor_id)::uuid))
ORDER BY t.created_at DESC, t.id DESC
LIMIT sqlc.arg(limit_count)::int;

-- name: GetTopicSubscription :one
SELECT * FROM topic_subscriptions
WHERE project_id = sqlc.arg(project_id)
  AND topic_id = sqlc.arg(topic_id)
  AND subscriber_id = sqlc.arg(subscriber_id);

-- name: CreateTopicSubscription :one
INSERT INTO topic_subscriptions (
    project_id,
    topic_id,
    subscriber_id,
    source,
    metadata
)
VALUES (
    sqlc.arg(project_id),
    sqlc.arg(topic_id),
    sqlc.arg(subscriber_id),
    sqlc.arg(source),
    sqlc.arg(metadata)::jsonb
)
RETURNING *;

-- name: ReactivateTopicSubscription :one
UPDATE topic_subscriptions
SET unsubscribed_at = NULL,
    source = sqlc.arg(source),
    metadata = sqlc.arg(metadata)::jsonb
WHERE id = sqlc.arg(id) AND project_id = sqlc.arg(project_id)
RETURNING *;

-- name: UnsubscribeTopicSubscription :one
UPDATE topic_subscriptions
SET unsubscribed_at = sqlc.arg(now)::timestamptz
WHERE project_id = sqlc.arg(project_id)
  AND topic_id = sqlc.arg(topic_id)
  AND subscriber_id = sqlc.arg(subscriber_id)
  AND unsubscribed_at IS NULL
RETURNING *;

-- name: RecomputeTopicSubscriberCount :exec
UPDATE topics
SET subscriber_count = (SELECT COUNT(*)::int FROM topic_subscriptions WHERE topic_id = topics.id AND project_id = topics.project_id AND unsubscribed_at IS NULL)
WHERE topics.id = sqlc.arg(id) AND topics.project_id = sqlc.arg(project_id);

-- name: GetTopicByNaturalKey :one
SELECT * FROM topics
WHERE project_id = sqlc.arg(project_id) AND slug = sqlc.arg(slug);

-- name: CreateTopic :one
INSERT INTO topics (project_id, slug, name, description, is_active)
VALUES (
    sqlc.arg(project_id),
    sqlc.arg(slug),
    sqlc.arg(name),
    sqlc.narg(description)::text,
    sqlc.arg(is_active)
)
RETURNING *;

-- name: UpdateTopicByNaturalKey :one
UPDATE topics
SET name = sqlc.arg(name),
    description = sqlc.narg(description)::text,
    is_active = sqlc.arg(is_active)
WHERE project_id = sqlc.arg(project_id) AND slug = sqlc.arg(slug)
RETURNING *;

-- name: ListTopicsByProject :many
SELECT * FROM topics
WHERE project_id = sqlc.arg(project_id)
ORDER BY slug ASC;
