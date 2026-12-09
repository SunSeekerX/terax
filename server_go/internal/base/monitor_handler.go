package base

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"

	"terax_server/pkg/pagination"
	rds "terax_server/pkg/redis"
	"terax_server/pkg/response"
)

// 监控页缓存清理的 key 前缀注册表;各业务域启动时注册,base handler 只查表,读写锁防竞态
var (
	cachePatternMu sync.RWMutex
	cachePatterns  = map[string][]string{}
)

// RegisterCachePatterns 注册某缓存名对应的 key 前缀模式(重复注册以最后一次为准)
func RegisterCachePatterns(name string, patterns []string) {
	cachePatternMu.Lock()
	defer cachePatternMu.Unlock()
	cachePatterns[strings.ToLower(name)] = patterns
}

// CachePatterns 取某缓存名已注册的前缀模式;未注册返回 nil
func CachePatterns(name string) []string {
	cachePatternMu.RLock()
	defer cachePatternMu.RUnlock()
	return cachePatterns[strings.ToLower(name)]
}

// base 自身的前缀就地注册(同包无依赖问题),业务域各自在其 RegisterRoutes 里注册
func init() {
	RegisterCachePatterns("workers", []string{Workers, WorkerPrefix + "*"})
	RegisterCachePatterns("admin", []string{AdminPrefix + "*", CaptchaPrefix + "*", SysPrefix + "*"})
}

// MonitorHandler 系统监控 Handler
type MonitorHandler struct {
	MonitorSvc    *MonitorService
	DatabaseSvc   *DatabaseService
	OnlineSvc     *OnlineService
	ChMonSvc      *ClickHouseMonitorService
	dashboardFeed *dashboardFeed
}

func NewMonitorHandler(monSvc *MonitorService, dbSvc *DatabaseService, onlineSvc *OnlineService) *MonitorHandler {
	handler := &MonitorHandler{
		MonitorSvc:  monSvc,
		DatabaseSvc: dbSvc,
		OnlineSvc:   onlineSvc,
	}
	handler.dashboardFeed = newDashboardFeed(handler.dashboardSnapshot)
	return handler
}

// ========== Dashboard / Server ==========

// Dashboard GET /monitor/dashboard - 仪表盘聚合数据
func (h *MonitorHandler) Dashboard(c *gin.Context) {
	response.Ok(c, h.dashboardSnapshot(c.Request.Context()))
}

func (h *MonitorHandler) dashboardSnapshot(ctx context.Context) map[string]interface{} {
	data := h.MonitorSvc.GetDashboard()
	cluster := h.MonitorSvc.GetAllWorkerMetrics()
	return map[string]interface{}{
		"server":     data.Server,
		"mysql":      data.Mysql,
		"redis":      data.Redis,
		"clickhouse": h.ChMonSvc.GetOverview(ctx),
		"process":    data.Process,
		"cluster":    cluster,
	}
}

// Server GET /monitor/server - 服务器信息
func (h *MonitorHandler) Server(c *gin.Context) {
	data := h.MonitorSvc.GetServerInfo()
	response.Ok(c, data)
}

// ========== Cache ==========

func (h *MonitorHandler) CacheOverview(c *gin.Context) {
	response.Ok(c, h.MonitorSvc.GetRedisInfoPayload())
}

// monitorableCacheNames 可监控的缓存类别全集;缓存监控读/删的白名单口径以此为单一真值源
var monitorableCacheNames = []string{"workers", "admin"}

// isProtectedCacheKey 硬编码屏蔽认证凭据、会话索引、防爆破锁、验证码、离线防重放与安全风控核心键，禁止通过缓存监控读删。
func isProtectedCacheKey(key string) bool {
	k := strings.TrimSpace(key)
	for _, prefix := range []string{
		"terax:admin:token:",
		"terax:admin:tokens:",
		"terax:admin:online:",
		"terax:admin:ws_ticket:",
		"terax:admin:oidc_flow:",
		"terax:admin:login_",
		"terax:admin:sessions:",
		"terax:captcha:",
		"terax:sec:",
		"terax:offline_sync:",
	} {
		if strings.HasPrefix(k, prefix) {
			return true
		}
	}
	return false
}

func (h *MonitorHandler) CacheNames(c *gin.Context) {
	names := []map[string]interface{}{}
	for _, cacheName := range monitorableCacheNames {
		names = append(names, map[string]interface{}{
			"cacheName": cacheName,
			"remark":    cacheName,
		})
	}
	response.Ok(c, names)
}

func (h *MonitorHandler) CacheKeys(c *gin.Context) {
	cacheName := c.Param("cacheName")
	patterns := monitorCachePatterns(cacheName)
	if len(patterns) == 0 {
		response.Ok(c, []interface{}{})
		return
	}
	ctx := context.Background()
	keySet := make(map[string]struct{})
	for _, pattern := range patterns {
		var cursor uint64
		for {
			keys, next, err := rds.Client.Scan(ctx, cursor, pattern, 200).Result()
			if err != nil {
				break
			}
			for _, key := range keys {
				if isProtectedCacheKey(key) {
					continue
				}
				keySet[key] = struct{}{}
			}
			cursor = next
			if cursor == 0 {
				break
			}
		}
	}
	keys := make([]string, 0, len(keySet))
	for key := range keySet {
		keys = append(keys, key)
	}
	response.Ok(c, keys)
}

func (h *MonitorHandler) CacheValue(c *gin.Context) {
	cacheName := c.Param("cacheName")
	cacheKey := strings.TrimPrefix(c.Param("cacheKey"), "/")
	if cacheName == "" || cacheKey == "" {
		response.Fail(c, "参数错误")
		return
	}
	// 安全边界:cacheKey 必须落在该 cacheName 类别覆盖的前缀下且非受保护认证/安全键
	if !keyMatchesCacheName(cacheName, cacheKey) || isProtectedCacheKey(cacheKey) {
		response.Fail(c, "非法或受保护缓存键")
		return
	}
	ctx := context.Background()
	valueType, err := rds.Client.Type(ctx, cacheKey).Result()
	if err != nil {
		response.Fail(c, "读取缓存失败")
		return
	}
	if valueType == "none" {
		response.Fail(c, "缓存不存在")
		return
	}
	cacheValue := ""
	switch valueType {
	case "string":
		cacheValue, err = rds.Client.Get(ctx, cacheKey).Result()
		if err != nil {
			response.Fail(c, "读取缓存失败")
			return
		}
	case "hash":
		hashValue, err := rds.Client.HGetAll(ctx, cacheKey).Result()
		if err != nil {
			response.Fail(c, "读取缓存失败")
			return
		}
		raw, err := json.MarshalIndent(hashValue, "", "  ")
		if err != nil {
			response.Fail(c, "读取缓存失败")
			return
		}
		cacheValue = string(raw)
	case "list":
		listValue, err := rds.Client.LRange(ctx, cacheKey, 0, 99).Result()
		if err != nil {
			response.Fail(c, "读取缓存失败")
			return
		}
		raw, err := json.MarshalIndent(listValue, "", "  ")
		if err != nil {
			response.Fail(c, "读取缓存失败")
			return
		}
		cacheValue = string(raw)
	case "set":
		setValue, err := rds.Client.SMembers(ctx, cacheKey).Result()
		if err != nil {
			response.Fail(c, "读取缓存失败")
			return
		}
		raw, err := json.MarshalIndent(setValue, "", "  ")
		if err != nil {
			response.Fail(c, "读取缓存失败")
			return
		}
		cacheValue = string(raw)
	case "zset":
		zsetValue, err := rds.Client.ZRangeWithScores(ctx, cacheKey, 0, 99).Result()
		if err != nil {
			response.Fail(c, "读取缓存失败")
			return
		}
		raw, err := json.MarshalIndent(zsetValue, "", "  ")
		if err != nil {
			response.Fail(c, "读取缓存失败")
			return
		}
		cacheValue = string(raw)
	default:
		cacheValue = valueType
	}
	response.Ok(c, map[string]interface{}{
		"cacheName":  cacheName,
		"cacheKey":   cacheKey,
		"cacheValue": cacheValue,
	})
}

func (h *MonitorHandler) ClearCacheName(c *gin.Context) {
	cacheName := c.Param("cacheName")
	patterns := monitorCachePatterns(cacheName)
	if len(patterns) == 0 {
		response.OkMsg(c, "ok")
		return
	}
	ctx := context.Background()
	for _, pattern := range patterns {
		var cursor uint64
		for {
			keys, next, err := rds.Client.Scan(ctx, cursor, pattern, 200).Result()
			if err != nil {
				response.Fail(c, "清理缓存失败")
				return
			}
			if len(keys) > 0 {
				deletable := make([]string, 0, len(keys))
				for _, key := range keys {
					if !isProtectedCacheKey(key) {
						deletable = append(deletable, key)
					}
				}
				if len(deletable) > 0 {
					if err := rds.Client.Del(ctx, deletable...).Err(); err != nil {
						response.Fail(c, "清理缓存失败")
						return
					}
				}
			}
			cursor = next
			if cursor == 0 {
				break
			}
		}
	}
	response.OkMsg(c, "ok")
}

func (h *MonitorHandler) ClearCacheKey(c *gin.Context) {
	cacheKey := strings.TrimPrefix(c.Param("cacheKey"), "/")
	if cacheKey != "" {
		// 安全边界:只允许清理可监控前缀下的非受保护 key
		if !isMonitorableCacheKey(cacheKey) || isProtectedCacheKey(cacheKey) {
			response.Fail(c, "非法或受保护缓存键")
			return
		}
		if err := rds.Client.Del(context.Background(), cacheKey).Err(); err != nil {
			response.Fail(c, "清理缓存失败")
			return
		}
	}
	response.OkMsg(c, "ok")
}

func (h *MonitorHandler) ClearCacheAll(c *gin.Context) {
	ctx := context.Background()
	// 只清可监控类别的前缀,不盲清 terax:* 全库
	// (防误删 lock:cron 等不属于任何 cacheName 的运行态协同 key)
	for _, pattern := range allMonitorableCachePatterns() {
		var cursor uint64
		for {
			keys, next, err := rds.Client.Scan(ctx, cursor, pattern, 500).Result()
			if err != nil {
				response.Fail(c, "清理缓存失败")
				return
			}
			if len(keys) > 0 {
				deletable := make([]string, 0, len(keys))
				for _, key := range keys {
					if !isProtectedCacheKey(key) {
						deletable = append(deletable, key)
					}
				}
				if len(deletable) > 0 {
					if err := rds.Client.Del(ctx, deletable...).Err(); err != nil {
						response.Fail(c, "清理缓存失败")
						return
					}
				}
			}
			cursor = next
			if cursor == 0 {
				break
			}
		}
	}
	response.OkMsg(c, "ok")
}

// 前缀清单来自 base/rediskey 注册表:base 自身前缀就地注册,各业务域在其 RegisterRoutes 里注册自己的.
// 不在此处硬编码各域前缀--那需要 base import 业务域 rediskey 包(base->biz 反向依赖),
// 且新增域漏改这里不会报错,只会静默漏清缓存.
func monitorCachePatterns(cacheName string) []string {
	return CachePatterns(cacheName)
}

// keyMatchesCacheName 校验 cacheKey 落在该类别覆盖的前缀下,防越权读/删任意 Redis key
func keyMatchesCacheName(cacheName, cacheKey string) bool {
	for _, pattern := range monitorCachePatterns(cacheName) {
		if strings.HasPrefix(cacheKey, strings.TrimSuffix(pattern, "*")) {
			return true
		}
	}
	return false
}

// isMonitorableCacheKey 校验 cacheKey 落在任一可监控类别前缀下(用于无 cacheName 的清理路径)
func isMonitorableCacheKey(cacheKey string) bool {
	for _, cacheName := range monitorableCacheNames {
		if keyMatchesCacheName(cacheName, cacheKey) {
			return true
		}
	}
	return false
}

// allMonitorableCachePatterns 汇总所有可监控类别的前缀 pattern(用于清空缓存,不盲清全库)
func allMonitorableCachePatterns() []string {
	var patterns []string
	for _, cacheName := range monitorableCacheNames {
		patterns = append(patterns, monitorCachePatterns(cacheName)...)
	}
	return patterns
}

// ========== Database ==========

// ListTables GET /monitor/database/tables
func (h *MonitorHandler) ListTables(c *gin.Context) {
	tables, err := h.DatabaseSvc.ListTables()
	if err != nil {
		response.Fail(c, err.Error())
		return
	}
	response.Ok(c, tables)
}

// GetColumns GET /monitor/database/columns/:tableName
func (h *MonitorHandler) GetColumns(c *gin.Context) {
	tableName := c.Param("tableName")
	columns, err := h.DatabaseSvc.GetColumns(tableName)
	if err != nil {
		response.Fail(c, err.Error())
		return
	}
	response.Ok(c, columns)
}

// GetIndexes GET /monitor/database/indexes/:tableName
func (h *MonitorHandler) GetIndexes(c *gin.Context) {
	tableName := c.Param("tableName")
	indexes, err := h.DatabaseSvc.GetIndexes(tableName)
	if err != nil {
		response.Fail(c, err.Error())
		return
	}
	response.Ok(c, indexes)
}

// GetTableData GET /monitor/database/data/:tableName
func (h *MonitorHandler) GetTableData(c *gin.Context) {
	tableName := c.Param("tableName")
	pageNum, pageSize := pagination.ParsePage(c, 100)
	data, err := h.DatabaseSvc.GetTableDataFiltered(tableName, TableDataQuery{
		PageNum:       pageNum,
		PageSize:      pageSize,
		FilterColumn:  c.Query("filterColumn"),
		FilterValue:   c.Query("filterValue"),
		FilterMode:    c.DefaultQuery("filterMode", "like"),
		OrderByColumn: c.Query("orderByColumn"),
		IsAsc:         c.Query("isAsc"),
	})
	if err != nil {
		response.Fail(c, err.Error())
		return
	}
	response.Ok(c, data)
}

// GetCreateSQL GET /monitor/database/create-sql/:tableName
func (h *MonitorHandler) GetCreateSQL(c *gin.Context) {
	tableName := c.Param("tableName")
	result, err := h.DatabaseSvc.GetCreateSQL(tableName)
	if err != nil {
		response.Fail(c, err.Error())
		return
	}
	response.Ok(c, result)
}

// ========== Online ==========

// ListOnline GET /monitor/online/list
func (h *MonitorHandler) ListOnline(c *gin.Context) {
	ipaddr := c.Query("ipaddr")
	userName := c.Query("userName")
	data, err := h.OnlineSvc.ListOnline(ipaddr, userName)
	if err != nil {
		response.Fail(c, "查询在线用户失败: "+err.Error())
		return
	}
	response.Ok(c, data)
}

// ForceLogout DELETE /monitor/online/:tokenKey
func (h *MonitorHandler) ForceLogout(c *gin.Context) {
	tokenKey := c.Param("tokenKey")
	if tokenKey == "" {
		tokenKey = c.Param("tokenId")
	}
	detail := h.OnlineSvc.logoutAuditTarget(c.Request.Context(), tokenKey)
	SetAPIAccessAuditDetail(c, detail)
	defer func() { SetAPIAccessAuditDetail(c, detail) }()
	if err := h.OnlineSvc.ForceLogout(tokenKey); err != nil {
		detail["phase"] = "failed"
		response.Fail(c, "强退失败: "+err.Error())
		return
	}
	detail["phase"] = "completed"
	response.Ok(c)
}

// ========== Resource ==========

// GetTableSizes GET /monitor/resource/table-sizes
func (h *MonitorHandler) GetTableSizes(c *gin.Context) {
	response.Ok(c, h.MonitorSvc.GetLatestTableSizes())
}

// GetTableSizeTrend GET /monitor/resource/table-sizes/trend
func (h *MonitorHandler) GetTableSizeTrend(c *gin.Context) {
	days, _ := strconv.Atoi(c.DefaultQuery("days", "7"))
	response.Ok(c, h.MonitorSvc.GetTableSizeTrend(c.Query("tableName"), days))
}

// GetRedisMemory GET /monitor/resource/redis-memory
func (h *MonitorHandler) GetRedisMemory(c *gin.Context) {
	response.Ok(c, h.MonitorSvc.GetLatestRedisMemory())
}

// GetRedisMemoryHistory GET /monitor/resource/redis-memory/history
func (h *MonitorHandler) GetRedisMemoryHistory(c *gin.Context) {
	limit, _ := strconv.ParseInt(c.DefaultQuery("limit", "24"), 10, 64)
	response.Ok(c, h.MonitorSvc.GetRedisMemoryHistory(limit))
}

// ========== Worker ==========

// GetWorkerList GET /monitor/worker/list
func (h *MonitorHandler) GetWorkerList(c *gin.Context) {
	response.Ok(c, h.MonitorSvc.GetWorkerList())
}

// GetWorkerMetrics GET /monitor/worker/metrics
func (h *MonitorHandler) GetWorkerMetrics(c *gin.Context) {
	response.Ok(c, h.MonitorSvc.GetAllWorkerMetrics())
}

// GetWorkerTrends GET /monitor/worker/trends
func (h *MonitorHandler) GetWorkerTrends(c *gin.Context) {
	workerID := c.Query("workerId")
	if workerID == "" {
		response.Ok(c, h.MonitorSvc.GetLocalTrends())
		return
	}
	if workerID == h.MonitorSvc.GetWorkerID() {
		response.Ok(c, h.MonitorSvc.GetLocalTrends())
		return
	}
	if workerID == "all" {
		response.Ok(c, h.MonitorSvc.GetWorkerTrends(workerID))
		return
	}
	allWorkerTrends := h.MonitorSvc.GetWorkerTrends(workerID)
	response.Ok(c, allWorkerTrends[workerID])
}
