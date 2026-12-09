package base

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"terax_server/pkg/httpfixture"
)

type publicBodyTestRequest struct {
	Title string `json:"title" binding:"required,max=3"`
}

func TestPublicJSONRejectsTrailingDataBeforeBusinessProcessing(t *testing.T) {
	gin.SetMode(gin.TestMode)
	valid := `{"title":"显卡王"}`
	for _, tc := range []struct {
		name    string
		body    string
		chunked bool
		want    int
	}{
		{name: "normal_unicode", body: valid, want: http.StatusOK},
		{name: "normal_chunked", body: valid, chunked: true, want: http.StatusOK},
		{name: "exact_size_limit", body: valid + strings.Repeat(" ", int(DefaultPublicMaxBodyBytes)-len(valid)), chunked: true, want: http.StatusOK},
		{name: "missing_required", body: `{}`, want: http.StatusBadRequest},
		{name: "unicode_field_limit", body: `{"title":"四个汉字"}`, want: http.StatusBadRequest},
		{name: "second_json", body: valid + `{}`, chunked: true, want: http.StatusBadRequest},
		{name: "trailing_garbage", body: valid + `garbage`, chunked: true, want: http.StatusBadRequest},
		{name: "oversized_whitespace", body: valid + strings.Repeat(" ", 128<<10), chunked: true, want: http.StatusRequestEntityTooLarge},
		{name: "oversized_garbage", body: valid + strings.Repeat("!", 128<<10), chunked: true, want: http.StatusRequestEntityTooLarge},
	} {
		t.Run(tc.name, func(t *testing.T) {
			processed := 0
			router := gin.New()
			router.POST("/submit", PublicBodyLimit(DefaultPublicMaxBodyBytes), func(c *gin.Context) {
				var request publicBodyTestRequest
				if !BindPublicJSON(c, &request) {
					return
				}
				processed++
				c.Status(http.StatusOK)
			})
			req := httptest.NewRequest(http.MethodPost, "/submit", strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			if tc.chunked {
				req.ContentLength = -1
				req.TransferEncoding = []string{"chunked"}
			}
			response := httptest.NewRecorder()
			router.ServeHTTP(httpfixture.WithReadDeadline(response), req)
			if response.Code != tc.want {
				t.Fatalf("status=%d body=%s, want %d", response.Code, response.Body.String(), tc.want)
			}
			if processed != 0 && tc.want != http.StatusOK {
				t.Fatal("invalid or oversized body reached business processing")
			}
			if tc.want == http.StatusOK && processed != 1 {
				t.Fatalf("valid body processed %d times", processed)
			}
		})
	}
}

func TestPublicBodyDeadlineCoversSlowSocketsAndDebugLogging(t *testing.T) {
	gin.SetMode(gin.TestMode)
	enableRequestBodyDebugLogging(t)
	const readTimeout = 150 * time.Millisecond
	for _, tc := range []struct {
		name    string
		framing string
		prefix  string
		want    int
	}{
		{name: "content_length", framing: "Content-Length: 64", prefix: `{"title":"`, want: http.StatusRequestTimeout},
		{name: "chunked_partial_json", framing: "Transfer-Encoding: chunked", prefix: chunkedPublicTestPrefix(`{"title":"`), want: http.StatusRequestTimeout},
		{name: "chunked_valid_json_without_eof", framing: "Transfer-Encoding: chunked", prefix: chunkedPublicTestPrefix(`{"title":"ok"}`), want: http.StatusRequestTimeout},
		{name: "oversized_length_without_body", framing: fmt.Sprintf("Content-Length: %d", DefaultPublicMaxBodyBytes+1), want: http.StatusRequestEntityTooLarge},
		{name: "oversized_chunk_without_eof", framing: "Transfer-Encoding: chunked", prefix: chunkedPublicTestPrefix(`{"title":"ok"}` + strings.Repeat(" ", int(DefaultPublicMaxBodyBytes))), want: http.StatusRequestEntityTooLarge},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var processed atomic.Int32
			router := gin.New()
			router.Use(func(c *gin.Context) {
				c.Writer = &apiFailureWriter{ResponseWriter: c.Writer}
				c.Next()
			})
			router.Use(LogInterceptor())
			router.POST("/submit", publicBodyLimit(DefaultPublicMaxBodyBytes, readTimeout), func(c *gin.Context) {
				var request publicBodyTestRequest
				if !BindPublicJSON(c, &request) {
					return
				}
				processed.Add(1)
				c.Status(http.StatusOK)
			})
			server := httptest.NewUnstartedServer(router)
			server.Config.ReadHeaderTimeout = time.Second
			server.Config.WriteTimeout = 2 * time.Second
			server.Start()
			defer server.Close()
			conn, err := net.DialTimeout("tcp", server.Listener.Addr().String(), time.Second)
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			if err := conn.SetDeadline(time.Now().Add(2 * time.Second)); err != nil {
				t.Fatal(err)
			}
			if _, err := fmt.Fprintf(conn, "POST /submit HTTP/1.1\r\nHost: localhost\r\nContent-Type: application/json\r\n%s\r\n\r\n%s", tc.framing, tc.prefix); err != nil {
				t.Fatal(err)
			}
			response, err := http.ReadResponse(bufio.NewReader(conn), nil)
			if err != nil {
				t.Fatalf("body deadline did not produce a response: %v", err)
			}
			defer response.Body.Close()
			if response.StatusCode != tc.want || processed.Load() != 0 {
				t.Fatalf("status=%d processed=%d, want %d before processing", response.StatusCode, processed.Load(), tc.want)
			}
		})
	}
}

func chunkedPublicTestPrefix(body string) string {
	return fmt.Sprintf("%x\r\n%s\r\n", len(body), body)
}

func TestPublicBodyDeadlineClearsBeforeBusinessAndKeepAlive(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const readTimeout = 150 * time.Millisecond
	router := gin.New()
	router.POST("/submit", publicBodyLimit(DefaultPublicMaxBodyBytes, readTimeout), func(c *gin.Context) {
		var request publicBodyTestRequest
		if !BindPublicJSON(c, &request) {
			return
		}
		time.Sleep(2 * readTimeout)
		c.JSON(http.StatusOK, request)
	})
	server := httptest.NewServer(router)
	defer server.Close()
	conn, err := net.DialTimeout("tcp", server.Listener.Addr().String(), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := conn.SetDeadline(time.Now().Add(3 * time.Second)); err != nil {
		t.Fatal(err)
	}
	reader := bufio.NewReader(conn)
	body := `{"title":"ok"}`
	for request := 0; request < 2; request++ {
		if _, err := fmt.Fprintf(conn, "POST /submit HTTP/1.1\r\nHost: localhost\r\nContent-Type: application/json\r\nContent-Length: %d\r\n\r\n%s", len(body), body); err != nil {
			t.Fatal(err)
		}
		response, err := http.ReadResponse(reader, nil)
		if err != nil {
			t.Fatalf("request %d: %v", request, err)
		}
		_, readErr := io.ReadAll(response.Body)
		_ = response.Body.Close()
		if readErr != nil || response.StatusCode != http.StatusOK || response.Close {
			t.Fatalf("request %d: status=%d close=%v error=%v", request, response.StatusCode, response.Close, readErr)
		}
	}
}

func TestPublicBodyRejectsMissingReadDeadlineBeforeRead(t *testing.T) {
	gin.SetMode(gin.TestMode)
	body := &logBodyProbe{Reader: strings.NewReader(`{"title":"ok"}`)}
	processed := false
	router := gin.New()
	router.POST("/submit", publicBodyLimit(DefaultPublicMaxBodyBytes, 50*time.Millisecond), func(c *gin.Context) {
		processed = true
		c.Status(http.StatusOK)
	})
	req := httptest.NewRequest(http.MethodPost, "/submit", body)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, req)
	if response.Code != http.StatusServiceUnavailable || response.Header().Get("Connection") != "close" {
		t.Fatalf("status=%d connection=%q, want 503 and close", response.Code, response.Header().Get("Connection"))
	}
	if processed || body.reads != 0 || body.closes != 0 {
		t.Fatalf("unsupported controller accessed body: processed=%v reads=%d closes=%d", processed, body.reads, body.closes)
	}
}

type opaquePublicBodyWriter struct{ http.ResponseWriter }

type publicBodyReadCounter struct {
	io.ReadCloser
	reads *atomic.Int32
}

func (r *publicBodyReadCounter) Read(p []byte) (int, error) {
	r.reads.Add(1)
	return r.ReadCloser.Read(p)
}

func TestPublicBodyOpaqueWriterClosesRealHTTP1ConnectionWithoutReading(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		name    string
		framing string
		prefix  string
	}{
		{name: "content_length", framing: "Content-Length: 64", prefix: "{"},
		{name: "chunked", framing: "Transfer-Encoding: chunked", prefix: chunkedPublicTestPrefix("{")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var reads, processed atomic.Int32
			closed := make(chan struct{}, 1)
			router := gin.New()
			router.POST("/submit", publicBodyLimit(DefaultPublicMaxBodyBytes, 50*time.Millisecond), func(c *gin.Context) {
				processed.Add(1)
				c.Status(http.StatusOK)
			})
			server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				r.Body = &publicBodyReadCounter{ReadCloser: r.Body, reads: &reads}
				router.ServeHTTP(opaquePublicBodyWriter{ResponseWriter: w}, r)
			}))
			server.Config.ConnContext = RequestConnectionContext
			server.Config.ReadHeaderTimeout = time.Second
			server.Config.ConnState = func(_ net.Conn, state http.ConnState) {
				if state == http.StateClosed {
					select {
					case closed <- struct{}{}:
					default:
					}
				}
			}
			server.Start()
			defer server.Close()
			conn, err := net.DialTimeout("tcp", server.Listener.Addr().String(), time.Second)
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			if err := conn.SetDeadline(time.Now().Add(2 * time.Second)); err != nil {
				t.Fatal(err)
			}
			if _, err := fmt.Fprintf(conn, "POST /submit HTTP/1.1\r\nHost: localhost\r\nContent-Type: application/json\r\n%s\r\n\r\n%s", tc.framing, tc.prefix); err != nil {
				t.Fatal(err)
			}
			response, err := http.ReadResponse(bufio.NewReader(conn), nil)
			if err != nil {
				t.Fatalf("unsupported controller failed to reject promptly: %v", err)
			}
			_, readErr := io.ReadAll(response.Body)
			_ = response.Body.Close()
			if response.StatusCode != http.StatusServiceUnavailable || !response.Close || readErr != nil {
				t.Fatalf("status=%d close=%v error=%v", response.StatusCode, response.Close, readErr)
			}
			// 此时客户端没有 Close/CloseWrite；服务器必须自行完成收尾，不能等客户端补齐正文。
			select {
			case <-closed:
			case <-time.After(time.Second):
				t.Fatal("server did not close the opaque-writer connection")
			}
			if reads.Load() != 0 || processed.Load() != 0 {
				t.Fatalf("body read or business work started: reads=%d processed=%d", reads.Load(), processed.Load())
			}
		})
	}
}

type publicBodyConnectionProbe struct {
	net.Conn
	readDeadlines int
}

func (c *publicBodyConnectionProbe) SetReadDeadline(time.Time) error {
	c.readDeadlines++
	return nil
}

func TestPublicBodyMissingHTTP2ControllerDoesNotExpireSharedConnection(t *testing.T) {
	gin.SetMode(gin.TestMode)
	conn := &publicBodyConnectionProbe{}
	router := gin.New()
	router.POST("/submit", PublicBodyLimit(DefaultPublicMaxBodyBytes), func(c *gin.Context) { c.Status(http.StatusOK) })
	req := httptest.NewRequest(http.MethodPost, "/submit", strings.NewReader(`{"title":"ok"}`))
	req.Proto, req.ProtoMajor, req.ProtoMinor = "HTTP/2.0", 2, 0
	req = req.WithContext(RequestConnectionContext(req.Context(), conn))
	response := httptest.NewRecorder()
	router.ServeHTTP(response, req)
	if response.Code != http.StatusServiceUnavailable || conn.readDeadlines != 0 || response.Header().Get("Connection") != "" {
		t.Fatalf("HTTP/2 affected shared connection: status=%d deadlines=%d headers=%v", response.Code, conn.readDeadlines, response.Header())
	}
}
