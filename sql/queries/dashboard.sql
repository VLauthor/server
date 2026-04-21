-- name: DashboardActiveSubscriptions :one
SELECT COUNT(*)::bigint
FROM subscriptions
WHERE organization_id = $1
  AND deleted_at IS NULL
  AND status NOT IN ('inactive', 'cancelled');

-- name: DashboardMonthlySpend :one
SELECT COALESCE(
    SUM(cost_amount),
    0::numeric
)::numeric AS monthly_spend,
    MIN(cost_currency)::bpchar(3) AS currency
FROM subscriptions
WHERE organization_id = $1
  AND deleted_at IS NULL
  AND status NOT IN ('inactive', 'cancelled');

-- name: DashboardExpiringCounts :one
SELECT
    COUNT(*) FILTER (
        WHERE next_payment_on >= CURRENT_DATE
            AND next_payment_on <= CURRENT_DATE + 30
    )::bigint AS cnt_30,
    COUNT(*) FILTER (
        WHERE next_payment_on >= CURRENT_DATE
            AND next_payment_on <= CURRENT_DATE + 90
    )::bigint AS cnt_90
FROM subscriptions
WHERE organization_id = $1
  AND deleted_at IS NULL
  AND status NOT IN ('inactive', 'cancelled');

-- name: DashboardUpcomingRenewals :many
SELECT id, name, next_payment_on, cost_amount, cost_currency
FROM subscriptions
WHERE organization_id = $1
  AND deleted_at IS NULL
  AND status NOT IN ('inactive', 'cancelled')
ORDER BY next_payment_on ASC
LIMIT $2;

-- name: DashboardRecentChanges :many
SELECT id, action AS text_action, diff, created_at
FROM audit_log
WHERE organization_id = $1
  AND action IN (
      'subscription.create',
      'subscription.update',
      'subscription.delete',
      'assignment.create',
      'assignment.revoke'
  )
ORDER BY created_at DESC
LIMIT $2;
