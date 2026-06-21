-- name: ListNotifications :many
SELECT id, kind, title, read_at, created_at
FROM notifications
WHERE user_id = $1
  AND ($2::bool = false OR read_at IS NULL)
ORDER BY created_at DESC
LIMIT $3 OFFSET $4;

-- name: CountNotifications :one
SELECT COUNT(*)::bigint
FROM notifications
WHERE user_id = $1
  AND ($2::bool = false OR read_at IS NULL);

-- name: MarkNotificationRead :one
UPDATE notifications
SET read_at = now()
WHERE id = $1
  AND user_id = $2
RETURNING id, read_at;

-- name: CreateNotification :one
INSERT INTO notifications (organization_id, user_id, kind, title, body, payload)
SELECT
    sqlc.arg(organization_id)::uuid,
    u.id,
    sqlc.arg(kind)::text,
    sqlc.arg(title)::text,
    sqlc.arg(body)::text,
    sqlc.arg(payload)::jsonb
FROM users u
WHERE u.id = sqlc.arg(user_id)::uuid
  AND u.organization_id = sqlc.arg(organization_id)::uuid
  AND u.deleted_at IS NULL
RETURNING id;

-- name: GetNotificationSettings :one
SELECT *
FROM user_notification_settings
WHERE user_id = $1;

-- name: UpsertNotificationSettings :one
INSERT INTO user_notification_settings (user_id, reminder_days, email_enabled)
VALUES ($1, $2, $3)
ON CONFLICT (user_id) DO UPDATE
SET
    reminder_days = EXCLUDED.reminder_days,
    email_enabled = EXCLUDED.email_enabled
RETURNING *;
