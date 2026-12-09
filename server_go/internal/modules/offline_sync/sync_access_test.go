package offline_sync

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"

	"terax_server/config"
	rds "terax_server/pkg/redis"
)

type syncReplayHook struct {
	memRedisHook
	fail               bool
	writeBeforeFailure bool
}

func (h *syncReplayHook) ProcessHook(next redis.ProcessHook) redis.ProcessHook {
	return func(ctx context.Context, cmd redis.Cmder) error {
		if h.fail {
			if h.writeBeforeFailure {
				if err := h.memRedisHook.ProcessHook(next)(ctx, cmd); err != nil {
					return err
				}
			}
			err := errors.New("replay store unavailable")
			cmd.SetErr(err)
			return err
		}
		return h.memRedisHook.ProcessHook(next)(ctx, cmd)
	}
}

func TestSyncAccessFailsClosedAcrossRedisTransitions(t *testing.T) {
	gin.SetMode(gin.TestMode)
	oldClient, oldConfig := rds.Client, config.C.Snapshot
	t.Cleanup(func() { rds.Client, config.C.Snapshot = oldClient, oldConfig })
	config.C.Snapshot = config.SnapshotConfig{SigningSecret: "test-signing-secret"}

	for _, tc := range []struct {
		name                          string
		failFirst, writeBeforeFailure bool
		want                          []int
	}{
		{"healthy_then_unavailable", false, false, []int{200, 503, 403}},
		{"unavailable_then_recovered", true, false, []int{503, 200, 403}},
		{"uncertain_write_then_recovered", true, true, []int{503, 403, 403}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			hook := &syncReplayHook{memRedisHook: memRedisHook{data: map[string]string{}}, fail: tc.failFirst, writeBeforeFailure: tc.writeBeforeFailure}
			client := redis.NewClient(&redis.Options{Addr: "127.0.0.1:1", MaxRetries: -1})
			client.AddHook(hook)
			defer client.Close()
			rds.Client = client
			path, stamp, nonce := "/api/terax/sync/latest", strconv.FormatInt(time.Now().Unix(), 10), "single-request"
			sig := ComputeSyncSignatureWithNonce(config.C.Snapshot.SigningSecret, http.MethodGet, path, stamp, nonce)
			for i, want := range tc.want {
				if i == 1 {
					hook.fail = !tc.failFirst
				}
				if i == 2 {
					hook.fail = false
				}
				// A fresh module represents a restarted worker; only Redis may own consumption state.
				r := gin.New()
				r.GET(path, New().requireSyncAccess(), func(c *gin.Context) { c.Status(http.StatusOK) })
				req := httptest.NewRequest(http.MethodGet, path, nil)
				req.Header.Set(syncHeaderTimestamp, stamp)
				req.Header.Set(syncHeaderNonce, nonce)
				req.Header.Set(syncHeaderSignature, sig)
				w := httptest.NewRecorder()
				r.ServeHTTP(w, req)
				if w.Code != want {
					t.Fatalf("attempt %d got %d want %d: %s", i, w.Code, want, w.Body.String())
				}
				if want == http.StatusServiceUnavailable && w.Header().Get("Retry-After") == "" {
					t.Fatal("missing retry advice")
				}
			}
		})
	}
}

func TestSyncAccessWithoutRedisDistinguishesInvalidCredentials(t *testing.T) {
	oldClient, oldConfig := rds.Client, config.C.Snapshot
	t.Cleanup(func() { rds.Client, config.C.Snapshot = oldClient, oldConfig })
	rds.Client = nil
	config.C.Snapshot = config.SnapshotConfig{SigningSecret: "test-signing-secret"}
	for _, tc := range []struct {
		stamp, signature string
		want             int
	}{
		{strconv.FormatInt(time.Now().Unix(), 10), "valid", http.StatusServiceUnavailable},
		{strconv.FormatInt(time.Now().Unix(), 10), "invalid", http.StatusForbidden},
		{strconv.FormatInt(math.MinInt64, 10), "valid", http.StatusForbidden},
		{strconv.FormatInt(math.MaxInt64, 10), "valid", http.StatusForbidden},
	} {
		t.Run(fmt.Sprintf("%s_%s", tc.stamp, tc.signature), func(t *testing.T) {
			path := "/api/terax/sync/latest"
			r := gin.New()
			r.GET(path, New().requireSyncAccess(), func(c *gin.Context) { t.Fatal("request must not pass") })
			req := httptest.NewRequest(http.MethodGet, path, nil)
			req.Header.Set(syncHeaderTimestamp, tc.stamp)
			sig := tc.signature
			if sig == "valid" {
				sig = ComputeSyncSignature(config.C.Snapshot.SigningSecret, http.MethodGet, path, tc.stamp)
			}
			req.Header.Set(syncHeaderSignature, sig)
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			if w.Code != tc.want {
				t.Fatalf("got %d want %d", w.Code, tc.want)
			}
		})
	}
}
