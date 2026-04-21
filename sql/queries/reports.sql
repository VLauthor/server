-- name: ReportSpendByCategory :many
SELECT sc.name, SUM(s.cost_amount)::numeric AS value
FROM subscriptions s
INNER JOIN subscription_categories sc ON sc.id = s.category_id
WHERE s.organization_id = $1
  AND s.deleted_at IS NULL
  AND s.next_payment_on >= $2::date
  AND s.next_payment_on <= $3::date
GROUP BY sc.name
ORDER BY value DESC;

-- name: ReportSpendByDepartment :many
SELECT d.name, SUM(s.cost_amount)::numeric AS value
FROM subscriptions s
INNER JOIN departments d ON d.id = s.owner_department_id
WHERE s.organization_id = $1
  AND s.deleted_at IS NULL
  AND s.next_payment_on >= $2::date
  AND s.next_payment_on <= $3::date
GROUP BY d.name
ORDER BY value DESC;

-- name: ReportMonthlyTotals :many
SELECT
    to_char(date_trunc('month', s.next_payment_on), 'YYYY-MM') AS month,
    SUM(s.cost_amount)::numeric AS value
FROM subscriptions s
WHERE s.organization_id = $1
  AND s.deleted_at IS NULL
  AND s.next_payment_on >= $2::date
  AND s.next_payment_on <= $3::date
GROUP BY 1
ORDER BY 1;

-- name: ReportTotalSpend :one
SELECT COALESCE(SUM(s.cost_amount), 0::numeric)::numeric AS total
FROM subscriptions s
WHERE s.organization_id = $1
  AND s.deleted_at IS NULL
  AND s.next_payment_on >= $2::date
  AND s.next_payment_on <= $3::date;
