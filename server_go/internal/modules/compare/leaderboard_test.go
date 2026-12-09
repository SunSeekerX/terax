package compare

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"terax_server/internal/core/contract"
	"terax_server/internal/core/host"
)

func TestLeaderboardAccumulatorKeepsBoundedGlobalTop(t *testing.T) {
	const count, limit = 100001, 17
	ranking := newLeaderboardAccumulator("cores", limit)
	for start := 0; start < count; start += 1000 {
		end := start + 1000
		if end > count {
			end = count
		}
		batch := make([]contract.EffectiveHardwareItem, 0, end-start)
		for i := start; i < end; i++ {
			batch = append(batch, contract.EffectiveHardwareItem{
				Slug: fmt.Sprintf("cpu_%06d", i), Category: "desktop_cpu", TierScore: float64(count - i),
				Specs: map[string]any{"cores": i + 1},
			})
		}
		if err := ranking.visit(batch); err != nil {
			t.Fatal(err)
		}
		if len(ranking.entries) > limit {
			t.Fatalf("accumulator retained %d rows beyond limit %d", len(ranking.entries), limit)
		}
	}
	rows, total := ranking.result()
	if total != count || len(rows) != limit || ranking.scannedTotal != count {
		t.Fatalf("full scan totals lost: total=%d scanned=%d kept=%d", total, ranking.scannedTotal, len(rows))
	}
	for i, row := range rows {
		if row.Rank != i+1 || row.Item.Slug != fmt.Sprintf("cpu_%06d", count-1-i) || row.MetricValue != float64(count-i) {
			t.Fatalf("wrong global rank %d: %+v", i, row)
		}
	}
}

func TestLeaderboardAccumulatorPositiveTotalsAndTies(t *testing.T) {
	cases := []struct {
		name      string
		items     []contract.EffectiveHardwareItem
		limit     int
		wantTotal int64
		want      []string
	}{
		{name: "empty", limit: 5},
		{name: "zero_limit", items: []contract.EffectiveHardwareItem{{Slug: "a", TierScore: 2}}, limit: 0, wantTotal: 1},
		{name: "all_zero", items: []contract.EffectiveHardwareItem{{Slug: "b"}, {Slug: "a"}}, limit: 5, wantTotal: 2, want: []string{"a", "b"}},
		{name: "positive_only", items: []contract.EffectiveHardwareItem{{Slug: "zero"}, {Slug: "positive", TierScore: 3}, {Slug: "negative", TierScore: -1}}, limit: 5, wantTotal: 1, want: []string{"positive"}},
		{name: "stable_tie", items: []contract.EffectiveHardwareItem{{Slug: "c", TierScore: 2}, {Slug: "b", TierScore: 2}, {Slug: "a", TierScore: 2}}, limit: 2, wantTotal: 3, want: []string{"a", "b"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ranking := newLeaderboardAccumulator("tier_score", tc.limit)
			if err := ranking.visit(tc.items); err != nil {
				t.Fatal(err)
			}
			rows, total := ranking.result()
			if rows == nil || total != tc.wantTotal || len(rows) != len(tc.want) {
				t.Fatalf("unexpected result: total=%d rows=%+v", total, rows)
			}
			for i, slug := range tc.want {
				if rows[i].Item.Slug != slug || rows[i].Rank != i+1 {
					t.Fatalf("unexpected row %d: %+v", i, rows[i])
				}
			}
		})
	}

	// 与完整排序核对混合指标值/评分/slug平局，避免堆比较方向错误。
	var all []leaderboardRankEntry
	ranking := newLeaderboardAccumulator("cores", 31)
	for i := 0; i < 173; i++ {
		item := contract.EffectiveHardwareItem{Slug: fmt.Sprintf("cpu_%03d", 172-i), Category: "desktop_cpu", TierScore: float64(i % 7), Specs: map[string]any{"cores": i % 13}}
		if err := ranking.visit([]contract.EffectiveHardwareItem{item}); err != nil {
			t.Fatal(err)
		}
		all = append(all, leaderboardRankEntry{MetricValue: float64(i % 13), Item: item})
	}
	sort.Slice(all, func(i, j int) bool {
		if all[i].MetricValue != all[j].MetricValue {
			return all[i].MetricValue > all[j].MetricValue
		}
		if all[i].Item.TierScore != all[j].Item.TierScore {
			return all[i].Item.TierScore > all[j].Item.TierScore
		}
		return all[i].Item.Slug < all[j].Item.Slug
	})
	rows, _ := ranking.result()
	for i := range rows {
		if rows[i].Item.Slug != all[i].Item.Slug {
			t.Fatalf("heap/full-sort mismatch at %d: %s != %s", i, rows[i].Item.Slug, all[i].Item.Slug)
		}
	}
}

func leaderboardTestRouter(t *testing.T, catalog contract.CatalogQueryPort) (*gin.Engine, *Module, *host.Host) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	router := gin.New()
	h := host.New(nil, nil, "", router.Group("/api"), nil)
	if err := host.ProvideService[contract.CatalogQueryPort](h.Services, catalog); err != nil {
		t.Fatal(err)
	}
	module := New()
	if err := h.RegisterModules(module); err != nil {
		t.Fatal(err)
	}
	return router, module, h
}

func TestLeaderboardRejectsInvalidQueryWithoutScanning(t *testing.T) {
	stub := &stubLeaderboardCatalog{}
	router, _, _ := leaderboardTestRouter(t, stub)
	for _, query := range []string{
		"category=server_cpu&metric=not_a_metric",
		"category=not_a_category&metric=tier_score",
		"category=server_cpu&metric=" + strings.Repeat("x", 65),
		"category=" + strings.Repeat("x", 65) + "&metric=tier_score",
	} {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/terax/leaderboard?"+query, nil))
		if response.Code != http.StatusBadRequest {
			t.Fatalf("invalid query returned %d: %s", response.Code, response.Body.String())
		}
	}
	if stub.calls != 0 || stub.listCalls != 0 {
		t.Fatalf("invalid query reached storage: snapshot=%d offset=%d", stub.calls, stub.listCalls)
	}
	for _, category := range []string{"gpu", "cpu", "mobile_soc"} {
		if err := validateLeaderboardQuery(category, "tier_score"); err != nil {
			t.Fatalf("legacy category alias rejected: %s: %v", category, err)
		}
	}
}

type catalogWithoutSnapshot struct{ contract.CatalogQueryPort }

func TestCompareRequiresSnapshotCapability(t *testing.T) {
	h := host.New(nil, nil, "", nil, nil)
	port := catalogWithoutSnapshot{CatalogQueryPort: &stubLeaderboardCatalog{}}
	if err := host.ProvideService[contract.CatalogQueryPort](h.Services, port); err != nil {
		t.Fatal(err)
	}
	if err := h.RegisterModules(New()); err == nil || !strings.Contains(err.Error(), "CatalogSnapshotQueryPort") {
		t.Fatalf("missing snapshot capability was not rejected: %v", err)
	}
}

func TestLeaderboardScanFailureReturnsNoPartialRanking(t *testing.T) {
	stub := &stubLeaderboardCatalog{items: []contract.EffectiveHardwareItem{{Slug: "partial", Category: "desktop_cpu", TierScore: 100}}, scanErr: errors.New("snapshot scan failed")}
	router, module, _ := leaderboardTestRouter(t, stub)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/terax/leaderboard?category=desktop_cpu", nil))
	if response.Code != http.StatusInternalServerError || strings.Contains(response.Body.String(), `"list"`) || len(module.cache) != 0 {
		t.Fatalf("partial scan leaked a successful/cached ranking: code=%d body=%s cache=%d", response.Code, response.Body.String(), len(module.cache))
	}
}

func TestLeaderboardUsesOneSnapshotDuringConcurrentCatalogUpdate(t *testing.T) {
	items := make([]contract.EffectiveHardwareItem, 4000)
	for i := range items {
		cores := 8
		if i == 1999 {
			cores = 512
		}
		items[i] = contract.EffectiveHardwareItem{Slug: fmt.Sprintf("cpu_%04d", i), Category: "desktop_cpu", TierScore: float64(4000 - i), Specs: map[string]any{"cores": cores}}
	}
	stub := &stubLeaderboardCatalog{items: items}
	router, _, h := leaderboardTestRouter(t, stub)
	changed := false
	stub.afterBatch = func(batch int) {
		if batch != 0 || changed {
			return
		}
		changed = true
		stub.mu.Lock()
		stub.items = append([]contract.EffectiveHardwareItem{{Slug: "new_winner", Category: "desktop_cpu", TierScore: 5000, Specs: map[string]any{"cores": 1024}}}, stub.items...)
		stub.mu.Unlock()
		host.Publish(context.Background(), h.Events, contract.HardwareCatalogUpdatedEvent{Reason: "test_snapshot_update"})
	}
	for request, expectedTotal := range []int64{4000, 4001} {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/terax/leaderboard?category=desktop_cpu&metric=cores&limit=1000", nil))
		var body struct {
			Data struct {
				Total int64                  `json:"total"`
				List  []leaderboardRankEntry `json:"list"`
			} `json:"data"`
		}
		if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if response.Code != http.StatusOK || body.Data.Total != expectedTotal || len(body.Data.List) != 1000 {
			t.Fatalf("request %d got inconsistent snapshot: status=%d total=%d rows=%d", request, response.Code, body.Data.Total, len(body.Data.List))
		}
		wantWinner := "cpu_1999"
		if request == 1 {
			wantWinner = "new_winner"
		}
		if body.Data.List[0].Item.Slug != wantWinner {
			t.Fatalf("request %d winner=%s", request, body.Data.List[0].Item.Slug)
		}
		seen := map[string]bool{}
		for _, row := range body.Data.List {
			if seen[row.Item.Slug] {
				t.Fatalf("duplicate ranked SKU: %s", row.Item.Slug)
			}
			seen[row.Item.Slug] = true
		}
	}
	if stub.calls != 2 || stub.listCalls != 0 {
		t.Fatalf("unexpected calls: snapshot=%d offset=%d", stub.calls, stub.listCalls)
	}
}
