package base

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func dashboardTestFrame(t *testing.T, frames <-chan dashboardFrame) dashboardFrame {
	t.Helper()
	select {
	case frame, ok := <-frames:
		if !ok {
			t.Fatal("dashboard stream closed before its snapshot")
		}
		return frame
	case <-time.After(time.Second):
		t.Fatal("dashboard stream did not publish")
		return dashboardFrame{}
	}
}

func TestDashboardFeedSharesSamplingAndResyncsSlowClients(t *testing.T) {
	var calls atomic.Int32
	feed := newDashboardFeed(func(context.Context) map[string]interface{} {
		calls.Add(1)
		return map[string]interface{}{"server": "same-host", "process": 1}
	})
	first, closeFirst := feed.subscribe()
	second, closeSecond := feed.subscribe()
	defer closeFirst()
	defer closeSecond()
	if dashboardTestFrame(t, first).event != "snapshot" || dashboardTestFrame(t, second).event != "snapshot" || calls.Load() != 1 {
		t.Fatal("two clients must share the first sample")
	}
	feed.mu.Lock()
	ctx := feed.ctx
	feed.mu.Unlock()
	if err := feed.publish(ctx, map[string]interface{}{"server": "same-host", "process": 1}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-first:
		t.Fatal("unchanged samples must not produce a data event")
	default:
	}
	if err := feed.publish(ctx, map[string]interface{}{"server": "same-host", "process": 2}); err != nil {
		t.Fatal(err)
	}
	patch := dashboardTestFrame(t, first)
	var values map[string]interface{}
	if err := json.Unmarshal(patch.data, &values); err != nil || patch.event != "patch" || len(values) != 1 || values["process"] != float64(2) {
		t.Fatalf("only changed sections belong in the patch: %s %v", patch.data, err)
	}
	if err := feed.publish(ctx, map[string]interface{}{"server": "new-host", "process": 2}); err != nil {
		t.Fatal(err)
	}
	snapshot := dashboardTestFrame(t, second)
	if err := json.Unmarshal(snapshot.data, &values); err != nil || snapshot.event != "snapshot" || values["process"] != float64(2) || values["server"] != "new-host" {
		t.Fatalf("a slow client must receive a complete replacement, preserving skipped changes: %s %v", snapshot.data, err)
	}
	closeFirst()
	closeSecond()
	if ctx.Err() == nil {
		t.Fatal("the last disconnect must stop shared sampling")
	}
}

func TestDashboardStreamEndsWhenAdminSessionExpires(t *testing.T) {
	feed := newDashboardFeed(func(context.Context) map[string]interface{} { return map[string]interface{}{"server": "fixture"} })
	handler := &MonitorHandler{dashboardFeed: feed}
	response := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(response)
	ctx.Request = httptest.NewRequest("GET", "/monitor/dashboard/stream", nil)
	ctx.Set(CtxUserID, 1)
	ctx.Set(CtxTokenExpiresAt, time.Now().Add(100*time.Millisecond))
	done := make(chan struct{})
	go func() { handler.DashboardStream(ctx); close(done) }()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("expired admin sessions must close the dashboard stream")
	}
	if response.Header().Get("Content-Type") != "text/event-stream" || response.Header().Get("X-Accel-Buffering") != "no" || !strings.Contains(response.Body.String(), "event: snapshot") {
		t.Fatalf("invalid dashboard stream response: %s %s", response.Header(), response.Body.String())
	}
}
