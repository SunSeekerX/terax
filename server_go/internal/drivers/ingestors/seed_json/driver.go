package seed_json

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	corecontract "terax_server/internal/core/contract"
	"terax_server/internal/drivers/ingestors/contract"
)

const (
	fileChipsAndModels   = "chips_and_models.json"
	fileVariantsAndMods  = "variants_and_mods.json"
	fileBenchmarks       = "benchmarks.json"
	fileBenchmarkDeletes = "benchmark_deletes.json"
	fileAIModels         = "ai_models.json"
	fileGames            = "games.json"
	fileSNRules          = "sn_rules.json"
)

var allSeedFiles = []string{
	fileChipsAndModels,
	fileVariantsAndMods,
	fileBenchmarks,
	fileBenchmarkDeletes,
	fileAIModels,
	fileGames,
	fileSNRules,
}

type Driver struct{}

func init() { contract.Register(Driver{}) }

func (Driver) Name() string { return "seed_json" }

// Load 加载单个 seed_json 目录，或自动识别分片根目录（按子目录名排序依次加载并去重合并）。
// 二级数据文件（variants_and_mods/benchmarks/benchmark_deletes/ai_models/games/sn_rules）均为可选，缺失时静默跳过。
func (Driver) Load(ctx context.Context, dir string) (*contract.CanonicalSeedBundle, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	info, err := os.Stat(dir)
	if err != nil {
		return nil, fmt.Errorf("seed_json: stat %s: %w", dir, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("seed_json: %s is not a directory", dir)
	}

	// 单目录兼容模式：根目录直接存在 chips_and_models.json 时按单目录加载。
	if fileExists(filepath.Join(dir, fileChipsAndModels)) {
		return loadSingleDir(dir)
	}

	// 分片根目录自动探测：扫描直接子目录（按字典序排序），合并包含任意种子 JSON 文件的子目录。
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("seed_json: readdir %s: %w", dir, err)
	}
	var shardDirs []string
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		subPath := filepath.Join(dir, entry.Name())
		if hasAnySeedFile(subPath) {
			shardDirs = append(shardDirs, subPath)
		}
	}
	sort.Strings(shardDirs)

	if len(shardDirs) > 0 {
		merger := newBundleMerger()
		for _, shardPath := range shardDirs {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			part, err := loadSingleDir(shardPath)
			if err != nil {
				return nil, fmt.Errorf("seed_json: shard %s: %w", filepath.Base(shardPath), err)
			}
			merger.Merge(part)
		}
		return merger.Bundle(), nil
	}

	// 允许仅包含次级文件（如 standalone benchmarks.json / variants_and_mods.json）的单目录。
	if hasAnySeedFile(dir) {
		return loadSingleDir(dir)
	}

	return nil, fmt.Errorf("seed_json: no seed files or shard subdirectories found in %s", dir)
}

func loadSingleDir(dir string) (*contract.CanonicalSeedBundle, error) {
	bundle := &contract.CanonicalSeedBundle{}

	var chipsFile struct {
		Chips    []contract.SeedChip    `json:"chips"`
		Products []contract.SeedProduct `json:"products"`
	}
	if err := readOptionalJSON(filepath.Join(dir, fileChipsAndModels), &chipsFile); err != nil {
		return nil, err
	}
	bundle.Chips = chipsFile.Chips
	bundle.Products = chipsFile.Products

	if err := readOptionalJSON(filepath.Join(dir, fileVariantsAndMods), &bundle.Variants); err != nil {
		return nil, err
	}
	if err := readOptionalJSON(filepath.Join(dir, fileBenchmarks), &bundle.Benchmarks); err != nil {
		return nil, err
	}
	if err := readOptionalJSON(filepath.Join(dir, fileBenchmarkDeletes), &bundle.DeleteBenchmarks); err != nil {
		return nil, err
	}
	if err := readOptionalJSON(filepath.Join(dir, fileAIModels), &bundle.AIModels); err != nil {
		return nil, err
	}
	if err := readOptionalJSON(filepath.Join(dir, fileGames), &bundle.Games); err != nil {
		return nil, err
	}
	if err := readOptionalJSON(filepath.Join(dir, fileSNRules), &bundle.SNRules); err != nil {
		return nil, err
	}
	// 单目录与分片使用相同的跑分身份及撤销声明去重规则；同目录跑分视为撤销后的替换记录。
	merger := newBundleMerger()
	merger.mergeBenchmarkDeletes(bundle.DeleteBenchmarks)
	merger.mergeBenchmarks(bundle.Benchmarks)
	bundle.DeleteBenchmarks = merger.bundle.DeleteBenchmarks
	bundle.Benchmarks = merger.bundle.Benchmarks
	return bundle, nil
}

func readOptionalJSON(path string, target any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("seed_json: read %s: %w", path, err)
	}
	if err := json.Unmarshal(b, target); err != nil {
		return fmt.Errorf("seed_json: parse %s: %w", path, err)
	}
	return nil
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func hasAnySeedFile(dir string) bool {
	for _, name := range allSeedFiles {
		if fileExists(filepath.Join(dir, name)) {
			return true
		}
	}
	return false
}

type benchmarkKey struct {
	ProductSlug string
	VariantSlug string
	Suite       string
	Scenario    string
	Source      string
}

type snRuleKey struct {
	Brand    string
	RuleName string
}

type bundleMerger struct {
	bundle      *contract.CanonicalSeedBundle
	chipIdx     map[string]int
	prodIdx     map[string]int
	varIdx      map[string]int
	bmIdx       map[benchmarkKey]int
	bmDeleteIdx map[benchmarkKey]int
	aiIdx       map[string]int
	gameIdx     map[string]int
	snRuleIdx   map[snRuleKey]int
}

func newBundleMerger() *bundleMerger {
	return &bundleMerger{
		bundle:      &contract.CanonicalSeedBundle{},
		chipIdx:     make(map[string]int),
		prodIdx:     make(map[string]int),
		varIdx:      make(map[string]int),
		bmIdx:       make(map[benchmarkKey]int),
		bmDeleteIdx: make(map[benchmarkKey]int),
		aiIdx:       make(map[string]int),
		gameIdx:     make(map[string]int),
		snRuleIdx:   make(map[snRuleKey]int),
	}
}

func (m *bundleMerger) Merge(part *contract.CanonicalSeedBundle) {
	if part == nil {
		return
	}
	for _, c := range part.Chips {
		if idx, ok := m.chipIdx[c.Code]; ok {
			m.bundle.Chips[idx] = c
		} else {
			m.chipIdx[c.Code] = len(m.bundle.Chips)
			m.bundle.Chips = append(m.bundle.Chips, c)
		}
	}
	for _, p := range part.Products {
		if idx, ok := m.prodIdx[p.Slug]; ok {
			m.bundle.Products[idx] = p
		} else {
			m.prodIdx[p.Slug] = len(m.bundle.Products)
			m.bundle.Products = append(m.bundle.Products, p)
		}
	}
	for _, v := range part.Variants {
		if idx, ok := m.varIdx[v.Slug]; ok {
			m.bundle.Variants[idx] = v
		} else {
			m.varIdx[v.Slug] = len(m.bundle.Variants)
			m.bundle.Variants = append(m.bundle.Variants, v)
		}
	}
	m.mergeBenchmarkDeletes(part.DeleteBenchmarks)
	m.mergeBenchmarks(part.Benchmarks)
	for _, ai := range part.AIModels {
		if idx, ok := m.aiIdx[ai.Slug]; ok {
			m.bundle.AIModels[idx] = ai
		} else {
			m.aiIdx[ai.Slug] = len(m.bundle.AIModels)
			m.bundle.AIModels = append(m.bundle.AIModels, ai)
		}
	}
	for _, g := range part.Games {
		if idx, ok := m.gameIdx[g.Slug]; ok {
			m.bundle.Games[idx] = g
		} else {
			m.gameIdx[g.Slug] = len(m.bundle.Games)
			m.bundle.Games = append(m.bundle.Games, g)
		}
	}
	for _, r := range part.SNRules {
		m.mergeSNRule(r)
	}
}

func benchmarkIdentity(bm contract.SeedBenchmark) benchmarkKey {
	scenario := strings.TrimSpace(bm.Scenario)
	if scenario == "" {
		scenario = "default"
	}
	return benchmarkKey{
		ProductSlug: bm.ProductSlug,
		VariantSlug: bm.VariantSlug,
		Suite:       bm.Suite,
		Scenario:    scenario,
		Source:      strings.TrimSpace(bm.Source),
	}
}

func (m *bundleMerger) mergeBenchmarks(benchmarks []contract.SeedBenchmark) {
	for _, bm := range benchmarks {
		key := benchmarkIdentity(bm)
		bm.Scenario = key.Scenario
		bm.Source = key.Source
		if idx, ok := m.bmIdx[key]; ok {
			m.bundle.Benchmarks[idx] = bm
		} else {
			m.bmIdx[key] = len(m.bundle.Benchmarks)
			m.bundle.Benchmarks = append(m.bundle.Benchmarks, bm)
		}
	}
}

func (m *bundleMerger) mergeBenchmarkDeletes(declarations []contract.SeedBenchmarkDelete) {
	for _, del := range declarations {
		key := benchmarkKey{
			ProductSlug: del.ProductSlug,
			VariantSlug: del.VariantSlug,
			Suite:       del.Suite,
			Scenario:    strings.ToLower(strings.TrimSpace(del.Scenario)),
			Source:      strings.TrimSpace(del.Source),
		}
		if idx, exists := m.bmDeleteIdx[key]; exists {
			if m.bundle.DeleteBenchmarks[idx].Reason == "" && del.Reason != "" {
				m.bundle.DeleteBenchmarks[idx].Reason = del.Reason
			}
		} else {
			m.bmDeleteIdx[key] = len(m.bundle.DeleteBenchmarks)
			m.bundle.DeleteBenchmarks = append(m.bundle.DeleteBenchmarks, del)
		}

		kept := m.bundle.Benchmarks[:0]
		for _, bm := range m.bundle.Benchmarks {
			if !matchesBenchmarkDelete(bm, del) {
				kept = append(kept, bm)
			}
		}
		if len(kept) != len(m.bundle.Benchmarks) {
			m.bundle.Benchmarks = kept
			m.bmIdx = make(map[benchmarkKey]int, len(kept))
			for i, bm := range kept {
				m.bmIdx[benchmarkIdentity(bm)] = i
			}
		}
	}
}

func matchesBenchmarkDelete(bm contract.SeedBenchmark, del contract.SeedBenchmarkDelete) bool {
	if bm.ProductSlug != del.ProductSlug || bm.Suite != del.Suite {
		return false
	}
	if del.VariantSlug != "" && bm.VariantSlug != del.VariantSlug {
		return false
	}
	if del.Scenario != "" && !strings.EqualFold(benchmarkIdentity(bm).Scenario, strings.TrimSpace(del.Scenario)) {
		return false
	}
	return del.Source == "" || strings.TrimSpace(bm.Source) == strings.TrimSpace(del.Source)
}

func (m *bundleMerger) mergeSNRule(r corecontract.SNRule) {
	k := snRuleKey{Brand: r.Brand, RuleName: r.RuleName}
	if idx, ok := m.snRuleIdx[k]; ok {
		m.bundle.SNRules[idx] = r
	} else {
		m.snRuleIdx[k] = len(m.bundle.SNRules)
		m.bundle.SNRules = append(m.bundle.SNRules, r)
	}
}

func (m *bundleMerger) Bundle() *contract.CanonicalSeedBundle {
	return m.bundle
}
