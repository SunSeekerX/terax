//go:build !windows

package secretvault

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

var masterKeyMu sync.Mutex

func masterKeyPath() (string, error) {
	if custom := strings.TrimSpace(os.Getenv(EnvMasterKeyPath)); custom != "" {
		return filepath.Clean(custom), nil
	}
	if cfgDir, err := os.UserConfigDir(); err == nil && strings.TrimSpace(cfgDir) != "" {
		return filepath.Join(cfgDir, "terax", ".vault_master_key"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("secret_vault: locate user directory: %w", err)
	}
	return filepath.Join(home, ".terax", ".vault_master_key"), nil
}

// loadOrCreateMasterKey 从仅当前用户可读 (0600) 的私密主密钥文件读取 256 位随机主密钥；
// 若不存在则使用 crypto/rand 原子创建并落盘。
func loadOrCreateMasterKey() ([]byte, error) {
	masterKeyMu.Lock()
	defer masterKeyMu.Unlock()

	keyPath, err := masterKeyPath()
	if err != nil {
		return nil, err
	}
	if raw, rerr := readMasterKeyFile(keyPath); rerr == nil {
		return raw, nil
	} else if !errors.Is(rerr, os.ErrNotExist) {
		return nil, rerr
	}

	if err := os.MkdirAll(filepath.Dir(keyPath), 0o700); err != nil {
		return nil, fmt.Errorf("secret_vault: create key directory: %w", err)
	}

	key := make([]byte, masterKeySize)
	if _, err := io.ReadFull(rand.Reader, key); err != nil {
		return nil, fmt.Errorf("secret_vault: generate random master key: %w", err)
	}
	encoded := []byte(hex.EncodeToString(key) + "\n")

	f, err := os.OpenFile(keyPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return readMasterKeyFile(keyPath)
		}
		return nil, fmt.Errorf("secret_vault: create master key file: %w", err)
	}
	if _, werr := f.Write(encoded); werr != nil {
		_ = f.Close()
		_ = os.Remove(keyPath)
		return nil, werr
	}
	if serr := f.Sync(); serr != nil {
		_ = f.Close()
		_ = os.Remove(keyPath)
		return nil, serr
	}
	if cerr := f.Close(); cerr != nil {
		return nil, cerr
	}
	return key, nil
}

func readMasterKeyFile(path string) ([]byte, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	key, err := hex.DecodeString(strings.TrimSpace(string(raw)))
	if err != nil || len(key) != masterKeySize {
		return nil, fmt.Errorf("secret_vault: corrupt master key file %s", path)
	}
	return key, nil
}

func protectPlatform(plain, domain string) (string, error) {
	master, err := loadOrCreateMasterKey()
	if err != nil {
		return "", err
	}
	return sealAESGCM(plain, domain, master, PrefixLocal, "terax.local.kdf.v2|")
}

func unprotectPlatform(stored, domain string) (string, error) {
	if !strings.HasPrefix(stored, PrefixLocal) {
		return "", ErrUnknownFormat
	}
	master, err := loadOrCreateMasterKey()
	if err != nil {
		return "", err
	}
	return openAESGCM(stored, domain, master, PrefixLocal, "terax.local.kdf.v2|")
}
