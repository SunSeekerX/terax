package catalog

import (
	"context"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"terax_server/internal/core/contract"
	"terax_server/internal/core/host"
	ingcontract "terax_server/internal/drivers/ingestors/contract"
	"terax_server/internal/kit/jsonmerge"
)

const (
	importChunkSize = 250
	queryChunkSize  = 500
)

// ImportSeedBundle 幂等、分块批量导入标准化硬件种子（支持增量补丁与十万级高吞吐写入）。
// 严格遵循“先校验再提交”：开启写事务前即以 O(1) 映射 + DB 芯片回退完成全量品类驱动 ValidateSpec 校验。
func (s *Service) ImportSeedBundle(ctx context.Context, b *ingcontract.CanonicalSeedBundle) (map[string]int, error) {
	if b == nil {
		return nil, fmt.Errorf("seed bundle is nil")
	}
	if s.db == nil {
		return nil, fmt.Errorf("catalog db is nil")
	}

	// 1. 写前预校验：对 bundle 中未携带但已存在于 DB 的 chipCode 做一次批量回退读取，确保 ValidateSpec 语义完整。
	bundleChipCodes := make(map[string]struct{}, len(b.Chips))
	for _, c := range b.Chips {
		bundleChipCodes[c.Code] = struct{}{}
	}
	missingChipCodes := make([]string, 0)
	seenMissing := make(map[string]struct{})
	for _, p := range b.Products {
		if p.ChipCode == "" {
			continue
		}
		if _, inBundle := bundleChipCodes[p.ChipCode]; inBundle {
			continue
		}
		if _, dup := seenMissing[p.ChipCode]; !dup {
			seenMissing[p.ChipCode] = struct{}{}
			missingChipCodes = append(missingChipCodes, p.ChipCode)
		}
	}

	var fallbackChipSpecs map[string]map[string]any
	if len(missingChipCodes) > 0 {
		existingChips, err := loadChipBaseSpecsByCodes(s.db.WithContext(ctx), missingChipCodes)
		if err != nil {
			return nil, fmt.Errorf("load existing chips for validation: %w", err)
		}
		fallbackChipSpecs = existingChips
	}

	if err := validateSeedBundle(b, fallbackChipSpecs, false); err != nil {
		return nil, err
	}

	// 2. 分块批量 upsert（chunkSize=250），所有外键 ID 均通过 IN ? 批量解析，消除逐行 N+1 往返。
	counts := map[string]int{}
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 2.1 Chips
		if len(b.Chips) > 0 {
			chipRows := make([]ChipModel, 0, len(b.Chips))
			for _, c := range b.Chips {
				chipRows = append(chipRows, ChipModel{
					Code:          c.Code,
					Category:      c.Category,
					Vendor:        c.Vendor,
					Architecture:  c.Architecture,
					ProcessNM:     c.ProcessNM,
					BaseSpecJSON:  jsonmerge.MustJSON(c.BaseSpecs),
					RawExtrasJSON: jsonmerge.MustJSON(c.RawExtras),
				})
			}
			if err := upsertInChunks(tx, chipRows, clause.OnConflict{
				Columns:   []clause.Column{{Name: "code"}},
				DoUpdates: clause.AssignmentColumns([]string{"category", "vendor", "architecture", "process_nm", "base_spec_json", "raw_extras_json", "updated_at"}),
			}); err != nil {
				return fmt.Errorf("batch upsert chips: %w", err)
			}
			counts["chips"] = len(chipRows)
		}

		// 批量解析产品所需的 chip_id（覆盖本次新写入 + 历史已入库芯片）
		chipIDByCode := make(map[string]uint64)
		if len(b.Products) > 0 {
			neededChipCodes := collectUniqueStrings(len(b.Products), func(add func(string)) {
				for _, p := range b.Products {
					if p.ChipCode != "" {
						add(p.ChipCode)
					}
				}
			})
			if len(neededChipCodes) > 0 {
				var err error
				chipIDByCode, err = lookupChipIDsByCodes(tx, neededChipCodes)
				if err != nil {
					return fmt.Errorf("lookup chip ids: %w", err)
				}
			}
		}

		// 2.2 Products（使用条件表达式保留既有非空封面与已校准价格/天梯分，避免零值批量导入覆盖人工精选基线）
		if len(b.Products) > 0 {
			prodRows := make([]ProductModel, 0, len(b.Products))
			for _, p := range b.Products {
				var chipPtr *uint64
				if p.ChipCode != "" {
					if id, ok := chipIDByCode[p.ChipCode]; ok {
						idCopy := id
						chipPtr = &idCopy
					}
				}
				searchParts := []string{p.Slug, p.Brand, p.Series, p.ModelName, p.Category}
				searchParts = append(searchParts, p.Tags...)
				searchParts = append(searchParts, p.Aliases...)
				status := strings.TrimSpace(p.Status)
				if status == "" {
					status = "active"
				}
				prodRows = append(prodRows, ProductModel{
					Slug:          p.Slug,
					ChipID:        chipPtr,
					Category:      p.Category,
					Brand:         p.Brand,
					Series:        p.Series,
					ModelName:     p.ModelName,
					ReleaseYear:   p.ReleaseYear,
					MsrpCNY:       p.MsrpCNY,
					RefStreetCNY:  p.RefStreetCNY,
					TierScore:     p.TierScore,
					TDPWatts:      p.TDPWatts,
					Status:        status,
					ImageKey:      strings.TrimSpace(p.ImageKey),
					TagsJSON:      mustMarshalJSON(p.Tags, "[]"),
					SpecJSON:      jsonmerge.MustJSON(p.Specs),
					RawExtrasJSON: jsonmerge.MustJSON(p.RawExtras),
					SearchText:    strings.ToLower(strings.Join(searchParts, " ")),
				})
			}
			prodUpsert := clause.OnConflict{
				Columns: []clause.Column{{Name: "slug"}},
				DoUpdates: clause.Assignments(map[string]any{
					"chip_id":         gorm.Expr("VALUES(`chip_id`)"),
					"category":        gorm.Expr("VALUES(`category`)"),
					"brand":           gorm.Expr("VALUES(`brand`)"),
					"series":          gorm.Expr("VALUES(`series`)"),
					"model_name":      gorm.Expr("VALUES(`model_name`)"),
					"release_year":    gorm.Expr("IF(VALUES(`release_year`) > 0, VALUES(`release_year`), `release_year`)"),
					"msrp_cny":        gorm.Expr("IF(VALUES(`msrp_cny`) > 0, VALUES(`msrp_cny`), `msrp_cny`)"),
					"ref_street_cny":  gorm.Expr("IF(VALUES(`ref_street_cny`) > 0, VALUES(`ref_street_cny`), `ref_street_cny`)"),
					"tier_score":      gorm.Expr("IF(VALUES(`tier_score`) > 0, VALUES(`tier_score`), `tier_score`)"),
					"tdp_watts":       gorm.Expr("IF(VALUES(`tdp_watts`) > 0, VALUES(`tdp_watts`), `tdp_watts`)"),
					"status":          gorm.Expr("VALUES(`status`)"),
					"image_key":       gorm.Expr("IF(VALUES(`image_key`) != '', VALUES(`image_key`), `image_key`)"),
					"tags_json":       gorm.Expr("VALUES(`tags_json`)"),
					"spec_json":       gorm.Expr("VALUES(`spec_json`)"),
					"raw_extras_json": gorm.Expr("VALUES(`raw_extras_json`)"),
					"search_text":     gorm.Expr("VALUES(`search_text`)"),
					"updated_at":      gorm.Expr("VALUES(`updated_at`)"),
				}),
			}
			if err := upsertInChunks(tx, prodRows, prodUpsert); err != nil {
				return fmt.Errorf("batch upsert products: %w", err)
			}
			// 2.2.1 对显式清零标量（rawExtras.explicit_zero_fields / price_cleared）在同事务内同步归零，
			// 使服务端启动迁移与离线 CLI 导入对显式撤销保持 100% 一致语义。
			if err := applyExplicitZeroScalars(tx, b.Products); err != nil {
				return fmt.Errorf("apply explicit zero scalars: %w", err)
			}
			counts["products"] = len(prodRows)
		}

		// 批量解析变体与跑分所需的 product_id（仅在存在变体或跑分时查询，支持独立增量包）
		prodIDBySlug := make(map[string]uint64)
		if len(b.Variants) > 0 || len(b.Benchmarks) > 0 || len(b.DeleteBenchmarks) > 0 {
			neededProdSlugs := collectUniqueStrings(len(b.Variants)+len(b.Benchmarks)+len(b.DeleteBenchmarks), func(add func(string)) {
				for _, v := range b.Variants {
					if v.ProductSlug != "" {
						add(v.ProductSlug)
					}
				}
				for _, bm := range b.Benchmarks {
					if bm.ProductSlug != "" {
						add(bm.ProductSlug)
					}
				}
				for _, del := range b.DeleteBenchmarks {
					add(del.ProductSlug)
				}
			})
			if len(neededProdSlugs) > 0 {
				var err error
				prodIDBySlug, err = lookupProductIDsBySlugs(tx, neededProdSlugs)
				if err != nil {
					return fmt.Errorf("lookup product ids: %w", err)
				}
			}
		}

		// 2.3 Variants（同样保留既有非空封面与已校准价格/天梯覆写分）
		if len(b.Variants) > 0 {
			varRows := make([]VariantModel, 0, len(b.Variants))
			for _, v := range b.Variants {
				pid, ok := prodIDBySlug[v.ProductSlug]
				if !ok || pid == 0 {
					return fmt.Errorf("variant %s parent product %s not found", v.Slug, v.ProductSlug)
				}
				searchParts := []string{v.Slug, v.ProductSlug, v.Brand, v.VariantName, v.ModType}
				searchParts = append(searchParts, v.Tags...)
				searchParts = append(searchParts, v.Aliases...)
				varRows = append(varRows, VariantModel{
					ProductID:         pid,
					Slug:              v.Slug,
					Kind:              defaultStr(v.Kind, "variant"),
					Brand:             v.Brand,
					VariantName:       v.VariantName,
					ImageKey:          strings.TrimSpace(v.ImageKey),
					RefStreetCNY:      v.RefStreetCNY,
					TierScoreOverride: v.TierScoreOverride,
					IsModded:          v.IsModded,
					ModType:           v.ModType,
					ModRiskLevel:      defaultStr(v.ModRiskLevel, "none"),
					DriverNotes:       v.DriverNotes,
					WarrantyPolicy:    v.WarrantyPolicy,
					KnownPitfallsJSON: mustMarshalJSON(v.KnownPitfalls, "[]"),
					DeltaSpecJSON:     jsonmerge.MustJSON(v.DeltaSpecs),
					ThermalPadsJSON:   mustMarshalJSON(v.ThermalPads, "[]"),
					TagsJSON:          mustMarshalJSON(v.Tags, "[]"),
					SearchText:        strings.ToLower(strings.Join(searchParts, " ")),
				})
			}
			varUpsert := clause.OnConflict{
				Columns: []clause.Column{{Name: "slug"}},
				DoUpdates: clause.Assignments(map[string]any{
					"product_id":          gorm.Expr("VALUES(`product_id`)"),
					"kind":                gorm.Expr("VALUES(`kind`)"),
					"brand":               gorm.Expr("VALUES(`brand`)"),
					"variant_name":        gorm.Expr("VALUES(`variant_name`)"),
					"image_key":           gorm.Expr("IF(VALUES(`image_key`) != '', VALUES(`image_key`), `image_key`)"),
					"ref_street_cny":      gorm.Expr("IF(VALUES(`ref_street_cny`) > 0, VALUES(`ref_street_cny`), `ref_street_cny`)"),
					"tier_score_override": gorm.Expr("IF(VALUES(`tier_score_override`) > 0, VALUES(`tier_score_override`), `tier_score_override`)"),
					"is_modded":           gorm.Expr("VALUES(`is_modded`)"),
					"mod_type":            gorm.Expr("VALUES(`mod_type`)"),
					"mod_risk_level":      gorm.Expr("VALUES(`mod_risk_level`)"),
					"driver_notes":        gorm.Expr("VALUES(`driver_notes`)"),
					"warranty_policy":     gorm.Expr("VALUES(`warranty_policy`)"),
					"known_pitfalls_json": gorm.Expr("VALUES(`known_pitfalls_json`)"),
					"delta_spec_json":     gorm.Expr("VALUES(`delta_spec_json`)"),
					"thermal_pads_json":   gorm.Expr("VALUES(`thermal_pads_json`)"),
					"tags_json":           gorm.Expr("VALUES(`tags_json`)"),
					"search_text":         gorm.Expr("VALUES(`search_text`)"),
					"updated_at":          gorm.Expr("VALUES(`updated_at`)"),
				}),
			}
			if err := upsertInChunks(tx, varRows, varUpsert); err != nil {
				return fmt.Errorf("batch upsert variants: %w", err)
			}
			counts["variants"] = len(varRows)
		}

		// 撤销历史跑分必须先于同包修正记录的 upsert，且与导入共用事务及启动重放路径。
		if len(b.DeleteBenchmarks) > 0 {
			deleted, err := applySeedBenchmarkDeletes(tx, b.DeleteBenchmarks, prodIDBySlug)
			if err != nil {
				return err
			}
			counts["benchmarks_deleted"] = deleted
		}

		// 2.4 Benchmarks（批量解析 variant_id，支持独立跑分包）
		if len(b.Benchmarks) > 0 {
			neededVarSlugs := collectUniqueStrings(len(b.Benchmarks), func(add func(string)) {
				for _, bm := range b.Benchmarks {
					if bm.VariantSlug != "" {
						add(bm.VariantSlug)
					}
				}
			})
			varIDBySlug := make(map[string]uint64)
			if len(neededVarSlugs) > 0 {
				var err error
				varIDBySlug, err = lookupVariantIDsBySlugs(tx, neededVarSlugs)
				if err != nil {
					return fmt.Errorf("lookup variant ids: %w", err)
				}
			}

			type bmKey struct {
				productID uint64
				variantID uint64
				suite     string
				scenario  string
				source    string
			}
			bmIdx := make(map[bmKey]int, len(b.Benchmarks))
			bmRows := make([]BenchmarkModel, 0, len(b.Benchmarks))
			for _, bm := range b.Benchmarks {
				pid := prodIDBySlug[bm.ProductSlug]
				if pid == 0 {
					continue
				}
				vid := uint64(0)
				if bm.VariantSlug != "" {
					vid = varIDBySlug[bm.VariantSlug]
					if vid == 0 {
						continue
					}
				}
				row := BenchmarkModel{
					ProductID:  pid,
					VariantID:  vid,
					Suite:      bm.Suite,
					Scenario:   defaultStr(strings.TrimSpace(bm.Scenario), "default"),
					Score:      bm.Score,
					Unit:       defaultStr(bm.Unit, "pts"),
					PowerWatts: bm.PowerWatts,
					TempC:      bm.TempC,
					Source:     strings.TrimSpace(bm.Source),
				}
				k := bmKey{productID: row.ProductID, variantID: row.VariantID, suite: row.Suite, scenario: row.Scenario, source: row.Source}
				if idx, dup := bmIdx[k]; dup {
					bmRows[idx] = row
				} else {
					bmIdx[k] = len(bmRows)
					bmRows = append(bmRows, row)
				}
			}
			if len(bmRows) > 0 {
				if err := upsertInChunks(tx, bmRows, clause.OnConflict{
					Columns:   []clause.Column{{Name: "product_id"}, {Name: "variant_id"}, {Name: "suite"}, {Name: "scenario"}, {Name: "source"}},
					DoUpdates: clause.AssignmentColumns([]string{"score", "unit", "power_watts", "temp_c", "source"}),
				}); err != nil {
					return fmt.Errorf("batch upsert benchmarks: %w", err)
				}
				counts["benchmarks"] = len(bmRows)
			}
		}

		// 2.5 AI Models
		if len(b.AIModels) > 0 {
			aiRows := make([]AIModelRow, 0, len(b.AIModels))
			for _, m := range b.AIModels {
				aiRows = append(aiRows, AIModelRow{
					Slug:                m.Slug,
					Name:                m.Name,
					Family:              m.Family,
					TaskType:            m.TaskType,
					ParamsBillions:      m.ParamsBillions,
					ActiveBillions:      m.ActiveBillions,
					NumLayers:           m.NumLayers,
					NumKVHeads:          m.NumKVHeads,
					HeadDim:             m.HeadDim,
					DefaultContext:      m.DefaultContext,
					BaseVRAMGB:          m.BaseVRAMGB,
					MinVRAMGB:           m.MinVRAMGB,
					SupportsFP8:         m.SupportsFP8,
					SupportsFP4:         m.SupportsFP4,
					SupportedQuantsJSON: mustMarshalJSON(m.SupportedQuants, "[]"),
					ReferenceNotes:      m.ReferenceNotes,
				})
			}
			if err := upsertInChunks(tx, aiRows, clause.OnConflict{
				Columns:   []clause.Column{{Name: "slug"}},
				DoUpdates: clause.AssignmentColumns([]string{"name", "family", "task_type", "params_billions", "active_billions", "num_layers", "num_kv_heads", "head_dim", "default_context", "base_vram_gb", "min_vram_gb", "supports_fp8", "supports_fp4", "supported_quants_json", "reference_notes", "updated_at"}),
			}); err != nil {
				return fmt.Errorf("batch upsert ai_models: %w", err)
			}
			counts["ai_models"] = len(aiRows)
		}

		// 2.6 Games
		if len(b.Games) > 0 {
			gameRows := make([]GameProfileRow, 0, len(b.Games))
			for _, g := range b.Games {
				gameRows = append(gameRows, GameProfileRow{
					Slug:             g.Slug,
					Name:             g.Name,
					Platform:         g.Platform,
					Genre:            g.Genre,
					BaselineGPUScore: g.BaselineGPUScore,
					BaselineCPUScore: g.BaselineCPUScore,
					VRAM1080PGB:      g.VRAM1080PGB,
					VRAM1440PGB:      g.VRAM1440PGB,
					VRAM2160PGB:      g.VRAM2160PGB,
					CPUBoundWeight:   g.CPUBoundWeight,
					SupportsDLSS:     g.SupportsDLSS,
					SupportsFSR:      g.SupportsFSR,
					SupportsFG:       g.SupportsFG,
					Notes:            g.Notes,
				})
			}
			if err := upsertInChunks(tx, gameRows, clause.OnConflict{
				Columns:   []clause.Column{{Name: "slug"}},
				DoUpdates: clause.AssignmentColumns([]string{"name", "platform", "genre", "baseline_gpu_score", "baseline_cpu_score", "vram_1080p_gb", "vram_1440p_gb", "vram_2160p_gb", "cpu_bound_weight", "supports_dlss", "supports_fsr", "supports_fg", "notes", "updated_at"}),
			}); err != nil {
				return fmt.Errorf("batch upsert games: %w", err)
			}
			counts["games"] = len(gameRows)
		}

		// 2.7 SN Rules
		if len(b.SNRules) > 0 {
			snRows := make([]SNRuleRow, 0, len(b.SNRules))
			for _, r := range b.SNRules {
				snRows = append(snRows, SNRuleRow{
					Brand:         r.Brand,
					Category:      defaultStr(r.Category, "gpu"),
					RuleName:      r.RuleName,
					Pattern:       r.Pattern,
					YearGroup:     r.YearGroup,
					MonthGroup:    r.MonthGroup,
					YearFormat:    r.YearFormat,
					MonthFormat:   r.MonthFormat,
					WarrantyYears: r.WarrantyYears,
					PersonalRMA:   r.PersonalRMA,
					ExampleSN:     r.ExampleSN,
					Notes:         r.Notes,
				})
			}
			if err := upsertInChunks(tx, snRows, clause.OnConflict{
				Columns:   []clause.Column{{Name: "brand"}, {Name: "rule_name"}},
				DoUpdates: clause.AssignmentColumns([]string{"category", "pattern", "year_group", "month_group", "year_format", "month_format", "warranty_years", "personal_rma", "example_sn", "notes", "updated_at"}),
			}); err != nil {
				return fmt.Errorf("batch upsert sn_rules: %w", err)
			}
			counts["sn_rules"] = len(snRows)
		}
		return nil
	})
	if err == nil && s.events != nil {
		host.Publish(ctx, s.events, contract.HardwareCatalogUpdatedEvent{
			Reason:    "seed_import",
			UpdatedAt: time.Now().UTC(),
		})
	}
	return counts, err
}

func applySeedBenchmarkDeletes(tx *gorm.DB, declarations []ingcontract.SeedBenchmarkDelete, prodIDBySlug map[string]uint64) (int, error) {
	variantSlugs := collectUniqueStrings(len(declarations), func(add func(string)) {
		for _, del := range declarations {
			add(del.VariantSlug)
		}
	})
	variants := make(map[string]VariantModel, len(variantSlugs))
	for start := 0; start < len(variantSlugs); start += queryChunkSize {
		end := start + queryChunkSize
		if end > len(variantSlugs) {
			end = len(variantSlugs)
		}
		var rows []VariantModel
		if err := tx.Select("`id`, `product_id`, `slug`").Where("`slug` IN ?", variantSlugs[start:end]).Find(&rows).Error; err != nil {
			return 0, fmt.Errorf("lookup benchmark deletion variants: %w", err)
		}
		for _, row := range rows {
			variants[row.Slug] = row
		}
	}
	deleted := 0
	for _, del := range declarations {
		pid := prodIDBySlug[del.ProductSlug]
		if pid == 0 {
			return 0, fmt.Errorf("benchmark deletion parent product %q not found", del.ProductSlug)
		}
		q := tx.Where("`product_id` = ? AND `suite` = ?", pid, del.Suite)
		if del.VariantSlug != "" {
			variant, exists := variants[del.VariantSlug]
			if !exists || variant.ID == 0 || variant.ProductID != pid {
				return 0, fmt.Errorf("benchmark deletion variant %q does not belong to product %q", del.VariantSlug, del.ProductSlug)
			}
			q = q.Where("`variant_id` = ?", variant.ID)
		}
		if del.Scenario != "" {
			q = q.Where("LOWER(TRIM(`scenario`)) = ?", strings.ToLower(strings.TrimSpace(del.Scenario)))
		}
		if del.Source != "" {
			q = q.Where("BINARY TRIM(`source`) = ?", strings.TrimSpace(del.Source))
		}
		result := q.Delete(&BenchmarkModel{})
		if result.Error != nil {
			return 0, fmt.Errorf("delete benchmark %s/%s: %w", del.ProductSlug, del.Suite, result.Error)
		}
		deleted += int(result.RowsAffected)
	}
	return deleted, nil
}

func upsertInChunks[T any](tx *gorm.DB, rows []T, conflict clause.OnConflict) error {
	if len(rows) == 0 {
		return nil
	}
	// 外层已开启原子事务，跳过内层默认嵌套 SAVEPOINT 以避免十万级分块写入产生额外往返开销。
	batchTx := tx.Session(&gorm.Session{SkipDefaultTransaction: true})
	for start := 0; start < len(rows); start += importChunkSize {
		end := minInt(start+importChunkSize, len(rows))
		batch := rows[start:end]
		if err := batchTx.Clauses(conflict).Create(&batch).Error; err != nil {
			return err
		}
	}
	return nil
}

func loadChipBaseSpecsByCodes(db *gorm.DB, codes []string) (map[string]map[string]any, error) {
	out := make(map[string]map[string]any, len(codes))
	for start := 0; start < len(codes); start += queryChunkSize {
		end := start + queryChunkSize
		if end > len(codes) {
			end = len(codes)
		}
		var rows []struct {
			Code         string `gorm:"column:code"`
			BaseSpecJSON string `gorm:"column:base_spec_json"`
		}
		if err := db.Model(&ChipModel{}).Select("`code`, `base_spec_json`").Where("`code` IN ?", codes[start:end]).Find(&rows).Error; err != nil {
			return nil, err
		}
		for _, r := range rows {
			spec, _ := jsonmerge.ParseMap(r.BaseSpecJSON)
			out[r.Code] = spec
		}
	}
	return out, nil
}

func lookupChipIDsByCodes(db *gorm.DB, codes []string) (map[string]uint64, error) {
	out := make(map[string]uint64, len(codes))
	for start := 0; start < len(codes); start += queryChunkSize {
		end := start + queryChunkSize
		if end > len(codes) {
			end = len(codes)
		}
		var rows []struct {
			ID   uint64 `gorm:"column:id"`
			Code string `gorm:"column:code"`
		}
		if err := db.Model(&ChipModel{}).Select("`id`, `code`").Where("`code` IN ?", codes[start:end]).Find(&rows).Error; err != nil {
			return nil, err
		}
		for _, r := range rows {
			out[r.Code] = r.ID
		}
	}
	return out, nil
}

func lookupProductIDsBySlugs(db *gorm.DB, slugs []string) (map[string]uint64, error) {
	out := make(map[string]uint64, len(slugs))
	for start := 0; start < len(slugs); start += queryChunkSize {
		end := start + queryChunkSize
		if end > len(slugs) {
			end = len(slugs)
		}
		var rows []struct {
			ID   uint64 `gorm:"column:id"`
			Slug string `gorm:"column:slug"`
		}
		if err := db.Model(&ProductModel{}).Select("`id`, `slug`").Where("`slug` IN ?", slugs[start:end]).Find(&rows).Error; err != nil {
			return nil, err
		}
		for _, r := range rows {
			out[r.Slug] = r.ID
		}
	}
	return out, nil
}

func lookupVariantIDsBySlugs(db *gorm.DB, slugs []string) (map[string]uint64, error) {
	out := make(map[string]uint64, len(slugs))
	for start := 0; start < len(slugs); start += queryChunkSize {
		end := start + queryChunkSize
		if end > len(slugs) {
			end = len(slugs)
		}
		var rows []struct {
			ID   uint64 `gorm:"column:id"`
			Slug string `gorm:"column:slug"`
		}
		if err := db.Model(&VariantModel{}).Select("`id`, `slug`").Where("`slug` IN ?", slugs[start:end]).Find(&rows).Error; err != nil {
			return nil, err
		}
		for _, r := range rows {
			out[r.Slug] = r.ID
		}
	}
	return out, nil
}

func collectUniqueStrings(capHint int, visit func(add func(string))) []string {
	seen := make(map[string]struct{}, capHint)
	out := make([]string, 0, capHint)
	visit(func(s string) {
		if s == "" {
			return
		}
		if _, ok := seen[s]; !ok {
			seen[s] = struct{}{}
			out = append(out, s)
		}
	})
	return out
}

var explicitZeroColumnOrder = []string{
	"release_year",
	"msrp_cny",
	"ref_street_cny",
	"tier_score",
	"tdp_watts",
}

func collectExplicitZeroColumns(products []ingcontract.SeedProduct) map[string][]string {
	seenByCol := make(map[string]map[string]struct{}, len(explicitZeroColumnOrder))
	out := make(map[string][]string, len(explicitZeroColumnOrder))
	add := func(col, slug string) {
		if slug == "" {
			return
		}
		seen := seenByCol[col]
		if seen == nil {
			seen = make(map[string]struct{})
			seenByCol[col] = seen
		}
		if _, dup := seen[slug]; dup {
			return
		}
		seen[slug] = struct{}{}
		out[col] = append(out[col], slug)
	}
	for _, p := range products {
		if p.RawExtras == nil {
			continue
		}
		hasExplicitPrice := false
		if rawList, ok := p.RawExtras["explicit_zero_fields"]; ok {
			var fields []string
			switch v := rawList.(type) {
			case []string:
				fields = v
			case []any:
				for _, item := range v {
					if s, ok := item.(string); ok && s != "" {
						fields = append(fields, s)
					}
				}
			}
			for _, f := range fields {
				switch f {
				case "release_year":
					if p.ReleaseYear == 0 {
						add("release_year", p.Slug)
					}
				case "msrp_cny":
					hasExplicitPrice = true
					if p.MsrpCNY == 0 {
						add("msrp_cny", p.Slug)
					}
				case "ref_street_cny":
					hasExplicitPrice = true
					if p.RefStreetCNY == 0 {
						add("ref_street_cny", p.Slug)
					}
				case "tier_score":
					if p.TierScore == 0 {
						add("tier_score", p.Slug)
					}
				case "tdp_watts":
					if p.TDPWatts == 0 {
						add("tdp_watts", p.Slug)
					}
				}
			}
		}
		// 兼容旧种子的双价格清理；逐价格声明优先，不能扩大到未声明的价格。
		if cleared, ok := p.RawExtras["price_cleared"].(bool); ok && cleared && !hasExplicitPrice {
			if p.MsrpCNY == 0 {
				add("msrp_cny", p.Slug)
			}
			if p.RefStreetCNY == 0 {
				add("ref_street_cny", p.Slug)
			}
		}
	}
	return out
}

func applyExplicitZeroScalars(tx *gorm.DB, products []ingcontract.SeedProduct) error {
	zeroCols := collectExplicitZeroColumns(products)
	for _, col := range explicitZeroColumnOrder {
		slugs := zeroCols[col]
		for start := 0; start < len(slugs); start += queryChunkSize {
			end := start + queryChunkSize
			if end > len(slugs) {
				end = len(slugs)
			}
			if err := tx.Table("terax_product").
				Where("`slug` IN ?", slugs[start:end]).
				Update(col, 0).Error; err != nil {
				return err
			}
		}
	}
	return nil
}
