package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/klauspost/compress/zstd"

	ingcontract "terax_server/internal/drivers/ingestors/contract"
)

type EnrichmentPatchFile struct {
	Source           string                 `json:"source"`
	GeneratedAt      string                 `json:"generatedAt,omitempty"`
	SourceUrls       []string               `json:"sourceUrls,omitempty"`
	ChipPatches      []ChipPatch            `json:"chipPatches,omitempty"`
	ProductPatches   []ProductPatch         `json:"productPatches,omitempty"`
	Benchmarks       []BenchmarkPatch       `json:"benchmarks,omitempty"`
	DeleteBenchmarks []BenchmarkDeletePatch `json:"deleteBenchmarks,omitempty"`
}

// BenchmarkDeletePatch 与种子导入共用撤销协议，空变体表示包含基准记录的全部变体。
type BenchmarkDeletePatch = ingcontract.SeedBenchmarkDelete

// BenchmarkPatch 同时兼容 camelCase（SeedBenchmark 标准）与 snake_case，防止字段名差异丢分。
type BenchmarkPatch struct {
	ProductSlug      string  `json:"productSlug"`
	ProductSlugSnake string  `json:"product_slug"`
	VariantSlug      string  `json:"variantSlug,omitempty"`
	VariantSlugSnake string  `json:"variant_slug,omitempty"`
	Suite            string  `json:"suite"`
	Scenario         string  `json:"scenario,omitempty"`
	Score            float64 `json:"score"`
	Unit             string  `json:"unit"`
	PowerWatts       float64 `json:"powerWatts,omitempty"`
	PowerWattsSnake  float64 `json:"power_watts,omitempty"`
	TempC            float64 `json:"tempC,omitempty"`
	TempCSnake       float64 `json:"temp_c,omitempty"`
	Source           string  `json:"source,omitempty"`
}

func (b BenchmarkPatch) toSeed() ingcontract.SeedBenchmark {
	ps := b.ProductSlug
	if ps == "" {
		ps = b.ProductSlugSnake
	}
	vs := b.VariantSlug
	if vs == "" {
		vs = b.VariantSlugSnake
	}
	pw := b.PowerWatts
	if pw == 0 {
		pw = b.PowerWattsSnake
	}
	tc := b.TempC
	if tc == 0 {
		tc = b.TempCSnake
	}
	return ingcontract.SeedBenchmark{
		ProductSlug: ps,
		VariantSlug: vs,
		Suite:       b.Suite,
		Scenario:    b.Scenario,
		Score:       b.Score,
		Unit:        b.Unit,
		PowerWatts:  pw,
		TempC:       tc,
		Source:      b.Source,
	}
}

type ChipPatch struct {
	Code         string         `json:"code"`
	ProcessNM    string         `json:"processNm,omitempty"`
	Architecture string         `json:"architecture,omitempty"`
	BaseSpecs    map[string]any `json:"baseSpecs,omitempty"`
	RawExtras    map[string]any `json:"rawExtras,omitempty"`
}

// ProductPatch 对数值标量使用指针，以区分“未提供（跳过）”与“明确写成 0（撤销/清零错误数值）”。
type ProductPatch struct {
	Slug                 string         `json:"slug"`
	Category             string         `json:"category,omitempty"`
	ModelName            string         `json:"modelName,omitempty"`
	Status               string         `json:"status,omitempty"`
	ImageKey             string         `json:"imageKey,omitempty"`
	ReleaseYear          *int           `json:"releaseYear,omitempty"`
	MsrpCNY              *float64       `json:"msrpCny,omitempty"`
	RefStreetCNY         *float64       `json:"refStreetCny,omitempty"`
	TierScore            *float64       `json:"tierScore,omitempty"`
	TDPWatts             *float64       `json:"tdpWatts,omitempty"`
	Specs                map[string]any `json:"specs,omitempty"`
	DeleteSpecKeys       []string       `json:"deleteSpecKeys,omitempty"`
	RawExtras            map[string]any `json:"rawExtras,omitempty"`
	ClearEstimatedFields []string       `json:"clearEstimatedFields,omitempty"`
}

type patchStats struct {
	filesApplied            int
	chipsUpdated            int
	productsUpdated         int
	specFieldsMerged        int
	benchmarksMerged        int
	benchmarksPreserved     int
	benchmarksDisambiguated int
	benchmarksDeleted       int
	explicitZeros           int
	unmatchedChips          int
	unmatchedProducts       int
	unmatchedBenchmarks     int
}

func (s *patchStats) Print() {
	fmt.Printf("[hw_enrich:patch] files=%d chips=%d products=%d specFields=%d benchmarks=%d preservedBM=%d disambiguatedBM=%d deletedBM=%d explicitZeros=%d unmatched(chip=%d prod=%d bm=%d)\n",
		s.filesApplied, s.chipsUpdated, s.productsUpdated, s.specFieldsMerged, s.benchmarksMerged,
		s.benchmarksPreserved, s.benchmarksDisambiguated, s.benchmarksDeleted, s.explicitZeros,
		s.unmatchedChips, s.unmatchedProducts, s.unmatchedBenchmarks)
}

func listPatchFiles(dir string) ([]string, error) {
	jsonFiles, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		return nil, err
	}
	zstFiles, err := filepath.Glob(filepath.Join(dir, "*.json.zst"))
	if err != nil {
		return nil, err
	}
	seen := make(map[string]string, len(jsonFiles)+len(zstFiles))
	files := make([]string, 0, len(jsonFiles)+len(zstFiles))
	for _, f := range append(jsonFiles, zstFiles...) {
		canonical := strings.TrimSuffix(filepath.Base(f), ".zst")
		if prev, dup := seen[canonical]; dup {
			return nil, fmt.Errorf("duplicate enrichment patch for %s (%s and %s)", canonical, prev, filepath.Base(f))
		}
		seen[canonical] = filepath.Base(f)
		files = append(files, f)
	}
	sort.Slice(files, func(i, j int) bool {
		return strings.TrimSuffix(filepath.Base(files[i]), ".zst") < strings.TrimSuffix(filepath.Base(files[j]), ".zst")
	})
	return files, nil
}

func readPatchBytes(path string, dec *zstd.Decoder) ([]byte, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if strings.HasSuffix(path, ".zst") {
		decoded, err := dec.DecodeAll(raw, nil)
		if err != nil {
			return nil, fmt.Errorf("zstd decode: %w", err)
		}
		return decoded, nil
	}
	return raw, nil
}

func applyPatchDirectory(seeds []*loadedSeed, dir string, strict bool) (*patchStats, error) {
	files, err := listPatchFiles(dir)
	if err != nil {
		return nil, err
	}
	st := &patchStats{}
	if len(files) == 0 {
		return st, nil
	}
	dec, err := zstd.NewReader(nil)
	if err != nil {
		return nil, fmt.Errorf("init zstd decoder: %w", err)
	}
	defer dec.Close()

	// 建立跨包 O(1) 索引：chipCode -> *SeedChip、productSlug -> (*loadedSeed, *SeedProduct)
	chipMap := make(map[string]*ingcontract.SeedChip)
	type prodRef struct {
		seed *loadedSeed
		prod *ingcontract.SeedProduct
	}
	prodMap := make(map[string]prodRef)
	bmIdxBySeed := make(map[*loadedSeed]*benchmarkIndex, len(seeds))

	for _, s := range seeds {
		for i := range s.bundle.Chips {
			c := &s.bundle.Chips[i]
			chipMap[c.Code] = c
		}
		for i := range s.bundle.Products {
			p := &s.bundle.Products[i]
			prodMap[p.Slug] = prodRef{seed: s, prod: p}
		}
		bmIdxBySeed[s] = indexBenchmarkScenarios(&s.bundle.Benchmarks)
	}

	var missSamples []string
	recordMiss := func(kind, file, id string) {
		if len(missSamples) < 12 {
			missSamples = append(missSamples, fmt.Sprintf("%s:%s(%s)", kind, id, file))
		}
	}

	for _, f := range files {
		raw, err := readPatchBytes(f, dec)
		if err != nil {
			return nil, fmt.Errorf("read patch %s: %w", f, err)
		}
		var pf EnrichmentPatchFile
		if err := json.Unmarshal(raw, &pf); err != nil {
			return nil, fmt.Errorf("parse patch %s: %w", f, err)
		}
		baseName := strings.TrimSuffix(filepath.Base(f), ".zst")
		st.filesApplied++

		for _, cp := range pf.ChipPatches {
			c, ok := chipMap[cp.Code]
			if !ok {
				st.unmatchedChips++
				recordMiss("chip", baseName, cp.Code)
				continue
			}
			if cp.ProcessNM != "" {
				c.ProcessNM = cp.ProcessNM
			}
			if cp.Architecture != "" {
				c.Architecture = cp.Architecture
			}
			if len(cp.BaseSpecs) > 0 {
				if c.BaseSpecs == nil {
					c.BaseSpecs = map[string]any{}
				}
				for k, v := range cp.BaseSpecs {
					if v != nil && v != "" {
						c.BaseSpecs[k] = v
						st.specFieldsMerged++
					}
				}
			}
			if len(cp.RawExtras) > 0 {
				if c.RawExtras == nil {
					c.RawExtras = map[string]any{}
				}
				for k, v := range cp.RawExtras {
					c.RawExtras[k] = v
				}
			}
			st.chipsUpdated++
		}

		for _, pp := range pf.ProductPatches {
			ref, ok := prodMap[pp.Slug]
			if !ok {
				st.unmatchedProducts++
				recordMiss("product", baseName, pp.Slug)
				continue
			}
			p := ref.prod
			if p.RawExtras == nil {
				p.RawExtras = map[string]any{}
			}
			normalizeLegacyPriceClearing(p)
			if pp.Category != "" {
				p.Category = pp.Category
			}
			if pp.ModelName != "" {
				p.ModelName = pp.ModelName
			}
			if pp.Status != "" {
				p.Status = pp.Status
			}
			if pp.ImageKey != "" {
				p.ImageKey = pp.ImageKey
			}
			if pp.ReleaseYear != nil {
				p.ReleaseYear = *pp.ReleaseYear
				if *pp.ReleaseYear == 0 {
					markExplicitZero(p.RawExtras, "release_year")
					st.explicitZeros++
				} else {
					unmarkExplicitZero(p.RawExtras, "release_year")
				}
			}
			if pp.MsrpCNY != nil {
				p.MsrpCNY = *pp.MsrpCNY
				if *pp.MsrpCNY == 0 {
					markExplicitZero(p.RawExtras, "msrp_cny")
					st.explicitZeros++
				} else {
					unmarkExplicitZero(p.RawExtras, "msrp_cny")
				}
			}
			if pp.RefStreetCNY != nil {
				p.RefStreetCNY = *pp.RefStreetCNY
				if *pp.RefStreetCNY == 0 {
					markExplicitZero(p.RawExtras, "ref_street_cny")
					st.explicitZeros++
				} else {
					unmarkExplicitZero(p.RawExtras, "ref_street_cny")
				}
			}
			if pp.TierScore != nil {
				p.TierScore = *pp.TierScore
				if *pp.TierScore == 0 {
					markExplicitZero(p.RawExtras, "tier_score")
					st.explicitZeros++
				} else {
					unmarkExplicitZero(p.RawExtras, "tier_score")
				}
			}
			if pp.TDPWatts != nil {
				p.TDPWatts = *pp.TDPWatts
				if *pp.TDPWatts == 0 {
					markExplicitZero(p.RawExtras, "tdp_watts")
					st.explicitZeros++
				} else {
					unmarkExplicitZero(p.RawExtras, "tdp_watts")
				}
			}
			if p.Specs == nil {
				p.Specs = map[string]any{}
			}
			for _, dk := range pp.DeleteSpecKeys {
				delete(p.Specs, dk)
			}
			mergedHere := 0
			for k, v := range pp.Specs {
				if v != nil && v != "" {
					p.Specs[k] = v
					st.specFieldsMerged++
					mergedHere++
				}
			}
			if len(pp.RawExtras) > 0 {
				for k, v := range pp.RawExtras {
					p.RawExtras[k] = v
				}
			}
			if len(pp.ClearEstimatedFields) > 0 {
				clearEstimatedList(p.RawExtras, pp.ClearEstimatedFields)
				clearEstimatedList(p.Specs, pp.ClearEstimatedFields)
			}
			// 记录字段来源与溯源元数据（关联补丁文件、source 标签、采集时间与参考来源 URL）
			if mergedHere > 0 || len(pp.DeleteSpecKeys) > 0 || len(pp.ClearEstimatedFields) > 0 {
				recordProvenance(p.RawExtras, baseName, pf.Source, pf.GeneratedAt, pf.SourceUrls)
			}
			st.productsUpdated++
		}

		// 先执行精确跑分撤销（如已核实跨型号/跨年代错挂的评测记录）
		if len(pf.DeleteBenchmarks) > 0 {
			for _, del := range pf.DeleteBenchmarks {
				if del.ProductSlug == "" || del.Suite == "" {
					if strict {
						st.unmatchedBenchmarks++
						recordMiss("delete_benchmark_invalid", baseName, fmt.Sprintf("%s/%s", del.ProductSlug, del.Suite))
					}
					continue
				}
				ref, ok := prodMap[del.ProductSlug]
				if !ok {
					st.unmatchedBenchmarks++
					recordMiss("delete_benchmark", baseName, del.ProductSlug)
					continue
				}
				if del.VariantSlug != "" {
					foundVariant := false
					for _, variant := range ref.seed.bundle.Variants {
						if variant.Slug == del.VariantSlug && variant.ProductSlug == del.ProductSlug {
							foundVariant = true
							break
						}
					}
					if !foundVariant {
						st.unmatchedBenchmarks++
						recordMiss("delete_benchmark_variant", baseName, del.VariantSlug)
						continue
					}
				}
				mergeBenchmarkDeleteDeclaration(&ref.seed.bundle.DeleteBenchmarks, del)
				list := ref.seed.bundle.Benchmarks
				kept := list[:0]
				removedHere := 0
				for _, existing := range list {
					if matchesBenchmarkDelete(existing, del) {
						removedHere++
						continue
					}
					kept = append(kept, existing)
				}
				if removedHere > 0 {
					ref.seed.bundle.Benchmarks = kept
					st.benchmarksDeleted += removedHere
					bmIdxBySeed[ref.seed] = indexBenchmarkScenarios(&ref.seed.bundle.Benchmarks)
				}
			}
		}

		for _, rawBM := range pf.Benchmarks {
			bm := rawBM.toSeed()
			if bm.ProductSlug == "" || bm.Suite == "" || bm.Score <= 0 {
				if strict {
					st.unmatchedBenchmarks++
					recordMiss("benchmark_invalid", baseName, fmt.Sprintf("%s/%s", bm.ProductSlug, bm.Suite))
				}
				continue
			}
			ref, ok := prodMap[bm.ProductSlug]
			if !ok {
				st.unmatchedBenchmarks++
				recordMiss("benchmark", baseName, bm.ProductSlug)
				continue
			}
			sc := strings.TrimSpace(bm.Scenario)
			if sc == "" {
				sc = "default"
			}
			bm.Scenario = sc
			bidx := bmIdxBySeed[ref.seed]
			if utf8.RuneCountInString(bm.Scenario) > benchmarkScenarioMaxRunes {
				return st, fmt.Errorf("benchmark %s/%s scenario exceeds %d characters; preserve the original scenario instead of truncating it: %q", bm.ProductSlug, bm.Suite, benchmarkScenarioMaxRunes, bm.Scenario)
			}
			preserved, disambiguated := mergeOrAppendBenchmark(&ref.seed.bundle.Benchmarks, bidx, bm)
			if preserved {
				st.benchmarksPreserved++
			}
			if disambiguated {
				st.benchmarksDisambiguated++
			}
			st.benchmarksMerged++
		}
	}

	if strict && (st.unmatchedChips > 0 || st.unmatchedProducts > 0 || st.unmatchedBenchmarks > 0) {
		return st, fmt.Errorf(
			"strict patch target check failed (unmatched chips=%d products=%d benchmarks=%d; samples=%s)",
			st.unmatchedChips, st.unmatchedProducts, st.unmatchedBenchmarks, strings.Join(missSamples, ", "),
		)
	}
	return st, nil
}

type bmKey struct {
	prod, variant, suite, scenario, source string
}

type benchmarkGroupKey struct{ prod, variant, suite string }
type benchmarkScenarioKey struct {
	group    benchmarkGroupKey
	scenario string
}
type benchmarkIndex struct {
	byKey          map[bmKey]int
	scenarioCounts map[benchmarkScenarioKey]int
}

func benchmarkGroup(bm ingcontract.SeedBenchmark) benchmarkGroupKey {
	return benchmarkGroupKey{bm.ProductSlug, bm.VariantSlug, bm.Suite}
}

func (index *benchmarkIndex) add(bm ingcontract.SeedBenchmark, position int) {
	group := benchmarkGroup(bm)
	index.byKey[benchmarkKey(bm)] = position
	index.scenarioCounts[benchmarkScenarioKey{group, bm.Scenario}]++
}

func mergeBenchmarkDeleteDeclaration(list *[]ingcontract.SeedBenchmarkDelete, incoming ingcontract.SeedBenchmarkDelete) {
	for i, existing := range *list {
		if existing.ProductSlug == incoming.ProductSlug && existing.VariantSlug == incoming.VariantSlug &&
			existing.Suite == incoming.Suite && strings.EqualFold(strings.TrimSpace(existing.Scenario), strings.TrimSpace(incoming.Scenario)) &&
			strings.TrimSpace(existing.Source) == strings.TrimSpace(incoming.Source) {
			if existing.Reason == "" && incoming.Reason != "" {
				(*list)[i].Reason = incoming.Reason
			}
			return
		}
	}
	*list = append(*list, incoming)
}

func matchesBenchmarkDelete(existing ingcontract.SeedBenchmark, del BenchmarkDeletePatch) bool {
	if existing.ProductSlug != del.ProductSlug || existing.Suite != del.Suite {
		return false
	}
	if del.VariantSlug != "" && existing.VariantSlug != del.VariantSlug {
		return false
	}
	if del.Scenario != "" {
		sc := strings.TrimSpace(existing.Scenario)
		if sc == "" {
			sc = "default"
		}
		if !strings.EqualFold(sc, strings.TrimSpace(del.Scenario)) {
			return false
		}
	}
	if del.Source != "" {
		source := strings.TrimSpace(existing.Source)
		if source != strings.TrimSpace(del.Source) {
			return false
		}
	}
	return true
}

const benchmarkScenarioMaxRunes = 64

func normalizedBenchmarkScenario(sc string) string {
	if sc = strings.TrimSpace(sc); sc != "" {
		return sc
	}
	return "default"
}

func benchmarkKey(bm ingcontract.SeedBenchmark) bmKey {
	return bmKey{bm.ProductSlug, bm.VariantSlug, bm.Suite, normalizedBenchmarkScenario(bm.Scenario), strings.TrimSpace(bm.Source)}
}

// historicalBenchmarkScenario 只在完整来源及已知原始场景能重现旧消歧键时
// 还原，不能把业务场景中的任意 __ 当作来源分隔符。
func historicalBenchmarkScenario(candidate, base, source string) bool {
	return strings.TrimSpace(source) != "" && candidate != base &&
		(candidate == legacyDisambiguateScenario(base, source) || matchesDisambiguatedBenchmarkScenario(candidate, base, source))
}

// normalizeBenchmarkScenario 仅供历史展示/派生计算的临时副本使用，禁止用于
// 补丁或种子持久化：没有编码版本证据时，single__lab 也是合法独立原场景。
func normalizeBenchmarkScenario(bm ingcontract.SeedBenchmark, candidates []ingcontract.SeedBenchmark) ingcontract.SeedBenchmark {
	bm.Scenario = normalizedBenchmarkScenario(bm.Scenario)
	bm.Source = strings.TrimSpace(bm.Source)
	if bm.Source == "" || !strings.Contains(bm.Scenario, "__") {
		return bm
	}
	for _, candidate := range candidates {
		if candidate.ProductSlug == bm.ProductSlug && candidate.VariantSlug == bm.VariantSlug && candidate.Suite == bm.Suite {
			base := normalizedBenchmarkScenario(candidate.Scenario)
			if historicalBenchmarkScenario(bm.Scenario, base, bm.Source) {
				bm.Scenario = base
				break
			}
		}
	}
	return bm
}

// indexBenchmarkScenarios 按完整原场景与精确来源去重，不猜测或剥离任何
// 场景后缀。真正超长的原场景保留原文，交现有 64 字符校验报错。
func indexBenchmarkScenarios(list *[]ingcontract.SeedBenchmark) *benchmarkIndex {
	bidx := &benchmarkIndex{
		byKey:          make(map[bmKey]int, len(*list)),
		scenarioCounts: make(map[benchmarkScenarioKey]int),
	}
	kept := make([]ingcontract.SeedBenchmark, 0, len(*list))
	for _, bm := range *list {
		bm.Scenario = normalizedBenchmarkScenario(bm.Scenario)
		bm.Source = strings.TrimSpace(bm.Source)
		key := benchmarkKey(bm)
		if idx, exists := bidx.byKey[key]; exists {
			kept[idx] = mergeSameSourceBenchmark(kept[idx], bm)
		} else {
			bidx.add(bm, len(kept))
			kept = append(kept, bm)
		}
	}
	*list = kept
	return bidx
}

// mergeOrAppendBenchmark 将来源纳入身份，保留完整业务场景；只有 trim 后
// 精确相同的来源可以补全遥测，空来源与任何有名来源均独立保存。
func mergeOrAppendBenchmark(list *[]ingcontract.SeedBenchmark, bidx *benchmarkIndex, incoming ingcontract.SeedBenchmark) (preserved bool, disambiguated bool) {
	incoming.Scenario = normalizedBenchmarkScenario(incoming.Scenario)
	incoming.Source = strings.TrimSpace(incoming.Source)
	k := benchmarkKey(incoming)
	mergeAt := func(idx int) (bool, bool) {
		existing := (*list)[idx]
		merged := mergeSameSourceBenchmark(existing, incoming)
		(*list)[idx] = merged
		return merged == existing, false
	}
	if idx, exists := bidx.byKey[k]; exists {
		return mergeAt(idx)
	}

	group := benchmarkGroup(incoming)
	// 命中和新增都只访问索引，不随整包或同产品跑分数量线性扫描。
	disambiguated = bidx.scenarioCounts[benchmarkScenarioKey{group, incoming.Scenario}] > 0
	bidx.add(incoming, len(*list))
	*list = append(*list, incoming)
	return disambiguated, disambiguated
}

func isSameBenchmarkSource(a, b string) bool {
	sa := strings.TrimSpace(a)
	sb := strings.TrimSpace(b)
	return sa == sb
}

func mergeSameSourceBenchmark(existing, incoming ingcontract.SeedBenchmark) ingcontract.SeedBenchmark {
	out := incoming
	if out.Unit == "" {
		out.Unit = existing.Unit
	}
	if out.Source == "" {
		out.Source = existing.Source
	}
	if out.PowerWatts <= 0 && existing.PowerWatts > 0 {
		out.PowerWatts = existing.PowerWatts
	}
	if out.TempC <= 0 && existing.TempC > 0 {
		out.TempC = existing.TempC
	}
	return out
}

// disambiguateScenario 仅重现历史摘要键供兼容匹配，不用于新记录。
func disambiguateScenario(baseScenario, source string) string {
	return disambiguatedBenchmarkScenario(normalizedBenchmarkScenario(baseScenario), source, 0)
}

func benchmarkSourceScenarioSuffix(baseScenario, source string) string {
	// 重现历史摘要算法的 Unicode fold；当前来源身份使用 trim 后精确比较。
	foldedSource := strings.Map(func(r rune) rune {
		lowest := r
		for next := unicode.SimpleFold(r); next != r; next = unicode.SimpleFold(next) {
			if next < lowest {
				lowest = next
			}
		}
		return lowest
	}, strings.TrimSpace(source))
	identity := fmt.Sprintf("%d:%s%d:%s", len(baseScenario), baseScenario, len(foldedSource), foldedSource)
	digest := sha256.Sum256([]byte(identity))
	return fmt.Sprintf("__src_%x", digest[:16])
}

func disambiguatedBenchmarkScenario(baseScenario, source string, attempt int) string {
	suffix := benchmarkSourceScenarioSuffix(baseScenario, source)
	if attempt > 0 {
		suffix += "_" + strconv.Itoa(attempt)
	}
	base := []rune(baseScenario)
	if maxBase := benchmarkScenarioMaxRunes - len(suffix); len(base) > maxBase {
		base = base[:maxBase]
	}
	return string(base) + suffix
}

func matchesDisambiguatedBenchmarkScenario(candidate, baseScenario, source string) bool {
	suffix := benchmarkSourceScenarioSuffix(baseScenario, source)
	pos := strings.LastIndex(candidate, suffix)
	if pos < 0 {
		return false
	}
	tail := candidate[pos+len(suffix):]
	attempt := 0
	if tail != "" {
		if !strings.HasPrefix(tail, "_") {
			return false
		}
		var err error
		attempt, err = strconv.Atoi(tail[1:])
		if err != nil || attempt <= 0 || strconv.Itoa(attempt) != tail[1:] {
			return false
		}
	}
	return candidate == disambiguatedBenchmarkScenario(baseScenario, source, attempt)
}

// 仅用于识别已发布的旧键；新键不得再使用会丢弃中文/标点或截断来源的 slug。
func legacyBenchmarkSourceSlug(source string) string {
	var b strings.Builder
	lastUnderscore := false
	for _, r := range strings.ToLower(strings.TrimSpace(source)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			lastUnderscore = false
		} else if !lastUnderscore && b.Len() > 0 {
			b.WriteByte('_')
			lastUnderscore = true
		}
	}
	slug := strings.Trim(b.String(), "_")
	if slug == "" {
		slug = "alt"
	}
	if len(slug) > 48 {
		slug = slug[:48]
	}
	return slug
}

func legacyDisambiguateScenario(baseScenario, source string) string {
	slug := legacyBenchmarkSourceSlug(source)
	out := baseScenario + "__" + slug
	if len(out) > 128 {
		maxBase := 128 - 2 - len(slug)
		if maxBase < 8 {
			maxBase = 8
		}
		out = baseScenario[:maxBase] + "__" + slug
	}
	// 旧代码曾按字节截断 UTF-8，JSON 持久化会将每个残缺字节替换为 U+FFFD。
	return string([]rune(out))
}

func unmarkExplicitZero(raw map[string]any, col string) {
	if raw == nil {
		return
	}
	var kept []string
	switch cur := raw["explicit_zero_fields"].(type) {
	case []string:
		for _, item := range cur {
			if item != "" && item != col {
				kept = append(kept, item)
			}
		}
	case []any:
		for _, item := range cur {
			if s, ok := item.(string); ok && s != "" && s != col {
				kept = append(kept, s)
			}
		}
	default:
		return
	}
	if len(kept) == 0 {
		delete(raw, "explicit_zero_fields")
	} else {
		raw["explicit_zero_fields"] = kept
	}
}

func markExplicitZero(raw map[string]any, col string) {
	if raw == nil {
		return
	}
	var list []string
	switch cur := raw["explicit_zero_fields"].(type) {
	case []string:
		list = cur
	case []any:
		for _, item := range cur {
			if s, ok := item.(string); ok && s != "" {
				list = append(list, s)
			}
		}
	}
	for _, existing := range list {
		if existing == col {
			return
		}
	}
	raw["explicit_zero_fields"] = append(list, col)
}

func recordProvenance(raw map[string]any, file, source, generatedAt string, urls []string) {
	if raw == nil || file == "" {
		return
	}
	entry := map[string]any{
		"file":   file,
		"source": source,
	}
	if generatedAt != "" {
		entry["generated_at"] = generatedAt
	}
	if len(urls) > 0 {
		entry["source_urls"] = urls
	}
	var existing []any
	if cur, ok := raw["enrichment_provenance"].([]any); ok {
		existing = cur
	}
	for i, item := range existing {
		if m, ok := item.(map[string]any); ok && m["file"] == file {
			existing[i] = entry
			raw["enrichment_provenance"] = existing
			return
		}
	}
	raw["enrichment_provenance"] = append(existing, entry)
}

func clearEstimatedList(raw map[string]any, toClear []string) {
	drop := make(map[string]struct{}, len(toClear))
	for _, k := range toClear {
		drop[strings.ToLower(strings.TrimSpace(k))] = struct{}{}
	}
	cur, ok := raw["estimated_fields"]
	if !ok || cur == nil {
		return
	}
	switch arr := cur.(type) {
	case []any:
		kept := make([]any, 0, len(arr))
		for _, item := range arr {
			if s, ok := item.(string); ok {
				if _, rm := drop[strings.ToLower(strings.TrimSpace(s))]; rm {
					continue
				}
			}
			kept = append(kept, item)
		}
		if len(kept) == 0 {
			delete(raw, "estimated_fields")
		} else {
			raw["estimated_fields"] = kept
		}
	case string:
		parts := strings.Split(arr, "/")
		kept := make([]string, 0, len(parts))
		for _, p := range parts {
			t := strings.TrimSpace(p)
			if t == "" {
				continue
			}
			if _, rm := drop[strings.ToLower(t)]; rm {
				continue
			}
			kept = append(kept, t)
		}
		if len(kept) == 0 {
			delete(raw, "estimated_fields")
		} else {
			raw["estimated_fields"] = strings.Join(kept, " / ")
		}
	}
}
