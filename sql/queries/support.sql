-- name: CreatePasswordSupportRequest :one
INSERT INTO password_support_requests (
    organization_id,
    user_id,
    requested_email,
    message,
    status
)
VALUES ($1, $2, $3, $4, 'new')
RETURNING *;

-- name: CountPasswordSupportRequests :one
SELECT COUNT(*)::bigint
FROM password_support_requests psr
WHERE psr.organization_id = $1
  AND ($2::text = '' OR psr.status = $2)
  AND ($3::text = '' OR psr.requested_email::text ILIKE '%' || $3 || '%');

-- name: ListPasswordSupportRequests :many
SELECT
    psr.id,
    psr.organization_id,
    psr.user_id,
    psr.requested_email::text AS requested_email,
    psr.message,
    psr.status,
    psr.processed_by,
    psr.processed_at,
    psr.created_at,
    psr.updated_at,
    u.full_name AS user_full_name
FROM password_support_requests psr
LEFT JOIN users u ON u.id = psr.user_id
WHERE psr.organization_id = $1
  AND ($2::text = '' OR psr.status = $2)
  AND ($3::text = '' OR psr.requested_email::text ILIKE '%' || $3 || '%')
ORDER BY
    CASE WHEN $4 = 'createdAt' AND $5 = 'asc' THEN psr.created_at END ASC NULLS LAST,
    CASE WHEN $4 = 'createdAt' AND $5 = 'desc' THEN psr.created_at END DESC NULLS LAST,
    CASE WHEN $4 = 'status' AND $5 = 'asc' THEN psr.status END ASC NULLS LAST,
    CASE WHEN $4 = 'status' AND $5 = 'desc' THEN psr.status END DESC NULLS LAST,
    psr.created_at DESC
LIMIT $6 OFFSET $7;

-- name: GetPasswordSupportRequestByID :one
SELECT *
FROM password_support_requests
WHERE id = $1
  AND organization_id = $2;

-- name: UpdatePasswordSupportRequestStatus :one
UPDATE password_support_requests
SET
    status = $3,
    processed_by = $4,
    processed_at = $5,
    updated_at = now()
WHERE id = $1
  AND organization_id = $2
RETURNING *;
