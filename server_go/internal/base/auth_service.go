package base

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"terax_server/config"
	"terax_server/pkg/apperr"
	"terax_server/pkg/jwt"
	"terax_server/pkg/logger"
	rds "terax_server/pkg/redis"
	"terax_server/pkg/utils"
	"strconv"
	"strings"
	"time"
)

var authLog = logger.Named("AuthService")

type AuthService struct {
	DB *gorm.DB
}

func NewAuthService(db *gorm.DB) *AuthService {
	return &AuthService{DB: db}
}

// 登录锁定两参数的 sys_config key 与兜底默认,与 NestJS sys_auth.service.ts 逐值对齐
// DEC_20260729_070451 原为 handler 里的 loginLockThreshold / loginLockStepsSec 硬编码
const (
	loginLockThresholdKey     = "sys.login.lock_threshold"
	loginLockStepsKey         = "sys.login.lock_steps_sec"
	defaultLoginLockThreshold = 5
	// 登录失败计数走 IP + 账号双轨,账号维度阈值 = IP 阈值 x 本倍数
	// 与 NestJS LOGIN_ACCOUNT_DIM_FACTOR_KEY / DEFAULT_ACCOUNT_DIM_THRESHOLD_FACTOR 同 key 同默认值
	loginAccountDimFactorKey     = "sys.login.account_dim_factor"
	defaultLoginAccountDimFactor = 3
)

var defaultLoginLockStepsSec = []int{30, 120, 600, 1800}

// lazyFindSysConfig 读 sys_config 一项并缓存进 Redis(对齐 NestJS SysConfigService.lazyFindByConfigKey)
// 命中缓存直接返回;未命中查库后 NX 写缓存,缺行也缓存空串避免穿透
func (s *AuthService) lazyFindSysConfig(configKey string) string {
	ctx := context.Background()
	cacheKey := SysConfigKey(configKey)
	if v, err := rds.Client.Get(ctx, cacheKey).Result(); err == nil {
		return v
	}
	var row SysConfig
	value := ""
	if err := s.DB.Where("config_key = ?", configKey).First(&row).Error; err == nil {
		value = row.ConfigValue
	}
	rds.Client.SetNX(ctx, cacheKey, value, TTLConfigCache)
	return value
}

// ResolveLoginLockThreshold 登录锁定阈值;非法/缺失回退兜底默认
// 必须拦 <1:阈值 0 或负数会让"第一次输错就锁"甚至"未输错也锁",直接锁死所有人登录
func (s *AuthService) ResolveLoginLockThreshold() int {
	raw := strings.TrimSpace(s.lazyFindSysConfig(loginLockThresholdKey))
	if raw == "" {
		return defaultLoginLockThreshold
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 {
		return defaultLoginLockThreshold
	}
	return n
}

// ResolveLoginAccountDimFactor 账号维度阈值倍数;非法/缺失回退默认
// 必须拦 <1:倍数 0 或负数会让账号维度阈值变成 0 -> 第一次输错就把该账号锁死.上限 100 防运维误填天文数字导致账号维度实际失效
// 与 NestJS resolveAccountDimFactor 同口径
func (s *AuthService) ResolveLoginAccountDimFactor() int {
	raw := strings.TrimSpace(s.lazyFindSysConfig(loginAccountDimFactorKey))
	if raw == "" {
		return defaultLoginAccountDimFactor
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 || n > 100 {
		return defaultLoginAccountDimFactor
	}
	return n
}

// ResolveLoginLockSteps 锁定时长阶梯(逗号分隔秒数);任一项非正即整份回退默认
// 部分合法就用部分会产出与配置不符的阶梯,运维以为改成功了实际是另一套.与 NestJS resolveLockSteps 同口径
func (s *AuthService) ResolveLoginLockSteps() []int {
	raw := strings.TrimSpace(s.lazyFindSysConfig(loginLockStepsKey))
	if raw == "" {
		return defaultLoginLockStepsSec
	}
	parts := strings.Split(raw, ",")
	steps := make([]int, 0, len(parts))
	for _, p := range parts {
		n, err := strconv.Atoi(strings.TrimSpace(p))
		if err != nil || n < 1 {
			return defaultLoginLockStepsSec
		}
		steps = append(steps, n)
	}
	if len(steps) == 0 {
		return defaultLoginLockStepsSec
	}
	return steps
}

type LoginResult struct {
	Token     string `json:"token"`
	UserID    int    `json:"-"`
	UserName  string `json:"-"`
	SessionID string `json:"-"`
}

// RoleObj 完整角色对象,写入 AdminRoles 供 DataScope 使用
type RoleObj struct {
	RoleID    int    `json:"roleId"`
	RoleKey   string `json:"roleKey"`
	DataScope string `json:"dataScope"`
}

// OnlineInfo 在线信息,写入 AdminOnline(含 jwtToken,内部用)
// 字段集对齐 NestJS addLogininfor 落 Redis 的 `Object.assign(logininfor, {deptName, tokenId, sessionId, jwtToken})`
// status/msg/riskScore/riskDetail 原先没写,导致在线用户列表这四列恒缺失
type OnlineInfo struct {
	TokenID       string `json:"tokenId"`
	UserID        int    `json:"userId"`
	UserName      string `json:"userName"`
	UserAgent     string `json:"userAgent"`
	Browser       string `json:"browser"`
	OS            string `json:"os"`
	IPAddr        string `json:"ipaddr"`
	LoginLocation string `json:"loginLocation"`
	LoginTime     string `json:"loginTime"`
	DeptName      string `json:"deptName"`
	Status        string `json:"status"`
	Msg           string `json:"msg"`
	RiskScore     int    `json:"riskScore"`
	RiskDetail    string `json:"riskDetail"`
	SessionID     string `json:"sessionId,omitempty"`
	// 仅存储 SHA-256 摘要与到期时间戳，绝不在 Redis 中落盘明文 Bearer JWT
	TokenHash     string `json:"tokenHash,omitempty"`
	ExpiresAtUnix int64  `json:"expiresAt,omitempty"`
	PV            int    `json:"pv,omitempty"`
}

// OnlineLoginMeta 登录日志侧字段,随在线记录一起落 Redis(对齐 NestJS 用同一个 logininfor 对象写库+写 Redis)
type OnlineLoginMeta struct {
	Status     string
	Msg        string
	RiskScore  int
	RiskDetail string
}

// ResolveLoginAccountName 使用数据库匹配到的真实账号名归集锁定,避免排序规则等价字符拆散计数.
func (s *AuthService) ResolveLoginAccountName(ctx context.Context, username string) (string, error) {
	var user SysUser
	err := s.DB.WithContext(ctx).Select("`user_name`").Where("`user_name` = ? AND `del_flag` = '0'", username).Take(&user).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return username, nil
	}
	if err != nil {
		return "", fmt.Errorf("查询登录账号失败: %w", err)
	}
	return user.UserName, nil
}

func (s *AuthService) Login(auditContext context.Context, username, password, ip, userAgent string, loginAttempts int) (*LoginResult, error) {
	var user SysUser
	err := s.DB.Where("user_name = ? AND del_flag = '0'", username).First(&user).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, apperr.Biz("用户名或密码错误")
	}
	if err != nil {
		return nil, fmt.Errorf("查询登录账号失败: %w", err)
	}

	if user.Status == "1" {
		return nil, apperr.Biz("用户名或密码错误")
	}

	ok, isMD5 := utils.CheckPasswordDual(password, user.Salt, user.Password)
	if !ok {
		return nil, apperr.Biz("用户名或密码错误")
	}

	// MD5 密码自动迁移为 bcrypt(fire-and-forget)
	if isMD5 {
		go func() {
			hash, err := utils.HashBcrypt(password)
			if err != nil {
				authLog.Warnf("bcrypt migration failed for uid=%d: %v", user.UserID, err)
				return
			}
			s.DB.Model(&SysUser{}).Where("user_id = ?", user.UserID).
				Updates(map[string]interface{}{"password": hash, "salt": ""})
			authLog.Infof("migrated uid=%d password from MD5 to bcrypt", user.UserID)
		}()
	}

	ctx := context.Background()
	sessionID := generateAdminSessionID()
	currentVersion, err := ensureAdminVersion(ctx, user.UserID)
	if err != nil {
		return nil, apperr.Biz("读取登录版本失败")
	}

	token, err := jwt.GenerateToken(user.UserID, currentVersion, sessionID)
	if err != nil {
		return nil, apperr.Biz("生成token失败")
	}

	ttl := time.Duration(config.C.App.TokenPeriod) * time.Second
	securityAudit, err := s.beginLoginSecurityAudit(auditContext, user, sessionID, token, "password", ip, userAgent)
	if err != nil {
		return nil, err
	}
	loginCompleted := false
	defer func() {
		if !loginCompleted {
			s.cancelFailedLogin(securityAudit, user.UserID, sessionID, token)
		}
	}()

	tokenDigest := AdminTokenDigest(token)
	if user.AllowMultiSession == 1 {
		if err := rds.Client.SAdd(ctx, AdminTokens(user.UserID), tokenDigest).Err(); err != nil {
			return nil, err
		}
		if err := rds.Client.Expire(ctx, AdminTokens(user.UserID), ttl).Err(); err != nil {
			return nil, err
		}
	} else {
		if err := clearAdminOnlineSessions(ctx, user.UserID); err != nil {
			return nil, err
		}
		if err := storeSingleAdminToken(ctx, user.UserID, token, ttl); err != nil {
			return nil, err
		}
	}

	if err := indexAdminSession(ctx, user.UserID, sessionID, ttl); err != nil {
		return nil, err
	}

	// 缓存用户信息到 Redis(权限/角色/部门)
	markAPIAccessSessionIssued(auditContext, user.UserID, user.UserName, sessionID, token, "password", "token_stored")
	deptName, err := s.cacheUserInfo(ctx, &user, ttl)
	if err != nil {
		return nil, err
	}

	// 风险评分先算:在线记录与登录日志共用同一份 status/msg/risk*
	// calcRiskScore 是纯读(查历史 IP),提前调用不改判定口径--它的 newIp 依据仍是"本次登录日志插入之前"的历史行
	browser, os := parseUserAgent(userAgent)
	riskScore, riskDetail := s.calcRiskScore(user.UserName, ip, loginAttempts)
	loginMeta := OnlineLoginMeta{Status: "0", Msg: "登录成功", RiskScore: riskScore, RiskDetail: riskDetail}

	// 写 AdminOnline
	if err := s.writeAdminOnline(ctx, &user, token, currentVersion, sessionID, ip, userAgent, deptName, loginMeta, ttl); err != nil {
		return nil, err
	}

	now := time.Now().UTC()

	// 落登录日志(对齐 NestJS login.service.ts:95 -> mon_log.service.ts:99)
	log := SysLoginLog{
		UserID:     user.UserID,
		UserName:   user.UserName,
		UserAgent:  &userAgent,
		SessionID:  sessionID,
		AuthMethod: "password",
		IPAddr:     ip,
		Browser:    browser,
		OS:         os,
		Status:     loginMeta.Status,
		Msg:        loginMeta.Msg,
		LoginTime:  now.Format(utils.TimeFormatDateTime),
		RiskScore:  loginMeta.RiskScore,
		RiskDetail: loginMeta.RiskDetail,
	}
	if err := s.completeLoginSecurityAudit(auditContext, securityAudit, log, now); err != nil {
		return nil, err
	}
	markAPIAccessSessionIssued(auditContext, user.UserID, user.UserName, sessionID, token, "password", "completed")
	loginCompleted = true

	return &LoginResult{Token: token, UserID: user.UserID, UserName: user.UserName, SessionID: sessionID}, nil
}

// LoginByUserID OIDC/SSO 登录:跳过密码校验,直接签发 JWT + 注册会话(对齐 NestJS loginService.issueSession)
func (s *AuthService) LoginByUserID(auditContext context.Context, userID int, ip, userAgent string) (*LoginResult, error) {
	var user SysUser
	if err := s.DB.Where("user_id = ? AND del_flag = '0'", userID).First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, apperr.Biz("用户不存在")
		}
		return nil, fmt.Errorf("查询失败(用户不存在): %w", err)
	}
	if user.Status == "1" {
		return nil, apperr.Biz("用户已停用")
	}

	ctx := context.Background()
	sessionID := generateAdminSessionID()
	currentVersion, err := ensureAdminVersion(ctx, user.UserID)
	if err != nil {
		return nil, apperr.Biz("读取登录版本失败")
	}

	token, err := jwt.GenerateToken(user.UserID, currentVersion, sessionID)
	if err != nil {
		return nil, apperr.Biz("生成token失败")
	}

	ttl := time.Duration(config.C.App.TokenPeriod) * time.Second
	// 会话写失败必须上抛:否则回调返回成功 token,但中间件读不到 AdminTokens/AdminToken 会立即 401
	securityAudit, err := s.beginLoginSecurityAudit(auditContext, user, sessionID, token, "oidc", ip, userAgent)
	if err != nil {
		return nil, err
	}
	loginCompleted := false
	defer func() {
		if !loginCompleted {
			s.cancelFailedLogin(securityAudit, user.UserID, sessionID, token)
		}
	}()
	tokenDigest := AdminTokenDigest(token)
	if user.AllowMultiSession == 1 {
		if err := rds.Client.SAdd(ctx, AdminTokens(user.UserID), tokenDigest).Err(); err != nil {
			return nil, err
		}
		if err := rds.Client.Expire(ctx, AdminTokens(user.UserID), ttl).Err(); err != nil {
			return nil, err
		}
	} else {
		if err := clearAdminOnlineSessions(ctx, user.UserID); err != nil {
			return nil, err
		}
		if err := storeSingleAdminToken(ctx, user.UserID, token, ttl); err != nil {
			return nil, err
		}
	}

	if err := indexAdminSession(ctx, user.UserID, sessionID, ttl); err != nil {
		return nil, err
	}

	markAPIAccessSessionIssued(auditContext, user.UserID, user.UserName, sessionID, token, "oidc", "token_stored")
	deptName, err := s.cacheUserInfo(ctx, &user, ttl)
	if err != nil {
		return nil, err
	}
	// OIDC 路径不算风险分(沿用本函数原有口径,登录日志同样不写 risk*),只把 status/msg 带进在线记录
	oidcMeta := OnlineLoginMeta{Status: "0", Msg: "OIDC SSO 登录成功"}
	if err := s.writeAdminOnline(ctx, &user, token, currentVersion, sessionID, ip, userAgent, deptName, oidcMeta, ttl); err != nil {
		return nil, err
	}

	now := time.Now().UTC()

	browser, os := parseUserAgent(userAgent)
	if err := s.completeLoginSecurityAudit(auditContext, securityAudit, SysLoginLog{
		UserID: user.UserID, UserName: user.UserName, UserAgent: &userAgent, SessionID: sessionID, AuthMethod: "oidc",
		IPAddr: ip, Browser: browser, OS: os,
		Status: oidcMeta.Status, Msg: oidcMeta.Msg, LoginTime: now.Format(utils.TimeFormatDateTime),
	}, now); err != nil {
		return nil, err
	}
	markAPIAccessSessionIssued(auditContext, user.UserID, user.UserName, sessionID, token, "oidc", "completed")
	loginCompleted = true

	return &LoginResult{Token: token, UserID: user.UserID, UserName: user.UserName, SessionID: sessionID}, nil
}

func (s *AuthService) Register(user *SysUser) error {
	var count int64
	if err := s.DB.Model(&SysUser{}).Where("user_name = ? AND del_flag = '0'", user.UserName).Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return fmt.Errorf("该用户名已存在,请更换")
	}
	if user.Email != "" {
		if err := s.DB.Model(&SysUser{}).Where("email = ? AND del_flag = '0'", user.Email).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return fmt.Errorf("该邮箱已存在,请更换")
		}
	}
	hash, err := utils.HashBcrypt(user.Password)
	if err != nil {
		return fmt.Errorf("密码加密失败")
	}
	user.Password = hash
	user.Salt = ""
	return s.DB.Create(user).Error
}

// calcRiskScore 登录风险评分(对齐 NestJS mon_log.service.ts:125-148)
func (s *AuthService) calcRiskScore(userName, ip string, loginAttempts int) (int, string) {
	detail := make(map[string]int)

	// 新 IP:该用户从未用此 IP 成功登录过
	var knownCount int64
	if err := s.DB.Model(&SysLoginLog{}).Where("user_name = ? AND status = '0' AND ipaddr = ?", userName, ip).Limit(1).Count(&knownCount).Error; err == nil && knownCount == 0 {
		detail["newIp"] = 20
	}

	// 异常时间 (0:00-6:00 业务时区)
	bjHour := time.Now().In(utils.BizLoc).Hour()
	if bjHour >= 0 && bjHour < 6 {
		detail["oddHour"] = 10
	}

	// 连续失败次数(调用方在清零前已读取并传入)
	if loginAttempts >= 3 {
		detail["consecutiveFails"] = 25
	}

	score := 0
	for _, v := range detail {
		score += v
	}
	if score > 100 {
		score = 100
	}

	riskDetail := ""
	if len(detail) > 0 {
		b, err := json.Marshal(detail)
		if err != nil {
			return score, ""
		}
		riskDetail = string(b)
	}
	return score, riskDetail
}

func (s *AuthService) Logout(userID int, token string) error {
	ctx := context.Background()
	if err := revokeAdminToken(ctx, rds.Client, userID, token); err != nil {
		return err
	}
	if err := publishAdminSessionRevocation(ctx, rds.Client, userID, token, "logout"); err != nil {
		return err
	}
	// 在线记录 key 与索引成员由会话 SID 唯一确定, 直接删除
	claims, err := jwt.ParseTokenIgnoreExpiry(token)
	if err != nil || claims.SID == "" {
		return nil
	}
	if err := rds.Client.Del(ctx, AdminOnlineSession(userID, claims.SID)).Err(); err != nil {
		return err
	}
	return unindexAdminSession(ctx, rds.Client, userID, claims.SID)
}

// cacheUserInfo 缓存用户信息到 Redis,返回 deptName 供 AdminOnline 使用
// activeUserRolesQuery 用户名下未停用未删除的角色(别名 r),调用方自选列
func activeUserRolesQuery(db *gorm.DB, userID int) *gorm.DB {
	return db.Table("sys_role r").
		Joins("INNER JOIN sys_user_role ur ON ur.role_id = r.role_id").
		Where("ur.user_id = ? AND r.status = '0' AND r.del_flag = '0'", userID)
}

// activeUserPermsQuery 用户经未停用未删除角色获得的启用菜单权限标识(去重)
func activeUserPermsQuery(db *gorm.DB, userID int) *gorm.DB {
	return db.Table("sys_menu m").
		Joins("INNER JOIN sys_role_menu rm ON rm.menu_id = m.menu_id").
		Joins("INNER JOIN sys_user_role ur ON ur.role_id = rm.role_id").
		Joins("INNER JOIN sys_role r ON r.role_id = ur.role_id").
		Where("ur.user_id = ? AND m.status = '0' AND m.perms != '' AND r.status = '0' AND r.del_flag = '0'", userID).
		Distinct("m.perms")
}

// userUndeletedRolesQuery 用户关联的未删除角色完整行(含已停用)
func userUndeletedRolesQuery(db *gorm.DB, userID int) *gorm.DB {
	return db.Table("sys_role r").
		Joins("INNER JOIN sys_user_role ur ON ur.role_id = r.role_id").
		Where("ur.user_id = ? AND r.del_flag = '0'", userID).
		Select("r.*")
}

// userPostsQuery 用户关联的岗位完整行
func userPostsQuery(db *gorm.DB, userID int) *gorm.DB {
	return db.Table("sys_post p").
		Joins("INNER JOIN sys_user_post up ON up.post_id = p.post_id").
		Where("up.user_id = ?", userID).
		Select("p.*")
}

func (s *AuthService) cacheUserInfo(ctx context.Context, user *SysUser, ttl time.Duration) (string, error) {
	uid := user.UserID

	pipe := rds.Client.Pipeline()
	pipe.Set(ctx, AdminName(uid), user.UserName, ttl)
	pipe.Set(ctx, AdminNickName(uid), user.NickName, ttl)

	var roleKeys []string
	var permissions []string
	if err := activeUserRolesQuery(s.DB, uid).Distinct("r.role_key").Scan(&roleKeys).Error; err != nil {
		return "", err
	}

	// 加载完整角色对象(供 DataScope 使用)
	var roleObjs []RoleObj
	if err := activeUserRolesQuery(s.DB, uid).Select("r.role_id, r.role_key, r.data_scope").Scan(&roleObjs).Error; err != nil {
		return "", err
	}

	// 加载权限(只取未停用未删除的角色的权限,对齐 NestJS sys_menu.service.ts:235-243)
	if err := activeUserPermsQuery(s.DB, uid).Scan(&permissions).Error; err != nil {
		return "", err
	}

	// admin 角色拥有所有权限
	for _, rk := range roleKeys {
		if rk == "admin" {
			permissions = []string{"*:*:*"}
			break
		}
	}

	roleKeyJSON, err := json.Marshal(roleKeys)
	if err != nil {
		return "", err
	}
	permJSON, err := json.Marshal(permissions)
	if err != nil {
		return "", err
	}
	roleObjJSON, err := json.Marshal(roleObjs)
	if err != nil {
		return "", err
	}
	pipe.Set(ctx, AdminRoleKeys(uid), string(roleKeyJSON), ttl)
	pipe.Set(ctx, AdminPermissions(uid), string(permJSON), ttl)
	pipe.Set(ctx, AdminRoles(uid), string(roleObjJSON), ttl)

	// 部门信息
	deptName := ""
	if user.DeptID != nil {
		if err := s.DB.Model(&SysDept{}).Where("`dept_id` = ?", *user.DeptID).Select("dept_name").Scan(&deptName).Error; err != nil {
			return "", err
		}
		pipe.Set(ctx, AdminDeptID(uid), fmt.Sprintf("%d", *user.DeptID), ttl)
		pipe.Set(ctx, AdminDeptName(uid), deptName, ttl)
	}

	if _, err := pipe.Exec(ctx); err != nil {
		return "", err
	}
	authLog.Debugf("cached user info for uid=%d, roles=%v", uid, roleKeys)
	return deptName, nil
}

// writeAdminOnline 写在线信息到 Redis（仅存 tokenHash 摘要，不存明文 JWT）
func (s *AuthService) writeAdminOnline(ctx context.Context, user *SysUser, token string, pv int, sessionID, ip, userAgent, deptName string, meta OnlineLoginMeta, ttl time.Duration) error {
	if runes := []rune(userAgent); len(runes) > 2048 {
		userAgent = string(runes[:2048])
	}
	browser, os := parseUserAgent(userAgent)
	onlineKey := AdminOnlineSession(user.UserID, sessionID)
	expUnix := time.Now().Add(ttl).Unix()
	if claims, err := jwt.ParseTokenIgnoreExpiry(token); err == nil && claims.ExpiresAt != nil {
		expUnix = claims.ExpiresAt.Time.Unix()
	}
	info := OnlineInfo{
		TokenID:       onlineKey,
		UserID:        user.UserID,
		UserName:      user.UserName,
		UserAgent:     userAgent,
		Browser:       browser,
		OS:            os,
		IPAddr:        ip,
		LoginLocation: "",
		LoginTime:     time.Now().UTC().Format(utils.TimeFormatDateTime),
		DeptName:      deptName,
		Status:        meta.Status,
		Msg:           meta.Msg,
		RiskScore:     meta.RiskScore,
		RiskDetail:    meta.RiskDetail,
		SessionID:     sessionID,
		TokenHash:     apiAccessTokenHash(token),
		ExpiresAtUnix: expUnix,
		PV:            pv,
	}
	data, err := json.Marshal(info)
	if err != nil {
		return err
	}
	if err := rds.Client.Set(ctx, onlineKey, string(data), ttl).Err(); err != nil {
		return err
	}
	return nil
}

// loginLogSem 限制异步登录失败落库并发数，防止高频登录失败引发 goroutine 堆积与 DB 写放大。
var loginLogSem = make(chan struct{}, 16)

// WriteLoginLog 写登录日志(供 handler 在登录失败时调用，有界并发 + UA 截断)
func (s *AuthService) WriteLoginLog(userName, ip, userAgent, status, msg, authMethod string) {
	if runes := []rune(userName); len(runes) > 50 {
		userName = string(runes[:50])
	}
	if runes := []rune(userAgent); len(runes) > 2048 {
		userAgent = string(runes[:2048])
	}
	if runes := []rune(msg); len(runes) > 255 {
		msg = string(runes[:255])
	}
	select {
	case loginLogSem <- struct{}{}:
	default:
		authLog.Warnf("WriteLoginLog queue saturated, dropping failed log user=%s ip=%s", userName, ip)
		return
	}
	browser, os := parseUserAgent(userAgent)
	go func() {
		defer func() { <-loginLogSem }()
		now := time.Now().UTC()
		encoded, _ := json.Marshal(map[string]interface{}{"attemptedUserName": userName, "authMethod": authMethod, "reason": msg})
		if err := s.DB.Create(&SecurityAuditRecord{ID: uuid.NewString(), EventTime: now, CompletedAt: &now, Action: "login_failed", Resource: "admin_session", Phase: "failed", Method: "POST", Path: "/login", IP: ip, UserAgent: userAgent, Detail: string(encoded)}).Error; err != nil {
			authLog.Errorf("登录失败安全审计保存失败: %+v", err)
		}
		if err := s.DB.Create(&SysLoginLog{
			UserName:   userName,
			UserAgent:  &userAgent,
			AuthMethod: authMethod,
			IPAddr:     ip,
			Browser:    browser,
			OS:         os,
			Status:     status,
			Msg:        msg,
			LoginTime:  time.Now().UTC().Format(utils.TimeFormatDateTime),
		}).Error; err != nil {
			authLog.Warnf("WriteLoginLog failed user=%s ip=%s: %v", userName, ip, err)
		}
	}()
}

// GetInfo 获取当前用户信息(每次从 DB 重新加载角色/权限并回填 Redis)
func (s *AuthService) GetInfo(userID int) (map[string]interface{}, error) {
	var user SysUser
	if err := s.DB.Where("user_id = ?", userID).First(&user).Error; err != nil {
		return nil, err
	}

	ctx := context.Background()
	// 默认值收口在 config.Load 的 viper.SetDefault("app.token_period"),此处不再局部兜底(理由见那里注释)
	ttl := time.Duration(config.C.App.TokenPeriod) * time.Second

	// 从 DB 加载角色
	var roleKeys []string
	if err := activeUserRolesQuery(s.DB, userID).Distinct("r.role_key").Scan(&roleKeys).Error; err != nil {
		return nil, err
	}

	// 从 DB 加载权限
	var permissions []string
	if len(roleKeys) == 0 {
		permissions = []string{}
	} else {
		isAdmin := false
		for _, rk := range roleKeys {
			if rk == "admin" {
				isAdmin = true
				break
			}
		}
		if isAdmin {
			permissions = []string{"*:*:*"}
		} else {
			if err := activeUserPermsQuery(s.DB, userID).Scan(&permissions).Error; err != nil {
				return nil, err
			}
		}
	}

	// 加载完整角色对象(供 DataScope 使用)
	var roleObjs []RoleObj
	if err := activeUserRolesQuery(s.DB, userID).Select("r.role_id, r.role_key, r.data_scope").Scan(&roleObjs).Error; err != nil {
		return nil, err
	}

	// 部门信息
	var dept *SysDept
	if user.DeptID != nil {
		var d SysDept
		if err := s.DB.Where("dept_id = ? AND del_flag = '0'", *user.DeptID).First(&d).Error; err == nil {
			dept = &d
		}
	}
	user.Dept = nil // 清空,下面通过 userData map 注入

	// 用户岗位对象
	var posts []SysPost
	if err := userPostsQuery(s.DB, userID).Scan(&posts).Error; err != nil {
		return nil, err
	}
	if posts == nil {
		posts = []SysPost{}
	}

	// 用户角色对象(完整 role 对象,对齐 NestJS getInfo 返回的 user.roles)
	var userRoleObjs []SysRole
	if err := activeUserRolesQuery(s.DB, userID).Select("r.*").Scan(&userRoleObjs).Error; err != nil {
		return nil, err
	}
	if userRoleObjs == nil {
		userRoleObjs = []SysRole{}
	}

	// 构建 user map,注入 dept/posts/roles(精简字段对齐 NestJS)
	userJSON, err := json.Marshal(user)
	if err != nil {
		return nil, err
	}
	var userData map[string]interface{}
	if err := json.Unmarshal(userJSON, &userData); err != nil {
		return nil, err
	}
	if dept != nil {
		// 对齐 NestJS: dept 用 parentDeptId 字段(不用 parentId)
		var parentDeptID interface{} = dept.ParentDeptID
		userData["dept"] = map[string]interface{}{
			"deptId":       dept.DeptID,
			"parentDeptId": parentDeptID,
			"deptName":     dept.DeptName,
			"orderNum":     dept.OrderNum,
			"leader":       dept.Leader,
			"phone":        dept.Phone,
			"email":        dept.Email,
			"status":       dept.Status,
			"createTime":   dept.CreateTime,
			"updateTime":   dept.UpdateTime,
			"createBy":     dept.CreateBy,
			"updateBy":     dept.UpdateBy,
			"remark":       dept.Remark,
			"delFlag":      dept.DelFlag,
			"mpath":        dept.Mpath,
		}
	} else {
		userData["dept"] = nil
	}
	postVOs := make([]map[string]interface{}, 0, len(posts))
	for _, p := range posts {
		postVOs = append(postVOs, map[string]interface{}{
			"postId":     p.PostID,
			"postCode":   p.PostCode,
			"postName":   p.PostName,
			"postSort":   p.PostSort,
			"status":     p.Status,
			"createTime": p.CreateTime,
			"updateTime": p.UpdateTime,
			"createBy":   p.CreateBy,
			"updateBy":   p.UpdateBy,
			"remark":     p.Remark,
		})
	}
	roleVOs := make([]map[string]interface{}, 0, len(userRoleObjs))
	for _, r := range userRoleObjs {
		roleVOs = append(roleVOs, map[string]interface{}{
			"roleId":            r.RoleID,
			"roleName":          r.RoleName,
			"roleKey":           r.RoleKey,
			"roleSort":          r.RoleSort,
			"dataScope":         r.DataScope,
			"menuCheckStrictly": r.MenuCheckStrictly,
			"deptCheckStrictly": r.DeptCheckStrictly,
			"delFlag":           r.DelFlag,
			"status":            r.Status,
			"createTime":        r.CreateTime,
			"updateTime":        r.UpdateTime,
			"createBy":          r.CreateBy,
			"updateBy":          r.UpdateBy,
			"remark":            r.Remark,
		})
	}
	userData["posts"] = postVOs
	userData["roles"] = roleVOs

	// 回填 Redis(对齐 cacheUserInfo 的全量字段)
	roleKeyJSON, err := json.Marshal(roleKeys)
	if err != nil {
		return nil, err
	}
	permJSON, err := json.Marshal(permissions)
	if err != nil {
		return nil, err
	}
	roleObjJSON, err := json.Marshal(roleObjs)
	if err != nil {
		return nil, err
	}
	pipe := rds.Client.Pipeline()
	pipe.Set(ctx, AdminRoleKeys(userID), string(roleKeyJSON), ttl)
	pipe.Set(ctx, AdminPermissions(userID), string(permJSON), ttl)
	pipe.Set(ctx, AdminRoles(userID), string(roleObjJSON), ttl)
	pipe.Set(ctx, AdminName(userID), user.UserName, ttl)
	pipe.Set(ctx, AdminNickName(userID), user.NickName, ttl)
	if user.DeptID != nil {
		deptName := ""
		if dept != nil {
			deptName = dept.DeptName
		}
		pipe.Set(ctx, AdminDeptID(userID), fmt.Sprintf("%d", *user.DeptID), ttl)
		pipe.Set(ctx, AdminDeptName(userID), deptName, ttl)
	} else {
		pipe.Del(ctx, AdminDeptID(userID))
		pipe.Del(ctx, AdminDeptName(userID))
	}
	if _, err := pipe.Exec(ctx); err != nil {
		return nil, err
	}

	return map[string]interface{}{
		"user":        userData,
		"roles":       roleKeys,
		"permissions": permissions,
	}, nil
}

// ReloadPermissionCache 从 DB 重建指定用户的权限缓存到 Redis(对齐 NestJS guard 的 reloadPermissions)
func (s *AuthService) ReloadPermissionCache(userID int) error {
	var user SysUser
	if err := s.DB.Where("user_id = ? AND del_flag = '0'", userID).First(&user).Error; err != nil {
		return err
	}
	if user.Status == "1" {
		return fmt.Errorf("user %d is disabled", userID)
	}
	ctx := context.Background()
	// 默认值收口在 config.Load 的 viper.SetDefault("app.token_period"),此处不再局部兜底(理由见那里注释)
	ttl := time.Duration(config.C.App.TokenPeriod) * time.Second
	_, err := s.cacheUserInfo(ctx, &user, ttl)
	return err
}

// parseUserAgent 简单解析 User-Agent 得到浏览器和操作系统
func parseUserAgent(ua string) (browser, os string) {
	ua = strings.ToLower(ua)
	switch {
	case strings.Contains(ua, "edg"):
		browser = "Edge"
	case strings.Contains(ua, "chrome") && !strings.Contains(ua, "edg"):
		browser = "Chrome"
	case strings.Contains(ua, "firefox"):
		browser = "Firefox"
	case strings.Contains(ua, "safari") && !strings.Contains(ua, "chrome"):
		browser = "Safari"
	default:
		browser = "Unknown"
	}
	switch {
	case strings.Contains(ua, "windows"):
		os = "Windows"
	case strings.Contains(ua, "mac os"):
		os = "macOS"
	case strings.Contains(ua, "linux"):
		os = "Linux"
	case strings.Contains(ua, "android"):
		os = "Android"
	case strings.Contains(ua, "iphone") || strings.Contains(ua, "ipad"):
		os = "iOS"
	default:
		os = "Unknown"
	}
	return
}

func generateAdminSessionID() string {
	var bytes [6]byte
	if _, err := rand.Read(bytes[:]); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return fmt.Sprintf("%x", bytes[:])
}
