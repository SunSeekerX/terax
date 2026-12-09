package logger

import "strings"

// access 行日志级别判据;[ALIGN] NestJS resolveAccessLogLevel 逐字一致.
// DEC_20260728_001241 判据收口于此:error=真 bug;warn=4xx/529/502/504/501/localReject;info=正常.
type AccessLogLevel int

const (
	AccessLevelInfo AccessLogLevel = iota
	AccessLevelWarn
	AccessLevelError
)

// nonBugStatuses:非我方 bug 的 5xx(529/502/504/501)归 warn;pkg/logger 零业务依赖故不引 apperr
var nonBugStatuses = map[int]bool{529: true, 502: true, 504: true, 501: true}

// ResolveAccessLogLevel 按状态码 + 是否本地门禁拒绝,判定 access 行该用哪个级别
func ResolveAccessLogLevel(status int, localReject bool) AccessLogLevel {
	if status < 400 {
		return AccessLevelInfo
	}
	if status < 500 {
		return AccessLevelWarn
	}
	// 本地门禁拒绝被 cloak 成 5xx:确定性关卡拒绝,非上游故障
	if localReject {
		return AccessLevelWarn
	}
	if nonBugStatuses[status] {
		return AccessLevelWarn
	}
	return AccessLevelError
}

// 高频轮询端点 200 access 豁免清单(两端逐字对齐)
// DEC_20260728_001241 只豁免 200;路径不含 API 前缀;异常仍记日志
// [ALIGN] NestJS modules/common/interceptors.ts HIGH_FREQUENCY_POLL_PATHS 必须逐字一致
var highFrequencyPollPaths = []string{
	// 登录页轮询
	"/check-captcha-required",
	// 后台渠道健康看板
	"/relay/groups-health",
	// 用户端 Key 面板轮询
	"/relay/key-query",
	"/relay/public-config",
	"/relay/public-announcements",
	// DEC_20260728_012237 流量分析采集面
	"/analytics/collect",
	"/analytics/heartbeat",
	"/analytics/public-stats",
}

// IsHighFrequencyPollPath 后缀匹配路径(兼容任意 API 前缀)
func IsHighFrequencyPollPath(reqPath string) bool {
	for _, path := range highFrequencyPollPaths {
		if strings.HasSuffix(reqPath, path) {
			return true
		}
	}
	return false
}
