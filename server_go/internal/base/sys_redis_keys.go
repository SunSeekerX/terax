package base

// Redis Schema Registry - 系统底座
// 对标 NestJS server/src/modules/sys_redis_keys.ts
// 所有系统底座 Redis key 在此定义,禁止在 service 中硬编码 key 字符串

import (
	"fmt"
	"strings"
	"time"
)

const GlobalPrefix = "terax:"
const AdminPrefix = "terax:admin:"
const CaptchaPrefix = "terax:captcha:"
const SysPrefix = "terax:sys:"

// ========== 验证码 (captcha) ==========

// CaptchaImg 验证码图片 - String: 验证码文本
func CaptchaImg(uuid string) string { return fmt.Sprintf("terax:captcha:%s", uuid) }

// ========== 管理员 (admin) ==========

// AdminToken 单会话 token - String: JWT token
func AdminToken(uid int) string { return fmt.Sprintf("terax:admin:token:%d", uid) }

// AdminTokens 多会话 token - Set: member = token string
func AdminTokens(uid int) string { return fmt.Sprintf("terax:admin:tokens:%d", uid) }

// String: 原始后台token,只供30秒内一次GETDEL消费;key仅含票据SHA256.
func AdminWebSocketTicket(ticketHash string) string { return "terax:admin:ws_ticket:" + ticketHash }

const AdminWebSocketTicketLength = 64

// AdminVersion 密码版本 - String: 版本号(密码变更强制重登)
func AdminVersion(uid int) string { return fmt.Sprintf("terax:admin:version:%d", uid) }

// AdminUserInfo 用户基本信息 - String: JSON
func AdminUserInfo(uid int) string { return fmt.Sprintf("terax:admin:userinfo:%d", uid) }

// AdminName 用户名 - String
func AdminName(uid int) string { return fmt.Sprintf("terax:admin:name:%d", uid) }

// AdminNickName 昵称 - String
func AdminNickName(uid int) string { return fmt.Sprintf("terax:admin:nick_name:%d", uid) }

// AdminDeptID 部门 ID - String
func AdminDeptID(uid int) string { return fmt.Sprintf("terax:admin:dept_id:%d", uid) }

// AdminDeptName 部门名称 - String
func AdminDeptName(uid int) string { return fmt.Sprintf("terax:admin:dept_name:%d", uid) }

// AdminPermissions 权限标识列表 - String: JSON 数组
func AdminPermissions(uid int) string { return fmt.Sprintf("terax:admin:permissions:%d", uid) }

// AdminRoleKeys 角色标识列表 - String: JSON 数组
func AdminRoleKeys(uid int) string { return fmt.Sprintf("terax:admin:role_keys:%d", uid) }

// AdminRoles 角色对象列表 - String: JSON 数组
func AdminRoles(uid int) string { return fmt.Sprintf("terax:admin:roles:%d", uid) }

// AdminOnlinePrefix 在线信息 key 前缀
const AdminOnlinePrefix = "terax:admin:online:"

// AdminSessionKickChannel 后台会话失效广播(两端共用);权限失效动作必发
const AdminSessionKickChannel = "terax:admin:session:kick"

const AdminNotificationCleanupKey = "terax:admin:notification:cleanup"
const AdminNotificationRedisKeyTTL = 90 * time.Second

// AdminOnlineSession 在线信息(session 粒度)
func AdminOnlineSession(uid int, sessionID string) string {
	return fmt.Sprintf("terax:admin:online:%d:%s", uid, sessionID)
}

// AdminSessionIndex 后台会话索引 - ZSet: member = {userId}:{sessionId}(在线记录 key 去掉 AdminOnlinePrefix), score = 会话到期 Unix 秒.
// 登录写入并清掉已过期成员, 退出/强退/清理移除; 条目数以未过期后台会话数为界. 两端共用, 列表与清理不再全库 SCAN.
// 索引上线前的存量登录态由 redismigrate 003 清除, 重新登录后进入索引
const AdminSessionIndex = "terax:admin:session_index"

// AdminSessionRedisKeyLimitsBatch 按索引批量删除在线记录的每批条数
const AdminSessionRedisKeyLimitsBatch = 1000

// AdminSessionFingerprintPrefix 仅是安全强退标识,不存为Redis键,不包含原token.
const AdminSessionFingerprintPrefix = "terax:admin:fingerprint:"

// 登录失败三件套按 IP/账号双轨独立计数
// 双轨并存,任一命中即生效;IP key 保持原名.

// AdminLoginAttempts 登录失败次数 - String: counter
func AdminLoginAttempts(dim string) string {
	return fmt.Sprintf("terax:admin:login_attempts:%s", dim)
}

// AdminLoginLock 登录硬锁 - String: 解锁时间戳ms(TTL=本档锁时长)
func AdminLoginLock(dim string) string { return fmt.Sprintf("terax:admin:login_lock:%s", dim) }

// AdminLoginLockLevel 阶梯锁档位记忆 - String(int)
func AdminLoginLockLevel(dim string) string {
	return fmt.Sprintf("terax:admin:login_lock_level:%s", dim)
}

// AdminLoginAcctDim 账号维度标识:归一化(trim+小写)后加 acct: 段,与上面三个 key 构造器共用.
// 必须归一化--同一账号大小写不同会被算成两个计数器,等于给攻击者免费翻倍配额
func AdminLoginAcctDim(username string) string {
	return "acct:" + strings.ToLower(strings.TrimSpace(username))
}

// AdminRepeatSubmit 防重复提交 - String: JSON
func AdminRepeatSubmit(url string) string { return fmt.Sprintf("terax:admin:repeat:%s", url) }

// ========== 系统配置 (sys) ==========

// SysConfig 系统配置 - String: 配置值
func SysConfigKey(key string) string { return fmt.Sprintf("terax:sys:config:%s", key) }

// SysDict 字典缓存 - String: JSON 数组
func SysDict(dictType string) string { return fmt.Sprintf("terax:sys:dict:%s", dictType) }

// SysWebConfig Web 用户配置 - String: JSON
func SysWebConfig(uid int) string { return fmt.Sprintf("terax:sys:web_config:%d", uid) }

// SysTableConfig 表格列配置 - String: JSON
func SysTableConfig(uid int, tableName string) string {
	return fmt.Sprintf("terax:sys:table_config:%d:%s", uid, tableName)
}

// SysMemSnapshot Redis 内存快照 - List: JSON snapshot
const SysMemSnapshot = "terax:sys:mem_snapshot"

// Go 内存配置:一个广播频道及一个跨运行时保存锁,锁按现有机制续租.
const GoMemoryConfigChannel = "terax:monitor:go_memory:config_updated"
const GoMemoryConfigLock = "terax:monitor:go_memory:config_lock"
const GoMemoryRedisKeyTTL = 30 * time.Second

// SysMemSnapshotRound 最近成功的自动采集计划时刻(UTC Unix 毫秒),固定单 key,保留 48 小时.
const SysMemSnapshotRound = "terax:sys:mem_snapshot_round"
const TTLMemorySnapshotRound = 48 * time.Hour

// ========== Worker Registry ==========

// Workers 所有 worker 注册信息 - Hash: field = workerID, value = JSON
const Workers = "terax:workers"

// WorkerHeartbeat worker 心跳 - String: "1",带 TTL
func WorkerHeartbeat(workerID string) string {
	return fmt.Sprintf("terax:worker:%s:heartbeat", workerID)
}

// WorkerPrefix worker 相关 key 前缀(供 SCAN 模式匹配用)
const WorkerPrefix = "terax:worker:"

// WorkerSnapshot worker 快照 - String: JSON
func WorkerSnapshot(workerID, snapshotType string) string {
	return fmt.Sprintf("terax:worker:%s:snapshot:%s", workerID, snapshotType)
}

// ========== 性能诊断 CPU 采样指令总线(语言无关,NestJS/Go/Rust 共用)==========

// DiagProfileCmdChannel 采样指令广播频道 - Pub/Sub: JSON { requestId, targets, seconds, top, raw, wid }
const DiagProfileCmdChannel = "terax:diag:profile:cmd"

// DiagProfileResult 采样结果 - String: JSON,目标 worker 采完写入,发起方轮询取回后删除
func DiagProfileResult(requestID, workerID string) string {
	return fmt.Sprintf("terax:diag:profile:result:%s:%s", requestID, workerID)
}

// ========== TTL 配置 ==========

// APIAccessConfigChannel API 访问监控配置失效广播,Pub/Sub 不存数据且无 TTL.
const APIAccessConfigChannel = "terax:monitor:api_access:config_updated"

// Frontend performance dirty hours persist until a successful fenced rebuild.
const FrontendDirtyKey = "terax:monitor:frontend:dirty"            // ZSET hour -> revision, no TTL
const FrontendRevisionKey = "terax:monitor:frontend:revision"      // monotonic counter, no TTL
const FrontendLeaseKey = "terax:monitor:frontend:lease"            // String UUID, 60 seconds
const FrontendAlertRoundKey = "terax:monitor:frontend:alert_round" // String config hash/window, 24 hours

const FrontendCleanupRoundKey = "terax:monitor:frontend:cleanup_round" // String UTC hour, 48 hours

const FrontendRetryKey = "terax:monitor:frontend:retry"                // ZSET hour -> retry epoch seconds
const FrontendRollupErrorsKey = "terax:monitor:frontend:rollup_errors" // HASH hour -> bounded error text, pruned at 31 days
const FrontendAlertStatesKey = "terax:monitor:frontend:alert_states"   // HASH issue -> config/window/state, 31 days

const (
	TTLCaptcha              = 5 * time.Minute // 验证码
	TTLAdminWebSocketTicket = 30 * time.Second
	TTLAdminToken           = 24 * time.Hour   // 管理员 token(可通过 config 覆盖)
	TTLAdminOnline          = 24 * time.Hour   // 在线信息
	TTLLoginAttempt         = 1 * time.Hour    // 登录失败计数
	TTLLoginLockLevel       = 1 * time.Hour    // 阶梯锁档位记忆窗口
	TTLDictCache            = 24 * time.Hour   // 字典缓存
	TTLConfigCache          = 24 * time.Hour   // 配置缓存
	TTLHeartbeat            = 30 * time.Second // Worker 心跳
	TTLSnapshot             = 60 * time.Second // Worker 快照

	TTLDiagProfileResult = 120 * time.Second // CPU 采样结果键
)

const SysRedisKeyLimitsMemSnapshotMax = 48

func ObservabilityClientEvent(eventHash string) string {
	return "terax:observability:client_event:" + eventHash
}

const ObservabilityRedisKeyTTLClientEvent = 8 * 24 * time.Hour
const ObservabilityRedisKeyLimitsBatchEvents = 20

// CaptureStorageAlert 采集容量邮件去重:固定状态 x 最多 20 个接收邮箱哈希,15 分钟过期.
func CaptureStorageAlert(state, recipientHash string) string {
	return fmt.Sprintf("terax:monitor:capture_storage_alert:%s:%s", state, recipientHash)
}

const CaptureStorageAlertRedisKeyTTL = 15 * time.Minute
const CaptureStorageAlertRedisKeyLimitsRecipients = 20
