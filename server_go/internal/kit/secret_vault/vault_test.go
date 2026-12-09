package secretvault

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

func TestPlatformProtectUnprotectAndDomainIsolation(t *testing.T) {
	t.Setenv(EnvMasterKey, "")
	t.Setenv(EnvMasterKeyPath, filepath.Join(t.TempDir(), "master.key"))

	secret := "terax-super-secret-value-2026"
	enc, err := ProtectWithDomain(secret, "terax.test.a")
	if err != nil {
		t.Fatalf("ProtectWithDomain failed: %v", err)
	}
	if !IsProtected(enc) {
		t.Fatalf("expected protected prefix, got %q", enc)
	}
	if strings.Contains(enc, secret) {
		t.Fatalf("ciphertext must not contain plaintext")
	}

	// Idempotent re-protect
	encAgain, err := ProtectWithDomain(enc, "terax.test.a")
	if err != nil || encAgain != enc {
		t.Fatalf("expected idempotent re-protect, got %q err=%v", encAgain, err)
	}

	// Round-trip decrypt
	plain, err := UnprotectWithDomain(enc, "terax.test.a")
	if err != nil || plain != secret {
		t.Fatalf("UnprotectWithDomain mismatch: got %q err=%v", plain, err)
	}

	// Cross-domain decrypt must fail
	if _, err := UnprotectWithDomain(enc, "terax.test.b"); err == nil {
		t.Fatalf("expected cross-domain decrypt to fail")
	}

	// Strict unprotect must refuse plaintext
	if _, err := UnprotectWithDomain("raw-plaintext", "terax.test.a"); !errors.Is(err, ErrUnknownFormat) {
		t.Fatalf("expected ErrUnknownFormat on plaintext, got %v", err)
	}

	// Legacy compat unprotect returns plaintext unchanged and decrypts ciphertext
	if got, err := UnprotectOrLegacy("raw-plaintext", "terax.test.a"); err != nil || got != "raw-plaintext" {
		t.Fatalf("UnprotectOrLegacy plaintext failed: got %q err=%v", got, err)
	}
	if got, err := UnprotectOrLegacy(enc, "terax.test.a"); err != nil || got != secret {
		t.Fatalf("UnprotectOrLegacy ciphertext failed: got %q err=%v", got, err)
	}
}

func TestEnvMasterKeyCrossPlatformVaultMode(t *testing.T) {
	keyHex, err := GenerateMasterKeyHex()
	if err != nil || len(keyHex) != 64 {
		t.Fatalf("GenerateMasterKeyHex failed: len=%d err=%v", len(keyHex), err)
	}
	t.Setenv(EnvMasterKey, keyHex)

	enc, err := ProtectWithDomain("cf-token-xyz", "terax.sec_risk.cf_sync.v1")
	if err != nil {
		t.Fatalf("env-key protect failed: %v", err)
	}
	if !strings.HasPrefix(enc, PrefixEnvKey) {
		t.Fatalf("expected %s prefix, got %q", PrefixEnvKey, enc)
	}
	plain, err := UnprotectWithDomain(enc, "terax.sec_risk.cf_sync.v1")
	if err != nil || plain != "cf-token-xyz" {
		t.Fatalf("env-key unprotect failed: got %q err=%v", plain, err)
	}
	if _, err := UnprotectWithDomain(enc, "terax.sec_risk.other.v1"); err == nil {
		t.Fatalf("expected domain mismatch error in env-key mode")
	}

	// Missing env key must reject vault:v1: ciphertext cleanly
	t.Setenv(EnvMasterKey, "")
	if _, err := UnprotectWithDomain(enc, "terax.sec_risk.cf_sync.v1"); !errors.Is(err, ErrMasterKeyMissing) {
		t.Fatalf("expected ErrMasterKeyMissing, got %v", err)
	}

	// Weak env key must be rejected
	t.Setenv(EnvMasterKey, "short")
	if _, err := ProtectWithDomain("abc", "terax.test"); !errors.Is(err, ErrMasterKeyWeak) {
		t.Fatalf("expected ErrMasterKeyWeak, got %v", err)
	}
}

func TestMaskSecret(t *testing.T) {
	if got := MaskSecret(""); got != "" {
		t.Fatalf("expected empty mask, got %q", got)
	}
	if got := MaskSecret("abcd"); got != "****" {
		t.Fatalf("expected **** for 4 chars, got %q", got)
	}
	if got := MaskSecret("12345678"); got != "12****78" {
		t.Fatalf("expected 12****78, got %q", got)
	}
	if got := MaskSecret("sk-terax-live-9876543210"); got != "sk-t****3210" {
		t.Fatalf("expected sk-t****3210, got %q", got)
	}
}
