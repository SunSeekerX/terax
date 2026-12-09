package catalog

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"

	"gorm.io/gorm"

	"terax_server/internal/core/canonical"
	"terax_server/internal/core/contract"
	"terax_server/internal/core/host"
	catreg "terax_server/internal/drivers/categories/contract"
	"terax_server/internal/kit/jsonmerge"
	"terax_server/pkg/ossmedia"
	"terax_server/pkg/utils"
)

type Service struct {
	db     *gorm.DB
	events *host.EventBus
	media  *ossmedia.Store
}

// CatalogStats 表示通过 SQL 精确聚合得到的全库硬件规模统计（无 5000 条截断上限）。
type CatalogStats struct {
	TotalItems   int64            `json:"totalItems"`
	ModdedItems  int64            `json:"moddedItems"`
	ByCategory   map[string]int64 `json:"byCategory"`
	AIModelCount int64            `json:"aiModelCount"`
	GameCount    int64            `json:"gameCount"`
	SNRuleCount  int64            `json:"snRuleCount"`
}

var _ contract.CatalogQueryPort = (*Service)(nil)

func NewService(db *gorm.DB, events *host.EventBus) *Service {
	return &Service{db: db, events: events}
}

func (s *Service) SetMediaStore(m *ossmedia.Store) {
	s.media = m
}

func (s *Service) resolveImageURL(key string) string {
	k := strings.TrimSpace(key)
	if k == "" {
		return ""
	}
	if s.media != nil {
		return s.media.ResolveURL(k)
	}
	if strings.HasPrefix(k, "http://") || strings.HasPrefix(k, "https://") || strings.HasPrefix(k, "/") {
		return k
	}
	return "/upload/terax-media/" + strings.TrimLeft(k, "/")
}

// CatalogStats 通过纯 SQL 聚合精确统计全库活跃硬件条目、各品类数量、魔改数与辅助模型/游戏/SN 规则数。
func (s *Service) CatalogStats(ctx context.Context) (*CatalogStats, error) {
	byCat := make(map[string]int64)
	var totalItems, moddedItems int64

	var prodAgg []struct {
		Category string `gorm:"column:category"`
		Cnt      int64  `gorm:"column:cnt"`
	}
	if err := s.db.WithContext(ctx).
		Table("terax_product").
		Select("`category`, COUNT(*) AS `cnt`").
		Where("`status` = ?", "active").
		Group("`category`").
		Scan(&prodAgg).Error; err != nil {
		return nil, err
	}
	for _, r := range prodAgg {
		byCat[r.Category] += r.Cnt
		totalItems += r.Cnt
	}

	var varAgg []struct {
		Category string `gorm:"column:category"`
		Cnt      int64  `gorm:"column:cnt"`
		ModCnt   int64  `gorm:"column:mod_cnt"`
	}
	if err := s.db.WithContext(ctx).
		Table("terax_variant v").
		Select("p.`category` AS `category`, COUNT(*) AS `cnt`, COALESCE(SUM(CASE WHEN v.`is_modded` = 1 THEN 1 ELSE 0 END), 0) AS `mod_cnt`").
		Joins("INNER JOIN `terax_product` p ON p.`id` = v.`product_id`").
		Where("p.`status` = ?", "active").
		Group("p.`category`").
		Scan(&varAgg).Error; err != nil {
		return nil, err
	}
	for _, r := range varAgg {
		byCat[r.Category] += r.Cnt
		totalItems += r.Cnt
		moddedItems += r.ModCnt
	}

	var aiCount, gameCount, snCount int64
	if err := s.db.WithContext(ctx).Model(&AIModelRow{}).Count(&aiCount).Error; err != nil {
		return nil, err
	}
	if err := s.db.WithContext(ctx).Model(&GameProfileRow{}).Count(&gameCount).Error; err != nil {
		return nil, err
	}
	if err := s.db.WithContext(ctx).Model(&SNRuleRow{}).Count(&snCount).Error; err != nil {
		return nil, err
	}

	return &CatalogStats{
		TotalItems:   totalItems,
		ModdedItems:  moddedItems,
		ByCategory:   byCat,
		AIModelCount: aiCount,
		GameCount:    gameCount,
		SNRuleCount:  snCount,
	}, nil
}

func (s *Service) GetEffectiveBySlug(ctx context.Context, slug string) (*contract.EffectiveHardwareItem, error) {
	items, err := s.GetEffectiveBySlugs(ctx, []string{slug})
	if err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return nil, fmt.Errorf("hardware item %q not found", slug)
	}
	return &items[0], nil
}

// GetEffectiveBySlugs 通过索引直查按 slug 批量精确装载有效硬件视图（零全表扫描，保持输入顺序）。
func (s *Service) GetEffectiveBySlugs(ctx context.Context, slugs []string) ([]contract.EffectiveHardwareItem, error) {
	if len(slugs) == 0 {
		return nil, nil
	}
	uniqueSlugs := collectUniqueStrings(len(slugs), func(add func(string)) {
		for _, sl := range slugs {
			add(sl)
		}
	})
	if len(uniqueSlugs) == 0 {
		return []contract.EffectiveHardwareItem{}, nil
	}

	matchedProds, err := s.loadActiveProductsBySlugs(ctx, uniqueSlugs)
	if err != nil {
		return nil, err
	}
	matchedVars, err := s.loadVariantsBySlugs(ctx, uniqueSlugs)
	if err != nil {
		return nil, err
	}
	if len(matchedProds) == 0 && len(matchedVars) == 0 {
		return []contract.EffectiveHardwareItem{}, nil
	}

	prodByID := make(map[uint64]ProductModel, len(matchedProds)+len(matchedVars))
	for _, p := range matchedProds {
		prodByID[p.ID] = p
	}

	// 补齐命中变体的父产品（仅限 active）
	if len(matchedVars) > 0 {
		missingParentIDs := collectUniqueUint64(len(matchedVars), func(add func(uint64)) {
			for _, v := range matchedVars {
				if _, ok := prodByID[v.ProductID]; !ok {
					add(v.ProductID)
				}
			}
		})
		if len(missingParentIDs) > 0 {
			parents, err := s.loadActiveProductsByIDs(ctx, missingParentIDs)
			if err != nil {
				return nil, err
			}
			for _, p := range parents {
				prodByID[p.ID] = p
			}
		}
	}

	activeVars := make([]VariantModel, 0, len(matchedVars))
	for _, v := range matchedVars {
		if _, ok := prodByID[v.ProductID]; ok {
			activeVars = append(activeVars, v)
		}
	}

	chipIDs := collectUniqueUint64(len(prodByID), func(add func(uint64)) {
		for _, p := range prodByID {
			if p.ChipID != nil && *p.ChipID > 0 {
				add(*p.ChipID)
			}
		}
	})
	chipByID, err := s.loadChipsByIDs(ctx, chipIDs)
	if err != nil {
		return nil, err
	}

	prodIDs := make([]uint64, 0, len(prodByID))
	for id := range prodByID {
		prodIDs = append(prodIDs, id)
	}
	varIDs := make([]uint64, 0, len(activeVars))
	for _, v := range activeVars {
		varIDs = append(varIDs, v.ID)
	}
	bmByProd, bmByVar, err := s.loadBenchmarksForItems(ctx, prodIDs, varIDs)
	if err != nil {
		return nil, err
	}

	chipSpecsCache := make(map[uint64]map[string]any, len(chipByID))
	bySlug := make(map[string]contract.EffectiveHardwareItem, len(matchedProds)+len(activeVars))
	for _, p := range matchedProds {
		bySlug[p.Slug] = s.buildProductItem(p, chipByID, chipSpecsCache, bmByProd)
	}
	for _, v := range activeVars {
		p := prodByID[v.ProductID]
		bySlug[v.Slug] = s.buildVariantItem(v, p, chipByID, chipSpecsCache, bmByProd, bmByVar)
	}

	out := make([]contract.EffectiveHardwareItem, 0, len(slugs))
	for _, sl := range slugs {
		if it, ok := bySlug[sl]; ok {
			out = append(out, it)
		}
	}
	return out, nil
}

type listCandidate struct {
	ProductID    uint64
	VariantID    uint64
	Slug         string
	DisplayName  string
	TierScore    float64
	RefStreetCNY float64
	TDPWatts     float64
	ReleaseYear  int
	VRAMGB       float64
}

type resolvedFilter struct {
	category       string
	categories     []string
	brand          string
	kind           string // "" | "base" | "variant" | "mod"
	architecture   string
	moddedOnly     *bool
	yearMin        int
	yearMax        int
	priceMin       float64
	priceMax       float64
	pricedOnly     bool
	tdpMin         float64
	tdpMax         float64
	hasBenchmarks  bool
	like           string
	matchedChipIDs []uint64
	archChipIDs    []uint64
	includeBase    bool
	includeVariant bool
	emptyArchMatch bool
}

func (s *Service) resolveFilter(ctx context.Context, f contract.CatalogFilter) (resolvedFilter, error) {
	kind := strings.ToLower(strings.TrimSpace(f.Kind))
	moddedOnly := f.ModdedOnly
	switch kind {
	case "mod":
		b := true
		moddedOnly = &b
	case "variant":
		b := false
		moddedOnly = &b
	case "base":
		moddedOnly = nil
	default:
		kind = ""
	}
	cat := strings.TrimSpace(f.Category)
	rf := resolvedFilter{
		category:       cat,
		categories:     catreg.ExpandCategoryKeys(cat),
		brand:          strings.TrimSpace(f.Brand),
		kind:           kind,
		architecture:   strings.TrimSpace(f.Architecture),
		moddedOnly:     moddedOnly,
		yearMin:        f.YearMin,
		yearMax:        f.YearMax,
		priceMin:       f.PriceMin,
		priceMax:       f.PriceMax,
		pricedOnly:     f.PricedOnly,
		tdpMin:         f.TdpMin,
		tdpMax:         f.TdpMax,
		hasBenchmarks:  f.HasBenchmarks,
		includeBase:    kind != "variant" && kind != "mod" && (moddedOnly == nil || !*moddedOnly),
		includeVariant: kind != "base",
	}
	if kw := strings.ToLower(strings.TrimSpace(f.Keyword)); kw != "" {
		rf.like = "%" + utils.SanitizeLikeMysql(kw) + "%"
		ids, err := s.findChipIDsByKeyword(ctx, rf.like)
		if err != nil {
			return rf, err
		}
		rf.matchedChipIDs = ids
	}
	if rf.architecture != "" {
		ids, err := s.findChipIDsByArchitecture(ctx, rf.architecture)
		if err != nil {
			return rf, err
		}
		if len(ids) == 0 {
			rf.emptyArchMatch = true
			return rf, nil
		}
		rf.archChipIDs = ids
	}
	return rf, nil
}

// ListEffective 按 SQL 下推过滤 + 轻量投影分页 + 当前页按需回表装载，支持十万级全品类检索且无 5000 截断。
func (s *Service) ListEffective(ctx context.Context, f contract.CatalogFilter) ([]contract.EffectiveHardwareItem, int64, error) {
	page := f.Page
	if page <= 0 {
		page = 1
	}
	pageSize := f.PageSize
	if pageSize <= 0 {
		pageSize = 50
	}
	sortBy := strings.TrimSpace(f.SortBy)

	rf, err := s.resolveFilter(ctx, f)
	if err != nil {
		return nil, 0, err
	}
	if rf.emptyArchMatch {
		return []contract.EffectiveHardwareItem{}, 0, nil
	}

	if sortBy == "vram_desc" || sortBy == "vram_asc" {
		return s.listEffectiveByVRAM(ctx, rf, sortBy, page, pageSize)
	}

	var baseTotal, varTotal int64
	if rf.includeBase {
		q := s.applyBaseFilters(s.db.WithContext(ctx).Table("terax_product"), rf)
		if err := q.Count(&baseTotal).Error; err != nil {
			return nil, 0, err
		}
	}
	if rf.includeVariant {
		vq := s.applyVariantFilters(
			s.db.WithContext(ctx).Table("terax_variant v").Joins("INNER JOIN `terax_product` p ON p.`id` = v.`product_id`"),
			rf,
		)
		if err := vq.Count(&varTotal).Error; err != nil {
			return nil, 0, err
		}
	}

	total := baseTotal + varTotal
	start, end, inRange := paginationBounds(page, pageSize, total)
	if !inRange {
		return []contract.EffectiveHardwareItem{}, total, nil
	}

	baseOrder, varOrder := buildSortOrderClauses(sortBy)

	var pageCandidates []listCandidate
	switch {
	case baseTotal > 0 && varTotal == 0:
		var err error
		pageCandidates, err = s.queryBaseCandidates(ctx, rf, baseOrder, start, pageSize)
		if err != nil {
			return nil, 0, err
		}
	case baseTotal == 0 && varTotal > 0:
		var err error
		pageCandidates, err = s.queryVariantCandidates(ctx, rf, varOrder, start, pageSize)
		if err != nil {
			return nil, 0, err
		}
	default:
		baseRows, err := s.queryBaseCandidates(ctx, rf, baseOrder, 0, end)
		if err != nil {
			return nil, 0, err
		}
		varRows, err := s.queryVariantCandidates(ctx, rf, varOrder, 0, end)
		if err != nil {
			return nil, 0, err
		}
		merged := make([]listCandidate, 0, len(baseRows)+len(varRows))
		merged = append(merged, baseRows...)
		merged = append(merged, varRows...)
		sortCandidates(merged, sortBy)
		if start >= len(merged) {
			return []contract.EffectiveHardwareItem{}, total, nil
		}
		if end > len(merged) {
			end = len(merged)
		}
		pageCandidates = merged[start:end]
	}

	items, err := s.hydrateCandidates(ctx, pageCandidates)
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (s *Service) listEffectiveByVRAM(
	ctx context.Context,
	rf resolvedFilter,
	sortBy string,
	page, pageSize int,
) ([]contract.EffectiveHardwareItem, int64, error) {
	type baseVRAMRow struct {
		ID       uint64  `gorm:"column:id"`
		ChipID   *uint64 `gorm:"column:chip_id"`
		Slug     string  `gorm:"column:slug"`
		SpecJSON string  `gorm:"column:spec_json"`
	}
	type varVRAMRow struct {
		ID            uint64  `gorm:"column:id"`
		ProductID     uint64  `gorm:"column:product_id"`
		Slug          string  `gorm:"column:slug"`
		DeltaSpecJSON string  `gorm:"column:delta_spec_json"`
		ChipID        *uint64 `gorm:"column:chip_id"`
		ProdSpecJSON  string  `gorm:"column:prod_spec_json"`
	}

	var baseRows []baseVRAMRow
	if rf.includeBase {
		q := s.applyBaseFilters(
			s.db.WithContext(ctx).Table("terax_product").Select("`id`, `chip_id`, `slug`, `spec_json`"),
			rf,
		)
		if err := q.Find(&baseRows).Error; err != nil {
			return nil, 0, err
		}
	}

	var varRows []varVRAMRow
	if rf.includeVariant {
		vq := s.applyVariantFilters(
			s.db.WithContext(ctx).Table("terax_variant v").
				Select("v.`id`, v.`product_id`, v.`slug`, v.`delta_spec_json`, p.`chip_id`, p.`spec_json` AS `prod_spec_json`").
				Joins("INNER JOIN `terax_product` p ON p.`id` = v.`product_id`"),
			rf,
		)
		if err := vq.Find(&varRows).Error; err != nil {
			return nil, 0, err
		}
	}

	total := int64(len(baseRows) + len(varRows))
	start, end, inRange := paginationBounds(page, pageSize, total)
	if !inRange {
		return []contract.EffectiveHardwareItem{}, total, nil
	}

	chipIDs := collectUniqueUint64(len(baseRows)+len(varRows), func(add func(uint64)) {
		for _, r := range baseRows {
			if r.ChipID != nil && *r.ChipID > 0 {
				add(*r.ChipID)
			}
		}
		for _, r := range varRows {
			if r.ChipID != nil && *r.ChipID > 0 {
				add(*r.ChipID)
			}
		}
	})
	chipBaseSpecs, err := s.loadChipSpecsByIDs(ctx, chipIDs)
	if err != nil {
		return nil, 0, err
	}

	candidates := make([]listCandidate, 0, len(baseRows)+len(varRows))
	for _, r := range baseRows {
		var chipSpec map[string]any
		if r.ChipID != nil {
			chipSpec = chipBaseSpecs[*r.ChipID]
		}
		prodSpec, _ := jsonmerge.ParseMap(r.SpecJSON)
		candidates = append(candidates, listCandidate{
			ProductID: r.ID,
			Slug:      r.Slug,
			VRAMGB:    resolveFloatField("vram_gb", chipSpec, prodSpec),
		})
	}
	for _, r := range varRows {
		var chipSpec map[string]any
		if r.ChipID != nil {
			chipSpec = chipBaseSpecs[*r.ChipID]
		}
		prodSpec, _ := jsonmerge.ParseMap(r.ProdSpecJSON)
		deltaSpec, _ := jsonmerge.ParseMap(r.DeltaSpecJSON)
		candidates = append(candidates, listCandidate{
			ProductID: r.ProductID,
			VariantID: r.ID,
			Slug:      r.Slug,
			VRAMGB:    resolveFloatField("vram_gb", chipSpec, prodSpec, deltaSpec),
		})
	}

	sortCandidates(candidates, sortBy)
	if start >= len(candidates) {
		return []contract.EffectiveHardwareItem{}, total, nil
	}
	if end > len(candidates) {
		end = len(candidates)
	}
	items, err := s.hydrateCandidates(ctx, candidates[start:end])
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

// paginationBounds 使用无乘法溢出的商余边界判断，防止极大 page 造成 (page-1)*pageSize 负下标 panic。
func paginationBounds(page, pageSize int, total int64) (start int, end int, inRange bool) {
	if total <= 0 || page <= 0 || pageSize <= 0 {
		return 0, 0, false
	}
	ps := int64(pageSize)
	q := total / ps
	r := total % ps
	p0 := int64(page - 1)
	if p0 > q || (p0 == q && r == 0) {
		return 0, 0, false
	}
	start64 := p0 * ps
	if start64 < 0 || start64 >= total || start64 > int64(math.MaxInt) {
		return 0, 0, false
	}
	end64 := start64 + ps
	if end64 < start64 || end64 > total {
		end64 = total
	}
	if end64 > int64(math.MaxInt) {
		end64 = int64(math.MaxInt)
	}
	return int(start64), int(end64), true
}

func (s *Service) hydrateCandidates(ctx context.Context, candidates []listCandidate) ([]contract.EffectiveHardwareItem, error) {
	if len(candidates) == 0 {
		return []contract.EffectiveHardwareItem{}, nil
	}

	prodIDs := collectUniqueUint64(len(candidates), func(add func(uint64)) {
		for _, c := range candidates {
			add(c.ProductID)
		}
	})
	varIDs := collectUniqueUint64(len(candidates), func(add func(uint64)) {
		for _, c := range candidates {
			if c.VariantID > 0 {
				add(c.VariantID)
			}
		}
	})

	prods, err := s.loadProductsByIDs(ctx, prodIDs)
	if err != nil {
		return nil, err
	}
	prodByID := make(map[uint64]ProductModel, len(prods))
	for _, p := range prods {
		prodByID[p.ID] = p
	}

	varByID := make(map[uint64]VariantModel, len(varIDs))
	if len(varIDs) > 0 {
		vars, err := s.loadVariantsByIDs(ctx, varIDs)
		if err != nil {
			return nil, err
		}
		for _, v := range vars {
			varByID[v.ID] = v
		}
	}

	chipIDs := collectUniqueUint64(len(prods), func(add func(uint64)) {
		for _, p := range prods {
			if p.ChipID != nil && *p.ChipID > 0 {
				add(*p.ChipID)
			}
		}
	})
	chipByID, err := s.loadChipsByIDs(ctx, chipIDs)
	if err != nil {
		return nil, err
	}

	bmByProd, bmByVar, err := s.loadBenchmarksForItems(ctx, prodIDs, varIDs)
	if err != nil {
		return nil, err
	}

	chipSpecsCache := make(map[uint64]map[string]any, len(chipByID))
	items := make([]contract.EffectiveHardwareItem, 0, len(candidates))
	for _, c := range candidates {
		p, ok := prodByID[c.ProductID]
		if !ok {
			continue
		}
		if c.VariantID > 0 {
			v, vok := varByID[c.VariantID]
			if !vok {
				continue
			}
			items = append(items, s.buildVariantItem(v, p, chipByID, chipSpecsCache, bmByProd, bmByVar))
		} else {
			items = append(items, s.buildProductItem(p, chipByID, chipSpecsCache, bmByProd))
		}
	}
	return items, nil
}

func (s *Service) buildProductItem(
	p ProductModel,
	chipByID map[uint64]ChipModel,
	chipSpecsCache map[uint64]map[string]any,
	bmByProd map[uint64][]contract.BenchmarkRec,
) contract.EffectiveHardwareItem {
	chipSpecs, arch, dieCode := resolveChipInfo(p.ChipID, chipByID, chipSpecsCache)
	prodSpecs, _ := jsonmerge.ParseMap(p.SpecJSON)
	rawExtras, _ := jsonmerge.ParseMap(p.RawExtrasJSON)
	eff := canonical.ResolveSpecs(chipSpecs, prodSpecs)
	enrichSpecsFromRawExtras(eff, rawExtras)
	return contract.EffectiveHardwareItem{
		ProductID:    p.ID,
		Slug:         p.Slug,
		Category:     p.Category,
		Kind:         contract.ItemKindBase,
		Brand:        p.Brand,
		Series:       p.Series,
		ModelName:    p.ModelName,
		DisplayName:  formatDisplayName(p.Brand, p.ModelName),
		ImageKey:     p.ImageKey,
		ImageURL:     s.resolveImageURL(p.ImageKey),
		Architecture: arch,
		DieCode:      dieCode,
		ReleaseYear:  p.ReleaseYear,
		MsrpCNY:      p.MsrpCNY,
		RefStreetCNY: p.RefStreetCNY,
		TierScore:    p.TierScore,
		TDPWatts:     p.TDPWatts,
		Tags:         parseStrSlice(p.TagsJSON),
		Specs:        eff,
		BaseSpecs:    eff,
		RawExtras:    rawExtras,
		Benchmarks:   bmByProd[p.ID],
	}
}

func (s *Service) buildVariantItem(
	v VariantModel,
	p ProductModel,
	chipByID map[uint64]ChipModel,
	chipSpecsCache map[uint64]map[string]any,
	bmByProd map[uint64][]contract.BenchmarkRec,
	bmByVar map[uint64][]contract.BenchmarkRec,
) contract.EffectiveHardwareItem {
	chipSpecs, arch, dieCode := resolveChipInfo(p.ChipID, chipByID, chipSpecsCache)
	prodSpecs, _ := jsonmerge.ParseMap(p.SpecJSON)
	prodRawExtras, _ := jsonmerge.ParseMap(p.RawExtrasJSON)
	deltaSpecs, _ := jsonmerge.ParseMap(v.DeltaSpecJSON)
	baseMerged := canonical.ResolveSpecs(chipSpecs, prodSpecs)
	enrichSpecsFromRawExtras(baseMerged, prodRawExtras)
	eff := canonical.ResolveSpecs(baseMerged, deltaSpecs)
	if nm := trimValidStr(deltaSpecs["process_nm_override"]); nm != "" {
		eff["process_nm"] = nm
	}
	// 若变体覆写了 cpu_cluster 但未显式指定 cores（如 7 核/5 核/6 核/4 核阉割版），按变体集群推导核数防止误继承父核数
	if deltaCluster := canonical.String(deltaSpecs, "cpu_cluster"); deltaCluster != "" && canonical.Int(deltaSpecs, "cores") <= 0 {
		if derived := canonical.DeriveSocCoreCount(deltaCluster); derived > 0 {
			eff["cores"] = derived
		}
	}

	tdp := p.TDPWatts
	if dt := canonical.Float64(deltaSpecs, "tdp_watts"); dt > 0 {
		tdp = dt
	} else if dt := canonical.Float64(deltaSpecs, "tdp_watts_override"); dt > 0 {
		tdp = dt
	}
	score := p.TierScore
	if v.TierScoreOverride > 0 {
		score = v.TierScoreOverride
	}
	kind := contract.ItemKindVariant
	if v.IsModded || v.Kind == "mod" {
		kind = contract.ItemKindMod
	}
	brand := v.Brand
	if brand == "" {
		brand = p.Brand
	}
	street := v.RefStreetCNY
	if street <= 0 {
		street = p.RefStreetCNY
	}
	bmsMerged := append([]contract.BenchmarkRec{}, bmByProd[p.ID]...)
	bmsMerged = append(bmsMerged, bmByVar[v.ID]...)
	imgKey := strings.TrimSpace(v.ImageKey)
	if imgKey == "" {
		imgKey = strings.TrimSpace(p.ImageKey)
	}
	return contract.EffectiveHardwareItem{
		ProductID:      p.ID,
		VariantID:      v.ID,
		Slug:           v.Slug,
		Category:       p.Category,
		Kind:           kind,
		Brand:          brand,
		Series:         p.Series,
		ModelName:      p.ModelName,
		VariantName:    v.VariantName,
		DisplayName:    v.VariantName,
		ImageKey:       imgKey,
		ImageURL:       s.resolveImageURL(imgKey),
		Architecture:   arch,
		DieCode:        dieCode,
		ReleaseYear:    p.ReleaseYear,
		MsrpCNY:        p.MsrpCNY,
		RefStreetCNY:   street,
		TierScore:      score,
		TDPWatts:       tdp,
		IsModded:       v.IsModded,
		ModType:        v.ModType,
		ModRiskLevel:   v.ModRiskLevel,
		DriverNotes:    v.DriverNotes,
		WarrantyPolicy: v.WarrantyPolicy,
		KnownPitfalls:  parseStrSlice(v.KnownPitfallsJSON),
		Tags:           mergeUniqueTags(parseStrSlice(p.TagsJSON), parseStrSlice(v.TagsJSON)),
		Specs:          eff,
		BaseSpecs:      baseMerged,
		DeltaSpecs:     deltaSpecs,
		ThermalPads:    parseThermalPads(v.ThermalPadsJSON),
		Benchmarks:     bmsMerged,
	}
}

func resolveChipInfo(
	chipID *uint64,
	chipByID map[uint64]ChipModel,
	chipSpecsCache map[uint64]map[string]any,
) (specs map[string]any, arch, dieCode string) {
	if chipID == nil {
		return nil, "", ""
	}
	c, ok := chipByID[*chipID]
	if !ok {
		return nil, "", ""
	}
	if cached, hit := chipSpecsCache[c.ID]; hit {
		return cached, c.Architecture, c.Code
	}
	parsed, _ := jsonmerge.ParseMap(c.BaseSpecJSON)
	if parsed == nil {
		parsed = map[string]any{}
	}
	// 注入 terax_chip.process_nm（GPU/CPU/SoC 共 8,000+ 颗芯片制程统一透出）
	if nm := trimValidStr(c.ProcessNM); nm != "" && isMissingSpec(parsed, "process_nm") {
		parsed["process_nm"] = nm
	}
	// 规范化芯片层别名键，消除前后端键名分裂与重复项
	if v, ok := parsed["max_memory_channels"]; ok {
		if isMissingSpec(parsed, "memory_channels") {
			parsed["memory_channels"] = v
		}
		delete(parsed, "max_memory_channels")
	}
	if v, ok := parsed["pcie_cpu_lanes"]; ok {
		if isMissingSpec(parsed, "pcie_lanes") {
			parsed["pcie_lanes"] = v
		}
		delete(parsed, "pcie_cpu_lanes")
	}
	if _, hasGb := parsed["die_density_gb"]; hasGb {
		if _, hasGbit := parsed["die_density_gbit"]; hasGbit {
			delete(parsed, "die_density_gb")
		}
	}
	if c.RawExtrasJSON != "" && c.RawExtrasJSON != "{}" && c.RawExtrasJSON != "null" {
		if chipRaw, err := jsonmerge.ParseMap(c.RawExtrasJSON); err == nil && len(chipRaw) > 0 {
			setIfPositive(parsed, "die_size_mm2", canonical.Float64(chipRaw, "die_size_mm2"), 50000)
			if isMissingSpec(parsed, "die_size_mm2") {
				setIfPositive(parsed, "die_size_mm2", parseLeadingFloat(chipRaw["die_size_raw"]), 50000)
			}
			setIfPositive(parsed, "transistors_b", canonical.Float64(chipRaw, "transistor_count_b"), 2000)
			setIfValidStr(parsed, "subpixel_layout", chipRaw["subpixel_layout"])
			setIfValidStr(parsed, "native_contrast", chipRaw["native_contrast"])
			setIfValidStr(parsed, "native_contrast", chipRaw["static_contrast"])
			setIfPositive(parsed, "sdr_brightness_nits", canonical.Float64(chipRaw, "typical_sdr_nits"), 2000)
			setIfPositive(parsed, "hdr_10pct_nits", canonical.Float64(chipRaw, "hdr_10pct_nits"), 10000)
			setIfValidStr(parsed, "dual_mode", chipRaw["dual_mode"])
			setIfPositive(parsed, "warranty_years", canonical.Float64(chipRaw, "warranty_typical_years"), 30)
			setIfValidStr(parsed, "pci_id", chipRaw["pci_id"])
			setIfValidStr(parsed, "memory_bus", chipRaw["memory_bus"])
			setIfValidStr(parsed, "ic_part_prefix", chipRaw["ic_part_prefix"])
		}
	}
	chipSpecsCache[c.ID] = parsed
	return parsed, c.Architecture, c.Code
}

// formatDisplayName 避免 ModelName 已带品牌前缀时机械拼接出 "Corsair Corsair ..." 等双重品牌名。
func formatDisplayName(brand, modelName string) string {
	b := strings.TrimSpace(brand)
	m := strings.TrimSpace(modelName)
	if b == "" {
		return m
	}
	if m == "" {
		return b
	}
	lb := strings.ToLower(b)
	lm := strings.ToLower(m)
	if lm == lb || strings.HasPrefix(lm, lb+" ") || strings.HasPrefix(lm, lb+"-") || strings.HasPrefix(lm, lb+"/") {
		return m
	}
	// 兼容无空格品牌前缀（如 AmpereOne、ARM610、ASUSPRO、IntelDX4、MSIMEG...）
	if len(m) > len(b) && strings.HasPrefix(lm, lb) {
		next := m[len(b)]
		if (next >= 'A' && next <= 'Z') || (next >= '0' && next <= '9') {
			return m
		}
	}
	return b + " " + m
}

func isMissingSpec(m map[string]any, key string) bool {
	if m == nil {
		return true
	}
	v, ok := m[key]
	if !ok || v == nil {
		return true
	}
	switch x := v.(type) {
	case string:
		return trimValidStr(x) == ""
	case float64:
		return x <= 0
	case int:
		return x <= 0
	case int64:
		return x <= 0
	}
	return false
}

func trimValidStr(v any) string {
	s, ok := v.(string)
	if !ok {
		return ""
	}
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	switch strings.ToLower(s) {
	case "none", "n/a", "na", "null", "unknown", "undisclosed", "?":
		return ""
	}
	return s
}

func setIfPositive(dst map[string]any, key string, val, maxReasonable float64) {
	if val <= 0 || (maxReasonable > 0 && val > maxReasonable) || !isMissingSpec(dst, key) {
		return
	}
	dst[key] = math.Round(val*1000) / 1000
}

func setIfValidStr(dst map[string]any, key string, raw any) {
	if !isMissingSpec(dst, key) {
		return
	}
	if s := trimValidStr(raw); s != "" {
		dst[key] = s
	}
}

func setIfBoolTrue(dst map[string]any, key string, raw any) {
	if b, ok := raw.(bool); ok && b && isMissingSpec(dst, key) {
		dst[key] = true
	}
}

func setIfNonEmptySliceStr(dst map[string]any, key string, raw any, maxItems int) {
	if !isMissingSpec(dst, key) || raw == nil {
		return
	}
	switch v := raw.(type) {
	case string:
		if s := trimValidStr(v); s != "" {
			dst[key] = s
		}
	case []any:
		parts := make([]string, 0, len(v))
		for _, item := range v {
			if s := trimValidStr(item); s != "" {
				parts = append(parts, s)
				if maxItems > 0 && len(parts) >= maxItems {
					break
				}
			}
		}
		if len(parts) > 0 {
			dst[key] = strings.Join(parts, " / ")
		}
	}
}

func parseLeadingFloat(raw any) float64 {
	s, ok := raw.(string)
	if !ok {
		return 0
	}
	s = strings.TrimSpace(s)
	start := -1
	end := -1
	hasDot := false
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if ch >= '0' && ch <= '9' {
			if start == -1 {
				start = i
			}
			end = i + 1
		} else if ch == '.' && start != -1 && !hasDot {
			hasDot = true
			end = i + 1
		} else if start != -1 {
			break
		}
	}
	if start == -1 || end <= start {
		return 0
	}
	var out float64
	_, _ = fmt.Sscanf(s[start:end], "%f", &out)
	return out
}

// enrichSpecsFromRawExtras 按字段白名单将 raw_extras_json 中已入库的结构化工程参数补入有效规格视图（零 switch category、零额外查询、不改写原始 DB）。
func enrichSpecsFromRawExtras(eff, raw map[string]any) {
	if len(raw) == 0 || eff == nil {
		return
	}
	// 计算芯 / GPU / CPU 通用频率与物理参数
	isCPUStyle := !isMissingSpec(eff, "cores") || !isMissingSpec(eff, "socket")
	if mhz := canonical.Float64(raw, "base_clock_mhz"); mhz > 0 && mhz <= 12000 {
		if isCPUStyle {
			if isMissingSpec(eff, "base_clock_ghz") {
				eff["base_clock_ghz"] = math.Round((mhz/1000.0)*100) / 100
			}
		} else {
			setIfPositive(eff, "base_clock_mhz", mhz, 10000)
		}
	}
	if !isCPUStyle {
		setIfPositive(eff, "boost_clock_mhz", canonical.Float64(raw, "boost_clock_mhz"), 10000)
	}
	setIfPositive(eff, "fp32_tflops", canonical.Float64(raw, "fp32_tflops"), 5000)
	setIfPositive(eff, "fp32_tflops", canonical.Float64(raw, "gpu_fp32_tflops"), 500)
	setIfPositive(eff, "fp64_tflops", canonical.Float64(raw, "fp64_tflops"), 5000)
	setIfPositive(eff, "fp16_sparse_tflops", canonical.Float64(raw, "fp16_sparse_tflops"), 20000)
	setIfPositive(eff, "fp16_dense_fp16acc_tflops", canonical.Float64(raw, "fp16_dense_fp16acc_tflops"), 10000)
	setIfPositive(eff, "fp8_sparse_tops", canonical.Float64(raw, "fp8_sparse_tops"), 40000)
	setIfPositive(eff, "fp4_sparse_tops", canonical.Float64(raw, "fp4_sparse_tops"), 80000)
	setIfValidStr(eff, "fp16_compute_basis", raw["fp16_compute_basis"])
	setIfPositive(eff, "rop_count", canonical.Float64(raw, "rop_count"), 4096)
	setIfPositive(eff, "tmu_count", canonical.Float64(raw, "tmu_count"), 8192)
	setIfValidStr(eff, "gpu_die", raw["gpu_die"])
	setIfValidStr(eff, "form_factor", raw["form_factor"])
	setIfPositive(eff, "die_size_mm2", canonical.Float64(raw, "die_size_mm2"), 50000)
	if isMissingSpec(eff, "die_size_mm2") {
		setIfPositive(eff, "die_size_mm2", parseLeadingFloat(raw["die_size_raw"]), 50000)
	}
	setIfPositive(eff, "transistors_b", canonical.Float64(raw, "transistor_count_b"), 2000)
	if isMissingSpec(eff, "transistors_b") {
		if tm := canonical.Float64(raw, "transistors_millions"); tm > 0 && tm < 2000000 {
			setIfPositive(eff, "transistors_b", math.Round((tm/1000.0)*1000)/1000, 2000)
		} else if tc := canonical.Float64(raw, "transistors"); tc > 1e6 {
			setIfPositive(eff, "transistors_b", math.Round((tc/1e9)*1000)/1000, 2000)
		} else if tc2 := canonical.Float64(raw, "transistor_count"); tc2 > 1e6 {
			setIfPositive(eff, "transistors_b", math.Round((tc2/1e9)*1000)/1000, 2000)
		}
	}
	setIfValidStr(eff, "tgp_range_w", raw["tgp_range_w"])
	setIfBoolTrue(eff, "ecc", raw["ecc_vram"])

	// CPU / SoC 缓存、内存上限、异构核、功耗墙与工程代号
	if l1kb := canonical.Float64(raw, "l1_cache_kb"); l1kb > 0 {
		setIfPositive(eff, "l1_cache_kb", l1kb, 131072)
	} else if dkb, ikb := canonical.Float64(raw, "l1_dcache_kb"), canonical.Float64(raw, "l1_icache_kb"); dkb > 0 || ikb > 0 {
		setIfPositive(eff, "l1_cache_kb", dkb+ikb, 131072)
	} else {
		setIfValidStr(eff, "l1_cache_kb", raw["l1_cache"])
	}
	if l2mb := canonical.Float64(raw, "l2_cache_mb"); l2mb > 0 {
		setIfPositive(eff, "l2_cache_mb", l2mb, 4096)
	} else if l2kb := canonical.Float64(raw, "l2_cache_kb"); l2kb > 0 {
		setIfPositive(eff, "l2_cache_mb", math.Round((l2kb/1024.0)*100)/100, 4096)
	}
	setIfPositive(eff, "l3_cache_mb", canonical.Float64(raw, "l3_cache_mb"), 4096)
	setIfPositive(eff, "slc_cache_mb", canonical.Float64(raw, "slc_cache_mb"), 512)
	if memGB := canonical.Float64(raw, "max_memory_gb"); memGB > 0 {
		setIfPositive(eff, "max_memory_gb", memGB, 131072)
	} else if memTB := canonical.Float64(raw, "max_memory_tb"); memTB > 0 {
		setIfPositive(eff, "max_memory_gb", math.Round(memTB*1024), 131072)
	}
	setIfValidStr(eff, "memory_spec", raw["memory_spec"])
	setIfBoolTrue(eff, "ecc", raw["ecc_supported"])
	setIfPositive(eff, "p_cores", canonical.Float64(raw, "p_cores"), 512)
	setIfPositive(eff, "e_cores", canonical.Float64(raw, "e_cores"), 512)
	setIfPositive(eff, "lp_e_cores", canonical.Float64(raw, "lp_e_cores"), 128)
	if isMissingSpec(eff, "igpu_cores") {
		setIfPositive(eff, "gpu_cores", canonical.Float64(raw, "gpu_cores"), 1024)
	}
	setIfPositive(eff, "max_turbo_power_w", canonical.Float64(raw, "max_turbo_power_w"), 2000)
	setIfPositive(eff, "max_turbo_power_w", canonical.Float64(raw, "max_turbo_power_watts"), 2000)
	if tj := canonical.Float64(raw, "tjmax"); tj > 0 {
		setIfPositive(eff, "tjmax_c", tj, 150)
	} else {
		setIfPositive(eff, "tjmax_c", parseLeadingFloat(raw["tjmax"]), 150)
	}
	setIfValidStr(eff, "ctdp_range", raw["ctdp"])
	if isMissingSpec(eff, "unlocked") {
		if b, ok := raw["unlocked"].(bool); ok {
			eff["unlocked"] = b
		} else if s, ok := raw["unlocked"].(string); ok {
			low := strings.ToLower(strings.TrimSpace(s))
			if low == "yes" || low == "true" {
				eff["unlocked"] = true
			} else if low == "no" || low == "false" {
				eff["unlocked"] = false
			}
		}
	}
	if isMissingSpec(eff, "instruction_set") {
		setIfValidStr(eff, "isa", raw["isa"])
	}
	setIfValidStr(eff, "codename", raw["codename"])
	setIfNonEmptySliceStr(eff, "opn_codes", raw["opn_codes"], 0)
	setIfNonEmptySliceStr(eff, "s_spec_codes", raw["s_spec_codes"], 0)
	setIfNonEmptySliceStr(eff, "steppings", raw["steppings"], 0)
	setIfBoolTrue(eff, "amx_support", raw["amx_support"])
	setIfPositive(eff, "gpu_clock_mhz", canonical.Float64(raw, "gpu_clock_mhz"), 5000)
	setIfValidStr(eff, "foundry", raw["foundry"])
	setIfValidStr(eff, "isp_spec", raw["isp_spec"])
	setIfValidStr(eff, "dsp_npu_raw", raw["dsp_npu_raw"])
	setIfValidStr(eff, "dsp_npu_raw", raw["apu_raw"])
	setIfNonEmptySliceStr(eff, "representative_devices", raw["representative_devices"], 0)

	// 显示器（仅当 max_brightness_nits 处于合理 SDR 区间且严格小于 HDR 峰值时才回填 SDR，杜绝把 HDR 峰值误标成 SDR！）
	if maxNits := canonical.Float64(raw, "max_brightness_nits"); maxNits > 0 && maxNits < 500 {
		hdrNits := canonical.Float64(eff, "hdr_peak_nits")
		if hdrNits <= 0 || maxNits < hdrNits-1 {
			setIfPositive(eff, "sdr_brightness_nits", maxNits, 500)
		}
	}
	// 已有精确 static_contrast 时移除芯片层同义 native_contrast，避免详情页双行同名
	if !isMissingSpec(eff, "static_contrast") {
		delete(eff, "native_contrast")
	}
	setIfValidStr(eff, "dual_mode", raw["dual_mode"])

	// 主板、电源、内存、存储、整机与扩展卡高价值工程参数
	setIfValidStr(eff, "audio_codec", raw["audio_codec"])
	setIfPositive(eff, "sata_ports", canonical.Float64(raw, "sata_ports"), 64)
	if isMissingSpec(eff, "ecc_support") {
		setIfBoolTrue(eff, "ecc", raw["ecc_support"])
	}
	if _, hasMoboBC := eff["back_connect"]; !hasMoboBC {
		setIfBoolTrue(eff, "supports_back_connect_mobo", raw["back_connect"])
	}
	setIfNonEmptySliceStr(eff, "part_number", raw["part_numbers"], 2)
	setIfValidStr(eff, "spl_tier", raw["spl_tier"])
	setIfValidStr(eff, "oem_odm", raw["oem_odm"])
	setIfValidStr(eff, "platform_code_raw", raw["platform_code_raw"])
	setIfValidStr(eff, "controller_ic", raw["controller_ic"])
	setIfValidStr(eff, "supervisor_ic", raw["supervisor_ic"])
	setIfPositive(eff, "rated_temp_c", canonical.Float64(raw, "rated_temp_c"), 100)
	setIfValidStr(eff, "input_voltage_range", raw["input_voltage_range"])
	setIfValidStr(eff, "cybenetics_noise", raw["cybenetics_noise"])
	setIfValidStr(eff, "pplp_rating", raw["pplp_115v"])
	setIfValidStr(eff, "pplp_rating", raw["pplp_230v"])
	setIfValidStr(eff, "pplp_noise", raw["pplp_noise"])
	setIfPositive(eff, "sata_count", canonical.Float64(raw, "sata_count"), 64)
	setIfPositive(eff, "eps_8pin_count", canonical.Float64(raw, "eps_8pin_count"), 16)
	setIfPositive(eff, "warranty_years", canonical.Float64(raw, "warranty_years"), 30)
	setIfBoolTrue(eff, "bdiefinder_verified", raw["bdiefinder_verified"])
	setIfValidStr(eff, "newmaxx_config", raw["newmaxx_config"])
	setIfValidStr(eff, "newmaxx_notes", raw["newmaxx_notes"])
	setIfPositive(eff, "workload_tb_per_year", canonical.Float64(raw, "workload_tb_per_year"), 5000)
	setIfValidStr(eff, "model_code", raw["model_code"])
	setIfValidStr(eff, "plp_notes", raw["plp_notes"])
	setIfPositive(eff, "backblaze_afr", canonical.Float64(raw, "backblaze_afr"), 100)
	setIfValidStr(eff, "vram_allocation_note", raw["vram_allocation_note"])
	setIfNonEmptySliceStr(eff, "estimated_fields", raw["estimated_fields"], 0)
	setIfValidStr(eff, "tdp_method", raw["tdp_method"])
	setIfValidStr(eff, "price_source", raw["price_source"])
	setIfValidStr(eff, "msrp_cny_source", raw["msrp_cny_source"])
}

func (s *Service) applyBaseFilters(q *gorm.DB, rf resolvedFilter) *gorm.DB {
	q = q.Where("`status` = ?", "active")
	if len(rf.categories) == 1 {
		q = q.Where("`category` = ?", rf.categories[0])
	} else if len(rf.categories) > 1 {
		q = q.Where("`category` IN ?", rf.categories)
	}
	if rf.brand != "" {
		q = q.Where("`brand` = ?", rf.brand)
	}
	if len(rf.archChipIDs) > 0 {
		q = q.Where("`chip_id` IN ?", rf.archChipIDs)
	}
	if rf.yearMin > 0 {
		q = q.Where("`release_year` >= ?", rf.yearMin)
	}
	if rf.yearMax > 0 {
		q = q.Where("`release_year` > 0 AND `release_year` <= ?", rf.yearMax)
	}
	if rf.pricedOnly {
		q = q.Where("`ref_street_cny` > 0")
	}
	if rf.priceMin > 0 {
		q = q.Where("`ref_street_cny` >= ?", rf.priceMin)
	}
	if rf.priceMax > 0 {
		q = q.Where("`ref_street_cny` > 0 AND `ref_street_cny` <= ?", rf.priceMax)
	}
	if rf.tdpMin > 0 {
		q = q.Where("`tdp_watts` >= ?", rf.tdpMin)
	}
	if rf.tdpMax > 0 {
		q = q.Where("`tdp_watts` > 0 AND `tdp_watts` <= ?", rf.tdpMax)
	}
	if rf.hasBenchmarks {
		q = q.Where("EXISTS (SELECT 1 FROM `terax_benchmark` b WHERE b.`product_id` = `terax_product`.`id`)")
	}
	if rf.like != "" {
		if len(rf.matchedChipIDs) > 0 {
			q = q.Where(
				"(`search_text` LIKE ? ESCAPE '!' OR `slug` LIKE ? ESCAPE '!' OR `brand` LIKE ? ESCAPE '!' OR `model_name` LIKE ? ESCAPE '!' OR CONCAT(`brand`, ' ', `model_name`) LIKE ? ESCAPE '!' OR `chip_id` IN ?)",
				rf.like, rf.like, rf.like, rf.like, rf.like, rf.matchedChipIDs,
			)
		} else {
			q = q.Where(
				"(`search_text` LIKE ? ESCAPE '!' OR `slug` LIKE ? ESCAPE '!' OR `brand` LIKE ? ESCAPE '!' OR `model_name` LIKE ? ESCAPE '!' OR CONCAT(`brand`, ' ', `model_name`) LIKE ? ESCAPE '!')",
				rf.like, rf.like, rf.like, rf.like, rf.like,
			)
		}
	}
	return q
}

func (s *Service) applyVariantFilters(q *gorm.DB, rf resolvedFilter) *gorm.DB {
	q = q.Where("p.`status` = ?", "active")
	if len(rf.categories) == 1 {
		q = q.Where("p.`category` = ?", rf.categories[0])
	} else if len(rf.categories) > 1 {
		q = q.Where("p.`category` IN ?", rf.categories)
	}
	if rf.moddedOnly != nil {
		q = q.Where("v.`is_modded` = ?", *rf.moddedOnly)
	}
	if rf.brand != "" {
		q = q.Where("((v.`brand` <> '' AND v.`brand` = ?) OR (v.`brand` = '' AND p.`brand` = ?))", rf.brand, rf.brand)
	}
	if len(rf.archChipIDs) > 0 {
		q = q.Where("p.`chip_id` IN ?", rf.archChipIDs)
	}
	if rf.yearMin > 0 {
		q = q.Where("p.`release_year` >= ?", rf.yearMin)
	}
	if rf.yearMax > 0 {
		q = q.Where("p.`release_year` > 0 AND p.`release_year` <= ?", rf.yearMax)
	}
	const effPriceExpr = "CASE WHEN v.`ref_street_cny` > 0 THEN v.`ref_street_cny` ELSE p.`ref_street_cny` END"
	if rf.pricedOnly {
		q = q.Where(effPriceExpr + " > 0")
	}
	if rf.priceMin > 0 {
		q = q.Where(effPriceExpr+" >= ?", rf.priceMin)
	}
	if rf.priceMax > 0 {
		q = q.Where(effPriceExpr+" > 0 AND "+effPriceExpr+" <= ?", rf.priceMax)
	}
	if rf.tdpMin > 0 {
		q = q.Where("p.`tdp_watts` >= ?", rf.tdpMin)
	}
	if rf.tdpMax > 0 {
		q = q.Where("p.`tdp_watts` > 0 AND p.`tdp_watts` <= ?", rf.tdpMax)
	}
	if rf.hasBenchmarks {
		q = q.Where("EXISTS (SELECT 1 FROM `terax_benchmark` b WHERE b.`product_id` = p.`id` AND (b.`variant_id` = 0 OR b.`variant_id` = v.`id`))")
	}
	if rf.like != "" {
		if len(rf.matchedChipIDs) > 0 {
			q = q.Where(
				"(v.`search_text` LIKE ? ESCAPE '!' OR v.`slug` LIKE ? ESCAPE '!' OR v.`variant_name` LIKE ? ESCAPE '!' OR v.`brand` LIKE ? ESCAPE '!' OR p.`search_text` LIKE ? ESCAPE '!' OR p.`model_name` LIKE ? ESCAPE '!' OR p.`brand` LIKE ? ESCAPE '!' OR CONCAT(p.`brand`, ' ', p.`model_name`) LIKE ? ESCAPE '!' OR p.`chip_id` IN ?)",
				rf.like, rf.like, rf.like, rf.like, rf.like, rf.like, rf.like, rf.like, rf.matchedChipIDs,
			)
		} else {
			q = q.Where(
				"(v.`search_text` LIKE ? ESCAPE '!' OR v.`slug` LIKE ? ESCAPE '!' OR v.`variant_name` LIKE ? ESCAPE '!' OR v.`brand` LIKE ? ESCAPE '!' OR p.`search_text` LIKE ? ESCAPE '!' OR p.`model_name` LIKE ? ESCAPE '!' OR p.`brand` LIKE ? ESCAPE '!' OR CONCAT(p.`brand`, ' ', p.`model_name`) LIKE ? ESCAPE '!')",
				rf.like, rf.like, rf.like, rf.like, rf.like, rf.like, rf.like, rf.like,
			)
		}
	}
	return q
}

func buildSortOrderClauses(sortBy string) (baseOrder, varOrder string) {
	const effVarPrice = "CASE WHEN v.`ref_street_cny` > 0 THEN v.`ref_street_cny` ELSE p.`ref_street_cny` END"
	const effVarTier = "CASE WHEN v.`tier_score_override` > 0 THEN v.`tier_score_override` ELSE p.`tier_score` END"
	switch sortBy {
	case "tier_asc":
		return "CASE WHEN `tier_score` > 0 THEN 0 ELSE 1 END ASC, `tier_score` ASC, `slug` ASC",
			"CASE WHEN " + effVarTier + " > 0 THEN 0 ELSE 1 END ASC, " + effVarTier + " ASC, v.`slug` ASC"
	case "price_asc":
		return "CASE WHEN `ref_street_cny` > 0 THEN 0 ELSE 1 END ASC, `ref_street_cny` ASC, `slug` ASC",
			"CASE WHEN " + effVarPrice + " > 0 THEN 0 ELSE 1 END ASC, " + effVarPrice + " ASC, v.`slug` ASC"
	case "price_desc":
		return "`ref_street_cny` DESC, `slug` ASC",
			effVarPrice + " DESC, v.`slug` ASC"
	case "tdp_desc":
		return "`tdp_watts` DESC, `slug` ASC",
			"p.`tdp_watts` DESC, v.`slug` ASC"
	case "tdp_asc":
		return "CASE WHEN `tdp_watts` > 0 THEN 0 ELSE 1 END ASC, `tdp_watts` ASC, `slug` ASC",
			"CASE WHEN p.`tdp_watts` > 0 THEN 0 ELSE 1 END ASC, p.`tdp_watts` ASC, v.`slug` ASC"
	case "release_desc":
		return "`release_year` DESC, `slug` ASC",
			"p.`release_year` DESC, v.`slug` ASC"
	case "release_asc":
		return "CASE WHEN `release_year` > 0 THEN 0 ELSE 1 END ASC, `release_year` ASC, `slug` ASC",
			"CASE WHEN p.`release_year` > 0 THEN 0 ELSE 1 END ASC, p.`release_year` ASC, v.`slug` ASC"
	case "name_asc":
		return "CONCAT(`brand`, ' ', `model_name`) ASC, `slug` ASC",
			"v.`variant_name` ASC, v.`slug` ASC"
	case "name_desc":
		return "CONCAT(`brand`, ' ', `model_name`) DESC, `slug` ASC",
			"v.`variant_name` DESC, v.`slug` ASC"
	default:
		return "`tier_score` DESC, `slug` ASC",
			effVarTier + " DESC, v.`slug` ASC"
	}
}

func posFirstAsc(a, b float64, slugA, slugB string) bool {
	pa, pb := a > 0, b > 0
	if pa != pb {
		return pa
	}
	if a == b {
		return slugA < slugB
	}
	return a < b
}

func sortCandidates(list []listCandidate, sortBy string) {
	switch sortBy {
	case "tier_asc":
		sort.Slice(list, func(i, j int) bool {
			return posFirstAsc(list[i].TierScore, list[j].TierScore, list[i].Slug, list[j].Slug)
		})
	case "price_asc":
		sort.Slice(list, func(i, j int) bool {
			return posFirstAsc(list[i].RefStreetCNY, list[j].RefStreetCNY, list[i].Slug, list[j].Slug)
		})
	case "price_desc":
		sort.Slice(list, func(i, j int) bool {
			if list[i].RefStreetCNY == list[j].RefStreetCNY {
				return list[i].Slug < list[j].Slug
			}
			return list[i].RefStreetCNY > list[j].RefStreetCNY
		})
	case "tdp_desc":
		sort.Slice(list, func(i, j int) bool {
			if list[i].TDPWatts == list[j].TDPWatts {
				return list[i].Slug < list[j].Slug
			}
			return list[i].TDPWatts > list[j].TDPWatts
		})
	case "tdp_asc":
		sort.Slice(list, func(i, j int) bool {
			return posFirstAsc(list[i].TDPWatts, list[j].TDPWatts, list[i].Slug, list[j].Slug)
		})
	case "vram_desc":
		sort.Slice(list, func(i, j int) bool {
			if list[i].VRAMGB == list[j].VRAMGB {
				return list[i].Slug < list[j].Slug
			}
			return list[i].VRAMGB > list[j].VRAMGB
		})
	case "vram_asc":
		sort.Slice(list, func(i, j int) bool {
			return posFirstAsc(list[i].VRAMGB, list[j].VRAMGB, list[i].Slug, list[j].Slug)
		})
	case "release_desc":
		sort.Slice(list, func(i, j int) bool {
			if list[i].ReleaseYear == list[j].ReleaseYear {
				return list[i].Slug < list[j].Slug
			}
			return list[i].ReleaseYear > list[j].ReleaseYear
		})
	case "release_asc":
		sort.Slice(list, func(i, j int) bool {
			return posFirstAsc(float64(list[i].ReleaseYear), float64(list[j].ReleaseYear), list[i].Slug, list[j].Slug)
		})
	case "name_asc":
		sort.Slice(list, func(i, j int) bool {
			la, lb := strings.ToLower(list[i].DisplayName), strings.ToLower(list[j].DisplayName)
			if la == lb {
				return list[i].Slug < list[j].Slug
			}
			return la < lb
		})
	case "name_desc":
		sort.Slice(list, func(i, j int) bool {
			la, lb := strings.ToLower(list[i].DisplayName), strings.ToLower(list[j].DisplayName)
			if la == lb {
				return list[i].Slug < list[j].Slug
			}
			return la > lb
		})
	default:
		sort.Slice(list, func(i, j int) bool {
			if list[i].TierScore == list[j].TierScore {
				return list[i].Slug < list[j].Slug
			}
			return list[i].TierScore > list[j].TierScore
		})
	}
}

func (s *Service) queryBaseCandidates(
	ctx context.Context,
	rf resolvedFilter,
	orderClause string,
	offset, limit int,
) ([]listCandidate, error) {
	var rows []struct {
		ID           uint64  `gorm:"column:id"`
		Slug         string  `gorm:"column:slug"`
		Brand        string  `gorm:"column:brand"`
		ModelName    string  `gorm:"column:model_name"`
		TierScore    float64 `gorm:"column:tier_score"`
		RefStreetCNY float64 `gorm:"column:ref_street_cny"`
		TDPWatts     float64 `gorm:"column:tdp_watts"`
		ReleaseYear  int     `gorm:"column:release_year"`
	}
	q := s.applyBaseFilters(
		s.db.WithContext(ctx).Table("terax_product").Select("`id`, `slug`, `brand`, `model_name`, `tier_score`, `ref_street_cny`, `tdp_watts`, `release_year`"),
		rf,
	).Order(orderClause)
	if offset > 0 {
		q = q.Offset(offset)
	}
	if limit > 0 {
		q = q.Limit(limit)
	}
	if err := q.Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]listCandidate, 0, len(rows))
	for _, r := range rows {
		out = append(out, listCandidate{
			ProductID:    r.ID,
			Slug:         r.Slug,
			DisplayName:  strings.TrimSpace(r.Brand + " " + r.ModelName),
			TierScore:    r.TierScore,
			RefStreetCNY: r.RefStreetCNY,
			TDPWatts:     r.TDPWatts,
			ReleaseYear:  r.ReleaseYear,
		})
	}
	return out, nil
}

func (s *Service) queryVariantCandidates(
	ctx context.Context,
	rf resolvedFilter,
	orderClause string,
	offset, limit int,
) ([]listCandidate, error) {
	var rows []struct {
		ID                uint64  `gorm:"column:id"`
		ProductID         uint64  `gorm:"column:product_id"`
		Slug              string  `gorm:"column:slug"`
		VariantName       string  `gorm:"column:variant_name"`
		RefStreetCNY      float64 `gorm:"column:ref_street_cny"`
		TierScoreOverride float64 `gorm:"column:tier_score_override"`
		ProdRefStreetCNY  float64 `gorm:"column:prod_ref_street_cny"`
		ProdTierScore     float64 `gorm:"column:prod_tier_score"`
		TDPWatts          float64 `gorm:"column:tdp_watts"`
		ReleaseYear       int     `gorm:"column:release_year"`
	}
	q := s.applyVariantFilters(
		s.db.WithContext(ctx).Table("terax_variant v").
			Select("v.`id`, v.`product_id`, v.`slug`, v.`variant_name`, v.`ref_street_cny`, v.`tier_score_override`, p.`ref_street_cny` AS `prod_ref_street_cny`, p.`tier_score` AS `prod_tier_score`, p.`tdp_watts`, p.`release_year`").
			Joins("INNER JOIN `terax_product` p ON p.`id` = v.`product_id`"),
		rf,
	).Order(orderClause)
	if offset > 0 {
		q = q.Offset(offset)
	}
	if limit > 0 {
		q = q.Limit(limit)
	}
	if err := q.Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]listCandidate, 0, len(rows))
	for _, r := range rows {
		score := r.ProdTierScore
		if r.TierScoreOverride > 0 {
			score = r.TierScoreOverride
		}
		street := r.RefStreetCNY
		if street <= 0 {
			street = r.ProdRefStreetCNY
		}
		out = append(out, listCandidate{
			ProductID:    r.ProductID,
			VariantID:    r.ID,
			Slug:         r.Slug,
			DisplayName:  r.VariantName,
			TierScore:    score,
			RefStreetCNY: street,
			TDPWatts:     r.TDPWatts,
			ReleaseYear:  r.ReleaseYear,
		})
	}
	return out, nil
}

func (s *Service) findChipIDsByKeyword(ctx context.Context, like string) ([]uint64, error) {
	var ids []uint64
	if err := s.db.WithContext(ctx).
		Model(&ChipModel{}).
		Where("LOWER(`code`) LIKE ? ESCAPE '!' OR LOWER(`architecture`) LIKE ? ESCAPE '!'", like, like).
		Pluck("`id`", &ids).Error; err != nil {
		return nil, err
	}
	return ids, nil
}

func (s *Service) findChipIDsByArchitecture(ctx context.Context, arch string) ([]uint64, error) {
	var ids []uint64
	if err := s.db.WithContext(ctx).
		Model(&ChipModel{}).
		Where("`architecture` = ?", arch).
		Pluck("`id`", &ids).Error; err != nil {
		return nil, err
	}
	return ids, nil
}

func (s *Service) loadActiveProductsBySlugs(ctx context.Context, slugs []string) ([]ProductModel, error) {
	out := make([]ProductModel, 0, len(slugs))
	for start := 0; start < len(slugs); start += queryChunkSize {
		end := minInt(start+queryChunkSize, len(slugs))
		var chunk []ProductModel
		if err := s.db.WithContext(ctx).Where("`status` = ? AND `slug` IN ?", "active", slugs[start:end]).Find(&chunk).Error; err != nil {
			return nil, err
		}
		out = append(out, chunk...)
	}
	return out, nil
}

func (s *Service) loadVariantsBySlugs(ctx context.Context, slugs []string) ([]VariantModel, error) {
	out := make([]VariantModel, 0, len(slugs))
	for start := 0; start < len(slugs); start += queryChunkSize {
		end := minInt(start+queryChunkSize, len(slugs))
		var chunk []VariantModel
		if err := s.db.WithContext(ctx).Where("`slug` IN ?", slugs[start:end]).Find(&chunk).Error; err != nil {
			return nil, err
		}
		out = append(out, chunk...)
	}
	return out, nil
}

func (s *Service) loadActiveProductsByIDs(ctx context.Context, ids []uint64) ([]ProductModel, error) {
	out := make([]ProductModel, 0, len(ids))
	for start := 0; start < len(ids); start += queryChunkSize {
		end := minInt(start+queryChunkSize, len(ids))
		var chunk []ProductModel
		if err := s.db.WithContext(ctx).Where("`id` IN ? AND `status` = ?", ids[start:end], "active").Find(&chunk).Error; err != nil {
			return nil, err
		}
		out = append(out, chunk...)
	}
	return out, nil
}

func (s *Service) loadProductsByIDs(ctx context.Context, ids []uint64) ([]ProductModel, error) {
	out := make([]ProductModel, 0, len(ids))
	for start := 0; start < len(ids); start += queryChunkSize {
		end := minInt(start+queryChunkSize, len(ids))
		var chunk []ProductModel
		if err := s.db.WithContext(ctx).Where("`id` IN ?", ids[start:end]).Find(&chunk).Error; err != nil {
			return nil, err
		}
		out = append(out, chunk...)
	}
	return out, nil
}

func (s *Service) loadVariantsByIDs(ctx context.Context, ids []uint64) ([]VariantModel, error) {
	out := make([]VariantModel, 0, len(ids))
	for start := 0; start < len(ids); start += queryChunkSize {
		end := minInt(start+queryChunkSize, len(ids))
		var chunk []VariantModel
		if err := s.db.WithContext(ctx).Where("`id` IN ?", ids[start:end]).Find(&chunk).Error; err != nil {
			return nil, err
		}
		out = append(out, chunk...)
	}
	return out, nil
}

func (s *Service) loadChipsByIDs(ctx context.Context, ids []uint64) (map[uint64]ChipModel, error) {
	out := make(map[uint64]ChipModel, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	for start := 0; start < len(ids); start += queryChunkSize {
		end := minInt(start+queryChunkSize, len(ids))
		var chunk []ChipModel
		if err := s.db.WithContext(ctx).Where("`id` IN ?", ids[start:end]).Find(&chunk).Error; err != nil {
			return nil, err
		}
		for _, c := range chunk {
			out[c.ID] = c
		}
	}
	return out, nil
}

func (s *Service) loadChipSpecsByIDs(ctx context.Context, ids []uint64) (map[uint64]map[string]any, error) {
	out := make(map[uint64]map[string]any, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	for start := 0; start < len(ids); start += queryChunkSize {
		end := minInt(start+queryChunkSize, len(ids))
		var rows []struct {
			ID           uint64 `gorm:"column:id"`
			BaseSpecJSON string `gorm:"column:base_spec_json"`
		}
		if err := s.db.WithContext(ctx).Model(&ChipModel{}).Select("`id`, `base_spec_json`").Where("`id` IN ?", ids[start:end]).Find(&rows).Error; err != nil {
			return nil, err
		}
		for _, r := range rows {
			spec, _ := jsonmerge.ParseMap(r.BaseSpecJSON)
			out[r.ID] = spec
		}
	}
	return out, nil
}

func (s *Service) loadBenchmarksForItems(
	ctx context.Context,
	prodIDs, varIDs []uint64,
) (map[uint64][]contract.BenchmarkRec, map[uint64][]contract.BenchmarkRec, error) {
	bmByProd := make(map[uint64][]contract.BenchmarkRec)
	bmByVar := make(map[uint64][]contract.BenchmarkRec)
	if len(prodIDs) == 0 {
		return bmByProd, bmByVar, nil
	}

	appendRows := func(rows []BenchmarkModel) {
		for _, b := range rows {
			rec := contract.BenchmarkRec{
				ID: b.ID, ProductID: b.ProductID, VariantID: b.VariantID,
				Suite: b.Suite, Scenario: b.Scenario, Score: b.Score, Unit: b.Unit,
				PowerWatts: b.PowerWatts, TempC: b.TempC, Source: b.Source,
			}
			if b.VariantID > 0 {
				bmByVar[b.VariantID] = append(bmByVar[b.VariantID], rec)
			} else {
				bmByProd[b.ProductID] = append(bmByProd[b.ProductID], rec)
			}
		}
	}

	// 单批直接走 (product_id, variant_id) 联合索引一次拉回
	if len(prodIDs) <= queryChunkSize && len(varIDs) <= queryChunkSize {
		var rows []BenchmarkModel
		q := s.db.WithContext(ctx).Where("`product_id` IN ?", prodIDs)
		if len(varIDs) > 0 {
			q = q.Where("`variant_id` = 0 OR `variant_id` IN ?", varIDs)
		} else {
			q = q.Where("`variant_id` = 0")
		}
		if err := q.Find(&rows).Error; err != nil {
			return nil, nil, err
		}
		appendRows(rows)
		return bmByProd, bmByVar, nil
	}

	// 超大批次分块回表（例如离线快照单页 2000 条）
	for start := 0; start < len(prodIDs); start += queryChunkSize {
		end := minInt(start+queryChunkSize, len(prodIDs))
		var rows []BenchmarkModel
		if err := s.db.WithContext(ctx).Where("`product_id` IN ? AND `variant_id` = 0", prodIDs[start:end]).Find(&rows).Error; err != nil {
			return nil, nil, err
		}
		appendRows(rows)
	}
	if len(varIDs) > 0 {
		varSet := make(map[uint64]struct{}, len(varIDs))
		for _, id := range varIDs {
			varSet[id] = struct{}{}
		}
		for start := 0; start < len(prodIDs); start += queryChunkSize {
			end := minInt(start+queryChunkSize, len(prodIDs))
			var rows []BenchmarkModel
			if err := s.db.WithContext(ctx).Where("`product_id` IN ? AND `variant_id` > 0", prodIDs[start:end]).Find(&rows).Error; err != nil {
				return nil, nil, err
			}
			for _, b := range rows {
				if _, ok := varSet[b.VariantID]; ok {
					bmByVar[b.VariantID] = append(bmByVar[b.VariantID], contract.BenchmarkRec{
						ID: b.ID, ProductID: b.ProductID, VariantID: b.VariantID,
						Suite: b.Suite, Scenario: b.Scenario, Score: b.Score, Unit: b.Unit,
						PowerWatts: b.PowerWatts, TempC: b.TempC, Source: b.Source,
					})
				}
			}
		}
	}
	return bmByProd, bmByVar, nil
}

func resolveFloatField(key string, layers ...map[string]any) float64 {
	var cur any
	found := false
	for _, layer := range layers {
		if len(layer) == 0 {
			continue
		}
		if v, ok := layer[key]; ok {
			if v == nil {
				cur = nil
				found = false
			} else {
				cur = v
				found = true
			}
		}
	}
	if !found {
		return 0
	}
	return canonical.Float64(map[string]any{key: cur}, key)
}

func collectUniqueUint64(capHint int, visit func(add func(uint64))) []uint64 {
	seen := make(map[uint64]struct{}, capHint)
	out := make([]uint64, 0, capHint)
	visit(func(id uint64) {
		if id == 0 {
			return
		}
		if _, ok := seen[id]; !ok {
			seen[id] = struct{}{}
			out = append(out, id)
		}
	})
	return out
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func (s *Service) ListAIModels(ctx context.Context, taskType string) ([]contract.AIModelProfile, error) {
	var rows []AIModelRow
	q := s.db.WithContext(ctx).Order("`task_type` ASC, `params_billions` ASC")
	if taskType != "" {
		q = q.Where("`task_type` = ?", taskType)
	}
	if err := q.Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]contract.AIModelProfile, 0, len(rows))
	for _, r := range rows {
		out = append(out, toAIModel(r))
	}
	return out, nil
}

func (s *Service) GetAIModelBySlug(ctx context.Context, slug string) (*contract.AIModelProfile, error) {
	var r AIModelRow
	if err := s.db.WithContext(ctx).Where("`slug` = ?", slug).First(&r).Error; err != nil {
		return nil, err
	}
	m := toAIModel(r)
	return &m, nil
}

func (s *Service) ListGames(ctx context.Context, platform string) ([]contract.GameProfile, error) {
	var rows []GameProfileRow
	q := s.db.WithContext(ctx).Order("`platform` ASC, `id` ASC")
	if platform != "" {
		q = q.Where("`platform` = ?", platform)
	}
	if err := q.Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]contract.GameProfile, 0, len(rows))
	for _, r := range rows {
		out = append(out, toGame(r))
	}
	return out, nil
}

func (s *Service) GetGameBySlug(ctx context.Context, slug string) (*contract.GameProfile, error) {
	var r GameProfileRow
	if err := s.db.WithContext(ctx).Where("`slug` = ?", slug).First(&r).Error; err != nil {
		return nil, err
	}
	g := toGame(r)
	return &g, nil
}

func (s *Service) ListSNRules(ctx context.Context, brand string) ([]contract.SNRule, error) {
	var rows []SNRuleRow
	q := s.db.WithContext(ctx).Order("`brand` ASC, `id` ASC")
	if brand != "" {
		q = q.Where("`brand` = ?", brand)
	}
	if err := q.Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]contract.SNRule, 0, len(rows))
	for _, r := range rows {
		out = append(out, contract.SNRule{
			ID: r.ID, Brand: r.Brand, Category: r.Category, RuleName: r.RuleName,
			Pattern: r.Pattern, YearGroup: r.YearGroup, MonthGroup: r.MonthGroup,
			YearFormat: r.YearFormat, MonthFormat: r.MonthFormat,
			WarrantyYears: r.WarrantyYears, PersonalRMA: r.PersonalRMA,
			ExampleSN: r.ExampleSN, Notes: r.Notes,
		})
	}
	return out, nil
}

func toAIModel(r AIModelRow) contract.AIModelProfile {
	return contract.AIModelProfile{
		ID: r.ID, Slug: r.Slug, Name: r.Name, Family: r.Family, TaskType: r.TaskType,
		ParamsBillions: r.ParamsBillions, ActiveBillions: r.ActiveBillions,
		NumLayers: r.NumLayers, NumKVHeads: r.NumKVHeads, HeadDim: r.HeadDim,
		DefaultContext: r.DefaultContext, BaseVRAMGB: r.BaseVRAMGB, MinVRAMGB: r.MinVRAMGB,
		SupportsFP8: r.SupportsFP8, SupportsFP4: r.SupportsFP4,
		SupportedQuants: parseStrSlice(r.SupportedQuantsJSON),
		ReferenceNotes:  r.ReferenceNotes,
	}
}

func toGame(r GameProfileRow) contract.GameProfile {
	return contract.GameProfile{
		ID: r.ID, Slug: r.Slug, Name: r.Name, Platform: r.Platform, Genre: r.Genre,
		BaselineGPUScore: r.BaselineGPUScore, BaselineCPUScore: r.BaselineCPUScore,
		VRAM1080PGB: r.VRAM1080PGB, VRAM1440PGB: r.VRAM1440PGB, VRAM2160PGB: r.VRAM2160PGB,
		CPUBoundWeight: r.CPUBoundWeight, SupportsDLSS: r.SupportsDLSS,
		SupportsFSR: r.SupportsFSR, SupportsFG: r.SupportsFG, Notes: r.Notes,
	}
}

func parseStrSlice(raw string) []string {
	if raw == "" || raw == "null" {
		return nil
	}
	var out []string
	_ = json.Unmarshal([]byte(raw), &out)
	return out
}

func parseThermalPads(raw string) []contract.ThermalPad {
	if raw == "" || raw == "null" {
		return nil
	}
	var out []contract.ThermalPad
	_ = json.Unmarshal([]byte(raw), &out)
	return out
}

func mustMarshalJSON(v any, fallback string) string {
	b, err := json.Marshal(v)
	if err != nil || string(b) == "null" {
		return fallback
	}
	return string(b)
}

func mergeUniqueTags(a, b []string) []string {
	seen := make(map[string]struct{}, len(a)+len(b))
	out := make([]string, 0, len(a)+len(b))
	for _, list := range [][]string{a, b} {
		for _, t := range list {
			if _, ok := seen[t]; !ok && t != "" {
				seen[t] = struct{}{}
				out = append(out, t)
			}
		}
	}
	return out
}

func defaultStr(s, fb string) string {
	if strings.TrimSpace(s) == "" {
		return fb
	}
	return s
}
