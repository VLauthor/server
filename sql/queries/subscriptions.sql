-- name: ListSubscriptions :many
SELECT
    s.id,
    s.name,
    sc.name AS category_name,
    s.status,
    d.name AS department_name,
    s.cost_amount,
    s.cost_currency,
    s.billing_cycle,
    s.next_payment_on
FROM subscriptions s
INNER JOIN subscription_categories sc ON sc.id = s.category_id
LEFT JOIN departments d ON d.id = s.owner_department_id
WHERE s.organization_id = $1
  AND s.deleted_at IS NULL
  AND ($2::text = 'all' OR s.status = $2)
  AND ($3::text = '' OR s.name ILIKE '%' || $3 || '%')
  AND ($4::uuid IS NULL OR s.category_id = $4)
  AND ($5::uuid IS NULL OR s.owner_department_id = $5)
ORDER BY
    CASE WHEN $6 = 'name' AND $7 = 'asc' THEN s.name END ASC NULLS LAST,
    CASE WHEN $6 = 'name' AND $7 = 'desc' THEN s.name END DESC NULLS LAST,
    CASE WHEN $6 = 'nextPaymentOn' AND $7 = 'asc' THEN s.next_payment_on END ASC NULLS LAST,
    CASE WHEN $6 = 'nextPaymentOn' AND $7 = 'desc' THEN s.next_payment_on END DESC NULLS LAST,
    CASE WHEN $6 = 'cost' AND $7 = 'asc' THEN s.cost_amount END ASC NULLS LAST,
    CASE WHEN $6 = 'cost' AND $7 = 'desc' THEN s.cost_amount END DESC NULLS LAST,
    s.id
LIMIT $8 OFFSET $9;

-- name: CountSubscriptions :one
SELECT COUNT(*)::bigint
FROM subscriptions s
WHERE s.organization_id = $1
  AND s.deleted_at IS NULL
  AND ($2::text = 'all' OR s.status = $2)
  AND ($3::text = '' OR s.name ILIKE '%' || $3 || '%')
  AND ($4::uuid IS NULL OR s.category_id = $4)
  AND ($5::uuid IS NULL OR s.owner_department_id = $5);

-- name: GetSubscriptionByID :one
SELECT *
FROM subscriptions
WHERE id = $1
  AND organization_id = $2
  AND deleted_at IS NULL;

-- name: GetSubscriptionDetail :one
SELECT
    s.id,
    s.name,
    s.status,
    s.billing_cycle,
    s.cost_amount,
    s.cost_currency,
    s.next_payment_on,
    sc.id AS category_id,
    sc.name AS category_name,
    d.id AS department_id,
    d.name AS department_name
FROM subscriptions s
INNER JOIN subscription_categories sc ON sc.id = s.category_id
LEFT JOIN departments d ON d.id = s.owner_department_id
WHERE s.id = $1
  AND s.organization_id = $2
  AND s.deleted_at IS NULL;

-- name: ListSubscriptionAssignedUsers :many
SELECT u.id, u.full_name, u.email::text AS email
FROM subscription_user_assignments sua
INNER JOIN users u ON u.id = sua.user_id
WHERE sua.subscription_id = $1
  AND sua.revoked_at IS NULL
  AND u.deleted_at IS NULL;

-- name: ListSubscriptionPayments :many
SELECT id, amount, currency, paid_on
FROM subscription_payments
WHERE subscription_id = $1
ORDER BY paid_on DESC;

-- name: ListSubscriptionDocuments :many
SELECT id, type, title, file_url
FROM subscription_documents
WHERE subscription_id = $1
ORDER BY created_at DESC;

-- name: CreateSubscription :one
INSERT INTO subscriptions (
    organization_id,
    category_id,
    name,
    vendor,
    status,
    billing_cycle,
    cost_amount,
    cost_currency,
    next_payment_on,
    renewal_reminder_days,
    owner_department_id,
    metadata
)
VALUES (
    $1,
    $2,
    $3,
    $4,
    $5,
    $6,
    $7,
    $8,
    $9,
    $10,
    $11,
    $12
)
RETURNING *;

-- name: UpdateSubscription :one
UPDATE subscriptions
SET
    category_id = $3,
    name = $4,
    vendor = $5,
    status = $6,
    billing_cycle = $7,
    cost_amount = $8,
    cost_currency = $9,
    next_payment_on = $10,
    renewal_reminder_days = $11,
    owner_department_id = $12,
    metadata = $13,
    updated_at = now()
WHERE id = $1
  AND organization_id = $2
  AND deleted_at IS NULL
RETURNING *;

-- name: UpdateSubscriptionNextPaymentByDuration :one
UPDATE subscriptions
SET
    next_payment_on = CURRENT_DATE + $3::integer,
    updated_at = now()
WHERE id = $1
  AND organization_id = $2
  AND deleted_at IS NULL
RETURNING *;

-- name: SoftDeleteSubscription :exec
UPDATE subscriptions
SET deleted_at = now(), updated_at = now()
WHERE id = $1
  AND organization_id = $2;

-- name: ListMySubscriptions :many
SELECT
    s.id,
    s.name,
    s.status,
    s.next_payment_on,
    subscription_days_until_renewal(s.id)::int AS days_until_renewal
FROM subscription_user_assignments sua
INNER JOIN subscriptions s ON s.id = sua.subscription_id
WHERE sua.user_id = $1
  AND sua.revoked_at IS NULL
  AND s.deleted_at IS NULL
ORDER BY s.next_payment_on ASC;

-- name: RefreshSubscriptionStatus :one
SELECT refresh_subscription_status($1) AS new_status;
