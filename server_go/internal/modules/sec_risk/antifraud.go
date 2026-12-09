package sec_risk

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"terax_server/pkg/turnstile"
	"terax_server/pkg/types"
	"terax_server/pkg/utils"
)

// ========== 1. Webhook 回调探测监控（含失败 >=3 截断写 MySQL 防洪） ==========

// RecordWebhookProbeFailure 记录回调验签失败或未知通道枚举。
// 返回 cutoffMySQL=true 表示该 IP 已触发探测阈值，调用方应跳过写 MySQL 回调明细表以防磁盘洪泛。
func (s *Service) RecordWebhookProbeFailure(ctx context.Context, provider, ip, rawPath, reason string) (cutoffMySQL bool) {
	if s == nil {
		return false
	}
	norm := normalizeIP(ip)
	if norm == "" || s.IsWhitelistedForScope(norm, "webhook") {
		return false
	}
	rule, mode := s.PolicyMode("webhook_probe_fail")
	if mode == "disabled" {
		return false
	}
	win := rule.WindowSec
	if win <= 0 {
		win = 300
	}
	threshold := rule.Threshold
	if threshold <= 0 {
		threshold = 3
	}
	var cnt, totalScore int64
	if s.RDB != nil {
		res, err := s.RDB.Eval(ctx, LuaAddCounterAndScore,
			[]string{KeyWebhookFail(norm), KeyRiskScore("ip", norm)},
			win, rule.ScoreDelta, int(TTLScoreWindow.Seconds())).Slice()
		if err == nil && len(res) >= 2 {
			cnt, _ = res[0].(int64)
			totalScore, _ = res[1].(int64)
		}
	}
	triggered := int(cnt) >= threshold
	action := "observe"
	banSec := 0
	if triggered && mode == "enforce" {
		action = "ban"
		banSec = actionInt(rule.ActionJSON, "banSeconds", 86400)
		pushCF := actionBool(rule.ActionJSON, "pushCF", true)
		cutoffMySQL = actionBool(rule.ActionJSON, "cutoffMySQL", true)
		_, _ = s.AutoBanIP(ctx, norm, "webhook_probe", fmt.Sprintf("回调探测 provider=%s 连续失败 %d/%ds (%s)", provider, cnt, win, utils.TruncateRunes(reason, 120)), int(totalScore), banSec, pushCF, "global")
		_ = s.UpsertIncident(ctx, SecRiskIncident{
			DedupKey:     fmt.Sprintf("webhook_probe:%s", norm),
			Severity:     "high",
			Category:     "webhook_probe",
			SubjectType:  "ip",
			SubjectValue: norm,
			Title:        "拦截到 Webhook 回调恶意探测",
			Summary:      fmt.Sprintf("IP %s 在 %d 秒内对回调 %s (provider=%s) 连续失败 %d 次，已自动封禁 %d 秒。", norm, win, rawPath, provider, cnt, banSec),
			EvidenceJSON: types.JSONMap{"provider": provider, "rawPath": rawPath, "reason": reason, "failCount": cnt},
			Status:       "open",
		})
	}
	s.EnqueueEvent(RiskEventRow{
		Category: "webhook", RuleCode: "webhook_probe_fail", Mode: mode, Action: action, Severity: map[bool]string{true: "high", false: "medium"}[triggered],
		ClientIP: norm, Method: "POST", RawPath: rawPath, StatusCode: 400,
		ScoreDelta: int32(rule.ScoreDelta), TotalScore: int32(totalScore), BanSeconds: int32(banSec),
		Detail: fmt.Sprintf(`{"provider":%q,"reason":%q,"failCount":%d,"cutoffMySQL":%v}`, provider, utils.TruncateRunes(reason, 200), cnt, cutoffMySQL),
	})
	return cutoffMySQL
}

// ========== 2. 认证与接口批量枚举统一打分 ==========

func (s *Service) RecordAuthOrEnumFailure(ctx context.Context, ruleCode, target, ip, rawPath, detail string) {
	if s == nil {
		return
	}
	norm := normalizeIP(ip)
	if norm == "" || s.IsWhitelistedForScope(norm, resolveRequestScope(rawPath)) {
		return
	}
	rule, mode := s.PolicyMode(ruleCode)
	if mode == "disabled" {
		return
	}
	go s.recordRuleStrike(context.Background(), rule, mode, rule.Category, norm, "", "POST", rawPath, "", "", fmt.Sprintf(`{"target":%q,"detail":%q}`, target, utils.TruncateRunes(detail, 240)))
}

// ========== 3. 全站统一 Turnstile 校验入口 ==========

// VerifyGlobalTurnstile 按 sec_config.turnstile_global_config 执行带 hostname/action/防重放 的统一校验
func (s *Service) VerifyGlobalTurnstile(ctx context.Context, token, remoteIP, expectedAction string) error {
	if s == nil {
		return nil
	}
	cfg := s.GetTurnstileConfig()
	if !cfg.Enabled || strings.TrimSpace(cfg.SecretKey) == "" {
		return nil
	}
	replayTTL := time.Duration(cfg.ReplayProtectionSec) * time.Second
	if replayTTL <= 0 {
		replayTTL = 5 * time.Minute
	}
	_, err := turnstile.Verify(ctx, turnstile.VerifyRequest{
		SecretKey:        cfg.SecretKey,
		Token:            token,
		RemoteIP:         remoteIP,
		ExpectedAction:   expectedAction,
		AllowedHostnames: cfg.AllowedHostnames,
		ReplayTTL:        replayTTL,
	}, s.RDB, nil)
	return err
}

// ShouldRequireTurnstileForAdminLogin 当启用全局 Turnstile 且（失败次数 >= 阈值 或 网段处于协同攻击怀疑态）时要求校验
func (s *Service) ShouldRequireTurnstileForAdminLogin(ctx context.Context, ip string, failCount int) bool {
	if s == nil {
		return false
	}
	cfg := s.GetTurnstileConfig()
	if !cfg.Enabled || strings.TrimSpace(cfg.SecretKey) == "" || strings.TrimSpace(cfg.SiteKey) == "" {
		return false
	}
	if s.IsSubnetSuspect(ctx, ip) {
		return true
	}
	threshold := cfg.EnforceAdminLoginFailCount
	if threshold < 0 {
		threshold = 2
	}
	return failCount >= threshold
}

// ========== 4. 管理员高危操作保护锁解锁与查询 ==========

func (s *Service) UnlockAdminLedger(ctx context.Context, adminID int) error {
	if s.RDB == nil || adminID <= 0 {
		return nil
	}
	return s.RDB.Del(ctx,
		KeyLedgerAdminLock(adminID),
		KeyLedgerBurstOps(adminID),
		KeyLedgerBurstAmount(adminID, "CNY"),
		KeyLedgerBurstAmount(adminID, "USD"),
	).Err()
}

func (s *Service) ListLockedLedgerAdmins(ctx context.Context) []int {
	out := make([]int, 0)
	if s.RDB == nil {
		return out
	}
	var cursor uint64
	for {
		keys, next, err := s.RDB.Scan(ctx, cursor, "terax:sec:ledger:lock:*", 100).Result()
		if err != nil {
			break
		}
		for _, k := range keys {
			if id, err := strconv.Atoi(strings.TrimPrefix(k, "terax:sec:ledger:lock:")); err == nil && id > 0 {
				out = append(out, id)
			}
		}
		cursor = next
		if cursor == 0 {
			break
		}
	}
	return out
}
