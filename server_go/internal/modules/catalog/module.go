package catalog

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gin-gonic/gin"

	"terax_server/config"
	"terax_server/internal/base"
	"terax_server/internal/core/contract"
	"terax_server/internal/core/host"
	catreg "terax_server/internal/drivers/categories/contract"
	"terax_server/internal/kit/jsonmerge"
	"terax_server/pkg/logger"
	"terax_server/pkg/ossmedia"
	"terax_server/pkg/response"
)

var slugSafeRe = regexp.MustCompile(`[^a-zA-Z0-9_-]+`)

type cachedEntry struct {
	data      any
	expiresAt time.Time
}

type Module struct {
	svc      *Service
	media    *ossmedia.Store
	cacheMu  sync.RWMutex
	cacheGen atomic.Uint64
	cache    map[string]cachedEntry
}

func New() *Module { return &Module{cache: make(map[string]cachedEntry)} }

func (m *Module) cacheGet(key string) (any, bool) {
	m.cacheMu.RLock()
	ent, ok := m.cache[key]
	m.cacheMu.RUnlock()
	if !ok || time.Now().After(ent.expiresAt) {
		return nil, false
	}
	return ent.data, true
}

func (m *Module) cacheSet(key string, data any, ttl time.Duration, gen uint64) {
	m.cacheMu.Lock()
	if m.cacheGen.Load() != gen {
		m.cacheMu.Unlock()
		return
	}
	if m.cache == nil {
		m.cache = make(map[string]cachedEntry)
	}
	if len(m.cache) > 240 {
		now := time.Now()
		for k, v := range m.cache {
			if now.After(v.expiresAt) {
				delete(m.cache, k)
			}
		}
		if len(m.cache) > 240 {
			m.cache = make(map[string]cachedEntry)
		}
	}
	m.cache[key] = cachedEntry{data: data, expiresAt: time.Now().Add(ttl)}
	m.cacheMu.Unlock()
}

func (m *Module) invalidateReadCache() {
	m.cacheMu.Lock()
	m.cacheGen.Add(1)
	m.cache = make(map[string]cachedEntry)
	m.cacheMu.Unlock()
}

func (m *Module) ID() string { return "catalog" }

func (m *Module) SnapshotTables() []string {
	return []string{"terax_chip", "terax_product", "terax_variant", "terax_benchmark", "terax_ai_model", "terax_game_profile", "terax_sn_rule"}
}

func (m *Module) Register(h *host.Host) error {
	m.svc = NewService(h.DB, h.Events)
	if st, err := ossmedia.NewStore(ossmedia.Options{
		Driver:            config.C.Media.Driver,
		Endpoint:          config.C.Media.Endpoint,
		PublicBaseURL:     config.C.Media.PublicBaseURL,
		Bucket:            config.C.Media.Bucket,
		Region:            config.C.Media.Region,
		AccessKey:         config.C.Media.AccessKey,
		SecretKey:         config.C.Media.SecretKey,
		UseSSL:            config.C.Media.UseSSL,
		LocalDir:          config.C.Media.LocalDir,
		LocalPublicPrefix: config.C.Media.LocalPublicPrefix,
	}); err == nil {
		m.media = st
		m.svc.SetMediaStore(st)
	} else {
		logger.L.Warnf("[TeraX/Catalog] init media store fallback local: %v", err)
	}
	if err := host.ProvideService[contract.CatalogQueryPort](h.Services, m.svc); err != nil {
		return err
	}
	if err := host.ProvideService[*Service](h.Services, m.svc); err != nil {
		return err
	}

	if h.Events != nil {
		host.Subscribe(h.Events, func(_ context.Context, _ contract.HardwareCatalogUpdatedEvent) {
			m.invalidateReadCache()
		})
	}
	if h.PublicAPI != nil {
		pub := h.PublicAPI.Group("/terax")
		pub.GET("/categories", base.PublicRateLimit("catalog_meta", 120, 60), m.handleCategories)
		pub.GET("/items", base.PublicRateLimit("catalog_items", 120, 60), m.handleListItems)
		pub.GET("/facets", base.PublicRateLimit("catalog_facets", 120, 60), m.handleFacets)
		pub.GET("/items/:slug", base.PublicRateLimit("catalog_detail", 180, 60), m.handleGetItem)
		pub.GET("/stats", base.PublicRateLimit("catalog_meta", 120, 60), m.handleStats)
	}

	if h.AdminAPI != nil {
		permList := base.RequiresPermissions([]string{"terax:catalog:list"}, "OR")
		permEdit := base.RequiresPermissions([]string{"terax:catalog:edit", "terax:catalog:add"}, "OR")
		permRemove := base.RequiresPermissions([]string{"terax:catalog:remove"}, "OR")
		permMedia := base.RequiresPermissions([]string{"terax:media:upload", "terax:catalog:edit"}, "OR")

		adm := h.AdminAPI.Group("/terax/admin")
		adm.GET("/items", permList, m.handleListItems)
		adm.GET("/facets", permList, m.handleFacets)
		adm.POST("/products", permEdit, base.OperationLog(h.DB, "硬件产品管理", "2"), m.handleUpsertProduct)
		adm.DELETE("/products/:id", permRemove, base.OperationLog(h.DB, "硬件产品管理", "4"), m.handleDeleteProduct)
		adm.POST("/variants", permEdit, base.OperationLog(h.DB, "硬件变体管理", "2"), m.handleUpsertVariant)
		adm.DELETE("/variants/:id", permRemove, base.OperationLog(h.DB, "硬件变体管理", "4"), m.handleDeleteVariant)
		adm.POST("/media/upload", permMedia, base.OperationLog(h.DB, "硬件媒体上传", "2"), m.handleUploadMedia)
		adm.GET("/ai-models", base.RequiresPermissions([]string{"terax:ai:list"}, "OR"), m.handleAdminAIModels)
		adm.GET("/games", base.RequiresPermissions([]string{"terax:gaming:list"}, "OR"), m.handleAdminGames)
		adm.GET("/sn-rules", base.RequiresPermissions([]string{"terax:verify:list"}, "OR"), m.handleAdminSNRules)
	}
	return nil
}

func (m *Module) handleCategories(c *gin.Context) {
	response.Ok(c, catreg.AllMeta())
}

func (m *Module) handleStats(c *gin.Context) {
	if cached, ok := m.cacheGet("stats"); ok {
		response.Ok(c, cached)
		return
	}
	gen := m.cacheGen.Load()
	stats, err := m.svc.CatalogStats(c.Request.Context())
	if err != nil {
		response.Internal(c, "读取硬件图谱统计失败", err)
		return
	}
	payload := gin.H{
		"totalItems":    stats.TotalItems,
		"moddedItems":   stats.ModdedItems,
		"categoryCount": len(catreg.AllMeta()),
		"byCategory":    stats.ByCategory,
		"aiModelCount":  stats.AIModelCount,
		"gameCount":     stats.GameCount,
		"snRuleCount":   stats.SNRuleCount,
		"mediaDriver":   m.mediaDriver(),
		"mediaBaseUrl":  m.mediaBaseURL(),
	}
	m.cacheSet("stats", payload, 30*time.Second, gen)
	response.Ok(c, payload)
}

const (
	maxPublicPage     = 100000
	maxPublicPageSize = 500
	maxQueryTextRunes = 120
)

type catalogCacheKeyPayload struct {
	Prefix        string `json:"p"`
	Category      string `json:"c"`
	Brand         string `json:"b"`
	Kind          string `json:"k"`
	Architecture  string `json:"a"`
	Keyword       string `json:"q"`
	ModdedOnly    *bool  `json:"m,omitempty"`
	YearMin       int    `json:"ymin"`
	YearMax       int    `json:"ymax"`
	PriceMinBits  uint64 `json:"pmin"`
	PriceMaxBits  uint64 `json:"pmax"`
	PricedOnly    bool   `json:"po"`
	TdpMinBits    uint64 `json:"tmin"`
	TdpMaxBits    uint64 `json:"tmax"`
	HasBenchmarks bool   `json:"hb"`
	SortBy        string `json:"s"`
	Page          int    `json:"pg"`
	PageSize      int    `json:"ps"`
}

func canonicalFloatBits(v float64) uint64 {
	if v == 0 {
		return 0 // 统一 +0 与 -0，避免无意义缓存分裂
	}
	return math.Float64bits(v)
}

func canonicalFilterCacheKey(prefix string, f contract.CatalogFilter) string {
	raw, _ := json.Marshal(catalogCacheKeyPayload{
		Prefix:        prefix,
		Category:      f.Category,
		Brand:         f.Brand,
		Kind:          f.Kind,
		Architecture:  f.Architecture,
		Keyword:       f.Keyword,
		ModdedOnly:    f.ModdedOnly,
		YearMin:       f.YearMin,
		YearMax:       f.YearMax,
		PriceMinBits:  canonicalFloatBits(f.PriceMin),
		PriceMaxBits:  canonicalFloatBits(f.PriceMax),
		PricedOnly:    f.PricedOnly,
		TdpMinBits:    canonicalFloatBits(f.TdpMin),
		TdpMaxBits:    canonicalFloatBits(f.TdpMax),
		HasBenchmarks: f.HasBenchmarks,
		SortBy:        f.SortBy,
		Page:          f.Page,
		PageSize:      f.PageSize,
	})
	return string(raw)
}

func clampQueryText(s string, maxRunes int) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	r := []rune(s)
	if len(r) > maxRunes {
		return string(r[:maxRunes])
	}
	return s
}

func parseCatalogFilter(c *gin.Context) contract.CatalogFilter {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	if page < 1 {
		page = 1
	} else if page > maxPublicPage {
		page = maxPublicPage
	}
	pageSize, _ := strconv.Atoi(c.DefaultQuery("pageSize", "50"))
	if pageSize <= 0 {
		pageSize = 50
	} else if pageSize > maxPublicPageSize {
		pageSize = maxPublicPageSize
	}
	yearMin, _ := strconv.Atoi(strings.TrimSpace(c.Query("yearMin")))
	yearMax, _ := strconv.Atoi(strings.TrimSpace(c.Query("yearMax")))
	priceMin, _ := strconv.ParseFloat(strings.TrimSpace(c.Query("priceMin")), 64)
	priceMax, _ := strconv.ParseFloat(strings.TrimSpace(c.Query("priceMax")), 64)
	tdpMin, _ := strconv.ParseFloat(strings.TrimSpace(c.Query("tdpMin")), 64)
	tdpMax, _ := strconv.ParseFloat(strings.TrimSpace(c.Query("tdpMax")), 64)
	parseBool := func(raw string) bool {
		v := strings.ToLower(strings.TrimSpace(raw))
		return v == "true" || v == "1"
	}
	var moddedOnly *bool
	if raw := strings.TrimSpace(c.Query("moddedOnly")); raw != "" {
		b := parseBool(raw)
		moddedOnly = &b
	}
	return contract.CatalogFilter{
		Category:      clampQueryText(c.Query("category"), 64),
		Brand:         clampQueryText(c.Query("brand"), 80),
		Kind:          clampQueryText(c.Query("kind"), 32),
		Architecture:  clampQueryText(c.Query("architecture"), 80),
		Keyword:       clampQueryText(c.Query("keyword"), maxQueryTextRunes),
		ModdedOnly:    moddedOnly,
		YearMin:       yearMin,
		YearMax:       yearMax,
		PriceMin:      priceMin,
		PriceMax:      priceMax,
		PricedOnly:    parseBool(c.Query("pricedOnly")),
		TdpMin:        tdpMin,
		TdpMax:        tdpMax,
		HasBenchmarks: parseBool(c.Query("hasBenchmarks")),
		SortBy:        clampQueryText(c.Query("sortBy"), 32),
		Page:          page,
		PageSize:      pageSize,
	}
}

func (m *Module) handleListItems(c *gin.Context) {
	f := parseCatalogFilter(c)
	cacheKey := canonicalFilterCacheKey("list", f)
	if cached, ok := m.cacheGet(cacheKey); ok {
		response.Ok(c, cached)
		return
	}
	gen := m.cacheGen.Load()
	items, total, err := m.svc.ListEffective(c.Request.Context(), f)
	if err != nil {
		response.Internal(c, "查询硬件列表失败", err)
		return
	}
	// 列表视图不重复下发 BaseSpecs（与 Specs 冗余 100%）和 RawExtras，体积直降 ~55%
	slim := make([]contract.EffectiveHardwareItem, len(items))
	copy(slim, items)
	for i := range slim {
		slim[i].BaseSpecs = nil
		slim[i].RawExtras = nil
	}
	payload := gin.H{"list": slim, "total": total, "page": f.Page, "pageSize": f.PageSize}
	m.cacheSet(cacheKey, payload, 30*time.Second, gen)
	response.Ok(c, payload)
}

func (m *Module) handleFacets(c *gin.Context) {
	f := parseCatalogFilter(c)
	f.Page = 1
	f.PageSize = 1
	cacheKey := canonicalFilterCacheKey("facets", f)
	if cached, ok := m.cacheGet(cacheKey); ok {
		response.Ok(c, cached)
		return
	}
	gen := m.cacheGen.Load()
	facets, err := m.svc.CatalogFacets(c.Request.Context(), f)
	if err != nil {
		response.Internal(c, "查询筛选统计失败", err)
		return
	}
	m.cacheSet(cacheKey, facets, 45*time.Second, gen)
	response.Ok(c, facets)
}

func (m *Module) handleGetItem(c *gin.Context) {
	slug := strings.TrimSpace(c.Param("slug"))
	item, err := m.svc.GetEffectiveBySlug(c.Request.Context(), slug)
	if err != nil {
		response.FailCode(c, http.StatusNotFound, "未找到对应的硬件型号")
		return
	}
	var derived map[string]float64
	if drv, ok := catreg.Get(item.Category); ok {
		derived = drv.ComputeDerivedMetrics(item)
	}
	response.Ok(c, gin.H{"item": item, "derivedMetrics": derived})
}

func (m *Module) handleUpsertProduct(c *gin.Context) {
	var req struct {
		ID           uint64         `json:"id"`
		Slug         string         `json:"slug" binding:"required"`
		Category     string         `json:"category" binding:"required"`
		Brand        string         `json:"brand" binding:"required"`
		Series       string         `json:"series"`
		ModelName    string         `json:"modelName" binding:"required"`
		ImageKey     string         `json:"imageKey"`
		ReleaseYear  int            `json:"releaseYear"`
		MsrpCNY      float64        `json:"msrpCny"`
		RefStreetCNY float64        `json:"refStreetCny"`
		TierScore    float64        `json:"tierScore"`
		TDPWatts     float64        `json:"tdpWatts"`
		Tags         []string       `json:"tags"`
		Specs        map[string]any `json:"specs"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailCode(c, http.StatusBadRequest, err.Error())
		return
	}
	if drv, ok := catreg.Get(req.Category); ok {
		if err := drv.ValidateSpec(req.Specs); err != nil {
			response.FailCode(c, http.StatusBadRequest, err.Error())
			return
		}
	}
	row := ProductModel{
		ID:           req.ID,
		Slug:         strings.TrimSpace(req.Slug),
		Category:     req.Category,
		Brand:        req.Brand,
		Series:       req.Series,
		ModelName:    req.ModelName,
		ReleaseYear:  req.ReleaseYear,
		MsrpCNY:      req.MsrpCNY,
		RefStreetCNY: req.RefStreetCNY,
		TierScore:    req.TierScore,
		TDPWatts:     req.TDPWatts,
		Status:       "active",
		ImageKey:     strings.TrimSpace(req.ImageKey),
		TagsJSON:     mustMarshalJSON(req.Tags, "[]"),
		SpecJSON:     jsonmerge.MustJSON(req.Specs),
		SearchText:   strings.ToLower(req.Slug + " " + req.Brand + " " + req.Series + " " + req.ModelName),
	}
	if err := m.svc.db.WithContext(c.Request.Context()).Save(&row).Error; err != nil {
		response.FailCode(c, http.StatusInternalServerError, err.Error())
		return
	}
	if m.svc.events != nil {
		host.Publish(c.Request.Context(), m.svc.events, contract.HardwareCatalogUpdatedEvent{
			Reason: "admin_upsert_product", Category: req.Category, Slugs: []string{row.Slug}, UpdatedAt: time.Now().UTC(),
		})
	}
	response.Ok(c, row)
}

func (m *Module) handleDeleteProduct(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.FailCode(c, http.StatusBadRequest, "invalid id")
		return
	}
	if err := m.svc.DeleteProduct(c.Request.Context(), id); err != nil {
		response.FailCode(c, http.StatusInternalServerError, err.Error())
		return
	}
	response.Ok(c, gin.H{"deleted": id})
}

func (m *Module) handleUpsertVariant(c *gin.Context) {
	var req struct {
		ID                uint64                `json:"id"`
		ProductID         uint64                `json:"productId" binding:"required"`
		Slug              string                `json:"slug" binding:"required"`
		Kind              string                `json:"kind"`
		Brand             string                `json:"brand"`
		VariantName       string                `json:"variantName" binding:"required"`
		ImageKey          string                `json:"imageKey"`
		RefStreetCNY      float64               `json:"refStreetCny"`
		TierScoreOverride float64               `json:"tierScoreOverride"`
		IsModded          bool                  `json:"isModded"`
		ModType           string                `json:"modType"`
		ModRiskLevel      string                `json:"modRiskLevel"`
		DriverNotes       string                `json:"driverNotes"`
		WarrantyPolicy    string                `json:"warrantyPolicy"`
		KnownPitfalls     []string              `json:"knownPitfalls"`
		DeltaSpecs        map[string]any        `json:"deltaSpecs"`
		ThermalPads       []contract.ThermalPad `json:"thermalPads"`
		Tags              []string              `json:"tags"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailCode(c, http.StatusBadRequest, err.Error())
		return
	}
	row := VariantModel{
		ID:                req.ID,
		ProductID:         req.ProductID,
		Slug:              strings.TrimSpace(req.Slug),
		Kind:              defaultStr(req.Kind, "variant"),
		Brand:             req.Brand,
		VariantName:       req.VariantName,
		ImageKey:          strings.TrimSpace(req.ImageKey),
		RefStreetCNY:      req.RefStreetCNY,
		TierScoreOverride: req.TierScoreOverride,
		IsModded:          req.IsModded,
		ModType:           req.ModType,
		ModRiskLevel:      defaultStr(req.ModRiskLevel, "none"),
		DriverNotes:       req.DriverNotes,
		WarrantyPolicy:    req.WarrantyPolicy,
		KnownPitfallsJSON: mustMarshalJSON(req.KnownPitfalls, "[]"),
		DeltaSpecJSON:     jsonmerge.MustJSON(req.DeltaSpecs),
		ThermalPadsJSON:   mustMarshalJSON(req.ThermalPads, "[]"),
		TagsJSON:          mustMarshalJSON(req.Tags, "[]"),
		SearchText:        strings.ToLower(req.Slug + " " + req.Brand + " " + req.VariantName + " " + req.ModType),
	}
	if err := m.svc.db.WithContext(c.Request.Context()).Save(&row).Error; err != nil {
		response.FailCode(c, http.StatusInternalServerError, err.Error())
		return
	}
	if m.svc.events != nil {
		host.Publish(c.Request.Context(), m.svc.events, contract.HardwareCatalogUpdatedEvent{
			Reason: "admin_upsert_variant", Slugs: []string{row.Slug}, UpdatedAt: time.Now().UTC(),
		})
	}
	response.Ok(c, row)
}

func (m *Module) handleDeleteVariant(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.FailCode(c, http.StatusBadRequest, "invalid id")
		return
	}
	if err := m.svc.DeleteVariant(c.Request.Context(), id); err != nil {
		response.FailCode(c, http.StatusInternalServerError, err.Error())
		return
	}
	response.Ok(c, gin.H{"deleted": id})
}

func (m *Module) handleAdminAIModels(c *gin.Context) {
	list, err := m.svc.ListAIModels(c.Request.Context(), c.Query("taskType"))
	if err != nil {
		response.FailCode(c, http.StatusInternalServerError, err.Error())
		return
	}
	response.Ok(c, gin.H{"list": list, "total": len(list)})
}

func (m *Module) handleAdminGames(c *gin.Context) {
	list, err := m.svc.ListGames(c.Request.Context(), c.Query("platform"))
	if err != nil {
		response.FailCode(c, http.StatusInternalServerError, err.Error())
		return
	}
	response.Ok(c, gin.H{"list": list, "total": len(list)})
}

func (m *Module) handleAdminSNRules(c *gin.Context) {
	list, err := m.svc.ListSNRules(c.Request.Context(), c.Query("brand"))
	if err != nil {
		response.FailCode(c, http.StatusInternalServerError, err.Error())
		return
	}
	response.Ok(c, gin.H{"list": list, "total": len(list)})
}

func (m *Module) mediaDriver() string {
	if m.media != nil {
		return m.media.Driver()
	}
	return "local"
}

func (m *Module) mediaBaseURL() string {
	if m.media != nil {
		return m.media.PublicBaseURL()
	}
	return "/upload/terax-media"
}

// handleUploadMedia 接收后台上传的任意图片，自动转码为 WebP 并上传到 RustFS（同步留本地回退副本），可选直接绑定到指定 slug。
func (m *Module) handleUploadMedia(c *gin.Context) {
	if m.media == nil {
		response.FailCode(c, http.StatusInternalServerError, "media store not initialized")
		return
	}
	const maxMediaBody = 16 << 20
	if c.Request.ContentLength > maxMediaBody {
		response.FailStatus(c, http.StatusRequestEntityTooLarge, 413, "图片请求体超过 15MB 上限")
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxMediaBody)
	fh, err := c.FormFile("file")
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) || strings.Contains(err.Error(), "http: request body too large") {
			response.FailStatus(c, http.StatusRequestEntityTooLarge, 413, "图片请求体超过 15MB 上限")
			return
		}
		response.FailCode(c, http.StatusBadRequest, "请选择图片文件 (field=file)")
		return
	}
	if fh.Size <= 0 || fh.Size > 15<<20 {
		response.FailCode(c, http.StatusBadRequest, "图片大小须在 1B ~ 15MB 之间")
		return
	}
	f, err := fh.Open()
	if err != nil {
		response.FailCode(c, http.StatusBadRequest, err.Error())
		return
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, 15<<20+1))
	if err != nil {
		response.FailCode(c, http.StatusBadRequest, err.Error())
		return
	}
	webpBytes, err := ossmedia.TranscodeToWebP(raw, 960, 84)
	if err != nil {
		response.FailCode(c, http.StatusBadRequest, "图片转码 WebP 失败: "+err.Error())
		return
	}
	slug := strings.TrimSpace(c.PostForm("slug"))
	kind := strings.TrimSpace(c.PostForm("kind"))
	safeSlug := strings.Trim(slugSafeRe.ReplaceAllString(slug, "_"), "_")
	if safeSlug == "" {
		safeSlug = fmt.Sprintf("img_%d", time.Now().UnixMilli())
	}
	sum := sha256.Sum256(webpBytes)
	objectKey := fmt.Sprintf("products/%s_%s.webp", safeSlug, hex.EncodeToString(sum[:4]))
	publicURL, err := m.media.PutWebP(c.Request.Context(), objectKey, webpBytes)
	if err != nil {
		response.FailCode(c, http.StatusInternalServerError, "上传图片失败: "+err.Error())
		return
	}
	bound := false
	if slug != "" && m.svc != nil {
		if kind == "variant" || kind == "mod" {
			res := m.svc.db.WithContext(c.Request.Context()).Model(&VariantModel{}).Where("`slug` = ?", slug).Update("image_key", objectKey)
			bound = res.Error == nil && res.RowsAffected > 0
		} else {
			res := m.svc.db.WithContext(c.Request.Context()).Model(&ProductModel{}).Where("`slug` = ?", slug).Update("image_key", objectKey)
			if res.Error == nil && res.RowsAffected > 0 {
				bound = true
			} else {
				res2 := m.svc.db.WithContext(c.Request.Context()).Model(&VariantModel{}).Where("`slug` = ?", slug).Update("image_key", objectKey)
				bound = res2.Error == nil && res2.RowsAffected > 0
			}
		}
		if bound && m.svc.events != nil {
			host.Publish(c.Request.Context(), m.svc.events, contract.HardwareCatalogUpdatedEvent{
				Reason: "admin_upload_media", Slugs: []string{slug}, UpdatedAt: time.Now().UTC(),
			})
		}
	}
	response.Ok(c, gin.H{
		"imageKey":    objectKey,
		"imageUrl":    publicURL,
		"driver":      m.media.Driver(),
		"sizeBytes":   len(webpBytes),
		"contentType": "image/webp",
		"bound":       bound,
	})
}

func (m *Module) Health(ctx context.Context) host.ModuleHealth {
	var cnt int64
	err := m.svc.db.WithContext(ctx).Model(&ProductModel{}).Count(&cnt).Error
	if err != nil {
		return host.ModuleHealth{ModuleID: m.ID(), Healthy: false, Detail: err.Error()}
	}
	return host.ModuleHealth{ModuleID: m.ID(), Healthy: true, Detail: strconv.FormatInt(cnt, 10) + " products"}
}
