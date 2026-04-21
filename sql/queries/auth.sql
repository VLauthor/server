-- name: GetUserForLoginBySlug :one
SELECT
    u.id,
    u.organization_id,
    u.email::text AS email,
    u.password_hash,
    u.full_name,
    u.is_active,
    u.department_id,
    u.locale,
    u.timezone,
    o.slug AS organization_slug,
    o.name AS organization_name
FROM users u
INNER JOIN organizations o ON o.id = u.organization_id
WHERE u.deleted_at IS NULL
  AND u.is_active = true
  AND u.email = $1::citext
  AND o.slug = $2;

-- name: GetUserForLoginFirstOrg :one
SELECT
    u.id,
    u.organization_id,
    u.email::text AS email,
    u.password_hash,
    u.full_name,
    u.is_active,
    u.department_id,
    u.locale,
    u.timezone,
    o.slug AS organization_slug,
    o.name AS organization_name
FROM users u
INNER JOIN organizations o ON o.id = u.organization_id
WHERE u.deleted_at IS NULL
  AND u.is_active = true
  AND u.email = $1::citext
ORDER BY o.created_at ASC
LIMIT 1;

-- name: ListRolesByUserID :many
SELECT r.id, r.code, r.name
FROM roles r
INNER JOIN user_roles ur ON ur.role_id = r.id
WHERE ur.user_id = $1
ORDER BY r.code;

-- name: UpdateUserLastLogin :exec
UPDATE users
SET last_login_at = now()
WHERE id = $1;
