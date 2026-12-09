package sec_risk

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"terax_server/internal/base"
	"terax_server/pkg/types"
	"terax_server/pkg/utils"
)

type rawInboundPathCtxKey struct{}

// RawInboundPath 读取 prefixAlias 之前的原始入站路径
func RawInboundPath(r *http.Request) string {
	if r == nil {
		return ""
	}
	if v, ok := r.Context().Value(rawInboundPathCtxKey{}).(string); ok && v != "" {
		return v
	}
	return r.URL.Path
}

// 安全放行前缀：绝不误伤 ACME 证书签发、favicon、Web3 清单与正常前端发版旧静态资源
var safeNoTrapPrefixes = []string{"/.well-known/", "/favicon.ico", "/tonconnect-manifest.json", "/sitemap.xml"}

func isSafeExemptPath(lowerPath string) bool {
	for _, p := range safeNoTrapPrefixes {
		if lowerPath == p || strings.HasPrefix(lowerPath, p) {
			return true
		}
	}
	return false
}

func resolveRequestScope(rawPath string) string {
	p := strings.ToLower(strings.TrimSpace(rawPath))
	for _, pref := range []string{"/api-go", "/api-nest", "/api"} {
		if p == pref {
			p = "/"
			break
		}
		if strings.HasPrefix(p, pref+"/") {
			p = p[len(pref):]
			break
		}
	}
	switch {
	case strings.HasPrefix(p, "/payment/webhook/") || strings.Contains(p, "/webhooks/"):
		return "webhook"
	case strings.HasPrefix(p, "/admin/") || p == "/admin" ||
		strings.HasPrefix(p, "/terax/admin/") || p == "/terax/admin" ||
		strings.HasPrefix(p, "/system/") || strings.HasPrefix(p, "/monitor/") ||
		strings.HasPrefix(p, "/sec-risk/") || p == "/login" || p == "/logout" ||
		p == "/getinfo" || p == "/getrouters" || p == "/check-captcha-required" || p == "/captchaimage" ||
		strings.HasPrefix(p, "/oidc/") || strings.HasPrefix(p, "/totp") || strings.HasPrefix(p, "/ws"):
		return "admin"
	default:
		return "global"
	}
}

func crossSiteBrowserNavigation(r *http.Request) bool {
	if r == nil || (r.Method != http.MethodGet && r.Method != http.MethodHead) {
		return false
	}
	if !strings.EqualFold(r.Header.Get("Sec-Fetch-Site"), "cross-site") {
		return false
	}
	mode := strings.ToLower(strings.TrimSpace(r.Header.Get("Sec-Fetch-Mode")))
	return mode == "navigate" || mode == "no-cors"
}

// IngressMiddleware 必须挂载在 prefixAlias 之前（pathGuard 之后）！
// 负责：① 保存原始路径 ② 硬白名单（含作用域） ③ robots.txt 诱饵 ④ 金丝雀 Key 截获（防 CSRF 误杀 + 遵守策略模式） ⑤ L1 无锁封禁拦截（按业务作用域） ⑥ 5 合 1 蜜罐 & 有界 Tarpit ⑦ 高危扫描器 UA 拦截
func (s *Service) IngressMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rawPath := r.URL.Path
		ctx := context.WithValue(r.Context(), rawInboundPathCtxKey{}, rawPath)
		r = r.WithContext(ctx)

		clientIP, peerIP := s.ExtractClientIP(r.RemoteAddr, r.Header.Get("X-Forwarded-For"), r.Header.Get("X-Real-Ip"))
		reqScope := resolveRequestScope(rawPath)
		snap := s.Snapshot()
		if !snap.engine.Enabled {
			next.ServeHTTP(w, r)
			return
		}

		// 1. robots.txt 动态诱饵输出（优先放行，永不误封搜索引擎）
		if r.Method == http.MethodGet && rawPath == "/robots.txt" && snap.engine.RobotsBaitEnabled && len(snap.robotsBaits) > 0 {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.Header().Set("Cache-Control", "public, max-age=3600")
			var b strings.Builder
			b.WriteString("User-agent: *\nAllow: /\n")
			for _, bait := range snap.robotsBaits {
				b.WriteString("Disallow: ")
				b.WriteString(bait)
				b.WriteByte('\n')
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(b.String()))
			return
		}

		// 金丝雀只认认证头（绝不因客户端伪造 Sec-Fetch-Site 跳过检测）。
		if _, canaryMode := s.PolicyMode("honeypot_canary_key"); canaryMode != "disabled" {
			if canaryKey, hp, hit := s.matchCanaryKey(r, snap); hit {
				s.handleCanaryKeyHit(r, clientIP, peerIP, rawPath, canaryKey, hp, canaryMode)
				if canaryMode == "enforce" {
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(http.StatusUnauthorized)
					_, _ = w.Write([]byte(`{"error":{"message":"Invalid API Key","type":"invalid_request_error"}}`))
					return
				}
			}
		}

		// 3. 作用域/全局不可封禁白名单豁免
		if s.IsWhitelistedForScope(clientIP, reqScope) {
			next.ServeHTTP(w, r)
			return
		}

		// 4. L1 无锁封禁拦截（按业务作用域隔离，不跨业务误杀）
		if entry, banned := s.CheckBanForScope(clientIP, reqScope); banned {
			s.EnqueueEvent(RiskEventRow{
				Category: "ban_hit", RuleCode: entry.Source, Mode: "enforce", Action: "block", Severity: "medium",
				ClientIP: clientIP, PeerIP: peerIP, Method: r.Method, RawPath: rawPath, RequestHost: r.Host,
				StatusCode: http.StatusForbidden, UserAgent: r.UserAgent(),
				Detail: fmt.Sprintf(`{"reason":%q,"scope":%q,"requestScope":%q}`, entry.Reason, entry.Scope, reqScope),
			})
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"code":403,"msg":"访问受限，您的 IP 已被安全风控系统拦截"}`))
			return
		}

		lowerPath := strings.ToLower(rawPath)
		// 5. 5 合 1 蜜罐路径 / 假后台 / robots 诱饵匹配（遵守规则 disabled/observe/enforce 模式）
		// 仅对真实跨站浏览导航降级为返回 404 不自动封禁，防止外链诱导误封；其余请求（含自动化扫描器伪造头）照常触发
		if !isSafeExemptPath(lowerPath) {
			if hp, matched := matchHoneypotPath(lowerPath, snap.honeypots); matched {
				if crossSiteBrowserNavigation(r) {
					w.WriteHeader(http.StatusNotFound)
					_, _ = w.Write([]byte("404 page not found"))
					return
				}
				if s.handleHoneypotHit(w, r, clientIP, peerIP, rawPath, hp, snap) {
					return
				}
			}
		}

		// 6. 高危自动化漏扫器 UA 检测
		if len(snap.scannerUAs) > 0 {
			uaLower := strings.ToLower(r.UserAgent())
			for _, kw := range snap.scannerUAs {
				if kw != "" && strings.Contains(uaLower, kw) {
					rule, mode := s.PolicyMode("scanner_ua_probe")
					action := "observe"
					banSec := 0
					if mode == "enforce" {
						action = "ban"
						banSec = actionInt(rule.ActionJSON, "banSeconds", 86400)
						pushCF := actionBool(rule.ActionJSON, "pushCF", true)
						go func(ip, ua, k string, score, sec int, cf bool) {
							_, _ = s.AutoBanIP(context.Background(), ip, "scanner_ua", "命中漏扫器特征 UA: "+k, score, sec, cf, "global")
						}(clientIP, r.UserAgent(), kw, rule.ScoreDelta, banSec, pushCF)
					}
					s.EnqueueEvent(RiskEventRow{
						Category: "protocol", RuleCode: "scanner_ua_probe", Mode: mode, Action: action, Severity: "high",
						ClientIP: clientIP, PeerIP: peerIP, Method: r.Method, RawPath: rawPath, RequestHost: r.Host,
						StatusCode: http.StatusForbidden, ScoreDelta: int32(rule.ScoreDelta), BanSeconds: int32(banSec),
						UserAgent: r.UserAgent(), Detail: fmt.Sprintf(`{"matchedUaKeyword":%q}`, kw),
					})
					if mode == "enforce" {
						w.Header().Set("Content-Type", "application/json")
						w.WriteHeader(http.StatusForbidden)
						_, _ = w.Write([]byte(`{"code":403,"msg":"Forbidden"}`))
						return
					}
					break
				}
			}
		}

		next.ServeHTTP(w, r)
	})
}

// RecordPathTraversal 供 app.go 的 pathGuard 在拒绝 ../ 或控制字符时调用
func (s *Service) RecordPathTraversal(r *http.Request) {
	if s == nil || r == nil {
		return
	}
	clientIP, peerIP := s.ExtractClientIP(r.RemoteAddr, r.Header.Get("X-Forwarded-For"), r.Header.Get("X-Real-Ip"))
	if clientIP == "" || s.IsWhitelisted(clientIP) {
		return
	}
	rule, mode := s.PolicyMode("path_traversal_guard")
	if mode == "disabled" {
		return
	}
	go s.recordRuleStrike(context.Background(), rule, mode, "protocol", clientIP, peerIP, r.Method, r.URL.Path, r.Host, r.UserAgent(), `{"signal":"path_traversal"}`)
}

// PostResponseMiddleware 挂在 Gin 中间件栈，非阻塞采集 404 独立路径基数（自动豁免 DEC.md 前端旧资源 404）
func (s *Service) PostResponseMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Next()
		status := c.Writer.Status()
		if status != http.StatusNotFound {
			return
		}
		clientIP := c.ClientIP()
		if clientIP == "" || s.IsWhitelisted(clientIP) {
			return
		}
		rawPath := RawInboundPath(c.Request)
		lowerPath := strings.ToLower(rawPath)
		// 严格遵循 DEC.md：前端快速发布期间旧静态 bundle 404 不计分
		if isFrontendFastDeployAsset404(lowerPath) || isSafeExemptPath(lowerPath) {
			return
		}
		rule, mode := s.PolicyMode("scan_404_cardinality")
		if mode == "disabled" {
			return
		}
		method := c.Request.Method
		host := c.Request.Host
		ua := c.Request.UserAgent()
		_, peerIP := s.ExtractClientIP(c.Request.RemoteAddr, "", "")
		go s.record404Scan(context.Background(), rule, mode, clientIP, peerIP, method, rawPath, host, ua)
	}
}

func isFrontendFastDeployAsset404(lowerPath string) bool {
	if strings.HasPrefix(lowerPath, "/assets/") || strings.HasPrefix(lowerPath, "/upload/") {
		for _, ext := range []string{".js", ".css", ".map", ".woff", ".woff2", ".png", ".jpg", ".jpeg", ".webp", ".svg", ".ico", ".gz"} {
			if strings.HasSuffix(lowerPath, ext) {
				return true
			}
		}
	}
	return false
}

func (s *Service) record404Scan(ctx context.Context, rule SecPolicyRule, mode, clientIP, peerIP, method, rawPath, host, ua string) {
	if s.RDB == nil {
		return
	}
	win := rule.WindowSec
	if win <= 0 {
		win = 60
	}
	threshold := rule.Threshold
	if threshold <= 0 {
		threshold = 12
	}
	// 高危后缀直接加重计分
	lower := strings.ToLower(rawPath)
	highRiskExt := false
	for _, ext := range []string{".php", ".asp", ".aspx", ".jsp", ".bak", ".sql", ".env", ".git", ".tar.gz", ".zip"} {
		if strings.Contains(lower, ext) {
			highRiskExt = true
			break
		}
	}
	res, err := s.RDB.Eval(ctx, LuaTrackUniqueSet, []string{KeyScan404Set(clientIP)}, lower, win, 256).Slice()
	if err != nil || len(res) == 0 {
		return
	}
	card, _ := res[0].(int64)
	if !highRiskExt && int(card) < threshold {
		return
	}
	scoreDelta := rule.ScoreDelta
	if highRiskExt {
		scoreDelta = max(scoreDelta, 35)
	}
	totalScore, _ := s.RDB.IncrBy(ctx, KeyRiskScore("ip", clientIP), int64(scoreDelta)).Result()
	_ = s.RDB.Expire(ctx, KeyRiskScore("ip", clientIP), TTLScoreWindow).Err()

	triggered := int(card) >= threshold || totalScore >= 70
	action := "observe"
	banSec := 0
	if triggered && mode == "enforce" {
		action = "ban"
		banSec = actionInt(rule.ActionJSON, "banSeconds", 3600)
		pushCF := actionBool(rule.ActionJSON, "pushCF", true)
		_, _ = s.AutoBanIP(ctx, clientIP, "scan_404", fmt.Sprintf("60s 命中 %d 个独立 404 路径 (最新: %s)", card, utils.TruncateRunes(rawPath, 100)), int(totalScore), banSec, pushCF, "global")
	}
	s.EnqueueEvent(RiskEventRow{
		Category: "scan_404", RuleCode: rule.Code, Mode: mode, Action: action, Severity: map[bool]string{true: "high", false: "medium"}[triggered],
		ClientIP: clientIP, PeerIP: peerIP, Method: method, RawPath: rawPath, RequestHost: host,
		StatusCode: http.StatusNotFound, ScoreDelta: int32(scoreDelta), TotalScore: int32(totalScore), BanSeconds: int32(banSec),
		UserAgent: ua, Detail: fmt.Sprintf(`{"unique404":%d,"highRiskExt":%v}`, card, highRiskExt),
	})
}

func (s *Service) recordRuleStrike(ctx context.Context, rule SecPolicyRule, mode, category, clientIP, peerIP, method, rawPath, host, ua, detail string) {
	if s.RDB == nil {
		return
	}
	win := rule.WindowSec
	if win <= 0 {
		win = 300
	}
	threshold := rule.Threshold
	if threshold <= 0 {
		threshold = 3
	}
	res, err := s.RDB.Eval(ctx, LuaAddCounterAndScore,
		[]string{KeyRuleCounter(rule.Code, clientIP), KeyRiskScore("ip", clientIP)},
		win, rule.ScoreDelta, int(TTLScoreWindow.Seconds())).Slice()
	if err != nil || len(res) < 2 {
		return
	}
	cnt, _ := res[0].(int64)
	totalScore, _ := res[1].(int64)
	action := "observe"
	banSec := 0
	if int(cnt) >= threshold && mode == "enforce" {
		action = "ban"
		banSec = actionInt(rule.ActionJSON, "banSeconds", 3600)
		pushCF := actionBool(rule.ActionJSON, "pushCF", false)
		_, _ = s.AutoBanIP(ctx, clientIP, rule.Code, fmt.Sprintf("触发规则 %s (%d/%ds)", rule.Name, cnt, win), int(totalScore), banSec, pushCF, "global")
	}
	s.EnqueueEvent(RiskEventRow{
		Category: category, RuleCode: rule.Code, Mode: mode, Action: action, Severity: "high",
		ClientIP: clientIP, PeerIP: peerIP, Method: method, RawPath: rawPath, RequestHost: host,
		StatusCode: http.StatusBadRequest, ScoreDelta: int32(rule.ScoreDelta), TotalScore: int32(totalScore), BanSeconds: int32(banSec),
		UserAgent: ua, Detail: detail,
	})
}

func matchHoneypotPath(lowerPath string, rules []compiledHoneypot) (SecHoneypotRule, bool) {
	for _, item := range rules {
		switch item.Rule.MatchMode {
		case "exact":
			if lowerPath == item.LowerPattern {
				return item.Rule, true
			}
		case "contains":
			if strings.Contains(lowerPath, item.LowerPattern) {
				return item.Rule, true
			}
		default: // prefix
			if lowerPath == item.LowerPattern || strings.HasPrefix(lowerPath, item.LowerPattern) {
				return item.Rule, true
			}
		}
	}
	return SecHoneypotRule{}, false
}

func (s *Service) matchCanaryKey(r *http.Request, snap *l1Snapshot) (string, SecHoneypotRule, bool) {
	if len(snap.canaryKeys) == 0 {
		return "", SecHoneypotRule{}, false
	}
	candidates := make([]string, 0, 4)
	if auth := r.Header.Get("Authorization"); strings.HasPrefix(auth, "Bearer ") {
		candidates = append(candidates, strings.TrimSpace(auth[7:]))
	}
	if k := strings.TrimSpace(r.Header.Get("x-api-key")); k != "" {
		candidates = append(candidates, k)
	}
	if k := strings.TrimSpace(r.Header.Get("x-goog-api-key")); k != "" {
		candidates = append(candidates, k)
	}
	for _, cand := range candidates {
		if hp, ok := snap.canaryKeys[cand]; ok {
			return cand, hp, true
		}
	}
	return "", SecHoneypotRule{}, false
}

func (s *Service) handleCanaryKeyHit(r *http.Request, clientIP, peerIP, rawPath, canaryKey string, hp SecHoneypotRule, mode string) {
	go func() {
		ctx := context.Background()
		if s.DB != nil {
			_ = s.DB.WithContext(ctx).Model(&SecHoneypotRule{}).Where("`id` = ?", hp.ID).
				Updates(map[string]interface{}{"hit_count": gorm.Expr("`hit_count` + 1"), "last_hit_at": time.Now().UTC()}).Error
		}
		masked := canaryKey
		if len(masked) > 18 {
			masked = masked[:14] + "..." + masked[len(masked)-4:]
		}
		action := "observe"
		if mode == "enforce" {
			action = "perm_ban"
			_, _ = s.AutoBanIP(ctx, clientIP, "canary_key", "触发金丝雀 API Key: "+hp.Name, 100, 0, true, "global")
		}
		detailObj := types.JSONMap{
			"honeypotId": hp.ID, "honeypotName": hp.Name, "canaryKey": masked, "mode": mode,
			"rawPath": rawPath, "method": r.Method, "userAgent": r.UserAgent(), "host": r.Host,
		}
		_ = s.UpsertIncident(ctx, SecRiskIncident{
			DedupKey:     fmt.Sprintf("canary:%d:%s", hp.ID, clientIP),
			Severity:     "critical",
			Category:     "canary_key",
			SubjectType:  "ip",
			SubjectValue: clientIP,
			Title:        "最高危：金丝雀 API Key 被调用",
			Summary:      fmt.Sprintf("来源 IP %s 使用埋点金丝雀 Key (%s) 访问 %s（模式：%s）。", clientIP, hp.Name, rawPath, mode),
			EvidenceJSON: detailObj,
			Status:       "open",
		})
		if s.DB != nil {
			base.PublishAdminNotification(ctx, s.DB, base.AdminNotificationInput{
				Source: "sec_risk", SourceLabel: "整站风控", Key: fmt.Sprintf("canary:%d:%s", hp.ID, clientIP), Level: "error",
				Title:       "最高危：金丝雀 API Key 触发",
				Content:     fmt.Sprintf("IP %s 调用了金丝雀 Key（%s，模式：%s），请立即排查是否发生凭据泄露。", clientIP, hp.Name, mode),
				ActionPath:  "/admin/security/center",
				ActionLabel: "查看风控事件",
			})
			_ = base.RecordSecurityAuditEvent(ctx, s.DB, base.APIAccessRow{
				Method: r.Method, Path: rawPath, IP: clientIP, PeerIP: peerIP, UserAgent: r.UserAgent(),
			}, "risk_action", "critical", "canary_key_triggered", "sec_honeypot", "completed", detailObj)
		}
		rawDetail, _ := json.Marshal(detailObj)
		s.EnqueueEvent(RiskEventRow{
			Category: "honeypot", RuleCode: "honeypot_canary_key", Mode: mode, Action: action, Severity: "critical",
			ClientIP: clientIP, PeerIP: peerIP, Method: r.Method, RawPath: rawPath, RequestHost: r.Host,
			StatusCode: http.StatusUnauthorized, ScoreDelta: 100, TotalScore: 100, BanSeconds: 0,
			UserAgent: r.UserAgent(), Detail: string(rawDetail),
		})
	}()
}

// handleHoneypotHit 返回 true 表示已接管并写出响应，false 表示规则停用或仅观察、应放行至原路由
func (s *Service) handleHoneypotHit(w http.ResponseWriter, r *http.Request, clientIP, peerIP, rawPath string, hp SecHoneypotRule, snap *l1Snapshot) bool {
	ruleCode := "honeypot_static_trap"
	if hp.Kind == "decoy_admin" {
		ruleCode = "honeypot_decoy_admin"
	} else if hp.Kind == "robots_bait" {
		ruleCode = "honeypot_robots_bait"
	}
	_, mode := s.PolicyMode(ruleCode)
	if mode == "disabled" {
		return false
	}
	if mode == "observe" {
		go func() {
			s.incrementHoneypotHit(hp.ID)
			s.EnqueueEvent(RiskEventRow{
				Category: "honeypot", RuleCode: ruleCode, Mode: "observe", Action: "observe", Severity: "medium",
				ClientIP: clientIP, PeerIP: peerIP, Method: r.Method, RawPath: rawPath, RequestHost: r.Host,
				StatusCode: 0, ScoreDelta: 0, UserAgent: r.UserAgent(),
				Detail: fmt.Sprintf(`{"honeypotId":%d,"honeypotName":%q,"mode":"observe"}`, hp.ID, hp.Name),
			})
		}()
		return false
	}

	// 1. 假后台登录页诱捕：GET 展示仿真表单（仅引用转义后的静态规则路径，绝不反射攻击者路径防止 XSS），POST 有界限时读取防 Slowloris
	if hp.Kind == "decoy_admin" || hp.ResponseMode == "decoy_login" {
		if r.Method == http.MethodGet || r.Method == http.MethodHead {
			go s.incrementHoneypotHit(hp.ID)
			s.EnqueueEvent(RiskEventRow{
				Category: "honeypot", RuleCode: ruleCode, Mode: mode, Action: "decoy_page", Severity: "medium",
				ClientIP: clientIP, PeerIP: peerIP, Method: r.Method, RawPath: rawPath, RequestHost: r.Host,
				StatusCode: http.StatusOK, ScoreDelta: 30, UserAgent: r.UserAgent(),
				Detail: fmt.Sprintf(`{"honeypot":%q,"stage":"view_login_page"}`, hp.Name),
			})
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; form-action 'self'")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(decoyAdminHTML(hp.Pattern)))
			return true
		}
		// POST 提交假后台凭据：并发槽位 + 2 秒读超时保护，防止 Slowloris 慢速请求体占满连接
		if s.decoyPostActive.Add(1) > 32 {
			s.decoyPostActive.Add(-1)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"code":401,"msg":"用户名或密码错误，请重试"}`))
			return true
		}
		defer s.decoyPostActive.Add(-1)
		rc := http.NewResponseController(w)
		_ = rc.SetReadDeadline(time.Now().Add(2 * time.Second))
		attemptedUser, pwdHashPrefix, pwdLen := extractDecoyCredentials(r)
		detailMap := types.JSONMap{
			"honeypotId": hp.ID, "honeypotName": hp.Name, "rawPath": rawPath,
			"attemptedUsername": attemptedUser, "passwordLen": pwdLen, "passwordSha256Prefix": pwdHashPrefix,
			"userAgent": r.UserAgent(),
		}
		banSec := hp.BanSeconds
		if banSec <= 0 {
			banSec = 604800
		}
		go func() {
			ctx := context.Background()
			s.incrementHoneypotHit(hp.ID)
			_, _ = s.AutoBanIP(ctx, clientIP, "decoy_admin", fmt.Sprintf("向假后台 %s 提交撞库凭据 (user=%s)", rawPath, attemptedUser), 100, banSec, true, "global")
			_ = s.UpsertIncident(ctx, SecRiskIncident{
				DedupKey:     fmt.Sprintf("decoy_admin:%s", clientIP),
				Severity:     "high",
				Category:     "decoy_admin",
				SubjectType:  "ip",
				SubjectValue: clientIP,
				Title:        "假后台登录蜜罐捕获撞库攻击",
				Summary:      fmt.Sprintf("IP %s 向假后台 %s 提交账号 %q（密码长度 %d），已自动封禁 %d 秒。", clientIP, rawPath, attemptedUser, pwdLen, banSec),
				EvidenceJSON: detailMap,
				Status:       "open",
			})
			rawDetail, _ := json.Marshal(detailMap)
			s.EnqueueEvent(RiskEventRow{
				Category: "honeypot", RuleCode: ruleCode, Mode: mode, Action: "ban", Severity: "high",
				ClientIP: clientIP, PeerIP: peerIP, Method: r.Method, RawPath: rawPath, RequestHost: r.Host,
				StatusCode: http.StatusUnauthorized, ScoreDelta: 100, TotalScore: 100, BanSeconds: int32(banSec),
				UserAgent: r.UserAgent(), Detail: string(rawDetail),
			})
		}()
		select {
		case <-time.After(1200 * time.Millisecond):
		case <-r.Context().Done():
			return true
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"code":401,"msg":"用户名或密码错误，请重试"}`))
		return true
	}

	// 2. 静态漏扫路径 & robots 诱饵（仅 enforce 模式进入此处）
	banSec := hp.BanSeconds
	if hp.Action == "perm_ban" {
		banSec = 0
	} else if banSec <= 0 {
		banSec = 86400
	}
	action := "observe"
	if hp.Action != "score_only" {
		action = "ban"
		if hp.ResponseMode == "tarpit" && snap.engine.TarpitEnabled {
			action = "tarpit"
		}
	}
	go func() {
		ctx := context.Background()
		s.incrementHoneypotHit(hp.ID)
		if hp.Action != "score_only" {
			_, _ = s.AutoBanIP(ctx, clientIP, "honeypot", fmt.Sprintf("触发蜜罐陷阱: %s (%s)", hp.Name, rawPath), 100, banSec, true, "global")
		}
		s.EnqueueEvent(RiskEventRow{
			Category: "honeypot", RuleCode: ruleCode, Mode: mode, Action: action, Severity: "high",
			ClientIP: clientIP, PeerIP: peerIP, Method: r.Method, RawPath: rawPath, RequestHost: r.Host,
			StatusCode: http.StatusNotFound, ScoreDelta: 100, TotalScore: 100, BanSeconds: int32(banSec),
			UserAgent: r.UserAgent(), Detail: fmt.Sprintf(`{"honeypotId":%d,"honeypotName":%q,"responseMode":%q}`, hp.ID, hp.Name, hp.ResponseMode),
		})
	}()

	// 响应模式分流：fake_env（植入金丝雀 Key）/ tarpit（有界焦油坑）/ fake_404
	switch hp.ResponseMode {
	case "fake_env":
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(s.buildFakeEnvDecoyBody(hp, snap)))
	case "tarpit":
		if snap.engine.TarpitEnabled && s.serveBoundedTarpit(w, r, snap.engine) {
			return true
		}
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte("404 page not found"))
	default:
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte("404 page not found"))
	}
	return true
}

func (s *Service) buildFakeEnvDecoyBody(hp SecHoneypotRule, snap *l1Snapshot) string {
	if hp.DecoyBody != nil && strings.TrimSpace(*hp.DecoyBody) != "" {
		return *hp.DecoyBody
	}
	canary := ""
	for k := range snap.canaryKeys {
		canary = k
		break
	}
	if canary == "" {
		canary = "sk-terax-canary-uninitialized"
	}
	return fmt.Sprintf("APP_ENV=production\nAPP_DEBUG=false\nOPENAI_API_KEY=%s\nDB_HOST=127.0.0.1\nDB_DATABASE=app_prod\n", canary)
}

// serveBoundedTarpit 有界焦油坑：严格受 TarpitMaxConcurrent 槽位保护，防止反向耗尽本机连接
func (s *Service) serveBoundedTarpit(w http.ResponseWriter, r *http.Request, cfg EngineConfig) bool {
	maxSlots := int32(cfg.TarpitMaxConcurrent)
	if maxSlots <= 0 {
		maxSlots = 150
	}
	if s.tarpitActive.Add(1) > maxSlots {
		s.tarpitActive.Add(-1)
		return false
	}
	defer s.tarpitActive.Add(-1)
	s.tarpitTotal.Add(1)

	durSec := cfg.TarpitDurationSec
	if durSec <= 0 {
		durSec = 12
	}
	if durSec > 30 {
		durSec = 30
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	flusher, _ := w.(http.Flusher)

	deadline := time.NewTimer(time.Duration(durSec) * time.Second)
	defer deadline.Stop()
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-r.Context().Done():
			return true
		case <-s.stopCh:
			return true
		case <-deadline.C:
			return true
		case <-tick.C:
			if _, err := w.Write([]byte("# loading...\n")); err != nil {
				return true
			}
			if flusher != nil {
				flusher.Flush()
			}
		}
	}
}

func (s *Service) incrementHoneypotHit(id uint64) {
	if s.DB == nil || id == 0 {
		return
	}
	_ = s.DB.Model(&SecHoneypotRule{}).Where("`id` = ?", id).
		Updates(map[string]interface{}{"hit_count": gorm.Expr("`hit_count` + 1"), "last_hit_at": time.Now().UTC()}).Error
}

func extractDecoyCredentials(r *http.Request) (username, pwdHashPrefix string, pwdLen int) {
	body, _ := io.ReadAll(io.LimitReader(r.Body, 8192))
	ct := strings.ToLower(r.Header.Get("Content-Type"))
	var pwd string
	if strings.Contains(ct, "application/json") {
		var m map[string]interface{}
		if json.Unmarshal(body, &m) == nil {
			for _, k := range []string{"username", "userName", "user", "account", "email"} {
				if v, ok := m[k].(string); ok && strings.TrimSpace(v) != "" {
					username = strings.TrimSpace(v)
					break
				}
			}
			for _, k := range []string{"password", "pass", "pwd"} {
				if v, ok := m[k].(string); ok && v != "" {
					pwd = v
					break
				}
			}
		}
	} else {
		if vals, err := url.ParseQuery(string(body)); err == nil {
			for _, k := range []string{"username", "userName", "user", "account", "email"} {
				if v := strings.TrimSpace(vals.Get(k)); v != "" {
					username = v
					break
				}
			}
			for _, k := range []string{"password", "pass", "pwd"} {
				if v := vals.Get(k); v != "" {
					pwd = v
					break
				}
			}
		}
	}
	username = utils.TruncateRunes(username, 64)
	if pwd != "" {
		pwdLen = len([]rune(pwd))
		sum := sha256.Sum256([]byte(pwd))
		pwdHashPrefix = hex.EncodeToString(sum[:6])
	}
	return username, pwdHashPrefix, pwdLen
}

func decoyAdminHTML(actionPath string) string {
	safeAction := html.EscapeString(strings.TrimSpace(actionPath))
	if safeAction == "" || !strings.HasPrefix(safeAction, "/") {
		safeAction = "/manage/login"
	}
	return fmt.Sprintf(`<!DOCTYPE html><html lang="zh-CN"><head><meta charset="UTF-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>系统管理后台登录</title><style>body{margin:0;background:#0f172a;font-family:system-ui,sans-serif;display:flex;align-items:center;justify-content:center;min-height:100vh;color:#e2e8f0}.card{width:340px;background:#1e293b;padding:28px;border-radius:10px;box-shadow:0 12px 32px rgba(0,0,0,.4)}h2{margin:0 0 18px;font-size:18px;text-align:center}input{width:100%%;box-sizing:border-box;padding:10px 12px;margin-bottom:12px;border:1px solid #334155;border-radius:6px;background:#0f172a;color:#f8fafc}button{width:100%%;padding:10px;border:0;border-radius:6px;background:#3b82f6;color:#fff;font-weight:600;cursor:pointer}</style></head><body><div class="card"><h2>管理控制台登录</h2><form method="POST" action="%s"><input name="username" placeholder="管理员账号" required autocomplete="username"/><input name="password" type="password" placeholder="密码" required autocomplete="current-password"/><button type="submit">登录</button></form></div></body></html>`, safeAction)
}

func actionInt(m types.JSONMap, key string, fallback int) int {
	if m == nil {
		return fallback
	}
	switch v := m[key].(type) {
	case float64:
		return int(v)
	case int:
		return v
	case int64:
		return int(v)
	}
	return fallback
}

func actionBool(m types.JSONMap, key string, fallback bool) bool {
	if m == nil {
		return fallback
	}
	if v, ok := m[key].(bool); ok {
		return v
	}
	return fallback
}
