package compare

import (
	"container/heap"
	"fmt"
	"math"
	"sort"
	"unicode/utf8"

	"terax_server/internal/core/contract"
	catreg "terax_server/internal/drivers/categories/contract"
)

const maxLeaderboardQueryRunes = 64

func validateLeaderboardQuery(category, metric string) error {
	if !utf8.ValidString(category) || utf8.RuneCountInString(category) > maxLeaderboardQueryRunes {
		return fmt.Errorf("invalid leaderboard category length")
	}
	if !utf8.ValidString(metric) || utf8.RuneCountInString(metric) > maxLeaderboardQueryRunes {
		return fmt.Errorf("invalid leaderboard metric length")
	}
	driver, ok := catreg.Get(category)
	if !ok {
		return fmt.Errorf("unsupported leaderboard category %q", category)
	}
	for _, supported := range driver.Meta().LeaderboardMetrics {
		if supported.Key == metric {
			return nil
		}
	}
	return fmt.Errorf("unsupported leaderboard metric %q for category %q", metric, category)
}

type leaderboardRankEntry struct {
	Rank           int                            `json:"rank"`
	MetricValue    float64                        `json:"metricValue"`
	MetricKey      string                         `json:"metricKey"`
	Item           contract.EffectiveHardwareItem `json:"item"`
	DerivedMetrics map[string]float64             `json:"derivedMetrics"`
}

func betterLeaderboardEntry(a, b leaderboardRankEntry) bool {
	if a.MetricValue != b.MetricValue {
		return a.MetricValue > b.MetricValue
	}
	if a.Item.TierScore != b.Item.TierScore {
		return a.Item.TierScore > b.Item.TierScore
	}
	return a.Item.Slug < b.Item.Slug
}

// 最差的已保留条目放在堆顶，扫描期间只保留 limit 个完整视图。
type leaderboardHeap []leaderboardRankEntry

func (h leaderboardHeap) Len() int           { return len(h) }
func (h leaderboardHeap) Less(i, j int) bool { return betterLeaderboardEntry(h[j], h[i]) }
func (h leaderboardHeap) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }
func (h *leaderboardHeap) Push(value any)    { *h = append(*h, value.(leaderboardRankEntry)) }
func (h *leaderboardHeap) Pop() any {
	last := len(*h) - 1
	value := (*h)[last]
	(*h)[last] = leaderboardRankEntry{}
	*h = (*h)[:last]
	return value
}

type leaderboardAccumulator struct {
	metric        string
	limit         int
	entries       leaderboardHeap
	scannedTotal  int64
	positiveTotal int64
}

func newLeaderboardAccumulator(metric string, limit int) *leaderboardAccumulator {
	if limit < 0 {
		limit = 0
	}
	return &leaderboardAccumulator{metric: metric, limit: limit, entries: make(leaderboardHeap, 0, limit)}
}

func (a *leaderboardAccumulator) visit(items []contract.EffectiveHardwareItem) error {
	for _, item := range items {
		var derived map[string]float64
		if driver, ok := catreg.Get(item.Category); ok {
			derived = driver.ComputeDerivedMetrics(&item)
		}
		value := item.TierScore
		if a.metric != "tier_score" {
			value = derived[a.metric]
		} else if value <= 0 {
			value = deriveFallbackTierScore(item.Benchmarks)
		}
		if math.IsNaN(value) || math.IsInf(value, 0) {
			return fmt.Errorf("non-finite leaderboard metric for %q", item.Slug)
		}
		a.scannedTotal++
		if value > 0 {
			a.positiveTotal++
		}
		if a.limit == 0 {
			continue
		}
		item.BaseSpecs = nil
		item.RawExtras = nil
		entry := leaderboardRankEntry{MetricValue: value, MetricKey: a.metric, Item: item, DerivedMetrics: derived}
		if len(a.entries) < a.limit {
			heap.Push(&a.entries, entry)
		} else if betterLeaderboardEntry(entry, a.entries[0]) {
			a.entries[0] = entry
			heap.Fix(&a.entries, 0)
		}
	}
	return nil
}

func (a *leaderboardAccumulator) result() ([]leaderboardRankEntry, int64) {
	total := a.scannedTotal
	if a.positiveTotal > 0 {
		total = a.positiveTotal
	}
	rows := make([]leaderboardRankEntry, 0, len(a.entries))
	for _, entry := range a.entries {
		if a.positiveTotal == 0 || entry.MetricValue > 0 {
			rows = append(rows, entry)
		}
	}
	sort.Slice(rows, func(i, j int) bool { return betterLeaderboardEntry(rows[i], rows[j]) })
	for i := range rows {
		rows[i].Rank = i + 1
	}
	return rows, total
}
