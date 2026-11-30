-- name: UpsertSystemSetting :one
INSERT INTO system_settings (key, value, updated_at, updated_by)
VALUES ($1, $2, $3, $4)
ON CONFLICT (key) DO UPDATE SET
    value = EXCLUDED.value,
    updated_at = EXCLUDED.updated_at,
    updated_by = EXCLUDED.updated_by
RETURNING *;

-- name: ListAdminUsers :many
SELECT
    u.id,
    u.email,
    u.username,
    u.role,
    u.status,
    u.created_at,
    u.updated_at,
    (SELECT COUNT(*) FROM quizzes q WHERE q.owner_id = u.id) AS quizzes_owned,
    (SELECT COUNT(*) FROM session_players sp WHERE sp.user_id = u.id) AS sessions_played
FROM users u
WHERE (sqlc.narg(search)::text IS NULL OR u.email ILIKE '%' || sqlc.narg(search)::text || '%' OR u.username ILIKE '%' || sqlc.narg(search)::text || '%')
  AND (sqlc.narg(role)::text IS NULL OR u.role = sqlc.narg(role)::text)
  AND (sqlc.narg(status)::text IS NULL OR u.status = sqlc.narg(status)::text)
ORDER BY u.created_at DESC
LIMIT $1 OFFSET $2;

-- name: CountAdminUsers :one
SELECT COUNT(*) FROM users u
WHERE (sqlc.narg(search)::text IS NULL OR u.email ILIKE '%' || sqlc.narg(search)::text || '%' OR u.username ILIKE '%' || sqlc.narg(search)::text || '%')
  AND (sqlc.narg(role)::text IS NULL OR u.role = sqlc.narg(role)::text)
  AND (sqlc.narg(status)::text IS NULL OR u.status = sqlc.narg(status)::text);

-- name: LockActiveAdmins :many
SELECT id FROM users
WHERE role = 'admin' AND status = 'active'
FOR UPDATE;

-- name: UpdateUserRoleAndStatus :one
UPDATE users
SET role = $2, status = $3, updated_at = $4
WHERE id = $1
RETURNING *;

-- name: UpdateUserPassword :one
UPDATE users
SET password_hash = $2, updated_at = $3
WHERE id = $1
RETURNING *;

-- name: ListAllCategories :many
SELECT * FROM quiz_categories
ORDER BY order_index ASC, name ASC;

-- name: GetCategoryByID :one
SELECT * FROM quiz_categories
WHERE id = $1 LIMIT 1;

-- name: CreateCategory :one
INSERT INTO quiz_categories (
    id, slug, name, description, order_index, is_active, created_at, updated_at
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8
)
RETURNING *;

-- name: UpdateCategory :one
UPDATE quiz_categories
SET slug = $2, name = $3, description = $4, order_index = $5, is_active = $6, updated_at = $7
WHERE id = $1
RETURNING *;

-- name: CountQuizzesByCategory :one
SELECT COUNT(*) FROM quizzes
WHERE category_id = $1;

-- name: DeleteCategory :exec
DELETE FROM quiz_categories
WHERE id = $1;

-- name: CreateAdminAuditLog :one
INSERT INTO admin_audit_logs (
    id, actor_id, action, target_id, payload, created_at
) VALUES (
    $1, $2, $3, $4, $5, $6
)
RETURNING *;

-- name: ListAdminAuditLogs :many
SELECT
    l.id,
    l.actor_id,
    COALESCE(u.username, '') AS actor_username,
    COALESCE(u.email, '') AS actor_email,
    l.action,
    l.target_id,
    l.payload,
    l.created_at
FROM admin_audit_logs l
LEFT JOIN users u ON u.id = l.actor_id
ORDER BY l.created_at DESC
LIMIT $1 OFFSET $2;

