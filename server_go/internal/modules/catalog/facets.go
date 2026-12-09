package catalog

import (
	"context"
	"sort"
	"strconv"
	"strings"

	"terax_server/internal/core/contract"
)

// CatalogFacets 通过轻量 SQL GROUP BY 精确聚合当前品类/关键词下的形态、品牌、架构与发布年份分面计数。
func (s *Service) CatalogFacets(ctx context.Context, f contract.CatalogFilter) (*contract.CatalogFacets, error) {
	// 分面聚焦于品类 + 关键词（以及 /mods 场景），保留完整形态/品牌/架构/年份选项供用户自由切换
	scopeFilter := contract.CatalogFilter{
		Category:   strings.TrimSpace(f.Category),
		Keyword:    strings.TrimSpace(f.Keyword),
		ModdedOnly: f.ModdedOnly,
	}
	rf, err := s.resolveFilter(ctx, scopeFilter)
	if err != nil {
		return nil, err
	}

	out := &contract.CatalogFacets{
		Categories:    []contract.FacetBucket{},
		Brands:        []contract.FacetBucket{},
		Architectures: []contract.FacetBucket{},
		ReleaseYears:  []contract.FacetBucket{},
	}

	catCounts := make(map[string]int64)
	brandCounts := make(map[string]int64)
	archCounts := make(map[string]int64)
	yearCounts := make(map[int]int64)

	// 跨品类命中统计仅保留关键词维度（同时忽略当前品类与魔改筛选），与顶栏/筛选条选择「全部硬件/大类/魔改档案」后的跳转范围严格一致
	catRF := rf
	catRF.category = ""
	catRF.categories = nil
	catRF.moddedOnly = nil
	catRF.includeBase = true
	catRF.includeVariant = true

	type kvRow struct {
		Val string `gorm:"column:val"`
		Cnt int64  `gorm:"column:cnt"`
	}
	type varCatModRow struct {
		Val      string `gorm:"column:val"`
		IsModded bool   `gorm:"column:is_modded"`
		Cnt      int64  `gorm:"column:cnt"`
	}
	type yearRow struct {
		Year int   `gorm:"column:yr"`
		Cnt  int64 `gorm:"column:cnt"`
	}

	// 0. 全品类命中分布与魔改命中总数（仅按关键词过滤，不受当前品类或 /mods 视图限制）
	var baseCats []kvRow
	if err := s.applyBaseFilters(
		s.db.WithContext(ctx).Table("terax_product").Select("`category` AS `val`, COUNT(*) AS `cnt`"),
		catRF,
	).Group("`category`").Scan(&baseCats).Error; err != nil {
		return nil, err
	}
	for _, r := range baseCats {
		if v := strings.TrimSpace(r.Val); v != "" {
			catCounts[v] += r.Cnt
		}
	}
	var varCats []varCatModRow
	if err := s.applyVariantFilters(
		s.db.WithContext(ctx).Table("terax_variant v").
			Select("p.`category` AS `val`, v.`is_modded` AS `is_modded`, COUNT(*) AS `cnt`").
			Joins("INNER JOIN `terax_product` p ON p.`id` = v.`product_id`"),
		catRF,
	).Group("p.`category`, v.`is_modded`").Scan(&varCats).Error; err != nil {
		return nil, err
	}
	for _, r := range varCats {
		if v := strings.TrimSpace(r.Val); v != "" {
			catCounts[v] += r.Cnt
		}
		if r.IsModded {
			out.ModdedTotal += r.Cnt
		}
	}

	// 1. 基准产品分面
	if rf.includeBase {
		var baseBrands []kvRow
		if err := s.applyBaseFilters(
			s.db.WithContext(ctx).Table("terax_product").Select("`brand` AS `val`, COUNT(*) AS `cnt`"),
			rf,
		).Group("`brand`").Scan(&baseBrands).Error; err != nil {
			return nil, err
		}
		for _, r := range baseBrands {
			out.Kinds.Base += r.Cnt
			if v := strings.TrimSpace(r.Val); v != "" {
				brandCounts[v] += r.Cnt
			}
		}

		var baseArchs []kvRow
		archQ := s.db.WithContext(ctx).Table("terax_product p").
			Select("c.`architecture` AS `val`, COUNT(*) AS `cnt`").
			Joins("INNER JOIN `terax_chip` c ON c.`id` = p.`chip_id`").
			Where("p.`status` = ? AND c.`architecture` <> ''", "active")
		if len(rf.categories) == 1 {
			archQ = archQ.Where("p.`category` = ?", rf.categories[0])
		} else if len(rf.categories) > 1 {
			archQ = archQ.Where("p.`category` IN ?", rf.categories)
		}
		if rf.like != "" {
			if len(rf.matchedChipIDs) > 0 {
				archQ = archQ.Where(
					"(p.`search_text` LIKE ? ESCAPE '!' OR p.`slug` LIKE ? ESCAPE '!' OR p.`brand` LIKE ? ESCAPE '!' OR p.`model_name` LIKE ? ESCAPE '!' OR CONCAT(p.`brand`, ' ', p.`model_name`) LIKE ? ESCAPE '!' OR p.`chip_id` IN ?)",
					rf.like, rf.like, rf.like, rf.like, rf.like, rf.matchedChipIDs,
				)
			} else {
				archQ = archQ.Where(
					"(p.`search_text` LIKE ? ESCAPE '!' OR p.`slug` LIKE ? ESCAPE '!' OR p.`brand` LIKE ? ESCAPE '!' OR p.`model_name` LIKE ? ESCAPE '!' OR CONCAT(p.`brand`, ' ', p.`model_name`) LIKE ? ESCAPE '!')",
					rf.like, rf.like, rf.like, rf.like, rf.like,
				)
			}
		}
		if err := archQ.Group("c.`architecture`").Scan(&baseArchs).Error; err != nil {
			return nil, err
		}
		for _, r := range baseArchs {
			if v := strings.TrimSpace(r.Val); v != "" {
				archCounts[v] += r.Cnt
			}
		}

		var baseYears []yearRow
		if err := s.applyBaseFilters(
			s.db.WithContext(ctx).Table("terax_product").
				Select("`release_year` AS `yr`, COUNT(*) AS `cnt`").
				Where("`release_year` > 0"),
			rf,
		).Group("`release_year`").Scan(&baseYears).Error; err != nil {
			return nil, err
		}
		for _, r := range baseYears {
			if r.Year > 0 {
				yearCounts[r.Year] += r.Cnt
			}
		}
	}

	// 2. 变体 / 魔改分面
	if rf.includeVariant {
		var varKindRows []struct {
			IsModded bool  `gorm:"column:is_modded"`
			Cnt      int64 `gorm:"column:cnt"`
		}
		if err := s.applyVariantFilters(
			s.db.WithContext(ctx).Table("terax_variant v").
				Select("v.`is_modded` AS `is_modded`, COUNT(*) AS `cnt`").
				Joins("INNER JOIN `terax_product` p ON p.`id` = v.`product_id`"),
			rf,
		).Group("v.`is_modded`").Scan(&varKindRows).Error; err != nil {
			return nil, err
		}
		for _, r := range varKindRows {
			if r.IsModded {
				out.Kinds.Mod += r.Cnt
			} else {
				out.Kinds.Variant += r.Cnt
			}
		}

		var varBrands []kvRow
		if err := s.applyVariantFilters(
			s.db.WithContext(ctx).Table("terax_variant v").
				Select("CASE WHEN v.`brand` <> '' THEN v.`brand` ELSE p.`brand` END AS `val`, COUNT(*) AS `cnt`").
				Joins("INNER JOIN `terax_product` p ON p.`id` = v.`product_id`"),
			rf,
		).Group("`val`").Scan(&varBrands).Error; err != nil {
			return nil, err
		}
		for _, r := range varBrands {
			if v := strings.TrimSpace(r.Val); v != "" {
				brandCounts[v] += r.Cnt
			}
		}

		var varArchs []kvRow
		if err := s.applyVariantFilters(
			s.db.WithContext(ctx).Table("terax_variant v").
				Select("c.`architecture` AS `val`, COUNT(*) AS `cnt`").
				Joins("INNER JOIN `terax_product` p ON p.`id` = v.`product_id`").
				Joins("INNER JOIN `terax_chip` c ON c.`id` = p.`chip_id`").
				Where("c.`architecture` <> ''"),
			rf,
		).Group("c.`architecture`").Scan(&varArchs).Error; err != nil {
			return nil, err
		}
		for _, r := range varArchs {
			if v := strings.TrimSpace(r.Val); v != "" {
				archCounts[v] += r.Cnt
			}
		}

		var varYears []yearRow
		if err := s.applyVariantFilters(
			s.db.WithContext(ctx).Table("terax_variant v").
				Select("p.`release_year` AS `yr`, COUNT(*) AS `cnt`").
				Joins("INNER JOIN `terax_product` p ON p.`id` = v.`product_id`").
				Where("p.`release_year` > 0"),
			rf,
		).Group("p.`release_year`").Scan(&varYears).Error; err != nil {
			return nil, err
		}
		for _, r := range varYears {
			if r.Year > 0 {
				yearCounts[r.Year] += r.Cnt
			}
		}
	}

	out.Total = out.Kinds.Base + out.Kinds.Variant + out.Kinds.Mod
	out.Categories = mapToSortedBuckets(catCounts)
	out.Brands = mapToSortedBuckets(brandCounts)
	out.Architectures = mapToSortedBuckets(archCounts)

	years := make([]int, 0, len(yearCounts))
	for yr := range yearCounts {
		years = append(years, yr)
	}
	sort.Sort(sort.Reverse(sort.IntSlice(years)))
	out.ReleaseYears = make([]contract.FacetBucket, 0, len(years))
	for _, yr := range years {
		out.ReleaseYears = append(out.ReleaseYears, contract.FacetBucket{
			Value: strconv.Itoa(yr),
			Count: yearCounts[yr],
		})
	}
	return out, nil
}

func mapToSortedBuckets(m map[string]int64) []contract.FacetBucket {
	out := make([]contract.FacetBucket, 0, len(m))
	for k, v := range m {
		if k != "" && v > 0 {
			out = append(out, contract.FacetBucket{Value: k, Count: v})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count == out[j].Count {
			return out[i].Value < out[j].Value
		}
		return out[i].Count > out[j].Count
	})
	return out
}
