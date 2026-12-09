package utils

import "cmp"

// Ptr 返回值的指针(字面量/临时值取址)
func Ptr[T any](v T) *T {
	return &v
}

// Deref 解引用指针,nil 返回 def
func Deref[T any](p *T, def T) T {
	if p == nil {
		return def
	}
	return *p
}

// StrPtrOrNil 空串返回 nil,否则返回指向该值副本的指针(可空列写入语义)
func StrPtrOrNil(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// BoolToInt true->1 false->0(tinyint 列写入)
func BoolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// BoolToUint8 true->1 false->0(uint8 布尔列写入)
func BoolToUint8(b bool) uint8 {
	if b {
		return 1
	}
	return 0
}

// AsString 尝试断言为字符串,非 string 返回 ""
func AsString(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

// MapString 从 map[string]any 安全取字符串字段,nil 或非 string 返回 ""
func MapString(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	s, _ := m[key].(string)
	return s
}

// Clamp 将值钳制到 [minVal, maxVal] 闭区间
func Clamp[T cmp.Ordered](v, minVal, maxVal T) T {
	if v < minVal {
		return minVal
	}
	if v > maxVal {
		return maxVal
	}
	return v
}
