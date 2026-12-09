package contract

import (
	"context"
	"fmt"
	"sync"

	corecontract "terax_server/internal/core/contract"
)

// SeedChip 是数据源统一产出的芯片原型 IR。
type SeedChip struct {
	Code         string         `json:"code"`
	Category     string         `json:"category"`
	Vendor       string         `json:"vendor"`
	Architecture string         `json:"architecture"`
	ProcessNM    string         `json:"processNm"`
	BaseSpecs    map[string]any `json:"baseSpecs"`
	RawExtras    map[string]any `json:"rawExtras,omitempty"`
}

// SeedProduct 是数据源统一产出的标准产品 IR。
type SeedProduct struct {
	Slug         string         `json:"slug"`
	ChipCode     string         `json:"chipCode,omitempty"`
	Category     string         `json:"category"`
	Brand        string         `json:"brand"`
	Series       string         `json:"series"`
	ModelName    string         `json:"modelName"`
	ImageKey     string         `json:"imageKey,omitempty"`
	ReleaseYear  int            `json:"releaseYear"`
	MsrpCNY      float64        `json:"msrpCny"`
	RefStreetCNY float64        `json:"refStreetCny"`
	TierScore    float64        `json:"tierScore"`
	TDPWatts     float64        `json:"tdpWatts"`
	Status       string         `json:"status,omitempty"`
	Tags         []string       `json:"tags,omitempty"`
	Specs        map[string]any `json:"specs"`
	RawExtras    map[string]any `json:"rawExtras,omitempty"`
	Aliases      []string       `json:"aliases,omitempty"`
}

// SeedVariant 是数据源统一产出的非公版/魔改特种硬件 IR（仅含 Delta 覆写）。
type SeedVariant struct {
	ProductSlug       string                    `json:"productSlug"`
	Slug              string                    `json:"slug"`
	Kind              string                    `json:"kind"` // variant | mod
	Brand             string                    `json:"brand"`
	VariantName       string                    `json:"variantName"`
	ImageKey          string                    `json:"imageKey,omitempty"`
	RefStreetCNY      float64                   `json:"refStreetCny"`
	TierScoreOverride float64                   `json:"tierScoreOverride,omitempty"`
	IsModded          bool                      `json:"isModded"`
	ModType           string                    `json:"modType,omitempty"`
	ModRiskLevel      string                    `json:"modRiskLevel,omitempty"`
	DriverNotes       string                    `json:"driverNotes,omitempty"`
	WarrantyPolicy    string                    `json:"warrantyPolicy,omitempty"`
	KnownPitfalls     []string                  `json:"knownPitfalls,omitempty"`
	DeltaSpecs        map[string]any            `json:"deltaSpecs"`
	ThermalPads       []corecontract.ThermalPad `json:"thermalPads,omitempty"`
	Tags              []string                  `json:"tags,omitempty"`
	Aliases           []string                  `json:"aliases,omitempty"`
}

// SeedBenchmark 是数据源统一产出的跑分/能效 IR。
type SeedBenchmark struct {
	ProductSlug string  `json:"productSlug"`
	VariantSlug string  `json:"variantSlug,omitempty"`
	Suite       string  `json:"suite"`
	Scenario    string  `json:"scenario,omitempty"`
	Score       float64 `json:"score"`
	Unit        string  `json:"unit"`
	PowerWatts  float64 `json:"powerWatts,omitempty"`
	TempC       float64 `json:"tempC,omitempty"`
	Source      string  `json:"source,omitempty"`
}

// SeedBenchmarkDelete 声明导入跑分前要撤销的历史记录；空 variant/scenario/source 表示不限制该维度。
// 撤销与同包 Benchmarks 在同一事务内先删后写，使修正记录可随种子包重复导入。
type SeedBenchmarkDelete struct {
	ProductSlug string `json:"productSlug"`
	VariantSlug string `json:"variantSlug,omitempty"`
	Suite       string `json:"suite"`
	Scenario    string `json:"scenario,omitempty"`
	Source      string `json:"source,omitempty"`
	Reason      string `json:"reason,omitempty"`
}

// CanonicalSeedBundle 是星型数据源驱动轴的统一输出 IR。
type CanonicalSeedBundle struct {
	Chips            []SeedChip                    `json:"chips"`
	Products         []SeedProduct                 `json:"products"`
	Variants         []SeedVariant                 `json:"variants"`
	Benchmarks       []SeedBenchmark               `json:"benchmarks"`
	DeleteBenchmarks []SeedBenchmarkDelete         `json:"deleteBenchmarks,omitempty"`
	AIModels         []corecontract.AIModelProfile `json:"aiModels"`
	Games            []corecontract.GameProfile    `json:"games"`
	SNRules          []corecontract.SNRule         `json:"snRules"`
}

// Ingestor 定义外部数据源驱动接口（本地 JSON 种子 / TechPowerUp / LLM 解析等）。
type Ingestor interface {
	Name() string
	Load(ctx context.Context, sourceURI string) (*CanonicalSeedBundle, error)
}

var (
	mu  sync.RWMutex
	reg = make(map[string]Ingestor)
)

func Register(in Ingestor) {
	mu.Lock()
	defer mu.Unlock()
	if _, ok := reg[in.Name()]; ok {
		panic(fmt.Sprintf("ingestors: duplicate %q", in.Name()))
	}
	reg[in.Name()] = in
}

func Get(name string) (Ingestor, bool) {
	mu.RLock()
	defer mu.RUnlock()
	v, ok := reg[name]
	return v, ok
}
