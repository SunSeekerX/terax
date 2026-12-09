package video_lab

import (
	"fmt"

	"github.com/gin-gonic/gin"

	"terax_server/internal/base"
	"terax_server/internal/core/contract"
	"terax_server/internal/core/host"
	"terax_server/internal/drivers/calculators/video_codec"
	"terax_server/pkg/response"
)

type Module struct {
	catalog contract.CatalogQueryPort
}

func New() *Module { return &Module{} }

func (m *Module) ID() string { return "video_lab" }

func (m *Module) Register(h *host.Host) error {
	port, ok := host.UseService[contract.CatalogQueryPort](h.Services)
	if !ok {
		return fmt.Errorf("video_lab: CatalogQueryPort not registered")
	}
	m.catalog = port
	if h.PublicAPI != nil {
		h.PublicAPI.POST("/terax/video/codecs", base.PublicRateLimit("video_codecs", 90, 60), base.PublicBodyLimit(base.DefaultPublicMaxBodyBytes), m.handleCodecs)
	}
	return nil
}

func (m *Module) handleCodecs(c *gin.Context) {
	var req struct {
		GPUSlug string `json:"gpuSlug"`
		CPUSlug string `json:"cpuSlug"`
	}
	if !base.BindPublicJSON(c, &req) {
		return
	}
	var gpu, cpu *contract.EffectiveHardwareItem
	if req.GPUSlug != "" {
		gpu, _ = m.catalog.GetEffectiveBySlug(c.Request.Context(), req.GPUSlug)
	}
	if req.CPUSlug != "" {
		cpu, _ = m.catalog.GetEffectiveBySlug(c.Request.Context(), req.CPUSlug)
	}
	response.Ok(c, video_codec.Evaluate(gpu, cpu))
}
