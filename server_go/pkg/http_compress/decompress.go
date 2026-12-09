// Package httpcompress 提供上游响应解压的通用能力(零业务依赖,供 relay/proxy_pool 等各业务域共用).
package http_compress

import (
	"bytes"
	"compress/gzip"
	"compress/zlib"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/andybalholm/brotli"
	"github.com/klauspost/compress/zstd"
)

type UnsupportedContentEncodingError struct {
	Encoding string
}

func (e *UnsupportedContentEncodingError) Error() string {
	return fmt.Sprintf("unsupported content-encoding: %s", e.Encoding)
}

// ErrDecompressedTooLarge 解压窗口或输出超过调用方上限(入站压缩炸弹)
// DEC_20260906_105545 草稿纸与正文同一上限:WithDecoderMaxWindow/MaxMemory=maxBytes,超限不先按库默认 512MiB 分配
var ErrDecompressedTooLarge = errors.New("decompressed request body too large")

// zstdInboundOpts 入站解压:窗口与解码内存跟输出上限同一数字,超限在分配草稿纸前失败
func zstdInboundOpts(maxBytes int64) []zstd.DOption {
	n := uint64(maxBytes)
	return []zstd.DOption{
		zstd.WithDecoderConcurrency(1),
		zstd.WithDecoderMaxWindow(n),
		zstd.WithDecoderMaxMemory(n),
	}
}

func isZstdLimitErr(err error) bool {
	return errors.Is(err, zstd.ErrWindowSizeExceeded) || errors.Is(err, zstd.ErrDecoderSizeExceeded)
}

// DecompressByEncoding 按 Content-Encoding 解压请求体,支持 identity/zstd/gzip/deflate/br(对齐 NestJS body parser 的 SUPPORTED_ENCODINGS)
// maxBytes>0 时读到 maxBytes+1 上限(让调用方按 len>maxBytes 检测压缩炸弹);不支持的编码返回 error,由调用方转 400/415
type BodyReadResources struct {
	Read    func(io.Reader, int64) ([]byte, error)
	Reserve func(int64) error
	Release func(int64)
}

func DecompressByEncoding(encoding string, data []byte, maxBytes int64, resources ...BodyReadResources) ([]byte, error) {
	enc := strings.ToLower(strings.TrimSpace(encoding))
	if enc == "" || enc == "identity" {
		return data, nil
	}
	var reader io.Reader
	read := func(reader io.Reader, _ int64) ([]byte, error) { return io.ReadAll(reader) }
	var reserve func(int64) error
	var release func(int64)
	if len(resources) > 0 {
		if resources[0].Read != nil {
			read = resources[0].Read
		}
		reserve = resources[0].Reserve
		release = resources[0].Release
	}
	var workspaceBytes, contentLength int64
	defer func() {
		if release != nil && workspaceBytes > 0 {
			release(workspaceBytes)
		}
	}()
	if reserve != nil && enc != "zstd" {
		workspace := int64(256 << 10)
		if enc == "br" {
			workspace = 16 << 20
		}
		if err := reserve(workspace); err != nil {
			return nil, err
		}
		workspaceBytes += workspace
	}
	switch enc {
	case "zstd":
		// 流式解压 + LimitReader 卡输出;窗口/解码内存与 maxBytes 同值,防帧头大窗口先分配
		opts := []zstd.DOption{zstd.WithDecoderConcurrency(1)}
		if maxBytes > 0 {
			opts = zstdInboundOpts(maxBytes)
		}
		if reserve != nil {
			var header zstd.Header
			if err := header.Decode(data); err != nil {
				return nil, err
			}
			window := header.WindowSize
			if header.SingleSegment {
				window = header.FrameContentSize
			}
			if maxBytes > 0 && (window > uint64(maxBytes) || header.FrameContentSize > uint64(maxBytes)) {
				return nil, ErrDecompressedTooLarge
			}
			window = max(window, 1024)
			if err := reserve(int64(window) + (512 << 10)); err != nil {
				return nil, err
			}
			workspaceBytes += int64(window) + (512 << 10)
			contentLength = int64(header.FrameContentSize)
			// 多帧仍可解码,后续帧不能在已预留窗口之外分配.
			opts = append(opts, zstd.WithDecoderMaxWindow(window))
		}
		zr, err := zstd.NewReader(bytes.NewReader(data), opts...)
		if err != nil {
			if isZstdLimitErr(err) {
				return nil, ErrDecompressedTooLarge
			}
			return nil, err
		}
		defer zr.Close()
		reader = zr
	case "gzip", "x-gzip":
		gr, err := gzip.NewReader(bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		defer gr.Close()
		reader = gr
	case "deflate":
		zr, err := zlib.NewReader(bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		defer zr.Close()
		reader = zr
	case "br":
		reader = brotli.NewReader(bytes.NewReader(data))
	default:
		return nil, &UnsupportedContentEncodingError{Encoding: enc}
	}
	if maxBytes > 0 {
		out, err := read(io.LimitReader(reader, maxBytes+1), contentLength)
		if err != nil {
			if isZstdLimitErr(err) {
				return nil, ErrDecompressedTooLarge
			}
			return nil, err
		}
		return out, nil
	}
	out, err := read(reader, contentLength)
	if err != nil {
		return nil, err
	}
	return out, nil
}

// decompressReadCloser 组合解压流与底层 body:Read 走解压器,Close 同时关解压器(如有)与底层 body.
// 底层 body 必须 Close 才能把连接归还池(否则连接泄漏),故 Close 收口两者.
type decompressReadCloser struct {
	decoder io.Reader     // 解压后数据流
	closer  io.Closer     // 解压器自身 Closer(gzip/deflate 有;zstd 用适配器;brotli 无为 nil)
	body    io.ReadCloser // 底层上游 body
}

func (d *decompressReadCloser) Read(p []byte) (int, error) {
	return d.decoder.Read(p)
}

func (d *decompressReadCloser) Close() error {
	if d.closer != nil {
		d.closer.Close()
	}
	return d.body.Close()
}

// zstdDecoderCloser 适配 *zstd.Decoder.Close()(无返回值)到 io.Closer
type zstdDecoderCloser struct {
	dec *zstd.Decoder
}

func (z zstdDecoderCloser) Close() error {
	z.dec.Close()
	return nil
}

// isDecompressSupported 报告单个 content-encoding 是否可解压(与 newSingleDecompressReader 的 case 对齐),组合编码整体校验用
func isDecompressSupported(enc string) bool {
	switch enc {
	case "gzip", "x-gzip", "deflate", "br", "zstd":
		return true
	}
	return false
}

// newSingleDecompressReader 单个编码的流式解压包装(复用 DecompressByEncoding 同一套库选型);enc 已 trim+lower 且非 identity/空
func newSingleDecompressReader(enc string, body io.ReadCloser) (io.ReadCloser, error) {
	switch enc {
	case "gzip", "x-gzip":
		gr, err := gzip.NewReader(body)
		if err != nil {
			return nil, err
		}
		return &decompressReadCloser{decoder: gr, closer: gr, body: body}, nil
	case "deflate":
		zr, err := zlib.NewReader(body)
		if err != nil {
			return nil, err
		}
		return &decompressReadCloser{decoder: zr, closer: zr, body: body}, nil
	case "br":
		return &decompressReadCloser{decoder: brotli.NewReader(body), body: body}, nil
	case "zstd":
		zr, err := zstd.NewReader(body, zstd.WithDecoderConcurrency(1))
		if err != nil {
			return nil, err
		}
		return &decompressReadCloser{decoder: zr, closer: zstdDecoderCloser{zr}, body: body}, nil
	}
	return nil, &UnsupportedContentEncodingError{Encoding: enc}
}

// lazyDecompressReader 惰性解压链:首次 Read 才建 decoder
type lazyDecompressReader struct {
	encs   []string      // 待解压编码(已校验支持,按 Content-Encoding 列表顺序)
	body   io.ReadCloser // 底层上游 body
	reader io.ReadCloser // 首次 Read 惰性构建的解压链顶层(含构建到一半的部分链,供 Close 级联);nil=未构建
	err    error         // 构建失败缓存:后续 Read 直接返回,不重复构建/消费
	built  bool
}

func (l *lazyDecompressReader) Read(p []byte) (int, error) {
	if !l.built {
		l.built = true
		// 逆序逐层包装:列表末尾编码最先解压.reader 从 body 起,每层包住前一层
		reader := l.body
		for i := len(l.encs) - 1; i >= 0; i-- {
			wrapped, err := newSingleDecompressReader(l.encs[i], reader)
			if err != nil {
				l.err = err
				break // reader 停在已建好的部分链,Close 经其 body 字段级联到底层
			}
			reader = wrapped
		}
		l.reader = reader
	}
	if l.err != nil {
		return 0, l.err
	}
	return l.reader.Read(p)
}

func (l *lazyDecompressReader) Close() error {
	if l.reader != nil {
		return l.reader.Close()
	}
	return l.body.Close()
}

// NewDecompressReader 按 Content-Encoding 流式包装 body;构造只校验,首次 Read 建链
func NewDecompressReader(encoding string, body io.ReadCloser) (io.ReadCloser, error) {
	// 校验全部支持:identity/空跳过,任一不支持则整体返回错误,body 不动(构造期不建任何 decoder,零消费)
	encs := make([]string, 0, 2)
	for _, part := range strings.Split(encoding, ",") {
		enc := strings.ToLower(strings.TrimSpace(part))
		if enc == "" || enc == "identity" {
			continue
		}
		if !isDecompressSupported(enc) {
			return nil, &UnsupportedContentEncodingError{Encoding: enc}
		}
		encs = append(encs, enc)
	}
	if len(encs) == 0 {
		return body, nil
	}
	// decoder 链惰性构建(延到首次 Read),构造期零消费底层
	return &lazyDecompressReader{encs: encs, body: body}, nil
}
