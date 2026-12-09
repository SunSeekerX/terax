// Package tracehdr 请求诊断 trace 的 HTTP 头契约常量.
// DEC_20260728_001241 独立 pkg:base 与 biz 都能引用,避免 base 反向 import biz.
package tracehdr

// Header 诊断 trace id 响应头名;与 CH/日志/错误体 extra.trace_id 同号.
const Header = "X-Relay-Trace-Id"
