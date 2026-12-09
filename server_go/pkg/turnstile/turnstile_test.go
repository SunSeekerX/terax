package turnstile

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

type memReplayStore struct {
	mu   sync.Mutex
	seen map[string]bool
}

func (m *memReplayStore) SetNX(_ context.Context, key string, _ interface{}, _ time.Duration) *redis.BoolCmd {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.seen == nil {
		m.seen = make(map[string]bool)
	}
	if m.seen[key] {
		return redis.NewBoolResult(false, nil)
	}
	m.seen[key] = true
	return redis.NewBoolResult(true, nil)
}

func TestVerifyChecksHostnameActionAndReplay(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(SiteVerifyResponse{
			Success:  true,
			Hostname: "terax.example.com",
			Action:   "admin_login",
		})
	}))
	defer srv.Close()

	store := &memReplayStore{}
	req := VerifyRequest{
		SecretKey:        "sec-key",
		Token:            "tok-1",
		RemoteIP:         "1.2.3.4",
		ExpectedAction:   "admin_login",
		AllowedHostnames: []string{"terax.example.com"},
		VerifyURL:        srv.URL,
	}

	if _, err := Verify(context.Background(), req, store, srv.Client()); err != nil {
		t.Fatalf("first verify should pass: %v", err)
	}
	if _, err := Verify(context.Background(), req, store, srv.Client()); !errors.Is(err, ErrTokenReplayed) {
		t.Fatalf("second verify should reject replay, got %v", err)
	}

	badHost := req
	badHost.Token = "tok-2"
	badHost.AllowedHostnames = []string{"other.example.com"}
	if _, err := Verify(context.Background(), badHost, store, srv.Client()); !errors.Is(err, ErrHostnameMismatch) {
		t.Fatalf("hostname mismatch should fail, got %v", err)
	}

	badAction := req
	badAction.Token = "tok-3"
	badAction.ExpectedAction = "other_action"
	if _, err := Verify(context.Background(), badAction, store, srv.Client()); !errors.Is(err, ErrActionMismatch) {
		t.Fatalf("action mismatch should fail, got %v", err)
	}
}
