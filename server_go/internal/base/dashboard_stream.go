package base

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"terax_server/pkg/httpstream"
	"terax_server/pkg/logger"
	rds "terax_server/pkg/redis"
)

// WatchAdminSessionRevocation 在 SSE 等长连接期间监听当前管理员会话的强退/登出广播与令牌过期时间，收到撤销事件立即取消上下文。
func WatchAdminSessionRevocation(ctx context.Context, c *gin.Context, cancel context.CancelFunc) func() {
	var cleanups []func()
	if expiresAt := c.GetTime(CtxTokenExpiresAt); !expiresAt.IsZero() {
		timer := time.AfterFunc(max(0, time.Until(expiresAt)), cancel)
		cleanups = append(cleanups, func() { timer.Stop() })
	}
	uid := GetUserID(c)
	tokenHash := apiAccessTokenHash(c.GetString("token"))
	if uid > 0 && rds.Client != nil {
		sub := rds.Client.Subscribe(ctx, AdminSessionKickChannel)
		cleanups = append(cleanups, func() { _ = sub.Close() })
		go func() {
			ch := sub.Channel()
			for {
				select {
				case <-ctx.Done():
					return
				case msg, ok := <-ch:
					if !ok {
						return
					}
					var ev struct {
						UserID    int    `json:"userId"`
						TokenHash string `json:"tokenHash"`
					}
					if json.Unmarshal([]byte(msg.Payload), &ev) != nil {
						continue
					}
					if ev.UserID == uid && (ev.TokenHash == "" || ev.TokenHash == tokenHash) {
						cancel()
						return
					}
				}
			}
		}()
	}
	return func() {
		for _, fn := range cleanups {
			fn()
		}
	}
}

type dashboardFrame struct {
	event string
	data  []byte
}

// 每个进程共享一次采样;慢连接改发完整快照,不丢失被覆盖的增量。
type dashboardFeed struct {
	mu       sync.Mutex
	clients  map[chan dashboardFrame]struct{}
	sections map[string]json.RawMessage
	snapshot []byte
	ctx      context.Context
	cancel   context.CancelFunc
	sample   func(context.Context) map[string]interface{}
}

func newDashboardFeed(sample func(context.Context) map[string]interface{}) *dashboardFeed {
	return &dashboardFeed{clients: make(map[chan dashboardFrame]struct{}), sample: sample}
}

func (f *dashboardFeed) subscribe() (<-chan dashboardFrame, func()) {
	f.mu.Lock()
	frames := make(chan dashboardFrame, 1)
	f.clients[frames] = struct{}{}
	if f.snapshot != nil {
		frames <- dashboardFrame{event: "snapshot", data: f.snapshot}
	}
	if f.cancel == nil {
		f.ctx, f.cancel = context.WithCancel(context.Background())
		go f.run(f.ctx)
	}
	f.mu.Unlock()
	return frames, func() {
		f.mu.Lock()
		defer f.mu.Unlock()
		if _, exists := f.clients[frames]; !exists {
			return
		}
		delete(f.clients, frames)
		close(frames)
		if len(f.clients) == 0 {
			f.cancel()
			f.ctx, f.cancel, f.sections, f.snapshot = nil, nil, nil, nil
		}
	}
}

func (f *dashboardFeed) run(ctx context.Context) {
	for ctx.Err() == nil {
		if err := f.publish(ctx, f.sample(ctx)); err != nil {
			logger.L.Errorf("[dashboard.stream] encode snapshot: %v", err)
			f.stop(ctx)
			return
		}
		timer := time.NewTimer(3 * time.Second)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

func (f *dashboardFeed) publish(ctx context.Context, data map[string]interface{}) error {
	sections := make(map[string]json.RawMessage, len(data))
	for key, value := range data {
		raw, err := json.Marshal(value)
		if err != nil {
			return err
		}
		sections[key] = raw
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if ctx.Err() != nil || f.ctx != ctx {
		return nil
	}
	patch := make(map[string]json.RawMessage)
	for key, value := range sections {
		if !bytes.Equal(f.sections[key], value) {
			patch[key] = value
		}
	}
	if len(patch) == 0 {
		return nil
	}
	full, err := json.Marshal(sections)
	if err != nil {
		return err
	}
	frame := dashboardFrame{event: "snapshot", data: full}
	if f.sections != nil {
		frame.event = "patch"
		frame.data, err = json.Marshal(patch)
		if err != nil {
			return err
		}
	}
	f.sections, f.snapshot = sections, full
	for client := range f.clients {
		select {
		case client <- frame:
		default:
			select {
			case <-client:
			default:
			}
			client <- dashboardFrame{event: "snapshot", data: full}
		}
	}
	return nil
}

func (f *dashboardFeed) stop(expected context.Context) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if expected != nil && expected != f.ctx {
		return
	}
	if f.cancel != nil {
		f.cancel()
	}
	for client := range f.clients {
		close(client)
		delete(f.clients, client)
	}
	f.ctx, f.cancel, f.sections, f.snapshot = nil, nil, nil, nil
}

func (h *MonitorHandler) DashboardStream(c *gin.Context) {
	h.streamDashboard(c, false)
}

func (h *MonitorHandler) WorkerStream(c *gin.Context) {
	h.streamDashboard(c, true)
}

func workerDashboardFrame(frame dashboardFrame) (dashboardFrame, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(frame.data, &fields); err != nil {
		return dashboardFrame{}, err
	}
	cluster, exists := fields["cluster"]
	if !exists {
		frame.data = nil
		return frame, nil
	}
	value, err := json.Marshal(map[string]json.RawMessage{"cluster": cluster})
	frame.data = value
	return frame, err
}

func (h *MonitorHandler) streamDashboard(c *gin.Context, workerOnly bool) {
	ctx, cancel := context.WithCancel(c.Request.Context())
	defer cancel()
	stopWatch := WatchAdminSessionRevocation(ctx, c, cancel)
	defer stopWatch()
	frames, unsubscribe := h.dashboardFeed.subscribe()
	defer unsubscribe()
	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache, no-transform")
	c.Header("X-Accel-Buffering", "no")
	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case frame, ok := <-frames:
			if !ok {
				return
			}
			if workerOnly {
				var err error
				frame, err = workerDashboardFrame(frame)
				if err != nil {
					logger.L.Errorf("[worker.stream] encode frame: %v", err)
					return
				}
				if frame.data == nil {
					continue
				}
			}
			httpstream.ResetWriteDeadline(c.Writer)
			if _, err := fmt.Fprintf(c.Writer, "event: %s\ndata: %s\n\n", frame.event, frame.data); err != nil {
				return
			}
			c.Writer.Flush()
		case <-heartbeat.C:
			httpstream.ResetWriteDeadline(c.Writer)
			if _, err := fmt.Fprint(c.Writer, ": heartbeat\n\n"); err != nil {
				return
			}
			c.Writer.Flush()
		}
	}
}
