package pc_builder

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"terax_server/internal/base"
	"terax_server/internal/core/contract"
	"terax_server/internal/core/host"
	"terax_server/internal/drivers/calculators/compat_power"
	"terax_server/pkg/response"
)

const (
	maxPCBuildParts      = 32
	maxPartCount         = 16
	maxBuildTitleRunes   = 80
	maxBuildPurposeRunes = 32
	maxSlugLength        = 128
)

type PCBuildRow struct {
	ID             uint64    `gorm:"primaryKey" json:"id"`
	ShareCode      string    `gorm:"column:share_code;uniqueIndex" json:"shareCode"`
	Title          string    `gorm:"column:title" json:"title"`
	Purpose        string    `gorm:"column:purpose" json:"purpose"`
	PartsJSON      string    `gorm:"column:parts_json" json:"partsJson"`
	TotalPriceCNY  float64   `gorm:"column:total_price_cny" json:"totalPriceCny"`
	EstimatedWatts int       `gorm:"column:estimated_watts" json:"estimatedWatts"`
	CompatStatus   string    `gorm:"column:compat_status" json:"compatStatus"`
	CreatedAt      time.Time `gorm:"column:created_at" json:"createdAt"`
	UpdatedAt      time.Time `gorm:"column:updated_at" json:"updatedAt"`
}

func (PCBuildRow) TableName() string { return "terax_pc_build" }

type Module struct {
	db      *gorm.DB
	catalog contract.CatalogQueryPort
}

func New() *Module { return &Module{} }

func (m *Module) ID() string { return "pc_builder" }

func (m *Module) Register(h *host.Host) error {
	port, ok := host.UseService[contract.CatalogQueryPort](h.Services)
	if !ok {
		return fmt.Errorf("pc_builder: CatalogQueryPort not registered")
	}
	m.db = h.DB
	m.catalog = port
	if h.PublicAPI != nil {
		g := h.PublicAPI.Group("/terax/pc-builder")
		g.POST("/check", base.PublicRateLimit("pc_builder_check", 90, 60), base.PublicBodyLimit(base.DefaultPublicMaxBodyBytes), m.handleCheck)
		g.POST("/builds", base.PublicRateLimitStrict("pc_builder_save", 10, 60), base.PublicBodyLimit(base.DefaultPublicMaxBodyBytes), m.handleSaveBuild)
		g.GET("/builds/:code", base.PublicRateLimit("pc_builder_get", 120, 60), m.handleGetBuild)
	}
	return nil
}

type partInput struct {
	Slug  string `json:"slug" binding:"required"`
	Count int    `json:"count"`
}

func normalizeParts(raw []partInput) ([]partInput, error) {
	if len(raw) == 0 {
		return nil, fmt.Errorf("parts cannot be empty")
	}
	if len(raw) > maxPCBuildParts {
		return nil, fmt.Errorf("单次装机配件数量不能超过 %d 项", maxPCBuildParts)
	}
	out := make([]partInput, 0, len(raw))
	for _, p := range raw {
		sl := strings.TrimSpace(p.Slug)
		if sl == "" || utf8.RuneCountInString(sl) > maxSlugLength {
			return nil, fmt.Errorf("invalid part slug")
		}
		cnt := p.Count
		if cnt <= 0 {
			cnt = 1
		} else if cnt > maxPartCount {
			cnt = maxPartCount
		}
		out = append(out, partInput{Slug: sl, Count: cnt})
	}
	return out, nil
}

func (m *Module) handleCheck(c *gin.Context) {
	var req struct {
		Parts []partInput `json:"parts" binding:"required,min=1"`
	}
	if !base.BindPublicJSON(c, &req) {
		return
	}
	parts, err := normalizeParts(req.Parts)
	if err != nil {
		response.FailCode(c, http.StatusBadRequest, err.Error())
		return
	}
	entries, missing, err := m.resolvePartsPartial(c.Request.Context(), parts)
	if err != nil {
		response.Internal(c, "解析装机配件失败", err)
		return
	}
	if len(missing) > 0 {
		response.FailCode(c, http.StatusNotFound, fmt.Sprintf("part %s not found", missing[0]))
		return
	}
	response.Ok(c, compat_power.Evaluate(entries))
}

func (m *Module) handleSaveBuild(c *gin.Context) {
	var req struct {
		Title   string      `json:"title" binding:"required"`
		Purpose string      `json:"purpose"`
		Parts   []partInput `json:"parts" binding:"required,min=1"`
	}
	if !base.BindPublicJSON(c, &req) {
		return
	}
	title := strings.TrimSpace(req.Title)
	if title == "" || utf8.RuneCountInString(title) > maxBuildTitleRunes {
		response.FailCode(c, http.StatusBadRequest, fmt.Sprintf("装机单标题不能为空且不能超过 %d 字", maxBuildTitleRunes))
		return
	}
	purpose := strings.TrimSpace(req.Purpose)
	if purpose == "" {
		purpose = "gaming"
	} else if utf8.RuneCountInString(purpose) > maxBuildPurposeRunes {
		response.FailCode(c, http.StatusBadRequest, fmt.Sprintf("用途标签不能超过 %d 字", maxBuildPurposeRunes))
		return
	}
	parts, err := normalizeParts(req.Parts)
	if err != nil {
		response.FailCode(c, http.StatusBadRequest, err.Error())
		return
	}
	entries, missing, err := m.resolvePartsPartial(c.Request.Context(), parts)
	if err != nil {
		response.Internal(c, "解析装机配件失败", err)
		return
	}
	if len(missing) > 0 {
		response.FailCode(c, http.StatusNotFound, fmt.Sprintf("part %s not found", missing[0]))
		return
	}
	res := compat_power.Evaluate(entries)
	rawParts, _ := json.Marshal(parts)
	buf := make([]byte, 5)
	_, _ = rand.Read(buf)
	code := "TX" + hex.EncodeToString(buf)
	row := PCBuildRow{
		ShareCode:      code,
		Title:          title,
		Purpose:        purpose,
		PartsJSON:      string(rawParts),
		TotalPriceCNY:  res.TotalPriceCNY,
		EstimatedWatts: res.ContinuousWatts,
		CompatStatus:   res.Status,
	}
	if err := m.db.WithContext(c.Request.Context()).Create(&row).Error; err != nil {
		response.Internal(c, "保存装机单失败", err)
		return
	}
	response.Ok(c, gin.H{"build": row, "check": res})
}

func (m *Module) handleGetBuild(c *gin.Context) {
	code := strings.TrimSpace(c.Param("code"))
	if code == "" || utf8.RuneCountInString(code) > 32 {
		response.FailCode(c, http.StatusBadRequest, "invalid build share code")
		return
	}
	var row PCBuildRow
	if err := m.db.WithContext(c.Request.Context()).Where("`share_code` = ?", code).First(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			response.FailCode(c, http.StatusNotFound, "build not found")
		} else {
			response.Internal(c, "读取装机单失败", err)
		}
		return
	}
	var parts []partInput
	if err := json.Unmarshal([]byte(row.PartsJSON), &parts); err != nil {
		response.FailCode(c, http.StatusInternalServerError, "saved build parts invalid")
		return
	}
	invalidPositions := []string{}
	for i, part := range parts {
		if strings.TrimSpace(part.Slug) == "" {
			invalidPositions = append(invalidPositions, fmt.Sprint(i+1))
		}
	}
	entries, missing, err := m.resolvePartsPartial(c.Request.Context(), parts)
	if err != nil {
		response.Internal(c, "解析装机配件失败", err)
		return
	}
	res := compat_power.Evaluate(entries)
	if len(parts) == 0 {
		res.Status = "error"
		res.Issues = []compat_power.Issue{{
			Severity: "error",
			Rule:     "empty_parts",
			Message:  "装机单未包含任何有效配件记录，无法完成兼容性校验。",
		}}
	} else if len(missing) > 0 || len(invalidPositions) > 0 {
		filtered := make([]compat_power.Issue, 0, len(res.Issues)+2)
		if len(invalidPositions) > 0 {
			filtered = append(filtered, compat_power.Issue{
				Severity: "error",
				Rule:     "invalid_part",
				Message:  fmt.Sprintf("装机单第 %s 项配件记录缺少有效型号，当前价格、功耗与兼容校验结果不完整。", strings.Join(invalidPositions, ", ")),
			})
		}
		if len(missing) > 0 {
			filtered = append(filtered, compat_power.Issue{
				Severity: "error",
				Rule:     "missing_part",
				Message:  fmt.Sprintf("装机单中有 %d 项配件已归档或不存在（%s），当前价格、功耗与兼容校验结果不完整。", len(missing), strings.Join(missing, ", ")),
			})
		}
		for _, iss := range res.Issues {
			if iss.Rule != "all_clear" {
				filtered = append(filtered, iss)
			}
		}
		res.Issues = filtered
		res.Status = "error"
	}
	response.Ok(c, gin.H{"build": row, "check": res, "missingParts": missing})
}

func (m *Module) resolvePartsPartial(ctx context.Context, parts []partInput) ([]compat_power.PartEntry, []string, error) {
	if len(parts) == 0 {
		return nil, []string{}, nil
	}
	slugs := make([]string, 0, len(parts))
	seen := make(map[string]struct{}, len(parts))
	for _, p := range parts {
		sl := strings.TrimSpace(p.Slug)
		if sl == "" {
			continue
		}
		if _, dup := seen[sl]; !dup {
			seen[sl] = struct{}{}
			slugs = append(slugs, sl)
		}
	}
	if len(slugs) == 0 {
		return nil, []string{}, nil
	}
	items, err := m.catalog.GetEffectiveBySlugs(ctx, slugs)
	if err != nil {
		return nil, nil, err
	}
	bySlug := make(map[string]contract.EffectiveHardwareItem, len(items))
	for _, it := range items {
		bySlug[it.Slug] = it
	}
	out := make([]compat_power.PartEntry, 0, len(parts))
	missing := []string{}
	missingSeen := make(map[string]struct{})
	for _, p := range parts {
		sl := strings.TrimSpace(p.Slug)
		it, ok := bySlug[sl]
		if !ok {
			if sl != "" {
				if _, dup := missingSeen[sl]; !dup {
					missingSeen[sl] = struct{}{}
					missing = append(missing, sl)
				}
			}
			continue
		}
		cnt := p.Count
		if cnt <= 0 {
			cnt = 1
		} else if cnt > maxPartCount {
			cnt = maxPartCount
		}
		out = append(out, compat_power.PartEntry{Item: it, Count: cnt})
	}
	return out, missing, nil
}
