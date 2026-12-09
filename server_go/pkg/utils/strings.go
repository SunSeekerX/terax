package utils

import "strings"

// FirstNonEmpty 返回第一个非空串(不 trim), 全空返回 ""
func FirstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

// FirstNonBlank 返回第一个 TrimSpace 后非空的值(返回 trim 后的值), 全空返回 ""
func FirstNonBlank(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

// TruncateRunes 按 rune 截断到最多 maxRunes 个字符(不切坏多字节字符), 不追加省略号
func TruncateRunes(s string, maxRunes int) string {
	runes := []rune(s)
	if len(runes) <= maxRunes {
		return s
	}
	return string(runes[:maxRunes])
}

// TruncateRunesEllipsis 按 rune 截断到 maxRunes 个字符并追加 "...", 未超长原样返回
func TruncateRunesEllipsis(s string, maxRunes int) string {
	runes := []rune(s)
	if len(runes) <= maxRunes {
		return s
	}
	return string(runes[:maxRunes]) + "..."
}

// TruncateBytes 按字节长度截断到最多 n 字节(ASCII/协议头/哈希等纯字节截断场景)
func TruncateBytes(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

// ContainsAny 判断 s 是否包含任意一个子串
func ContainsAny(s string, subs ...string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

// IsMobileUserAgent 按 User-Agent 粗判移动端(支付宝移动端深链拉起门禁, 对齐 NestJS /Mobile|Android|iPhone|iPad|iPod/i)
func IsMobileUserAgent(ua string) bool {
	lower := strings.ToLower(ua)
	return strings.Contains(lower, "mobile") || strings.Contains(lower, "android") ||
		strings.Contains(lower, "iphone") || strings.Contains(lower, "ipad") || strings.Contains(lower, "ipod")
}
