package turnstile

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

const DefaultVerifyURL = "https://challenges.cloudflare.com/turnstile/v0/siteverify"

var (
	ErrMissingToken     = errors.New("请完成人机验证")
	ErrVerifyFailed     = errors.New("人机验证失败，请重试")
	ErrHostnameMismatch = errors.New("人机验证域名不匹配")
	ErrActionMismatch   = errors.New("人机验证动作不匹配")
	ErrTokenReplayed    = errors.New("人机验证令牌已使用，请重新验证")
)

type VerifyRequest struct {
	SecretKey        string
	Token            string
	RemoteIP         string
	ExpectedAction   string
	AllowedHostnames []string
	ReplayTTL        time.Duration
	VerifyURL        string
}

type SiteVerifyResponse struct {
	Success     bool     `json:"success"`
	ChallengeTS string   `json:"challenge_ts"`
	Hostname    string   `json:"hostname"`
	Action      string   `json:"action"`
	CData       string   `json:"cdata"`
	ErrorCodes  []string `json:"error-codes"`
}

var defaultHTTPClient = &http.Client{Timeout: 10 * time.Second}

// ReplayStore 可选的 Redis 防重放存储接口（支持 *redis.Client 或单测桩）
type ReplayStore interface {
	SetNX(ctx context.Context, key string, value interface{}, expiration time.Duration) *redis.BoolCmd
}

func TokenReplayKey(token string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(token)))
	return "terax:sec:turnstile:used:" + hex.EncodeToString(sum[:])
}

// Verify 执行 Cloudflare Turnstile 校验：success + hostname 白名单 + action 绑定 + Redis 一次性防重放
func Verify(ctx context.Context, req VerifyRequest, replayStore ReplayStore, httpClient *http.Client) (*SiteVerifyResponse, error) {
	token := strings.TrimSpace(req.Token)
	if token == "" {
		return nil, ErrMissingToken
	}
	if strings.TrimSpace(req.SecretKey) == "" {
		return nil, ErrVerifyFailed
	}
	verifyURL := strings.TrimSpace(req.VerifyURL)
	if verifyURL == "" {
		verifyURL = DefaultVerifyURL
	}
	if httpClient == nil {
		httpClient = defaultHTTPClient
	}

	payload, err := json.Marshal(map[string]string{
		"secret":   strings.TrimSpace(req.SecretKey),
		"response": token,
		"remoteip": strings.TrimSpace(req.RemoteIP),
	})
	if err != nil {
		return nil, ErrVerifyFailed
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, verifyURL, bytes.NewReader(payload))
	if err != nil {
		return nil, ErrVerifyFailed
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrVerifyFailed, err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil {
		return nil, ErrVerifyFailed
	}
	var parsed SiteVerifyResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, ErrVerifyFailed
	}
	if err := ValidateResponse(&parsed, req.AllowedHostnames, req.ExpectedAction); err != nil {
		return &parsed, err
	}

	if replayStore != nil {
		ttl := req.ReplayTTL
		if ttl <= 0 {
			ttl = 5 * time.Minute
		}
		ok, err := replayStore.SetNX(ctx, TokenReplayKey(token), "1", ttl).Result()
		if err != nil {
			return &parsed, fmt.Errorf("防重放校验失败: %w", err)
		}
		if !ok {
			return &parsed, ErrTokenReplayed
		}
	}
	return &parsed, nil
}

// ValidateResponse 离线校验 Cloudflare 返回体中的 success、hostname 与 action
func ValidateResponse(resp *SiteVerifyResponse, allowedHostnames []string, expectedAction string) error {
	if resp == nil || !resp.Success {
		return ErrVerifyFailed
	}
	if len(allowedHostnames) > 0 {
		host := strings.ToLower(strings.TrimSpace(resp.Hostname))
		matched := false
		for _, allowed := range allowedHostnames {
			candidate := strings.ToLower(strings.TrimSpace(allowed))
			if candidate == "" {
				continue
			}
			if host == candidate || (strings.HasPrefix(candidate, "*.") && strings.HasSuffix(host, candidate[1:])) {
				matched = true
				break
			}
		}
		if !matched {
			return ErrHostnameMismatch
		}
	}
	if expected := strings.TrimSpace(expectedAction); expected != "" {
		if strings.TrimSpace(resp.Action) != expected {
			return ErrActionMismatch
		}
	}
	return nil
}
