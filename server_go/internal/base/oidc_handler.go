package base

// OIDC/SSO 管理后台单点登录(对齐 NestJS oidc.service.ts)
// 安全: discovery + PKCE + state 防重放 + id_token 验签(JWKS) + nonce 校验
// 身份映射: id_token 的 preferred_username/email 匹配 sys_user.userName,不自动建号
// [未经真实 IdP 验证,上线前需冒烟]

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"github.com/gin-gonic/gin"
	"github.com/go-jose/go-jose/v4"
	josejwt "github.com/go-jose/go-jose/v4/jwt"
	"gorm.io/gorm"
	"io"
	"net/http"
	"net/url"
	"terax_server/config"
	secretvault "terax_server/internal/kit/secret_vault"
	"terax_server/pkg/logger"
	rds "terax_server/pkg/redis"
	"terax_server/pkg/response"
	"terax_server/pkg/ssrfguard"
	"terax_server/pkg/utils"
	"slices"
	"strings"
	"sync"
	"time"
)

type oidcConfig struct {
	Enabled       bool   `json:"enabled"`
	Issuer        string `json:"issuer"`
	ClientID      string `json:"clientId"`
	ClientSecret  string `json:"clientSecret"`
	RedirectURI   string `json:"redirectUri"`
	Scope         string `json:"scope"`
	UsernameClaim string `json:"usernameClaim"`
}

type discoveryDoc struct {
	AuthEndpoint  string `json:"authorization_endpoint"`
	TokenEndpoint string `json:"token_endpoint"`
	JwksURI       string `json:"jwks_uri"`
	Issuer        string `json:"issuer"`
}

type OidcHandler struct {
	DB      *gorm.DB
	AuthSvc *AuthService
	// discovery 缓存(按 issuer 隔离:改 oidc_config.issuer 后旧元数据立即失效,不再返回旧 IdP 的端点/JWKS)
	mu           sync.RWMutex
	cached       *discoveryDoc
	cachedAt     time.Time
	cachedIssuer string
}

const oidcFlowTTL = 600 * time.Second

const oidcFlowKeyPrefix = "terax:admin:oidc_flow:"
const oidcMaxResponseBytes = 2 << 20 // 2 MiB

// OIDC discovery/token/JWKS 外呼统一走防 SSRF + 禁重定向 + 超时的专用 Client。
var oidcHTTPClient = &http.Client{
	Timeout: 15 * time.Second,
	Transport: &http.Transport{
		DialContext:           ssrfguard.SSRFSafeDialContext,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 10 * time.Second,
	},
	CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

func validateOIDCEndpointURL(raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Hostname() == "" || u.User != nil {
		return fmt.Errorf("invalid OIDC endpoint URL")
	}
	scheme := strings.ToLower(u.Scheme)
	if config.C.App.IsProduction() {
		if scheme != "https" {
			return fmt.Errorf("OIDC endpoint must use https in production")
		}
	} else if scheme != "https" && scheme != "http" {
		return fmt.Errorf("OIDC endpoint must use http/https")
	}
	return nil
}

func (h *OidcHandler) getConfig() *oidcConfig {
	var cfg SysConfig
	if err := h.DB.Where("config_key = ?", "oidc_config").First(&cfg).Error; err != nil {
		return nil
	}
	oidc, err := parseCanonicalOIDCConfig(cfg.ConfigValue, false)
	if err != nil || !oidc.Enabled {
		return nil
	}
	if secretvault.IsProtected(oidc.ClientSecret) {
		plain, err := secretvault.UnprotectWithDomain(oidc.ClientSecret, config.ConfigVaultDomain)
		if err != nil {
			logger.L.Warnf("[OIDC] 解密 clientSecret 失败: %v", err)
			return nil
		}
		oidc.ClientSecret = plain
	}
	return &oidc
}

func (h *OidcHandler) discover(issuer string) (*discoveryDoc, error) {
	if err := validateOIDCEndpointURL(issuer); err != nil {
		return nil, err
	}
	h.mu.RLock()
	if h.cached != nil && h.cachedIssuer == issuer && time.Since(h.cachedAt) < time.Hour {
		doc := h.cached
		h.mu.RUnlock()
		return doc, nil
	}
	h.mu.RUnlock()

	discoveryURL := strings.TrimRight(issuer, "/") + "/.well-known/openid-configuration"
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, discoveryURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := oidcHTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("OIDC discovery failed (%d)", resp.StatusCode)
	}
	var doc discoveryDoc
	if err := json.NewDecoder(io.LimitReader(resp.Body, oidcMaxResponseBytes)).Decode(&doc); err != nil {
		return nil, err
	}
	if err := validateOIDCEndpointURL(doc.AuthEndpoint); err != nil {
		return nil, fmt.Errorf("invalid authorization_endpoint: %w", err)
	}
	if err := validateOIDCEndpointURL(doc.TokenEndpoint); err != nil {
		return nil, fmt.Errorf("invalid token_endpoint: %w", err)
	}
	if err := validateOIDCEndpointURL(doc.JwksURI); err != nil {
		return nil, fmt.Errorf("invalid jwks_uri: %w", err)
	}
	h.mu.Lock()
	h.cached = &doc
	h.cachedAt = time.Now()
	h.cachedIssuer = issuer
	h.mu.Unlock()
	return &doc, nil
}

// Status GET /oidc/status - 前端探测 OIDC 是否启用
func (h *OidcHandler) Status(c *gin.Context) {
	cfg := h.getConfig()
	response.Ok(c, gin.H{"enabled": cfg != nil})
}

// Start GET /oidc/start - 发起授权
func (h *OidcHandler) Start(c *gin.Context) {
	cfg := h.getConfig()
	if cfg == nil {
		response.Fail(c, "OIDC 未启用")
		return
	}
	doc, err := h.discover(cfg.Issuer)
	if err != nil {
		response.UserError(c, "OIDC discovery 失败", err)
		return
	}
	state := utils.RandomHex(16)
	nonce := utils.RandomHex(16)
	verifier := randomBase64URL(32)
	challenge := sha256Base64URL(verifier)

	flowData, _ := json.Marshal(map[string]string{"nonce": nonce, "verifier": verifier})
	// state 写失败必须中止:否则前端拿到授权 URL 跳去 IdP,回调时本地无 state 必报"无效或已过期"
	if err := rds.Client.Set(context.Background(), oidcFlowKeyPrefix+state, string(flowData), oidcFlowTTL).Err(); err != nil {
		response.Fail(c, "OIDC 状态存储失败,请稍后重试")
		return
	}

	scope := cfg.Scope
	if scope == "" {
		scope = "openid profile email"
	}
	params := url.Values{
		"response_type":         {"code"},
		"client_id":             {cfg.ClientID},
		"redirect_uri":          {cfg.RedirectURI},
		"scope":                 {scope},
		"state":                 {state},
		"nonce":                 {nonce},
		"code_challenge":        {challenge},
		"code_challenge_method": {"S256"},
	}
	response.Ok(c, gin.H{"url": doc.AuthEndpoint + "?" + params.Encode()})
}

// Callback GET /oidc/callback - 回调处理
func (h *OidcHandler) Callback(c *gin.Context) {
	MarkAPIAccessAdminAttempt(c, "")
	auditContext, captureAudit := captureAPIAccessAdminContext(c)
	defer captureAudit()
	completed := false
	ip := c.ClientIP()
	userAgent := c.GetHeader("User-Agent")
	defer func() {
		if !completed {
			h.AuthSvc.WriteLoginLog("", ip, userAgent, "1", "OIDC SSO 登录失败", "oidc")
		}
	}()
	code := c.Query("code")
	state := c.Query("state")
	if code == "" || state == "" {
		response.Fail(c, "缺少 code/state")
		return
	}
	cfg := h.getConfig()
	if cfg == nil {
		response.Fail(c, "OIDC 未启用")
		return
	}

	// GETDEL 原子消费 state
	ctx := context.Background()
	flowRaw, err := rds.Client.GetDel(ctx, oidcFlowKeyPrefix+state).Result()
	if err != nil || flowRaw == "" {
		response.Fail(c, "state 无效或已过期")
		return
	}
	var flow struct{ Nonce, Verifier string }
	json.Unmarshal([]byte(flowRaw), &flow)

	doc, err := h.discover(cfg.Issuer)
	if err != nil {
		response.Fail(c, "OIDC discovery 失败")
		return
	}

	// 换 token
	tokenBody := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {cfg.RedirectURI},
		"client_id":     {cfg.ClientID},
		"client_secret": {cfg.ClientSecret},
		"code_verifier": {flow.Verifier},
	}
	tokenReq, err := http.NewRequestWithContext(c.Request.Context(), http.MethodPost, doc.TokenEndpoint, strings.NewReader(tokenBody.Encode()))
	if err != nil {
		response.Fail(c, "OIDC token 交换失败")
		return
	}
	tokenReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	tokenResp, err := oidcHTTPClient.Do(tokenReq)
	if err != nil {
		response.Fail(c, "OIDC token 交换失败")
		return
	}
	// 关 Body 排在 status 检查前:4xx/5xx 早退时也必须关闭响应体,避免连接泄漏
	defer tokenResp.Body.Close()
	if tokenResp.StatusCode < 200 || tokenResp.StatusCode >= 300 {
		response.Fail(c, "OIDC token 交换失败")
		return
	}
	var tokens struct {
		IDToken string `json:"id_token"`
	}
	_ = json.NewDecoder(io.LimitReader(tokenResp.Body, oidcMaxResponseBytes)).Decode(&tokens)
	if tokens.IDToken == "" {
		response.Fail(c, "OIDC 未返回 id_token")
		return
	}

	// 验签 id_token (JWKS)
	claims, err := h.verifyIDToken(tokens.IDToken, doc, cfg)
	if err != nil {
		response.UserError(c, "id_token 验证失败", err)
		return
	}
	if claims["nonce"] != flow.Nonce {
		response.Fail(c, "OIDC nonce 不匹配")
		return
	}

	// 用户映射
	usernameClaim := cfg.UsernameClaim
	if usernameClaim == "" {
		usernameClaim = "preferred_username"
	}
	username, _ := claims[usernameClaim].(string)
	if username == "" {
		username, _ = claims["email"].(string)
	}
	if username == "" {
		response.Fail(c, "id_token 缺少用户名 claim")
		return
	}
	var user SysUser
	if err := h.DB.Where("user_name = ? AND del_flag = '0' AND status = '0'", username).First(&user).Error; err != nil {
		response.Fail(c, "该 SSO 账号未在系统注册或已停用,请联系管理员")
		return
	}
	logger.L.Infof("[OIDC] SSO 登录成功 username=%s userId=%d", username, user.UserID)
	// 签发 JWT + 注册在线会话(与密码登录同一链路)
	result, err := h.AuthSvc.LoginByUserID(auditContext, int(user.UserID), ip, userAgent)
	if err != nil {
		response.UserError(c, "签发会话失败", err)
		return
	}
	completed = true
	SetAPIAccessAdmin(c, result.UserID, result.UserName, result.SessionID, result.Token)
	SetAdminSessionCookies(c, result.Token)
	response.Created(c, result)
}

func (h *OidcHandler) verifyIDToken(rawToken string, doc *discoveryDoc, cfg *oidcConfig) (map[string]interface{}, error) {
	if err := validateOIDCEndpointURL(doc.JwksURI); err != nil {
		return nil, err
	}
	// 获取 JWKS
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, doc.JwksURI, nil)
	if err != nil {
		return nil, err
	}
	resp, err := oidcHTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("fetch JWKS failed (%d)", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, oidcMaxResponseBytes+1))
	if err != nil || len(body) > oidcMaxResponseBytes {
		return nil, fmt.Errorf("JWKS response too large or unreadable")
	}
	var jwks jose.JSONWebKeySet
	if err := json.Unmarshal(body, &jwks); err != nil {
		return nil, fmt.Errorf("parse JWKS: %w", err)
	}

	// 解析 JWT
	tok, err := josejwt.ParseSigned(rawToken, []jose.SignatureAlgorithm{jose.RS256, jose.ES256})
	if err != nil {
		return nil, fmt.Errorf("parse id_token: %w", err)
	}

	// 从 JWKS 取对应 key 验签
	var claims map[string]interface{}
	if err := tok.Claims(jwks, &claims); err != nil {
		return nil, fmt.Errorf("verify signature: %w", err)
	}

	// 校验 issuer + audience
	iss, _ := claims["iss"].(string)
	if iss != doc.Issuer {
		return nil, fmt.Errorf("issuer mismatch: %s != %s", iss, doc.Issuer)
	}
	aud := claimsAudience(claims)
	if !slices.Contains(aud, cfg.ClientID) {
		return nil, fmt.Errorf("audience mismatch")
	}
	// 强制要求存在且未过期的 exp 声明
	exp, ok := claims["exp"].(float64)
	if !ok || exp <= 0 || time.Now().Unix() > int64(exp) {
		return nil, fmt.Errorf("token expired or missing exp")
	}
	return claims, nil
}

func claimsAudience(claims map[string]interface{}) []string {
	switch v := claims["aud"].(type) {
	case string:
		return []string{v}
	case []interface{}:
		var out []string
		for _, a := range v {
			if s, ok := a.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

func randomBase64URL(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func sha256Base64URL(s string) string {
	h := sha256.Sum256([]byte(s))
	return base64.RawURLEncoding.EncodeToString(h[:])
}
