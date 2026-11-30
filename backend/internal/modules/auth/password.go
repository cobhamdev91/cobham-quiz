// Package auth implements authentication, JWT/refresh token rotation, guest tokens, and policy guards.
package auth

import "github.com/cobhamdev91/cobham-quiz/backend/internal/shared/security"

// HashPassword hashes a plaintext password with Argon2id.
func HashPassword(plain string) (string, error) {
	return security.HashPassword(plain)
}

// VerifyPassword verifies a plaintext password against an encoded Argon2id hash.
func VerifyPassword(plain, encoded string) bool {
	return security.VerifyPassword(plain, encoded)
}
