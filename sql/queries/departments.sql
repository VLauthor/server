-- name: ListDepartments :many
SELECT *
FROM departments
WHERE organization_id = $1
  AND deleted_at IS NULL
ORDER BY name;

-- name: GetDepartmentByID :one
SELECT *
FROM departments
WHERE id = $1
  AND organization_id = $2
  AND deleted_at IS NULL;

-- name: CreateDepartment :one
INSERT INTO departments (organization_id, name, code, parent_id, budget_amount, budget_currency)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: UpdateDepartment :one
UPDATE departments
SET
    name = $3,
    code = $4,
    parent_id = $5,
    budget_amount = $6,
    budget_currency = $7,
    updated_at = now()
WHERE id = $1
  AND organization_id = $2
  AND deleted_at IS NULL
RETURNING *;

-- name: SoftDeleteDepartment :exec
UPDATE departments
SET deleted_at = now(), updated_at = now()
WHERE id = $1
  AND organization_id = $2;
