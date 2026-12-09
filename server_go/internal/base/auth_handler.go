package base

import (
	"bytes"
	"context"
	cryptorand "crypto/rand"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math/big"
	"math/rand"
	"mime"
	"net/http"
	"terax_server/pkg/jwt"
	rds "terax_server/pkg/redis"
	"terax_server/pkg/response"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// DEC_20260630_035355 登录硬锁参数(对齐 NestJS sys_auth.service.ts) 渐进锁定分布式版.策略本身仍有效.
// DEC_20260729_070451 阈值与阶梯已迁 sys_config(后台"参数设置"可改), 权威解析在
// AuthService.ResolveLoginLockThreshold / ResolveLoginLockSteps(含兜底默认), 本文件不再持有硬编码值

// 原子记录登录失败 + 达阈值渐进锁定(与 NestJS RECORD_LOGIN_FAILURE_LUA 语义逐字一致)
const recordLoginFailureLua = `
local attempts = redis.call('INCR', KEYS[1])
redis.call('EXPIRE', KEYS[1], tonumber(ARGV[2]))
if attempts < tonumber(ARGV[1]) then return 0 end
local level = tonumber(redis.call('GET', KEYS[3]) or '0')
local stepCount = #ARGV - 4
local idx = level + 1
if idx > stepCount then idx = stepCount end
local lockSec = tonumber(ARGV[4 + idx])
redis.call('SET', KEYS[2], tostring(tonumber(ARGV[4]) + lockSec * 1000), 'EX', lockSec)
redis.call('SET', KEYS[3], tostring(level + 1), 'EX', tonumber(ARGV[3]))
return lockSec
`

type AdminLoginTurnstileVerifier func(ctx context.Context, ip string, failCount int, token string) error
type AdminLoginFailureRecorder func(ctx context.Context, ip, username, reason string)
type AdminLoginTurnstileStatusProvider func(ctx context.Context, ip string, failCount int) (required bool, siteKey string)

var (
	adminLoginTurnstileVerifier AdminLoginTurnstileVerifier
	adminLoginFailureRecorder   AdminLoginFailureRecorder
	adminLoginTurnstileStatus   AdminLoginTurnstileStatusProvider
)

// SetAdminLoginSecurityHook 由装配层注入整站风控 Turnstile 与登录失败联动回调，避免 base -> biz 反向依赖
func SetAdminLoginSecurityHook(verifier AdminLoginTurnstileVerifier, onFailure AdminLoginFailureRecorder, statusFn ...AdminLoginTurnstileStatusProvider) {
	adminLoginTurnstileVerifier = verifier
	adminLoginFailureRecorder = onFailure
	if len(statusFn) > 0 {
		adminLoginTurnstileStatus = statusFn[0]
	}
}

type AuthHandler struct {
	AuthSvc *AuthService
	MenuSvc *MenuService
}

func NewAuthHandler(authSvc *AuthService, menuSvc *MenuService) *AuthHandler {
	return &AuthHandler{AuthSvc: authSvc, MenuSvc: menuSvc}
}

// Login POST /login
func (h *AuthHandler) Login(c *gin.Context) {
	MarkAPIAccessAdminAttempt(c, "")
	auditContext, captureAudit := captureAPIAccessAdminContext(c)
	defer captureAudit()
	loginRecorded := false
	auditName := ""
	ip := c.ClientIP()
	userAgent := c.GetHeader("User-Agent")
	defer func() {
		if !loginRecorded {
			h.AuthSvc.WriteLoginLog(auditName, ip, userAgent, "1", "登录失败", "password")
		}
	}()
	// 防跨站登录 CSRF：要求浏览器 Origin/Referer 同源，且仅接受 application/json（阻断 text/plain / 表单跨站简单请求）。
	if !verifyRequestSameOriginIfPresent(c) {
		loginRecorded = true
		response.FailStatus(c, http.StatusForbidden, 403, "跨站登录请求已被拒绝")
		return
	}
	rawCT := strings.TrimSpace(c.GetHeader("Content-Type"))
	if rawCT != "" || strings.TrimSpace(c.GetHeader("Origin")) != "" || strings.TrimSpace(c.GetHeader("Referer")) != "" {
		mediaType, _, ctErr := mime.ParseMediaType(rawCT)
		if ctErr != nil || !strings.EqualFold(mediaType, "application/json") {
			loginRecorded = true
			response.FailStatus(c, http.StatusUnsupportedMediaType, 415, "登录接口仅接受 application/json 请求体")
			return
		}
	}
	// 解析前强制限定请求体大小（64 KiB），阻断超大 JSON 登录载荷耗尽解析内存。
	const maxLoginBodyBytes = 64 << 10
	if c.Request.ContentLength > maxLoginBodyBytes {
		loginRecorded = true
		response.FailStatus(c, http.StatusRequestEntityTooLarge, 413, "登录请求体过大")
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxLoginBodyBytes)
	var req LoginReq
	if err := c.ShouldBindJSON(&req); err != nil {
		if isRequestBodyTooLarge(err) {
			loginRecorded = true
			response.FailStatus(c, http.StatusRequestEntityTooLarge, 413, "登录请求体过大")
			return
		}
		response.BindError(c, err)
		return
	}

	// 兼容 username(NestJS 前端)和 userName(Go 旧客户端)
	name := req.Username
	if name == "" {
		name = req.UserName
	}
	auditName = name
	if name == "" {
		response.Fail(c, "用户名不能为空")
		return
	}

	// 验证码校验(IP 前 3 次免验证,之后强制)
	// 双轨维度:IP + 账号(理由见 AdminLoginAcctDim 注释,与 NestJS 同口径)
	accountName, err := h.AuthSvc.ResolveLoginAccountName(c.Request.Context(), name)
	if err != nil {
		response.UserError(c, "登录失败", err)
		return
	}
	acctDim := AdminLoginAcctDim(accountName)
	// 登录硬锁(对齐 NestJS sys_auth.service.ts checkLoginLock):命中直接 429 + Retry-After,先于验证码/密码.
	// 取两轨中更晚的解锁时刻:两个维度都锁着时告诉用户真正能重试的时间,否则他按较早的时间回来还是被拒
	lockVals, _ := rds.Client.MGet(context.Background(), AdminLoginLock(ip), AdminLoginLock(acctDim)).Result()
	var unlockMs int64
	for _, v := range lockVals {
		s, _ := v.(string)
		if s == "" {
			continue
		}
		if ms, _ := strconv.ParseInt(s, 10, 64); ms > unlockMs {
			unlockMs = ms
		}
	}
	if unlockMs > 0 {
		loginRecorded = true
		retryAfter := (unlockMs - time.Now().UnixMilli()) / 1000
		if retryAfter < 1 {
			retryAfter = 1
		}
		c.Header("Retry-After", strconv.FormatInt(retryAfter, 10))
		response.FailStatus(c, http.StatusTooManyRequests, 429, fmt.Sprintf("登录失败次数过多,请 %d 秒后重试", retryAfter))
		return
	}
	failKey := AdminLoginAttempts(ip)
	acctFailKey := AdminLoginAttempts(acctDim)
	// 失败次数取两轨[较大值]:分布式撞库下每 IP 计数都是 1,只有账号维度累积到位;
	// 同一 IP 横向扫多账号时只有 IP 维度累积.任一到阈值就该要验证码,故取 max
	failVals, mgetErr := rds.Client.MGet(context.Background(), failKey, acctFailKey).Result()
	if mgetErr != nil && mgetErr != redis.Nil {
		response.Fail(c, "读取登录失败次数失败")
		return
	}
	failCount := 0
	for _, v := range failVals {
		s, _ := v.(string)
		if n, convErr := strconv.Atoi(s); convErr == nil && n > failCount {
			failCount = n
		}
	}
	if adminLoginTurnstileVerifier != nil {
		tsToken := req.TurnstileToken
		if tsToken == "" {
			tsToken = req.CaptchaToken
		}
		if err := adminLoginTurnstileVerifier(c.Request.Context(), ip, failCount, tsToken); err != nil {
			response.Fail(c, err.Error())
			return
		}
	}
	if failCount >= 3 {
		if req.UUID == "" || req.Code == "" {
			response.Fail(c, "请输入验证码")
			return
		}
		captchaKey := CaptchaImg(req.UUID)
		stored, err := rds.Client.GetDel(c.Request.Context(), captchaKey).Result()
		if err != nil || strings.ToLower(stored) != strings.ToLower(req.Code) {
			response.Fail(c, "验证码错误或已过期")
			return
		}
	}

	// 风险评分用的失败次数复用上面已取的双轨 max(原先在此再 GET 一次纯 IP 值,多一次往返且与门禁口径不一致)
	loginAttempts := failCount

	result, err := h.AuthSvc.Login(auditContext, name, req.Password, ip, userAgent, loginAttempts)
	if err != nil {
		// 原子记失败 + 达阈值渐进硬锁(对齐 NestJS recordLoginFailure).
		// DEC_20260729_070451 两参数改读 sys_config(带 Redis 缓存, 与 NestJS 同 key 同缓存).
		// 阶梯改用变参展开: 原写法固定取 [0..3] 四项, 配置成 3 项或 5 项时会 panic 或静默丢档
		threshold := h.AuthSvc.ResolveLoginLockThreshold()
		steps := h.AuthSvc.ResolveLoginLockSteps()
		// 账号维度阈值 = IP 阈值 x 倍数:同一账号在不同办公地/移动网络下输错密码常见,账号维度过严会锁正常人;
		// 它的职责是挡"每 IP 都不到阈值"的分布式撞库,不是替代 IP 维度
		acctFactor := h.AuthSvc.ResolveLoginAccountDimFactor()
		runLua := func(dimThreshold int, attemptsKey, lockKey, levelKey string) {
			evalArgs := []interface{}{dimThreshold, int(TTLLoginAttempt.Seconds()), int(TTLLoginLockLevel.Seconds()), time.Now().UnixMilli()}
			for _, sec := range steps {
				evalArgs = append(evalArgs, sec)
			}
			rds.Client.Eval(context.Background(), recordLoginFailureLua, []string{attemptsKey, lockKey, levelKey}, evalArgs...)
		}
		// Lua 本身与维度无关(只操作传入的 3 个 key),两轨各跑一次同一段脚本
		runLua(threshold, failKey, AdminLoginLock(ip), AdminLoginLockLevel(ip))
		runLua(threshold*acctFactor, acctFailKey, AdminLoginLock(acctDim), AdminLoginLockLevel(acctDim))
		h.AuthSvc.WriteLoginLog(name, ip, userAgent, "1", err.Error(), "password")
		if adminLoginFailureRecorder != nil {
			adminLoginFailureRecorder(c.Request.Context(), ip, name, err.Error())
		}
		loginRecorded = true
		response.UserError(c, "操作失败", err)
		return
	}
	loginRecorded = true

	// 登录成功:清失败计数 + 解锁标记(档位记忆保留至自然过期,防快速重试绕过).
	// 两轨都要清:只清 IP 会让账号维度计数继续累积,用户下次换网络登录时莫名被要求验证码;
	// 成功登录本身就是"这不是撞库"的最强证据.与 NestJS resetLoginAttempts 同口径
	if err := rds.Client.Del(context.Background(), failKey, AdminLoginLock(ip), acctFailKey, AdminLoginLock(acctDim)).Err(); err != nil {
		response.Fail(c, "清理登录失败次数失败")
		return
	}
	SetAPIAccessAdmin(c, result.UserID, result.UserName, result.SessionID, result.Token)
	SetAdminSessionCookies(c, result.Token)
	response.Created(c, result)
}

func (h *AuthHandler) WebSocketTicket(c *gin.Context) {
	ticket, err := createAdminWebSocketTicket(c.Request.Context(), c.GetString("token"))
	if err != nil {
		authLog.Errorf("WebSocket票据创建失败: %+v", err)
		response.ServiceUnavailable(c, "暂时无法建立实时连接")
		return
	}
	response.Ok(c, map[string]interface{}{"ticket": ticket, "expiresIn": int(TTLAdminWebSocketTicket.Seconds())})
}

// Register POST /register
func (h *AuthHandler) Register(c *gin.Context) {
	var req RegisterReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}
	// 依赖跨字段 username/userName 兼容解析(ResolvedName),tag 表达不了,留此校验
	if req.ResolvedName() == "" {
		response.Fail(c, "用户名不能为空")
		return
	}
	user := req.ToModel()
	if err := h.AuthSvc.Register(&user); err != nil {
		response.Fail(c, err.Error())
		return
	}
	response.OkMsg(c, "注册成功")
}

// Logout POST /logout: 有 Bearer 或 HttpOnly Cookie 均撤销服务端会话并清除 Cookie。
func (h *AuthHandler) Logout(c *gin.Context) {
	tokenStr, viaCookie := ExtractAdminAuthToken(c)
	if viaCookie && !verifyCookieCSRF(c) {
		response.FailStatus(c, http.StatusForbidden, http.StatusForbidden, "CSRF 校验失败")
		return
	}
	if tokenStr != "" {
		claims, err := jwt.ParseTokenIgnoreExpiry(tokenStr)
		if err == nil && claims.UserID > 0 {
			detail := map[string]interface{}{"action": "session_logout", "resource": "admin_session", "targetIds": []int{claims.UserID}, "targetSessionId": claims.SID, "targetTokenHash": apiAccessTokenHash(tokenStr)}
			audit, auditErr := BeginRequestSecurityAudit(c, h.AuthSvc.DB, "session_logout", "admin_session", detail)
			if auditErr != nil {
				authLog.Errorf("退出审计不可用,继续撤销访问: %+v", auditErr)
			}
			logoutErr := h.AuthSvc.Logout(claims.UserID, tokenStr)
			phase := "completed"
			if logoutErr != nil {
				phase = "unknown"
			}
			detail["phase"] = phase
			SetAPIAccessAuditDetail(c, detail)
			if audit != nil {
				if err := audit.Finish(c.Request.Context(), phase, detail); err != nil {
					authLog.Errorf("退出结果审计失败: %+v", err)
				}
			}
			if logoutErr != nil {
				response.ServiceUnavailable(c, "退出未完成,请重试")
				return
			}
		}
	}
	ClearAdminSessionCookies(c)
	response.Created(c)
}

// GetInfo GET /getInfo
func (h *AuthHandler) GetInfo(c *gin.Context) {
	userID := GetUserID(c)
	info, err := h.AuthSvc.GetInfo(userID)
	if err != nil {
		response.Fail(c, "获取用户信息失败")
		return
	}
	response.Ok(c, info)
}

// CaptchaImage GET /captchaImage - 生成验证码
func (h *AuthHandler) CaptchaImage(c *gin.Context) {
	number, err := cryptorand.Int(cryptorand.Reader, big.NewInt(10000))
	if err != nil {
		response.Internal(c, "生成验证码失败", err)
		return
	}
	code := fmt.Sprintf("%04d", number.Int64())
	id := uuid.New().String()
	dataURI, err := generateCaptchaPNGDataURI(code)
	if err != nil {
		response.Internal(c, "生成验证码失败", err)
		return
	}

	// 存储到 Redis
	if err := rds.Client.Set(context.Background(), CaptchaImg(id), code, TTLCaptcha).Err(); err != nil {
		response.Fail(c, "生成验证码失败")
		return
	}

	response.Ok(c, map[string]interface{}{
		"uuid": id,
		"img":  dataURI,
	})
}

var (
	captchaFontOnce sync.Once
	captchaFont     *opentype.Font
	captchaFontErr  error
)

func getCaptchaFont() (*opentype.Font, error) {
	captchaFontOnce.Do(func() {
		captchaFont, captchaFontErr = opentype.Parse(gobold.TTF)
	})
	return captchaFont, captchaFontErr
}

// generateCaptchaPNGDataURI 复用解析后的字体，输出纯 PNG Data URI，前端直接用 <img :src> 渲染，彻底消除 SVG v-html。
func generateCaptchaPNGDataURI(code string) (string, error) {
	parsed, err := getCaptchaFont()
	if err != nil {
		return "", err
	}
	face, err := opentype.NewFace(parsed, &opentype.FaceOptions{Size: 28, DPI: 72, Hinting: font.HintingFull})
	if err != nil {
		return "", err
	}
	defer face.Close()
	canvas := image.NewRGBA(image.Rect(0, 0, 120, 40))
	draw.Draw(canvas, canvas.Bounds(), image.NewUniform(color.RGBA{240, 240, 240, 255}), image.Point{}, draw.Src)
	for i := 0; i < 200; i++ {
		canvas.SetRGBA(rand.Intn(120), rand.Intn(40), color.RGBA{180, 190, 200, 255})
	}
	for i, ch := range code {
		drawer := font.Drawer{Dst: canvas, Src: image.NewUniform(color.RGBA{uint8(25 + rand.Intn(60)), 45, 75, 255}), Face: face, Dot: fixed.P(9+i*27+rand.Intn(4), 29+rand.Intn(6))}
		drawer.DrawString(string(ch))
	}
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, canvas); err != nil {
		return "", err
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(encoded.Bytes()), nil
}

// generateCaptchaSVG 保留光栅化 SVG 辅助（仅内嵌纯 PNG Data URI，不含任何可解析文本节点）。
func generateCaptchaSVG(code string) (string, error) {
	dataURI, err := generateCaptchaPNGDataURI(code)
	if err != nil {
		return "", err
	}
	return `<svg xmlns="http://www.w3.org/2000/svg" width="120" height="40"><image width="120" height="40" href="` + dataURI + `"/></svg>`, nil
}

// CheckCaptchaRequired GET /check-captcha-required:只按 IP 判是否要验证码(公开端点防账号探测;真门禁在 Login).
func (h *AuthHandler) CheckCaptchaRequired(c *gin.Context) {
	ip := c.ClientIP()
	failCount, err := rds.Client.Get(context.Background(), AdminLoginAttempts(ip)).Int()
	if err != nil && err != redis.Nil {
		response.Fail(c, "读取登录失败次数失败")
		return
	}
	turnstileRequired := false
	turnstileSiteKey := ""
	if adminLoginTurnstileStatus != nil {
		turnstileRequired, turnstileSiteKey = adminLoginTurnstileStatus(c.Request.Context(), ip, failCount)
	}
	response.Ok(c, map[string]interface{}{
		"captchaRequired":   failCount >= 3,
		"turnstileRequired": turnstileRequired,
		"turnstileSiteKey":  turnstileSiteKey,
	})
}

// GetRouters GET /getRouters
func (h *AuthHandler) GetRouters(c *gin.Context) {
	userID := GetUserID(c)
	routers, err := h.MenuSvc.GetRoutersByUserID(userID)
	if err != nil {
		response.Fail(c, "获取路由失败")
		return
	}
	response.Ok(c, routers)
}
