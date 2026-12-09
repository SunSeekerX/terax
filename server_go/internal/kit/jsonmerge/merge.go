package jsonmerge

import "encoding/json"

// MergeMap 将 delta 深度覆写到 base 上，返回全新副本，不修改原始入参。
// 遵循 Prototype + Delta Override 规则：
// - 同名嵌套对象递归合并；
// - 标量或数组由 delta 直接覆写；
// - delta 中显式 nil 表示清除（tombstone，例如魔改计算卡移除显示输出接口）。
func MergeMap(base, delta map[string]any) map[string]any {
	out := cloneMap(base)
	for k, dv := range delta {
		if dv == nil {
			delete(out, k)
			continue
		}
		dMap, dIsMap := dv.(map[string]any)
		bMap, bIsMap := out[k].(map[string]any)
		if dIsMap && bIsMap {
			out[k] = MergeMap(bMap, dMap)
		} else {
			out[k] = cloneValue(dv)
		}
	}
	return out
}

// ParseMap 将 JSON 字符串或字节解析为 map[string]any，空内容返回空 map。
func ParseMap(raw string) (map[string]any, error) {
	if raw == "" || raw == "null" || raw == "{}" {
		return map[string]any{}, nil
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		return nil, err
	}
	if m == nil {
		return map[string]any{}, nil
	}
	return m, nil
}

// MustJSON 将 map 编码为紧凑 JSON 字符串，空 map 返回 "{}"。
func MustJSON(m map[string]any) string {
	if len(m) == 0 {
		return "{}"
	}
	b, err := json.Marshal(m)
	if err != nil {
		return "{}"
	}
	return string(b)
}

func cloneMap(src map[string]any) map[string]any {
	dst := make(map[string]any, len(src))
	for k, v := range src {
		dst[k] = cloneValue(v)
	}
	return dst
}

func cloneValue(v any) any {
	switch tv := v.(type) {
	case map[string]any:
		return cloneMap(tv)
	case []any:
		cp := make([]any, len(tv))
		for i, item := range tv {
			cp[i] = cloneValue(item)
		}
		return cp
	default:
		return v
	}
}
