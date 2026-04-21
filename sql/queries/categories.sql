-- name: ListSubscriptionCategories :many
SELECT id, name, slug
FROM subscription_categories
WHERE organization_id = $1
  AND deleted_at IS NULL
ORDER BY name;

-- name: CreateSubscriptionCategory :one
INSERT INTO subscription_categories (organization_id, name, slug)
VALUES ($1, $2, $3)
RETURNING *;

-- name: GetSubscriptionCategoryByID :one
SELECT *
FROM subscription_categories
WHERE id = $1
  AND organization_id = $2
  AND deleted_at IS NULL;

-- name: UpdateSubscriptionCategory :one
UPDATE subscription_categories
SET
    name = $3,
    slug = $4
WHERE id = $1
  AND organization_id = $2
  AND deleted_at IS NULL
RETURNING *;

-- name: SoftDeleteSubscriptionCategory :exec
UPDATE subscription_categories
SET deleted_at = now()
WHERE id = $1
  AND organization_id = $2;
