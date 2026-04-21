-- name: InsertAuditLog :exec
INSERT INTO audit_log (
    organization_id,
    actor_user_id,
    action,
    entity_type,
    entity_id,
    diff,
    ip,
    user_agent
)
VALUES ($1, $2, $3, $4, $5, $6, $7::inet, $8);

-- name: ListAuditLog :many
SELECT
    id,
    organization_id,
    actor_user_id,
    action,
    entity_type,
    entity_id,
    diff,
    created_at
FROM audit_log
WHERE organization_id = $1
  AND ($2::uuid IS NULL OR actor_user_id = $2)
  AND ($3::text IS NULL OR $3 = '' OR action = $3)
  AND ($4::timestamptz IS NULL OR created_at >= $4)
  AND ($5::timestamptz IS NULL OR created_at <= $5)
ORDER BY created_at DESC
LIMIT $6 OFFSET $7;

-- name: CountAuditLog :one
SELECT COUNT(*)::bigint
FROM audit_log
WHERE organization_id = $1
  AND ($2::uuid IS NULL OR actor_user_id = $2)
  AND ($3::text IS NULL OR $3 = '' OR action = $3)
  AND ($4::timestamptz IS NULL OR created_at >= $4)
  AND ($5::timestamptz IS NULL OR created_at <= $5);
