package ai_lab

import (
	"fmt"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"

	"terax_server/internal/base"
	"terax_server/internal/core/contract"
	"terax_server/internal/core/host"
	"terax_server/internal/drivers/calculators/ai_llm"
	"terax_server/internal/drivers/calculators/ai_media"
	"terax_server/pkg/response"
)

const (
	maxAIDeviceSlots = 16
	maxAIDeviceCount = 64
)

type Module struct {
	catalog contract.CatalogQueryPort
}

func New() *Module { return &Module{} }

func (m *Module) ID() string { return "ai_lab" }

func (m *Module) Register(h *host.Host) error {
	port, ok := host.UseService[contract.CatalogQueryPort](h.Services)
	if !ok {
		return fmt.Errorf("ai_lab: CatalogQueryPort not registered")
	}
	m.catalog = port
	if h.PublicAPI != nil {
		g := h.PublicAPI.Group("/terax/ai")
		g.GET("/models", base.PublicRateLimit("ai_lab_models", 120, 60), m.handleListModels)
		g.POST("/llm/estimate", base.PublicRateLimit("ai_lab_est", 90, 60), base.PublicBodyLimit(base.DefaultPublicMaxBodyBytes), m.handleLLMEstimate)
		g.POST("/media/estimate", base.PublicRateLimit("ai_lab_est", 90, 60), base.PublicBodyLimit(base.DefaultPublicMaxBodyBytes), m.handleMediaEstimate)
	}
	return nil
}

func (m *Module) handleListModels(c *gin.Context) {
	list, err := m.catalog.ListAIModels(c.Request.Context(), c.Query("taskType"))
	if err != nil {
		response.Internal(c, "读取 AI 模型列表失败", err)
		return
	}
	response.Ok(c, gin.H{"list": list})
}

func (m *Module) handleLLMEstimate(c *gin.Context) {
	var req struct {
		Devices []struct {
			Slug  string `json:"slug" binding:"required"`
			Count int    `json:"count"`
		} `json:"devices" binding:"required,min=1"`
		ModelSlug  string `json:"modelSlug" binding:"required"`
		Quant      string `json:"quant"`
		ContextLen int    `json:"contextLen"`
		BatchSize  int    `json:"batchSize"`
		KVQuant    string `json:"kvQuant"`
	}
	if !base.BindPublicJSON(c, &req) {
		return
	}
	if len(req.Devices) > maxAIDeviceSlots {
		response.FailCode(c, http.StatusBadRequest, fmt.Sprintf("单次模拟最多支持 %d 组设备", maxAIDeviceSlots))
		return
	}
	req.ModelSlug = strings.TrimSpace(req.ModelSlug)
	if req.ModelSlug == "" || utf8.RuneCountInString(req.ModelSlug) > 128 {
		response.FailCode(c, http.StatusBadRequest, "invalid model slug")
		return
	}
	model, err := m.catalog.GetAIModelBySlug(c.Request.Context(), req.ModelSlug)
	if err != nil {
		response.FailCode(c, http.StatusNotFound, "AI model not found: "+req.ModelSlug)
		return
	}
	slugs := make([]string, 0, len(req.Devices))
	seen := make(map[string]struct{}, len(req.Devices))
	for _, d := range req.Devices {
		sl := strings.TrimSpace(d.Slug)
		if sl == "" || utf8.RuneCountInString(sl) > 128 {
			response.FailCode(c, http.StatusBadRequest, "invalid device slug")
			return
		}
		if _, dup := seen[sl]; !dup {
			seen[sl] = struct{}{}
			slugs = append(slugs, sl)
		}
	}
	items, err := m.catalog.GetEffectiveBySlugs(c.Request.Context(), slugs)
	if err != nil {
		response.Internal(c, "查询硬件参数失败", err)
		return
	}
	bySlug := make(map[string]contract.EffectiveHardwareItem, len(items))
	for _, it := range items {
		bySlug[it.Slug] = it
	}
	slots := make([]ai_llm.DeviceSlot, 0, len(req.Devices))
	for _, d := range req.Devices {
		sl := strings.TrimSpace(d.Slug)
		item, ok := bySlug[sl]
		if !ok {
			response.FailCode(c, http.StatusNotFound, "device not found: "+sl)
			return
		}
		cnt := d.Count
		if cnt <= 0 {
			cnt = 1
		} else if cnt > maxAIDeviceCount {
			cnt = maxAIDeviceCount
		}
		slots = append(slots, ai_llm.DeviceSlot{Item: item, Count: cnt})
	}
	res, err := ai_llm.Evaluate(ai_llm.Input{
		Devices: slots, Model: *model, Quant: req.Quant,
		ContextLen: req.ContextLen, BatchSize: req.BatchSize, KVQuant: req.KVQuant,
	})
	if err != nil {
		response.FailCode(c, http.StatusBadRequest, err.Error())
		return
	}
	response.Ok(c, res)
}

func (m *Module) handleMediaEstimate(c *gin.Context) {
	var req struct {
		DeviceSlug string `json:"deviceSlug" binding:"required"`
		ModelSlug  string `json:"modelSlug" binding:"required"`
		Quant      string `json:"quant"`
		Steps      int    `json:"steps"`
	}
	if !base.BindPublicJSON(c, &req) {
		return
	}
	req.DeviceSlug = strings.TrimSpace(req.DeviceSlug)
	req.ModelSlug = strings.TrimSpace(req.ModelSlug)
	if req.DeviceSlug == "" || utf8.RuneCountInString(req.DeviceSlug) > 128 || req.ModelSlug == "" || utf8.RuneCountInString(req.ModelSlug) > 128 {
		response.FailCode(c, http.StatusBadRequest, "invalid device or model slug")
		return
	}
	dev, err := m.catalog.GetEffectiveBySlug(c.Request.Context(), req.DeviceSlug)
	if err != nil {
		response.FailCode(c, http.StatusNotFound, "device not found")
		return
	}
	model, err := m.catalog.GetAIModelBySlug(c.Request.Context(), req.ModelSlug)
	if err != nil {
		response.FailCode(c, http.StatusNotFound, "model not found")
		return
	}
	res, err := ai_media.Evaluate(ai_media.Input{
		Device: *dev, Model: *model, Quant: req.Quant, Steps: req.Steps,
	})
	if err != nil {
		response.FailCode(c, http.StatusBadRequest, err.Error())
		return
	}
	response.Ok(c, res)
}
