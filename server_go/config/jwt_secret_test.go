package config

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/spf13/viper"
)

func TestDevelopmentJWTSecretPersistsAndConcurrentStartsAgree(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config", "jwt_secret.local")
	const workers = 12
	var wg sync.WaitGroup
	results := make(chan string, workers)
	errors := make(chan error, workers)
	start := make(chan struct{})
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			secret, err := resolveJWTSecret("development", "development", "", path)
			if err != nil {
				errors <- err
				return
			}
			results <- secret
		}()
	}
	close(start)
	wg.Wait()
	close(results)
	close(errors)
	for err := range errors {
		t.Errorf("concurrent startup: %v", err)
	}
	var first string
	for result := range results {
		if len(result) != 64 {
			t.Fatalf("expected hex encoding of 32 random bytes, got length %d", len(result))
		}
		if first == "" {
			first = result
		} else if result != first {
			t.Fatal("concurrent starts selected different JWT secrets")
		}
	}
	if first == "" {
		t.Fatal("no startup obtained a secret")
	}
	again, err := resolveJWTSecret("development", "development", "", path)
	if err != nil || again != first {
		t.Fatalf("restart did not reuse private file: %v", err)
	}
	other, err := resolveJWTSecret("development", "development", "", filepath.Join(dir, "other", "jwt_secret.local"))
	if err != nil || other == first {
		t.Fatalf("independent installations did not obtain distinct keys: %v", err)
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil || len(entries) != 1 || entries[0].Name() != "jwt_secret.local" {
		t.Fatalf("temporary secret file leaked: %v", err)
	}
}

func TestJWTSecretRequiresExplicitNonDefaultKeyOutsideDevelopment(t *testing.T) {
	for _, pair := range [][2]string{{"production", "production"}, {"staging", "staging"}, {"production", "development"}, {"development", "production"}} {
		path := filepath.Join(t.TempDir(), "jwt_secret.local")
		if _, err := resolveJWTSecret(pair[0], pair[1], "", path); err == nil {
			t.Fatalf("missing secret accepted for %v", pair)
		}
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("private key generated outside development: %v", err)
		}
	}
	for _, secret := range []string{"short", "terax_dev_jwt_secret_change_in_prod", "CHANGE_ME_STRONG_SECRET_012345678901", "example-production-secret-0123456789", strings.Repeat("a", 64), strings.Repeat("ab", 16), strings.Repeat("0123456789", 4)} {
		if _, err := resolveJWTSecret("production", "production", secret, "unused.local"); err == nil {
			t.Fatal("short/default secret accepted")
		} else if strings.Contains(err.Error(), secret) {
			t.Fatal("validation error leaked supplied secret")
		}
	}
}

func TestInvalidPrivateJWTFileIsNotSilentlyRotated(t *testing.T) {
	path := filepath.Join(t.TempDir(), "jwt_secret.local")
	if err := os.WriteFile(path, []byte("corrupt"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := resolveJWTSecret("development", "development", "", path); err == nil {
		t.Fatal("invalid local key accepted")
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "corrupt" {
		t.Fatal("invalid private key was silently replaced")
	}
}

func TestLoadJWTSecretEnvPrecedenceAndNoPreviousSecretFallback(t *testing.T) {
	original := C
	t.Cleanup(func() { C = original; viper.Reset() })
	t.Chdir(t.TempDir())
	if err := os.Mkdir("config", 0o700); err != nil {
		t.Fatal(err)
	}
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join("config", name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("config.production.yaml", "app:\n  env: production\n  jwt_secret: ''\ndb:\n  password: 'strong-prod-db-password-987654'\n")
	write("config.production.local.yaml", "app:\n  jwt_secret: local-private-jwt-key-01234567890123456789\n")
	t.Setenv("APP_JWT_SECRET", "environment-private-jwt-key-01234567890123456789")
	Load("production")
	if C.App.JwtSecret != os.Getenv("APP_JWT_SECRET") {
		t.Fatal("APP_JWT_SECRET did not override private YAML")
	}
	t.Setenv("APP_JWT_SECRET", "")
	Load("production")
	if C.App.JwtSecret != "local-private-jwt-key-01234567890123456789" {
		t.Fatal("private YAML secret was not loaded")
	}
	if err := os.Remove(filepath.Join("config", "config.production.local.yaml")); err != nil {
		t.Fatal(err)
	}
	// A missing field must not inherit a previous successful Load's global value.
	write("config.production.yaml", "app:\n  env: production\ndb:\n  password: 'strong-prod-db-password-987654'\n")
	defer func() {
		if recover() == nil {
			t.Fatal("production accepted a stale global secret when configuration omitted it")
		}
		if _, err := os.Stat(filepath.Join("config", "jwt_secret.local")); !os.IsNotExist(err) {
			t.Fatal("production generated a development key")
		}
	}()
	Load("production")
}

func TestLoadDevelopmentReusesKeyNextToSelectedConfig(t *testing.T) {
	original := C
	t.Cleanup(func() { C = original; viper.Reset() })
	t.Chdir(t.TempDir())
	t.Setenv("APP_JWT_SECRET", "")
	if err := os.WriteFile("config.development.yaml", []byte("app:\n  env: development\n  jwt_secret: ''\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	Load("development")
	first := C.App.JwtSecret
	Load("development")
	if first != C.App.JwtSecret || len(first) != 64 {
		t.Fatal("development reload changed the signing key")
	}
	if _, err := os.Stat("jwt_secret.local"); err != nil {
		t.Fatalf("secret was not stored next to the selected config: %v", err)
	}
}
