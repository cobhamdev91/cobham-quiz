-- name: CountActiveAdmins :one
SELECT COUNT(*) FROM users
WHERE role = 'admin' AND status = 'active';

-- name: GetUserByID :one
SELECT * FROM users
WHERE id = $1 LIMIT 1;

-- name: GetUserByEmail :one
SELECT * FROM users
WHERE lower(email) = lower(sqlc.arg(email)::text) LIMIT 1;

-- name: GetUserByUsername :one
SELECT * FROM users
WHERE lower(username) = lower(sqlc.arg(username)::text) LIMIT 1;

-- name: GetUserByEmailOrUsername :one
SELECT * FROM users
WHERE lower(email) = lower(sqlc.arg(identifier)::text) OR lower(username) = lower(sqlc.arg(identifier)::text)
LIMIT 1;

-- name: CreateUser :one
INSERT INTO users (
    id, email, username, password_hash, role, status, created_at, updated_at
) VALUES (
    $1, lower(sqlc.arg(email)::text), $2, $3, $4, $5, $6, $7
)
RETURNING *;

-- name: CreateRefreshToken :one
INSERT INTO refresh_tokens (
    id, user_id, token_hash, expires_at, created_at
) VALUES (
    $1, $2, $3, $4, $5
)
RETURNING *;

-- name: GetRefreshTokenByHash :one
SELECT * FROM refresh_tokens
WHERE token_hash = $1 LIMIT 1;

-- name: RevokeRefreshTokenByHash :exec
UPDATE refresh_tokens
SET revoked_at = $2
WHERE token_hash = $1 AND revoked_at IS NULL;

-- name: ConsumeRefreshTokenByHash :one
UPDATE refresh_tokens
SET revoked_at = $2
WHERE token_hash = $1
  AND revoked_at IS NULL
  AND expires_at > $2
RETURNING *;

-- name: RevokeAllUserRefreshTokens :exec
UPDATE refresh_tokens
SET revoked_at = $2
WHERE user_id = $1 AND revoked_at IS NULL;

