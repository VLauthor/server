-- name: GetUserByID :one
SELECT *
FROM users
WHERE id = $1
  AND deleted_at IS NULL;

-- name: GetMeProfile :one
SELECT
    u.id,
    u.email::text AS email,
    u.full_name,
    u.locale,
    u.timezone,
    u.organization_id,
    u.department_id,
    o.id AS org_id,
    o.name AS org_name,
    o.slug AS org_slug,
    o.default_currency AS org_default_currency,
    d.name AS department_name
FROM users u
INNER JOIN organizations o ON o.id = u.organization_id
LEFT JOIN departments d ON d.id = u.department_id
WHERE u.id = $1
  AND u.deleted_at IS NULL;

-- name: UpdateUserProfile :one
UPDATE users
SET
    full_name = $2,
    locale = $3,
    timezone = $4,
    updated_at = now()
WHERE id = $1
  AND deleted_at IS NULL
RETURNING *;

-- name: ListEmployees :many
SELECT
    u.id,
    u.full_name,
    u.email::text AS email,
    d.name AS department_name,
    MIN(r.name) AS role_name,
    MIN(r.code) AS role_code,
    COUNT(DISTINCT sua.id) FILTER (WHERE sua.revoked_at IS NULL) AS subscriptions_count
FROM users u
LEFT JOIN departments d ON d.id = u.department_id
LEFT JOIN user_roles ur ON ur.user_id = u.id
LEFT JOIN roles r ON r.id = ur.role_id
LEFT JOIN subscription_user_assignments sua ON sua.user_id = u.id
WHERE u.organization_id = $1
  AND u.deleted_at IS NULL
  AND ($2::uuid IS NULL OR u.department_id = $2)
  AND ($3::text IS NULL OR $3 = '' OR r.code = $3)
GROUP BY u.id, u.full_name, u.email, d.name
ORDER BY
    CASE WHEN $4 = 'name' AND $5 = 'asc' THEN u.full_name END ASC NULLS LAST,
    CASE WHEN $4 = 'name' AND $5 = 'desc' THEN u.full_name END DESC NULLS LAST,
    CASE WHEN $4 = 'department' AND $5 = 'asc' THEN d.name END ASC NULLS LAST,
    CASE WHEN $4 = 'department' AND $5 = 'desc' THEN d.name END DESC NULLS LAST,
    CASE WHEN $4 = 'role' AND $5 = 'asc' THEN MIN(r.name) END ASC NULLS LAST,
    CASE WHEN $4 = 'role' AND $5 = 'desc' THEN MIN(r.name) END DESC NULLS LAST,
    CASE WHEN $4 = 'subscriptionsCount' AND $5 = 'asc' THEN COUNT(DISTINCT sua.id) FILTER (WHERE sua.revoked_at IS NULL) END ASC NULLS LAST,
    CASE WHEN $4 = 'subscriptionsCount' AND $5 = 'desc' THEN COUNT(DISTINCT sua.id) FILTER (WHERE sua.revoked_at IS NULL) END DESC NULLS LAST,
    u.full_name ASC
LIMIT $6 OFFSET $7;

-- name: CountEmployees :one
SELECT COUNT(*)::bigint AS cnt
FROM (
    SELECT u.id
    FROM users u
    LEFT JOIN user_roles ur ON ur.user_id = u.id
    LEFT JOIN roles r ON r.id = ur.role_id
    WHERE u.organization_id = $1
      AND u.deleted_at IS NULL
      AND ($2::uuid IS NULL OR u.department_id = $2)
      AND ($3::text IS NULL OR $3 = '' OR r.code = $3)
    GROUP BY u.id
) t;

-- name: GetEmployeeByID :one
SELECT
    u.id,
    u.full_name,
    u.email::text AS email,
    u.organization_id,
    u.department_id,
    d.name AS department_name
FROM users u
LEFT JOIN departments d ON d.id = u.department_id
WHERE u.id = $1
  AND u.organization_id = $2
  AND u.deleted_at IS NULL;

-- name: CreateUser :one
INSERT INTO users (
    organization_id,
    email,
    password_hash,
    full_name,
    department_id,
    is_active
)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: CountActiveUsersByEmail :one
SELECT COUNT(*)::bigint
FROM users
WHERE organization_id = $1
  AND email = $2::citext
  AND deleted_at IS NULL;

-- name: UpdateUserAdmin :one
UPDATE users
SET
    full_name = $3,
    department_id = $4,
    is_active = $5,
    updated_at = now()
WHERE id = $1
  AND organization_id = $2
  AND deleted_at IS NULL
RETURNING *;

-- name: UpdateUserPasswordAdmin :exec
UPDATE users
SET
    password_hash = $3,
    updated_at = now()
WHERE id = $1
  AND organization_id = $2
  AND deleted_at IS NULL;

-- name: SoftDeleteUser :exec
UPDATE users
SET deleted_at = now(), updated_at = now()
WHERE id = $1
  AND organization_id = $2;

-- name: ClearUserDepartment :exec
UPDATE users
SET department_id = NULL, updated_at = now()
WHERE department_id = $1;

-- name: ReplaceUserRoles :exec
DELETE FROM user_roles
WHERE user_id = $1;

-- name: AssignUserRole :exec
INSERT INTO user_roles (user_id, role_id)
VALUES ($1, $2)
ON CONFLICT DO NOTHING;
