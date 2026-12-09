package base

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"github.com/google/pprof/profile"
	"path/filepath"
	"runtime/pprof"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

// 跨 worker CPU 采样指令总线(Go 响应方):pprof 采样写回 result 键,协议对齐 NestJS

// 采样指令(对齐 NestJS 发布的 JSON),未知字段忽略
type profileCommand struct {
	RequestID string   `json:"requestId"`
	Targets   []string `json:"targets"`
	Seconds   int      `json:"seconds"`
	Top       int      `json:"top"`
	Raw       bool     `json:"raw"`
	Wid       string   `json:"wid"`
}

// 单进程互斥:runtime/pprof CPU 采样全局唯一
var cpuProfileMu sync.Mutex
var cpuProfileRunning bool

// subscribeProfileCommands 订阅采样指令总线,被点名则本地采样写回(常驻 goroutine,进程退出即止)
func (s *MonitorService) subscribeProfileCommands() {
	ctx := context.Background()
	sub := s.Redis.Subscribe(ctx, DiagProfileCmdChannel)
	defer sub.Close()
	monLog.Infow("CPU 采样指令总线已订阅", "channel", DiagProfileCmdChannel)
	for msg := range sub.Channel() {
		var cmd profileCommand
		if err := json.Unmarshal([]byte(msg.Payload), &cmd); err != nil {
			monLog.Warnw("采样指令解析失败", "error", err)
			continue
		}
		if !slices.Contains(cmd.Targets, s.workerID) {
			continue
		}
		// 每条指令独立 goroutine 执行,避免采样阻塞订阅循环
		go s.handleProfileCommand(cmd)
	}
}

func (s *MonitorService) handleProfileCommand(cmd profileCommand) {
	// 跨进程消息属系统边界,参数防御性收敛
	seconds := clampProfileInt(cmd.Seconds, 1, 60, 10)
	top := clampProfileInt(cmd.Top, 1, 200, 30)
	result := s.runCPUProfileLocal(seconds, top, cmd.Raw)
	data, err := json.Marshal(result)
	if err != nil {
		monLog.Warnw("采样结果序列化失败", "error", err)
		return
	}
	key := DiagProfileResult(cmd.RequestID, s.workerID)
	if err := s.Redis.Set(context.Background(), key, string(data), TTLDiagProfileResult).Err(); err != nil {
		monLog.Warnw("采样结果写回失败", "key", key, "error", err)
	}
}

// runCPUProfileLocal 采样 seconds 秒,进程内解析 pprof 出 hot 热点表 + AI 可读 summary(对齐 NestJS).
// includeRaw=true 时额外附 base64 原始 pprof(可用 go tool pprof 深挖).
func (s *MonitorService) runCPUProfileLocal(seconds, top int, includeRaw bool) map[string]any {
	wallMs := seconds * 1000
	result := map[string]any{
		"workerId":     s.workerID,
		"lang":         "go",
		"pid":          s.processID,
		"seconds":      seconds,
		"totalSamples": 0,
		"wallMs":       wallMs,
		"cpuMs":        0,
		// totalMs 合同=墙钟采样窗(与 Nest 一致);hot.ms 分母用 cpuMs(多核可 > wallMs)
		"totalMs": wallMs,
		"special": map[string]float64{"gcPct": 0, "idlePct": 0, "programPct": 0},
		"hot":     []any{},
		"note":    "pct=flat self CPU 占比;hot.ms=CPU 毫秒(分母=cpuMs);totalMs/wallMs=采样墙钟;approxCPU=cpuMs/wallMs*100(100%=一核);summary 为 AI 可读纯文本;format=raw 附 base64 pprof",
	}

	cpuProfileMu.Lock()
	if cpuProfileRunning {
		cpuProfileMu.Unlock()
		result["error"] = "已有 CPU 采样进行中,请稍后再试"
		return result
	}
	cpuProfileRunning = true
	cpuProfileMu.Unlock()
	defer func() { cpuProfileMu.Lock(); cpuProfileRunning = false; cpuProfileMu.Unlock() }()

	var buf bytes.Buffer
	if err := pprof.StartCPUProfile(&buf); err != nil {
		result["error"] = "启动 CPU 采样失败: " + err.Error()
		return result
	}
	time.Sleep(time.Duration(seconds) * time.Second)
	pprof.StopCPUProfile()

	rawBytes := buf.Bytes()
	parsed, err := parseGoCPUProfile(rawBytes, wallMs, top)
	if err != nil {
		result["error"] = "解析 pprof 失败: " + err.Error()
		if includeRaw {
			result["raw"] = base64.StdEncoding.EncodeToString(rawBytes)
		}
		return result
	}
	result["totalSamples"] = parsed.totalSamples
	result["wallMs"] = parsed.wallMs
	result["cpuMs"] = parsed.cpuMs
	result["totalMs"] = parsed.wallMs
	result["approxCPU"] = parsed.approxCPU
	result["special"] = parsed.special
	result["hot"] = parsed.hot
	result["summary"] = buildGoCPUProfileSummary(s.workerID, s.processID, parsed.wallMs, parsed.cpuMs, parsed.totalSamples, parsed.approxCPU, parsed.special["gcPct"], parsed.hot)
	if includeRaw {
		result["raw"] = base64.StdEncoding.EncodeToString(rawBytes)
	}
	return result
}

// goCPUProfileParsed 进程内 pprof 解析结果(flat self;ms 用累计 CPU 分母)
type goCPUProfileParsed struct {
	totalSamples int
	wallMs       int
	cpuMs        int
	approxCPU    float64
	special      map[string]float64
	hot          []map[string]any
}

type goHotEntry struct {
	value int64
	fn    string
	loc   string
}

// parseGoCPUProfile 把 runtime/pprof 二进制解析成函数级自身耗时表 + AI 纯文本摘要
func parseGoCPUProfile(raw []byte, wallMs, top int) (*goCPUProfileParsed, error) {
	prof, err := profile.Parse(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	if err := prof.CheckValid(); err != nil {
		return nil, err
	}

	// CPU profile Value[1] 通常是纳秒;Value[0] 是 sample count.优先用纳秒做占比分母.
	valueIdx := 0
	if len(prof.SampleType) > 1 {
		for i, st := range prof.SampleType {
			unit := strings.ToLower(st.Unit)
			if strings.Contains(unit, "nanosecond") || unit == "ns" || st.Type == "cpu" {
				valueIdx = i
				break
			}
		}
		if valueIdx == 0 {
			for i, st := range prof.SampleType {
				if strings.Contains(strings.ToLower(st.Type), "cpu") {
					valueIdx = i
					break
				}
			}
		}
	}

	var totalValue int64
	var totalSamples int64
	specialValue := map[string]int64{}
	merged := map[string]*goHotEntry{}

	for _, sample := range prof.Sample {
		if sample == nil || len(sample.Value) <= valueIdx {
			continue
		}
		v := sample.Value[valueIdx]
		if v <= 0 {
			continue
		}
		// sample count:有独立 count 列用它,否则每个 sample 计 1
		sc := int64(1)
		if valueIdx != 0 && len(sample.Value) > 0 && sample.Value[0] > 0 {
			sc = sample.Value[0]
		}
		totalValue += v
		totalSamples += sc

		if len(sample.Location) == 0 {
			continue
		}
		// flat self = leaf frame(Location[0])
		leaf := sample.Location[0]
		fnName, loc := goProfileLeafName(leaf)
		keyName := fnName
		if isGoRuntimeSpecial(fnName) {
			specialValue[fnName] += v
			continue
		}
		key := fnName + "|" + loc
		ent := merged[key]
		if ent == nil {
			ent = &goHotEntry{fn: keyName, loc: loc}
			merged[key] = ent
		}
		ent.value += v
	}

	if totalValue <= 0 {
		totalValue = 1
	}
	if wallMs <= 0 {
		wallMs = 1
	}

	round1 := func(v float64) float64 { return float64(int(v*10+0.5)) / 10 }
	special := map[string]float64{
		"gcPct":      round1(float64(specialValue["runtime.gcBgMarkWorker"]+specialValue["runtime.gcDrain"]+specialValue["runtime.gcAssist"]+specialValue["runtime.bgsweep"]+specialValue["runtime.gcBgMarkWorker.func2"]) / float64(totalValue) * 100),
		"idlePct":    0,
		"programPct": 0,
	}
	// 更稳的 GC 归类:函数名含 runtime.gc / runtime.mallocgc 等
	var gcSum int64
	for name, v := range specialValue {
		if isGoGCFunc(name) {
			gcSum += v
		}
	}
	// 同时把 merged 里的 gc 叶子也算进 special(leaf 可能是 runtime.scanObject 等)
	for key, ent := range merged {
		if isGoGCFunc(ent.fn) {
			gcSum += ent.value
			delete(merged, key)
		}
	}
	special["gcPct"] = round1(float64(gcSum) / float64(totalValue) * 100)

	entries := make([]*goHotEntry, 0, len(merged))
	for _, ent := range merged {
		entries = append(entries, ent)
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].value > entries[j].value })
	if top > 0 && len(entries) > top {
		entries = entries[:top]
	}

	// cpuMs=profile 累计 CPU(ns->ms);多核并行时必 > wallMs,用它做 hot.ms 分母才不压扁
	cpuMs := int(float64(totalValue) / 1e6)
	if cpuMs <= 0 {
		cpuMs = 1
	}
	approxCPU := round1(float64(cpuMs) / float64(wallMs) * 100)

	hot := make([]map[string]any, 0, len(entries))
	for _, ent := range entries {
		pct := float64(ent.value) / float64(totalValue) * 100
		ms := int(float64(ent.value) / float64(totalValue) * float64(cpuMs))
		hot = append(hot, map[string]any{
			"pct": round1(pct),
			"ms":  ms,
			"fn":  ent.fn,
			"loc": ent.loc,
		})
	}

	return &goCPUProfileParsed{
		totalSamples: int(totalSamples),
		wallMs:       wallMs,
		cpuMs:        cpuMs,
		approxCPU:    approxCPU,
		special:      special,
		hot:          hot,
	}, nil
}

// buildGoCPUProfileSummary 生成 AI 可直接阅读的纯文本(不依赖 markdown 渲染)
func buildGoCPUProfileSummary(workerID string, pid, wallMs, cpuMs, totalSamples int, approxCPU, gcPct float64, hot []map[string]any) string {
	var b strings.Builder
	b.WriteString("# Go CPU Profile (AI-readable)\n")
	fmt.Fprintf(&b, "workerId=%s pid=%d\n", workerID, pid)
	fmt.Fprintf(&b, "wallMs=%d cpuMs=%d totalSamples=%d approxCPU=%.1f%%(100%%=1 core) gcPct=%.1f%%\n", wallMs, cpuMs, totalSamples, approxCPU, gcPct)
	b.WriteString("note: pct=flat self CPU share; hot.ms=CPU ms (denom=cpuMs, NOT wallMs); multi-core => cpuMs>wallMs is normal\n")
	b.WriteString("top hot functions:\n")
	limit := len(hot)
	if limit > 25 {
		limit = 25
	}
	for i := 0; i < limit; i++ {
		h := hot[i]
		fmt.Fprintf(&b, "%2d. %5.1f%% %6vms  %v\n    %v\n", i+1, h["pct"], h["ms"], h["fn"], h["loc"])
	}
	if len(hot) == 0 {
		b.WriteString("(no hot leaves - idle window or only runtime/GC samples)\n")
	}
	return b.String()
}

func goProfileLeafName(loc *profile.Location) (fnName, fileLine string) {
	fnName = "(unknown)"
	if loc == nil {
		return fnName, ""
	}
	if len(loc.Line) == 0 {
		if loc.Mapping != nil && loc.Mapping.File != "" {
			return fnName, loc.Mapping.File
		}
		return fnName, ""
	}
	line := loc.Line[0]
	if line.Function != nil && line.Function.Name != "" {
		fnName = line.Function.Name
	}
	file := ""
	if line.Function != nil {
		file = line.Function.Filename
	}
	if file != "" {
		// 路径收短:保留最后两段,方便对照源码又不太长
		file = shortenSrcPath(file)
		if line.Line > 0 {
			fileLine = fmt.Sprintf("%s:%d", file, line.Line)
		} else {
			fileLine = file
		}
	}
	return fnName, fileLine
}

func shortenSrcPath(p string) string {
	p = strings.ReplaceAll(p, "\\", "/")
	// 工程内路径:从 server_go/ 起
	if i := strings.Index(p, "/server_go/"); i >= 0 {
		return p[i+1:]
	}
	if i := strings.Index(p, "terax_server/"); i >= 0 {
		return p[i:]
	}
	// module cache:保留 module 末两段
	parts := strings.Split(p, "/")
	if len(parts) <= 4 {
		return p
	}
	return filepath.ToSlash(filepath.Join(parts[len(parts)-3:]...))
}

func isGoRuntimeSpecial(name string) bool {
	return name == "runtime.mcall" || name == "runtime.morestack" || name == "runtime.systemstack"
}

func isGoGCFunc(name string) bool {
	n := strings.ToLower(name)
	if !strings.HasPrefix(n, "runtime.") {
		return false
	}
	// 只归 GC 标记/清扫路径;mallocgc 是分配器,保留在 hot 里
	return strings.Contains(n, "gcbg") || strings.Contains(n, "gcdrain") || strings.Contains(n, "gcassist") ||
		strings.Contains(n, "sweep") || strings.Contains(n, "scavenger") || strings.Contains(n, "scanobject") ||
		strings.Contains(n, "scanspan") || strings.Contains(n, "greyobject") || strings.Contains(n, "wbBufFlush") ||
		n == "runtime.gcwritebarrier" || strings.HasPrefix(n, "runtime.gcwritebarrier") ||
		strings.Contains(n, "markroot") || strings.Contains(n, "gcmark")
}

// Dispatch CPU 采样.target 为空=仅当前进程;具体 workerId=该进程;'all'=全部在线进程.
// 对齐 NestJS MonDiagProfileBusService.dispatch
func (s *MonitorService) Dispatch(target string, seconds, top int, raw bool) any {
	seconds = clampProfileInt(seconds, 1, 60, 10)
	top = clampProfileInt(top, 1, 200, 30)

	if target == "" {
		return s.runCPUProfileLocal(seconds, top, raw)
	}

	workers := s.GetAllWorkers()
	if target == "all" {
		var profileable []WorkerInfoEntry
		for _, w := range workers {
			if isProfileableLang(w.Lang) {
				profileable = append(profileable, w)
			}
		}
		requestID := s.generateRequestID()
		if len(profileable) > 0 {
			targets := make([]string, len(profileable))
			for i, w := range profileable {
				targets[i] = w.ID
			}
			s.publishProfileCommand(requestID, targets, seconds, top, raw)
		}
		results := make([]any, 0, len(workers))
		for _, w := range workers {
			if isProfileableLang(w.Lang) {
				results = append(results, s.awaitProfileResult(requestID, w.ID, seconds))
			} else {
				results = append(results, map[string]any{"workerId": w.ID, "lang": w.Lang, "error": w.Lang + " 暂不支持采样"})
			}
		}
		return map[string]any{"results": results}
	}

	var targetWorker *WorkerInfoEntry
	for i := range workers {
		if workers[i].ID == target {
			targetWorker = &workers[i]
			break
		}
	}
	if targetWorker == nil {
		return map[string]any{"workerId": target, "error": "worker 不在线"}
	}
	if !isProfileableLang(targetWorker.Lang) {
		return map[string]any{"workerId": target, "lang": targetWorker.Lang, "error": targetWorker.Lang + " 暂不支持采样"}
	}
	requestID := s.generateRequestID()
	s.publishProfileCommand(requestID, []string{target}, seconds, top, raw)
	return s.awaitProfileResult(requestID, target, seconds)
}

func (s *MonitorService) generateRequestID() string {
	b := make([]byte, 8)
	rand.Read(b)
	return fmt.Sprintf("%s_%x", s.workerID, b)
}

func (s *MonitorService) publishProfileCommand(requestID string, targets []string, seconds, top int, raw bool) {
	cmd := profileCommand{
		RequestID: requestID,
		Targets:   targets,
		Seconds:   seconds,
		Top:       top,
		Raw:       raw,
		Wid:       s.workerID,
	}
	data, err := json.Marshal(cmd)
	if err != nil {
		monLog.Warnw("采样指令序列化失败", "error", err)
		return
	}
	if err := s.Redis.Publish(context.Background(), DiagProfileCmdChannel, string(data)).Err(); err != nil {
		monLog.Warnw("采样指令发布失败", "error", err)
	}
}

// awaitProfileResult 轮询目标 worker 的结果键(deadline = seconds + 10s 缓冲),对齐 NestJS awaitResult
func (s *MonitorService) awaitProfileResult(requestID, workerID string, seconds int) any {
	key := DiagProfileResult(requestID, workerID)
	deadline := time.Now().Add(time.Duration(seconds)*time.Second + 10*time.Second)
	ctx := context.Background()
	for time.Now().Before(deadline) {
		raw, err := s.Redis.Get(ctx, key).Result()
		if err == nil && raw != "" {
			s.Redis.Del(ctx, key)
			var result map[string]any
			if err := json.Unmarshal([]byte(raw), &result); err != nil {
				return map[string]any{"workerId": workerID, "error": "结果解析失败"}
			}
			return result
		}
		time.Sleep(250 * time.Millisecond)
	}
	return map[string]any{"workerId": workerID, "error": "worker 未响应(可能离线,繁忙或不支持采样)"}
}

func isProfileableLang(lang string) bool {
	return lang == "go" || lang == "rust" || lang == "node"
}

func clampProfileInt(value, min, max, fallback int) int {
	if value <= 0 {
		return fallback
	}
	if value < min {
		return min
	}
	if value > max {
		return max
	}
	return value
}
