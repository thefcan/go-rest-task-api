package auth

import (
	"testing"
	"time"
)

func TestGenerateAndVerify(t *testing.T) {
	a := New("test-secret", time.Hour)
	token, err := a.GenerateToken("alice")
	if err != nil {
		t.Fatalf("GenerateToken: %v", err)
	}
	user, err := a.Verify(token)
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if user != "alice" {
		t.Errorf("subject = %q, want %q", user, "alice")
	}
}

func TestVerifyRejectsExpiredToken(t *testing.T) {
	a := New("test-secret", -time.Hour) // already expired
	token, err := a.GenerateToken("bob")
	if err != nil {
		t.Fatalf("GenerateToken: %v", err)
	}
	if _, err := a.Verify(token); err == nil {
		t.Error("expected expired token to be rejected")
	}
}

func TestVerifyRejectsWrongSecret(t *testing.T) {
	signer := New("secret-A", time.Hour)
	verifier := New("secret-B", time.Hour)
	token, _ := signer.GenerateToken("carol")
	if _, err := verifier.Verify(token); err == nil {
		t.Error("expected token signed with a different secret to be rejected")
	}
}

func TestVerifyRejectsTamperedToken(t *testing.T) {
	a := New("test-secret", time.Hour)
	token, _ := a.GenerateToken("dave")
	if _, err := a.Verify(token + "x"); err == nil {
		t.Error("expected tampered token to be rejected")
	}
}

func TestVerifyRejectsGarbage(t *testing.T) {
	a := New("test-secret", time.Hour)
	if _, err := a.Verify("not-a-jwt"); err == nil {
		t.Error("expected garbage token to be rejected")
	}
}
