package canonical

import (
	"fmt"
	"strconv"
	"strings"

	"terax_server/internal/kit/jsonmerge"
)

// ResolveSpecs 按原型继承链合并规格：Chip/Die -> BaseModel -> Variant/SKU -> ModProfile。
// 任意一层只存差异 Delta，避免魔改卡和非公版复制全量参数导致维护失控。
func ResolveSpecs(layers ...map[string]any) map[string]any {
	acc := map[string]any{}
	for _, layer := range layers {
		if len(layer) == 0 {
			continue
		}
		acc = jsonmerge.MergeMap(acc, layer)
	}
	return acc
}

// Float64 从有效规格中安全读取浮点数。
func Float64(specs map[string]any, key string) float64 {
	if specs == nil {
		return 0
	}
	v, ok := specs[key]
	if !ok || v == nil {
		return 0
	}
	switch tv := v.(type) {
	case float64:
		return tv
	case float32:
		return float64(tv)
	case int:
		return float64(tv)
	case int64:
		return float64(tv)
	case string:
		f, _ := strconv.ParseFloat(strings.TrimSpace(tv), 64)
		return f
	default:
		return 0
	}
}

// Int 从有效规格中安全读取整数。
func Int(specs map[string]any, key string) int {
	return int(Float64(specs, key))
}

// String 从有效规格中安全读取字符串。
func String(specs map[string]any, key string) string {
	if specs == nil {
		return ""
	}
	v, ok := specs[key]
	if !ok || v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return strings.TrimSpace(s)
	}
	return strings.TrimSpace(fmt.Sprint(v))
}

// Bool 从有效规格中安全读取布尔值。
func Bool(specs map[string]any, key string) bool {
	if specs == nil {
		return false
	}
	v, ok := specs[key]
	if !ok || v == nil {
		return false
	}
	switch tv := v.(type) {
	case bool:
		return tv
	case float64:
		return tv != 0
	case int:
		return tv != 0
	case string:
		return strings.EqualFold(strings.TrimSpace(tv), "true") || strings.TrimSpace(tv) == "1"
	default:
		return false
	}
}

// StringSlice 从有效规格中读取字符串数组。
func StringSlice(specs map[string]any, key string) []string {
	if specs == nil {
		return nil
	}
	v, ok := specs[key]
	if !ok || v == nil {
		return nil
	}
	switch tv := v.(type) {
	case []string:
		return append([]string{}, tv...)
	case []any:
		out := make([]string, 0, len(tv))
		for _, item := range tv {
			s := strings.TrimSpace(fmt.Sprint(item))
			if s != "" {
				out = append(out, s)
			}
		}
		return out
	default:
		return nil
	}
}
