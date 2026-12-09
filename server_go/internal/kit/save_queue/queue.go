package save_queue

import (
	"context"
	"sync"
	"time"
)

// Queue 提供泛型单协程串行防抖落盘队列，统一收口优雅退出时的 Flush 保证，禁止各模块重复手写。
type Queue[T any] struct {
	mu       sync.Mutex
	debounce time.Duration
	handler  func(context.Context, T) error
	pending  bool
	latest   T
	timer    *time.Timer
	done     chan struct{}
	closed   bool
}

func New[T any](debounce time.Duration, handler func(context.Context, T) error) *Queue[T] {
	if debounce <= 0 {
		debounce = 100 * time.Millisecond
	}
	return &Queue[T]{
		debounce: debounce,
		handler:  handler,
		done:     make(chan struct{}),
	}
}

func (q *Queue[T]) Enqueue(item T) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closed {
		return
	}
	q.latest = item
	q.pending = true
	if q.timer != nil {
		q.timer.Reset(q.debounce)
		return
	}
	q.timer = time.AfterFunc(q.debounce, func() {
		_ = q.Flush(context.Background())
	})
}

func (q *Queue[T]) Flush(ctx context.Context) error {
	q.mu.Lock()
	if !q.pending {
		q.mu.Unlock()
		return nil
	}
	item := q.latest
	q.pending = false
	if q.timer != nil {
		q.timer.Stop()
		q.timer = nil
	}
	handler := q.handler
	q.mu.Unlock()
	if handler == nil {
		return nil
	}
	return handler(ctx, item)
}

func (q *Queue[T]) Close(ctx context.Context) error {
	q.mu.Lock()
	q.closed = true
	if q.timer != nil {
		q.timer.Stop()
		q.timer = nil
	}
	q.mu.Unlock()
	return q.Flush(ctx)
}
