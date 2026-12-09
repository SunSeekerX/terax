package catalog

import (
	"time"
)

type ChipModel struct {
	ID            uint64    `gorm:"primaryKey" json:"id"`
	Code          string    `gorm:"column:code;uniqueIndex" json:"code"`
	Category      string    `gorm:"column:category" json:"category"`
	Vendor        string    `gorm:"column:vendor" json:"vendor"`
	Architecture  string    `gorm:"column:architecture" json:"architecture"`
	ProcessNM     string    `gorm:"column:process_nm" json:"processNm"`
	BaseSpecJSON  string    `gorm:"column:base_spec_json" json:"baseSpecJson"`
	RawExtrasJSON string    `gorm:"column:raw_extras_json" json:"rawExtrasJson"`
	CreatedAt     time.Time `gorm:"column:created_at" json:"createdAt"`
	UpdatedAt     time.Time `gorm:"column:updated_at" json:"updatedAt"`
}

func (ChipModel) TableName() string { return "terax_chip" }

type ProductModel struct {
	ID            uint64    `gorm:"primaryKey" json:"id"`
	Slug          string    `gorm:"column:slug;uniqueIndex" json:"slug"`
	ChipID        *uint64   `gorm:"column:chip_id" json:"chipId"`
	Category      string    `gorm:"column:category" json:"category"`
	Brand         string    `gorm:"column:brand" json:"brand"`
	Series        string    `gorm:"column:series" json:"series"`
	ModelName     string    `gorm:"column:model_name" json:"modelName"`
	ReleaseYear   int       `gorm:"column:release_year" json:"releaseYear"`
	MsrpCNY       float64   `gorm:"column:msrp_cny" json:"msrpCny"`
	RefStreetCNY  float64   `gorm:"column:ref_street_cny" json:"refStreetCny"`
	TierScore     float64   `gorm:"column:tier_score" json:"tierScore"`
	TDPWatts      float64   `gorm:"column:tdp_watts" json:"tdpWatts"`
	Status        string    `gorm:"column:status" json:"status"`
	ImageKey      string    `gorm:"column:image_key" json:"imageKey"`
	TagsJSON      string    `gorm:"column:tags_json" json:"tagsJson"`
	SpecJSON      string    `gorm:"column:spec_json" json:"specJson"`
	RawExtrasJSON string    `gorm:"column:raw_extras_json" json:"rawExtrasJson"`
	SearchText    string    `gorm:"column:search_text" json:"searchText"`
	CreatedAt     time.Time `gorm:"column:created_at" json:"createdAt"`
	UpdatedAt     time.Time `gorm:"column:updated_at" json:"updatedAt"`
}

func (ProductModel) TableName() string { return "terax_product" }

type VariantModel struct {
	ID                uint64    `gorm:"primaryKey" json:"id"`
	ProductID         uint64    `gorm:"column:product_id" json:"productId"`
	Slug              string    `gorm:"column:slug;uniqueIndex" json:"slug"`
	Kind              string    `gorm:"column:kind" json:"kind"`
	Brand             string    `gorm:"column:brand" json:"brand"`
	VariantName       string    `gorm:"column:variant_name" json:"variantName"`
	ImageKey          string    `gorm:"column:image_key" json:"imageKey"`
	RefStreetCNY      float64   `gorm:"column:ref_street_cny" json:"refStreetCny"`
	TierScoreOverride float64   `gorm:"column:tier_score_override" json:"tierScoreOverride"`
	IsModded          bool      `gorm:"column:is_modded" json:"isModded"`
	ModType           string    `gorm:"column:mod_type" json:"modType"`
	ModRiskLevel      string    `gorm:"column:mod_risk_level" json:"modRiskLevel"`
	DriverNotes       string    `gorm:"column:driver_notes" json:"driverNotes"`
	WarrantyPolicy    string    `gorm:"column:warranty_policy" json:"warrantyPolicy"`
	KnownPitfallsJSON string    `gorm:"column:known_pitfalls_json" json:"knownPitfallsJson"`
	DeltaSpecJSON     string    `gorm:"column:delta_spec_json" json:"deltaSpecJson"`
	ThermalPadsJSON   string    `gorm:"column:thermal_pads_json" json:"thermalPadsJson"`
	TagsJSON          string    `gorm:"column:tags_json" json:"tagsJson"`
	SearchText        string    `gorm:"column:search_text" json:"searchText"`
	CreatedAt         time.Time `gorm:"column:created_at" json:"createdAt"`
	UpdatedAt         time.Time `gorm:"column:updated_at" json:"updatedAt"`
}

func (VariantModel) TableName() string { return "terax_variant" }

type BenchmarkModel struct {
	ID         uint64    `gorm:"primaryKey" json:"id"`
	ProductID  uint64    `gorm:"column:product_id" json:"productId"`
	VariantID  uint64    `gorm:"column:variant_id" json:"variantId"`
	Suite      string    `gorm:"column:suite" json:"suite"`
	Scenario   string    `gorm:"column:scenario" json:"scenario"`
	Score      float64   `gorm:"column:score" json:"score"`
	Unit       string    `gorm:"column:unit" json:"unit"`
	PowerWatts float64   `gorm:"column:power_watts" json:"powerWatts"`
	TempC      float64   `gorm:"column:temp_c" json:"tempC"`
	Source     string    `gorm:"column:source" json:"source"`
	CreatedAt  time.Time `gorm:"column:created_at" json:"createdAt"`
}

func (BenchmarkModel) TableName() string { return "terax_benchmark" }

type AIModelRow struct {
	ID                  uint64    `gorm:"primaryKey" json:"id"`
	Slug                string    `gorm:"column:slug;uniqueIndex" json:"slug"`
	Name                string    `gorm:"column:name" json:"name"`
	Family              string    `gorm:"column:family" json:"family"`
	TaskType            string    `gorm:"column:task_type" json:"taskType"`
	ParamsBillions      float64   `gorm:"column:params_billions" json:"paramsBillions"`
	ActiveBillions      float64   `gorm:"column:active_billions" json:"activeBillions"`
	NumLayers           int       `gorm:"column:num_layers" json:"numLayers"`
	NumKVHeads          int       `gorm:"column:num_kv_heads" json:"numKvHeads"`
	HeadDim             int       `gorm:"column:head_dim" json:"headDim"`
	DefaultContext      int       `gorm:"column:default_context" json:"defaultContext"`
	BaseVRAMGB          float64   `gorm:"column:base_vram_gb" json:"baseVramGb"`
	MinVRAMGB           float64   `gorm:"column:min_vram_gb" json:"minVramGb"`
	SupportsFP8         bool      `gorm:"column:supports_fp8" json:"supportsFp8"`
	SupportsFP4         bool      `gorm:"column:supports_fp4" json:"supportsFp4"`
	SupportedQuantsJSON string    `gorm:"column:supported_quants_json" json:"supportedQuantsJson"`
	ReferenceNotes      string    `gorm:"column:reference_notes" json:"referenceNotes"`
	CreatedAt           time.Time `gorm:"column:created_at" json:"createdAt"`
	UpdatedAt           time.Time `gorm:"column:updated_at" json:"updatedAt"`
}

func (AIModelRow) TableName() string { return "terax_ai_model" }

type GameProfileRow struct {
	ID               uint64    `gorm:"primaryKey" json:"id"`
	Slug             string    `gorm:"column:slug;uniqueIndex" json:"slug"`
	Name             string    `gorm:"column:name" json:"name"`
	Platform         string    `gorm:"column:platform" json:"platform"`
	Genre            string    `gorm:"column:genre" json:"genre"`
	BaselineGPUScore float64   `gorm:"column:baseline_gpu_score" json:"baselineGpuScore"`
	BaselineCPUScore float64   `gorm:"column:baseline_cpu_score" json:"baselineCpuScore"`
	VRAM1080PGB      float64   `gorm:"column:vram_1080p_gb" json:"vram1080pGb"`
	VRAM1440PGB      float64   `gorm:"column:vram_1440p_gb" json:"vram1440pGb"`
	VRAM2160PGB      float64   `gorm:"column:vram_2160p_gb" json:"vram2160pGb"`
	CPUBoundWeight   float64   `gorm:"column:cpu_bound_weight" json:"cpuBoundWeight"`
	SupportsDLSS     bool      `gorm:"column:supports_dlss" json:"supportsDlss"`
	SupportsFSR      bool      `gorm:"column:supports_fsr" json:"supportsFsr"`
	SupportsFG       bool      `gorm:"column:supports_fg" json:"supportsFg"`
	Notes            string    `gorm:"column:notes" json:"notes"`
	CreatedAt        time.Time `gorm:"column:created_at" json:"createdAt"`
	UpdatedAt        time.Time `gorm:"column:updated_at" json:"updatedAt"`
}

func (GameProfileRow) TableName() string { return "terax_game_profile" }

type SNRuleRow struct {
	ID            uint64    `gorm:"primaryKey" json:"id"`
	Brand         string    `gorm:"column:brand" json:"brand"`
	Category      string    `gorm:"column:category" json:"category"`
	RuleName      string    `gorm:"column:rule_name" json:"ruleName"`
	Pattern       string    `gorm:"column:pattern" json:"pattern"`
	YearGroup     int       `gorm:"column:year_group" json:"yearGroup"`
	MonthGroup    int       `gorm:"column:month_group" json:"monthGroup"`
	YearFormat    string    `gorm:"column:year_format" json:"yearFormat"`
	MonthFormat   string    `gorm:"column:month_format" json:"monthFormat"`
	WarrantyYears int       `gorm:"column:warranty_years" json:"warrantyYears"`
	PersonalRMA   bool      `gorm:"column:personal_rma" json:"personalRma"`
	ExampleSN     string    `gorm:"column:example_sn" json:"exampleSn"`
	Notes         string    `gorm:"column:notes" json:"notes"`
	CreatedAt     time.Time `gorm:"column:created_at" json:"createdAt"`
	UpdatedAt     time.Time `gorm:"column:updated_at" json:"updatedAt"`
}

func (SNRuleRow) TableName() string { return "terax_sn_rule" }
