package http_compress

import (
	"context"
	"io"
	"sync"
)

// ResponseObserver records read boundaries without consuming or buffering data.
type ResponseObserver interface {
	ResponseHeaders(int)
	BodyEncoding(string, bool)
	BodyStage(string)
}

type responseObserverKey struct{}

func WithResponseObserver(ctx context.Context, observer ResponseObserver) context.Context {
	return context.WithValue(ctx, responseObserverKey{}, observer)
}

func ResponseObserverFrom(ctx context.Context) ResponseObserver {
	observer, _ := ctx.Value(responseObserverKey{}).(ResponseObserver)
	return observer
}

type observedResponseBody struct {
	io.ReadCloser
	observer ResponseObserver
	stage    string
	once     sync.Once
}

func (b *observedResponseBody) Read(data []byte) (int, error) {
	n, err := b.ReadCloser.Read(data)
	if n > 0 {
		b.once.Do(func() { b.observer.BodyStage(b.stage) })
	}
	return n, err
}

func observeResponseBody(body io.ReadCloser, observer ResponseObserver, stage string) io.ReadCloser {
	if body == nil || observer == nil {
		return body
	}
	return &observedResponseBody{ReadCloser: body, observer: observer, stage: stage}
}
