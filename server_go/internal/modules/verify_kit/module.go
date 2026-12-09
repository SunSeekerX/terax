package verify_kit

import (
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"

	"terax_server/internal/base"
	"terax_server/internal/core/contract"
	"terax_server/internal/core/host"
	"terax_server/internal/drivers/calculators/sn_decode"
	"terax_server/pkg/response"
)

type Module struct {
	catalog contract.CatalogQueryPort
}

func New() *Module { return &Module{} }

func (m *Module) ID() string { return "verify_kit" }

func (m *Module) Register(h *host.Host) error {
	port, ok := host.UseService[contract.CatalogQueryPort](h.Services)
	if !ok {
		return fmt.Errorf("verify_kit: CatalogQueryPort not registered")
	}
	m.catalog = port
	if h.PublicAPI != nil {
		g := h.PublicAPI.Group("/terax/verify")
		g.GET("/sn-rules", base.PublicRateLimit("verify_rules", 120, 60), m.handleListRules)
		g.POST("/sn-decode", base.PublicRateLimit("verify_kit", 60, 60), base.PublicBodyLimit(base.DefaultPublicMaxBodyBytes), m.handleDecode)
		g.GET("/mod-gallery", base.PublicRateLimit("verify_kit", 60, 60), m.handleModGallery)
	}
	return nil
}

func (m *Module) handleListRules(c *gin.Context) {
	rules, err := m.catalog.ListSNRules(c.Request.Context(), c.Query("brand"))
	if err != nil {
		response.Internal(c, "读取 SN 解码规则失败", err)
		return
	}
	response.Ok(c, gin.H{"list": rules})
}

func (m *Module) handleDecode(c *gin.Context) {
	var req struct {
		Brand        string `json:"brand"`
		SerialNumber string `json:"serialNumber" binding:"required"`
	}
	if !base.BindPublicJSON(c, &req) {
		return
	}
	req.Brand = strings.TrimSpace(req.Brand)
	req.SerialNumber = strings.TrimSpace(req.SerialNumber)
	if utf8.RuneCountInString(req.Brand) > 64 || req.SerialNumber == "" || utf8.RuneCountInString(req.SerialNumber) > 128 {
		response.FailCode(c, http.StatusBadRequest, "invalid brand or serialNumber")
		return
	}
	rules, err := m.catalog.ListSNRules(c.Request.Context(), req.Brand)
	if err != nil {
		response.Internal(c, "读取 SN 解码规则失败", err)
		return
	}
	res := sn_decode.Decode(req.Brand, req.SerialNumber, rules, time.Now().UTC())
	response.Ok(c, res)
}

func (m *Module) handleModGallery(c *gin.Context) {
	modOnly := true
	items, total, err := m.catalog.ListEffective(c.Request.Context(), contract.CatalogFilter{
		ModdedOnly: &modOnly, Page: 1, PageSize: 200,
	})
	if err != nil {
		response.Internal(c, "读取魔改图鉴失败", err)
		return
	}
	slim := make([]contract.EffectiveHardwareItem, len(items))
	copy(slim, items)
	for i := range slim {
		slim[i].BaseSpecs = nil
		slim[i].RawExtras = nil
	}
	response.Ok(c, gin.H{"list": slim, "total": total})
}
