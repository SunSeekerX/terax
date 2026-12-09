package base

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"sort"
	"strconv"
	"strings"
	"sync"
	"terax_server/pkg/logger"
	"terax_server/pkg/utils"
	"time"

	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

var monLog = logger.Named("MonitorService")

// MonitorService 系统监控服务
type MonitorService struct {
	workerCleanupAt     time.Time
	workerCleanupCursor string
	DB                  *gorm.DB
	Redis               *redis.Client
	GoMemory            *GoMemoryService
	// 进程启动时间,用于计算 uptime
	startTime time.Time
	workerID  string
	hostname  string
	processID int

	trendMu            sync.RWMutex
	eventLoopHistory   []WorkerEventLoopSample
	memoryHistory      []WorkerMemorySample
	mysqlPoolHistory   []WorkerMysqlPoolSample
	lastCPUUsageMicros int64
	lastCPUTime        time.Time
	schedLatMu         sync.Mutex
	schedLatBuf        [100]int64
	schedLatIdx        int
	schedLatLen        int
	lastNumGC          uint32
	cpuPctMu           sync.Mutex
	cpuPct             float64 // 最近一次采样的进程 CPU 占用%,供 governor 读取
	hostCPUMu          sync.RWMutex
	hostCPU            CpuInfo
	hostCPUAt          time.Time

	// 本地 slots 快照提供者(由 relay WorkerSnapshotService 注入)
	localSlotsProvider func() map[string]interface{}

	// 进程指标短缓存(对齐 NestJS MonProcessMetricsService 的 2s/3s 缓存).
	// CPU 百分比是"与上次采样的增量/时间差",同一请求内采两次会让第二次的时间差趋零,值失真;
	// 且 lastCPUUsageMicros/lastCPUTime 被采样 goroutine 与 HTTP handler 同时读写,须加锁
	metricsMu        sync.Mutex
	cachedSnapshot   *WorkerMetricSnapshot
	cachedSnapshotAt time.Time
	mysqlServerCache map[string]interface{}
	mysqlServerAt    time.Time
	redisStatsCache  map[string]interface{}
	redisStatsAt     time.Time
}

func NewMonitorService(db *gorm.DB, rds *redis.Client) *MonitorService {
	hostname, _ := os.Hostname()
	service := &MonitorService{
		DB: db, Redis: rds, startTime: time.Now(),
		workerID:           fmt.Sprintf("%d_go", os.Getpid()),
		hostname:           hostname,
		processID:          os.Getpid(),
		lastCPUUsageMicros: readProcessCPUUsageMicros(),
		lastCPUTime:        time.Now(),
	}
	service.GoMemory = NewGoMemoryService(db, rds)
	service.registerWorker()
	service.cleanupWorkerRegistry(time.Now())
	if service.workerCleanupCursor == "0" {
		service.workerCleanupAt = time.Now().Add(TTLHeartbeat + 5*time.Second)
	}
	service.recordWorkerSample()
	go service.scheduleLatencyProbe()
	go service.startWorkerSampler()
	go service.subscribeProfileCommands()
	return service
}

type WorkerEventLoopSample struct {
	Timestamp int64 `json:"timestamp"`
	Mean      int   `json:"mean"`
	P50       int   `json:"p50"`
	P99       int   `json:"p99"`
	Max       int   `json:"max"`
}

type WorkerMemorySample struct {
	Timestamp int64  `json:"timestamp"`
	RSS       uint64 `json:"rss"`
	HeapUsed  uint64 `json:"heapUsed"`
	HeapTotal uint64 `json:"heapTotal"`
}

type WorkerMysqlPoolSample struct {
	Timestamp      int64 `json:"timestamp"`
	Total          int   `json:"total"`
	Free           int   `json:"free"`
	Queued         int64 `json:"queued"`
	WaitCount      int64 `json:"waitCount"`
	WaitDurationMs int64 `json:"waitDurationMs"`
}

type WorkerTrendsData struct {
	EventLoop []WorkerEventLoopSample `json:"eventLoop"`
	Memory    []WorkerMemorySample    `json:"memory"`
	MysqlPool []WorkerMysqlPoolSample `json:"mysqlPool"`
}

// ========== Dashboard 聚合 ==========

type DashboardData struct {
	Server ServerInfo  `json:"server"`
	Mysql  MysqlStatus `json:"mysql"`
	Redis  RedisInfo   `json:"redis"`
	// Process 仪表盘 process 段:形状对齐 NestJS SystemProcessMetrics(mon_dashboard_process.service.ts),
	// 由 GetLocalProcessMetrics 构建,不是扁平的 ProcessInfo(后者只服务 AI 诊断报告)
	Process map[string]interface{} `json:"process"`
}

func (s *MonitorService) GetDashboard() DashboardData {
	serverInfo := s.GetServerInfo()
	mysqlStatus := s.getMysqlStatus()
	redisInfo := s.getRedisInfo()
	return DashboardData{
		Server:  serverInfo,
		Mysql:   mysqlStatus,
		Redis:   redisInfo,
		Process: s.GetLocalProcessMetrics(),
	}
}

// ========== Server Info ==========

type CpuInfo struct {
	Brand         string `json:"brand"`
	CpuNum        int    `json:"cpuNum"`
	PhysicalCores int    `json:"physicalCores"`
	Used          string `json:"used"`
	Sys           string `json:"sys"`
	Free          string `json:"free"`
	// Scope 数据视角: container=读到 cgroup v2 限额(容器配额口径) / host=整机口径.
	// 对齐 NestJS mon_server.service getCpu/getMem,前端仪表盘据此显示"容器/整机"徽章
	Scope string `json:"scope"`
}

type MemInfo struct {
	Total string `json:"total"`
	Used  string `json:"used"`
	Free  string `json:"free"`
	Usage string `json:"usage"`
	Scope string `json:"scope"`
}

type SysInfo struct {
	ComputerName string `json:"computerName"`
	OsName       string `json:"osName"`
	ComputerIp   string `json:"computerIp"`
	OsArch       string `json:"osArch"`
}

type DiskInfo struct {
	DirName     string `json:"dirName"`
	SysTypeName string `json:"sysTypeName"`
	TypeName    string `json:"typeName"`
	Total       string `json:"total"`
	Free        string `json:"free"`
	Used        string `json:"used"`
	Usage       string `json:"usage"`
}

type GoRuntimeInfo struct {
	// Title/ExecPath/Argv 对齐 NestJS getNode 的 process.title / process.execPath / process.argv.join(' '):
	// Go 无 process.title,用可执行文件名(NestJS 下 title 缺省也是可执行名 "node");execPath=os.Executable();argv=os.Args 空格拼接
	Title    string    `json:"title"`
	Version  string    `json:"version"`
	Uptime   string    `json:"uptime"`
	ExecPath string    `json:"execPath"`
	Cwd      string    `json:"cwd"`
	Argv     string    `json:"argv"`
	NumGR    int       `json:"numGoroutine"`
	LoadAvg  []float64 `json:"loadAvg"`
}

type ServerInfo struct {
	Cpu      CpuInfo       `json:"cpu"`
	Mem      MemInfo       `json:"mem"`
	Sys      SysInfo       `json:"sys"`
	SysFiles []DiskInfo    `json:"sysFiles"`
	Node     GoRuntimeInfo `json:"node"`
}

func (s *MonitorService) GetServerInfo() ServerInfo {
	disks := s.getDiskInfo()
	if disks == nil {
		disks = []DiskInfo{}
	}
	return ServerInfo{
		Cpu:      s.getCpuInfo(),
		Mem:      s.getMemInfo(),
		Sys:      s.getSysInfo(),
		SysFiles: disks,
		Node:     s.getGoRuntime(),
	}
}

// scopeHost 本端 cpu/mem 口径标签:Go 读 /proc 整机视角,恒 "host".
const scopeHost = "host"

// getCpuInfo 获取 CPU 信息(对齐 NestJS: 含 used/sys/free 使用率)
func (s *MonitorService) getCpuInfo() CpuInfo {
	s.hostCPUMu.RLock()
	cpu := s.hostCPU
	hasSample := !s.hostCPUAt.IsZero()
	s.hostCPUMu.RUnlock()
	if hasSample {
		return cpu
	}
	// 生产启动会在返回前完成首个后台快照;极端未采样时返回中性值,HTTP 读路径绝不阻塞.
	return CpuInfo{
		Brand:         readCpuBrand(),
		CpuNum:        runtime.NumCPU(),
		PhysicalCores: runtime.NumCPU(),
		Used:          "0.00",
		Sys:           "0.00",
		Free:          "100.00",
		Scope:         scopeHost,
	}
}

// refreshHostCPU 在后台采样 host 口径 CPU;HTTP 监控读取只返回快照,避免每次请求阻塞 200ms.
func (s *MonitorService) refreshHostCPU() {
	user, sys, idle := readCpuUsagePercent()
	cpu := CpuInfo{
		Brand:         readCpuBrand(),
		CpuNum:        runtime.NumCPU(),
		PhysicalCores: runtime.NumCPU(),
		Used:          fmt.Sprintf("%.2f", user),
		Sys:           fmt.Sprintf("%.2f", sys),
		Free:          fmt.Sprintf("%.2f", idle),
		Scope:         scopeHost,
	}
	s.hostCPUMu.Lock()
	s.hostCPU = cpu
	s.hostCPUAt = time.Now()
	s.hostCPUMu.Unlock()
}

// getMemInfo 获取内存信息(系统级)
func (s *MonitorService) getMemInfo() MemInfo {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)

	// 从 /proc/meminfo 读取系统内存
	total, free, available := readProcMeminfo()
	used := total - available
	var usage float64
	if total > 0 {
		usage = float64(used) / float64(total) * 100
	}

	toGB := func(bytes uint64) string {
		return fmt.Sprintf("%.2f", float64(bytes)/(1024*1024*1024))
	}

	return MemInfo{
		Total: toGB(total),
		Used:  toGB(used),
		Free:  toGB(free),
		Usage: fmt.Sprintf("%.2f", usage),
		Scope: scopeHost,
	}
}

// getSysInfo 获取系统信息
func (s *MonitorService) getSysInfo() SysInfo {
	hostname, _ := os.Hostname()
	ip := LocalIP()
	return SysInfo{
		ComputerName: hostname,
		OsName:       runtime.GOOS,
		ComputerIp:   ip,
		OsArch:       runtime.GOARCH,
	}
}

// getDiskInfo 获取磁盘信息(平台特定实现在 monitor_service_*.go)

// getGoRuntime 获取 Go 运行时信息
func (s *MonitorService) getGoRuntime() GoRuntimeInfo {
	uptimeSecs := time.Since(s.startTime).Seconds()
	days := int(uptimeSecs) / 86400
	hours := (int(uptimeSecs) % 86400) / 3600
	minutes := (int(uptimeSecs) % 3600) / 60

	cwd, _ := os.Getwd()
	loadAvg := readLoadAvg()
	execPath, _ := os.Executable()

	return GoRuntimeInfo{
		Title:    filepath.Base(execPath),
		Version:  runtime.Version(),
		Uptime:   fmt.Sprintf("%d天%d小时%d分钟", days, hours, minutes),
		ExecPath: execPath,
		Cwd:      cwd,
		Argv:     strings.Join(os.Args, " "),
		NumGR:    runtime.NumGoroutine(),
		LoadAvg:  loadAvg,
	}
}

// ========== MySQL Status ==========

type MysqlStatus struct {
	Version        string `json:"version"`
	Uptime         string `json:"uptime"`
	UptimeSeconds  int    `json:"uptimeSeconds"`
	Connections    int    `json:"connections"`
	MaxConnections int    `json:"maxConnections"`
	ThreadsRunning int    `json:"threadsRunning"`
	Queries        int    `json:"queries"`
	SlowQueries    int    `json:"slowQueries"`
	TableCount     int    `json:"tableCount"`
}

func (s *MonitorService) getMysqlStatus() MysqlStatus {
	ctx := context.Background()
	_ = ctx

	result := MysqlStatus{}

	// 版本
	var versionRow struct{ Version string }
	if err := s.DB.Raw("SELECT VERSION() as version").Scan(&versionRow).Error; err != nil {
		monLog.Warnw("获取 MySQL 版本失败", "error", err)
	} else {
		result.Version = versionRow.Version
	}

	// 批量查询状态变量
	type StatusRow struct {
		VariableName string `gorm:"column:Variable_name"`
		Value        string `gorm:"column:Value"`
	}
	var statusRows []StatusRow
	if err := s.DB.Raw("SHOW GLOBAL STATUS WHERE Variable_name IN ('Uptime','Threads_connected','Threads_running','Questions','Slow_queries')").Scan(&statusRows).Error; err != nil {
		monLog.Warnw("获取 MySQL 状态变量失败", "error", err)
	} else {
		for _, row := range statusRows {
			val, _ := strconv.Atoi(row.Value)
			switch row.VariableName {
			case "Uptime":
				result.UptimeSeconds = val
				d := val / 86400
				h := (val % 86400) / 3600
				m := (val % 3600) / 60
				result.Uptime = fmt.Sprintf("%d天%d小时%d分钟", d, h, m)
			case "Threads_connected":
				result.Connections = val
			case "Threads_running":
				result.ThreadsRunning = val
			case "Questions":
				result.Queries = val
			case "Slow_queries":
				result.SlowQueries = val
			}
		}
	}

	// 最大连接数
	var maxConnRow StatusRow
	if err := s.DB.Raw("SHOW VARIABLES LIKE 'max_connections'").Scan(&maxConnRow).Error; err != nil {
		monLog.Warnw("获取 MySQL 最大连接数失败", "error", err)
	} else {
		result.MaxConnections, _ = strconv.Atoi(maxConnRow.Value)
	}

	// 表数量
	var tableCount int
	if err := s.DB.Raw("SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = DATABASE()").Scan(&tableCount).Error; err != nil {
		monLog.Warnw("获取 MySQL 表数量失败", "error", err)
	} else {
		result.TableCount = tableCount
	}

	return result
}

// ========== Redis Info ==========

type RedisCommandStat struct {
	Name  string `json:"name"`
	Value int    `json:"value"`
}

type RedisInfoDetail struct {
	RedisVersion            string `json:"redis_version"`
	RedisMode               string `json:"redis_mode"`
	TcpPort                 string `json:"tcp_port"`
	ConnectedClients        string `json:"connected_clients"`
	UptimeInDays            string `json:"uptime_in_days"`
	UsedMemoryHuman         string `json:"used_memory_human"`
	UsedCpuUserChildren     string `json:"used_cpu_user_children"`
	MaxmemoryHuman          string `json:"maxmemory_human"`
	AofEnabled              string `json:"aof_enabled"`
	RdbLastBgsaveStatus     string `json:"rdb_last_bgsave_status"`
	InstantaneousInputKbps  string `json:"instantaneous_input_kbps"`
	InstantaneousOutputKbps string `json:"instantaneous_output_kbps"`
}

type RedisInfo struct {
	DbSize       int64              `json:"dbSize"`
	CommandStats []RedisCommandStat `json:"commandStats"`
	Info         RedisInfoDetail    `json:"info"`
}

func (s *MonitorService) getRedisInfo() RedisInfo {
	ctx := context.Background()
	result := RedisInfo{}

	// DBSIZE
	dbSize, err := s.Redis.DBSize(ctx).Result()
	if err != nil {
		monLog.Warnw("获取 Redis DBSIZE 失败", "error", err)
	}
	result.DbSize = dbSize

	// INFO
	infoStr, err := s.Redis.Info(ctx).Result()
	if err != nil {
		monLog.Warnw("获取 Redis INFO 失败", "error", err)
		return result
	}

	infoMap := parseRedisInfo(infoStr)

	hits := 0
	if infoMap["keyspace_hits"] != "" {
		parsedHits, err := strconv.Atoi(infoMap["keyspace_hits"])
		if err != nil {
			monLog.Warnw("解析 Redis keyspace_hits 失败", "error", err)
			return result
		}
		hits = parsedHits
	}
	misses := 0
	if infoMap["keyspace_misses"] != "" {
		parsedMisses, err := strconv.Atoi(infoMap["keyspace_misses"])
		if err != nil {
			monLog.Warnw("解析 Redis keyspace_misses 失败", "error", err)
			return result
		}
		misses = parsedMisses
	}
	result.CommandStats = []RedisCommandStat{
		{Name: "命中成功", Value: hits},
		{Name: "命中失败", Value: misses},
	}

	maxMem := infoMap["maxmemory_human"]
	if maxMem == "" {
		maxMem = "0B"
	}

	result.Info = RedisInfoDetail{
		RedisVersion:            infoMap["redis_version"],
		RedisMode:               infoMap["redis_mode"],
		TcpPort:                 infoMap["tcp_port"],
		ConnectedClients:        infoMap["connected_clients"],
		UptimeInDays:            infoMap["uptime_in_days"],
		UsedMemoryHuman:         infoMap["used_memory_human"],
		UsedCpuUserChildren:     infoMap["used_cpu_user_children"],
		MaxmemoryHuman:          maxMem,
		AofEnabled:              infoMap["aof_enabled"],
		RdbLastBgsaveStatus:     infoMap["rdb_last_bgsave_status"],
		InstantaneousInputKbps:  infoMap["instantaneous_input_kbps"],
		InstantaneousOutputKbps: infoMap["instantaneous_output_kbps"],
	}

	return result
}

func (s *MonitorService) GetRedisInfoPayload() map[string]interface{} {
	info := s.getRedisInfo()
	return map[string]interface{}{
		"dbSize":       info.DbSize,
		"commandStats": info.CommandStats,
		"info":         info.Info,
	}
}

// ========== Process Info ==========

type ProcessInfo struct {
	MemoryRSS    uint64 `json:"memoryRss"`
	HeapUsed     uint64 `json:"heapUsed"`
	HeapTotal    uint64 `json:"heapTotal"`
	HeapSys      uint64 `json:"heapSys"`
	NumGoroutine int    `json:"numGoroutine"`
	NumGC        uint32 `json:"numGC"`
	GCPauseTotal uint64 `json:"gcPauseTotal"`
	Uptime       int    `json:"uptime"`
	// Handles 对齐 NestJS dashboard process.handles(process._getActiveHandles() 长度).
	// Go 无 libuv handle,用 goroutine 数近似--与 worker 快照的 handles 同口径,值同 numGoroutine
	Handles int `json:"handles"`
}

func (s *MonitorService) getProcessInfo() ProcessInfo {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)

	return ProcessInfo{
		MemoryRSS:    readProcessRSSBytes(),
		HeapUsed:     m.HeapAlloc,
		HeapTotal:    m.HeapSys,
		HeapSys:      m.HeapSys,
		NumGoroutine: runtime.NumGoroutine(),
		NumGC:        m.NumGC,
		GCPauseTotal: m.PauseTotalNs,
		Uptime:       int(time.Since(s.startTime).Seconds()),
		Handles:      runtime.NumGoroutine(),
	}
}

// GetLocalProcessMetrics 仪表盘与 Relay WS 共用完整进程快照,不另建 CPU/数据库采样口径.
func (s *MonitorService) GetLocalProcessMetrics() map[string]interface{} {
	return s.buildProcessSnapshotPayload(s.getWorkerMetricSnapshot())
}

// getMysqlServerStats MySQL 服务端全局状态.
// 变量清单与派生率值逐字对齐 NestJS MonProcessMetricsService.getMysqlServerStats(含 bufferPoolHitRate/
// tmpDiskTableRate 两个百分比,前端 dashboard.vue mysqlItems 直接读它们判色)
func (s *MonitorService) getMysqlServerStats() map[string]interface{} {
	// 3s 缓存对齐 NestJS mysqlServerCache,避免仪表盘重复查询服务端状态.
	s.metricsMu.Lock()
	if s.mysqlServerCache != nil && time.Since(s.mysqlServerAt) < 3*time.Second {
		cached := s.mysqlServerCache
		s.metricsMu.Unlock()
		return cached
	}
	s.metricsMu.Unlock()

	result := s.sampleMysqlServerStats()
	s.metricsMu.Lock()
	s.mysqlServerCache = result
	s.mysqlServerAt = time.Now()
	s.metricsMu.Unlock()
	return result
}

func (s *MonitorService) sampleMysqlServerStats() map[string]interface{} {
	result := map[string]interface{}{
		"threadsConnected": 0, "threadsRunning": 0, "slowQueries": 0, "questions": 0,
		"abortedConnects": 0, "abortedClients": 0, "innodbRowLockWaits": 0, "innodbRowLockTimeAvg": 0,
		"bufferPoolHitRate": float64(0), "tmpDiskTableRate": float64(0),
	}
	type statusRow struct {
		VariableName string `gorm:"column:Variable_name"`
		Value        string `gorm:"column:Value"`
	}
	var rows []statusRow
	if err := s.DB.Raw("SHOW GLOBAL STATUS WHERE `Variable_name` IN ('Threads_connected','Threads_running','Slow_queries','Questions','Aborted_connects','Aborted_clients','Innodb_row_lock_current_waits','Innodb_row_lock_time_avg','Innodb_buffer_pool_read_requests','Innodb_buffer_pool_reads','Created_tmp_disk_tables','Created_tmp_tables')").Scan(&rows).Error; err != nil {
		monLog.Warnw("获取 MySQL 服务端状态失败", "error", err)
		return result
	}
	values := make(map[string]int64, len(rows))
	for _, row := range rows {
		parsed, _ := strconv.ParseInt(row.Value, 10, 64)
		values[row.VariableName] = parsed
	}
	result["threadsConnected"] = values["Threads_connected"]
	result["threadsRunning"] = values["Threads_running"]
	result["slowQueries"] = values["Slow_queries"]
	result["questions"] = values["Questions"]
	result["abortedConnects"] = values["Aborted_connects"]
	result["abortedClients"] = values["Aborted_clients"]
	result["innodbRowLockWaits"] = values["Innodb_row_lock_current_waits"]
	result["innodbRowLockTimeAvg"] = values["Innodb_row_lock_time_avg"]
	if reqs := values["Innodb_buffer_pool_read_requests"]; reqs > 0 {
		result["bufferPoolHitRate"] = mathRound(float64(reqs-values["Innodb_buffer_pool_reads"])/float64(reqs)*100, 2)
	}
	if all := values["Created_tmp_tables"]; all > 0 {
		result["tmpDiskTableRate"] = mathRound(float64(values["Created_tmp_disk_tables"])/float64(all)*100, 2)
	}
	return result
}

// getRedisRuntimeStats Redis 运行态(INFO 派生).字段集对齐 NestJS getRedisStats,
// 前端 dashboard.vue redisItems 读 fragmentationRatio/keyspaceHits 等
func (s *MonitorService) getRedisRuntimeStats() map[string]interface{} {
	// 3s 缓存对齐 NestJS redisCache
	s.metricsMu.Lock()
	if s.redisStatsCache != nil && time.Since(s.redisStatsAt) < 3*time.Second {
		cached := s.redisStatsCache
		s.metricsMu.Unlock()
		return cached
	}
	s.metricsMu.Unlock()

	result := s.sampleRedisRuntimeStats()
	s.metricsMu.Lock()
	s.redisStatsCache = result
	s.redisStatsAt = time.Now()
	s.metricsMu.Unlock()
	return result
}

func (s *MonitorService) sampleRedisRuntimeStats() map[string]interface{} {
	result := map[string]interface{}{
		"connectedClients": 0, "usedMemory": int64(0), "usedMemoryPeak": int64(0), "opsPerSec": 0,
		"blockedClients": 0, "rejectedConnections": 0, "keyspaceHits": int64(0), "keyspaceMisses": int64(0),
		"fragmentationRatio": float64(0),
	}
	info, err := s.Redis.Info(context.Background()).Result()
	if err != nil {
		monLog.Warnw("获取 Redis 运行态失败", "error", err)
		return result
	}
	infoMap := parseRedisInfo(info)
	parseInt := func(key string) int64 {
		parsed, _ := strconv.ParseInt(infoMap[key], 10, 64)
		return parsed
	}
	parseFloat := func(key string) float64 {
		parsed, _ := strconv.ParseFloat(infoMap[key], 64)
		return parsed
	}
	result["connectedClients"] = parseInt("connected_clients")
	result["usedMemory"] = parseInt("used_memory")
	result["usedMemoryPeak"] = parseInt("used_memory_peak")
	result["opsPerSec"] = parseInt("instantaneous_ops_per_sec")
	result["blockedClients"] = parseInt("blocked_clients")
	result["rejectedConnections"] = parseInt("rejected_connections")
	result["keyspaceHits"] = parseInt("keyspace_hits")
	result["keyspaceMisses"] = parseInt("keyspace_misses")
	result["fragmentationRatio"] = parseFloat("mem_fragmentation_ratio")
	return result
}

// ========== 资源监控 ==========

// ResourceTableSize 表大小快照行;NestJS 直接返回 MonTableSizeSnapshot 实体(含主键 id),故 id 必须一并带上
type ResourceTableSize struct {
	ID          int        `json:"id" gorm:"column:id"`
	SnapshotAt  *time.Time `json:"snapshotAt,omitempty" gorm:"column:snapshotAt"`
	TableName   string     `json:"tableName" gorm:"column:tableName"`
	TableRows   string     `json:"tableRows" gorm:"column:tableRows"`
	DataSizeMb  string     `json:"dataSizeMb" gorm:"column:dataSizeMb"`
	IndexSizeMb string     `json:"indexSizeMb" gorm:"column:indexSizeMb"`
}

// resourceTableSizeColumns 表体积快照投影, 别名对应 ResourceTableSize 的 gorm column
const resourceTableSizeColumns = "id, snapshot_at AS snapshotAt, table_name AS tableName, table_rows AS tableRows, data_size_mb AS dataSizeMb, index_size_mb AS indexSizeMb"

func (s *MonitorService) GetLatestTableSizes() []map[string]interface{} {
	var snapshotAt *time.Time
	if err := s.DB.Table("sys_table_size_snapshot").Select("MAX(snapshot_at) AS snapshotAt").Scan(&snapshotAt).Error; err == nil && snapshotAt != nil {
		var snapshots []ResourceTableSize
		if err := s.DB.Table("sys_table_size_snapshot").Select(resourceTableSizeColumns).
			Where("snapshot_at = ?", *snapshotAt).
			Order("CAST(data_size_mb AS DECIMAL(12,2)) DESC, table_name ASC").
			Scan(&snapshots).Error; err == nil && len(snapshots) > 0 {
			result := make([]map[string]interface{}, 0, len(snapshots))
			for _, row := range snapshots {
				result = append(result, map[string]interface{}{
					"id":          row.ID,
					"snapshotAt":  row.SnapshotAt,
					"tableName":   row.TableName,
					"tableRows":   row.TableRows,
					"dataSizeMb":  row.DataSizeMb,
					"indexSizeMb": row.IndexSizeMb,
				})
			}
			return result
		}
	} else if err != nil {
		logger.L.Errorf("[Monitor] 查询最新表大小快照时间失败: %v", err)
	}

	var tables []TableInfo
	if err := s.DB.Raw(`
		SELECT
			TABLE_NAME as tableName,
			AUTO_INCREMENT as autoIncrement,
			UPDATE_TIME as updateTime,
			DATA_LENGTH as dataLength,
			INDEX_LENGTH as indexLength,
			ENGINE as engine,
			TABLE_ROWS as tableRows,
			TABLE_COMMENT as tableComment,
			CREATE_TIME as createTime
		FROM information_schema.TABLES
		WHERE TABLE_SCHEMA = DATABASE()
		ORDER BY DATA_LENGTH DESC, TABLE_NAME ASC
	`).Scan(&tables).Error; err != nil {
		return []map[string]interface{}{}
	}

	result := make([]map[string]interface{}, 0, len(tables))
	for _, table := range tables {
		dataLen, _ := strconv.ParseFloat(table.DataLength, 64)
		indexLen, _ := strconv.ParseFloat(table.IndexLength, 64)
		result = append(result, map[string]interface{}{
			"tableName":   table.TableName,
			"tableRows":   table.TableRows,
			"dataSizeMb":  fmt.Sprintf("%.2f", dataLen/(1024*1024)),
			"indexSizeMb": fmt.Sprintf("%.2f", indexLen/(1024*1024)),
		})
	}
	return result
}

func (s *MonitorService) GetTableSizeTrend(tableName string, days int) []ResourceTableSize {
	if days < 1 {
		days = 7
	}
	cutoff := time.Now().Add(-time.Duration(days) * 24 * time.Hour)
	snapshots := make([]ResourceTableSize, 0)
	if err := s.DB.Table("sys_table_size_snapshot").Select(resourceTableSizeColumns).
		Where("table_name = ? AND snapshot_at > ?", tableName, cutoff).
		Order("snapshot_at ASC").
		Scan(&snapshots).Error; err != nil {
		logger.L.Errorf("[Monitor] 查询表大小趋势失败 table=%s err=%v", tableName, err)
		return []ResourceTableSize{}
	}
	return snapshots
}

type RedisTopKey struct {
	Key   string `json:"key"`
	Bytes int64  `json:"bytes"`
	Type  string `json:"type"`
	TTL   int64  `json:"ttl"`
}

type RedisPrefixStat struct {
	Prefix     string `json:"prefix"`
	Count      int    `json:"count"`
	TotalBytes int64  `json:"totalBytes"`
}

type RedisMemorySnapshot struct {
	SnapshotAt      string            `json:"snapshotAt"`
	TotalKeys       int64             `json:"totalKeys"`
	UsedMemory      int64             `json:"usedMemory"`
	UsedMemoryHuman string            `json:"usedMemoryHuman"`
	SampledKeys     int               `json:"sampledKeys"`
	TopKeys         []RedisTopKey     `json:"topKeys"`
	PrefixStats     []RedisPrefixStat `json:"prefixStats"`
}

// 与 NestJS 同步:成功写入快照后才记录轮次;空轮次为手动采集,不影响自动轮次.
const persistRedisMemorySnapshotLua = `
if ARGV[1] ~= '' then
  local previous = redis.call('GET', KEYS[2])
  if previous and tonumber(previous) >= tonumber(ARGV[1]) then return 0 end
end
redis.call('LPUSH', KEYS[1], ARGV[2])
redis.call('LTRIM', KEYS[1], 0, tonumber(ARGV[3]) - 1)
if ARGV[1] ~= '' then redis.call('SET', KEYS[2], ARGV[1], 'EX', ARGV[4]) end
return 1
`

// 找到本次回调对应的最近一次业务时区 xx:30,保留 DST 重复小时的不同 UTC 时刻.
func redisMemorySnapshotRound(at time.Time) string {
	if at.IsZero() {
		return ""
	}
	local := at.In(utils.BizLoc)
	elapsed := time.Duration((local.Minute()+30)%60)*time.Minute + time.Duration(local.Second())*time.Second + time.Duration(local.Nanosecond())
	return strconv.FormatInt(at.Add(-elapsed).UnixMilli(), 10)
}

func (s *MonitorService) sampleRedisMemorySnapshot(round string) (*RedisMemorySnapshot, error) {
	ctx := context.Background()
	if round != "" {
		previous, err := s.Redis.Get(ctx, SysMemSnapshotRound).Result()
		if err != nil && err != redis.Nil {
			return nil, err
		}
		if err == nil {
			previousAt, parseErr := strconv.ParseInt(previous, 10, 64)
			if parseErr != nil {
				return nil, fmt.Errorf("parse Redis memory snapshot round: %w", parseErr)
			}
			roundAt, _ := strconv.ParseInt(round, 10, 64)
			if previousAt >= roundAt {
				return nil, nil
			}
		}
	}
	info, err := s.Redis.Info(ctx, "memory").Result()
	if err != nil {
		return nil, err
	}
	dbSize, err := s.Redis.DBSize(ctx).Result()
	if err != nil {
		return nil, err
	}

	infoMap := parseRedisInfo(info)
	usedMemory := int64(0)
	if infoMap["used_memory"] != "" {
		parsedUsedMemory, err := strconv.ParseInt(infoMap["used_memory"], 10, 64)
		if err != nil {
			return nil, err
		}
		usedMemory = parsedUsedMemory
	}
	usedMemoryHuman := infoMap["used_memory_human"]
	if usedMemoryHuman == "" {
		usedMemoryHuman = "0B"
	}

	const sampleSize = 200
	const topN = 30

	var keySizes []RedisTopKey
	prefixTotals := map[string]*RedisPrefixStat{}
	var cursor uint64
	for len(keySizes) < sampleSize {
		keys, next, err := s.Redis.Scan(ctx, cursor, "*", 100).Result()
		if err != nil {
			return nil, err
		}
		cursor = next
		if len(keys) == 0 && cursor == 0 {
			break
		}
		remaining := sampleSize - len(keySizes)
		if len(keys) > remaining {
			keys = keys[:remaining]
		}
		pipe := s.Redis.Pipeline()
		for _, key := range keys {
			pipe.MemoryUsage(ctx, key)
			pipe.Type(ctx, key)
			pipe.TTL(ctx, key)
		}
		results, err := pipe.Exec(ctx)
		if err != nil && err != redis.Nil {
			return nil, err
		}
		for index, key := range keys {
			bytes, err := results[index*3].(*redis.IntCmd).Result()
			if err != nil && err != redis.Nil {
				logger.L.Errorf("[Monitor] redis memory usage failed key=%s err=%v", key, err)
			}
			keyType, err := results[index*3+1].(*redis.StatusCmd).Result()
			if err != nil && err != redis.Nil {
				logger.L.Errorf("[Monitor] redis type failed key=%s err=%v", key, err)
			}
			ttl, err := results[index*3+2].(*redis.DurationCmd).Result()
			if err != nil && err != redis.Nil {
				logger.L.Errorf("[Monitor] redis ttl failed key=%s err=%v", key, err)
			}
			ttlSeconds := int64(ttl / time.Second)
			if ttl < 0 {
				ttlSeconds = int64(ttl)
			}
			entry := RedisTopKey{Key: key, Bytes: bytes, Type: keyType, TTL: ttlSeconds}
			keySizes = append(keySizes, entry)

			parts := strings.Split(key, ":")
			prefix := parts[0]
			if len(parts) >= 2 {
				prefix = parts[0] + ":" + parts[1]
			}
			stat := prefixTotals[prefix]
			if stat == nil {
				stat = &RedisPrefixStat{Prefix: prefix}
				prefixTotals[prefix] = stat
			}
			stat.Count++
			stat.TotalBytes += bytes
		}
		if cursor == 0 {
			break
		}
	}

	sort.Slice(keySizes, func(i, j int) bool { return keySizes[i].Bytes > keySizes[j].Bytes })
	sampledKeys := len(keySizes)
	if len(keySizes) > topN {
		keySizes = keySizes[:topN]
	}

	prefixStats := make([]RedisPrefixStat, 0, len(prefixTotals))
	for _, stat := range prefixTotals {
		prefixStats = append(prefixStats, *stat)
	}
	sort.Slice(prefixStats, func(i, j int) bool { return prefixStats[i].TotalBytes > prefixStats[j].TotalBytes })
	if len(prefixStats) > topN {
		prefixStats = prefixStats[:topN]
	}

	snapshot := &RedisMemorySnapshot{
		SnapshotAt:      time.Now().UTC().Format(time.RFC3339),
		TotalKeys:       dbSize,
		UsedMemory:      usedMemory,
		UsedMemoryHuman: usedMemoryHuman,
		SampledKeys:     sampledKeys,
		TopKeys:         keySizes,
		PrefixStats:     prefixStats,
	}

	raw, err := json.Marshal(snapshot)
	if err != nil {
		return nil, fmt.Errorf("marshal Redis memory snapshot: %w", err)
	}
	if err := s.Redis.Eval(ctx, persistRedisMemorySnapshotLua, []string{SysMemSnapshot, SysMemSnapshotRound}, round, raw, SysRedisKeyLimitsMemSnapshotMax, int64(TTLMemorySnapshotRound/time.Second)).Err(); err != nil {
		return nil, fmt.Errorf("persist Redis memory snapshot: %w", err)
	}
	return snapshot, nil
}

func (s *MonitorService) GetLatestRedisMemory() *RedisMemorySnapshot {
	ctx := context.Background()
	if raw, err := s.Redis.LIndex(ctx, SysMemSnapshot, 0).Result(); err == nil && raw != "" {
		var snapshot RedisMemorySnapshot
		if err := json.Unmarshal([]byte(raw), &snapshot); err != nil {
			monLog.Warnw("解析 Redis 内存快照失败", "error", err)
		} else {
			return &snapshot
		}
	} else if err != nil && err != redis.Nil {
		monLog.Warnw("读取 Redis 内存快照失败", "error", err)
	}
	return nil
}

func (s *MonitorService) CollectRedisMemorySnapshot(scheduledAt time.Time) error {
	_, err := s.sampleRedisMemorySnapshot(redisMemorySnapshotRound(scheduledAt))
	return err
}

// RedisMemorySummary 内存历史汇总行;独立类型避免序列化出 null 的 topKeys/prefixStats.
type RedisMemorySummary struct {
	SnapshotAt      string `json:"snapshotAt"`
	TotalKeys       int64  `json:"totalKeys"`
	UsedMemory      int64  `json:"usedMemory"`
	UsedMemoryHuman string `json:"usedMemoryHuman"`
	SampledKeys     int    `json:"sampledKeys"`
}

func (s *MonitorService) GetRedisMemoryHistory(limit int64) []RedisMemorySummary {
	if limit < 1 {
		limit = 24
	}
	ctx := context.Background()
	result := make([]RedisMemorySummary, 0)
	items, err := s.Redis.LRange(ctx, SysMemSnapshot, 0, limit-1).Result()
	if err != nil {
		if err != redis.Nil {
			monLog.Warnw("读取 Redis 内存历史失败", "error", err)
		}
		return result
	}
	for _, item := range items {
		var snapshot RedisMemorySnapshot
		if err := json.Unmarshal([]byte(item), &snapshot); err != nil {
			monLog.Warnw("解析 Redis 内存历史项失败", "error", err)
			continue
		}
		result = append(result, RedisMemorySummary{
			SnapshotAt:      snapshot.SnapshotAt,
			TotalKeys:       snapshot.TotalKeys,
			UsedMemory:      snapshot.UsedMemory,
			UsedMemoryHuman: snapshot.UsedMemoryHuman,
			SampledKeys:     snapshot.SampledKeys,
		})
	}
	return result
}

// ========== Worker 监控 ==========

// registerWorker 注册当前 worker 到 Redis
func (s *MonitorService) registerWorker() {
	ctx := context.Background()
	info := map[string]interface{}{
		"lang":          "go",
		"pid":           s.processID,
		"hostname":      s.hostname,
		"startedAt":     s.startTime.UTC().Format(time.RFC3339),
		"lastHeartbeat": time.Now().UTC().Format(time.RFC3339),
	}
	infoJSON, err := json.Marshal(info)
	if err != nil {
		monLog.Warnw("Worker 注册序列化失败", "workerID", s.workerID, "error", err)
		return
	}
	if _, err := s.Redis.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
		pipe.HSet(ctx, Workers, s.workerID, string(infoJSON))
		pipe.Set(ctx, WorkerHeartbeat(s.workerID), "1", TTLHeartbeat)
		return nil
	}); err != nil {
		monLog.Warnw("Worker 注册失败", "workerID", s.workerID, "error", err)
	}
	monLog.Infow("Worker 注册完成", "workerID", s.workerID)
}

// refreshHeartbeat 刷新心跳
func (s *MonitorService) refreshHeartbeat() {
	ctx := context.Background()
	if err := s.Redis.Set(ctx, WorkerHeartbeat(s.workerID), "1", TTLHeartbeat).Err(); err != nil {
		monLog.Warnw("刷新 worker heartbeat 失败", "workerID", s.workerID, "error", err)
	}
	// 更新 lastHeartbeat
	info := map[string]interface{}{
		"lang":          "go",
		"pid":           s.processID,
		"hostname":      s.hostname,
		"startedAt":     s.startTime.UTC().Format(time.RFC3339),
		"lastHeartbeat": time.Now().UTC().Format(time.RFC3339),
	}
	infoJSON, err := json.Marshal(info)
	if err != nil {
		monLog.Warnw("刷新 worker 信息序列化失败", "workerID", s.workerID, "error", err)
		return
	}
	if err := s.Redis.HSet(ctx, Workers, s.workerID, string(infoJSON)).Err(); err != nil {
		monLog.Warnw("刷新 worker 信息失败", "workerID", s.workerID, "error", err)
	}
}

// DeregisterWorker 注销当前 worker(shutdown 时调用)
func (s *MonitorService) DeregisterWorker() {
	ctx := context.Background()
	// 保留登记直到活跃请求与 SSE 残值已原子回收.
	if err := s.Redis.Del(ctx, WorkerHeartbeat(s.workerID)).Err(); err != nil {
		monLog.Warnw("Worker 注销删 heartbeat 失败", "workerID", s.workerID, "error", err)
	}
	if err := s.Redis.Del(ctx, WorkerSnapshot(s.workerID, "trends")).Err(); err != nil {
		monLog.Warnw("Worker 注销删 trends 失败", "workerID", s.workerID, "error", err)
	}
	if err := s.Redis.Del(ctx, WorkerSnapshot(s.workerID, "process")).Err(); err != nil {
		monLog.Warnw("Worker 注销删 process 失败", "workerID", s.workerID, "error", err)
	}
	if err := s.Redis.Del(ctx, WorkerSnapshot(s.workerID, "slots")).Err(); err != nil {
		monLog.Warnw("Worker 注销删 slots 失败", "workerID", s.workerID, "error", err)
	}
	monLog.Infow("Worker 注销完成", "workerID", s.workerID)
}

type WorkerInfoEntry struct {
	ID            string `json:"id"`
	Lang          string `json:"lang"`
	PID           int    `json:"pid"`
	Hostname      string `json:"hostname"`
	StartedAt     string `json:"startedAt"`
	LastHeartbeat string `json:"lastHeartbeat"`
	IsOnline      bool   `json:"isOnline"`
}

// GetAllWorkers 获取所有在线 worker(从 Redis 读取,跨进程/跨语言)
func (s *MonitorService) GetAllWorkers() []WorkerInfoEntry {
	ctx := context.Background()
	all, err := s.Redis.HGetAll(ctx, Workers).Result()
	if err != nil {
		monLog.Warnw("获取 workers 失败", "error", err)
		return []WorkerInfoEntry{}
	}

	result := make([]WorkerInfoEntry, 0, len(all))
	for workerID, infoJSON := range all {
		exists, err := s.Redis.Exists(ctx, WorkerHeartbeat(workerID)).Result()
		if err != nil {
			monLog.Warnw("读取 worker 心跳失败", "workerId", workerID, "error", err)
			continue
		}
		if exists == 0 {
			// 读接口不提前删登记,残值回收负责清理;快照由原 TTL 到期.
			continue
		}

		var info map[string]interface{}
		if err := json.Unmarshal([]byte(infoJSON), &info); err != nil {
			monLog.Warnw("解析 worker 信息失败", "workerId", workerID, "error", err)
			continue
		}

		pid := 0
		if pidVal, ok := info["pid"].(float64); ok {
			pid = int(pidVal)
		}

		result = append(result, WorkerInfoEntry{
			ID:            workerID,
			Lang:          fmt.Sprintf("%v", info["lang"]),
			PID:           pid,
			Hostname:      fmt.Sprintf("%v", info["hostname"]),
			StartedAt:     fmt.Sprintf("%v", info["startedAt"]),
			LastHeartbeat: fmt.Sprintf("%v", info["lastHeartbeat"]),
			IsOnline:      true,
		})
	}
	return result
}

// GetOnlineWorkerIDs 返回所有在线 worker 的 ID 列表
func (s *MonitorService) GetOnlineWorkerIDs() []string {
	workers := s.GetAllWorkers()
	ids := make([]string, 0, len(workers))
	for _, w := range workers {
		ids = append(ids, w.ID)
	}
	return ids
}

// GetWorkerID 返回当前 worker ID
func (s *MonitorService) GetWorkerID() string { return s.workerID }

func (s *MonitorService) GetAllWorkersPayload() []map[string]interface{} {
	workers := s.GetAllWorkers()
	result := make([]map[string]interface{}, 0, len(workers))
	for _, worker := range workers {
		result = append(result, map[string]interface{}{
			"id":        worker.ID,
			"lang":      worker.Lang,
			"pid":       worker.PID,
			"hostname":  worker.Hostname,
			"startedAt": worker.StartedAt,
		})
	}
	return result
}

func (s *MonitorService) startWorkerSampler() {
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	for range ticker.C {
		s.refreshHeartbeat()
		s.cleanupWorkerRegistry(time.Now())
		s.recordWorkerSample()
	}
}

func (s *MonitorService) scheduleLatencyProbe() {
	var warnThrottleAt time.Time
	for {
		start := time.Now()
		runtime.Gosched()
		latency := time.Since(start).Microseconds()
		s.schedLatMu.Lock()
		s.schedLatBuf[s.schedLatIdx%len(s.schedLatBuf)] = latency
		s.schedLatIdx++
		if s.schedLatLen < len(s.schedLatBuf) {
			s.schedLatLen++
		}
		s.schedLatMu.Unlock()
		// 调度延迟 > 5ms 打 warn(节流 10s)
		if latency > 5000 && time.Since(warnThrottleAt) > 10*time.Second {
			warnThrottleAt = time.Now()
			monLog.Warnf("[PerfTracer:SchedLatency] latency=%dus (%.1fms)", latency, float64(latency)/1000.0)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// getSchedLatencyPercentiles 返回 goroutine 调度延迟分位(毫秒).
// p95 是本进程 process 快照已有字段(见 relay gateway buildProcessMetrics),此处补齐后两个 Go 写点口径一致
func (s *MonitorService) getSchedLatencyPercentiles() (mean, p50, p95, p99, max int) {
	s.schedLatMu.Lock()
	n := s.schedLatLen
	buf := make([]int64, n)
	if n == len(s.schedLatBuf) {
		for i := 0; i < n; i++ {
			buf[i] = s.schedLatBuf[(s.schedLatIdx+i)%n]
		}
	} else {
		copy(buf, s.schedLatBuf[:n])
	}
	s.schedLatMu.Unlock()
	if n == 0 {
		return 0, 0, 0, 0, 0
	}
	sort.Slice(buf, func(i, j int) bool { return buf[i] < buf[j] })
	sum := int64(0)
	for _, value := range buf {
		sum += value
	}
	mean = int(float64(sum)/float64(n)/1000.0 + 0.5)
	p50 = int(float64(buf[int(float64(n-1)*0.50)])/1000.0 + 0.5)
	p95 = int(float64(buf[int(float64(n-1)*0.95)])/1000.0 + 0.5)
	p99 = int(float64(buf[int(float64(n-1)*0.99)])/1000.0 + 0.5)
	max = int(float64(buf[n-1])/1000.0 + 0.5)
	return
}

// EventLoopP99Ms 返回最近调度延迟 P99(毫秒),实现 governor 的 SystemMetricsProvider
// Go 无事件循环,用 goroutine 调度延迟 P99 等价
func (s *MonitorService) EventLoopP99Ms() float64 {
	_, _, _, p99, _ := s.getSchedLatencyPercentiles()
	return float64(p99)
}

// ProcessCPUPercent 返回最近一次采样(10s worker sampler)的进程 CPU 占用%,实现 governor 的 SystemMetricsProvider
func (s *MonitorService) ProcessCPUPercent() float64 {
	s.cpuPctMu.Lock()
	defer s.cpuPctMu.Unlock()
	return s.cpuPct
}

func (s *MonitorService) recordWorkerSample() {
	s.refreshHostCPU()
	// GC 暂停检测:检查自上次采样以来的所有新 GC 暂停
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	// PauseNs[(n+255)%256] 存的是第 n 次 GC 的暂停时间
	if s.lastNumGC > 0 && mem.NumGC > s.lastNumGC {
		newCycles := mem.NumGC - s.lastNumGC
		if newCycles > 256 {
			newCycles = 256
		}
		for i := uint32(0); i < newCycles; i++ {
			gcNum := s.lastNumGC + i + 1
			idx := (gcNum + 255) % 256
			pauseNs := mem.PauseNs[idx]
			pauseMs := float64(pauseNs) / 1e6
			if pauseMs > 50 {
				monLog.Warnf("[PerfTracer:GC] pause=%.1fms numGC=%d", pauseMs, gcNum)
			}
		}
	}
	s.lastNumGC = mem.NumGC

	metrics := s.getWorkerMetricSnapshot()
	now := time.Now().UnixMilli()
	sqlDB, _ := s.DB.DB()
	dbStats := sqlDB.Stats()

	s.trendMu.Lock()

	s.eventLoopHistory = appendCapped(s.eventLoopHistory, WorkerEventLoopSample{
		Timestamp: now,
		Mean:      metrics.EventLoop["mean"],
		P50:       metrics.EventLoop["p50"],
		P99:       metrics.EventLoop["p99"],
		Max:       metrics.EventLoop["max"],
	})
	s.memoryHistory = appendCapped(s.memoryHistory, WorkerMemorySample{
		Timestamp: now,
		RSS:       metrics.Memory["rss"],
		HeapUsed:  metrics.Memory["heapUsed"],
		HeapTotal: metrics.Memory["heapTotal"],
	})
	s.mysqlPoolHistory = appendCapped(s.mysqlPoolHistory, WorkerMysqlPoolSample{
		Timestamp:      now,
		Total:          dbStats.OpenConnections,
		Free:           dbStats.Idle,
		Queued:         -1,
		WaitCount:      dbStats.WaitCount,
		WaitDurationMs: dbStats.WaitDuration.Milliseconds(),
	})

	// 写 Redis 快照供跨实例聚合
	trendsSnapshot := map[string]interface{}{
		"eventLoop": s.eventLoopHistory,
		"memory":    s.memoryHistory,
		"mysqlPool": s.mysqlPoolHistory,
	}
	s.trendMu.Unlock()

	processSnapshot := s.buildProcessSnapshotPayload(metrics)

	ctx := context.Background()
	if data, err := json.Marshal(trendsSnapshot); err == nil {
		if err := s.Redis.Set(ctx, WorkerSnapshot(s.workerID, "trends"), string(data), TTLSnapshot).Err(); err != nil {
			monLog.Warnw("写入 worker trends 快照失败", "workerID", s.workerID, "error", err)
		}
	} else {
		monLog.Warnw("序列化 worker trends 快照失败", "workerID", s.workerID, "error", err)
	}
	if data, err := json.Marshal(processSnapshot); err == nil {
		if err := s.Redis.Set(ctx, WorkerSnapshot(s.workerID, "process"), string(data), TTLSnapshot).Err(); err != nil {
			monLog.Warnw("写入 worker process 快照失败", "workerID", s.workerID, "error", err)
		}
	} else {
		monLog.Warnw("序列化 worker process 快照失败", "workerID", s.workerID, "error", err)
	}
}

// WorkerMetricSnapshot 本 worker 进程指标;字段集与 Redis process 快照逐字一致.
type WorkerMetricSnapshot struct {
	Memory map[string]uint64  `json:"memory"`
	CPU    map[string]float64 `json:"cpu"`
	Uptime int64              `json:"uptime"`
	// Handles: NestJS 取 process._getActiveHandles() 长度;Go 无 libuv handle,用 goroutine 数近似(既有口径)
	Handles int `json:"handles"`
	// Requests: NestJS 取 process._getActiveRequests()(libuv 在途请求);Go 无 libuv 无对应物.
	// 取 -1 而非 0:前端 cache_tab.vue:364 对该类指标用 `< 0 ? '-'` 表达"不适用",
	// DEC_20260725_000000 恒 0 会被读成"确实没有在途请求"而误导运维
	Requests int `json:"requests"`
	// NativeContexts: V8 number_of_native_contexts;Go 无对应物,同上取 -1 表示不适用
	NativeContexts int                       `json:"nativeContexts"`
	EventLoop      map[string]int            `json:"eventLoop"`
	Mysql          map[string]int            `json:"mysql"`
	MysqlPools     map[string]map[string]int `json:"mysqlPools"`
	GC             map[string]float64        `json:"gc"`
}

// buildProcessSnapshotPayload 把 WorkerMetricSnapshot 摊成 worker process 快照 wire 形状(唯一构造点).
func (s *MonitorService) buildProcessSnapshotPayload(metrics WorkerMetricSnapshot) map[string]interface{} {
	return map[string]interface{}{
		"memory":         metrics.Memory,
		"cpu":            metrics.CPU,
		"uptime":         metrics.Uptime,
		"handles":        metrics.Handles,
		"requests":       metrics.Requests,
		"nativeContexts": metrics.NativeContexts,
		"gc":             metrics.GC,
		"eventLoop":      metrics.EventLoop,
		"mysql":          metrics.MysqlPools["default"],
		"mysqlPools":     metrics.MysqlPools,
		"mysqlServer":    s.getMysqlServerStats(),
		"redis":          s.getRedisRuntimeStats(),
	}
}

// getWorkerMetricSnapshot 带 2s 缓存的进程指标(对齐 NestJS getMetrics 的 metricsCache).
// 缓存不是性能优化而是正确性要求:CPU 百分比按"与上次采样的增量"算,10s 采样 goroutine 与
// dashboard/worker-metrics 两个 HTTP 入口若各自重采基线,会互相偷窗口把 cpu.percent 打成近 0
func (s *MonitorService) getWorkerMetricSnapshot() WorkerMetricSnapshot {
	s.metricsMu.Lock()
	defer s.metricsMu.Unlock()
	if s.cachedSnapshot != nil && time.Since(s.cachedSnapshotAt) < 2*time.Second {
		return *s.cachedSnapshot
	}
	snapshot := s.sampleWorkerMetricSnapshot()
	s.cachedSnapshot = &snapshot
	s.cachedSnapshotAt = time.Now()
	return snapshot
}

func mysqlPoolMetrics(stats sql.DBStats) map[string]int {
	return map[string]int{
		"total": stats.OpenConnections,
		"free":  stats.Idle,
		"limit": stats.MaxOpenConnections,
		// database/sql 只提供累计等待,没有公开的当前等待队列长度.
		"queued":         -1,
		"waitCount":      int(stats.WaitCount),
		"waitDurationMs": int(stats.WaitDuration.Milliseconds()),
	}
}

// sampleWorkerMetricSnapshot 真实采样,调用方必须持有 metricsMu(CPU 基线读写非并发安全)
func (s *MonitorService) sampleWorkerMetricSnapshot() WorkerMetricSnapshot {
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)

	now := time.Now()
	currentCPUUsage := readProcessCPUUsageMicros()
	elapsedMs := now.Sub(s.lastCPUTime).Milliseconds()
	cpuPercent := 0.0
	if elapsedMs > 0 {
		cpuPercent = float64(currentCPUUsage-s.lastCPUUsageMicros) / 1000 / float64(elapsedMs) * 100
	}
	s.lastCPUUsageMicros = currentCPUUsage
	s.lastCPUTime = now
	s.cpuPctMu.Lock()
	s.cpuPct = cpuPercent
	s.cpuPctMu.Unlock()

	sqlDB, _ := s.DB.DB()
	dbStats := sqlDB.Stats()
	eventLoopMean, eventLoopP50, eventLoopP95, eventLoopP99, eventLoopMax := s.getSchedLatencyPercentiles()

	snapshot := WorkerMetricSnapshot{
		Memory: map[string]uint64{
			"rss":                readProcessRSSBytes(),
			"goSoftLimit":        goMemoryLimitBytes(debug.SetMemoryLimit(-1)),
			"goStartupSoftLimit": goMemoryLimitBytes(s.GoMemory.startupLimit),
			"goManaged":          mem.Sys - mem.HeapReleased,
			"heapUsed":           mem.HeapAlloc,
			"heapTotal":          mem.HeapSys,
			"heapSizeLimit":      mem.Sys,
			"external":           mem.MSpanSys + mem.MCacheSys,
			"arrayBuffers":       uint64(0),
		},
		CPU: map[string]float64{
			"percent": mathRound(cpuPercent, 2),
		},
		Uptime:         int64(time.Since(s.startTime).Seconds()),
		Handles:        runtime.NumGoroutine(),
		Requests:       -1, // Go 无 libuv 在途请求队列,-1=不适用(前端渲染成 '-')
		NativeContexts: -1, // V8 专有概念,-1=不适用
		EventLoop: map[string]int{
			// min: 采样窗口内最小调度延迟(NestJS 侧是 eventLoopUtilization 直方图的 min),Go 取排序后首元素等价量;
			// 与 relay gateway buildProcessMetrics 同口径(取 p50/mean 的较小者),避免两写点分裂
			"min":  min(eventLoopP50, eventLoopMean),
			"mean": eventLoopMean,
			"p50":  eventLoopP50,
			"p95":  eventLoopP95,
			"p99":  eventLoopP99,
			"max":  eventLoopMax,
		},
		Mysql: mysqlPoolMetrics(dbStats),
		MysqlPools: map[string]map[string]int{
			"default": mysqlPoolMetrics(dbStats),
		},
		GC: map[string]float64{
			"majorCount":   float64(mem.NumGC),
			"minorCount":   0,
			"lastPauseMs":  float64(mem.PauseNs[(mem.NumGC+255)%256]) / 1e6,
			"maxPauseMs":   float64(maxPauseNs(mem.PauseNs[:])) / 1e6,
			"totalPauseMs": float64(mem.PauseTotalNs) / 1e6,
			// numGC: Go runtime.MemStats.NumGC 累计 GC 次数(Go 不分 major/minor,与 majorCount 同值)
			"numGC": float64(mem.NumGC),
		},
	}
	appendGoMemoryCapacity(snapshot.Memory)
	return snapshot
}

func (s *MonitorService) GetWorkerList() []WorkerInfoEntry {
	return s.GetAllWorkers()
}

// SetLocalSlotsProvider 注入本地 slots 快照提供者(relay WorkerSnapshotService.GetLocalSnapshot)
func (s *MonitorService) SetLocalSlotsProvider(fn func() map[string]interface{}) {
	s.localSlotsProvider = fn
}

func (s *MonitorService) GetAllWorkerMetrics() map[string]interface{} {
	workerList := s.GetAllWorkers()
	ctx := context.Background()
	// 本机走与 Redis 快照同一构造点,保证"本机直读"与"其他后端读快照"两条路径字段集逐字一致
	metrics := map[string]interface{}{
		s.workerID: s.buildProcessSnapshotPayload(s.getWorkerMetricSnapshot()),
	}
	slots := map[string]interface{}{}

	// hasMetrics/hasSlots 单独记账:metrics/slots 两个 map 对每个在线 worker 都必须有键
	// (缺快照给 null / 零值条目,对齐 NestJS getAllWorkerMetrics 的 `metrics[wid] = processJson ? ... : null`
	// 与 `slots[wid] = ... ?? {totalConcurrent:0,totalWaiting:0}`),
	// 否则前端按 workers[] 遍历取 metrics[w.id]/slots[w.id] 时拿不到键,判不出"有 worker 但快照未同步"
	hasMetrics := map[string]bool{s.workerID: true}
	hasSlots := map[string]bool{}

	// 本 worker 的 slots 直接从内存读取
	if s.localSlotsProvider != nil {
		slots[s.workerID] = s.localSlotsProvider()
		hasSlots[s.workerID] = true
	}

	// 从 Redis 读取远端 worker 的 process 快照和 slots
	for _, worker := range workerList {
		if worker.ID == s.workerID {
			continue
		}
		metrics[worker.ID] = nil
		raw, err := s.Redis.Get(ctx, WorkerSnapshot(worker.ID, "process")).Result()
		if err == nil && raw != "" {
			var snapshot map[string]interface{}
			if err := json.Unmarshal([]byte(raw), &snapshot); err == nil {
				metrics[worker.ID] = snapshot
				hasMetrics[worker.ID] = true
			} else {
				monLog.Warnw("解析远端 worker process 快照失败", "workerID", worker.ID, "error", err)
			}
		}
		slotsRaw, err := s.Redis.Get(ctx, WorkerSnapshot(worker.ID, "slots")).Result()
		if err == nil && slotsRaw != "" {
			var slotData map[string]interface{}
			if err := json.Unmarshal([]byte(slotsRaw), &slotData); err == nil {
				// 兼容两种格式:Go 版直接存 {totalConcurrent, totalWaiting}
				// NestJS 版存 {slots:[{k,c}], waiting:[{k,w}], activeUserKeyIds}
				hasSlots[worker.ID] = true
				if _, ok := slotData["totalConcurrent"]; ok {
					slots[worker.ID] = slotData
				} else if rawSlots, ok := slotData["slots"]; ok {
					totalConc := 0
					if arr, ok := rawSlots.([]interface{}); ok {
						for _, item := range arr {
							if m, ok := item.(map[string]interface{}); ok {
								if c, ok := m["c"].(float64); ok {
									totalConc += int(c)
								}
							}
						}
					}
					totalWait := 0
					if rawWaiting, ok := slotData["waiting"]; ok {
						if arr, ok := rawWaiting.([]interface{}); ok {
							for _, item := range arr {
								if m, ok := item.(map[string]interface{}); ok {
									if w, ok := m["w"].(float64); ok {
										totalWait += int(w)
									}
								}
							}
						}
					}
					slots[worker.ID] = map[string]interface{}{
						"totalConcurrent": totalConc,
						"totalWaiting":    totalWait,
					}
				}
			} else {
				monLog.Warnw("解析远端 worker slots 快照失败", "workerID", worker.ID, "error", err)
			}
		}
	}

	workers := make([]map[string]interface{}, 0, len(workerList))
	for _, worker := range workerList {
		// 缺 slots 快照的 worker 也给零值条目(对齐 NestJS),hasSlots 由上面的记账表判定而非"键是否存在"
		if _, ok := slots[worker.ID]; !ok {
			slots[worker.ID] = map[string]interface{}{"totalConcurrent": 0, "totalWaiting": 0}
		}
		workers = append(workers, map[string]interface{}{
			"id":         worker.ID,
			"lang":       worker.Lang,
			"pid":        worker.PID,
			"hostname":   worker.Hostname,
			"startedAt":  worker.StartedAt,
			"hasMetrics": hasMetrics[worker.ID],
			"hasSlots":   hasSlots[worker.ID],
		})
	}

	return map[string]interface{}{
		"workers": workers,
		"metrics": metrics,
		"slots":   slots,
	}
}

func (s *MonitorService) GetWorkerTrends(workerID string) map[string]WorkerTrendsData {
	result := map[string]WorkerTrendsData{}

	// 本地 worker 趋势
	if workerID == "" || workerID == "all" || workerID == s.workerID {
		s.trendMu.RLock()
		result[s.workerID] = WorkerTrendsData{
			EventLoop: append([]WorkerEventLoopSample(nil), s.eventLoopHistory...),
			Memory:    append([]WorkerMemorySample(nil), s.memoryHistory...),
			MysqlPool: append([]WorkerMysqlPoolSample(nil), s.mysqlPoolHistory...),
		}
		s.trendMu.RUnlock()
	}

	// 远端 worker 趋势(从 Redis 读取)
	if workerID == "" || workerID == "all" || (workerID != s.workerID) {
		ctx := context.Background()
		targetIDs := []string{}
		if workerID != "" && workerID != "all" {
			targetIDs = append(targetIDs, workerID)
		} else {
			for _, w := range s.GetAllWorkers() {
				if w.ID != s.workerID {
					targetIDs = append(targetIDs, w.ID)
				}
			}
		}
		for _, wid := range targetIDs {
			raw, err := s.Redis.Get(ctx, WorkerSnapshot(wid, "trends")).Result()
			if err != nil || raw == "" {
				continue
			}
			var data WorkerTrendsData
			if err := json.Unmarshal([]byte(raw), &data); err == nil {
				result[wid] = data
			} else {
				monLog.Warnw("解析远端 worker trends 快照失败", "workerID", wid, "error", err)
			}
		}
	}

	return result
}

func (s *MonitorService) GetLocalTrends() WorkerTrendsData {
	s.trendMu.RLock()
	defer s.trendMu.RUnlock()
	return WorkerTrendsData{
		EventLoop: append([]WorkerEventLoopSample(nil), s.eventLoopHistory...),
		Memory:    append([]WorkerMemorySample(nil), s.memoryHistory...),
		MysqlPool: append([]WorkerMysqlPoolSample(nil), s.mysqlPoolHistory...),
	}
}

// ========== 辅助函数 ==========

func appendCapped[T any](source []T, value T) []T {
	const maxSamples = 180
	source = append(source, value)
	if len(source) > maxSamples {
		source = source[len(source)-maxSamples:]
	}
	return source
}

// readProcessCPUUsageMicros 和 readProcessRSSBytes 平台特定实现在 monitor_service_*.go

func maxPauseNs(values []uint64) uint64 {
	var max uint64
	for _, value := range values {
		if value > max {
			max = value
		}
	}
	return max
}

func mathRound(value float64, precision int) float64 {
	factor := math.Pow10(precision)
	return math.Round(value*factor) / factor
}

// readCpuBrand 从 /proc/cpuinfo 读取 CPU 型号
func readCpuBrand() string {
	f, err := os.Open("/proc/cpuinfo")
	if err != nil {
		return "Unknown"
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "model name") {
			parts := strings.SplitN(line, ":", 2)
			if len(parts) == 2 {
				return strings.TrimSpace(parts[1])
			}
		}
	}
	return "Unknown"
}

// readProcMeminfo 从 /proc/meminfo 读取系统内存
func readProcMeminfo() (total, free, available uint64) {
	f, err := os.Open("/proc/meminfo")
	if err != nil {
		return 0, 0, 0
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := scanner.Text()
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		val, _ := strconv.ParseUint(fields[1], 10, 64)
		val *= 1024 // /proc/meminfo 单位是 kB
		switch fields[0] {
		case "MemTotal:":
			total = val
		case "MemFree:":
			free = val
		case "MemAvailable:":
			available = val
		}
	}
	return
}

// readLoadAvg 从 /proc/loadavg 读取负载
func readLoadAvg() []float64 {
	data, err := os.ReadFile("/proc/loadavg")
	if err != nil {
		return []float64{0, 0, 0}
	}
	fields := strings.Fields(string(data))
	if len(fields) < 3 {
		return []float64{0, 0, 0}
	}
	result := make([]float64, 3)
	for i := 0; i < 3; i++ {
		result[i], _ = strconv.ParseFloat(fields[i], 64)
	}
	return result
}

// LocalIP 获取本机 IPv4(跳过 loopback,优先非 link-local,仅有 link-local 时返回之,都没有返回 127.0.0.1)
func LocalIP() string {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return "127.0.0.1"
	}
	var fallback string
	for _, addr := range addrs {
		ipNet, ok := addr.(*net.IPNet)
		if !ok || ipNet.IP.IsLoopback() || ipNet.IP.To4() == nil {
			continue
		}
		if ipNet.IP.IsLinkLocalUnicast() {
			if fallback == "" {
				fallback = ipNet.IP.String()
			}
			continue
		}
		return ipNet.IP.String()
	}
	if fallback != "" {
		return fallback
	}
	return "127.0.0.1"
}

// readCpuUsagePercent 通过两次读 /proc/stat 计算 CPU 使用率百分比
func readCpuUsagePercent() (user, sys, idle float64) {
	read := func() (userT, systemT, idleT, totalT uint64) {
		data, err := os.ReadFile("/proc/stat")
		if err != nil {
			return 0, 0, 0, 1
		}
		line := strings.SplitN(string(data), "\n", 2)[0]
		fields := strings.Fields(line)
		if len(fields) < 5 || fields[0] != "cpu" {
			return 0, 0, 0, 1
		}
		vals := make([]uint64, len(fields)-1)
		for i := 1; i < len(fields); i++ {
			vals[i-1], _ = strconv.ParseUint(fields[i], 10, 64)
		}
		// user=0, nice=1, system=2, idle=3, iowait=4, ...
		for _, v := range vals {
			totalT += v
		}
		userT = vals[0] + vals[1]
		systemT = vals[2]
		idleT = vals[3]
		if len(vals) > 4 {
			idleT += vals[4]
		}
		return
	}
	u1, s1, i1, t1 := read()
	time.Sleep(200 * time.Millisecond)
	u2, s2, i2, t2 := read()
	dt := float64(t2 - t1)
	if dt == 0 {
		return 0, 0, 100
	}
	user = float64(u2-u1) / dt * 100
	sys = float64(s2-s1) / dt * 100
	idle = float64(i2-i1) / dt * 100
	return
}

// parseRedisInfo 解析 Redis INFO 输出为 map
func parseRedisInfo(info string) map[string]string {
	result := make(map[string]string)
	scanner := bufio.NewScanner(strings.NewReader(info))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.SplitN(line, ":", 2)
		if len(parts) == 2 {
			result[parts[0]] = parts[1]
		}
	}
	return result
}
