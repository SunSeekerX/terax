package catalog

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"terax_server/internal/core/canonical"
	catreg "terax_server/internal/drivers/categories/contract"
	ingcontract "terax_server/internal/drivers/ingestors/contract"
)

// ValidateSeedBundle 在零数据库依赖下离线校验整个 CanonicalSeedBundle：
// 包含 MySQL 字段长度边界、code/slug 全局唯一性、芯片/父产品引用自洽以及各品类驱动 ValidateSpec。
func ValidateSeedBundle(b *ingcontract.CanonicalSeedBundle) error {
	return validateSeedBundle(b, nil, true)
}

func validateSeedBundle(
	b *ingcontract.CanonicalSeedBundle,
	fallbackChipSpecs map[string]map[string]any,
	requireSelfContained bool,
) error {
	if b == nil {
		return fmt.Errorf("seed bundle is nil")
	}

	hasCategoryDrivers := len(catreg.AllMeta()) > 0

	chipSpecByCode := make(map[string]map[string]any, len(b.Chips))
	for i, c := range b.Chips {
		entity := fmt.Sprintf("chip[%d](%s)", i, c.Code)
		if err := checkRequiredMaxLen(entity, "code", c.Code, 64); err != nil {
			return err
		}
		if err := checkRequiredMaxLen(entity, "category", c.Category, 32); err != nil {
			return err
		}
		if err := checkRequiredMaxLen(entity, "vendor", c.Vendor, 64); err != nil {
			return err
		}
		if err := checkMaxLen(entity, "architecture", c.Architecture, 64); err != nil {
			return err
		}
		if err := checkMaxLen(entity, "process_nm", c.ProcessNM, 32); err != nil {
			return err
		}
		if _, dup := chipSpecByCode[c.Code]; dup {
			return fmt.Errorf("duplicate chip code %q", c.Code)
		}
		chipSpecByCode[c.Code] = c.BaseSpecs
	}

	prodBySlug := make(map[string]ingcontract.SeedProduct, len(b.Products))
	prodEffSpecs := make(map[string]map[string]any, len(b.Products))
	for i, p := range b.Products {
		entity := fmt.Sprintf("product[%d](%s)", i, p.Slug)
		if err := checkRequiredMaxLen(entity, "slug", p.Slug, 128); err != nil {
			return err
		}
		if err := checkMaxLen(entity, "chip_code", p.ChipCode, 64); err != nil {
			return err
		}
		if err := checkRequiredMaxLen(entity, "category", p.Category, 32); err != nil {
			return err
		}
		if err := checkRequiredMaxLen(entity, "brand", p.Brand, 64); err != nil {
			return err
		}
		if err := checkMaxLen(entity, "series", p.Series, 64); err != nil {
			return err
		}
		if err := checkRequiredMaxLen(entity, "model_name", p.ModelName, 128); err != nil {
			return err
		}
		if err := checkMaxLen(entity, "image_key", strings.TrimSpace(p.ImageKey), 255); err != nil {
			return err
		}
		if _, dup := prodBySlug[p.Slug]; dup {
			return fmt.Errorf("duplicate product slug %q", p.Slug)
		}

		var baseChip map[string]any
		if p.ChipCode != "" {
			if spec, ok := chipSpecByCode[p.ChipCode]; ok {
				baseChip = spec
			} else if spec, ok := fallbackChipSpecs[p.ChipCode]; ok {
				baseChip = spec
			} else if requireSelfContained {
				return fmt.Errorf("product %q references unknown chipCode %q", p.Slug, p.ChipCode)
			}
		}

		eff := canonical.ResolveSpecs(baseChip, p.Specs)
		if drv, ok := catreg.Get(p.Category); ok {
			if err := drv.ValidateSpec(eff); err != nil {
				return fmt.Errorf("validate product %s: %w", p.Slug, err)
			}
		} else if hasCategoryDrivers {
			return fmt.Errorf("validate product %s: unknown category %q", p.Slug, p.Category)
		}

		prodBySlug[p.Slug] = p
		prodEffSpecs[p.Slug] = eff
	}

	varSlugs := make(map[string]struct{}, len(b.Variants))
	variantParents := make(map[string]string, len(b.Variants))
	for i, v := range b.Variants {
		entity := fmt.Sprintf("variant[%d](%s)", i, v.Slug)
		if err := checkRequiredMaxLen(entity, "slug", v.Slug, 128); err != nil {
			return err
		}
		if err := checkRequiredMaxLen(entity, "product_slug", v.ProductSlug, 128); err != nil {
			return err
		}
		if err := checkMaxLen(entity, "kind", v.Kind, 16); err != nil {
			return err
		}
		if err := checkMaxLen(entity, "brand", v.Brand, 64); err != nil {
			return err
		}
		if err := checkRequiredMaxLen(entity, "variant_name", v.VariantName, 128); err != nil {
			return err
		}
		if err := checkMaxLen(entity, "image_key", strings.TrimSpace(v.ImageKey), 255); err != nil {
			return err
		}
		if err := checkMaxLen(entity, "mod_type", v.ModType, 48); err != nil {
			return err
		}
		if err := checkMaxLen(entity, "mod_risk_level", v.ModRiskLevel, 16); err != nil {
			return err
		}
		if err := checkMaxLen(entity, "driver_notes", v.DriverNotes, 512); err != nil {
			return err
		}
		if err := checkMaxLen(entity, "warranty_policy", v.WarrantyPolicy, 128); err != nil {
			return err
		}
		if _, dup := varSlugs[v.Slug]; dup {
			return fmt.Errorf("duplicate variant slug %q", v.Slug)
		}
		if _, collides := prodBySlug[v.Slug]; collides {
			return fmt.Errorf("variant slug %q collides with product slug", v.Slug)
		}
		varSlugs[v.Slug] = struct{}{}
		variantParents[v.Slug] = v.ProductSlug

		parent, hasParent := prodBySlug[v.ProductSlug]
		if !hasParent {
			if requireSelfContained {
				return fmt.Errorf("variant %q references unknown productSlug %q", v.Slug, v.ProductSlug)
			}
			continue
		}
		if drv, ok := catreg.Get(parent.Category); ok {
			eff := canonical.ResolveSpecs(prodEffSpecs[parent.Slug], v.DeltaSpecs)
			if err := drv.ValidateSpec(eff); err != nil {
				return fmt.Errorf("validate variant %s: %w", v.Slug, err)
			}
		}
	}

	for i, del := range b.DeleteBenchmarks {
		entity := fmt.Sprintf("delete_benchmark[%d](%s/%s)", i, del.ProductSlug, del.Suite)
		if err := checkRequiredMaxLen(entity, "product_slug", del.ProductSlug, 128); err != nil {
			return err
		}
		if err := checkMaxLen(entity, "variant_slug", del.VariantSlug, 128); err != nil {
			return err
		}
		if err := checkRequiredMaxLen(entity, "suite", del.Suite, 64); err != nil {
			return err
		}
		if err := checkMaxLen(entity, "scenario", del.Scenario, 64); err != nil {
			return err
		}
		if err := checkMaxLen(entity, "source", del.Source, 64); err != nil {
			return err
		}
		if err := checkMaxLen(entity, "reason", del.Reason, 512); err != nil {
			return err
		}
		for _, field := range []struct{ name, value string }{
			{"variant_slug", del.VariantSlug}, {"scenario", del.Scenario}, {"source", del.Source},
		} {
			if field.value != "" && strings.TrimSpace(field.value) == "" {
				return fmt.Errorf("%s: %s must be empty or contain a non-space selector", entity, field.name)
			}
		}
		if requireSelfContained {
			if _, ok := prodBySlug[del.ProductSlug]; !ok {
				return fmt.Errorf("%s references unknown productSlug %q", entity, del.ProductSlug)
			}
		}
		if del.VariantSlug != "" {
			parent, exists := variantParents[del.VariantSlug]
			if !exists && requireSelfContained {
				return fmt.Errorf("%s references unknown variantSlug %q", entity, del.VariantSlug)
			}
			if exists && parent != del.ProductSlug {
				return fmt.Errorf("%s variant %q belongs to product %q", entity, del.VariantSlug, parent)
			}
		}
	}

	for i, bm := range b.Benchmarks {
		entity := fmt.Sprintf("benchmark[%d](%s/%s)", i, bm.ProductSlug, bm.Suite)
		if err := checkRequiredMaxLen(entity, "product_slug", bm.ProductSlug, 128); err != nil {
			return err
		}
		if err := checkMaxLen(entity, "variant_slug", bm.VariantSlug, 128); err != nil {
			return err
		}
		if err := checkRequiredMaxLen(entity, "suite", bm.Suite, 64); err != nil {
			return err
		}
		if err := checkMaxLen(entity, "scenario", bm.Scenario, 64); err != nil {
			return err
		}
		if err := checkMaxLen(entity, "unit", bm.Unit, 32); err != nil {
			return err
		}
		if err := checkMaxLen(entity, "source", bm.Source, 64); err != nil {
			return err
		}
		if requireSelfContained {
			if _, ok := prodBySlug[bm.ProductSlug]; !ok {
				return fmt.Errorf("%s references unknown productSlug %q", entity, bm.ProductSlug)
			}
			if bm.VariantSlug != "" {
				if _, ok := varSlugs[bm.VariantSlug]; !ok {
					return fmt.Errorf("%s references unknown variantSlug %q", entity, bm.VariantSlug)
				}
			}
		}
	}

	aiSlugs := make(map[string]struct{}, len(b.AIModels))
	for i, m := range b.AIModels {
		entity := fmt.Sprintf("ai_model[%d](%s)", i, m.Slug)
		if err := checkRequiredMaxLen(entity, "slug", m.Slug, 128); err != nil {
			return err
		}
		if err := checkRequiredMaxLen(entity, "name", m.Name, 128); err != nil {
			return err
		}
		if err := checkMaxLen(entity, "family", m.Family, 64); err != nil {
			return err
		}
		if err := checkRequiredMaxLen(entity, "task_type", m.TaskType, 24); err != nil {
			return err
		}
		if err := checkMaxLen(entity, "reference_notes", m.ReferenceNotes, 512); err != nil {
			return err
		}
		if _, dup := aiSlugs[m.Slug]; dup {
			return fmt.Errorf("duplicate ai_model slug %q", m.Slug)
		}
		aiSlugs[m.Slug] = struct{}{}
	}

	gameSlugs := make(map[string]struct{}, len(b.Games))
	for i, g := range b.Games {
		entity := fmt.Sprintf("game[%d](%s)", i, g.Slug)
		if err := checkRequiredMaxLen(entity, "slug", g.Slug, 128); err != nil {
			return err
		}
		if err := checkRequiredMaxLen(entity, "name", g.Name, 128); err != nil {
			return err
		}
		if err := checkMaxLen(entity, "platform", g.Platform, 16); err != nil {
			return err
		}
		if err := checkMaxLen(entity, "genre", g.Genre, 32); err != nil {
			return err
		}
		if err := checkMaxLen(entity, "notes", g.Notes, 512); err != nil {
			return err
		}
		if _, dup := gameSlugs[g.Slug]; dup {
			return fmt.Errorf("duplicate game slug %q", g.Slug)
		}
		gameSlugs[g.Slug] = struct{}{}
	}

	type snKey struct{ brand, ruleName string }
	snKeys := make(map[snKey]struct{}, len(b.SNRules))
	for i, r := range b.SNRules {
		entity := fmt.Sprintf("sn_rule[%d](%s/%s)", i, r.Brand, r.RuleName)
		if err := checkRequiredMaxLen(entity, "brand", r.Brand, 64); err != nil {
			return err
		}
		if err := checkMaxLen(entity, "category", r.Category, 32); err != nil {
			return err
		}
		if err := checkRequiredMaxLen(entity, "rule_name", r.RuleName, 128); err != nil {
			return err
		}
		if err := checkRequiredMaxLen(entity, "pattern", r.Pattern, 255); err != nil {
			return err
		}
		if err := checkMaxLen(entity, "year_format", r.YearFormat, 32); err != nil {
			return err
		}
		if err := checkMaxLen(entity, "month_format", r.MonthFormat, 32); err != nil {
			return err
		}
		if err := checkMaxLen(entity, "example_sn", r.ExampleSN, 128); err != nil {
			return err
		}
		if err := checkMaxLen(entity, "notes", r.Notes, 512); err != nil {
			return err
		}
		k := snKey{brand: r.Brand, ruleName: r.RuleName}
		if _, dup := snKeys[k]; dup {
			return fmt.Errorf("duplicate sn_rule (%q, %q)", r.Brand, r.RuleName)
		}
		snKeys[k] = struct{}{}
	}

	return nil
}

func checkRequiredMaxLen(entity, field, val string, max int) error {
	if strings.TrimSpace(val) == "" {
		return fmt.Errorf("%s: %s is required", entity, field)
	}
	return checkMaxLen(entity, field, val, max)
}

func checkMaxLen(entity, field, val string, max int) error {
	if n := utf8.RuneCountInString(val); n > max {
		return fmt.Errorf("%s: %s length %d exceeds mysql limit %d", entity, field, n, max)
	}
	return nil
}
