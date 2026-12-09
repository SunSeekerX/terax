package http_compress

import (
	"net/http"
	"strings"

	"terax_server/pkg/logger"
)

// decompressRoundTripper 上游响应流式解压兜底(br/zstd/自定义 Accept-Encoding 场景).
type decompressRoundTripper struct {
	base http.RoundTripper
}

// NewDecompressRoundTripper 包装 base RoundTripper 做上游响应流式解压兜底.返回 http.RoundTripper 供各池 client 的 Transport 复用.
func NewDecompressRoundTripper(base http.RoundTripper) http.RoundTripper {
	if logged, ok := base.(*logger.LoggingRoundTripper); ok {
		// 日志读取解压后的正文,避免 br/gzip/zstd 字节直接进入终端;保留原 transport 的日志选项。
		outer := *logged
		outer.Inner = &decompressRoundTripper{base: logged.Inner}
		return &outer
	}
	return &decompressRoundTripper{base: base}
}

func (d *decompressRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := d.base.RoundTrip(req)
	if err != nil {
		return resp, err
	}
	observer := ResponseObserverFrom(req.Context())
	encoding := resp.Header.Get("Content-Encoding")
	if observer != nil {
		observer.ResponseHeaders(resp.StatusCode)
		observer.BodyEncoding(encoding, resp.Uncompressed)
	}
	// stdlib transparent gzip 已解码 或 无 Content-Encoding:原样返回,不重复解压
	if resp.Uncompressed {
		resp.Body = observeResponseBody(resp.Body, observer, "decoded_body_first")
		return resp, nil
	}
	resp.Body = observeResponseBody(resp.Body, observer, "raw_body_first")
	if encoding == "" || strings.EqualFold(strings.TrimSpace(encoding), "identity") {
		resp.Body = observeResponseBody(resp.Body, observer, "decoded_body_first")
		return resp, nil
	}
	reader, derr := NewDecompressReader(encoding, resp.Body)
	if derr != nil {
		// 不支持的编码(含组合编码里出现未知项):原样透传(与未包装时行为一致,不引入新失败),留痕便于诊断"下游解析到压缩字节坏流"
		logger.L.Warnf("[decompress] 不支持的 content-encoding=%q, 原样透传压缩响应: %v", encoding, derr)
		return resp, nil
	}
	resp.Body = observeResponseBody(reader, observer, "decoded_body_first")
	resp.Header.Del("Content-Encoding")
	resp.Header.Del("Content-Length")
	resp.ContentLength = -1
	resp.Uncompressed = true
	return resp, nil
}

// CloseIdleConnections 透传底层 Transport 的空闲连接清理(http.Client.CloseIdleConnections 与连接池 evict/cleanup 依赖此方法回收空闲连接)
func (d *decompressRoundTripper) CloseIdleConnections() {
	if ci, ok := d.base.(interface{ CloseIdleConnections() }); ok {
		ci.CloseIdleConnections()
	}
}
