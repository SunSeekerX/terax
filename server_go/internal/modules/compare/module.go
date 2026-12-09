package compare

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"

	"terax_server/internal/base"
	"terax_server/internal/core/contract"
	"terax_server/internal/core/host"
	catreg "terax_server/internal/drivers/categories/contract"
	"terax_server/pkg/response"
)

const (
	maxLeaderboardItems = 1000
	leaderboardCacheTTL = 60 * time.Second
	leaderboardCacheMax = 64
)

type leaderboardCacheKey struct {
	category string
	metric   string
}

type leaderboardCacheEntry struct {
	rows        []leaderboardRankEntry
	totalScored int64
	expiresAt   time.Time
}

type Module struct {
	catalog  contract.CatalogQueryPort
	snapshot contract.CatalogSnapshotQueryPort
	cacheMu  sync.RWMutex
	cacheGen atomic.Uint64
	cache    map[leaderboardCacheKey]leaderboardCacheEntry
}

func New() *Module { return &Module{cache: make(map[leaderboardCacheKey]leaderboardCacheEntry)} }

func (m *Module) ID() string { return "compare" }

func (m *Module) cacheGet(key leaderboardCacheKey) (leaderboardCacheEntry, bool) {
	m.cacheMu.RLock()
	ent, ok := m.cache[key]
	m.cacheMu.RUnlock()
	if !ok || time.Now().After(ent.expiresAt) {
		return leaderboardCacheEntry{}, false
	}
	return ent, true
}

func (m *Module) cacheSet(key leaderboardCacheKey, rows []leaderboardRankEntry, totalScored int64, gen uint64) {
	m.cacheMu.Lock()
	defer m.cacheMu.Unlock()
	// 防止缓存失效后，失效前启动的慢请求把旧数据重新写回缓存
	if m.cacheGen.Load() != gen {
		return
	}
	if m.cache == nil {
		m.cache = make(map[leaderboardCacheKey]leaderboardCacheEntry)
	}
	if len(m.cache) >= leaderboardCacheMax {
		now := time.Now()
		for k, v := range m.cache {
			if now.After(v.expiresAt) {
				delete(m.cache, k)
			}
		}
		if len(m.cache) >= leaderboardCacheMax {
			m.cache = make(map[leaderboardCacheKey]leaderboardCacheEntry)
		}
	}
	m.cache[key] = leaderboardCacheEntry{rows: rows, totalScored: totalScored, expiresAt: time.Now().Add(leaderboardCacheTTL)}
}

func (m *Module) invalidateCache() {
	m.cacheMu.Lock()
	m.cacheGen.Add(1)
	m.cache = make(map[leaderboardCacheKey]leaderboardCacheEntry)
	m.cacheMu.Unlock()
}

func (m *Module) Register(h *host.Host) error {
	port, ok := host.UseService[contract.CatalogQueryPort](h.Services)
	if !ok {
		return fmt.Errorf("compare: CatalogQueryPort not registered")
	}
	snapshot, ok := port.(contract.CatalogSnapshotQueryPort)
	if !ok {
		return fmt.Errorf("compare: catalog does not implement CatalogSnapshotQueryPort")
	}
	m.catalog = port
	m.snapshot = snapshot
	if h.Events != nil {
		host.Subscribe(h.Events, func(_ context.Context, _ contract.HardwareCatalogUpdatedEvent) {
			m.invalidateCache()
		})
	}
	if h.PublicAPI != nil {
		g := h.PublicAPI.Group("/terax")
		g.POST("/compare", base.PublicRateLimit("compare_items", 90, 60), base.PublicBodyLimit(base.DefaultPublicMaxBodyBytes), m.handleCompare)
		g.GET("/leaderboard", base.PublicRateLimit("compare_leaderboard", 60, 60), m.handleLeaderboard)
	}
	return nil
}

func (m *Module) handleCompare(c *gin.Context) {
	var req struct {
		Slugs []string `json:"slugs" binding:"required,min=2,max=6"`
	}
	if !base.BindPublicJSON(c, &req) {
		return
	}
	for i := range req.Slugs {
		sl := strings.TrimSpace(req.Slugs[i])
		if sl == "" || utf8.RuneCountInString(sl) > 128 {
			response.FailCode(c, http.StatusBadRequest, "invalid item slug")
			return
		}
		req.Slugs[i] = sl
	}
	items, err := m.catalog.GetEffectiveBySlugs(c.Request.Context(), req.Slugs)
	if err != nil {
		response.Internal(c, "查询对比硬件信息失败", err)
		return
	}
	type compareItem struct {
		Item           contract.EffectiveHardwareItem `json:"item"`
		DerivedMetrics map[string]float64             `json:"derivedMetrics"`
	}
	out := make([]compareItem, 0, len(items))
	for i := range items {
		var derived map[string]float64
		if drv, ok := catreg.Get(items[i].Category); ok {
			derived = drv.ComputeDerivedMetrics(&items[i])
		}
		out = append(out, compareItem{Item: items[i], DerivedMetrics: derived})
	}
	response.Ok(c, gin.H{"items": out})
}

func (m *Module) handleLeaderboard(c *gin.Context) {
	category := strings.TrimSpace(c.Query("category"))
	if category == "" {
		category = "desktop_gpu"
	}
	metric := strings.TrimSpace(c.Query("metric"))
	if metric == "" {
		metric = "tier_score"
	}
	if err := validateLeaderboardQuery(category, metric); err != nil {
		response.FailStatus(c, http.StatusBadRequest, http.StatusBadRequest, err.Error())
		return
	}
	limit, _ := strconv.Atoi(strings.TrimSpace(c.Query("limit")))
	if limit <= 0 || limit > maxLeaderboardItems {
		limit = maxLeaderboardItems
	}
	cacheKey := leaderboardCacheKey{category: category, metric: metric}
	if cached, ok := m.cacheGet(cacheKey); ok {
		out := cached.rows
		if len(out) > limit {
			out = out[:limit]
		}
		response.Ok(c, gin.H{"category": category, "metric": metric, "total": cached.totalScored, "list": out})
		return
	}
	gen := m.cacheGen.Load()
	ranking := newLeaderboardAccumulator(metric, maxLeaderboardItems)
	scannedTotal, err := m.snapshot.ScanEffective(c.Request.Context(), contract.CatalogFilter{Category: category}, ranking.visit)
	if err != nil {
		response.Internal(c, "读取硬件天梯榜失败", err)
		return
	}
	if scannedTotal != ranking.scannedTotal {
		response.FailStatus(c, http.StatusInternalServerError, http.StatusInternalServerError, "硬件快照正在更新，请稍后重试")
		return
	}
	rows, totalScored := ranking.result()
	m.cacheSet(cacheKey, rows, totalScored, gen)
	out := rows
	if len(out) > limit {
		out = out[:limit]
	}
	response.Ok(c, gin.H{"category": category, "metric": metric, "total": totalScored, "list": out})
}

// deriveFallbackTierScore 使用已收录的 PassMark / Cinebench / Geekbench 实测跑分为未标定 tier_score 的 CPU/SoC 换算等比天梯分。
func deriveFallbackTierScore(bms []contract.BenchmarkRec) float64 {
	var pmMulti, cb24Multi, gb6Multi float64
	for _, b := range bms {
		if b.Score <= 0 {
			continue
		}
		switch b.Suite {
		case "passmark_cpu_mark":
			if b.Score > pmMulti {
				pmMulti = b.Score
			}
		case "cinebench_r24_multi", "cb24_multi":
			if b.Score > cb24Multi {
				cb24Multi = b.Score
			}
		case "geekbench6_multi", "geekbench_6_multi":
			if b.Score > gb6Multi {
				gb6Multi = b.Score
			}
		}
	}
	if pmMulti > 0 {
		return math.Round((pmMulti/205.0)*10) / 10
	}
	if cb24Multi > 0 {
		return math.Round((cb24Multi*0.145)*10) / 10
	}
	if gb6Multi > 0 {
		return math.Round((gb6Multi*0.0155)*10) / 10
	}
	return 0
}
