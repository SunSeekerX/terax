package sec_risk

import (
	"encoding/json"
	"strings"
	"testing"

	secretvault "terax_server/internal/kit/secret_vault"
)

func TestSecRiskSecretStorageEncryptionUnsealAndUIViews(t *testing.T) {
	masterKey, err := secretvault.GenerateMasterKeyHex()
	if err != nil {
		t.Fatalf("GenerateMasterKeyHex: %v", err)
	}
	t.Setenv(secretvault.EnvMasterKey, masterKey)

	// 1. Save new secrets -> stored JSON must contain vault ciphertext, never plaintext
	const validAccID = "0123456789abcdef0123456789abcdef"
	const otherAccID = "fedcba9876543210fedcba9876543210"
	rawCF, err := sealConfigPayloadForStorage("cf_sync_config", map[string]interface{}{
		"enabled":            true,
		"accountId":          validAccID,
		"apiToken":           "cf-live-token-0123456789",
		"apiTokenConfigured": false,
		"apiTokenMasked":     "should-be-stripped",
	}, nil)
	if err != nil {
		t.Fatalf("seal cf_sync_config: %v", err)
	}
	if strings.Contains(string(rawCF), "cf-live-token-0123456789") {
		t.Fatalf("stored cf_sync_config JSON leaked plaintext apiToken: %s", rawCF)
	}
	if strings.Contains(string(rawCF), "apiTokenConfigured") || strings.Contains(string(rawCF), "apiTokenMasked") {
		t.Fatalf("stored cf_sync_config JSON leaked UI view fields: %s", rawCF)
	}

	var storedCF CFSyncConfig
	if err := json.Unmarshal(rawCF, &storedCF); err != nil {
		t.Fatalf("unmarshal stored cf: %v", err)
	}
	if !secretvault.IsProtected(storedCF.APIToken) {
		t.Fatalf("expected protected apiToken in DB, got %q", storedCF.APIToken)
	}

	// 2. Unseal into L1 snapshot restores exact plaintext in memory
	snap := emptySnapshot()
	snap.cfSync = storedCF
	unsealSnapshotSecrets(snap)
	if snap.cfSync.APIToken != "cf-live-token-0123456789" {
		t.Fatalf("expected decrypted apiToken, got %q", snap.cfSync.APIToken)
	}

	// 3. UI view hides plaintext and reports configured + masked preview
	view := buildCFSyncConfigView(snap.cfSync)
	if view.APIToken != "" {
		t.Fatalf("UI view must not expose plaintext apiToken, got %q", view.APIToken)
	}
	if !view.APITokenConfigured || view.APITokenMasked != "cf-l****6789" {
		t.Fatalf("unexpected UI view metadata: configured=%v masked=%q", view.APITokenConfigured, view.APITokenMasked)
	}

	// 4. Re-saving with empty apiToken preserves existing secret encrypted in DB when accountId unchanged
	rawCFKeep, err := sealConfigPayloadForStorage("cf_sync_config", map[string]interface{}{
		"enabled":   false,
		"accountId": validAccID,
		"apiToken":  "",
	}, snap)
	if err != nil {
		t.Fatalf("re-seal keeping secret: %v", err)
	}
	// 4b. Changing accountId without new apiToken must be rejected (prevent credential reuse oracle)
	if _, err := sealConfigPayloadForStorage("cf_sync_config", map[string]interface{}{
		"enabled":   true,
		"accountId": otherAccID,
		"apiToken":  "",
	}, snap); err == nil {
		t.Fatal("changing accountId while inheriting old apiToken must be rejected")
	}
	// 4c. Path traversal in accountId must be rejected
	if _, err := sealConfigPayloadForStorage("cf_sync_config", map[string]interface{}{
		"enabled":   true,
		"accountId": "../user/tokens",
		"apiToken":  "cf-new-token",
	}, snap); err == nil {
		t.Fatal("invalid/traversal accountId must be rejected")
	}
	var keptCF CFSyncConfig
	_ = json.Unmarshal(rawCFKeep, &keptCF)
	if !secretvault.IsProtected(keptCF.APIToken) {
		t.Fatalf("preserved apiToken must remain encrypted, got %q", keptCF.APIToken)
	}
	snapKeep := emptySnapshot()
	snapKeep.cfSync = keptCF
	unsealSnapshotSecrets(snapKeep)
	if snapKeep.cfSync.APIToken != "cf-live-token-0123456789" {
		t.Fatalf("preserved apiToken mismatch: %q", snapKeep.cfSync.APIToken)
	}

	// 5. Explicit clear clears the secret
	rawCFClear, err := sealConfigPayloadForStorage("cf_sync_config", map[string]interface{}{
		"enabled":       false,
		"clearApiToken": true,
	}, snap)
	if err != nil {
		t.Fatalf("clear secret: %v", err)
	}
	var clearedCF CFSyncConfig
	_ = json.Unmarshal(rawCFClear, &clearedCF)
	if clearedCF.APIToken != "" {
		t.Fatalf("expected cleared apiToken, got %q", clearedCF.APIToken)
	}

	// 6. Verify RustFS WORM & Turnstile domains are also sealed and isolated
	rawWORM, err := sealConfigPayloadForStorage("rustfs_worm_config", map[string]interface{}{
		"enabled":   true,
		"endpoint":  "https://s3.example.com",
		"accessKey": "AKIAEXAMPLE1",
		"secretKey": "worm-writer-secret-abcdef",
	}, nil)
	if err != nil {
		t.Fatalf("seal rustfs_worm_config: %v", err)
	}
	var storedWORM RustFSWORMConfig
	_ = json.Unmarshal(rawWORM, &storedWORM)
	if !secretvault.IsProtected(storedWORM.SecretKey) {
		t.Fatalf("expected encrypted rustfs secretKey")
	}
	wormSnap := emptySnapshot()
	wormSnap.rustfs = storedWORM
	unsealSnapshotSecrets(wormSnap)
	// Changing endpoint without providing a new secretKey must fail (prevents SigV4 exfiltration)
	if _, err := sealConfigPayloadForStorage("rustfs_worm_config", map[string]interface{}{
		"enabled":   true,
		"endpoint":  "https://attacker.example.com",
		"accessKey": "AKIAEXAMPLE1",
		"secretKey": "",
	}, wormSnap); err == nil {
		t.Fatal("changing RustFS endpoint while inheriting old secretKey must be rejected")
	}
	// Private/loopback RustFS endpoint must be rejected by SSRF guard
	if _, err := sealConfigPayloadForStorage("rustfs_worm_config", map[string]interface{}{
		"enabled":   true,
		"endpoint":  "http://127.0.0.1:9000",
		"accessKey": "AKIAEXAMPLE1",
		"secretKey": "new-secret",
	}, wormSnap); err == nil {
		t.Fatal("loopback RustFS endpoint must be rejected")
	}

	rawTS, err := sealConfigPayloadForStorage("turnstile_global_config", map[string]interface{}{
		"enabled":   true,
		"secretKey": "0x4AAA-turnstile-secret-9999",
	}, nil)
	if err != nil {
		t.Fatalf("seal turnstile_global_config: %v", err)
	}
	var storedTS TurnstileGlobalConfig
	_ = json.Unmarshal(rawTS, &storedTS)
	if !secretvault.IsProtected(storedTS.SecretKey) {
		t.Fatalf("expected encrypted turnstile secretKey")
	}

	// Cross-domain ciphertext swap must fail decryption and blank out safely (not leak ciphertext)
	badSnap := emptySnapshot()
	badSnap.rustfs.SecretKey = storedTS.SecretKey
	unsealSnapshotSecrets(badSnap)
	if badSnap.rustfs.SecretKey != "" {
		t.Fatalf("cross-domain ciphertext must not decrypt or remain in memory, got %q", badSnap.rustfs.SecretKey)
	}
}
