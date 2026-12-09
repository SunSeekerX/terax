package config

import (
	"os"
	"path/filepath"
	"testing"

	secretvault "terax_server/internal/kit/secret_vault"
)

func TestLoadMergesLocalOverrideDotEnvAndVaultSecrets(t *testing.T) {
	origWD, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	tmp := t.TempDir()
	// Register Chdir cleanup AFTER t.TempDir() so LIFO runs Chdir before TempDir RemoveAll on Windows.
	t.Cleanup(func() {
		_ = os.Chdir(origWD)
		Load("development")
	})

	repoRoot := filepath.Join(tmp, "repo")
	serverDir := filepath.Join(repoRoot, "server_go")
	cfgDir := filepath.Join(serverDir, "config")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	// Prepare a vault master key and seal a secret for .env.local
	masterKey, err := secretvault.GenerateMasterKeyHex()
	if err != nil {
		t.Fatalf("generate master key: %v", err)
	}
	t.Setenv(secretvault.EnvMasterKey, masterKey)

	sealedMediaSecret, err := secretvault.ProtectWithDomain("rustfs-secret-999", ConfigVaultDomain)
	if err != nil {
		t.Fatalf("seal media secret: %v", err)
	}
	sealedJWTSecret, err := secretvault.ProtectWithDomain("jwt-sealed-secret-0123456789abcdef-strong", ConfigVaultDomain)
	if err != nil {
		t.Fatalf("seal jwt secret: %v", err)
	}
	sealedAuditKey, err := secretvault.ProtectWithDomain("audit-hmac-sealed", ConfigVaultDomain)
	if err != nil {
		t.Fatalf("seal audit hmac: %v", err)
	}

	// Clear env vars so Load reads TERAX_VAULT_MASTER_KEY from .env.local as well!
	t.Setenv(secretvault.EnvMasterKey, "")
	_ = os.Unsetenv(secretvault.EnvMasterKey)
	t.Cleanup(func() {
		_ = os.Unsetenv(secretvault.EnvMasterKey)
	})

	baseYAML := `app:
  env: testmerge
  port: 9811
  jwt_secret: "base-jwt"
media:
  driver: local
  endpoint: "https://oss.example.com"
  bucket: "base-bucket"
  access_key: "base-ak"
`
	localYAML := `media:
  driver: rustfs
  endpoint: "https://local-yaml.example.test"
  access_key: "yaml-ak"
`
	// Root .env.local sets master key, sealed JWT secret, sealed media secret, and access key
	dotEnvLocal := "# root local secrets\n" +
		"TERAX_VAULT_MASTER_KEY=" + masterKey + "\n" +
		"APP_JWT_SECRET=\"" + sealedJWTSecret + "\"\n" +
		"MEDIA_ACCESS_KEY=dotenv-local-ak\n" +
		"MEDIA_SECRET_KEY=" + sealedMediaSecret + "\n" +
		"MEDIA_BUCKET=dotenv-local-bucket\n" +
		"SEC_AUDIT_HMAC_KEY=" + sealedAuditKey + "\n"
	// Environment-specific .env.testmerge.local overrides MEDIA_ACCESS_KEY from .env.local
	dotEnvSpecific := "MEDIA_ACCESS_KEY=dotenv-env-ak\n"

	if err := os.WriteFile(filepath.Join(cfgDir, "config.testmerge.yaml"), []byte(baseYAML), 0o600); err != nil {
		t.Fatalf("write base yaml: %v", err)
	}
	if err := os.WriteFile(filepath.Join(cfgDir, "config.testmerge.local.yaml"), []byte(localYAML), 0o600); err != nil {
		t.Fatalf("write local yaml: %v", err)
	}
	if err := os.WriteFile(filepath.Join(repoRoot, ".env.local"), []byte(dotEnvLocal), 0o600); err != nil {
		t.Fatalf("write .env.local: %v", err)
	}
	if err := os.WriteFile(filepath.Join(repoRoot, ".env.testmerge.local"), []byte(dotEnvSpecific), 0o600); err != nil {
		t.Fatalf("write .env.testmerge.local: %v", err)
	}
	if err := os.Chdir(serverDir); err != nil {
		t.Fatalf("chdir: %v", err)
	}

	// Process OS env var must outrank .env.<env>.local and .env.local
	t.Setenv("MEDIA_BUCKET", "os-env-bucket")
	Load("testmerge")

	if C.App.Port != 9811 {
		t.Fatalf("expected base port 9811, got %d", C.App.Port)
	}
	if C.App.JwtSecret != "jwt-sealed-secret-0123456789abcdef-strong" {
		t.Fatalf("expected decrypted jwt secret, got %q", C.App.JwtSecret)
	}
	if C.Media.Driver != "rustfs" {
		t.Fatalf("expected local yaml driver rustfs, got %q", C.Media.Driver)
	}
	if C.Media.Endpoint != "https://local-yaml.example.test" {
		t.Fatalf("expected local yaml endpoint, got %q", C.Media.Endpoint)
	}
	if C.Media.AccessKey != "dotenv-env-ak" {
		t.Fatalf("expected .env.testmerge.local to override .env.local, got %q", C.Media.AccessKey)
	}
	if C.Media.SecretKey != "rustfs-secret-999" {
		t.Fatalf("expected decrypted media secret, got %q", C.Media.SecretKey)
	}
	if C.Media.Bucket != "os-env-bucket" {
		t.Fatalf("expected OS env MEDIA_BUCKET to outrank .env.local, got %q", C.Media.Bucket)
	}
	if got := SecAuditHMACKey(); got != "audit-hmac-sealed" {
		t.Fatalf("expected decrypted SEC_AUDIT_HMAC_KEY, got %q", got)
	}
}
