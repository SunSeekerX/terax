package offline_sync

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/klauspost/compress/zstd"
	"gorm.io/gorm"

	"terax_server/config"
	"terax_server/internal/base"
	"terax_server/internal/core/contract"
	"terax_server/internal/core/host"
	catreg "terax_server/internal/drivers/categories/contract"
	rds "terax_server/pkg/redis"
	"terax_server/pkg/response"
)

const (
	syncHeaderToken     = "X-Terax-Sync-Token"
	syncHeaderTimestamp = "X-Terax-Sync-Timestamp"
	syncHeaderNonce     = "X-Terax-Sync-Nonce"
	syncHeaderSignature = "X-Terax-Sync-Signature"
	syncMaxClockSkewSec = 300
)

type SnapshotRow struct {
	ID        uint64    `gorm:"primaryKey" json:"id"`
	Version   string    `gorm:"column:version;uniqueIndex" json:"version"`
	FileName  string    `gorm:"column:file_name" json:"fileName"`
	SHA256    string    `gorm:"column:sha256" json:"sha256"`
	SizeBytes int64     `gorm:"column:size_bytes" json:"sizeBytes"`
	ItemCount int       `gorm:"column:item_count" json:"itemCount"`
	Notes     string    `gorm:"column:notes" json:"notes"`
	CreatedAt time.Time `gorm:"column:created_at" json:"createdAt"`
}

func (SnapshotRow) TableName() string { return "terax_offline_snapshot" }

// OfflineBundle 是下发给 Flutter 手机 App 本地导入 SQLite(FTS5) 的全量压缩数据包格式。
type OfflineBundle struct {
	Version    string                           `json:"version"`
	BuiltAtUTC string                           `json:"builtAtUtc"`
	Categories []catreg.CategoryMeta            `json:"categories"`
	Items      []contract.EffectiveHardwareItem `json:"items"`
	AIModels   []contract.AIModelProfile        `json:"aiModels"`
	Games      []contract.GameProfile           `json:"games"`
	SNRules    []contract.SNRule                `json:"snRules"`
}

type Module struct {
	db      *gorm.DB
	catalog contract.CatalogQueryPort
	events  *host.EventBus
	dirty   atomic.Bool
	buildMu sync.Mutex
}

func New() *Module { return &Module{} }

func (m *Module) ID() string { return "offline_sync" }

func (m *Module) Register(h *host.Host) error {
	port, ok := host.UseService[contract.CatalogQueryPort](h.Services)
	if !ok {
		return fmt.Errorf("offline_sync: CatalogQueryPort not registered")
	}
	m.db = h.DB
	m.catalog = port
	m.events = h.Events

	// 订阅硬件库变更事件（验证端到端跨模块强类型事件接线！）
	host.Subscribe(h.Events, func(_ context.Context, _ contract.HardwareCatalogUpdatedEvent) {
		m.dirty.Store(true)
	})

	if h.PublicAPI != nil {
		g := h.PublicAPI.Group("/terax/sync", m.requireSyncAccess())
		g.GET("/latest", base.PublicRateLimit("sync_latest", 30, 60), m.handleLatest)
		g.GET("/download/:version", base.PublicRateLimitStrict("sync_download", 6, 300), m.handleDownload)
	}
	if h.AdminAPI != nil {
		permList := base.RequiresPermissions([]string{"terax:snapshot:list"}, "OR")
		permBuild := base.RequiresPermissions([]string{"terax:snapshot:build"}, "OR")
		adm := h.AdminAPI.Group("/terax/admin/sync")
		adm.GET("/list", permList, m.handleList)
		adm.POST("/build", permBuild, base.OperationLog(h.DB, "构建离线数据包", "2"), m.handleBuild)
		adm.GET("/download/:version", permList, m.handleDownload)
	}
	return nil
}

func (m *Module) IsDirty() bool { return m.dirty.Load() }

// BuildSnapshot 构建 zstd 压缩的移动端离线数据包并记录版本账本（互斥锁防并发重名覆盖与资源抖动）。
func (m *Module) BuildSnapshot(ctx context.Context, outDir, notes string) (*SnapshotRow, error) {
	if !m.buildMu.TryLock() {
		return nil, fmt.Errorf("离线数据包正在构建中，请稍后重试")
	}
	defer m.buildMu.Unlock()
	if outDir == "" {
		outDir = config.C.Snapshot.OutputDir
	}
	if outDir == "" {
		outDir = "../server_data/shared/snapshots"
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return nil, err
	}
	const pageSize = 2000
	items := []contract.EffectiveHardwareItem{}
	for page := 1; ; page++ {
		batch, total, err := m.catalog.ListEffective(ctx, contract.CatalogFilter{
			Page:     page,
			PageSize: pageSize,
		})
		if err != nil {
			return nil, err
		}
		if page == 1 && total > 0 {
			items = make([]contract.EffectiveHardwareItem, 0, total)
		}
		items = append(items, batch...)
		if len(batch) < pageSize || int64(len(items)) >= total {
			break
		}
	}
	aiModels, err := m.catalog.ListAIModels(ctx, "")
	if err != nil {
		return nil, err
	}
	games, err := m.catalog.ListGames(ctx, "")
	if err != nil {
		return nil, err
	}
	snRules, err := m.catalog.ListSNRules(ctx, "")
	if err != nil {
		return nil, err
	}

	var suffix [2]byte
	_, _ = rand.Read(suffix[:])
	ver := "v" + time.Now().UTC().Format("20060102_150405") + "_" + hex.EncodeToString(suffix[:])
	bundle := OfflineBundle{
		Version:    ver,
		BuiltAtUTC: time.Now().UTC().Format(time.RFC3339),
		Categories: catreg.AllMeta(),
		Items:      items,
		AIModels:   aiModels,
		Games:      games,
		SNRules:    snRules,
	}
	rawJSON, err := json.Marshal(bundle)
	if err != nil {
		return nil, err
	}
	enc, err := zstd.NewWriter(nil, zstd.WithEncoderLevel(zstd.SpeedBetterCompression))
	if err != nil {
		return nil, err
	}
	compressed := enc.EncodeAll(rawJSON, make([]byte, 0, len(rawJSON)/3))
	_ = enc.Close()

	sum := sha256.Sum256(compressed)
	sumHex := hex.EncodeToString(sum[:])
	fileName := fmt.Sprintf("terax_snapshot_%s.json.zst", ver)
	fullPath := filepath.Join(outDir, fileName)
	if err := os.WriteFile(fullPath, compressed, 0o644); err != nil {
		return nil, err
	}

	row := &SnapshotRow{
		Version:   ver,
		FileName:  fileName,
		SHA256:    sumHex,
		SizeBytes: int64(len(compressed)),
		ItemCount: len(items),
		Notes:     notes,
	}
	if err := m.db.WithContext(ctx).Create(row).Error; err != nil {
		return nil, err
	}
	m.dirty.Store(false)
	if m.events != nil {
		host.Publish(ctx, m.events, contract.OfflineSnapshotBuiltEvent{
			Version: row.Version, SHA256: row.SHA256, ItemCount: row.ItemCount,
			SizeBytes: row.SizeBytes, BuiltAt: time.Now().UTC(),
		})
	}
	return row, nil
}

func (m *Module) handleLatest(c *gin.Context) {
	var row SnapshotRow
	if err := m.db.WithContext(c.Request.Context()).Order("`id` DESC").First(&row).Error; err != nil {
		response.Ok(c, gin.H{"latest": nil, "dirty": m.dirty.Load()})
		return
	}
	response.Ok(c, gin.H{"latest": row, "dirty": m.dirty.Load()})
}

func (m *Module) handleList(c *gin.Context) {
	var rows []SnapshotRow
	if err := m.db.WithContext(c.Request.Context()).Order("`id` DESC").Limit(50).Find(&rows).Error; err != nil {
		response.FailCode(c, http.StatusInternalServerError, err.Error())
		return
	}
	response.Ok(c, gin.H{"list": rows, "total": len(rows), "dirty": m.dirty.Load()})
}

func (m *Module) handleBuild(c *gin.Context) {
	var req struct {
		Notes string `json:"notes"`
	}
	_ = c.ShouldBindJSON(&req)
	row, err := m.BuildSnapshot(c.Request.Context(), config.C.Snapshot.OutputDir, req.Notes)
	if err != nil {
		response.FailCode(c, http.StatusInternalServerError, err.Error())
		return
	}
	response.Ok(c, row)
}

// requireSyncAccess 守卫公开整库快照同步接口：默认关闭匿名拉取，仅放行合法客户端 Token、有效 HMAC-SHA256 签名，或显式开启公开开关。
func (m *Module) requireSyncAccess() gin.HandlerFunc {
	return func(c *gin.Context) {
		cfg := config.C.Snapshot
		if cfg.PublicDownloadEnabled {
			c.Next()
			return
		}
		if verifySyncToken(c, cfg.ClientToken) {
			c.Next()
			return
		}
		allowed, err := m.verifySyncHMAC(c, cfg.SigningSecret, time.Now())
		if err != nil {
			c.Header("Retry-After", "5")
			c.AbortWithStatusJSON(http.StatusServiceUnavailable, response.Result{
				Code: http.StatusServiceUnavailable,
				Msg:  "签名校验服务暂不可用，请稍后重试",
			})
			return
		}
		if allowed {
			c.Next()
			return
		}
		c.AbortWithStatusJSON(http.StatusForbidden, response.Result{
			Code: http.StatusForbidden,
			Msg:  "离线整库快照公开下载已关闭，请通过授权客户端签名或管理后台获取",
		})
	}
}

func verifySyncToken(c *gin.Context, expected string) bool {
	expected = strings.TrimSpace(expected)
	if expected == "" {
		return false
	}
	got := strings.TrimSpace(c.GetHeader(syncHeaderToken))
	if got == "" {
		auth := strings.TrimSpace(c.GetHeader("Authorization"))
		if len(auth) > 7 && strings.EqualFold(auth[:7], "Bearer ") {
			got = strings.TrimSpace(auth[7:])
		}
	}
	if len(got) != len(expected) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(got), []byte(expected)) == 1
}

// ComputeSyncSignature 生成客户端请求签名：hex(HMAC-SHA256(secret, METHOD\nPATH\nUNIX_TIMESTAMP))。
func ComputeSyncSignature(secret, method, reqPath, timestamp string) string {
	return ComputeSyncSignatureWithNonce(secret, method, reqPath, timestamp, "")
}

// ComputeSyncSignatureWithNonce 生成带可选 Nonce 的客户端请求签名，防止同秒内合法多请求或重放碰撞。
func ComputeSyncSignatureWithNonce(secret, method, reqPath, timestamp, nonce string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	payload := strings.ToUpper(strings.TrimSpace(method)) + "\n" + reqPath + "\n" + strings.TrimSpace(timestamp)
	if n := strings.TrimSpace(nonce); n != "" {
		payload += "\n" + n
	}
	mac.Write([]byte(payload))
	return hex.EncodeToString(mac.Sum(nil))
}

func (m *Module) verifySyncHMAC(c *gin.Context, secret string, now time.Time) (bool, error) {
	secret = strings.TrimSpace(secret)
	if secret == "" {
		return false, nil
	}
	tsRaw := strings.TrimSpace(c.GetHeader(syncHeaderTimestamp))
	nonceRaw := strings.TrimSpace(c.GetHeader(syncHeaderNonce))
	sigRaw := strings.ToLower(strings.TrimSpace(c.GetHeader(syncHeaderSignature)))
	if tsRaw == "" || sigRaw == "" || utf8.RuneCountInString(nonceRaw) > 128 {
		return false, nil
	}
	ts, err := strconv.ParseInt(tsRaw, 10, 64)
	if err != nil {
		return false, nil
	}
	if ts < now.Unix()-syncMaxClockSkewSec || ts > now.Unix()+syncMaxClockSkewSec {
		return false, nil
	}
	expected := ComputeSyncSignatureWithNonce(secret, c.Request.Method, c.Request.URL.Path, tsRaw, nonceRaw)
	if len(sigRaw) != len(expected) || subtle.ConstantTimeCompare([]byte(sigRaw), []byte(expected)) != 1 {
		return false, nil
	}
	// 防重放登记：同一 (METHOD, PATH, TIMESTAMP, NONCE, SIGNATURE) 在整个时钟偏差窗口内仅允许消费一次
	replayDigest := sha256.Sum256([]byte(
		strings.ToUpper(strings.TrimSpace(c.Request.Method)) + "\n" +
			c.Request.URL.Path + "\n" + tsRaw + "\n" + nonceRaw + "\n" + sigRaw,
	))
	return m.consumeSyncReplayKey(c.Request.Context(), hex.EncodeToString(replayDigest[:]))
}

func (m *Module) consumeSyncReplayKey(ctx context.Context, keyHex string) (bool, error) {
	ttl := time.Duration(syncMaxClockSkewSec*2+60) * time.Second
	if rds.Client == nil {
		return false, fmt.Errorf("sync replay store unavailable")
	}
	// Redis 是跨进程唯一消费账本。无法确认登记结果时拒绝放行，不能切换到空的本地账本。
	ok, err := rds.Client.SetNX(ctx, "terax:sync_replay:"+keyHex, "1", ttl).Result()
	if err != nil {
		return false, fmt.Errorf("sync replay registration failed: %w", err)
	}
	return ok, nil
}

func (m *Module) handleDownload(c *gin.Context) {
	ver := strings.TrimSpace(c.Param("version"))
	if ver == "" || utf8.RuneCountInString(ver) > 64 {
		response.FailCode(c, http.StatusBadRequest, "invalid snapshot version")
		return
	}
	var row SnapshotRow
	if err := m.db.WithContext(c.Request.Context()).Where("`version` = ?", ver).First(&row).Error; err != nil {
		response.FailCode(c, http.StatusNotFound, "snapshot version not found")
		return
	}
	outDir := config.C.Snapshot.OutputDir
	if outDir == "" {
		outDir = "../server_data/shared/snapshots"
	}
	baseName := filepath.Base(row.FileName)
	if baseName == "." || baseName == ".." || baseName == "" {
		response.FailCode(c, http.StatusNotFound, "snapshot file invalid")
		return
	}
	absDir, err := filepath.Abs(outDir)
	if err != nil {
		response.FailCode(c, http.StatusInternalServerError, "resolve snapshot dir failed")
		return
	}
	fullPath := filepath.Join(absDir, baseName)
	if !strings.HasPrefix(fullPath, absDir+string(filepath.Separator)) {
		response.FailCode(c, http.StatusForbidden, "invalid snapshot path")
		return
	}
	if _, err := os.Stat(fullPath); err != nil {
		response.FailCode(c, http.StatusNotFound, "snapshot file missing on disk")
		return
	}
	c.Header("X-Terax-Snapshot-SHA256", row.SHA256)
	c.FileAttachment(fullPath, baseName)
}
