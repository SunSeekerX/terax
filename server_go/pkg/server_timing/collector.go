// Package server_timing 采集请求内 DB/redis/外部依赖耗时,渲染 Server-Timing 响应头(仅 Admin UI 请求).
// 并发安全(单请求内多 goroutine 记录);区间取并集算 blocked,total-blocked=app(应用自身耗时,扣除等 IO).
package server_timing

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	HeaderName    = "Server-Timing"
	AdminUIHeader = "X-Admin-UI-Request"
	// UserUIHeader 用户端采集头:带此头开启采集,发头门另按鉴权态把关
	UserUIHeader     = "X-User-UI-Request"
	MetricDatabase   = "db"
	MetricRedis      = "redis"
	dependencyPrefix = "dep_"

	maxMetricNameLength = 48
	maxIntervals        = 2048
	maxHeaderLength     = 4096
)

type contextKey struct{}

type interval struct {
	start time.Time
	end   time.Time
}

type metric struct {
	count     int64
	intervals []interval
}

// Collector 存请求内计时样本,并发安全
type Collector struct {
	startedAt time.Time

	mu      sync.Mutex
	metrics map[string]*metric
}

// New 创建 collector,总耗时从 startedAt 起算
func New(startedAt time.Time) *Collector {
	if startedAt.IsZero() {
		startedAt = time.Now()
	}
	return &Collector{startedAt: startedAt, metrics: make(map[string]*metric)}
}

// WithCollector 把 collector 挂到 context
func WithCollector(ctx context.Context, c *Collector) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	if c == nil {
		return ctx
	}
	return context.WithValue(ctx, contextKey{}, c)
}

// FromContext 取请求计时 collector
func FromContext(ctx context.Context) (*Collector, bool) {
	if ctx == nil {
		return nil, false
	}
	c, ok := ctx.Value(contextKey{}).(*Collector)
	return c, ok && c != nil
}

// Active 该请求是否开启计时采集
func Active(ctx context.Context) bool { _, ok := FromContext(ctx); return ok }

// Record 记录一段完成区间 + 操作计数
func Record(ctx context.Context, name string, startedAt, endedAt time.Time, count int) {
	if c, ok := FromContext(ctx); ok {
		c.Record(name, startedAt, endedAt, count)
	}
}

// Record 直接向 collector 记一段区间
func (c *Collector) Record(name string, startedAt, endedAt time.Time, count int) {
	if count <= 0 {
		count = 1
	}
	c.record(name, startedAt, endedAt, count)
}

func (c *Collector) record(name string, startedAt, endedAt time.Time, count int) {
	name = normalizeMetricName(name)
	if c == nil || name == "" || startedAt.IsZero() || endedAt.Before(startedAt) {
		return
	}
	if count < 0 {
		count = 0
	}
	c.mu.Lock()
	m := c.metrics[name]
	if m == nil {
		m = &metric{}
		c.metrics[name] = m
	}
	m.count += int64(count)
	if len(m.intervals) < maxIntervals {
		m.intervals = append(m.intervals, interval{start: startedAt, end: endedAt})
	}
	c.mu.Unlock()
}

// Observe 开始一个 metric span,返回幂等结束函数
func Observe(ctx context.Context, name string) func() {
	c, ok := FromContext(ctx)
	name = normalizeMetricName(name)
	if !ok || name == "" {
		return func() {}
	}
	startedAt := time.Now()
	var once sync.Once
	return func() { once.Do(func() { c.Record(name, startedAt, time.Now(), 1) }) }
}

// RecordDependency 记一段外部依赖完成区间
func RecordDependency(ctx context.Context, module string, startedAt, endedAt time.Time) {
	Record(ctx, dependencyMetricName(module), startedAt, endedAt, 1)
}

// HeaderValue 渲染有界,确定性的 Server-Timing 头(context 版)
func HeaderValue(ctx context.Context, endedAt time.Time, cacheStatus string) string {
	c, ok := FromContext(ctx)
	if !ok {
		return ""
	}
	return c.HeaderValue(endedAt, cacheStatus)
}

// HeaderValue 渲染有界,确定性的 Server-Timing 头
func (c *Collector) HeaderValue(endedAt time.Time, cacheStatus string) string {
	if c == nil {
		return ""
	}
	if endedAt.IsZero() {
		endedAt = time.Now()
	}
	if endedAt.Before(c.startedAt) {
		endedAt = c.startedAt
	}

	c.mu.Lock()
	metrics := make(map[string]metric, len(c.metrics))
	allIntervals := make([]interval, 0)
	depIntervals := make([]interval, 0)
	var depCount int64
	for name, src := range c.metrics {
		copied := metric{count: src.count, intervals: append([]interval(nil), src.intervals...)}
		metrics[name] = copied
		allIntervals = append(allIntervals, copied.intervals...)
		if strings.HasPrefix(name, dependencyPrefix) {
			depIntervals = append(depIntervals, copied.intervals...)
			depCount += copied.count
		}
	}
	c.mu.Unlock()

	total := endedAt.Sub(c.startedAt)
	blocked := unionDuration(allIntervals, c.startedAt, endedAt)
	app := total - blocked
	if app < 0 {
		app = 0
	}

	cacheStatus = normalizeCacheStatus(cacheStatus)
	if cacheStatus == "" {
		cacheStatus = "bypass"
	}

	db := metrics[MetricDatabase]
	rd := metrics[MetricRedis]
	parts := []string{
		"total;dur=" + formatDuration(total),
		"app;dur=" + formatDuration(app),
		fmt.Sprintf("db;dur=%s;desc=\"queries=%d\"", formatDuration(unionDuration(db.intervals, c.startedAt, endedAt)), db.count),
		fmt.Sprintf("redis;dur=%s;desc=\"commands=%d\"", formatDuration(unionDuration(rd.intervals, c.startedAt, endedAt)), rd.count),
		"cache;desc=\"" + cacheStatus + "\"",
		fmt.Sprintf("deps;dur=%s;desc=\"calls=%d\"", formatDuration(unionDuration(depIntervals, c.startedAt, endedAt)), depCount),
	}

	depNames := make([]string, 0)
	for name := range metrics {
		if strings.HasPrefix(name, dependencyPrefix) {
			depNames = append(depNames, name)
		}
	}
	sort.Strings(depNames)
	for _, name := range depNames {
		m := metrics[name]
		part := fmt.Sprintf("%s;dur=%s;desc=\"calls=%d\"", name, formatDuration(unionDuration(m.intervals, c.startedAt, endedAt)), m.count)
		if len(strings.Join(append(parts, part), ", ")) > maxHeaderLength {
			break
		}
		parts = append(parts, part)
	}
	return strings.Join(parts, ", ")
}

func dependencyMetricName(module string) string {
	module = normalizeMetricName(module)
	module = strings.TrimPrefix(module, dependencyPrefix)
	if module == "" {
		module = "http"
	}
	return dependencyPrefix + module
}

func normalizeMetricName(name string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "" {
		return ""
	}
	var b strings.Builder
	b.Grow(min(len(name), maxMetricNameLength))
	for _, r := range name {
		if b.Len() >= maxMetricNameLength {
			break
		}
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '_' || r == '-':
			b.WriteByte('_')
		}
	}
	return strings.Trim(b.String(), "_")
}

func normalizeCacheStatus(status string) string {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "hit":
		return "hit"
	case "miss":
		return "miss"
	case "bypass":
		return "bypass"
	default:
		return ""
	}
}

func unionDuration(intervals []interval, lower, upper time.Time) time.Duration {
	if len(intervals) == 0 || !upper.After(lower) {
		return 0
	}
	norm := make([]interval, 0, len(intervals))
	for _, it := range intervals {
		s, e := it.start, it.end
		if s.Before(lower) {
			s = lower
		}
		if e.After(upper) {
			e = upper
		}
		if e.After(s) {
			norm = append(norm, interval{start: s, end: e})
		}
	}
	if len(norm) == 0 {
		return 0
	}
	sort.Slice(norm, func(i, j int) bool { return norm[i].start.Before(norm[j].start) })
	curStart, curEnd := norm[0].start, norm[0].end
	var total time.Duration
	for _, it := range norm[1:] {
		if !it.start.After(curEnd) {
			if it.end.After(curEnd) {
				curEnd = it.end
			}
			continue
		}
		total += curEnd.Sub(curStart)
		curStart, curEnd = it.start, it.end
	}
	total += curEnd.Sub(curStart)
	return total
}

func formatDuration(v time.Duration) string {
	if v < 0 {
		v = 0
	}
	return strconv.FormatFloat(float64(v)/float64(time.Millisecond), 'f', 1, 64)
}
