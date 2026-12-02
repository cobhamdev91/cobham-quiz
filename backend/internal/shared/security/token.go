package security

import (
	"crypto/rand"
	"encoding/base64"
	"sync"
)

const secretTokenBytes = 32

var dummyArgonHash = sync.OnceValue(func() string {
	h, err := HashPassword("cobham-dummy-timing-probe-2026")
	if err != nil {
		return "$argon2id$v=19$m=65536,t=2,p=2$dW5rbm93bnNhbHQ$dW5rbm93bmhhc2h0aW1pbmdwcm9iZTIwMjY"
	}
	return h
})

// GenerateSecretToken generates a cryptographically random URL-safe secret token alongside its SHA-256 hex digest.
func GenerateSecretToken() (token string, hash string, err error) {
	buf := make([]byte, secretTokenBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", "", err
	}
	token = base64.RawURLEncoding.EncodeToString(buf)
	return token, HashToken(token), nil
}

// DummyVerifyPassword executes a constant Argon2id verification pass on unknown login identities to mitigate user enumeration timing leaks.
func DummyVerifyPassword() bool {
	return VerifyPassword("cobham-wrong-candidate-probe", dummyArgonHash())
}
