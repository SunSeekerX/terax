package gaming

import (
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"

	"terax_server/internal/base"
	"terax_server/internal/core/contract"
	"terax_server/internal/core/host"
	calc "terax_server/internal/drivers/calculators/gaming"
	"terax_server/pkg/response"
)

type Module struct {
	catalog contract.CatalogQueryPort
}

func New() *Module { return &Module{} }

func (m *Module) ID() string { return "gaming" }

func (m *Module) Register(h *host.Host) error {
	port, ok := host.UseService[contract.CatalogQueryPort](h.Services)
	if !ok {
		return fmt.Errorf("gaming: CatalogQueryPort not registered")
	}
	m.catalog = port
	if h.PublicAPI != nil {
		g := h.PublicAPI.Group("/terax/gaming")
		g.GET("/games", base.PublicRateLimit("gaming_list", 120, 60), m.handleListGames)
		g.POST("/estimate", base.PublicRateLimit("gaming_est", 90, 60), base.PublicBodyLimit(base.DefaultPublicMaxBodyBytes), m.handleEstimate)
	}
	return nil
}

func (m *Module) handleListGames(c *gin.Context) {
	list, err := m.catalog.ListGames(c.Request.Context(), c.Query("platform"))
	if err != nil {
		response.Internal(c, "读取游戏基准列表失败", err)
		return
	}
	response.Ok(c, gin.H{"list": list})
}

func (m *Module) handleEstimate(c *gin.Context) {
	var req struct {
		GPUSlug       string `json:"gpuSlug"`
		CPUSlug       string `json:"cpuSlug"`
		MobileSoCSlug string `json:"mobileSocSlug"`
		GameSlug      string `json:"gameSlug" binding:"required"`
		Resolution    string `json:"resolution"`
		Upscale       string `json:"upscale"`
		FrameGen      bool   `json:"frameGen"`
		PowerMode     string `json:"powerMode"`
	}
	if !base.BindPublicJSON(c, &req) {
		return
	}
	game, err := m.catalog.GetGameBySlug(c.Request.Context(), req.GameSlug)
	if err != nil {
		response.FailCode(c, http.StatusNotFound, "game not found")
		return
	}
	var gpu, cpu, soc *contract.EffectiveHardwareItem
	if req.GPUSlug != "" {
		gpu, err = m.catalog.GetEffectiveBySlug(c.Request.Context(), req.GPUSlug)
		if err != nil {
			response.FailCode(c, http.StatusNotFound, "gpu not found")
			return
		}
	}
	if req.CPUSlug != "" {
		cpu, _ = m.catalog.GetEffectiveBySlug(c.Request.Context(), req.CPUSlug)
	}
	if req.MobileSoCSlug != "" {
		soc, err = m.catalog.GetEffectiveBySlug(c.Request.Context(), req.MobileSoCSlug)
		if err != nil {
			response.FailCode(c, http.StatusNotFound, "mobile soc not found")
			return
		}
	}
	res, err := calc.Evaluate(calc.Input{
		GPU: gpu, CPU: cpu, MobileSoC: soc, Game: *game,
		Resolution: req.Resolution, Upscale: req.Upscale,
		FrameGen: req.FrameGen, PowerMode: req.PowerMode,
	})
	if err != nil {
		response.FailCode(c, http.StatusBadRequest, err.Error())
		return
	}
	response.Ok(c, res)
}
