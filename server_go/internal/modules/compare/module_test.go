package compare

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"

	"terax_server/internal/core/contract"
	"terax_server/internal/core/host"
	_ "terax_server/internal/drivers/categories/all"
	catreg "terax_server/internal/drivers/categories/contract"
)

type stubLeaderboardCatalog struct {
	mu         sync.Mutex
	items      []contract.EffectiveHardwareItem
	calls      int
	listCalls  int
	onQuery    func(f contract.CatalogFilter)
	afterBatch func(int)
	scanErr    error
}

func (s *stubLeaderboardCatalog) GetEffectiveBySlug(_ context.Context, _ string) (*contract.EffectiveHardwareItem, error) {
	return nil, nil
}
func (s *stubLeaderboardCatalog) GetEffectiveBySlugs(_ context.Context, _ []string) ([]contract.EffectiveHardwareItem, error) {
	return nil, nil
}
func (s *stubLeaderboardCatalog) ListEffective(_ context.Context, f contract.CatalogFilter) ([]contract.EffectiveHardwareItem, int64, error) {
	s.mu.Lock()
	s.listCalls++
	s.mu.Unlock()
	return nil, 0, fmt.Errorf("unexpected OFFSET lookup")
}
func (s *stubLeaderboardCatalog) ScanEffective(ctx context.Context, f contract.CatalogFilter, visit func([]contract.EffectiveHardwareItem) error) (int64, error) {
	s.mu.Lock()
	s.calls++
	all := make([]contract.EffectiveHardwareItem, 0, len(s.items))
	categories := catreg.ExpandCategoryKeys(f.Category)
	for _, it := range s.items {
		matches := f.Category == ""
		for _, category := range categories {
			matches = matches || it.Category == category
		}
		if matches {
			all = append(all, it)
		}
	}
	s.mu.Unlock()
	if s.onQuery != nil {
		s.onQuery(f)
	}
	for start := 0; start < len(all); start += 1000 {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		end := start + 1000
		if end > len(all) {
			end = len(all)
		}
		if err := visit(all[start:end]); err != nil {
			return 0, err
		}
		if s.afterBatch != nil {
			s.afterBatch(start / 1000)
		}
		if s.scanErr != nil {
			return 0, s.scanErr
		}
	}
	return int64(len(all)), nil
}
func (s *stubLeaderboardCatalog) ListAIModels(_ context.Context, _ string) ([]contract.AIModelProfile, error) {
	return nil, nil
}
func (s *stubLeaderboardCatalog) GetAIModelBySlug(_ context.Context, _ string) (*contract.AIModelProfile, error) {
	return nil, nil
}
func (s *stubLeaderboardCatalog) ListGames(_ context.Context, _ string) ([]contract.GameProfile, error) {
	return nil, nil
}
func (s *stubLeaderboardCatalog) GetGameBySlug(_ context.Context, _ string) (*contract.GameProfile, error) {
	return nil, nil
}
func (s *stubLeaderboardCatalog) ListSNRules(_ context.Context, _ string) ([]contract.SNRule, error) {
	return nil, nil
}

func TestLeaderboardCachesInvalidatesAndCapsLimit(t *testing.T) {
	gin.SetMode(gin.TestMode)
	items := make([]contract.EffectiveHardwareItem, 1200)
	for i := range items {
		items[i] = contract.EffectiveHardwareItem{
			Slug:        fmt.Sprintf("gpu_%04d", i),
			Category:    "desktop_gpu",
			DisplayName: fmt.Sprintf("GPU %d", i),
			TierScore:   float64(1200 - i),
		}
	}
	stub := &stubLeaderboardCatalog{items: items}

	r := gin.New()
	pub := r.Group("/api")
	h := host.New(nil, nil, "", pub, nil)
	if err := host.ProvideService[contract.CatalogQueryPort](h.Services, stub); err != nil {
		t.Fatal(err)
	}
	if err := h.RegisterModules(New()); err != nil {
		t.Fatal(err)
	}

	reqOnce := func(q string) (int, int) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/terax/leaderboard?"+q, nil)
		r.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("leaderboard expected 200, got %d (%s)", w.Code, w.Body.String())
		}
		var body struct {
			Data struct {
				Total int   `json:"total"`
				List  []any `json:"list"`
			} `json:"data"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		return body.Data.Total, len(body.Data.List)
	}

	// 首次请求返回封顶 maxLeaderboardItems (1000) 条，并命中缓存
	total1, n1 := reqOnce("category=desktop_gpu&metric=tier_score")
	if total1 != 1200 || n1 != maxLeaderboardItems {
		t.Fatalf("expected total=1200 capped list=%d, got total=%d list=%d", maxLeaderboardItems, total1, n1)
	}
	// 第二次同键请求命中缓存，不再查底层 CatalogQueryPort
	_, _ = reqOnce("category=desktop_gpu&metric=tier_score")
	if stub.calls != 1 {
		t.Fatalf("expected second leaderboard request to hit cache (calls=1), got calls=%d", stub.calls)
	}
	// 发布目录变更事件后缓存自动失效
	host.Publish(context.Background(), h.Events, contract.HardwareCatalogUpdatedEvent{Reason: "test_invalidate"})
	_, _ = reqOnce("category=desktop_gpu&metric=tier_score")
	if stub.calls != 2 {
		t.Fatalf("expected cache invalidation on HardwareCatalogUpdatedEvent (calls=2), got calls=%d", stub.calls)
	}
	// 显式 limit 参数生效且不允许突破上限
	_, nSmall := reqOnce("category=desktop_gpu&metric=tier_score&limit=15")
	if nSmall != 15 {
		t.Fatalf("expected limit=15 to return 15 rows, got %d", nSmall)
	}
}

func TestLeaderboardFullCategorySortStaleRaceAndKeyIsolation(t *testing.T) {
	gin.SetMode(gin.TestMode)

	// 1. 第 50001 项原评分最低但核心数最高，不能被旧扫描上限截断。
	items := make([]contract.EffectiveHardwareItem, 50001)
	for i := 0; i < 50000; i++ {
		items[i] = contract.EffectiveHardwareItem{
			Slug:        fmt.Sprintf("cpu_%04d", i),
			Category:    "desktop_cpu",
			DisplayName: fmt.Sprintf("CPU %d", i),
			TierScore:   float64(50000 - i),
			Specs:       map[string]any{"cores": 8.0},
		}
	}
	items[50000] = contract.EffectiveHardwareItem{
		Slug:        "cpu_many_cores_winner",
		Category:    "desktop_cpu",
		DisplayName: "Threadripper 128C",
		TierScore:   0,
		Specs:       map[string]any{"cores": 128.0},
	}

	stub := &stubLeaderboardCatalog{items: items}
	r := gin.New()
	pub := r.Group("/api")
	h := host.New(nil, nil, "", pub, nil)
	if err := host.ProvideService[contract.CatalogQueryPort](h.Services, stub); err != nil {
		t.Fatal(err)
	}
	if err := h.RegisterModules(New()); err != nil {
		t.Fatal(err)
	}

	{
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/terax/leaderboard?category=desktop_cpu&metric=cores&limit=5", nil)
		r.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("leaderboard cores expected 200, got %d", w.Code)
		}
		var env struct {
			Data struct {
				Total int `json:"total"`
				List  []struct {
					MetricValue float64 `json:"metricValue"`
					Item        struct {
						Slug string `json:"slug"`
					} `json:"item"`
				} `json:"list"`
			} `json:"data"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil {
			t.Fatal(err)
		}
		if env.Data.Total != 50001 || len(env.Data.List) != 5 || env.Data.List[0].Item.Slug != "cpu_many_cores_winner" || env.Data.List[0].MetricValue != 128 {
			t.Fatalf("expected full total=50001 and #1 cpu_many_cores_winner(128), got total=%d top=%+v", env.Data.Total, env.Data.List[0])
		}
	}

	// 2. 不存在的品类与指标在读取目录前拒绝，不为任意输入执行全量扫描。
	{
		calls := stub.calls
		w1 := httptest.NewRecorder()
		r.ServeHTTP(w1, httptest.NewRequest(http.MethodGet, "/api/terax/leaderboard?category=desktop_cpu%7Ccores&metric=tier_score&limit=5", nil))
		w2 := httptest.NewRecorder()
		r.ServeHTTP(w2, httptest.NewRequest(http.MethodGet, "/api/terax/leaderboard?category=desktop_cpu&metric=cores%7Ctier_score&limit=5", nil))
		if w1.Code != http.StatusBadRequest || w2.Code != http.StatusBadRequest || stub.calls != calls || stub.listCalls != 0 {
			t.Fatalf("invalid query accessed catalog: status=%d/%d scan=%d->%d offset=%d", w1.Code, w2.Code, calls, stub.calls, stub.listCalls)
		}
	}

	// 3. 缓存失效并发回填防污染：读旧数据期间发生更新事件，旧请求返回后不得把旧结果写回缓存
	staleStub := &stubLeaderboardCatalog{
		items: []contract.EffectiveHardwareItem{
			{Slug: "old_gpu", Category: "desktop_gpu", DisplayName: "Old GPU", TierScore: 100},
		},
	}
	r2 := gin.New()
	pub2 := r2.Group("/api")
	h2 := host.New(nil, nil, "", pub2, nil)
	if err := host.ProvideService[contract.CatalogQueryPort](h2.Services, staleStub); err != nil {
		t.Fatal(err)
	}
	if err := h2.RegisterModules(New()); err != nil {
		t.Fatal(err)
	}
	// 在第一次读取过程中触发数据更新与缓存失效事件
	triggered := false
	staleStub.onQuery = func(_ contract.CatalogFilter) {
		if triggered {
			return
		}
		triggered = true
		staleStub.mu.Lock()
		staleStub.items = []contract.EffectiveHardwareItem{
			{Slug: "new_gpu", Category: "desktop_gpu", DisplayName: "New GPU", TierScore: 999},
		}
		staleStub.mu.Unlock()
		host.Publish(context.Background(), h2.Events, contract.HardwareCatalogUpdatedEvent{Reason: "concurrent_update"})
	}
	// 请求 A 触发更新并完成（但不得回写旧结果到缓存）
	wA := httptest.NewRecorder()
	r2.ServeHTTP(wA, httptest.NewRequest(http.MethodGet, "/api/terax/leaderboard?category=desktop_gpu&metric=tier_score&limit=5", nil))
	// 紧随其后的请求 B 必须拿到新数据 new_gpu，而非请求 A 的旧数据
	wB := httptest.NewRecorder()
	r2.ServeHTTP(wB, httptest.NewRequest(http.MethodGet, "/api/terax/leaderboard?category=desktop_gpu&metric=tier_score&limit=5", nil))
	var envB struct {
		Data struct {
			List []struct {
				Item struct {
					Slug string `json:"slug"`
				} `json:"item"`
			} `json:"list"`
		} `json:"data"`
	}
	if err := json.Unmarshal(wB.Body.Bytes(), &envB); err != nil {
		t.Fatal(err)
	}
	if len(envB.Data.List) != 1 || envB.Data.List[0].Item.Slug != "new_gpu" {
		t.Fatalf("stale write-back poisoned leaderboard cache: got %+v", envB.Data.List)
	}
}
