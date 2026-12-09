package base

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"net/http"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"

	"terax_server/config"
)

const (
	AdminSessionCookieName = "terax_admin_token"
	AdminCSRFCookieName    = "terax_csrf_token"
	AdminCSRFHeaderName    = "X-CSRF-Token"
	CtxAuthViaCookie       = "authViaCookie"
)

// AdminTokenDigest 将管理员 JWT 转为固定前缀的 SHA-256 摘要，避免 Redis 中出现可重放的明文 Bearer Token。
func AdminTokenDigest(token string) string {
	trimmed := strings.TrimSpace(token)
	if trimmed == "" {
		return ""
	}
	if strings.HasPrefix(trimmed, "sha256:") && len(trimmed) == len("sha256:")+64 {
		return trimmed
	}
	sum := sha256.Sum256([]byte(trimmed))
	return "sha256:" + hex.EncodeToString(sum[:])
}

// adminTokenHashFromStored 从已存储的摘要或原始 token 中提取 64 位 SHA-256 hex。
func adminTokenHashFromStored(stored string) string {
	trimmed := strings.TrimSpace(stored)
	if trimmed == "" {
		return ""
	}
	if strings.HasPrefix(trimmed, "sha256:") && len(trimmed) == len("sha256:")+64 {
		return strings.TrimPrefix(trimmed, "sha256:")
	}
	return apiAccessTokenHash(trimmed)
}

func isSecureCookieRequest(c *gin.Context) bool {
	if c == nil || c.Request == nil {
		return config.C.App.IsProduction()
	}
	if c.Request.TLS != nil {
		return true
	}
	if strings.EqualFold(strings.TrimSpace(c.GetHeader("X-Forwarded-Proto")), "https") {
		return true
	}
	return config.C.App.IsProduction()
}

func generateCSRFToken() string {
	var buf [32]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return ""
	}
	return hex.EncodeToString(buf[:])
}

// SetAdminSessionCookies 下发 HttpOnly 管理员会话 Cookie 与 Double-Submit CSRF Cookie。
func SetAdminSessionCookies(c *gin.Context, token string) string {
	if c == nil || strings.TrimSpace(token) == "" {
		return ""
	}
	maxAge := config.C.App.TokenPeriod
	if maxAge <= 0 {
		maxAge = 86400
	}
	secure := isSecureCookieRequest(c)
	csrfToken := generateCSRFToken()

	http.SetCookie(c.Writer, &http.Cookie{
		Name:     AdminSessionCookieName,
		Value:    token,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	})
	if csrfToken != "" {
		http.SetCookie(c.Writer, &http.Cookie{
			Name:     AdminCSRFCookieName,
			Value:    csrfToken,
			Path:     "/",
			MaxAge:   maxAge,
			HttpOnly: false,
			Secure:   secure,
			SameSite: http.SameSiteLaxMode,
		})
	}
	return csrfToken
}

// ClearAdminSessionCookies 登出时同步清除会话与 CSRF Cookie。
func ClearAdminSessionCookies(c *gin.Context) {
	if c == nil {
		return
	}
	secure := isSecureCookieRequest(c)
	for _, name := range []string{AdminSessionCookieName, AdminCSRFCookieName} {
		http.SetCookie(c.Writer, &http.Cookie{
			Name:     name,
			Value:    "",
			Path:     "/",
			MaxAge:   -1,
			HttpOnly: name == AdminSessionCookieName,
			Secure:   secure,
			SameSite: http.SameSiteLaxMode,
		})
	}
}

// ExtractAdminAuthToken 优先从 Authorization: Bearer 读取，缺失时回退至 HttpOnly Cookie。
func ExtractAdminAuthToken(c *gin.Context) (token string, viaCookie bool) {
	if bearer := ExtractBearerToken(c); bearer != "" {
		return bearer, false
	}
	if c == nil || c.Request == nil {
		return "", false
	}
	cookieVal, err := c.Cookie(AdminSessionCookieName)
	if err != nil {
		return "", false
	}
	cookieVal = strings.TrimSpace(cookieVal)
	if cookieVal == "" {
		return "", false
	}
	return cookieVal, true
}

func isStateChangingMethod(method string) bool {
	switch strings.ToUpper(strings.TrimSpace(method)) {
	case http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodTrace:
		return false
	default:
		return true
	}
}

func sameOriginHost(rawURL, expectedHost string) bool {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u.Host == "" {
		return false
	}
	return strings.EqualFold(u.Host, strings.TrimSpace(expectedHost))
}

// verifyRequestSameOriginIfPresent 在浏览器携带 Origin 或 Referer 头时强制校验同源，防止跨站登录 CSRF（Login CSRF）。
func verifyRequestSameOriginIfPresent(c *gin.Context) bool {
	if c == nil || c.Request == nil {
		return false
	}
	host := strings.TrimSpace(c.Request.Host)
	if origin := strings.TrimSpace(c.GetHeader("Origin")); origin != "" {
		return sameOriginHost(origin, host)
	}
	if referer := strings.TrimSpace(c.GetHeader("Referer")); referer != "" {
		return sameOriginHost(referer, host)
	}
	return true
}

// verifyCookieCSRF 对走 Cookie 鉴权的状态变更请求强制执行同源检查 + Double-Submit CSRF Token 比对。
func verifyCookieCSRF(c *gin.Context) bool {
	if c == nil || c.Request == nil || !isStateChangingMethod(c.Request.Method) {
		return true
	}
	if !verifyRequestSameOriginIfPresent(c) {
		return false
	}
	cookieCSRF, err := c.Cookie(AdminCSRFCookieName)
	if err != nil {
		return false
	}
	cookieCSRF = strings.TrimSpace(cookieCSRF)
	headerCSRF := strings.TrimSpace(c.GetHeader(AdminCSRFHeaderName))
	if len(cookieCSRF) < 16 || len(cookieCSRF) != len(headerCSRF) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(cookieCSRF), []byte(headerCSRF)) == 1
}
