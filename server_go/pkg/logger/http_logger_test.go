package logger

import (
	"io"
	"net/http"
	"os"
	"runtime"
	"strings"
	"testing"
	"unicode/utf8"

	"terax_server/config"
)

func TestWindowsHTTPLogReturnsToFirstColumn(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows console line endings")
	}
	previousStyle := config.C.Log.HttpLogStyle
	previousStderr := os.Stderr
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		config.C.Log.HttpLogStyle = previousStyle
		os.Stderr = previousStderr
		read.Close()
		write.Close()
	})
	config.C.Log.HttpLogStyle = "bordered"
	os.Stderr = write
	LogHttpExchange(HttpLogRequest{Method: "GET", URL: "https://example.test/usage"},
		HttpLogResponse{Status: 200, Body: []byte(`{"usage":{"credits":4.82}}`)}, "Test")
	write.Close()
	output, err := io.ReadAll(read)
	if err != nil {
		t.Fatal(err)
	}
	for i, value := range output {
		if value == '\n' && (i == 0 || output[i-1] != '\r') {
			t.Fatalf("line feed without carriage return at %d: %q", i, output)
		}
	}
	if !strings.Contains(string(output), "4.82") || strings.Contains(string(output), "\r\r\n") {
		t.Fatalf("body or line endings changed: %q", output)
	}
}

func TestHTTPLogFormatsDoNotPrintBinaryBody(t *testing.T) {
	for _, test := range []struct {
		name string
		body []byte
		head http.Header
		want string
	}{
		{"invalid UTF8", []byte{0xff, 0xfe, 0x01}, nil, "<binary body 3 bytes>"},
		{"terminal control", []byte("hello\x1b[2J"), nil, "<binary body"},
		{"declared binary", []byte("binary payload"), http.Header{"Content-Type": {"application/octet-stream"}}, "<binary application/octet-stream"},
		{"existing binary size marker", []byte("<binary image/png 12345 bytes>"), http.Header{"Content-Type": {"image/png"}}, "<binary image/png 12345 bytes>"},
		{"encoded payload", []byte("still encoded"), http.Header{"Content-Encoding": {"br"}}, "content-encoding=br"},
		{"Chinese JSON", []byte(`{"answer":"你好模型"}`), http.Header{"Content-Type": {"application/json"}}, `"你好模型"`},
		{"Chinese SSE", []byte("data: 你好模型\n\n"), http.Header{"Content-Type": {"text/event-stream"}}, "data: 你好模型"},
	} {
		t.Run(test.name, func(t *testing.T) {
			response := HttpLogResponse{Status: 200, Headers: test.head, Body: test.body}
			for _, output := range []string{
				formatHttpie("Test", HttpLogRequest{URL: "http://127.0.0.1/test"}, response),
				formatBordered("Test", HttpLogRequest{URL: "http://127.0.0.1/test"}, response),
				formatBrief("Test", HttpLogRequest{URL: "http://127.0.0.1/test"}, response),
			} {
				if !utf8.ValidString(output) || !strings.Contains(output, test.want) || strings.Contains(output, "\x1b[2J") {
					t.Fatalf("unreadable HTTP log: %q", output)
				}
			}
		})
	}
}

func TestLogModeAndStyleResolution(t *testing.T) {
	prevEnv, prevMode, prevStyle := config.C.App.Env, config.C.Log.Mode, config.C.Log.HttpLogStyle
	t.Cleanup(func() {
		config.C.App.Env, config.C.Log.Mode, config.C.Log.HttpLogStyle = prevEnv, prevMode, prevStyle
	})

	cases := []struct {
		name        string
		env         string
		mode        string
		style       string
		wantCompact bool
		wantStyle   string
	}{
		{"dev compact overrides bordered", "development", "compact", "bordered", true, "compact"},
		{"dev compact overrides httpie", "development", "compact", "httpie", true, "compact"},
		{"dev compact respects off", "development", "compact", "off", true, "off"},
		{"prod compact empty stays off", "production", "compact", "", true, "off"},
		{"dev verbose uses bordered", "development", "verbose", "bordered", false, "bordered"},
		{"dev verbose uses httpie", "development", "verbose", "httpie", false, "httpie"},
		{"legacy empty mode with compact style", "development", "", "compact", true, "compact"},
		{"legacy empty mode dev default", "development", "", "", false, "httpie"},
		{"legacy empty mode prod default", "production", "", "", false, "off"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			config.C.App.Env = tc.env
			config.C.Log.Mode = tc.mode
			config.C.Log.HttpLogStyle = tc.style
			if got := IsCompactMode(); got != tc.wantCompact {
				t.Fatalf("IsCompactMode() = %v, want %v", got, tc.wantCompact)
			}
			if got := ActiveHttpLogStyle(); got != tc.wantStyle {
				t.Fatalf("ActiveHttpLogStyle() = %q, want %q", got, tc.wantStyle)
			}
		})
	}
}

func TestFormatBriefStrictlyAtMostThreeLines(t *testing.T) {
	prevDev := isDev
	isDev = false
	t.Cleanup(func() { isDev = prevDev })

	big := strings.Repeat("硬件规格", 150)
	out := formatBrief("HardwareSync",
		HttpLogRequest{Method: "POST", URL: "https://api.example.com/v1/items", Headers: http.Header{"Authorization": {"Bearer secret"}}, Body: []byte(`{"model":"rtx5090","messages":[{"role":"user","content":"` + big + `"}]}`)},
		HttpLogResponse{Status: 200, Headers: http.Header{"X-Req": {"1"}}, Body: []byte("line1\n" + big + "\nline3"), DurationMs: 45},
	)
	lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
	if len(lines) != 3 {
		t.Fatalf("expected strictly 3 lines, got %d:\n%s", len(lines), out)
	}
	if strings.Contains(out, "Authorization") || !strings.Contains(lines[1], `"_summary":true`) || !utf8.ValidString(out) {
		t.Fatalf("unexpected brief output:\n%s", out)
	}

	// 120 列终端显示行数验证 + 中文按字节切半不误判二进制
	longURL := "https://api.example.com/v1/items/" + strings.Repeat("segment/", 15) + "?token=abcdef123456"
	fullCN := []byte(`{"data":"` + strings.Repeat("硬件规格测试", 500) + `"}`)
	cut := 4096
	for cut > 10 && utf8.Valid(fullCN[:cut]) {
		cut--
	}
	outLong := formatBrief("HardwareSync",
		HttpLogRequest{Method: "POST", URL: longURL, Body: []byte(`{"messages":[{"role":"user","content":"` + big + `"}]}`)},
		HttpLogResponse{Status: 200, Body: fullCN[:cut], DurationMs: 45},
	)
	if strings.Contains(outLong, "<binary body") || !strings.Contains(outLong, "硬件规格测试") {
		t.Fatalf("mid-rune truncated Chinese response misclassified or lost: %q", outLong)
	}
	for i, l := range strings.Split(strings.TrimSuffix(outLong, "\n"), "\n") {
		if w := DisplayWidth(l); w > BriefTerminalCols {
			t.Fatalf("line %d exceeded %d display cols (got %d): %q", i+1, BriefTerminalCols, w, l)
		}
	}
}
