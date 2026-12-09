package secretvault

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

const (
	// EnvMasterKey 生产环境/多节点部署推荐通过此环境变量注入主密钥（支持 64 位 hex 或任意长度 >= 16 字节高熵口令）。
	// 设置后跨平台（Windows / Linux / macOS）统一使用 vault:v1:（AES-256-GCM）密文格式，便于多副本共享数据库。
	EnvMasterKey = "TERAX_VAULT_MASTER_KEY"
	// EnvMasterKeyPath 非 Windows 环境未设置 EnvMasterKey 时，可覆盖本地 0600 随机主密钥文件路径。
	EnvMasterKeyPath = "TERAX_VAULT_KEY_PATH"

	PrefixDPAPI  = "dpapi:v1:"
	PrefixLocal  = "local:v2:"
	PrefixEnvKey = "vault:v1:"

	DefaultDomain = "terax.vault.v1"
	masterKeySize = 32
)

var (
	ErrUnknownFormat    = errors.New("secret_vault: unknown ciphertext format; plaintext fallback refused")
	ErrMasterKeyMissing = errors.New("secret_vault: TERAX_VAULT_MASTER_KEY is not set")
	ErrMasterKeyWeak    = errors.New("secret_vault: TERAX_VAULT_MASTER_KEY must be at least 16 bytes")
	ErrInvalidCipher    = errors.New("secret_vault: invalid ciphertext payload")
)

// IsProtected 判断字符串是否已是本库支持的任一密文格式。
func IsProtected(v string) bool {
	return strings.HasPrefix(v, PrefixDPAPI) ||
		strings.HasPrefix(v, PrefixLocal) ||
		strings.HasPrefix(v, PrefixEnvKey)
}

// Protect 使用默认隔离域加密敏感字符串。
func Protect(plain string) (string, error) {
	return ProtectWithDomain(plain, DefaultDomain)
}

// Unprotect 使用默认隔离域解密敏感字符串（严格拒绝明文回退）。
func Unprotect(stored string) (string, error) {
	return UnprotectWithDomain(stored, DefaultDomain)
}

// ProtectWithDomain 使用指定隔离域加密敏感字符串：
// 1. 若配置了 TERAX_VAULT_MASTER_KEY，则跨平台统一使用 vault:v1:（AES-256-GCM）；
// 2. 否则 Windows 使用 DPAPI (CurrentUser) 输出 dpapi:v1:，非 Windows 使用本地 0600 随机主密钥输出 local:v2:。
func ProtectWithDomain(plain, domain string) (string, error) {
	if plain == "" {
		return "", nil
	}
	if IsProtected(plain) {
		return plain, nil
	}
	domain = normalizeDomain(domain)
	if envKey, ok, err := loadEnvMasterKey(); err != nil {
		return "", err
	} else if ok {
		return sealAESGCM(plain, domain, envKey, PrefixEnvKey, "terax.env.kdf.v1|")
	}
	return protectPlatform(plain, domain)
}

// UnprotectWithDomain 使用指定隔离域解密敏感字符串，严格拒绝明文回退。
func UnprotectWithDomain(stored, domain string) (string, error) {
	if stored == "" {
		return "", nil
	}
	domain = normalizeDomain(domain)
	if strings.HasPrefix(stored, PrefixEnvKey) {
		envKey, ok, err := loadEnvMasterKey()
		if err != nil {
			return "", err
		}
		if !ok {
			return "", ErrMasterKeyMissing
		}
		return openAESGCM(stored, domain, envKey, PrefixEnvKey, "terax.env.kdf.v1|")
	}
	return unprotectPlatform(stored, domain)
}

// UnprotectOrLegacy 兼容历史存量明文迁移：若为密文则严格解密，若为未加密明文则原样返回（供读取旧库后回写升级使用）。
func UnprotectOrLegacy(stored, domain string) (string, error) {
	if stored == "" {
		return "", nil
	}
	if !IsProtected(stored) {
		return stored, nil
	}
	return UnprotectWithDomain(stored, domain)
}

// GenerateMasterKeyHex 生成 256 位密码学安全随机主密钥（64 位小写 hex），适用于 TERAX_VAULT_MASTER_KEY。
func GenerateMasterKeyHex() (string, error) {
	buf := make([]byte, masterKeySize)
	if _, err := io.ReadFull(rand.Reader, buf); err != nil {
		return "", fmt.Errorf("secret_vault: generate master key: %w", err)
	}
	return hex.EncodeToString(buf), nil
}

// MaskSecret 返回适合管理后台展示或日志核对的脱敏摘要，永不回显完整明文。
func MaskSecret(plain string) string {
	s := strings.TrimSpace(plain)
	if s == "" {
		return ""
	}
	runes := []rune(s)
	n := len(runes)
	if n <= 4 {
		return "****"
	}
	if n <= 8 {
		return string(runes[:2]) + "****" + string(runes[n-2:])
	}
	return string(runes[:4]) + "****" + string(runes[n-4:])
}

func normalizeDomain(domain string) string {
	d := strings.TrimSpace(domain)
	if d == "" {
		return DefaultDomain
	}
	return d
}

func loadEnvMasterKey() ([]byte, bool, error) {
	raw := strings.TrimSpace(os.Getenv(EnvMasterKey))
	if raw == "" {
		return nil, false, nil
	}
	if len(raw) == masterKeySize*2 {
		if decoded, err := hex.DecodeString(raw); err == nil && len(decoded) == masterKeySize {
			return decoded, true, nil
		}
	}
	if len(raw) < 16 {
		return nil, false, ErrMasterKeyWeak
	}
	sum := sha256.Sum256([]byte("terax.vault.env_master.v1|" + raw))
	return sum[:], true, nil
}

func deriveSubKey(master []byte, kdfPrefix, domain string) []byte {
	mac := hmac.New(sha256.New, master)
	_, _ = mac.Write([]byte(kdfPrefix + domain))
	return mac.Sum(nil)
}

func sealAESGCM(plain, domain string, master []byte, prefix, kdfPrefix string) (string, error) {
	key := deriveSubKey(master, kdfPrefix, domain)
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	sealed := gcm.Seal(nonce, nonce, []byte(plain), []byte(domain))
	return prefix + base64.StdEncoding.EncodeToString(sealed), nil
}

func openAESGCM(stored, domain string, master []byte, prefix, kdfPrefix string) (string, error) {
	if !strings.HasPrefix(stored, prefix) {
		return "", ErrUnknownFormat
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(stored, prefix))
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrInvalidCipher, err)
	}
	key := deriveSubKey(master, kdfPrefix, domain)
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(raw) < gcm.NonceSize() {
		return "", ErrInvalidCipher
	}
	plain, err := gcm.Open(nil, raw[:gcm.NonceSize()], raw[gcm.NonceSize():], []byte(domain))
	if err != nil {
		return "", fmt.Errorf("secret_vault: decrypt failed: %w", err)
	}
	return string(plain), nil
}
