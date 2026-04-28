package users

import (
	"testing"
	"time"
)

func TestHashPasswordUsesBcrypt(t *testing.T) {
	hashedPassword, err := HashPassword("secret123")
	if err != nil {
		t.Fatalf("HashPassword() error = %v", err)
	}

	if hashedPassword == "secret123" {
		t.Fatal("HashPassword() returned plaintext password")
	}

	if err := CheckPassword(hashedPassword, "secret123"); err != nil {
		t.Fatalf("CheckPassword() error = %v", err)
	}

	if PasswordNeedsUpgrade(hashedPassword) {
		t.Fatal("PasswordNeedsUpgrade() reported bcrypt hash as legacy")
	}
}

func TestCheckPasswordSupportsLegacyPlaintext(t *testing.T) {
	if err := CheckPassword("legacy-pass", "legacy-pass"); err != nil {
		t.Fatalf("CheckPassword() legacy fallback error = %v", err)
	}

	if !PasswordNeedsUpgrade("legacy-pass") {
		t.Fatal("PasswordNeedsUpgrade() should flag legacy plaintext password")
	}
}

func TestGenerateTokenWithTTL(t *testing.T) {
	token, err := GenerateTokenWithTTL("alice", 2*time.Hour)
	if err != nil {
		t.Fatalf("GenerateTokenWithTTL() error = %v", err)
	}

	claims, err := ValidateToken(token)
	if err != nil {
		t.Fatalf("ValidateToken() error = %v", err)
	}

	if claims.Username != "alice" {
		t.Fatalf("claims.Username = %q, want %q", claims.Username, "alice")
	}

	remaining := time.Until(claims.ExpiresAt.Time)
	if remaining < time.Hour || remaining > 2*time.Hour+time.Minute {
		t.Fatalf("token remaining ttl = %v, want about 2h", remaining)
	}
}
