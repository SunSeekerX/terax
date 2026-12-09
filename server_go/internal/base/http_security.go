package base

import (
	"errors"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"terax_server/config"
	"terax_server/pkg/logger"
	"terax_server/pkg/response"
)

var cloudflareProxyCIDRs = []string{
	"173.245.48.0/20", "103.21.244.0/22", "103.22.200.0/22", "103.31.4.0/22",
	"141.101.64.0/18", "108.162.192.0/18", "190.93.240.0/20", "188.114.96.0/20",
	"197.234.240.0/22", "198.41.128.0/17", "162.158.0.0/15", "104.16.0.0/13",
	"104.24.0.0/14", "172.64.0.0/13", "131.0.72.0/22",
	"2400:cb00::/32", "2606:4700::/32", "2803:f800::/32", "2405:b500::/32",
	"2405:8100::/32", "2a06:98c0::/29", "2c0f:f248::/32",
}

// TrustedProxyCIDRs 返回可信反代 CIDR 列表：默认仅信任本机回环（127.0.0.0/8, ::1/128），
// 可通过 app.trusted_proxies 追加内网反代网段，仅在显式开启 app.trust_cloudflare_proxies 时信任 Cloudflare 回源段。
func TrustedProxyCIDRs() []string {
	seen := map[string]bool{}
	out := make([]string, 0, 8)
	add := func(cidr string) {
		cidr = strings.TrimSpace(cidr)
		if cidr != "" && !seen[cidr] {
			seen[cidr] = true
			out = append(out, cidr)
		}
	}
	if len(config.C.App.TrustedProxies) > 0 {
		for _, cidr := range config.C.App.TrustedProxies {
			add(cidr)
		}
	} else {
		add("127.0.0.0/8")
		add("::1/128")
	}
	if config.C.App.TrustCloudflareProxies {
		for _, cidr := range cloudflareProxyCIDRs {
			add(cidr)
		}
	}
	return out
}

// DemoEnvGuard 演示环境限制写操作(对标 NestJS DemoEnvironmentGuard: 演示环境下只允许 GET 请求和 login/logout)
func DemoEnvGuard() gin.HandlerFunc {
	return func(c *gin.Context) {
		if !config.C.App.IsDemoEnv {
			c.Next()
			return
		}
		// GET 请求放行
		if c.Request.Method == "GET" {
			c.Next()
			return
		}
		// login/logout 放行
		path := c.Request.URL.Path
		if strings.HasSuffix(path, "/login") || strings.HasSuffix(path, "/logout") {
			c.Next()
			return
		}
		response.Fail(c, "演示环境,不允许操作")
		c.Abort()
	}
}

// SecurityHeaders 安全响应头,对齐 NestJS helmet({ contentSecurityPolicy: false }) 默认值;CSP/COEP 不发
var securityHeaders = [...][2]string{
	{"Cross-Origin-Opener-Policy", "same-origin"},
	{"Cross-Origin-Resource-Policy", "same-origin"},
	{"Origin-Agent-Cluster", "?1"},
	{"Referrer-Policy", "no-referrer"},
	{"Strict-Transport-Security", "max-age=31536000; includeSubDomains"},
	{"X-Content-Type-Options", "nosniff"},
	{"X-DNS-Prefetch-Control", "off"},
	{"X-Download-Options", "noopen"},
	{"X-Frame-Options", "SAMEORIGIN"},
	{"X-Permitted-Cross-Domain-Policies", "none"},
	{"X-XSS-Protection", "0"},
}

// SecurityHeaders 返回逐请求写安全响应头的中间件.
// 表是包级常量,循环里只做 map 写入,无分配无锁,对 relay 热路径开销可忽略.
func SecurityHeaders() gin.HandlerFunc {
	return func(c *gin.Context) {
		header := c.Writer.Header()
		for _, kv := range securityHeaders {
			header.Set(kv[0], kv[1])
		}
		c.Next()
	}
}

// RequireRelayConfigEnabled 功能开关门禁: 读 biz_relay_config(用 .Table 避免跨域 import relay model),
// 仅 '1'/'true' 视为开, 缺行(ErrRecordNotFound)按默认关(fail-closed), 其余查询错误记 warn 返回系统繁忙.
// allowDev=true 且 APP_ENV=development 时无条件放行(不读 DB).
func RequireRelayConfigEnabled(db *gorm.DB, configKey, logTag, disabledMsg string, allowDev bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		if allowDev && config.C.App.Env == "development" {
			c.Next()
			return
		}
		var row SysConfig
		err := db.Table("sys_config").Where("config_key = ?", configKey).First(&row).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			logger.L.Warnf("[%s] 读取 %s 配置失败: %v", logTag, configKey, err)
			response.Fail(c, "系统繁忙,请稍后重试")
			c.Abort()
			return
		}
		if err != nil || (row.ConfigValue != "1" && row.ConfigValue != "true") {
			response.Forbidden(c, disabledMsg)
			c.Abort()
			return
		}
		c.Next()
	}
}
