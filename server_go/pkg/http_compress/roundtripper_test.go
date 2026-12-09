package http_compress

import (
	"bytes"
	"compress/gzip"
	"compress/zlib"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/andybalholm/brotli"
	"github.com/klauspost/compress/zstd"

	"terax_server/config"
	"terax_server/pkg/logger"
)

type logTestBody struct {
	io.Reader
	closed int
	reads  int
}

func (body *logTestBody) Read(data []byte) (int, error) {
	body.reads++
	return body.Reader.Read(data)
}

func (body *logTestBody) Close() error { body.closed++; return nil }

type logTestTransport struct {
	body     *logTestBody
	encoding string
	closed   int
}

func (transport *logTestTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}, "Content-Encoding": {transport.encoding}}, Body: transport.body, ContentLength: -1}, nil
}
func (transport *logTestTransport) CloseIdleConnections() { transport.closed++ }

func TestLoggingReadsDecodedBodyAndPreservesClientResponse(t *testing.T) {
	plain := []byte(`{"answer":"你好模型","ok":true}`)
	for _, encoding := range []string{"gzip", "deflate", "br", "zstd"} {
		t.Run(encoding, func(t *testing.T) {
			var packed bytes.Buffer
			var encoder io.WriteCloser
			switch encoding {
			case "gzip":
				encoder = gzip.NewWriter(&packed)
			case "deflate":
				encoder = zlib.NewWriter(&packed)
			case "br":
				encoder = brotli.NewWriter(&packed)
			case "zstd":
				var err error
				encoder, err = zstd.NewWriter(&packed)
				if err != nil {
					t.Fatal(err)
				}
			}
			if _, err := encoder.Write(plain); err != nil {
				t.Fatal(err)
			}
			if err := encoder.Close(); err != nil {
				t.Fatal(err)
			}
			original := &logTestBody{Reader: bytes.NewReader(packed.Bytes())}
			base := &logTestTransport{body: original, encoding: encoding}
			logged := logger.NewLoggingTransport(base, "UpstreamTest")
			transport := NewDecompressRoundTripper(logged)
			if logged.Inner != base {
				t.Fatal("shared logging transport was mutated")
			}
			file, err := os.Create(filepath.Join(t.TempDir(), "http.log"))
			if err != nil {
				t.Fatal(err)
			}
			previous, previousStyle := os.Stderr, config.C.Log.HttpLogStyle
			os.Stderr, config.C.Log.HttpLogStyle = file, "bordered"
			defer func() { os.Stderr = previous; config.C.Log.HttpLogStyle = previousStyle; file.Close() }()
			request, _ := http.NewRequest(http.MethodGet, "http://127.0.0.1/test", nil)
			response, err := transport.RoundTrip(request)
			if err != nil {
				t.Fatal(err)
			}
			got, err := io.ReadAll(response.Body)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, plain) {
				t.Fatalf("client body changed: %q", got)
			}
			if err := response.Body.Close(); err != nil {
				t.Fatal(err)
			}
			if original.closed != 1 {
				t.Fatalf("original body closed %d times", original.closed)
			}
			transport.(interface{ CloseIdleConnections() }).CloseIdleConnections()
			if base.closed != 1 {
				t.Fatal("connection cleanup was not forwarded")
			}
			if response.Header.Get("Content-Encoding") != "" || !response.Uncompressed {
				t.Fatal("decoded response metadata differs")
			}
			output, err := os.ReadFile(file.Name())
			if err != nil {
				t.Fatal(err)
			}
			if !utf8.Valid(output) || !strings.Contains(string(output), "你好模型") || strings.Contains(string(output), "<binary") {
				t.Fatalf("decoded response was not readable in logs: %q", output)
			}
		})
	}
}

func TestLoggingPreservesDecodeError(t *testing.T) {
	base := &logTestTransport{body: &logTestBody{Reader: strings.NewReader("not gzip")}, encoding: "gzip"}
	transport := NewDecompressRoundTripper(logger.NewLoggingTransport(base, "BrokenResponse"))
	old := config.C.Log.HttpLogStyle
	config.C.Log.HttpLogStyle = "httpie"
	defer func() { config.C.Log.HttpLogStyle = old }()
	request, _ := http.NewRequest(http.MethodGet, "http://127.0.0.1/test", nil)
	response, err := transport.RoundTrip(request)
	if err != nil {
		t.Fatal(err)
	}
	_, err = io.ReadAll(response.Body)
	if err == nil || errors.Is(err, io.EOF) {
		t.Fatalf("decode error disappeared: %v", err)
	}
	response.Body.Close()
	if base.body.closed != 1 {
		t.Fatal("failed decoder did not close the original response")
	}
}

func TestCompactLoggingDoesNotReadCompressedBody(t *testing.T) {
	for _, throughContext := range []bool{false, true} {
		base := &logTestTransport{body: &logTestBody{Reader: strings.NewReader("unread gzip")}, encoding: "gzip"}
		logged := logger.NewLoggingTransport(base, "Download")
		logged.Compact = !throughContext
		transport := NewDecompressRoundTripper(logged)
		request, _ := http.NewRequest(http.MethodGet, "http://127.0.0.1/download", nil)
		if throughContext {
			request = request.WithContext(logger.WithCompactHTTPLog(request.Context()))
		}
		response, err := transport.RoundTrip(request)
		if err != nil {
			t.Fatal(err)
		}
		if base.body.reads != 0 {
			t.Fatal("compact log consumed the lazy compressed response")
		}
		response.Body.Close()
		if base.body.closed != 1 {
			t.Fatal("compact log lost the original closer")
		}
	}
}
