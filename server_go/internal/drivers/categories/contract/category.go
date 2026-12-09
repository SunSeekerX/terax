package contract

import (
	"fmt"
	"sort"
	"sync"

	corecontract "terax_server/internal/core/contract"
)

// FieldMeta 描述每个品类驱动暴露的核心结构化参数元信息，供 Web Admin 表单与 Flutter App 详情页自动渲染。
type FieldMeta struct {
	Key       string `json:"key"`
	Label     string `json:"label"`
	Unit      string `json:"unit,omitempty"`
	ValueType string `json:"valueType"` // number | string | bool | string_array
	Highlight bool   `json:"highlight,omitempty"`
}

// MetricMeta 是品类驱动支持的天梯排序指标，供服务端校验与客户端选项共用。
type MetricMeta struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Unit  string `json:"unit,omitempty"`
}

// RankingMetrics 为每个品类的派生指标附加通用综合评分。
func RankingMetrics(derived ...MetricMeta) []MetricMeta {
	metrics := make([]MetricMeta, 1, len(derived)+1)
	metrics[0] = MetricMeta{Key: "tier_score", Label: "综合评分"}
	return append(metrics, derived...)
}

// CategoryMeta 描述品类的注册元信息。
type CategoryMeta struct {
	Key                string       `json:"key"`
	Label              string       `json:"label"`
	Group              string       `json:"group"` // compute | platform | power_thermal | terminal
	Icon               string       `json:"icon"`
	Order              int          `json:"order"`
	Fields             []FieldMeta  `json:"fields"`
	LeaderboardMetrics []MetricMeta `json:"leaderboardMetrics"`
}

// CategoryDriver 是“硬件品类驱动轴”的统一接口：新增第 N 个硬件品类只需新增子包并注册，严禁在业务代码写 switch category。
type CategoryDriver interface {
	Meta() CategoryMeta
	ValidateSpec(spec map[string]any) error
	ComputeDerivedMetrics(item *corecontract.EffectiveHardwareItem) map[string]float64
}

var (
	regMu   sync.RWMutex
	drivers = make(map[string]CategoryDriver)
)

// legacyCategoryGroups 将历史聚合品类键展开为独立一级品类列表，保证旧链接/接口平滑兼容。
var legacyCategoryGroups = map[string][]string{
	"gpu":        {"desktop_gpu", "laptop_gpu", "ai_gpu", "workstation_gpu", "gpu"},
	"cpu":        {"desktop_cpu", "laptop_cpu", "server_cpu", "cpu"},
	"mobile_soc": {"phone_soc", "edge_soc", "mobile_soc"},
}

var legacyAliasDefault = map[string]string{
	"gpu":        "desktop_gpu",
	"cpu":        "desktop_cpu",
	"mobile_soc": "phone_soc",
}

// ExpandCategoryKeys 将单个品类键或历史大类键展开为 SQL 查询使用的品类集合。
func ExpandCategoryKeys(key string) []string {
	if key == "" {
		return nil
	}
	if group, ok := legacyCategoryGroups[key]; ok {
		out := make([]string, len(group))
		copy(out, group)
		return out
	}
	return []string{key}
}

func Register(d CategoryDriver) {
	meta := d.Meta()
	if meta.Key == "" {
		panic("categories: empty driver key")
	}
	regMu.Lock()
	defer regMu.Unlock()
	if _, exists := drivers[meta.Key]; exists {
		panic(fmt.Sprintf("categories: duplicate driver %q", meta.Key))
	}
	drivers[meta.Key] = d
}

func Get(key string) (CategoryDriver, bool) {
	regMu.RLock()
	defer regMu.RUnlock()
	if d, ok := drivers[key]; ok {
		return d, true
	}
	if alias, ok := legacyAliasDefault[key]; ok {
		d, exists := drivers[alias]
		return d, exists
	}
	return nil, false
}

func All() []CategoryDriver {
	regMu.RLock()
	defer regMu.RUnlock()
	out := make([]CategoryDriver, 0, len(drivers))
	for _, d := range drivers {
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Meta().Order < out[j].Meta().Order
	})
	return out
}

func AllMeta() []CategoryMeta {
	list := All()
	out := make([]CategoryMeta, 0, len(list))
	for _, d := range list {
		out = append(out, d.Meta())
	}
	return out
}
