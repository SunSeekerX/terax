package base

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/gin-gonic/gin"

	"terax_server/config"
	"terax_server/pkg/logger"
)

func enableRequestBodyDebugLogging(t *testing.T) {
	t.Helper()
	previousConfig, previousLog := config.C, logInterceptorLog
	t.Setenv("DEV_LOG", "0")
	t.Setenv("LOG_MODE", "compact")
	logger.Init("debug", "development")
	logInterceptorLog = logger.Named("LogInterceptor")
	t.Cleanup(func() {
		config.C = previousConfig
		logger.Init(previousConfig.Log.Level, previousConfig.App.Env)
		logInterceptorLog = previousLog
	})
}

type logBodyProbe struct {
	io.Reader
	reads    int
	closes   int
	closeErr error
}

func (p *logBodyProbe) Read(body []byte) (int, error) {
	p.reads++
	return p.Reader.Read(body)
}

func (p *logBodyProbe) Close() error {
	p.closes++
	return p.closeErr
}

func TestLogInterceptorDoesNotReadAheadAndPreservesClose(t *testing.T) {
	gin.SetMode(gin.TestMode)
	enableRequestBodyDebugLogging(t)
	closeErr := errors.New("original close result")
	body := &logBodyProbe{Reader: strings.NewReader(`{"title":"blocked"}`), closeErr: closeErr}
	router := gin.New()
	router.Use(LogInterceptor())
	router.POST("/submit", func(c *gin.Context) { c.Status(http.StatusForbidden) })
	req := httptest.NewRequest(http.MethodPost, "/submit", body)
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(httptest.NewRecorder(), req)
	if body.reads != 0 || body.closes != 0 {
		t.Fatalf("logging consumed rejected body: reads=%d closes=%d", body.reads, body.closes)
	}
	if err := req.Body.Close(); !errors.Is(err, closeErr) || body.closes != 1 {
		t.Fatalf("original Close lost: error=%v closes=%d", err, body.closes)
	}
}

func TestRequestBodyCaptureBoundsLogWithoutTruncatingInput(t *testing.T) {
	input := strings.Repeat("界", reqBodyLogLimit)
	body := &logBodyProbe{Reader: strings.NewReader(input)}
	capture := &requestBodyCapture{ReadCloser: body}
	got, err := io.ReadAll(capture)
	if err != nil || string(got) != input {
		t.Fatalf("request changed: bytes=%d error=%v", len(got), err)
	}
	if len(capture.prefix) != reqBodyLogLimit+1 || len(capture.logText()) > reqBodyLogLimit || !utf8.ValidString(capture.logText()) {
		t.Fatalf("unbounded or invalid log prefix: bytes=%d log=%d", len(capture.prefix), len(capture.logText()))
	}
	if err := capture.Close(); err != nil || body.closes != 1 {
		t.Fatalf("Close not forwarded: error=%v closes=%d", err, body.closes)
	}
}
