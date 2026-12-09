package base

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"gorm.io/gorm"
	"math"
	"runtime"
	"strings"
	"terax_server/config"
	"time"
)

// MonDiagService 系统性能诊断服务:实时指标 / AI 诊断报告 / 诊断 Key 管理 / Redis 慢日志.
// 对齐 NestJS MonDiagnosticsService(mon_diagnostics.service.ts).
type MonDiagService struct {
	DB         *gorm.DB
	MonitorSvc *MonitorService
}

func NewMonDiagService(db *gorm.DB, monitorSvc *MonitorService) *MonDiagService {
	return &MonDiagService{DB: db, MonitorSvc: monitorSvc}
}

// AssertDiagKey 校验公开诊断通道的访问 Key(对齐 NestJS assertDiagKey).
// 未启用返回 "not_found",Key 无效返回 "unauthorized",通过返回 "".
// 开关读 config app.mon_diag_public_enabled(yaml;env MON_DIAG_PUBLIC_ENABLED 可覆盖).Nest 仍仅 env.
func (s *MonDiagService) AssertDiagKey(key string) string {
	if !config.C.App.MonDiagPublicEnabled {
		return "not_found"
	}
	expected, err := s.getDiagKeyFromDB()
	if err != nil || expected == "" || key == "" || subtle.ConstantTimeCompare([]byte(key), []byte(expected)) != 1 {
		return "unauthorized"
	}
	return ""
}

// GetRealtimeStats Go 版实时运行指标(对齐 NestJS getRealtimeStats:请求时现场测 1 秒 CPU).
// Go 无 ELU,返回 null 让前端 null > 0.9 = false 不误判;额外给 schedLatency(Go goroutine 调度延迟,可类比参考).
func (s *MonDiagService) GetRealtimeStats() map[string]any {
	cpuBefore := readProcessCPUUsageMicros()
	t0 := time.Now()
	time.Sleep(1 * time.Second)
	cpuAfter := readProcessCPUUsageMicros()
	elapsed := time.Since(t0)

	cpuDeltaUs := float64(cpuAfter - cpuBefore)
	elapsedUs := float64(elapsed.Microseconds())
	cpuPercent := 0.0
	if elapsedUs > 0 {
		cpuPercent = math.Round(cpuDeltaUs/elapsedUs*1000) / 10
	}

	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	_, p50, _, p99, maxLat := s.MonitorSvc.getSchedLatencyPercentiles()
	return map[string]any{
		"workerId":             s.MonitorSvc.workerID,
		"lang":                 "go",
		"pid":                  s.MonitorSvc.processID,
		"uptimeSec":            int(time.Since(s.MonitorSvc.startTime).Seconds()),
		"cpuPercent":           cpuPercent,
		"eventLoopUtilization": nil,
		"numGoroutine":         runtime.NumGoroutine(),
		"schedLatency":         map[string]int{"p50Ms": p50, "p99Ms": p99, "maxMs": maxLat},
		"memory": map[string]uint64{
			"rss":       readProcessRSSBytes(),
			"heapUsed":  mem.HeapAlloc,
			"heapTotal": mem.HeapSys,
			"sys":       mem.Sys,
		},
	}
}

// GetAiReport Go 版综合诊断报告(对齐 NestJS getAiReport)
func (s *MonDiagService) GetAiReport() map[string]any {
	realtime := s.GetRealtimeStats()
	processInfo := s.MonitorSvc.getProcessInfo()
	trends := s.MonitorSvc.GetLocalTrends()
	redisSlowLog := s.getRedisSlowLog(20)
	return map[string]any{
		"generatedAt":  time.Now().UTC().Format(time.RFC3339),
		"lang":         "go",
		"realtime":     realtime,
		"process":      processInfo,
		"trends":       trends,
		"redisSlowLog": redisSlowLog,
		"hint":         "cpuPercent 异常时,调 cpu-profile?seconds=10 直接看返回的 summary 纯文本与 hot 热点表;需要原始 pprof 再加 format=raw",
	}
}

func (s *MonDiagService) getRedisSlowLog(count int) []map[string]any {
	ctx := context.Background()
	raw, err := s.MonitorSvc.Redis.Do(ctx, "SLOWLOG", "GET", fmt.Sprintf("%d", count)).Result()
	if err != nil {
		monLog.Warnw("Redis SLOWLOG 获取失败", "error", err)
		return []map[string]any{}
	}
	entries, ok := raw.([]any)
	if !ok {
		return []map[string]any{}
	}
	result := make([]map[string]any, 0, len(entries))
	for _, entry := range entries {
		parts, ok := entry.([]any)
		if !ok || len(parts) < 4 {
			continue
		}
		var cmdStr string
		if cmdParts, ok := parts[3].([]any); ok {
			cmdStr = sanitizeSlowLogCommand(cmdParts)
		} else {
			cmdStr = "[REDACTED]"
		}
		result = append(result, map[string]any{
			"id":         parts[0],
			"timestamp":  parts[1],
			"durationUs": parts[2],
			"command":    cmdStr,
		})
	}
	return result
}

// sanitizeSlowLogCommand 仅保留 Redis 命令名与首个非敏感键名，彻底屏蔽 AUTH 密码、SET/HSET/SADD 凭据值与脚本参数。
func sanitizeSlowLogCommand(parts []any) string {
	if len(parts) == 0 {
		return ""
	}
	cmd := strings.ToUpper(strings.TrimSpace(fmt.Sprintf("%v", parts[0])))
	switch cmd {
	case "AUTH", "HELLO", "ACL", "CONFIG", "EVAL", "EVALSHA", "MIGRATE", "RESTORE":
		return cmd + " [REDACTED]"
	}
	if len(parts) == 1 {
		return cmd
	}
	arg1 := strings.TrimSpace(fmt.Sprintf("%v", parts[1]))
	if isProtectedCacheKey(arg1) {
		return cmd + " [PROTECTED_KEY] ..."
	}
	if len(parts) == 2 {
		return cmd + " " + arg1
	}
	return fmt.Sprintf("%s %s [+%d args redacted]", cmd, arg1, len(parts)-2)
}

const diagKeyConfigKey = "mon_diag_api_key"

// GetDiagKey 获取当前 AI 诊断 Key
func (s *MonDiagService) GetDiagKey() (string, error) {
	return s.getDiagKeyFromDB()
}

// RegenerateDiagKey 生成/重置 AI 诊断 Key
func (s *MonDiagService) RegenerateDiagKey() (string, error) {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	key := "diag_" + hex.EncodeToString(b)
	now := time.Now().UTC()

	var existing SysConfig
	err := s.DB.Where("config_key = ?", diagKeyConfigKey).First(&existing).Error
	if err == nil {
		if err := s.DB.Model(&SysConfig{}).Where("config_key = ?", diagKeyConfigKey).Updates(map[string]any{
			"config_value": key,
			"update_time":  now,
		}).Error; err != nil {
			return "", err
		}
		monLog.Infow("AI 诊断 Key 已重置")
	} else if err == gorm.ErrRecordNotFound {
		cfg := SysConfig{
			ConfigName:  "AI 诊断接口访问 Key",
			ConfigKey:   diagKeyConfigKey,
			ConfigValue: key,
		}
		if err := s.DB.Create(&cfg).Error; err != nil {
			return "", err
		}
		monLog.Infow("AI 诊断 Key 已生成")
	} else {
		return "", err
	}
	return key, nil
}

func (s *MonDiagService) getDiagKeyFromDB() (string, error) {
	var cfg SysConfig
	if err := s.DB.Where("config_key = ?", diagKeyConfigKey).First(&cfg).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return "", nil
		}
		return "", err
	}
	return cfg.ConfigValue, nil
}
