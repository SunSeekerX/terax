package main

import (
	"bytes"
	"strings"
	"testing"

	secretvault "terax_server/internal/kit/secret_vault"
)

func TestVaultSealCLIRoundTrip(t *testing.T) {
	var keyOut, keyErr bytes.Buffer
	if code := run([]string{"keygen"}, strings.NewReader(""), &keyOut, &keyErr); code != 0 {
		t.Fatalf("keygen failed: code=%d err=%s", code, keyErr.String())
	}
	masterKey := strings.TrimSpace(keyOut.String())
	if len(masterKey) != 64 {
		t.Fatalf("expected 64-char hex master key, got len=%d", len(masterKey))
	}
	t.Setenv(secretvault.EnvMasterKey, masterKey)

	var sealOut, sealErr bytes.Buffer
	if code := run([]string{"seal"}, strings.NewReader("super-secret-rustfs-key\n"), &sealOut, &sealErr); code != 0 {
		t.Fatalf("seal failed: code=%d err=%s", code, sealErr.String())
	}
	sealed := strings.TrimSpace(sealOut.String())
	if !strings.HasPrefix(sealed, secretvault.PrefixEnvKey) {
		t.Fatalf("expected vault:v1: prefix, got %q", sealed)
	}

	var unsealOut, unsealErr bytes.Buffer
	if code := run([]string{"unseal"}, strings.NewReader(sealed+"\n"), &unsealOut, &unsealErr); code != 0 {
		t.Fatalf("unseal failed: code=%d err=%s", code, unsealErr.String())
	}
	if got := strings.TrimSpace(unsealOut.String()); got != "super-secret-rustfs-key" {
		t.Fatalf("unseal mismatch: got %q", got)
	}
}
