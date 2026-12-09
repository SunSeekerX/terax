package logger

import (
	"sync"
	"time"
)

// 通用日志折叠器:同 sig 60s 窗口只出首条,其余累加,tick 出汇总;对齐 NestJS log_aggregator.ts.
const (
	// aggWindow 折叠窗口;改这里必须同步改 aggSummaryFormat 里的 window= 文案
	aggWindow = 60 * time.Second
	// aggTick 后台汇总扫描间隔
	aggTick = 30 * time.Second
	// aggMaxBuckets 桶数硬上限;超限的新签名原样透传,宁可多打也绝不静默丢告警
	aggMaxBuckets = 512
	// aggSummaryFormat 汇总行格式,两端逐字一致;count 是窗口内总次数(含首条原样输出的那一条)
	aggSummaryFormat = "[LogAgg] sig=%s window=60s count=%d"
)

// aggBucket 单签名的当前窗口计数
type aggBucket struct {
	windowAt time.Time
	count    int
}

var (
	aggMu      sync.Mutex
	aggBuckets = make(map[string]*aggBucket)
	aggOnce    sync.Once
)

// AggWarnf 折叠式 warn:走与 L.Warnf 同一 warn 输出通道,窗口内重复签名只累加不刷盘
func AggWarnf(sig string, format string, args ...interface{}) {
	aggOnce.Do(func() { go aggTickLoop() })
	now := time.Now()
	aggMu.Lock()
	bucket := aggBuckets[sig]
	if bucket == nil {
		if len(aggBuckets) >= aggMaxBuckets {
			aggMu.Unlock()
			L.Warnf(format, args...)
			return
		}
		aggBuckets[sig] = &aggBucket{windowAt: now, count: 1}
		aggMu.Unlock()
		L.Warnf(format, args...)
		return
	}
	if now.Sub(bucket.windowAt) < aggWindow {
		bucket.count++
		aggMu.Unlock()
		return
	}
	// 窗口翻页:先结清上一窗口再开新窗口,否则高频签名的计数在 tick 扫到之前就被覆盖丢掉
	prevCount := bucket.count
	bucket.windowAt = now
	bucket.count = 1
	aggMu.Unlock()
	if prevCount > 1 {
		L.Warnf(aggSummaryFormat, sig, prevCount)
	}
	L.Warnf(format, args...)
}

// aggTickLoop 后台常驻汇总 goroutine,进程内唯一(首次 AggWarnf 惰性启动,未用到折叠器的二进制不起)
func aggTickLoop() {
	ticker := time.NewTicker(aggTick)
	defer ticker.Stop()
	for range ticker.C {
		aggFlushOnce()
	}
}

// aggFlushOnce 扫描已结束窗口:count>1 输出汇总行,随后删桶(窗口结束即清,map 天然有界)
// recover 兜底:常驻后台 goroutine 不是 relay 热路径,panic 会杀进程;每 tick 各自 recover 保证循环不被一次异常终结
func aggFlushOnce() {
	defer func() {
		if r := recover(); r != nil {
			L.Errorf("[LogAgg] flush panic: %v", r)
		}
	}()
	now := time.Now()
	type aggSummary struct {
		sig   string
		count int
	}
	var pending []aggSummary
	aggMu.Lock()
	for sig, bucket := range aggBuckets {
		if now.Sub(bucket.windowAt) < aggWindow {
			continue
		}
		if bucket.count > 1 {
			pending = append(pending, aggSummary{sig: sig, count: bucket.count})
		}
		delete(aggBuckets, sig)
	}
	aggMu.Unlock()
	// 日志输出放锁外(临界区禁止 I/O)
	for _, item := range pending {
		L.Warnf(aggSummaryFormat, item.sig, item.count)
	}
}
