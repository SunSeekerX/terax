package contract

import (
	"context"
	"time"
)

// ItemKind 区分硬件图谱层级：标准基准型号 vs 非公版/OEM变体 vs 魔改特种版本。
type ItemKind string

const (
	ItemKindBase    ItemKind = "base"
	ItemKindVariant ItemKind = "variant"
	ItemKindMod     ItemKind = "mod"
)

// EffectiveHardwareItem 是经 Prototype + Delta Override 合并后的最终有效硬件视图。
// 跨模块（compare/ai_lab/gaming/video_lab/pc_builder/verify_kit/offline_sync）统一消费该强类型结构。
type EffectiveHardwareItem struct {
	ProductID       uint64         `json:"productId"`
	VariantID       uint64         `json:"variantId,omitempty"`
	Slug            string         `json:"slug"`
	Category        string         `json:"category"`
	Kind            ItemKind       `json:"kind"`
	Brand           string         `json:"brand"`
	Series          string         `json:"series"`
	ModelName       string         `json:"modelName"`
	VariantName     string         `json:"variantName,omitempty"`
	DisplayName     string         `json:"displayName"`
	ImageKey        string         `json:"imageKey,omitempty"`
	ImageURL        string         `json:"imageUrl,omitempty"`
	Architecture    string         `json:"architecture,omitempty"`
	DieCode         string         `json:"dieCode,omitempty"`
	ReleaseYear     int            `json:"releaseYear,omitempty"`
	MsrpCNY         float64        `json:"msrpCny,omitempty"`
	RefStreetCNY    float64        `json:"refStreetCny,omitempty"`
	TierScore       float64        `json:"tierScore"`
	TDPWatts        float64        `json:"tdpWatts,omitempty"`
	IsModded        bool           `json:"isModded"`
	ModType         string         `json:"modType,omitempty"`
	ModRiskLevel    string         `json:"modRiskLevel,omitempty"`
	DriverNotes     string         `json:"driverNotes,omitempty"`
	KnownPitfalls   []string       `json:"knownPitfalls,omitempty"`
	WarrantyPolicy  string         `json:"warrantyPolicy,omitempty"`
	Tags            []string       `json:"tags,omitempty"`
	Specs           map[string]any `json:"specs"`
	BaseSpecs       map[string]any `json:"baseSpecs,omitempty"`
	DeltaSpecs      map[string]any `json:"deltaSpecs,omitempty"`
	RawExtras       map[string]any `json:"rawExtras,omitempty"`
	ThermalPads     []ThermalPad   `json:"thermalPads,omitempty"`
	Benchmarks      []BenchmarkRec `json:"benchmarks,omitempty"`
}

// ThermalPad 记录显卡/设备各部位导热垫原厂厚度与硬度规格，便于翻新清灰速查。
type ThermalPad struct {
	Zone         string  `json:"zone"`
	ThicknessMM  float64 `json:"thicknessMm"`
	Conductivity float64 `json:"conductivityWmk,omitempty"`
	Notes        string  `json:"notes,omitempty"`
}

// BenchmarkRec 为跨模块统一跑分与能效记录。
type BenchmarkRec struct {
	ID         uint64  `json:"id"`
	ProductID  uint64  `json:"productId"`
	VariantID  uint64  `json:"variantId,omitempty"`
	Suite      string  `json:"suite"`
	Scenario   string  `json:"scenario,omitempty"`
	Score      float64 `json:"score"`
	Unit       string  `json:"unit"`
	PowerWatts float64 `json:"powerWatts,omitempty"`
	TempC      float64 `json:"tempC,omitempty"`
	Source     string  `json:"source,omitempty"`
}

// AIModelProfile 为 AI 算力实验室使用的模型预设（LLM/生图/生视频）。
type AIModelProfile struct {
	ID              uint64   `json:"id"`
	Slug            string   `json:"slug"`
	Name            string   `json:"name"`
	Family          string   `json:"family"`
	TaskType        string   `json:"taskType"` // llm | image | video
	ParamsBillions  float64  `json:"paramsBillions"`
	ActiveBillions  float64  `json:"activeBillions"`
	NumLayers       int      `json:"numLayers"`
	NumKVHeads      int      `json:"numKvHeads"`
	HeadDim         int      `json:"headDim"`
	DefaultContext  int      `json:"defaultContext"`
	BaseVRAMGB      float64  `json:"baseVramGb"` // 生图/生视频基线显存
	MinVRAMGB       float64  `json:"minVramGb"`
	SupportsFP8     bool     `json:"supportsFp8"`
	SupportsFP4     bool     `json:"supportsFp4"`
	ReferenceNotes  string   `json:"referenceNotes,omitempty"`
	SupportedQuants []string `json:"supportedQuants,omitempty"`
}

// GameProfile 为游戏帧率与瓶颈评估引擎使用的游戏预设。
type GameProfile struct {
	ID              uint64  `json:"id"`
	Slug            string  `json:"slug"`
	Name            string  `json:"name"`
	Platform        string  `json:"platform"` // pc | mobile
	Genre           string  `json:"genre"`
	BaselineGPUScore float64 `json:"baselineGpuScore"` // 对应 1080P 高画质 60fps 的标准 TimeSpy/GPU 基准分
	BaselineCPUScore float64 `json:"baselineCpuScore"` // 对应 60fps CPU 基准分
	VRAM1080PGB     float64 `json:"vram1080pGb"`
	VRAM1440PGB     float64 `json:"vram1440pGb"`
	VRAM2160PGB     float64 `json:"vram2160pGb"`
	CPUBoundWeight  float64 `json:"cpuBoundWeight"` // 0~1，网游更高，3A 更偏 GPU
	SupportsDLSS    bool    `json:"supportsDlss"`
	SupportsFSR     bool    `json:"supportsFsr"`
	SupportsFG      bool    `json:"supportsFg"`
	Notes           string  `json:"notes,omitempty"`
}

// SNRule 为硬件 SN 生产日期与矿潮期风险解码规则。
type SNRule struct {
	ID            uint64 `json:"id"`
	Brand         string `json:"brand"`
	Category      string `json:"category"`
	RuleName      string `json:"ruleName"`
	Pattern       string `json:"pattern"`
	YearGroup     int    `json:"yearGroup"`
	MonthGroup    int    `json:"monthGroup"`
	YearFormat    string `json:"yearFormat"`  // yy | yyyy | alpha_asus | alpha_msi
	MonthFormat   string `json:"monthFormat"` // mm | hex_1_c | week_ww
	WarrantyYears int    `json:"warrantyYears"`
	PersonalRMA   bool   `json:"personalRma"`
	ExampleSN     string `json:"exampleSn"`
	Notes         string `json:"notes,omitempty"`
}

// CatalogFilter 定义跨模块硬件检索查询条件。
type CatalogFilter struct {
	Category      string
	Brand         string
	Kind          string // "" | "base" | "variant" | "mod"
	Architecture  string
	Keyword       string
	ModdedOnly    *bool
	YearMin       int
	YearMax       int
	PriceMin      float64
	PriceMax      float64
	PricedOnly    bool
	TdpMin        float64
	TdpMax        float64
	HasBenchmarks bool
	SortBy        string // tier_desc | tier_asc | price_asc | price_desc | vram_desc | vram_asc | release_desc | release_asc | tdp_desc | tdp_asc | name_asc | name_desc
	Page          int
	PageSize      int
}

// FacetBucket 表示单个筛选维度的聚合计数桶。
type FacetBucket struct {
	Value string `json:"value"`
	Count int64  `json:"count"`
}

// CatalogKindCounts 汇总当前范围内的原厂基准、非公变体与魔改数量。
type CatalogKindCounts struct {
	Base    int64 `json:"base"`
	Variant int64 `json:"variant"`
	Mod     int64 `json:"mod"`
}

// CatalogFacets 提供全库 SQL 精确聚合的多维筛选分面数据（不受分页截断）。
type CatalogFacets struct {
	Total         int64             `json:"total"`
	ModdedTotal   int64             `json:"moddedTotal"`
	Kinds         CatalogKindCounts `json:"kinds"`
	Categories    []FacetBucket     `json:"categories"`
	Brands        []FacetBucket     `json:"brands"`
	Architectures []FacetBucket     `json:"architectures"`
	ReleaseYears  []FacetBucket     `json:"releaseYears"`
}

// CatalogQueryPort 是 catalog 积木向宿主注册的唯一只读查询端口（彻底阻断 modules/* 之间横向 import）。
type CatalogQueryPort interface {
	GetEffectiveBySlug(ctx context.Context, slug string) (*EffectiveHardwareItem, error)
	GetEffectiveBySlugs(ctx context.Context, slugs []string) ([]EffectiveHardwareItem, error)
	ListEffective(ctx context.Context, f CatalogFilter) ([]EffectiveHardwareItem, int64, error)
	ListAIModels(ctx context.Context, taskType string) ([]AIModelProfile, error)
	GetAIModelBySlug(ctx context.Context, slug string) (*AIModelProfile, error)
	ListGames(ctx context.Context, platform string) ([]GameProfile, error)
	GetGameBySlug(ctx context.Context, slug string) (*GameProfile, error)
	ListSNRules(ctx context.Context, brand string) ([]SNRule, error)
}

// HardwareCatalogUpdatedEvent 当硬件/变体/魔改/跑分发生写变更时发布的强类型事件（附完整语义）。
type HardwareCatalogUpdatedEvent struct {
	Reason    string    `json:"reason"`
	Category  string    `json:"category,omitempty"`
	Slugs     []string  `json:"slugs,omitempty"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// OfflineSnapshotBuiltEvent 离线数据包构建完成事件。
type OfflineSnapshotBuiltEvent struct {
	Version    string    `json:"version"`
	SHA256     string    `json:"sha256"`
	ItemCount  int       `json:"itemCount"`
	SizeBytes  int64     `json:"sizeBytes"`
	BuiltAt    time.Time `json:"builtAt"`
}
