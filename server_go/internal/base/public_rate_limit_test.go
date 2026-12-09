package base

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"terax_server/config"
	"terax_server/pkg/httpfixture"
)

func TestPublicRateLimitEnforcesAndIsolatesByIP(t *testing.T) {
	gin.SetMode(gin.TestMode)
	prevEnv := config.C.App.Env
	config.C.App.Env = "production"
	t.Cleanup(func() { config.C.App.Env = prevEnv })

	r := gin.New()
	r.GET("/ping", PublicRateLimit("test_ping", 2, 60), func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})

	doReq := func(ip string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/ping", nil)
		req.RemoteAddr = ip + ":12345"
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}

	if w := doReq("10.0.0.1"); w.Code != http.StatusOK || w.Header().Get("X-RateLimit-Remaining") != "1" {
		t.Fatalf("req 1 expected 200 remaining=1, got code=%d rem=%q", w.Code, w.Header().Get("X-RateLimit-Remaining"))
	}
	if w := doReq("10.0.0.1"); w.Code != http.StatusOK || w.Header().Get("X-RateLimit-Remaining") != "0" {
		t.Fatalf("req 2 expected 200 remaining=0, got code=%d rem=%q", w.Code, w.Header().Get("X-RateLimit-Remaining"))
	}
	if w := doReq("10.0.0.1"); w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") == "" {
		t.Fatalf("req 3 expected 429 with Retry-After, got code=%d retry=%q", w.Code, w.Header().Get("Retry-After"))
	}
	// Distinct IP has an independent bucket
	if w := doReq("10.0.0.2"); w.Code != http.StatusOK {
		t.Fatalf("other IP should not be rate limited, got %d", w.Code)
	}
}

func TestPublicRateLimitStrictEnforcesInDevAndResetsAfterWindow(t *testing.T) {
	gin.SetMode(gin.TestMode)
	prevEnv := config.C.App.Env
	config.C.App.Env = "development"
	t.Cleanup(func() { config.C.App.Env = prevEnv })

	limiter := newIPRateLimiter("test_strict", 1, 60, false)
	t0 := time.Date(2026, 12, 8, 5, 0, 0, 0, time.UTC)
	ok, _, _ := limiter.allowMemory("192.168.1.10", t0)
	if !ok {
		t.Fatalf("first request must be allowed")
	}
	ok, _, retry := limiter.allowMemory("192.168.1.10", t0.Add(10*time.Second))
	if ok || retry <= 0 {
		t.Fatalf("second request in window must be blocked with retryAfter>0, got ok=%v retry=%d", ok, retry)
	}
	ok, _, _ = limiter.allowMemory("192.168.1.10", t0.Add(61*time.Second))
	if !ok {
		t.Fatalf("request after window expiry must be allowed again")
	}

	r := gin.New()
	r.POST("/write", PublicRateLimitStrict("test_dev_strict", 1, 60), func(c *gin.Context) {
		c.Status(http.StatusOK)
	})
	req1 := httptest.NewRequest(http.MethodPost, "/write", nil)
	req1.RemoteAddr = "127.0.0.9:1111"
	w1 := httptest.NewRecorder()
	r.ServeHTTP(w1, req1)
	if w1.Code != http.StatusOK {
		t.Fatalf("first strict dev req expected 200, got %d", w1.Code)
	}
	req2 := httptest.NewRequest(http.MethodPost, "/write", nil)
	req2.RemoteAddr = "127.0.0.9:1111"
	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, req2)
	if w2.Code != http.StatusTooManyRequests {
		t.Fatalf("second strict dev req expected 429 even in development, got %d", w2.Code)
	}
}

func TestPublicRateLimitMemoryCapPreservesBlockedIPs(t *testing.T) {
	limiter := newIPRateLimiter("test_cap", 2, 60, false)
	limiter.maxMemEntries = 5
	t0 := time.Date(2026, 12, 8, 6, 0, 0, 0, time.UTC)

	// IP A 触发限流（count=3 > limit=2）
	for i := 0; i < 2; i++ {
		if ok, _, _ := limiter.allowMemory("10.0.0.1", t0); !ok {
			t.Fatalf("req %d for 10.0.0.1 should pass", i+1)
		}
	}
	if ok, _, _ := limiter.allowMemory("10.0.0.1", t0.Add(time.Second)); ok {
		t.Fatalf("3rd req for 10.0.0.1 must be blocked")
	}

	// 仅剩四个名额；满容后拒绝新 IP，不回收任何未过期计数。
	for i := 0; i < 10; i++ {
		ip := fmt.Sprintf("10.1.0.%d", i+1)
		if ok, _, _ := limiter.allowMemory(ip, t0.Add(2*time.Second)); ok != (i < 4) {
			t.Fatalf("IP %s allowed=%v, want %v", ip, ok, i < 4)
		}
	}
	if ok, _, _ := limiter.allowMemory("10.0.0.1", t0.Add(3*time.Second)); ok {
		t.Fatalf("blocked IP 10.0.0.1 must remain blocked after memory cap eviction")
	}

	// 极端情况：当全部容量均被已耗尽额度的 IP 占满时，新 IP fail-closed 且旧封禁仍有效
	limiter2 := newIPRateLimiter("test_cap_all_blocked", 1, 60, false)
	limiter2.maxMemEntries = 3
	for i := 1; i <= 3; i++ {
		ip := fmt.Sprintf("10.2.0.%d", i)
		if ok, _, _ := limiter2.allowMemory(ip, t0); !ok {
			t.Fatalf("first req for %s expected ok", ip)
		}
	}
	if ok, _, _ := limiter2.allowMemory("10.2.0.99", t0.Add(time.Second)); ok {
		t.Fatalf("new IP must fail-closed when all slots are exhausted")
	}
	if ok, _, _ := limiter2.allowMemory("10.2.0.1", t0.Add(2*time.Second)); ok {
		t.Fatalf("existing exhausted IP 10.2.0.1 must remain blocked")
	}
}

func TestPublicRateLimitMemoryCapKeepsPartialCountsAndExpires(t *testing.T) {
	limiter := newIPRateLimiter("rotating_ips", 2, 60, false)
	limiter.maxMemEntries = 1
	now := time.Date(2026, 12, 8, 6, 0, 0, 0, time.UTC)
	for round := 0; round < 5; round++ {
		allowed, count, _ := limiter.allowMemory("A", now)
		if allowed != (round < 2) || count != min(round+1, 2) {
			t.Fatalf("round %d A: allowed=%v count=%d", round, allowed, count)
		}
		if allowed, _, _ := limiter.allowMemory("B", now); allowed {
			t.Fatalf("round %d B evicted A's unexpired counter", round)
		}
	}
	if allowed, count, _ := limiter.allowMemory("B", now.Add(time.Minute)); !allowed || count != 1 {
		t.Fatalf("expired slot was not reusable: allowed=%v count=%d", allowed, count)
	}
}

func TestPublicRateLimitMemoryCounterSaturates(t *testing.T) {
	maxInt := int(^uint(0) >> 1)
	limiter := newIPRateLimiter("counter_saturation", maxInt, 60, false)
	now := time.Date(2026, 12, 8, 6, 0, 0, 0, time.UTC)
	limiter.windows["A"] = &ipRateWindow{count: maxInt - 1, resetAt: now.Add(time.Minute)}
	if allowed, count, _ := limiter.allowMemory("A", now); !allowed || count != maxInt {
		t.Fatalf("last permitted request: allowed=%v count=%d", allowed, count)
	}
	for i := 0; i < 3; i++ {
		if allowed, count, _ := limiter.allowMemory("A", now); allowed || count != maxInt {
			t.Fatalf("exhausted counter overflowed: allowed=%v count=%d", allowed, count)
		}
	}
}

func TestPublicBodyLimitRejectsLargeContentLengthAndChunkedStreams(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.POST("/submit", PublicBodyLimit(DefaultPublicMaxBodyBytes), func(c *gin.Context) {
		var req map[string]any
		if !BindPublicJSON(c, &req) {
			return
		}
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})

	// 1. 携带 8 MiB 无用字段（已知 Content-Length）直接返回 HTTP 413
	bigBody := []byte(`{"junk":"` + strings.Repeat("A", 8<<20) + `"}`)
	req1 := httptest.NewRequest(http.MethodPost, "/submit", bytes.NewReader(bigBody))
	req1.Header.Set("Content-Type", "application/json")
	w1 := httptest.NewRecorder()
	r.ServeHTTP(httpfixture.WithReadDeadline(w1), req1)
	if w1.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("8 MiB known-length body expected 413, got %d (%s)", w1.Code, w1.Body.String())
	}

	// 2. 流式未知长度（ContentLength=-1）超过 64 KiB 由 MaxBytesReader 拦截并返回 HTTP 413
	streamBody := []byte(`{"junk":"` + strings.Repeat("B", 128<<10) + `"}`)
	req2 := httptest.NewRequest(http.MethodPost, "/submit", io.NopCloser(bytes.NewReader(streamBody)))
	req2.ContentLength = -1
	req2.Header.Set("Content-Type", "application/json")
	w2 := httptest.NewRecorder()
	r.ServeHTTP(httpfixture.WithReadDeadline(w2), req2)
	if w2.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("chunked >64KiB body expected 413, got %d (%s)", w2.Code, w2.Body.String())
	}

	// 3. 正常小请求体放行 200
	req3 := httptest.NewRequest(http.MethodPost, "/submit", strings.NewReader(`{"ok":true}`))
	req3.Header.Set("Content-Type", "application/json")
	w3 := httptest.NewRecorder()
	r.ServeHTTP(httpfixture.WithReadDeadline(w3), req3)
	if w3.Code != http.StatusOK {
		t.Fatalf("small body expected 200, got %d (%s)", w3.Code, w3.Body.String())
	}
}
