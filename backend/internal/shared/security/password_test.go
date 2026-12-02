package security_test

import (
	"strings"
	"testing"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/security"
)

func TestHashAndVerifyPassword_RoundTripAndMismatch(t *testing.T) {
	hash, err := security.HashPassword("StrongArcadePass!2026")
	if err != nil {
		t.Fatalf("HashPassword error: %v", err)
	}
	if !strings.HasPrefix(hash, "$argon2id$") {
		t.Fatalf("expected argon2id PHC string, got %q", hash)
	}
	if !security.VerifyPassword("StrongArcadePass!2026", hash) {
		t.Fatalf("expected valid password to verify")
	}
	if security.VerifyPassword("WrongPass", hash) {
		t.Fatalf("expected mismatched password to fail verification")
	}
	if security.VerifyPassword("any", "malformed-hash") {
		t.Fatalf("expected malformed hash to fail verification")
	}
}

func TestGenerateSecretToken_AndHash(t *testing.T) {
	raw1, hash1, err := security.GenerateSecretToken()
	if err != nil {
		t.Fatalf("GenerateSecretToken error: %v", err)
	}
	raw2, hash2, err := security.GenerateSecretToken()
	if err != nil {
		t.Fatalf("GenerateSecretToken second call error: %v", err)
	}
	if len(raw1) < 40 || raw1 == raw2 {
		t.Fatalf("expected long unique tokens, got %q and %q", raw1, raw2)
	}
	if hash1 != security.HashToken(raw1) || len(hash1) != 64 || hash1 == hash2 {
		t.Fatalf("expected deterministic 64-hex SHA-256 digest matching HashToken")
	}
}

func TestDummyVerifyPassword(t *testing.T) {
	// Must execute dummy Argon2id verification safely without panicking or succeeding.
	if security.DummyVerifyPassword() {
		t.Fatalf("expected DummyVerifyPassword to return false")
	}
}
