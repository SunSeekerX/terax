package ai_lab

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"terax_server/internal/core/contract"
	"terax_server/internal/core/host"
	"terax_server/pkg/httpfixture"
)

type stubAICatalog struct {
	batchCalls int
	singleCall int
}

func (s *stubAICatalog) GetEffectiveBySlug(_ context.Context, _ string) (*contract.EffectiveHardwareItem, error) {
	s.singleCall++
	return nil, fmt.Errorf("unexpected single lookup")
}
func (s *stubAICatalog) GetEffectiveBySlugs(_ context.Context, slugs []string) ([]contract.EffectiveHardwareItem, error) {
	s.batchCalls++
	out := make([]contract.EffectiveHardwareItem, 0, len(slugs))
	for _, sl := range slugs {
		out = append(out, contract.EffectiveHardwareItem{
			Slug:        sl,
			Category:    "desktop_gpu",
			DisplayName: "RTX 4090",
			TDPWatts:    450,
			Specs:       map[string]any{"vram_gb": 24.0, "memory_bandwidth_gbs": 1008.0, "fp16_tflops": 165.2},
		})
	}
	return out, nil
}
func (s *stubAICatalog) ListEffective(_ context.Context, _ contract.CatalogFilter) ([]contract.EffectiveHardwareItem, int64, error) {
	return nil, 0, nil
}
func (s *stubAICatalog) ListAIModels(_ context.Context, _ string) ([]contract.AIModelProfile, error) {
	return nil, nil
}
func (s *stubAICatalog) GetAIModelBySlug(_ context.Context, slug string) (*contract.AIModelProfile, error) {
	return &contract.AIModelProfile{
		Slug: slug, Name: "Qwen3-32B", TaskType: "llm",
		ParamsBillions: 32.8, ActiveBillions: 32.8, NumLayers: 64, NumKVHeads: 8, HeadDim: 128, DefaultContext: 8192,
	}, nil
}
func (s *stubAICatalog) ListGames(_ context.Context, _ string) ([]contract.GameProfile, error) {
	return nil, nil
}
func (s *stubAICatalog) GetGameBySlug(_ context.Context, _ string) (*contract.GameProfile, error) {
	return nil, nil
}
func (s *stubAICatalog) ListSNRules(_ context.Context, _ string) ([]contract.SNRule, error) {
	return nil, nil
}

func TestAILabBatchLookupAndDeviceSlotCap(t *testing.T) {
	gin.SetMode(gin.TestMode)
	stub := &stubAICatalog{}
	r := gin.New()
	pub := r.Group("/api")
	h := host.New(nil, nil, "", pub, nil)
	if err := host.ProvideService[contract.CatalogQueryPort](h.Services, stub); err != nil {
		t.Fatal(err)
	}
	if err := h.RegisterModules(New()); err != nil {
		t.Fatal(err)
	}

	post := func(payload any) *httptest.ResponseRecorder {
		raw, _ := json.Marshal(payload)
		req := httptest.NewRequest(http.MethodPost, "/api/terax/ai/llm/estimate", bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(httpfixture.WithReadDeadline(w), req)
		return w
	}

	respCode := func(w *httptest.ResponseRecorder) int {
		var env struct {
			Code int `json:"code"`
		}
		_ = json.Unmarshal(w.Body.Bytes(), &env)
		return env.Code
	}

	// 超过 16 组设备拒绝 code=400
	tooMany := make([]map[string]any, 17)
	for i := range tooMany {
		tooMany[i] = map[string]any{"slug": "rtx_4090_24g", "count": 1}
	}
	if w := post(map[string]any{"devices": tooMany, "modelSlug": "qwen3_32b"}); respCode(w) != http.StatusBadRequest {
		t.Fatalf("17 device slots expected business code 400, got http=%d body=%s", w.Code, w.Body.String())
	}

	// 正常多卡请求走批量查库（零 N+1）
	w := post(map[string]any{
		"devices":   []map[string]any{{"slug": "rtx_4090_24g", "count": 2}, {"slug": "rtx_4090_48g", "count": 1}},
		"modelSlug": "qwen3_32b",
		"quant":     "q4_k_m",
	})
	if w.Code != http.StatusOK || respCode(w) != http.StatusOK {
		t.Fatalf("valid LLM estimate expected 200, got http=%d body=%s", w.Code, w.Body.String())
	}
	if stub.batchCalls != 1 || stub.singleCall != 0 {
		t.Fatalf("expected 1 batch lookup and 0 single lookups, got batch=%d single=%d", stub.batchCalls, stub.singleCall)
	}

	// 43 字合法中文 slug（129 字节）应被按字符数校验正常放行；129 字则被拒绝
	zhOK := strings.Repeat("卡", 43)
	if w := post(map[string]any{
		"devices":   []map[string]any{{"slug": zhOK, "count": 1}},
		"modelSlug": "qwen3_32b",
		"quant":     "q4_k_m",
	}); w.Code != http.StatusOK || respCode(w) != http.StatusOK {
		t.Fatalf("43-rune Chinese device slug expected 200, got http=%d body=%s", w.Code, w.Body.String())
	}
	zhTooLong := strings.Repeat("卡", 129)
	if w := post(map[string]any{
		"devices":   []map[string]any{{"slug": zhTooLong, "count": 1}},
		"modelSlug": "qwen3_32b",
	}); respCode(w) != http.StatusBadRequest {
		t.Fatalf("129-rune slug expected business code 400, got http=%d body=%s", w.Code, w.Body.String())
	}

	// 8 MiB 无用字段大请求体必须在 JSON 解码前直接拦截并返回 HTTP 413
	bigPayload := []byte(`{"devices":[{"slug":"rtx_4090_24g","count":1}],"modelSlug":"qwen3_32b","junk":"` + strings.Repeat("Z", 8<<20) + `"}`)
	reqBig := httptest.NewRequest(http.MethodPost, "/api/terax/ai/llm/estimate", bytes.NewReader(bigPayload))
	reqBig.Header.Set("Content-Type", "application/json")
	wBig := httptest.NewRecorder()
	r.ServeHTTP(wBig, reqBig)
	if wBig.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("8 MiB ai_lab payload expected 413, got %d", wBig.Code)
	}
}
