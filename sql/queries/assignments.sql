-- name: CreateAssignment :one
INSERT INTO subscription_user_assignments (subscription_id, user_id, seat_count)
VALUES ($1, $2, $3)
RETURNING *;

-- name: RevokeAssignment :exec
UPDATE subscription_user_assignments
SET revoked_at = now()
WHERE id = $1
  AND subscription_id = $2
  AND revoked_at IS NULL;

-- name: GetAssignmentByID :one
SELECT *
FROM subscription_user_assignments
WHERE id = $1
  AND subscription_id = $2
  AND revoked_at IS NULL;

-- name: ListUserActiveAssignments :many
SELECT
    sua.id,
    sua.subscription_id,
    s.name AS subscription_name,
    s.status AS subscription_status,
    s.next_payment_on,
    s.cost_amount,
    s.cost_currency,
    s.billing_cycle,
    sua.seat_count,
    sua.assigned_at
FROM subscription_user_assignments sua
INNER JOIN subscriptions s ON s.id = sua.subscription_id
WHERE sua.user_id = $1
  AND sua.revoked_at IS NULL
  AND s.deleted_at IS NULL
ORDER BY sua.assigned_at DESC;

-- name: ListOrganizationActiveAssignments :many
SELECT
    sua.id,
    sua.subscription_id,
    s.name AS subscription_name,
    s.status AS subscription_status,
    s.next_payment_on,
    s.cost_amount,
    s.cost_currency,
    s.billing_cycle,
    u.id AS user_id,
    u.full_name,
    u.email::text AS email,
    d.name AS department_name,
    sua.seat_count,
    sua.assigned_at
FROM subscription_user_assignments sua
INNER JOIN subscriptions s ON s.id = sua.subscription_id
INNER JOIN users u ON u.id = sua.user_id
LEFT JOIN departments d ON d.id = u.department_id
WHERE s.organization_id = $1
  AND sua.revoked_at IS NULL
  AND s.deleted_at IS NULL
  AND u.deleted_at IS NULL
ORDER BY s.name, u.full_name;
