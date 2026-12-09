package sec_risk

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"terax_server/internal/base"
	"terax_server/pkg/logger"
	rds "terax_server/pkg/redis"
	"terax_server/pkg/types"
	"terax_server/pkg/utils"
)

var secLog = logger.Named("SecRisk")

// 全局单例钩子，供系统模块低耦合调用，避免包循环依赖
var globalService atomic.Pointer[Service]

func SetGlobalService(s *Service) { globalService.Store(s) }
func Global() *Service            { return globalService.Load() }

// BanEntry 进程内 L1 封禁项
type BanEntry struct {
	ID        uint64 `json:"id"`
	Subject   string `json:"subject"`
	Scope     string `json:"scope"`
	Source    string `json:"source"`
	Reason    string `json:"reason"`
	Level     int8   `json:"level"`
	ExpiresMs int64  `json:"expiresMs"` // 0 = 永久
}

type compiledHoneypot struct {
	Rule         SecHoneypotRule
	LowerPattern string
}

type scopedPrefix struct {
	prefix netip.Prefix
	scope  string
}

type l1Snapshot struct {
	engine         EngineConfig
	antifraud      AntifraudConfig
	turnstile      TurnstileGlobalConfig
	cfSync         CFSyncConfig
	rustfs         RustFSWORMConfig
	hardWhiteIPs   map[string]bool
	hardWhiteNet   []netip.Prefix
	scopedWhiteIPs map[string]map[string]bool // ip -> set of scopes
	scopedWhiteNet []scopedPrefix
	banIPs         map[string][]BanEntry // ip -> entries across scopes
	banCIDRs       []cidrBanEntry
	policies       map[string]SecPolicyRule
	honeypots      []compiledHoneypot
	canaryKeys     map[string]SecHoneypotRule
	robotsBaits    []string
	scannerUAs     []string
	loadedAt       time.Time
}

type cidrBanEntry struct {
	prefix netip.Prefix
	entry  BanEntry
}

type banDeltaMessage struct {
	Op      string   `json:"op"` // set|del|reload
	Subject string   `json:"subject"`
	Entry   BanEntry `json:"entry"`
}

// ExternalIPSource 外部 IP 限流查询/清理端口
type ExternalIPSource struct {
	Source       string `json:"source"`
	Label        string `json:"label"`
	Blocked      bool   `json:"blocked"`
	FailureCount int64  `json:"failureCount"`
	BanUntil     int64  `json:"banUntil"`
	Detail       string `json:"detail"`
	CanRelease   bool   `json:"canRelease"`
}

type ExternalIPInspector func(ctx context.Context, ip string) []ExternalIPSource
type ExternalIPReleaser func(ctx context.Context, ip, source, reason string) error

type Service struct {
	DB       *gorm.DB
	RDB      *redis.Client
	WorkerID string
	CHGetter func() *sql.DB

	snap            atomic.Pointer[l1Snapshot]
	trustedProxies  []netip.Prefix
	eventQueue      chan RiskEventRow
	droppedEvents   atomic.Uint64
	tarpitActive    atomic.Int32
	tarpitTotal     atomic.Uint64
	decoyPostActive atomic.Int32

	extInspectors []ExternalIPInspector
	extReleasers  []ExternalIPReleaser

	sseMu   sync.RWMutex
	sseSubs map[chan string]struct{}

	stopOnce sync.Once
	stopCh   chan struct{}
	wg       sync.WaitGroup
}

func NewService(db *gorm.DB, rdb *redis.Client, workerID string, chGetter func() *sql.DB) *Service {
	if rdb == nil {
		rdb = rds.Client
	}
	s := &Service{
		DB:         db,
		RDB:        rdb,
		WorkerID:   workerID,
		CHGetter:   chGetter,
		eventQueue: make(chan RiskEventRow, 4096),
		sseSubs:    make(map[chan string]struct{}),
		stopCh:     make(chan struct{}),
	}
	for _, raw := range base.TrustedProxyCIDRs() {
		if p, err := netip.ParsePrefix(raw); err == nil {
			s.trustedProxies = append(s.trustedProxies, p)
		}
	}
	s.snap.Store(emptySnapshot())
	return s
}

func emptySnapshot() *l1Snapshot {
	return &l1Snapshot{
		engine:         DefaultEngineConfig(),
		antifraud:      DefaultAntifraudConfig(),
		hardWhiteIPs:   map[string]bool{"127.0.0.1": true, "::1": true},
		scopedWhiteIPs: make(map[string]map[string]bool),
		banIPs:         make(map[string][]BanEntry),
		policies:       make(map[string]SecPolicyRule),
		canaryKeys:     make(map[string]SecHoneypotRule),
		loadedAt:       time.Now(),
	}
}

func (s *Service) HandleIncident(ctx context.Context, id uint64, status, remark string, operatorID int, operatorName string) (*SecRiskIncident, error) {
	var row SecRiskIncident
	err := s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&row, id).Error; err != nil {
			return err
		}
		if status != "open" && status != "resolved" && status != "false_positive" {
			return errors.New("风控工单状态无效")
		}
		now := time.Now().UTC()
		row.Status, row.HandledBy, row.HandledName = status, &operatorID, operatorName
		row.HandledRemark, row.HandledAt, row.UpdateTime = strings.TrimSpace(remark), &now, now
		return tx.Model(&SecRiskIncident{}).Where("`id` = ?", id).Updates(map[string]any{
			"status": row.Status, "handled_by": operatorID, "handled_name": operatorName,
			"handled_remark": row.HandledRemark, "handled_at": now, "update_time": now,
		}).Error
	})
	if err != nil {
		return nil, err
	}
	s.notifySSE("incident_handled")
	return &row, nil
}

func (s *Service) RegisterExternalIPHook(inspector ExternalIPInspector, releaser ExternalIPReleaser) {
	if inspector != nil {
		s.extInspectors = append(s.extInspectors, inspector)
	}
	if releaser != nil {
		s.extReleasers = append(s.extReleasers, releaser)
	}
}

// ensureRandomCanaryKey 首次启动自动生成每实例唯一的随机金丝雀诱饵 Key，并替换历史上任何公开默认值。
func (s *Service) ensureRandomCanaryKey(ctx context.Context) {
	if s.DB == nil {
		return
	}
	const legacyPublicCanary = "sk-terax-canary-9f8e7d6c5b4a3210fedcba9876543210"
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return
	}
	freshKey := "sk-terax-canary-" + hex.EncodeToString(raw[:])
	now := time.Now().UTC()

	_ = s.DB.WithContext(ctx).Model(&SecHoneypotRule{}).
		Where("`kind` = 'canary_key' AND `pattern` = ?", legacyPublicCanary).
		Updates(map[string]any{"pattern": freshKey, "update_time": now}).Error

	var cnt int64
	if err := s.DB.WithContext(ctx).Model(&SecHoneypotRule{}).Where("`kind` = 'canary_key' AND `enabled` = 1").Count(&cnt).Error; err == nil && cnt == 0 {
		_ = s.DB.WithContext(ctx).Create(&SecHoneypotRule{
			Name: "系统随机金丝雀诱饵 Key", Kind: "canary_key", Pattern: freshKey, MatchMode: "exact",
			ResponseMode: "fake_404", Action: "perm_ban", BanSeconds: 0, Enabled: true,
			CreateTime: now, UpdateTime: now,
		}).Error
	}
}

// Start 初始化 L1 缓存并启动 Pub/Sub、ClickHouse 写批、CF 同步、RustFS 归档与哈希链封链后台协程
func (s *Service) Start(enableWorkers bool) {
	s.ensureRandomCanaryKey(context.Background())
	if err := s.ReloadSnapshot(context.Background()); err != nil {
		secLog.Warnf("[SecRisk] 初始加载快照失败(降级空配置): %v", err)
	}
	s.wg.Add(2)
	go s.runEventFlusher()
	go s.runPubSubListener()
	if enableWorkers {
		s.wg.Add(3)
		go s.runCFSyncWorker()
		go s.runAuditSealerWorker()
		go s.runRustFSArchiverWorker()
	}
}

func (s *Service) Stop() {
	s.stopOnce.Do(func() {
		close(s.stopCh)
	})
	done := make(chan struct{})
	go func() {
		s.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
	}
}

func (s *Service) Snapshot() *l1Snapshot {
	if snap := s.snap.Load(); snap != nil {
		return snap
	}
	return emptySnapshot()
}

func (s *Service) GetEngineConfig() EngineConfig             { return s.Snapshot().engine }
func (s *Service) GetAntifraudConfig() AntifraudConfig       { return s.Snapshot().antifraud }
func (s *Service) GetTurnstileConfig() TurnstileGlobalConfig { return s.Snapshot().turnstile }
func (s *Service) GetCFSyncConfig() CFSyncConfig             { return s.Snapshot().cfSync }
func (s *Service) GetRustFSConfig() RustFSWORMConfig         { return s.Snapshot().rustfs }

// ReloadSnapshot 从 MySQL 全量构建无锁只读 L1 快照
func (s *Service) ReloadSnapshot(ctx context.Context) error {
	if s.DB == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()

	next := emptySnapshot()
	next.loadedAt = time.Now()

	// 1. 读取配置
	var cfgs []SecConfigRow
	if err := s.DB.WithContext(ctx).Find(&cfgs).Error; err != nil {
		return err
	}
	for _, row := range cfgs {
		switch row.ConfigKey {
		case "engine_config":
			_ = json.Unmarshal([]byte(row.ConfigValue), &next.engine)
		case "cf_sync_config":
			_ = json.Unmarshal([]byte(row.ConfigValue), &next.cfSync)
		case "rustfs_worm_config":
			_ = json.Unmarshal([]byte(row.ConfigValue), &next.rustfs)
		case "turnstile_global_config":
			_ = json.Unmarshal([]byte(row.ConfigValue), &next.turnstile)
		case "antifraud_config":
			_ = json.Unmarshal([]byte(row.ConfigValue), &next.antifraud)
		}
	}
	unsealSnapshotSecrets(next)
	for _, raw := range next.engine.HardWhitelistIPs {
		addIPOrCIDRToWhitelist(raw, next.hardWhiteIPs, &next.hardWhiteNet)
	}

	// 2. 读取策略规则
	var rules []SecPolicyRule
	if err := s.DB.WithContext(ctx).Order("`priority` ASC, `id` ASC").Find(&rules).Error; err != nil {
		return err
	}
	for _, r := range rules {
		next.policies[r.Code] = r
		if r.Code == "scanner_ua_probe" && r.Enabled && r.Mode != "disabled" {
			if rawList, ok := r.MatchJSON["uaKeywords"].([]interface{}); ok {
				for _, item := range rawList {
					if kw, ok := item.(string); ok && strings.TrimSpace(kw) != "" {
						next.scannerUAs = append(next.scannerUAs, strings.ToLower(strings.TrimSpace(kw)))
					}
				}
			}
		}
	}

	// 3. 读取启用的蜜罐规则
	var honeypots []SecHoneypotRule
	if err := s.DB.WithContext(ctx).Where("`enabled` = 1").Order("`id` ASC").Find(&honeypots).Error; err != nil {
		return err
	}
	for _, hp := range honeypots {
		switch hp.Kind {
		case "canary_key":
			if k := strings.TrimSpace(hp.Pattern); k != "" {
				next.canaryKeys[k] = hp
			}
		case "robots_bait":
			p := strings.TrimSpace(hp.Pattern)
			if p != "" {
				next.robotsBaits = append(next.robotsBaits, p)
				next.honeypots = append(next.honeypots, compiledHoneypot{Rule: hp, LowerPattern: strings.ToLower(p)})
			}
		default:
			if p := strings.TrimSpace(hp.Pattern); p != "" {
				next.honeypots = append(next.honeypots, compiledHoneypot{Rule: hp, LowerPattern: strings.ToLower(p)})
			}
		}
	}

	// 4. 分批游标全量读取当前生效的黑白名单（消除 20000 条截断导致旧永久封禁/白名单失效）
	now := time.Now().UTC()
	const batchLimit = 5000
	const safetyMaxRows = 500000
	var lastID uint64
	loadedRows := 0
	for {
		var listRows []SecIPList
		if err := s.DB.WithContext(ctx).
			Where("`id` > ? AND (`expires_at` IS NULL OR `expires_at` > ?)", lastID, now).
			Order("`id` ASC").Limit(batchLimit).Find(&listRows).Error; err != nil {
			return err
		}
		if len(listRows) == 0 {
			break
		}
		for _, row := range listRows {
			lastID = row.ID
			loadedRows++
			subj := strings.TrimSpace(row.SubjectValue)
			if subj == "" {
				continue
			}
			scope := normalizeScope(row.Scope)
			if row.ListType == "whitelist" {
				if scope == "global" {
					addIPOrCIDRToWhitelist(subj, next.hardWhiteIPs, &next.hardWhiteNet)
				} else {
					addScopedWhitelist(subj, scope, next.scopedWhiteIPs, &next.scopedWhiteNet)
				}
				continue
			}
			if row.ListType != "ban" {
				continue
			}
			var expMs int64
			if row.ExpiresAt != nil {
				expMs = row.ExpiresAt.UTC().UnixMilli()
			}
			entry := BanEntry{
				ID: row.ID, Subject: subj, Scope: scope, Source: row.Source,
				Reason: row.Reason, Level: row.Level, ExpiresMs: expMs,
			}
			if row.SubjectType == "cidr" || strings.Contains(subj, "/") {
				if pref, err := netip.ParsePrefix(subj); err == nil {
					next.banCIDRs = append(next.banCIDRs, cidrBanEntry{prefix: pref.Masked(), entry: entry})
				}
			} else if norm := normalizeIP(subj); norm != "" {
				next.banIPs[norm] = upsertScopedBanEntry(next.banIPs[norm], entry)
			}
		}
		if len(listRows) < batchLimit {
			break
		}
		if loadedRows >= safetyMaxRows {
			secLog.Warnf("[SecRisk] 生效黑白名单超过安全加载上限 %d，已停止后续加载", safetyMaxRows)
			break
		}
	}

	s.snap.Store(next)
	s.notifySSE("snapshot_reloaded")
	return nil
}

func normalizeScope(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "admin", "webhook":
		return strings.ToLower(strings.TrimSpace(raw))
	default:
		return "global"
	}
}

func scopeMatches(entryScope, reqScope string) bool {
	es := normalizeScope(entryScope)
	if es == "global" {
		return true
	}
	return es == normalizeScope(reqScope)
}

func upsertScopedBanEntry(existing []BanEntry, entry BanEntry) []BanEntry {
	es := normalizeScope(entry.Scope)
	entry.Scope = es
	out := make([]BanEntry, 0, len(existing)+1)
	replaced := false
	for _, it := range existing {
		if normalizeScope(it.Scope) == es {
			out = append(out, entry)
			replaced = true
		} else {
			out = append(out, it)
		}
	}
	if !replaced {
		out = append(out, entry)
	}
	return out
}

func addScopedWhitelist(raw, scope string, ipMap map[string]map[string]bool, nets *[]scopedPrefix) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return
	}
	if strings.Contains(s, "/") {
		if p, err := netip.ParsePrefix(s); err == nil {
			*nets = append(*nets, scopedPrefix{prefix: p.Masked(), scope: scope})
		}
		return
	}
	if norm := normalizeIP(s); norm != "" {
		if ipMap[norm] == nil {
			ipMap[norm] = make(map[string]bool)
		}
		ipMap[norm][scope] = true
	}
}

func addIPOrCIDRToWhitelist(raw string, ipMap map[string]bool, nets *[]netip.Prefix) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return
	}
	if strings.Contains(s, "/") {
		if p, err := netip.ParsePrefix(s); err == nil {
			*nets = append(*nets, p.Masked())
		}
		return
	}
	if norm := normalizeIP(s); norm != "" {
		ipMap[norm] = true
	}
}

func normalizeIP(raw string) string {
	addr, err := netip.ParseAddr(strings.TrimSpace(raw))
	if err != nil {
		return ""
	}
	return addr.Unmap().String()
}

func CanonicalIP(raw string) string { return normalizeIP(raw) }

func (s *Service) edgeExempt(subject string) bool {
	if !strings.Contains(subject, "/") {
		for _, scope := range []string{"global", "admin", "webhook"} {
			if s.IsWhitelistedForScope(subject, scope) {
				return true
			}
		}
		return false
	}
	prefix, err := netip.ParsePrefix(subject)
	if err != nil {
		return true
	}
	snap := s.Snapshot()
	for ip := range snap.hardWhiteIPs {
		if addr, err := netip.ParseAddr(ip); err == nil && prefix.Contains(addr) {
			return true
		}
	}
	for ip := range snap.scopedWhiteIPs {
		if addr, err := netip.ParseAddr(ip); err == nil && prefix.Contains(addr) {
			return true
		}
	}
	for _, white := range snap.hardWhiteNet {
		if prefix.Contains(white.Addr()) || white.Contains(prefix.Addr()) {
			return true
		}
	}
	for _, white := range snap.scopedWhiteNet {
		if prefix.Contains(white.prefix.Addr()) || white.prefix.Contains(prefix.Addr()) {
			return true
		}
	}
	return false
}

func subnetOf(raw string) string {
	addr, err := netip.ParseAddr(strings.TrimSpace(raw))
	if err != nil {
		return ""
	}
	addr = addr.Unmap()
	if addr.Is4() {
		return netip.PrefixFrom(addr, 24).Masked().String()
	}
	return netip.PrefixFrom(addr, 48).Masked().String()
}

// IsWhitelisted O(1) 检查是否命中全局不可封禁白名单
func (s *Service) IsWhitelisted(ip string) bool {
	return s.IsWhitelistedForScope(ip, "global")
}

// IsWhitelistedForScope 检查 IP 是否在目标业务作用域（或全局）处于白名单中
func (s *Service) IsWhitelistedForScope(ip, reqScope string) bool {
	norm := normalizeIP(ip)
	if norm == "" {
		return false
	}
	snap := s.Snapshot()
	if snap.hardWhiteIPs[norm] {
		return true
	}
	reqSc := normalizeScope(reqScope)
	if reqSc != "global" {
		if scopes := snap.scopedWhiteIPs[norm]; scopes != nil && scopes[reqSc] {
			return true
		}
	}
	if len(snap.hardWhiteNet) > 0 || (reqSc != "global" && len(snap.scopedWhiteNet) > 0) {
		if addr, err := netip.ParseAddr(norm); err == nil {
			for _, p := range snap.hardWhiteNet {
				if p.Contains(addr) {
					return true
				}
			}
			if reqSc != "global" {
				for _, sp := range snap.scopedWhiteNet {
					if sp.scope == reqSc && sp.prefix.Contains(addr) {
						return true
					}
				}
			}
		}
	}
	return false
}

// CheckBan L1 无锁检查 IP 是否全局被封禁
func (s *Service) CheckBan(ip string) (BanEntry, bool) {
	return s.CheckBanForScope(ip, "global")
}

// CheckBanForScope L1 无锁检查 IP 在指定业务作用域下是否被封禁（global 封禁对所有作用域生效）
func (s *Service) CheckBanForScope(ip, reqScope string) (BanEntry, bool) {
	norm := normalizeIP(ip)
	if norm == "" {
		return BanEntry{}, false
	}
	snap := s.Snapshot()
	if !snap.engine.Enabled {
		return BanEntry{}, false
	}
	nowMs := time.Now().UnixMilli()
	if entries, ok := snap.banIPs[norm]; ok {
		for _, entry := range entries {
			if (entry.ExpiresMs == 0 || entry.ExpiresMs > nowMs) && scopeMatches(entry.Scope, reqScope) {
				return entry, true
			}
		}
	}
	if len(snap.banCIDRs) > 0 {
		if addr, err := netip.ParseAddr(norm); err == nil {
			for _, item := range snap.banCIDRs {
				if item.prefix.Contains(addr) && (item.entry.ExpiresMs == 0 || item.entry.ExpiresMs > nowMs) && scopeMatches(item.entry.Scope, reqScope) {
					return item.entry, true
				}
			}
		}
	}
	return BanEntry{}, false
}

// PolicyMode 返回某规则当前实际生效模式（熔断开启时自动规则降级 observe）
func (s *Service) PolicyMode(code string) (SecPolicyRule, string) {
	snap := s.Snapshot()
	rule, ok := snap.policies[code]
	if !ok || !rule.Enabled || rule.Mode == "disabled" {
		return rule, "disabled"
	}
	if !snap.engine.Enabled {
		return rule, "observe"
	}
	if snap.engine.CircuitBreakerActive && rule.Category != "honeypot" {
		return rule, "observe"
	}
	return rule, rule.Mode
}

// EnqueueEvent 非阻塞入队 ClickHouse 风险事件，绝不拖慢业务热路径
func (s *Service) EnqueueEvent(ev RiskEventRow) {
	if ev.EventID == "" {
		ev.EventID = uuid.NewString()
	}
	if ev.EventTime.IsZero() {
		ev.EventTime = time.Now().UTC()
	}
	if ev.Runtime == "" {
		ev.Runtime = "go"
	}
	if ev.WorkerID == "" {
		ev.WorkerID = s.WorkerID
	}
	if ev.Subnet == "" && ev.ClientIP != "" {
		ev.Subnet = subnetOf(ev.ClientIP)
	}
	select {
	case s.eventQueue <- ev:
	default:
		s.droppedEvents.Add(1)
	}
}

// AutoBanIP 自动封禁 IP（受白名单 + 5 分钟爆炸半径熔断器保护），同步刷新全节点 L1 + 排队推 CF
func (s *Service) AutoBanIP(ctx context.Context, ip, source, reason string, score, banSeconds int, pushCF bool, scope string) (bool, error) {
	norm := normalizeIP(ip)
	scope = normalizeScope(scope)
	if norm == "" || s.IsWhitelistedForScope(norm, scope) {
		return false, nil
	}
	snap := s.Snapshot()
	// 熔断开启后所有自动封禁均暂停（含金丝雀，防止诱饵泄露后被恶意用于批量致残）
	if snap.engine.CircuitBreakerActive {
		return false, nil
	}

	// 爆炸半径熔断器（全自动封禁来源统一纳入 5 分钟窗口上限）
	if s.RDB != nil && snap.engine.MaxAutoBan5m > 0 {
		cnt, err := s.RDB.Eval(ctx, LuaAutoBanCircuitBreaker, []string{KeyAutoBanWindow5m},
			time.Now().UnixMilli(), int64(5*60*1000), norm).Int64()
		if err == nil && int(cnt) > snap.engine.MaxAutoBan5m {
			s.tripCircuitBreaker(ctx, int(cnt), snap.engine.MaxAutoBan5m)
			return false, nil
		}
	}

	var expiresAt *time.Time
	var expMs int64
	if banSeconds > 0 {
		t := time.Now().UTC().Add(time.Duration(banSeconds) * time.Second)
		expiresAt = &t
		expMs = t.UnixMilli()
	}

	cfStatus := "none"
	if scope == "global" && pushCF && snap.cfSync.Enabled && (banSeconds == 0 || banSeconds >= snap.cfSync.AutoPushMinBanSec) {
		cfStatus = "pending_push"
	}

	now := time.Now().UTC()
	row := SecIPList{
		ListType:     "ban",
		SubjectType:  "ip",
		SubjectValue: norm,
		Scope:        scope,
		Source:       source,
		Reason:       utils.TruncateRunes(reason, 480),
		Score:        score,
		Level:        banLevelFromDuration(banSeconds),
		ExpiresAt:    expiresAt,
		CFSyncStatus: cfStatus,
		Version:      1,
		OperatorName: "sec_risk_engine",
		CreateTime:   now,
		UpdateTime:   now,
	}
	if s.DB != nil {
		if err := s.DB.WithContext(ctx).Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "list_type"}, {Name: "subject_type"}, {Name: "subject_value"}, {Name: "scope"}},
			DoUpdates: clause.Assignments(map[string]interface{}{
				"source":         row.Source,
				"reason":         row.Reason,
				"score":          gorm.Expr("GREATEST(`score`, ?)", row.Score),
				"level":          gorm.Expr("LEAST(7, `level` + 1)"),
				"expires_at":     row.ExpiresAt,
				"cf_sync_status": gorm.Expr("IF(`cf_sync_status` = 'synced', 'synced', ?)", row.CFSyncStatus),
				"version":        gorm.Expr("`version` + 1"),
				"update_time":    now,
			}),
		}).Create(&row).Error; err != nil {
			return false, err
		}
	}

	entry := BanEntry{
		ID: row.ID, Subject: norm, Scope: scope, Source: source,
		Reason: row.Reason, Level: row.Level, ExpiresMs: expMs,
	}
	s.applyLocalBanDelta(banDeltaMessage{Op: "set", Subject: norm, Entry: entry})
	s.publishBanDelta(ctx, banDeltaMessage{Op: "set", Subject: norm, Entry: entry})
	s.trackSubnetSynergy(ctx, norm)
	s.notifySSE("ban_added")
	return true, nil
}

func banLevelFromDuration(sec int) int8 {
	switch {
	case sec == 0:
		return 7
	case sec >= 604800:
		return 6
	case sec >= 86400:
		return 5
	case sec >= 7200:
		return 4
	default:
		return 3
	}
}

func (s *Service) tripCircuitBreaker(ctx context.Context, currentCount, threshold int) {
	secLog.Errorf("[SecRisk] 触发自动封禁爆炸半径熔断 current=%d threshold=%d", currentCount, threshold)
	cfg := s.GetEngineConfig()
	if cfg.CircuitBreakerActive {
		return
	}
	cfg.CircuitBreakerActive = true
	raw, _ := json.Marshal(cfg)
	if s.DB != nil {
		_ = s.DB.WithContext(ctx).Model(&SecConfigRow{}).Where("`config_key` = 'engine_config'").
			Updates(map[string]interface{}{"config_value": string(raw), "update_by": "circuit_breaker", "update_time": time.Now().UTC()}).Error
		_ = s.UpsertIncident(ctx, SecRiskIncident{
			DedupKey:     "circuit_breaker:autoban_5m",
			Severity:     "critical",
			Category:     "circuit_breaker",
			SubjectType:  "system",
			SubjectValue: "auto_ban_5m",
			Title:        "整站自动封禁触发防误杀熔断",
			Summary:      fmt.Sprintf("5 分钟内自动封禁达到 %d 个 IP（阈值 %d），非蜜罐规则已自动降级为观察模式，请核查流量并人工解除熔断。", currentCount, threshold),
			EvidenceJSON: types.JSONMap{"count5m": currentCount, "threshold": threshold},
			Status:       "open",
		})
		base.PublishAdminNotification(ctx, s.DB, base.AdminNotificationInput{
			Source: "sec_risk", SourceLabel: "整站风控", Key: "circuit_breaker:autoban_5m", Level: "error",
			Title:       "整站风控自动封禁已熔断",
			Content:     fmt.Sprintf("5 分钟内触发 %d 次自动封禁超过安全上限 %d，非蜜罐规则已降级观察模式防止误杀。", currentCount, threshold),
			ActionPath:  "/admin/security/center",
			ActionLabel: "前往风控中心排查",
		})
	}
	_ = s.ReloadSnapshot(ctx)
	s.BroadcastConfigReload(ctx)
}

func (s *Service) trackSubnetSynergy(ctx context.Context, ip string) {
	rule, mode := s.PolicyMode("subnet_24_synergy")
	if mode == "disabled" || s.RDB == nil {
		return
	}
	subnet := subnetOf(ip)
	if subnet == "" {
		return
	}
	win := rule.WindowSec
	if win <= 0 {
		win = 600
	}
	threshold := rule.Threshold
	if threshold <= 0 {
		threshold = 5
	}
	res, err := s.RDB.Eval(ctx, LuaTrackUniqueSet, []string{KeySubnetBanSet(subnet)}, ip, win, 128).Slice()
	if err != nil || len(res) == 0 {
		return
	}
	card, _ := res[0].(int64)
	if int(card) >= threshold {
		action := "observe"
		if mode == "enforce" {
			action = "challenge_subnet"
			challengeSec := 7200
			if v, ok := rule.ActionJSON["challengeSeconds"].(float64); ok && int(v) > 0 {
				challengeSec = int(v)
			}
			_ = s.RDB.Set(ctx, KeySubnetSuspect(subnet), strconv.FormatInt(card, 10), time.Duration(challengeSec)*time.Second).Err()
		}
		s.EnqueueEvent(RiskEventRow{
			Category: "subnet", RuleCode: rule.Code, Mode: mode, Action: action, Severity: "high",
			ClientIP: ip, Subnet: subnet, ScoreDelta: int32(rule.ScoreDelta),
			Detail: fmt.Sprintf(`{"subnet":"%s","bannedIpsInWindow":%d}`, subnet, card),
		})
	}
}

// IsSubnetSuspect 判断客户端所属 /24 (或 /48) 网段是否处于协同攻击怀疑态（用于升级 Turnstile）
func (s *Service) IsSubnetSuspect(ctx context.Context, ip string) bool {
	if s.RDB == nil {
		return false
	}
	subnet := subnetOf(ip)
	if subnet == "" {
		return false
	}
	n, err := s.RDB.Exists(ctx, KeySubnetSuspect(subnet)).Result()
	return err == nil && n > 0
}

// UpsertIncident 合并或新建风控/反欺诈工单
func (s *Service) UpsertIncident(ctx context.Context, input SecRiskIncident) error {
	if s.DB == nil {
		return nil
	}
	now := time.Now().UTC()
	if input.Status == "" {
		input.Status = "open"
	}
	if input.Severity == "" {
		input.Severity = "high"
	}
	if input.DedupKey != "" && input.Status == "open" {
		var existing SecRiskIncident
		err := s.DB.WithContext(ctx).Where("`dedup_key` = ? AND `status` = 'open'", input.DedupKey).First(&existing).Error
		if err == nil {
			updates := map[string]interface{}{
				"severity":     input.Severity,
				"summary":      utils.TruncateRunes(input.Summary, 980),
				"occurrences":  gorm.Expr("`occurrences` + 1"),
				"last_seen_at": now,
				"update_time":  now,
			}
			if len(input.EvidenceJSON) > 0 {
				updates["evidence_json"] = input.EvidenceJSON
			}
			return s.DB.WithContext(ctx).Model(&SecRiskIncident{}).Where("`id` = ?", existing.ID).Updates(updates).Error
		}
	}
	input.FirstSeenAt = now
	input.LastSeenAt = now
	input.CreateTime = now
	input.UpdateTime = now
	if input.Occurrences == 0 {
		input.Occurrences = 1
	}
	return s.DB.WithContext(ctx).Create(&input).Error
}

func (s *Service) BroadcastConfigReload(ctx context.Context) {
	if s.RDB != nil {
		_ = s.RDB.Publish(ctx, ChannelConfigReload, `{"action":"reload"}`).Err()
	}
}

func (s *Service) publishBanDelta(ctx context.Context, msg banDeltaMessage) {
	if s.RDB == nil {
		return
	}
	raw, _ := json.Marshal(msg)
	_ = s.RDB.Publish(ctx, ChannelBanDelta, string(raw)).Err()
}

func (s *Service) applyLocalBanDelta(msg banDeltaMessage) {
	old := s.Snapshot()
	cloned := *old
	cloned.banIPs = make(map[string][]BanEntry, len(old.banIPs)+1)
	for k, v := range old.banIPs {
		cp := make([]BanEntry, len(v))
		copy(cp, v)
		cloned.banIPs[k] = cp
	}
	if msg.Op == "set" {
		if norm := normalizeIP(msg.Subject); norm != "" {
			cloned.banIPs[norm] = upsertScopedBanEntry(cloned.banIPs[norm], msg.Entry)
		}
	} else if msg.Op == "del" {
		if norm := normalizeIP(msg.Subject); norm != "" {
			delete(cloned.banIPs, norm)
		}
	}
	s.snap.Store(&cloned)
}

func (s *Service) runPubSubListener() {
	defer s.wg.Done()
	if s.RDB == nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		<-s.stopCh
		cancel()
	}()
	sub := s.RDB.Subscribe(ctx, ChannelBanDelta, ChannelConfigReload)
	defer sub.Close()
	ch := sub.Channel()
	ticker := time.NewTicker(60 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-s.stopCh:
			return
		case <-ticker.C:
			_ = s.ReloadSnapshot(ctx)
		case msg, ok := <-ch:
			if !ok {
				return
			}
			if msg.Channel == ChannelConfigReload {
				_ = s.ReloadSnapshot(ctx)
			} else if msg.Channel == ChannelBanDelta {
				var delta banDeltaMessage
				if json.Unmarshal([]byte(msg.Payload), &delta) == nil {
					if delta.Op == "reload" {
						_ = s.ReloadSnapshot(ctx)
					} else {
						s.applyLocalBanDelta(delta)
					}
				}
			}
		}
	}
}

func (s *Service) runEventFlusher() {
	defer s.wg.Done()
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	batch := make([]RiskEventRow, 0, 200)
	flush := func() {
		if len(batch) == 0 {
			return
		}
		s.writeEventBatchCH(batch)
		batch = batch[:0]
	}
	for {
		select {
		case <-s.stopCh:
			for len(s.eventQueue) > 0 && len(batch) < 200 {
				batch = append(batch, <-s.eventQueue)
			}
			flush()
			return
		case ev := <-s.eventQueue:
			batch = append(batch, ev)
			if len(batch) >= 200 {
				flush()
			}
		case <-tick.C:
			flush()
		}
	}
}

func (s *Service) writeEventBatchCH(batch []RiskEventRow) {
	if s.CHGetter == nil || len(batch) == 0 {
		return
	}
	chDB := s.CHGetter()
	if chDB == nil {
		return
	}
	placeholders := make([]string, len(batch))
	args := make([]interface{}, 0, len(batch)*21)
	for i, ev := range batch {
		placeholders[i] = "(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)"
		args = append(args,
			ev.EventTime.UTC(), ev.EventID, ev.Runtime, ev.WorkerID,
			ev.Category, ev.RuleCode, ev.Mode, ev.Action, ev.Severity,
			ev.ClientIP, ev.PeerIP, ev.Subnet, ev.Method,
			utils.TruncateRunes(ev.RawPath, 512), utils.TruncateRunes(ev.RequestHost, 255),
			ev.StatusCode, ev.ScoreDelta, ev.TotalScore, ev.BanSeconds,
			utils.TruncateRunes(ev.UserAgent, 512), utils.TruncateRunes(ev.Detail, 4000),
		)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	sqlText := "INSERT INTO `sec_risk_event_log` (`event_time`,`event_id`,`runtime`,`worker_id`,`category`,`rule_code`,`mode`,`action`,`severity`,`client_ip`,`peer_ip`,`subnet`,`method`,`raw_path`,`request_host`,`status_code`,`score_delta`,`total_score`,`ban_seconds`,`user_agent`,`detail`) VALUES " + strings.Join(placeholders, ",")
	if _, err := chDB.ExecContext(ctx, sqlText, args...); err != nil {
		logger.AggWarnf("sec_risk.ch_write", "[SecRisk] ClickHouse 写入风险事件失败 rows=%d: %v", len(batch), err)
	}
}

// InspectIP7Layers 多层全链路 IP 透视（汇总整站封禁、白名单、CF Edge、登录锁、历史风险分）
func (s *Service) InspectIP7Layers(ctx context.Context, ip string) (map[string]interface{}, error) {
	norm := normalizeIP(ip)
	if norm == "" {
		return nil, errors.New("请输入有效的 IPv4 或 IPv6 地址")
	}
	sources := make([]ExternalIPSource, 0, 8)

	// 1. 整站白名单
	wl := s.IsWhitelisted(norm)
	sources = append(sources, ExternalIPSource{
		Source: "sec_whitelist", Label: "1. 整站不可封禁白名单", Blocked: false,
		Detail: map[bool]string{true: "已加入白名单（自动规则永久豁免）", false: "未加白"}[wl],
	})

	// 2. 整站风控封禁 + CF Edge 状态
	var banRow SecIPList
	banFound := false
	if s.DB != nil {
		if err := s.DB.WithContext(ctx).
			Where("`list_type` = 'ban' AND `subject_value` = ? AND (`expires_at` IS NULL OR `expires_at` > ?)", norm, time.Now().UTC()).
			First(&banRow).Error; err == nil {
			banFound = true
		}
	}
	var banUntil int64
	if banFound && banRow.ExpiresAt != nil {
		banUntil = banRow.ExpiresAt.UTC().UnixMilli()
	}
	sources = append(sources, ExternalIPSource{
		Source: "sec_ban", Label: "2. 整站风控封禁 (L1+MySQL)", Blocked: banFound,
		FailureCount: int64(banRow.Score), BanUntil: banUntil,
		Detail: banRow.Reason, CanRelease: banFound,
	})
	cfBlocked := banFound && (banRow.CFSyncStatus == "synced" || banRow.CFSyncStatus == "pending_push")
	sources = append(sources, ExternalIPSource{
		Source: "cf_edge", Label: "3. Cloudflare 边缘名单 (全站联防)", Blocked: cfBlocked,
		BanUntil: banUntil, Detail: "同步状态: " + banRow.CFSyncStatus, CanRelease: cfBlocked,
	})

	// 4. 后台登录锁定
	if s.RDB != nil {
		lockVal, _ := s.RDB.Get(ctx, base.AdminLoginLock(norm)).Result()
		failCnt, _ := s.RDB.Get(ctx, base.AdminLoginAttempts(norm)).Int64()
		lockMs, _ := strconv.ParseInt(lockVal, 10, 64)
		sources = append(sources, ExternalIPSource{
			Source: "admin_login", Label: "4. 管理后台登录锁定", Blocked: lockMs > time.Now().UnixMilli(),
			FailureCount: failCnt, BanUntil: lockMs, CanRelease: lockMs > 0 || failCnt > 0,
		})
	}

	// 5. Webhook 探测计数 & 当前实时风险分 & 网段怀疑态
	var curScore, whFails, scan404 int64
	if s.RDB != nil {
		curScore, _ = s.RDB.Get(ctx, KeyRiskScore("ip", norm)).Int64()
		whFails, _ = s.RDB.Get(ctx, KeyWebhookFail(norm)).Int64()
		scan404, _ = s.RDB.SCard(ctx, KeyScan404Set(norm)).Result()
	}
	sources = append(sources, ExternalIPSource{
		Source: "sec_signals", Label: "5. 实时风险信号 (风险分/404/Webhook)", Blocked: false,
		FailureCount: curScore,
		Detail:       fmt.Sprintf("当前风险分=%d | 60s独立404=%d | 5m回调失败=%d | 所属网段=%s(怀疑态:%v)", curScore, scan404, whFails, subnetOf(norm), s.IsSubnetSuspect(ctx, norm)),
		CanRelease:   curScore > 0 || whFails > 0 || scan404 > 0,
	})

	// 6. 扩展业务域限流钩子（如有注册）
	for _, fn := range s.extInspectors {
		sources = append(sources, fn(ctx, norm)...)
	}

	return map[string]interface{}{
		"ip":          norm,
		"subnet":      subnetOf(norm),
		"whitelisted": wl,
		"riskScore":   curScore,
		"sources":     sources,
		"inspectedAt": time.Now().UTC().UnixMilli(),
	}, nil
}

// ReleaseIPGlobal 一键跨全链路 7 层解封指定 IP
func (s *Service) ReleaseIPGlobal(ctx context.Context, ip, sourceFilter, reason string, operatorID int, operatorName string) error {
	norm := normalizeIP(ip)
	if norm == "" {
		return errors.New("IP 地址无效")
	}
	all := sourceFilter == "" || sourceFilter == "all"
	if (all || sourceFilter == "sec_ban" || sourceFilter == "cf_edge") && s.DB != nil {
		var rows []SecIPList
		_ = s.DB.WithContext(ctx).Where("`list_type` = 'ban' AND `subject_value` = ?", norm).Find(&rows).Error
		now := time.Now().UTC()
		for _, row := range rows {
			if row.CFSyncStatus == "synced" || row.CFSyncStatus == "pending_push" || row.CFSyncStatus == "pending_remove" || row.CFSyncStatus == "failed" || row.CFOperationID != "" {
				// 标记待从 CF 摘除并立即将本地 expires_at 设为已过期
				_ = s.DB.WithContext(ctx).Model(&SecIPList{}).Where("`id` = ?", row.ID).Updates(map[string]interface{}{
					"expires_at":     now.Add(-time.Second),
					"cf_sync_status": "pending_remove",
					"version":        gorm.Expr("`version` + 1"),
					"operator_id":    operatorID,
					"operator_name":  operatorName,
					"reason":         utils.TruncateRunes(row.Reason+" | 解封: "+reason, 480),
					"update_time":    now,
				}).Error
			} else {
				_ = s.DB.WithContext(ctx).Delete(&SecIPList{}, row.ID).Error
			}
		}
		s.applyLocalBanDelta(banDeltaMessage{Op: "del", Subject: norm})
		s.publishBanDelta(ctx, banDeltaMessage{Op: "del", Subject: norm})
	}
	if s.RDB != nil {
		if all || sourceFilter == "admin_login" {
			_ = s.RDB.Del(ctx, base.AdminLoginLock(norm), base.AdminLoginAttempts(norm), base.AdminLoginLockLevel(norm)).Err()
		}
		if all || sourceFilter == "sec_signals" {
			_ = s.RDB.Del(ctx, KeyRiskScore("ip", norm), KeyWebhookFail(norm), KeyScan404Set(norm), KeySubnetSuspect(subnetOf(norm))).Err()
		}
	}
	for _, fn := range s.extReleasers {
		_ = fn(ctx, norm, sourceFilter, reason)
	}
	s.notifySSE("ban_released")
	return nil
}

// ExtractClientIP 严格遵循 TrustedProxyCIDRs 解析真实客户端 IP，防未信任直连伪造 XFF
func (s *Service) ExtractClientIP(remoteAddr, xff, xRealIP string) (clientIP, peerIP string) {
	host, _, err := net.SplitHostPort(strings.TrimSpace(remoteAddr))
	if err != nil {
		host = strings.TrimSpace(remoteAddr)
	}
	peerIP = normalizeIP(host)
	if peerIP == "" {
		return "", ""
	}
	if !s.isTrustedProxy(peerIP) {
		return peerIP, peerIP
	}
	if xff != "" {
		parts := strings.Split(xff, ",")
		for i := len(parts) - 1; i >= 0; i-- {
			candidate := normalizeIP(parts[i])
			if candidate == "" {
				continue
			}
			if !s.isTrustedProxy(candidate) {
				return candidate, peerIP
			}
		}
	}
	if candidate := normalizeIP(xRealIP); candidate != "" {
		return candidate, peerIP
	}
	return peerIP, peerIP
}

func (s *Service) isTrustedProxy(ip string) bool {
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return false
	}
	for _, p := range s.trustedProxies {
		if p.Contains(addr) {
			return true
		}
	}
	return false
}

// SubscribeSSE / notifySSE 供态势大盘实时推送卡片变更
func (s *Service) SubscribeSSE() (chan string, func()) {
	ch := make(chan string, 16)
	s.sseMu.Lock()
	s.sseSubs[ch] = struct{}{}
	s.sseMu.Unlock()
	return ch, func() {
		s.sseMu.Lock()
		delete(s.sseSubs, ch)
		s.sseMu.Unlock()
		close(ch)
	}
}

func (s *Service) notifySSE(event string) {
	s.sseMu.RLock()
	defer s.sseMu.RUnlock()
	for ch := range s.sseSubs {
		select {
		case ch <- event:
		default:
		}
	}
}

// BuildDashboardSummary 构建实时态势大盘核心指标快照
func (s *Service) BuildDashboardSummary(ctx context.Context) map[string]interface{} {
	snap := s.Snapshot()
	var activeBans, pendingCF, syncedCF, failedCF, openIncidents, holdReviews, honeypotHits int64
	var latestShipped *SecAuditCheckpoint
	var unsealedAudits, unshippedAudits int64
	if s.DB != nil {
		now := time.Now().UTC()
		_ = s.DB.WithContext(ctx).Model(&SecIPList{}).Where("`list_type` = 'ban' AND (`expires_at` IS NULL OR `expires_at` > ?)", now).Count(&activeBans).Error
		_ = s.DB.WithContext(ctx).Model(&SecIPList{}).Where("`cf_sync_status` IN ('pending_push','pending_remove')").Count(&pendingCF).Error
		_ = s.DB.WithContext(ctx).Model(&SecIPList{}).Where("`cf_sync_status` = 'synced'").Count(&syncedCF).Error
		_ = s.DB.WithContext(ctx).Model(&SecIPList{}).Where("`cf_sync_status` = 'failed'").Count(&failedCF).Error
		_ = s.DB.WithContext(ctx).Model(&SecRiskIncident{}).Where("`status` = 'open'").Count(&openIncidents).Error
		_ = s.DB.WithContext(ctx).Model(&SecRiskIncident{}).Where("`status` = 'hold_review'").Count(&holdReviews).Error
		_ = s.DB.WithContext(ctx).Model(&SecHoneypotRule{}).Select("COALESCE(SUM(`hit_count`), 0)").Scan(&honeypotHits).Error
		_ = s.DB.WithContext(ctx).Model(&base.SecurityAuditRecord{}).Where("`seq_no` = 0").Count(&unsealedAudits).Error
		_ = s.DB.WithContext(ctx).Model(&base.SecurityAuditRecord{}).Where("`seq_no` > 0 AND `shipped_at` IS NULL").Count(&unshippedAudits).Error
		var cp SecAuditCheckpoint
		if err := s.DB.WithContext(ctx).Where("`status` IN ('shipped','verified')").Order("`id` DESC").First(&cp).Error; err == nil {
			latestShipped = &cp
		}
	}

	var events24h, blocked24h, honeypot24h, webhookProbe24h int64
	if s.CHGetter != nil {
		if chDB := s.CHGetter(); chDB != nil {
			qCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
			defer cancel()
			row := chDB.QueryRowContext(qCtx, "SELECT count(), countIf(`action` IN ('ban','block','tarpit','perm_ban')), countIf(`category` = 'honeypot'), countIf(`category` = 'webhook') FROM `sec_risk_event_log` WHERE `event_time` >= now() - INTERVAL 24 HOUR")
			_ = row.Scan(&events24h, &blocked24h, &honeypot24h, &webhookProbe24h)
		}
	}

	// 汇总规则模式计数
	enforceRules, observeRules, disabledRules := 0, 0, 0
	for _, r := range snap.policies {
		if !r.Enabled || r.Mode == "disabled" {
			disabledRules++
		} else if r.Mode == "enforce" {
			enforceRules++
		} else {
			observeRules++
		}
	}
	canaryCount := len(snap.canaryKeys)
	honeypotRules := len(snap.honeypots)

	lockedAdmins := s.ListLockedLedgerAdmins(ctx)
	sort.Ints(lockedAdmins)

	return map[string]interface{}{
		"serverTime":           time.Now().UTC().Format(time.RFC3339),
		"engineEnabled":        snap.engine.Enabled,
		"circuitBreakerActive": snap.engine.CircuitBreakerActive,
		"activeBans":           activeBans,
		"events24h":            events24h,
		"blocked24h":           blocked24h,
		"honeypot24h":          honeypot24h,
		"honeypotTotalHits":    honeypotHits,
		"webhookProbe24h":      webhookProbe24h,
		"openIncidents":        openIncidents,
		"holdReviews":          holdReviews,
		"tarpitActive":         s.tarpitActive.Load(),
		"tarpitMax":            snap.engine.TarpitMaxConcurrent,
		"tarpitTotal":          s.tarpitTotal.Load(),
		"droppedEvents":        s.droppedEvents.Load(),
		"rules":                map[string]int{"enforce": enforceRules, "observe": observeRules, "disabled": disabledRules},
		"honeypotRules":        honeypotRules,
		"canaryKeys":           canaryCount,
		"cf": map[string]interface{}{
			"enabled": snap.cfSync.Enabled,
			"synced":  syncedCF,
			"pending": pendingCF,
			"failed":  failedCF,
		},
		"worm": map[string]interface{}{
			"enabled":          snap.rustfs.Enabled,
			"bucket":           snap.rustfs.Bucket,
			"unsealedAudits":   unsealedAudits,
			"unshippedAudits":  unshippedAudits,
			"latestCheckpoint": latestShipped,
		},
		"lockedAdmins": lockedAdmins,
	}
}
