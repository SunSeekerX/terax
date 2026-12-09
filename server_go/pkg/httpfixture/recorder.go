// Package httpfixture supplies explicit HTTP capabilities for in-memory tests.
package httpfixture

import (
	"net/http/httptest"
	"time"
)

// DeadlineRecorder records deadline requests without simulating socket timing.
// Use it only with finite in-memory request bodies; deadline behavior needs a real HTTP server.
type DeadlineRecorder struct {
	*httptest.ResponseRecorder
	ReadDeadline time.Time
}

func WithReadDeadline(recorder *httptest.ResponseRecorder) *DeadlineRecorder {
	return &DeadlineRecorder{ResponseRecorder: recorder}
}

func (r *DeadlineRecorder) SetReadDeadline(deadline time.Time) error {
	r.ReadDeadline = deadline
	return nil
}
