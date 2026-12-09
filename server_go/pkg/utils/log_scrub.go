package utils

import (
	"encoding/json"
	"net/url"
	"regexp"
)

// 日志脱敏:按字段名 denylist 打码请求参数,denylist 与 NestJS log_scrub.ts 逐字一致,命中整值掩码.
// DEC_20260728_001241 用户 API Key 传参名 key 有意不纳入 denylist,排查时需明文可见.
var sensitiveFieldPattern = regexp.MustCompile(`(?i)pass|pwd|secret|token|apikey|accesskey|secretkey|privatekey|salt|credential|authorization`)

const scrubMask = "***"

// ScrubSensitiveJSON 解析 JSON 字节,递归打码命中 denylist 的字段后重新序列化;非 JSON 原样返回
func ScrubSensitiveJSON(raw []byte) []byte {
	if len(raw) == 0 {
		return raw
	}
	var data interface{}
	if err := json.Unmarshal(raw, &data); err != nil {
		return raw
	}
	out, err := json.Marshal(scrubValue(data))
	if err != nil {
		return raw
	}
	return out
}

// ScrubQueryString 解析查询串,打码命中 denylist 的参数后重新编码;解析失败原样返回
func ScrubQueryString(rawQuery string) string {
	if rawQuery == "" {
		return rawQuery
	}
	values, err := url.ParseQuery(rawQuery)
	if err != nil {
		return rawQuery
	}
	for key := range values {
		if sensitiveFieldPattern.MatchString(key) {
			values.Set(key, scrubMask)
		}
	}
	return values.Encode()
}

func scrubValue(v interface{}) interface{} {
	switch val := v.(type) {
	case map[string]interface{}:
		for key, item := range val {
			if sensitiveFieldPattern.MatchString(key) {
				val[key] = scrubMask
			} else {
				val[key] = scrubValue(item)
			}
		}
		return val
	case []interface{}:
		for i, item := range val {
			val[i] = scrubValue(item)
		}
		return val
	default:
		return v
	}
}
