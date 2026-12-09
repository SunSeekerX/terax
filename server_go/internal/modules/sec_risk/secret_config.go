package sec_risk

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	secretvault "terax_server/internal/kit/secret_vault"
	"terax_server/pkg/ssrfguard"
)

const (
	vaultDomainCFSync     = "terax.sec_risk.cf_sync.v1"
	vaultDomainRustFSWORM = "terax.sec_risk.rustfs_worm.v1"
	vaultDomainTurnstile  = "terax.sec_risk.turnstile.v1"
)

type cfSyncConfigView struct {
	CFSyncConfig
	APITokenConfigured bool   `json:"apiTokenConfigured"`
	APITokenMasked     string `json:"apiTokenMasked"`
}

type rustfsWORMConfigView struct {
	RustFSWORMConfig
	SecretKeyConfigured bool   `json:"secretKeyConfigured"`
	SecretKeyMasked     string `json:"secretKeyMasked"`
}

type turnstileGlobalConfigView struct {
	TurnstileGlobalConfig
	SecretKeyConfigured bool   `json:"secretKeyConfigured"`
	SecretKeyMasked     string `json:"secretKeyMasked"`
}

func buildCFSyncConfigView(cfg CFSyncConfig) cfSyncConfigView {
	raw := strings.TrimSpace(cfg.APIToken)
	cfg.APIToken = ""
	return cfSyncConfigView{
		CFSyncConfig:       cfg,
		APITokenConfigured: raw != "",
		APITokenMasked:     secretvault.MaskSecret(raw),
	}
}

func buildRustFSWORMConfigView(cfg RustFSWORMConfig) rustfsWORMConfigView {
	raw := strings.TrimSpace(cfg.SecretKey)
	cfg.SecretKey = ""
	return rustfsWORMConfigView{
		RustFSWORMConfig:    cfg,
		SecretKeyConfigured: raw != "",
		SecretKeyMasked:     secretvault.MaskSecret(raw),
	}
}

func buildTurnstileGlobalConfigView(cfg TurnstileGlobalConfig) turnstileGlobalConfigView {
	raw := strings.TrimSpace(cfg.SecretKey)
	cfg.SecretKey = ""
	return turnstileGlobalConfigView{
		TurnstileGlobalConfig: cfg,
		SecretKeyConfigured:   raw != "",
		SecretKeyMasked:       secretvault.MaskSecret(raw),
	}
}

func unsealSnapshotSecrets(snap *l1Snapshot) {
	if snap == nil {
		return
	}
	if snap.cfSync.APIToken != "" {
		plain, err := secretvault.UnprotectOrLegacy(snap.cfSync.APIToken, vaultDomainCFSync)
		if err != nil {
			secLog.Warnf("[SecRisk] 解密 cf_sync_config.apiToken 失败，已置空以防使用密文: %v", err)
			snap.cfSync.APIToken = ""
		} else {
			snap.cfSync.APIToken = plain
		}
	}
	if snap.rustfs.SecretKey != "" {
		plain, err := secretvault.UnprotectOrLegacy(snap.rustfs.SecretKey, vaultDomainRustFSWORM)
		if err != nil {
			secLog.Warnf("[SecRisk] 解密 rustfs_worm_config.secretKey 失败，已置空以防使用密文: %v", err)
			snap.rustfs.SecretKey = ""
		} else {
			snap.rustfs.SecretKey = plain
		}
	}
	if snap.turnstile.SecretKey != "" {
		plain, err := secretvault.UnprotectOrLegacy(snap.turnstile.SecretKey, vaultDomainTurnstile)
		if err != nil {
			secLog.Warnf("[SecRisk] 解密 turnstile_global_config.secretKey 失败，已置空以防使用密文: %v", err)
			snap.turnstile.SecretKey = ""
		} else {
			snap.turnstile.SecretKey = plain
		}
	}
}

// sealConfigPayloadForStorage 在写库前移除只读回显字段，并把敏感凭据加密为金库密文；
// 若管理员提交时将密码框留空且未传 clear 标记，则自动保留并重新封存既有密钥。
func sealConfigPayloadForStorage(key string, body map[string]interface{}, existing *l1Snapshot) ([]byte, error) {
	clean := make(map[string]interface{}, len(body))
	for k, v := range body {
		clean[k] = v
	}

	switch key {
	case "cf_sync_config":
		delete(clean, "apiTokenConfigured")
		delete(clean, "apiTokenMasked")
		clearRequested := boolField(clean, "clearApiToken")
		delete(clean, "clearApiToken")
		accountID := stringField(clean, "accountId")
		if accountID != "" {
			validAccountID, err := validateCloudflareID("Account ID", accountID)
			if err != nil {
				return nil, err
			}
			clean["accountId"] = validAccountID
			accountID = validAccountID
		}
		for _, lk := range []struct {
			field string
			label string
		}{{"listIdV4", "IPv4 List ID"}, {"listIdV6", "IPv6 List ID"}} {
			if lv := stringField(clean, lk.field); lv != "" {
				validListID, err := validateCloudflareID(lk.label, lv)
				if err != nil {
					return nil, err
				}
				clean[lk.field] = validListID
			}
		}
		prev := ""
		if existing != nil {
			prev = existing.cfSync.APIToken
			incomingToken := stringField(clean, "apiToken")
			if !clearRequested && incomingToken == "" && strings.TrimSpace(prev) != "" &&
				accountID != strings.TrimSpace(existing.cfSync.AccountID) {
				return nil, fmt.Errorf("变更 Cloudflare Account ID 时必须重新填写 API Token")
			}
		}
		if err := sealMapSecretField(clean, "apiToken", prev, clearRequested, vaultDomainCFSync); err != nil {
			return nil, err
		}
	case "rustfs_worm_config":
		delete(clean, "secretKeyConfigured")
		delete(clean, "secretKeyMasked")
		clearRequested := boolField(clean, "clearSecretKey")
		delete(clean, "clearSecretKey")
		endpoint := stringField(clean, "endpoint")
		if endpoint != "" {
			parsed, err := url.Parse(endpoint)
			if err != nil || parsed == nil || (parsed.Scheme != "https" && parsed.Scheme != "http") {
				return nil, fmt.Errorf("无效的 RustFS Endpoint（仅允许合法 http/https 地址）")
			}
			host := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(parsed.Hostname())), ".")
			if host == "" {
				return nil, fmt.Errorf("无效的 RustFS Endpoint（缺少主机名）")
			}
			if ssrfguard.IsLoopbackOrPrivateHost(host) || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") {
				return nil, fmt.Errorf("无效的 RustFS Endpoint: 拒绝回环或内网地址")
			}
			clean["endpoint"] = endpoint
		}
		accessKey := stringField(clean, "accessKey")
		prev := ""
		if existing != nil {
			prev = existing.rustfs.SecretKey
			incomingSecret := stringField(clean, "secretKey")
			if !clearRequested && incomingSecret == "" && strings.TrimSpace(prev) != "" &&
				(endpoint != strings.TrimSpace(existing.rustfs.Endpoint) || accessKey != strings.TrimSpace(existing.rustfs.AccessKey)) {
				return nil, fmt.Errorf("变更 RustFS Endpoint 或 AccessKey 时必须重新填写 SecretKey")
			}
		}
		if err := sealMapSecretField(clean, "secretKey", prev, clearRequested, vaultDomainRustFSWORM); err != nil {
			return nil, err
		}
	case "turnstile_global_config":
		delete(clean, "secretKeyConfigured")
		delete(clean, "secretKeyMasked")
		clearRequested := boolField(clean, "clearSecretKey")
		delete(clean, "clearSecretKey")
		prev := ""
		if existing != nil {
			prev = existing.turnstile.SecretKey
		}
		if err := sealMapSecretField(clean, "secretKey", prev, clearRequested, vaultDomainTurnstile); err != nil {
			return nil, err
		}
	}

	return json.Marshal(clean)
}

func boolField(m map[string]interface{}, key string) bool {
	v, ok := m[key]
	if !ok || v == nil {
		return false
	}
	b, _ := v.(bool)
	return b
}

func stringField(m map[string]interface{}, key string) string {
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	s, _ := v.(string)
	return strings.TrimSpace(s)
}

func sealMapSecretField(m map[string]interface{}, field, existingPlain string, clearRequested bool, domain string) error {
	if clearRequested {
		m[field] = ""
		return nil
	}
	incoming := ""
	if raw, ok := m[field]; ok && raw != nil {
		if s, ok := raw.(string); ok {
			incoming = strings.TrimSpace(s)
		}
	}
	plain := incoming
	if plain == "" {
		plain = strings.TrimSpace(existingPlain)
	}
	if plain == "" {
		m[field] = ""
		return nil
	}
	sealed, err := secretvault.ProtectWithDomain(plain, domain)
	if err != nil {
		return fmt.Errorf("加密字段 %s 失败: %w", field, err)
	}
	m[field] = sealed
	return nil
}
