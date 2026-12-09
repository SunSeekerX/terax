package config

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func validateJWTSecret(secret string) error {
	if len(secret) < 32 {
		return errors.New("app.jwt_secret / APP_JWT_SECRET must contain at least 32 bytes generated securely")
	}
	lower := strings.ToLower(secret)
	for _, placeholder := range []string{"change_me", "changeme", "replace_me", "replace-me", "example", "terax_dev_jwt_secret", "your_secret", "your-secret"} {
		if strings.Contains(lower, placeholder) {
			return errors.New("app.jwt_secret / APP_JWT_SECRET must not use a published example or development default")
		}
	}
	for period := 1; period <= len(secret)/2; period++ {
		if len(secret)%period == 0 && strings.Repeat(secret[:period], len(secret)/period) == secret {
			return errors.New("app.jwt_secret / APP_JWT_SECRET must not use a repeating pattern")
		}
	}
	return nil
}

func resolveJWTSecret(requestedEnv, configuredEnv, configured, localPath string) (string, error) {
	secret := strings.TrimSpace(configured)
	if secret != "" {
		if err := validateJWTSecret(secret); err != nil {
			return "", err
		}
		return secret, nil
	}
	if requestedEnv != "development" || configuredEnv != "development" {
		return "", errors.New("set app.jwt_secret in private deployment configuration or APP_JWT_SECRET before starting this environment")
	}
	return loadDevelopmentJWTSecret(localPath)
}

func readJWTSecretFile(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	secret := strings.TrimSpace(string(data))
	if err := validateJWTSecret(secret); err != nil {
		return "", fmt.Errorf("invalid local JWT secret file %s: %w", path, err)
	}
	return secret, nil
}

func loadDevelopmentJWTSecret(path string) (string, error) {
	secret, err := readJWTSecretFile(path)
	if err == nil || !errors.Is(err, os.ErrNotExist) {
		return secret, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return "", err
	}
	var random [32]byte
	if _, err := rand.Read(random[:]); err != nil {
		return "", err
	}
	secret = hex.EncodeToString(random[:])
	tmp, err := os.CreateTemp(filepath.Dir(path), ".jwt_secret_*.local")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	if _, err := tmp.WriteString(secret + "\n"); err != nil {
		return "", err
	}
	if err := tmp.Sync(); err != nil {
		return "", err
	}
	if err := tmp.Close(); err != nil {
		return "", err
	}
	// 发布完整文件且不覆盖并发进程先写入的密钥，避免两个开发实例使用不同签名钥。
	if err := os.Link(tmp.Name(), path); err != nil {
		if errors.Is(err, os.ErrExist) {
			return readJWTSecretFile(path)
		}
		return "", fmt.Errorf("create private development JWT file: %w; alternatively set APP_JWT_SECRET", err)
	}
	return secret, nil
}
