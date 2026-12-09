package base

import (
	"github.com/gin-gonic/gin"
	"math"
	"terax_server/pkg/response"
	"strconv"
	"strings"
)

// MonDiagHandler 系统性能诊断 Handler(公开通道 + 管理端通道)
// 对齐 NestJS MonDiagController(mon_diag.controller.ts)+ MonDiagnosticsController(mon_diagnostics.controller.ts)
type MonDiagHandler struct {
	DiagSvc    *MonDiagService
	MonitorSvc *MonitorService
}

func NewMonDiagHandler(diagSvc *MonDiagService, monitorSvc *MonitorService) *MonDiagHandler {
	return &MonDiagHandler{DiagSvc: diagSvc, MonitorSvc: monitorSvc}
}

// ========== 公开诊断通道(X-Diag-Key 认证,对齐 /monitor/diag/*)==========

func (h *MonDiagHandler) DiagIndex(c *gin.Context) {
	if !h.assertDiagKey(c) {
		return
	}
	// 入口前缀跟当前请求路径(/api-go|/api-nest|/api|自定义),禁止写死 /api 导致 AI 打错后端
	prefix := monDiagPathPrefix(c.Request.URL.Path)
	response.Ok(c, gin.H{
		"service": "TeraX 系统性能诊断接口(Go worker 进程内视角)",
		"usage":   "所有端点都在请求头带 X-Diag-Key:<诊断Key>(不要放进 URL).后续 path 必须沿用本响应 endpoints 的完整前缀(与本次 index 同源),勿改成其它 /api*.多 worker/多后端:realtime/report 看 workerId/lang;cpu-profile 先 /workers 再 worker=all|<id>.优先读 summary+hot;format=raw 下原始 pprof",
		"endpoints": []gin.H{
			{"path": prefix + "/report", "desc": "综合诊断报告(JSON):实时 CPU%,goroutine 调度延迟,进程指标,趋势,Redis 慢查询.排查问题先看这个"},
			{"path": prefix + "/workers", "desc": "在线进程(worker)列表:返回 [{id,lang,pid,...}],用 id 作 cpu-profile?worker=<id> 指定采样目标进程"},
			{"path": prefix + "/cpu-profile?seconds=10&top=30", "desc": "CPU 采样:返回 hot(pct/ms/fn/loc)+summary.Go:hot.ms 分母=cpuMs,totalMs/wallMs=墙钟,approxCPU=cpuMs/wallMs*100.format=raw 附 base64 pprof"},
			{"path": prefix + "/realtime", "desc": "实时运行指标:CPU%,goroutine 调度延迟(P50/P99),内存"},
		},
	})
}

// monDiagPathPrefix 从实际请求 path 推导 .../monitor/diag 前缀
func monDiagPathPrefix(reqPath string) string {
	const marker = "/monitor/diag"
	if i := strings.Index(reqPath, marker); i >= 0 {
		return reqPath[:i] + marker
	}
	return "/api/monitor/diag"
}

func (h *MonDiagHandler) DiagReport(c *gin.Context) {
	if !h.assertDiagKey(c) {
		return
	}
	response.Ok(c, h.DiagSvc.GetAiReport())
}

func (h *MonDiagHandler) DiagCpuProfile(c *gin.Context) {
	if !h.assertDiagKey(c) {
		return
	}
	sec, top, raw, worker := h.parseCpuProfileParams(c)
	response.Ok(c, h.MonitorSvc.Dispatch(worker, sec, top, raw))
}

func (h *MonDiagHandler) DiagRealtime(c *gin.Context) {
	if !h.assertDiagKey(c) {
		return
	}
	response.Ok(c, h.DiagSvc.GetRealtimeStats())
}

func (h *MonDiagHandler) DiagWorkers(c *gin.Context) {
	if !h.assertDiagKey(c) {
		return
	}
	response.Ok(c, h.MonitorSvc.GetWorkerList())
}

// ========== 管理端诊断通道(JWT + admin,对齐 /monitor/diagnostics/*)==========

func (h *MonDiagHandler) DiagnosticsCpuProfile(c *gin.Context) {
	sec, top, raw, worker := h.parseCpuProfileParams(c)
	response.Ok(c, h.MonitorSvc.Dispatch(worker, sec, top, raw))
}

func (h *MonDiagHandler) DiagnosticsWorkers(c *gin.Context) {
	response.Ok(c, h.MonitorSvc.GetWorkerList())
}

func (h *MonDiagHandler) DiagnosticsRealtime(c *gin.Context) {
	response.Ok(c, h.DiagSvc.GetRealtimeStats())
}

func (h *MonDiagHandler) DiagnosticsReport(c *gin.Context) {
	response.Ok(c, h.DiagSvc.GetAiReport())
}

func (h *MonDiagHandler) DiagnosticsGetKey(c *gin.Context) {
	key, err := h.DiagSvc.GetDiagKey()
	if err != nil {
		response.Fail(c, "获取诊断 Key 失败: "+err.Error())
		return
	}
	response.Ok(c, gin.H{"key": key})
}

func (h *MonDiagHandler) DiagnosticsRegenerateKey(c *gin.Context) {
	SuppressOperLogResponseBody(c)
	key, err := h.DiagSvc.RegenerateDiagKey()
	if err != nil {
		response.Fail(c, "生成诊断 Key 失败: "+err.Error())
		return
	}
	response.Ok(c, gin.H{"key": key})
}

// ========== 辅助 ==========

func (h *MonDiagHandler) assertDiagKey(c *gin.Context) bool {
	key := c.GetHeader("X-Diag-Key")
	result := h.DiagSvc.AssertDiagKey(key)
	if result == "not_found" {
		c.JSON(404, gin.H{"message": "Not Found"})
		c.Abort()
		return false
	}
	if result == "unauthorized" {
		c.JSON(401, gin.H{"message": "诊断 Key 无效或未配置"})
		c.Abort()
		return false
	}
	return true
}

func (h *MonDiagHandler) parseCpuProfileParams(c *gin.Context) (sec, top int, raw bool, worker string) {
	sec = 10
	if s := c.Query("seconds"); s != "" {
		if v, err := strconv.Atoi(s); err == nil {
			sec = int(math.Min(60, math.Max(1, float64(v))))
		}
	}
	top = 30
	if t := c.Query("top"); t != "" {
		if v, err := strconv.Atoi(t); err == nil {
			top = int(math.Min(200, math.Max(1, float64(v))))
		}
	}
	raw = c.Query("format") == "raw"
	worker = c.Query("worker")
	return
}
