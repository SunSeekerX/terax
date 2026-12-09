// Package httpstream 非 relay 流式/下载 handler 的 per-write 写超时(gap 判活续 deadline)
package httpstream

import (
	"net/http"
	"time"
)

// WriteDeadline 单次写客户端允许的最长耗时.与 relay 热路径 provider.streamWriteDeadline 一致(30s):
// 写一块(一个 SSE 帧/一段 body)必须在此时限内被客户端收下, 否则视为慢读断开; 帧间空闲由"每次写前刷新"豁免.
const WriteDeadline = 30 * time.Second

// ResetWriteDeadline 供能自己控制写出点的 handler(SSE 循环/写帧 helper)在每次写客户端前调用,
// 把连接写 deadline 续到 now+WriteDeadline.best-effort: 底层不支持 SetWriteDeadline(被无 Unwrap 的 wrapper 挡住等)
// 时返回错误, 忽略即可(此时该响应退回到无本包保护, 但也不会被本包误伤).
func ResetWriteDeadline(w http.ResponseWriter) {
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(WriteDeadline))
}

// DisableWriteDeadline 取消写 deadline(relay/WS 入口用,须在业务 wrapper 前)
func DisableWriteDeadline(w http.ResponseWriter) {
	_ = http.NewResponseController(w).SetWriteDeadline(time.Time{})
}

// DeadlineWriter 包装 http.ResponseWriter: 每次 Write 前把写 deadline 续到 now+WriteDeadline.
// 供"写出点在本 handler 控制不到的代码里"的下载/透传使用--把 c.Writer 交给 service 层 io.Copy,
// zip.Writer,http.ServeFile 前先包一层, 这些内部逐块 Write 时即自动续期, 长下载不被全局 WriteTimeout 截断.
type DeadlineWriter struct {
	http.ResponseWriter
	rc *http.ResponseController
}

// NewDeadlineWriter 必须传原始 gin/http writer(能 Unwrap 到 net.Conn 的 c.Writer), 勿传已被业务 wrapper 包过的.
func NewDeadlineWriter(w http.ResponseWriter) *DeadlineWriter {
	return &DeadlineWriter{ResponseWriter: w, rc: http.NewResponseController(w)}
}

func (d *DeadlineWriter) Write(p []byte) (int, error) {
	_ = d.rc.SetWriteDeadline(time.Now().Add(WriteDeadline))
	return d.ResponseWriter.Write(p)
}

// Flush 透传底层 Flush(http.ServeContent / 流式下载可能用到), 底层非 Flusher 则空操作.
func (d *DeadlineWriter) Flush() {
	if f, ok := d.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// Unwrap 让 http.ResponseController 能穿过本 wrapper 触达底层 writer(取 net.Conn 做 SetWriteDeadline/Flush).
func (d *DeadlineWriter) Unwrap() http.ResponseWriter {
	return d.ResponseWriter
}
