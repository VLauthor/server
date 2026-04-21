-- name: GetRoleByCode :one
SELECT *
FROM roles
WHERE organization_id = $1
  AND code = $2;

-- name: ListRolesForOrganization :many
SELECT id, organization_id, code, name, permissions
FROM roles
WHERE organization_id = $1
ORDER BY code;
