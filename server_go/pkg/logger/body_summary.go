package logger

import (
	"encoding/json"
	"strconv"
	"strings"
)

// 上游请求体打印摘要(移植自 NestJS server/src/common/request_body_log.ts,行为对齐).
// TERAX_BODY_LOG=summary 时省略大体积内容(messages/history/system/resourceMetrics 等),仅打印统计摘要.
// 按 key 智能折叠:messages/input/contents/history/currentMessage/system/tools/resourceMetrics 等命中专用摘要,其余递归原样.

type summaryCounters struct {
	blockCount map[string]int
	textChars  int
	toolUse    int
	toolResult int
	images     int
	documents  int
}

func newSummaryCounters() *summaryCounters {
	return &summaryCounters{blockCount: map[string]int{}}
}

func addCount(m map[string]int, key string) { m[key]++ }

func (c *summaryCounters) addTextChars(value interface{}) {
	if s, ok := value.(string); ok {
		c.textChars += len(s)
	}
}

func normalizeType(value interface{}, fallback string) string {
	if s, ok := value.(string); ok && strings.TrimSpace(s) != "" {
		return s
	}
	return fallback
}

func asMap(v interface{}) map[string]interface{} {
	if m, ok := v.(map[string]interface{}); ok {
		return m
	}
	return nil
}

func asSlice(v interface{}) []interface{} {
	if s, ok := v.([]interface{}); ok {
		return s
	}
	return nil
}

func detectBlockType(block map[string]interface{}) string {
	if t, ok := block["type"].(string); ok && strings.TrimSpace(t) != "" {
		return t
	}
	if _, ok := block["text"].(string); ok {
		return "text"
	}
	if block["image_url"] != nil {
		return "image"
	}
	if src := asMap(block["source"]); src != nil {
		if src["type"] == "base64" {
			return "image"
		}
	}
	if block["inlineData"] != nil {
		return "image"
	}
	if block["fileData"] != nil || block["document"] != nil {
		return "document"
	}
	if block["functionCall"] != nil {
		return "function_call"
	}
	if block["functionResponse"] != nil {
		return "function_response"
	}
	return "unknown"
}

func recordBlock(block map[string]interface{}, c *summaryCounters) {
	if block == nil {
		return
	}
	t := detectBlockType(block)
	addCount(c.blockCount, t)
	c.addTextChars(block["text"])
	c.addTextChars(block["content"])
	c.addTextChars(block["input_text"])
	c.addTextChars(block["output_text"])
	c.addTextChars(block["reasoning"])

	if t == "tool_use" || t == "function_call" || t == "computer_call" {
		c.toolUse++
	}
	if t == "tool_result" || t == "function_response" || t == "computer_call_output" {
		c.toolResult++
	}
	if strings.Contains(t, "image") {
		c.images++
	}
	if strings.Contains(t, "document") || strings.Contains(t, "file") {
		c.documents++
	}

	if block["functionCall"] != nil {
		c.toolUse++
	}
	if block["functionResponse"] != nil {
		c.toolResult++
	}
	if block["inlineData"] != nil {
		c.images++
	}
	if fd := asMap(block["fileData"]); fd != nil {
		if mt, ok := fd["mimeType"].(string); ok && strings.HasPrefix(mt, "image/") {
			c.images++
		} else {
			c.documents++
		}
	}
}

func summarizeMessages(messages []interface{}) map[string]interface{} {
	roleCount := map[string]int{}
	c := newSummaryCounters()
	for _, m := range messages {
		msg := asMap(m)
		if msg == nil {
			continue
		}
		addCount(roleCount, normalizeType(msg["role"], "unknown"))
		content := msg["content"]
		if s, ok := content.(string); ok {
			c.textChars += len(s)
			addCount(c.blockCount, "text")
		} else if arr := asSlice(content); arr != nil {
			for _, b := range arr {
				recordBlock(asMap(b), c)
			}
		} else if cm := asMap(content); cm != nil {
			recordBlock(cm, c)
		}
		if tcs := asSlice(msg["tool_calls"]); tcs != nil {
			c.toolUse += len(tcs)
			for _, tc := range tcs {
				addCount(c.blockCount, normalizeType(asMap(tc)["type"], "tool_call"))
			}
		}
	}
	return map[string]interface{}{
		"_summary": true, "count": len(messages), "roles": roleCount, "blocks": c.blockCount,
		"textChars": c.textChars, "tool_use": c.toolUse, "tool_result": c.toolResult,
		"images": c.images, "documents": c.documents,
	}
}

func summarizeResponsesInput(input []interface{}) map[string]interface{} {
	roleCount := map[string]int{}
	itemTypeCount := map[string]int{}
	c := newSummaryCounters()
	for _, it := range input {
		if s, ok := it.(string); ok {
			addCount(itemTypeCount, "text")
			c.textChars += len(s)
			continue
		}
		item := asMap(it)
		if item == nil {
			continue
		}
		addCount(itemTypeCount, normalizeType(item["type"], "unknown"))
		if item["role"] != nil {
			addCount(roleCount, normalizeType(item["role"], "unknown"))
		}
		content := item["content"]
		if s, ok := content.(string); ok {
			c.textChars += len(s)
			addCount(c.blockCount, "text")
		} else if arr := asSlice(content); arr != nil {
			for _, b := range arr {
				recordBlock(asMap(b), c)
			}
		} else if cm := asMap(content); cm != nil {
			recordBlock(cm, c)
		}
	}
	return map[string]interface{}{
		"_summary": true, "count": len(input), "itemTypes": itemTypeCount, "roles": roleCount,
		"blocks": c.blockCount, "textChars": c.textChars, "tool_use": c.toolUse,
		"tool_result": c.toolResult, "images": c.images, "documents": c.documents,
	}
}

func summarizeGeminiContents(contents []interface{}) map[string]interface{} {
	roleCount := map[string]int{}
	partCount := map[string]int{}
	c := newSummaryCounters()
	for _, ct := range contents {
		content := asMap(ct)
		if content == nil {
			continue
		}
		addCount(roleCount, normalizeType(content["role"], "unknown"))
		for _, p := range asSlice(content["parts"]) {
			part := asMap(p)
			if part == nil {
				continue
			}
			partType := "unknown"
			switch {
			case part["text"] != nil:
				if _, ok := part["text"].(string); ok {
					partType = "text"
				}
			case part["functionCall"] != nil:
				partType = "function_call"
			case part["functionResponse"] != nil:
				partType = "function_response"
			case part["inlineData"] != nil:
				partType = "inline_data"
			case part["fileData"] != nil:
				partType = "file_data"
			case part["executableCode"] != nil:
				partType = "executable_code"
			case part["codeExecutionResult"] != nil:
				partType = "code_execution_result"
			}
			addCount(partCount, partType)
			c.addTextChars(part["text"])
			if partType == "function_call" {
				c.toolUse++
			}
			if partType == "function_response" {
				c.toolResult++
			}
			if partType == "inline_data" {
				c.images++
			}
			if partType == "file_data" {
				if fd := asMap(part["fileData"]); fd != nil {
					if mt, ok := fd["mimeType"].(string); ok && strings.HasPrefix(mt, "image/") {
						c.images++
					} else {
						c.documents++
					}
				}
			}
		}
	}
	return map[string]interface{}{
		"_summary": true, "count": len(contents), "roles": roleCount, "parts": partCount,
		"textChars": c.textChars, "tool_use": c.toolUse, "tool_result": c.toolResult,
		"images": c.images, "documents": c.documents,
	}
}

func summarizeNames(items []interface{}, pick func(map[string]interface{}) string) map[string]interface{} {
	names := []string{}
	for _, it := range items {
		if m := asMap(it); m != nil {
			if n := pick(m); n != "" {
				names = append(names, n)
			}
		}
	}
	if len(names) == 0 {
		return map[string]interface{}{}
	}
	preview := names
	remaining := 0
	if len(names) > 12 {
		preview = names[:12]
		remaining = len(names) - 12
	}
	out := map[string]interface{}{"namesPreview": preview}
	if remaining > 0 {
		out["remainingNames"] = remaining
	}
	return out
}

func firstString(m map[string]interface{}, keys ...string) string {
	for _, k := range keys {
		if s, ok := m[k].(string); ok && s != "" {
			return s
		}
	}
	return ""
}

func summarizeTools(tools []interface{}) map[string]interface{} {
	typeCount := map[string]int{}
	for _, t := range tools {
		tm := asMap(t)
		if tm == nil {
			continue
		}
		typ := firstString(tm, "type")
		if typ == "" {
			if spec := asMap(tm["toolSpecification"]); spec != nil {
				typ = firstString(spec, "type")
			}
		}
		if typ == "" {
			if fn := asMap(tm["function"]); fn != nil {
				typ = firstString(fn, "type")
			}
		}
		if typ == "" {
			typ = "tool"
		}
		addCount(typeCount, typ)
	}
	out := map[string]interface{}{"_summary": true, "count": len(tools), "types": typeCount}
	for k, v := range summarizeNames(tools, func(m map[string]interface{}) string {
		if n := firstString(m, "name"); n != "" {
			return n
		}
		if fn := asMap(m["function"]); fn != nil {
			if n := firstString(fn, "name"); n != "" {
				return n
			}
		}
		if spec := asMap(m["toolSpecification"]); spec != nil {
			return firstString(spec, "name")
		}
		return ""
	}) {
		out[k] = v
	}
	return out
}

func summarizeNamedEntries(items []interface{}, label string) map[string]interface{} {
	out := map[string]interface{}{"_summary": true, "type": label, "count": len(items)}
	for k, v := range summarizeNames(items, func(m map[string]interface{}) string {
		return firstString(m, "name", "fileName", "toolUseId", "toolName")
	}) {
		out[k] = v
	}
	return out
}

// OTLP 遥测 body(resourceMetrics)摘要:折叠资源数/指标数,不打全文数据点
func summarizeOtlpResourceMetrics(resourceMetrics []interface{}) map[string]interface{} {
	scopeCount, metricCount := 0, 0
	for _, r := range resourceMetrics {
		rm := asMap(r)
		if rm == nil {
			continue
		}
		scopeMetrics := asSlice(rm["scopeMetrics"])
		scopeCount += len(scopeMetrics)
		for _, sm := range scopeMetrics {
			metricCount += len(asSlice(asMap(sm)["metrics"]))
		}
	}
	return map[string]interface{}{
		"_summary": true, "type": "otlp_resource_metrics",
		"resources": len(resourceMetrics), "scopes": scopeCount, "metrics": metricCount,
	}
}

func sumTextChars(value interface{}, includeStringItem bool) int {
	if s, ok := value.(string); ok {
		return len(s)
	}
	if arr := asSlice(value); arr != nil {
		total := 0
		for _, item := range arr {
			if m := asMap(item); m != nil {
				if t, ok := m["text"].(string); ok {
					total += len(t)
				}
			} else if includeStringItem {
				if s, ok := item.(string); ok {
					total += len(s)
				}
			}
		}
		return total
	}
	return -1
}

func summarizeSystem(value interface{}) string {
	if n := sumTextChars(value, false); n >= 0 {
		return "<" + strconv.Itoa(n) + " chars omitted>"
	}
	return "<omitted>"
}

func summarizeInstructionLike(value interface{}) string {
	if n := sumTextChars(value, true); n >= 0 {
		return "<" + strconv.Itoa(n) + " chars omitted>"
	}
	if m := asMap(value); m != nil {
		total := 0
		for _, p := range asSlice(m["parts"]) {
			if pm := asMap(p); pm != nil {
				if t, ok := pm["text"].(string); ok {
					total += len(t)
				}
			}
		}
		return "<" + strconv.Itoa(total) + " chars omitted>"
	}
	return "<omitted>"
}

// summarizeValue 按 key 折叠(与 NestJS summarizeValue 对齐)
func summarizeValue(value interface{}, key string) interface{} {
	if value == nil {
		return value
	}
	switch key {
	case "messages":
		if arr := asSlice(value); arr != nil {
			return summarizeMessages(arr)
		}
	case "input":
		if arr := asSlice(value); arr != nil {
			return summarizeResponsesInput(arr)
		}
	case "contents":
		if arr := asSlice(value); arr != nil {
			return summarizeGeminiContents(arr)
		}
	case "resourceMetrics":
		if arr := asSlice(value); arr != nil {
			return summarizeOtlpResourceMetrics(arr)
		}
	case "system":
		return summarizeSystem(value)
	case "instructions", "prompt", "systemInstruction":
		return summarizeInstructionLike(value)
	case "tools", "functions":
		if arr := asSlice(value); arr != nil {
			return summarizeTools(arr)
		}
	case "images":
		if arr := asSlice(value); arr != nil {
			return summarizeNamedEntries(arr, "images")
		}
	case "documents":
		if arr := asSlice(value); arr != nil {
			return summarizeNamedEntries(arr, "documents")
		}
	case "toolUses":
		if arr := asSlice(value); arr != nil {
			return summarizeNamedEntries(arr, "tool_uses")
		}
	case "toolResults":
		if arr := asSlice(value); arr != nil {
			return summarizeNamedEntries(arr, "tool_results")
		}
	}

	if arr := asSlice(value); arr != nil {
		out := make([]interface{}, len(arr))
		for i, item := range arr {
			out[i] = summarizeValue(item, "")
		}
		return out
	}
	if m := asMap(value); m != nil {
		out := map[string]interface{}{}
		for childKey, childValue := range m {
			out[childKey] = summarizeValue(childValue, childKey)
		}
		return out
	}
	return value
}

// summarizeBodyJSON 把 body 字节按 summary 规则折叠后 pretty-print;解析失败原样返回.
func summarizeBodyJSON(body []byte) string {
	var parsed interface{}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return string(body)
	}
	summarized := summarizeValue(parsed, "")
	pretty, err := json.MarshalIndent(summarized, "", "  ")
	if err != nil {
		return string(body)
	}
	return string(pretty)
}

// summarizeBodyCompactJSON 把 body 字节按 summary 规则折叠后输出紧凑单行 JSON;
// 非合法 JSON 返回 ("", false),供简约模式统一压行使用.
func summarizeBodyCompactJSON(body []byte) (string, bool) {
	var parsed interface{}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", false
	}
	summarized := summarizeValue(parsed, "")
	compact, err := json.Marshal(summarized)
	if err != nil {
		return "", false
	}
	return string(compact), true
}

// compactJSON 把合法 JSON 压为单行无缩进 JSON;非 JSON 返回 ("", false).
func compactJSON(body []byte) (string, bool) {
	var parsed interface{}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", false
	}
	compact, err := json.Marshal(parsed)
	if err != nil {
		return "", false
	}
	return string(compact), true
}
