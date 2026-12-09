package lockwatch

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"terax_server/pkg/logger"
)

// 锁观测与看门狗:TracedRWMutex 记录等待/持有时长;Watchdog 周期 TryRLock 探活,卡死达阈值 dump 栈并可主动退出.

// Config 看门狗与阈值配置(零值字段由 Start 填默认值)
type Config struct {
	ProbeIntervalSec   int    // 探活周期,默认 5s
	StallWarnSec       int    // 连续卡死多久开始告警日志,默认 15s
	DumpAfterSec       int    // 连续卡死多久触发 goroutine dump,默认 30s
	DumpMinIntervalSec int    // 两次 dump 最小间隔(同一次卡死重复 dump 限频),默认 120s
	ExitAfterSec       int    // 连续卡死多久主动退出进程(0=禁用),默认 180s
	DumpDir            string // dump 文件目录,默认 "logs"(相对工作目录)
	SlowWaitWarnMs     int    // 单次拿锁等待超过该值打 warn,默认 200ms
	LongHoldWarnMs     int    // 写锁单次持有超过该值打 warn,默认 1000ms
}

const dumpKeepCount = 10      // dump 文件最多保留份数
const dumpMaxBytes = 32 << 20 // 单次 goroutine dump 上限 32MB
const warnRateLimitMs = 5000  // 同一把锁的 slow/hold 日志限频窗口
const maxRegisteredLocks = 64 // 注册上限(防误用无界注册)

var cfg Config
var started atomic.Bool

// holderInfo 写锁持有者调用栈(Lock 时采集 PC,仅日志/快照时才解析符号)
type holderInfo struct {
	pcs [8]uintptr
	n   int
	at  int64 // unixMilli
}

// readerSite 读锁调用点计数:RLock/RUnlock 各按调用点 PC 记账,按函数聚合后
// 净持有(acquires-releases)> 0 的站点即"当前仍持读锁的调用点"--卡死时据此点名长持读者/泄漏点,
// 不依赖 goroutine id(Go 无公开 API),代价是跨函数配对(A 里 RLock,B 里 RUnlock)会错位,本仓无此写法
type readerSite struct {
	acquires      atomic.Int64
	releases      atomic.Int64
	lastAcquireAt atomic.Int64 // unixMilli
}

// TracedRWMutex 带观测的读写锁.零值可用;名字经 Register 赋予.
// 禁止复制(内含 sync.RWMutex),与 sync.RWMutex 同样按指针/字段内嵌使用.
type TracedRWMutex struct {
	mu   sync.RWMutex
	name atomic.Pointer[string]

	readers        atomic.Int64               // 当前活跃读者数(近似值)
	writerHeldAt   atomic.Int64               // 写锁持有起点 unixMilli,0=未持有
	writerPending  atomic.Int64               // 排队中的写者数
	writerWaitAt   atomic.Int64               // 本轮排队最早写者起点 unixMilli,0=无(连续排队时不随写者流转更新,仅显示参考,禁止作卡死身份判据)
	writerAcquired atomic.Int64               // 写锁获取次数单调计数:看门狗的进度信号,跨探针不变 = 写侧零进度(真卡死)
	holder         atomic.Pointer[holderInfo] // 当前写锁持有者栈

	acquireSites sync.Map // RLock 调用点 PC(uintptr) -> *readerSite
	releaseSites sync.Map // RUnlock 调用点 PC(uintptr) -> *readerSite(只用 acquires 字段计数)

	slowWaits  atomic.Int64 // 等待超阈值累计次数
	longHolds  atomic.Int64 // 写锁持有超阈值累计次数
	maxWaitMs  atomic.Int64
	maxHoldMs  atomic.Int64
	lastWarnAt atomic.Int64 // 日志限频
}

var registryMu sync.Mutex
var registry []*TracedRWMutex

// Register 命名并注册一把锁进看门狗巡检列表(幂等,重复注册忽略)
func Register(m *TracedRWMutex, name string) {
	m.name.Store(&name)
	registryMu.Lock()
	defer registryMu.Unlock()
	for _, r := range registry {
		if r == m {
			return
		}
	}
	if len(registry) >= maxRegisteredLocks {
		logger.L.Errorf("[LockWatch] register overflow, lock=%s ignored", name)
		return
	}
	registry = append(registry, m)
}

func (m *TracedRWMutex) lockName() string {
	if p := m.name.Load(); p != nil {
		return *p
	}
	return "unnamed"
}

func (m *TracedRWMutex) Lock() {
	start := time.Now().UnixMilli()
	m.writerPending.Add(1)
	m.writerWaitAt.CompareAndSwap(0, start)
	m.mu.Lock()
	if m.writerPending.Add(-1) == 0 {
		m.writerWaitAt.Store(0)
	}
	now := time.Now().UnixMilli()
	m.noteWait(now-start, "write")
	m.writerAcquired.Add(1)
	m.writerHeldAt.Store(now)
	h := &holderInfo{at: now}
	h.n = runtime.Callers(2, h.pcs[:])
	m.holder.Store(h)
}

func (m *TracedRWMutex) Unlock() {
	heldAt := m.writerHeldAt.Load()
	m.writerHeldAt.Store(0)
	h := m.holder.Load()
	m.holder.Store(nil)
	m.mu.Unlock()
	if heldAt > 0 {
		held := time.Now().UnixMilli() - heldAt
		updateMax(&m.maxHoldMs, held)
		// 阈值 <=0 = 未 Start(单测/工具进程),只记统计不打日志
		if cfg.LongHoldWarnMs > 0 && held >= int64(cfg.LongHoldWarnMs) {
			m.longHolds.Add(1)
			if m.warnAllowed() {
				logger.L.Warnf("[LockWatch] long hold: lock=%s holdMs=%d holder=%s", m.lockName(), held, formatHolder(h))
			}
		}
	}
}

func (m *TracedRWMutex) RLock() {
	start := time.Now().UnixMilli()
	m.mu.RLock()
	m.readers.Add(1)
	now := time.Now().UnixMilli()
	m.noteWait(now-start, "read")
	if pc, _, _, ok := runtime.Caller(1); ok {
		site := m.siteFor(&m.acquireSites, pc)
		site.acquires.Add(1)
		site.lastAcquireAt.Store(now)
	}
}

func (m *TracedRWMutex) RUnlock() {
	m.readers.Add(-1)
	m.mu.RUnlock()
	if pc, _, _, ok := runtime.Caller(1); ok {
		m.siteFor(&m.releaseSites, pc).acquires.Add(1)
	}
}

func (m *TracedRWMutex) siteFor(sites *sync.Map, pc uintptr) *readerSite {
	if v, ok := sites.Load(pc); ok {
		return v.(*readerSite)
	}
	v, _ := sites.LoadOrStore(pc, &readerSite{})
	return v.(*readerSite)
}

func (m *TracedRWMutex) TryLock() bool {
	ok := m.mu.TryLock()
	if ok {
		now := time.Now().UnixMilli()
		m.writerAcquired.Add(1)
		m.writerHeldAt.Store(now)
		h := &holderInfo{at: now}
		h.n = runtime.Callers(2, h.pcs[:])
		m.holder.Store(h)
	}
	return ok
}

func (m *TracedRWMutex) TryRLock() bool {
	ok := m.mu.TryRLock()
	if ok {
		m.readers.Add(1)
	}
	return ok
}

// noteWait 记录一次拿锁等待;超阈值限频打 warn(带等待者调用栈,定位"谁在被堵")
func (m *TracedRWMutex) noteWait(waitMs int64, mode string) {
	updateMax(&m.maxWaitMs, waitMs)
	// 阈值 <=0 = 未 Start(单测/工具进程),只记统计不打日志
	if cfg.SlowWaitWarnMs <= 0 || waitMs < int64(cfg.SlowWaitWarnMs) {
		return
	}
	m.slowWaits.Add(1)
	if !m.warnAllowed() {
		return
	}
	var pcs [8]uintptr
	n := runtime.Callers(3, pcs[:])
	logger.L.Warnf("[LockWatch] slow acquire: lock=%s mode=%s waitMs=%d readers=%d writerPending=%d waiter=%s",
		m.lockName(), mode, waitMs, m.readers.Load(), m.writerPending.Load(), formatPCs(pcs[:n]))
}

// warnAllowed 按锁 5s 限频(卡死泄洪时防日志风暴)
func (m *TracedRWMutex) warnAllowed() bool {
	now := time.Now().UnixMilli()
	last := m.lastWarnAt.Load()
	return now-last >= warnRateLimitMs && m.lastWarnAt.CompareAndSwap(last, now)
}

func updateMax(target *atomic.Int64, v int64) {
	for {
		old := target.Load()
		if v <= old || target.CompareAndSwap(old, v) {
			return
		}
	}
}

func formatHolder(h *holderInfo) string {
	if h == nil {
		return "-"
	}
	return formatPCs(h.pcs[:h.n])
}

// formatPCs 把 PC 列表解析成 "fn1@file:line < fn2@file:line" 形式(跳过 runtime/lockwatch 自身帧)
func formatPCs(pcs []uintptr) string {
	if len(pcs) == 0 {
		return "-"
	}
	frames := runtime.CallersFrames(pcs)
	parts := make([]string, 0, len(pcs))
	for {
		frame, more := frames.Next()
		fn := frame.Function
		if fn != "" && !strings.Contains(fn, "lockwatch.") {
			parts = append(parts, fmt.Sprintf("%s@%s:%d", trimPkgPath(fn), filepath.Base(frame.File), frame.Line))
		}
		if !more || len(parts) >= 4 {
			break
		}
	}
	if len(parts) == 0 {
		return "-"
	}
	return strings.Join(parts, " < ")
}

func trimPkgPath(fn string) string {
	if idx := strings.LastIndex(fn, "/"); idx >= 0 {
		return fn[idx+1:]
	}
	return fn
}

// resolvePCFunc 单 PC 解析成裁剪后的函数名(读锁站点按函数聚合,并剥 .deferwrap 后缀).
func resolvePCFunc(pc uintptr) string {
	fn := runtime.FuncForPC(pc)
	if fn == nil {
		return "unknown"
	}
	name := trimPkgPath(fn.Name())
	if idx := strings.LastIndex(name, ".deferwrap"); idx >= 0 && isDigits(name[idx+len(".deferwrap"):]) {
		name = name[:idx]
	}
	return name
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// suspectReaders 按函数聚合读锁净持有(该函数内 RLock 次数 - RUnlock 次数),净持有 > 0 即
// "此刻仍有未释放读锁的调用点"--卡死时据此点名长持读者;长期净增长 = RLock 泄漏点.
// lastAcquireAgo 是该站点最近一次拿锁距今时长,站点有并发流量时仅作近似参考
func (m *TracedRWMutex) suspectReaders(limit int) []string {
	type agg struct {
		net    int64
		lastAt int64
	}
	byFn := map[string]*agg{}
	m.acquireSites.Range(func(k, v interface{}) bool {
		site := v.(*readerSite)
		fn := resolvePCFunc(k.(uintptr))
		a := byFn[fn]
		if a == nil {
			a = &agg{}
			byFn[fn] = a
		}
		a.net += site.acquires.Load()
		if t := site.lastAcquireAt.Load(); t > a.lastAt {
			a.lastAt = t
		}
		return true
	})
	m.releaseSites.Range(func(k, v interface{}) bool {
		site := v.(*readerSite)
		fn := resolvePCFunc(k.(uintptr))
		a := byFn[fn]
		if a == nil {
			a = &agg{}
			byFn[fn] = a
		}
		a.net -= site.acquires.Load()
		return true
	})
	type suspect struct {
		fn  string
		agg *agg
	}
	suspects := make([]suspect, 0, 4)
	for fn, a := range byFn {
		if a.net > 0 {
			suspects = append(suspects, suspect{fn, a})
		}
	}
	sort.Slice(suspects, func(i, j int) bool { return suspects[i].agg.net > suspects[j].agg.net })
	if len(suspects) > limit {
		suspects = suspects[:limit]
	}
	now := time.Now().UnixMilli()
	result := make([]string, 0, len(suspects))
	for _, s := range suspects {
		result = append(result, fmt.Sprintf("%s net=%d lastAcquireAgoMs=%d", s.fn, s.agg.net, now-s.agg.lastAt))
	}
	return result
}

// ==================== 看门狗 ====================

// LockSnapshot 单把锁的实时状态(管理接口用)
type LockSnapshot struct {
	Name          string `json:"name"`
	Readers       int64  `json:"readers"`
	WriterHeldMs  int64  `json:"writerHeldMs"`  // 当前写锁已持有时长,0=未持有
	WriterPending int64  `json:"writerPending"` // 排队写者数
	WriterWaitMs  int64  `json:"writerWaitMs"`  // 最早 pending 写者已等待时长
	Holder        string `json:"holder"`        // 当前写锁持有者栈
	SlowWaits     int64  `json:"slowWaits"`
	LongHolds     int64  `json:"longHolds"`
	MaxWaitMs     int64  `json:"maxWaitMs"`
	MaxHoldMs     int64  `json:"maxHoldMs"`
	StalledSec    int64  `json:"stalledSec"` // 看门狗视角当前连续卡死秒数,0=健康
	// 嫌疑读者:按函数聚合的读锁净持有(>0)站点,卡死时即长持读者/泄漏点名单(数组必非 nil)
	SuspectReaders []string `json:"suspectReaders"`
}

// DumpInfo dump 文件信息(管理接口用)
type DumpInfo struct {
	File    string `json:"file"`
	SizeKB  int64  `json:"sizeKB"`
	ModTime string `json:"modTime"`
}

// stallState 单锁卡死观测:since=首次探针失败时刻,acquiredGen=当时写锁获取计数(进度信号用单调计数).
type stallState struct {
	since       int64
	acquiredGen int64
}

var stalledSince sync.Map // *TracedRWMutex -> *stallState
var lastDumpAt atomic.Int64

// Snapshot 全部注册锁的实时状态(数组必非 nil)
func Snapshot() []LockSnapshot {
	registryMu.Lock()
	locks := append([]*TracedRWMutex(nil), registry...)
	registryMu.Unlock()
	now := time.Now().UnixMilli()
	result := make([]LockSnapshot, 0, len(locks))
	for _, m := range locks {
		s := LockSnapshot{
			Name:           m.lockName(),
			Readers:        m.readers.Load(),
			WriterPending:  m.writerPending.Load(),
			Holder:         formatHolder(m.holder.Load()),
			SlowWaits:      m.slowWaits.Load(),
			LongHolds:      m.longHolds.Load(),
			MaxWaitMs:      m.maxWaitMs.Load(),
			MaxHoldMs:      m.maxHoldMs.Load(),
			SuspectReaders: m.suspectReaders(5),
		}
		if heldAt := m.writerHeldAt.Load(); heldAt > 0 {
			s.WriterHeldMs = now - heldAt
		}
		if waitAt := m.writerWaitAt.Load(); waitAt > 0 {
			s.WriterWaitMs = now - waitAt
		}
		if v, ok := stalledSince.Load(m); ok {
			// 与 STALL 告警同口径:未达 stall_warn_sec 的瞬时探针失败不对外报卡死(正常短写锁恰逢探针即触发,
			// 直接外显会让后台页几秒内闪红造成稳定误报--审查判例 2026-07-11)
			if stalled := (now - v.(*stallState).since) / 1000; stalled >= int64(cfg.StallWarnSec) && cfg.StallWarnSec > 0 {
				s.StalledSec = stalled
			}
		}
		result = append(result, s)
	}
	return result
}

// Dumps 列出现存 dump 文件(新到旧,数组必非 nil)
func Dumps() []DumpInfo {
	result := make([]DumpInfo, 0, dumpKeepCount)
	entries, err := os.ReadDir(cfg.DumpDir)
	if err != nil {
		return result
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasPrefix(e.Name(), "lock_stall_") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		result = append(result, DumpInfo{
			File:    filepath.Join(cfg.DumpDir, e.Name()),
			SizeKB:  info.Size() / 1024,
			ModTime: info.ModTime().Format("2006-01-02 15:04:05"),
		})
	}
	sort.Slice(result, func(i, j int) bool { return result[i].ModTime > result[j].ModTime })
	return result
}

// Start 启动看门狗(进程内一次;重复调用忽略)
func Start(c Config) {
	if !started.CompareAndSwap(false, true) {
		return
	}
	cfg = c
	if cfg.ProbeIntervalSec <= 0 {
		cfg.ProbeIntervalSec = 5
	}
	if cfg.StallWarnSec <= 0 {
		cfg.StallWarnSec = 15
	}
	if cfg.DumpAfterSec <= 0 {
		cfg.DumpAfterSec = 30
	}
	if cfg.DumpMinIntervalSec <= 0 {
		cfg.DumpMinIntervalSec = 120
	}
	if cfg.DumpDir == "" {
		cfg.DumpDir = "logs"
	}
	if cfg.SlowWaitWarnMs <= 0 {
		cfg.SlowWaitWarnMs = 200
	}
	if cfg.LongHoldWarnMs <= 0 {
		cfg.LongHoldWarnMs = 1000
	}
	logger.L.Infof("[LockWatch] watchdog started probeSec=%d stallWarnSec=%d dumpAfterSec=%d exitAfterSec=%d dumpDir=%s",
		cfg.ProbeIntervalSec, cfg.StallWarnSec, cfg.DumpAfterSec, cfg.ExitAfterSec, cfg.DumpDir)
	go watchLoop()
}

func watchLoop() {
	ticker := time.NewTicker(time.Duration(cfg.ProbeIntervalSec) * time.Second)
	defer ticker.Stop()
	for range ticker.C {
		registryMu.Lock()
		locks := append([]*TracedRWMutex(nil), registry...)
		registryMu.Unlock()
		for _, m := range locks {
			probeLock(m)
		}
	}
}

// probeLock 单锁探活:TryRLock 失败 = 写者持有或写者 pending(含"长持读者堵住 pending 写者"事故形态)
func probeLock(m *TracedRWMutex) {
	// 探针走裸 mu,不进 readers 计数与调用点记账(否则看门狗自身污染嫌疑读者统计)
	if m.mu.TryRLock() {
		m.mu.RUnlock()
		if v, ok := stalledSince.Load(m); ok {
			stalledSince.Delete(m)
			logger.L.Warnf("[LockWatch] stall recovered: lock=%s blockedSec=%d", m.lockName(), (time.Now().UnixMilli()-v.(*stallState).since)/1000)
		}
		return
	}
	now := time.Now().UnixMilli()
	curGen := m.writerAcquired.Load()
	v, loaded := stalledSince.LoadOrStore(m, &stallState{since: now, acquiredGen: curGen})
	if !loaded {
		return
	}
	st := v.(*stallState)
	// 进度核对:探针失败期间只要有任何写者成功拿过锁(获取计数递增),说明锁在正常流转,
	// 只是探针恰逢忙窗--重置计时.计数跨探针不变 = 写侧零进度(写者持锁不放 / pending 写者
	// 排不到 = 被长持读者堵死),才累计卡死.结构性消除"健康忙锁被累计到 ExitAfterSec 误杀进程"
	if curGen != st.acquiredGen {
		stalledSince.Store(m, &stallState{since: now, acquiredGen: curGen})
		return
	}
	stalledSec := (now - st.since) / 1000
	if stalledSec < int64(cfg.StallWarnSec) {
		return
	}
	var heldMs, waitMs int64
	if heldAt := m.writerHeldAt.Load(); heldAt > 0 {
		heldMs = now - heldAt
	}
	if waitAt := m.writerWaitAt.Load(); waitAt > 0 {
		waitMs = now - waitAt
	}
	logger.L.Errorf("[LockWatch] STALL: lock=%s blockedSec=%d readers=%d writerHeldMs=%d writerPending=%d writerWaitMs=%d holder=%s suspectReaders=%s",
		m.lockName(), stalledSec, m.readers.Load(), heldMs, m.writerPending.Load(), waitMs, formatHolder(m.holder.Load()), strings.Join(m.suspectReaders(5), " | "))
	if stalledSec >= int64(cfg.DumpAfterSec) && now-lastDumpAt.Load() >= int64(cfg.DumpMinIntervalSec)*1000 {
		lastDumpAt.Store(now)
		dumpGoroutines(m, stalledSec)
	}
	if cfg.ExitAfterSec > 0 && stalledSec >= int64(cfg.ExitAfterSec) {
		// 卡死超硬阈值(且全程同一阻塞者身份):取证已落盘,主动退出交给 systemd 拉起(把数小时冻结收敛成一次重启闪断)
		dumpGoroutines(m, stalledSec)
		logger.L.Errorf("[LockWatch] EXIT: lock=%s blockedSec=%d >= exitAfterSec=%d, exiting for systemd restart", m.lockName(), stalledSec, cfg.ExitAfterSec)
		_ = logger.L.Sync()
		os.Exit(2)
	}
}

// dumpGoroutines 全量 goroutine 栈落盘(含被堵读写者与真正的持锁者),失败降级打进错误日志前 64KB.
// 头部带嫌疑读者名单(按函数聚合的读锁净持有站点)--先按名单锁定函数,再到栈堆里找该函数的 goroutine,避免数千栈大海捞针
func dumpGoroutines(m *TracedRWMutex, stalledSec int64) {
	lockName := m.lockName()
	buf := make([]byte, 1<<20)
	for {
		n := runtime.Stack(buf, true)
		if n < len(buf) {
			buf = buf[:n]
			break
		}
		if len(buf) >= dumpMaxBytes {
			buf = buf[:len(buf)-1]
			break
		}
		buf = make([]byte, len(buf)*2)
	}
	header := fmt.Sprintf("lock=%s stalledSec=%d time=%s goroutines=%d\nsuspectReaders(净持有读锁的调用函数,先查这些): %s\n\n",
		lockName, stalledSec, time.Now().Format("2006-01-02T15:04:05-07:00"), runtime.NumGoroutine(), strings.Join(m.suspectReaders(10), " | "))
	if err := os.MkdirAll(cfg.DumpDir, 0o777); err == nil {
		file := filepath.Join(cfg.DumpDir, fmt.Sprintf("lock_stall_%s_%s.txt", sanitizeName(lockName), time.Now().Format("20060102_150405")))
		if werr := os.WriteFile(file, append([]byte(header), buf...), 0o666); werr == nil {
			logger.L.Errorf("[LockWatch] goroutine dump written: file=%s sizeKB=%d", file, (len(header)+len(buf))/1024)
			pruneDumps()
			return
		}
	}
	limit := len(buf)
	if limit > 64<<10 {
		limit = 64 << 10
	}
	logger.L.Errorf("[LockWatch] goroutine dump (file write failed, first %dKB):\n%s%s", limit/1024, header, string(buf[:limit]))
}

func sanitizeName(name string) string {
	return strings.Map(func(r rune) rune {
		if r == '.' || r == '/' || r == ' ' {
			return '_'
		}
		return r
	}, name)
}

// pruneDumps 只保留最近 dumpKeepCount 份 dump
func pruneDumps() {
	dumps := Dumps()
	for i := dumpKeepCount; i < len(dumps); i++ {
		if err := os.Remove(dumps[i].File); err != nil {
			logger.L.Warnf("[LockWatch] prune dump failed file=%s err=%v", dumps[i].File, err)
		}
	}
}
