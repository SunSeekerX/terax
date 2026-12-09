package sec_risk

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/klauspost/compress/zstd"
	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"

	"terax_server/internal/base"
	rds "terax_server/pkg/redis"
	"terax_server/pkg/ssrfguard"
	"terax_server/pkg/utils"
)

func (s *Service) runAuditSealerWorker() {
	defer s.wg.Done()
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-s.stopCh:
			return
		case <-ticker.C:
			if s.DB == nil {
				continue
			}
			run := func(ctx context.Context) error {
				_, _, _, err := base.SealSecurityAuditChain(ctx, s.DB, 500)
				return err
			}
			if s.RDB != nil {
				_ = rds.WithLock(context.Background(), s.RDB, KeyLeaderAuditSeal, TTLLeaderLock, run)
			} else {
				_ = run(context.Background())
			}
		}
	}
}

func (s *Service) runRustFSArchiverWorker() {
	defer s.wg.Done()
	ticker := time.NewTicker(60 * time.Second)
	defer ticker.Stop()
	var lastRun time.Time
	for {
		select {
		case <-s.stopCh:
			return
		case <-ticker.C:
			cfg := s.GetRustFSConfig()
			if !cfg.Enabled {
				continue
			}
			interval := cfg.BatchIntervalSec
			if interval < 60 {
				interval = 300
			}
			if !lastRun.IsZero() && time.Since(lastRun) < time.Duration(interval)*time.Second {
				continue
			}
			lastRun = time.Now()
			run := func(ctx context.Context) error {
				_, err := s.ArchiveAuditBatchToRustFS(ctx)
				return err
			}
			if s.RDB != nil {
				if err := rds.WithLock(context.Background(), s.RDB, KeyLeaderRustFSArchive, 90*time.Second, run); err != nil && !errors.Is(err, rds.ErrLockNotAcquired) {
					secLog.Errorf("[RustFSWORM] 归档失败: %v", err)
				}
			} else {
				if err := run(context.Background()); err != nil {
					secLog.Errorf("[RustFSWORM] 归档失败: %v", err)
				}
			}
		}
	}
}

func newRustFSClient(cfg RustFSWORMConfig) (*minio.Client, error) {
	ep := strings.TrimSpace(cfg.Endpoint)
	if ep == "" {
		return nil, errors.New("RustFS Endpoint 不能为空")
	}
	useSSL := cfg.UseSSL
	if strings.HasPrefix(ep, "https://") {
		useSSL = true
		if u, err := url.Parse(ep); err == nil && u.Host != "" {
			ep = u.Host
		}
	} else if strings.HasPrefix(ep, "http://") {
		useSSL = false
		if u, err := url.Parse(ep); err == nil && u.Host != "" {
			ep = u.Host
		}
	}
	region := strings.TrimSpace(cfg.Region)
	if region == "" {
		region = "us-east-1"
	}
	return minio.New(ep, &minio.Options{
		Creds:  credentials.NewStaticV4(strings.TrimSpace(cfg.AccessKey), strings.TrimSpace(cfg.SecretKey), ""),
		Secure: useSSL,
		Region: region,
		Transport: &http.Transport{
			DialContext:           ssrfguard.SSRFSafeDialContext,
			TLSHandshakeTimeout:   10 * time.Second,
			ResponseHeaderTimeout: 15 * time.Second,
		},
	})
}

// ArchiveAuditBatchToRustFS 先封链，再打包未归档的安全审计为 Zstd JSONL，以仅 PutObject 权限直传 RustFS WORM 桶
func (s *Service) ArchiveAuditBatchToRustFS(ctx context.Context) (*SecAuditCheckpoint, error) {
	if s.DB == nil {
		return nil, nil
	}
	cfg := s.GetRustFSConfig()
	if !cfg.Enabled {
		return nil, errors.New("RustFS 异地归档未启用")
	}
	if cfg.RetentionDays < 1 || cfg.RetentionDays > 3650 {
		return nil, errors.New("WORM 锁定期限必须为 1 至 3650 天")
	}
	if strings.TrimSpace(cfg.Bucket) == "" || strings.TrimSpace(cfg.AccessKey) == "" || strings.TrimSpace(cfg.SecretKey) == "" {
		return nil, errors.New("RustFS Bucket / AccessKey / SecretKey 未配置完整")
	}

	// 1. 先执行哈希链封链，确保每条归档记录均具连续 seq_no 与 HMAC 哈希
	if _, _, _, err := base.SealSecurityAuditChain(ctx, s.DB, 500); err != nil {
		return nil, fmt.Errorf("封链失败: %w", err)
	}

	batchMax := cfg.BatchMaxRows
	if batchMax <= 0 || batchMax > 2000 {
		batchMax = 500
	}
	var records []base.SecurityAuditRecord
	if err := s.DB.WithContext(ctx).
		Where("`seq_no` > 0 AND `shipped_at` IS NULL").
		Order("`seq_no` ASC").Limit(batchMax).Find(&records).Error; err != nil {
		return nil, err
	}
	if len(records) == 0 {
		return nil, nil
	}

	// 2. 序列化为 JSONL + Zstd 压缩并计算文件 SHA256
	var rawBuf bytes.Buffer
	enc := json.NewEncoder(&rawBuf)
	for _, rec := range records {
		if err := enc.Encode(rec); err != nil {
			return nil, err
		}
	}
	zw, err := zstd.NewWriter(nil, zstd.WithEncoderLevel(zstd.SpeedDefault))
	if err != nil {
		return nil, err
	}
	compressed := zw.EncodeAll(rawBuf.Bytes(), make([]byte, 0, rawBuf.Len()/3))
	_ = zw.Close()

	sum := sha256.Sum256(compressed)
	fileSHA := hex.EncodeToString(sum[:])

	firstSeq := records[0].SeqNo
	lastSeq := records[len(records)-1].SeqNo
	rootHash := records[len(records)-1].RecordHash
	now := time.Now().UTC()
	prefix := strings.Trim(strings.TrimSpace(cfg.Prefix), "/")
	if prefix == "" {
		prefix = "audit"
	}
	objectKey := fmt.Sprintf("%s/%04d/%02d/%02d/seq_%09d_%09d_%s.jsonl.zst",
		prefix, now.Year(), now.Month(), now.Day(), firstSeq, lastSeq, fileSHA[:12])

	client, err := newRustFSClient(cfg)
	if err != nil {
		return nil, err
	}

	putOpts := minio.PutObjectOptions{
		ContentType:    "application/zstd",
		SendContentMd5: true,
		UserMetadata: map[string]string{
			"start-seq":    fmt.Sprintf("%d", firstSeq),
			"end-seq":      fmt.Sprintf("%d", lastSeq),
			"record-count": fmt.Sprintf("%d", len(records)),
			"root-hash":    rootHash,
			"file-sha256":  fileSHA,
		},
	}
	var retentionUntil *time.Time
	if cfg.RetentionDays > 0 {
		t := now.AddDate(0, 0, cfg.RetentionDays)
		retentionUntil = &t
		// 严禁静默降级为无锁上传：要求桶已开启 Object Lock，并在 PutObject 显式附加 COMPLIANCE 锁定期限
		putOpts.RetainUntilDate = t
		putOpts.Mode = minio.Compliance
	}

	putCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	info, err := client.PutObject(putCtx, cfg.Bucket, objectKey, bytes.NewReader(compressed), int64(len(compressed)), putOpts)

	cp := SecAuditCheckpoint{
		Kind:           "batch",
		StartSeq:       firstSeq,
		EndSeq:         lastSeq,
		RecordCount:    uint32(len(records)),
		RootHash:       rootHash,
		FileSHA256:     fileSHA,
		ObjectKey:      objectKey,
		ObjectSize:     uint64(len(compressed)),
		RetentionUntil: retentionUntil,
		CreateTime:     now,
	}
	if err != nil {
		cp.Status = "failed"
		cp.ErrorMsg = utils.TruncateRunes(err.Error(), 480)
		_ = s.DB.WithContext(ctx).Create(&cp).Error
		base.PublishAdminNotification(ctx, s.DB, base.AdminNotificationInput{
			Source: "sec_risk", SourceLabel: "整站风控", Key: "worm_archive_failed", Level: "error",
			Title:       "异地 WORM 审计归档失败",
			Content:     fmt.Sprintf("向 RustFS 桶 %s 归档审计记录 #%d~#%d 失败：%s", cfg.Bucket, firstSeq, lastSeq, cp.ErrorMsg),
			ActionPath:  "/admin/security/center",
			ActionLabel: "检查归档配置",
		})
		return &cp, err
	}

	cp.ETag = strings.Trim(info.ETag, `"`)
	cp.Status = "shipped"
	cp.ShippedAt = &now
	if err := s.DB.WithContext(ctx).Create(&cp).Error; err != nil {
		return &cp, err
	}
	ids := make([]string, len(records))
	for i, r := range records {
		ids[i] = r.ID
	}
	_ = s.DB.WithContext(ctx).Model(&base.SecurityAuditRecord{}).Where("`id` IN ?", ids).Update("shipped_at", now).Error
	base.ResolveAdminNotification(ctx, s.DB, "sec_risk", "worm_archive_failed")
	s.notifySSE("worm_shipped")
	return &cp, nil
}

// TestRustFSConnection 测试只写子账号的连通性：写入极小探针并验证是否拒绝删除（确认 WORM/只写隔离生效）
func (s *Service) TestRustFSConnection(ctx context.Context, cfg RustFSWORMConfig) (map[string]interface{}, error) {
	if strings.TrimSpace(cfg.Bucket) == "" || strings.TrimSpace(cfg.AccessKey) == "" || strings.TrimSpace(cfg.SecretKey) == "" {
		return nil, errors.New("请填写完整的 RustFS Endpoint、Bucket、AccessKey 与 SecretKey")
	}
	client, err := newRustFSClient(cfg)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	prefix := strings.Trim(strings.TrimSpace(cfg.Prefix), "/")
	if prefix == "" {
		prefix = "audit"
	}
	probeKey := fmt.Sprintf("%s/probes/connectivity_%d.json", prefix, now.UnixMilli())
	payload, _ := json.Marshal(map[string]interface{}{
		"kind": "connectivity_probe", "timeUtc": now.Format(time.RFC3339), "bucket": cfg.Bucket,
	})
	testCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	info, err := client.PutObject(testCtx, cfg.Bucket, probeKey, bytes.NewReader(payload), int64(len(payload)), minio.PutObjectOptions{
		ContentType: "application/json",
	})
	if err != nil {
		return nil, fmt.Errorf("PutObject 写入失败: %w", err)
	}
	// 反向验证 DeleteObject 是否被拒绝（若成功删除则警告权限过大）
	delErr := client.RemoveObject(testCtx, cfg.Bucket, probeKey, minio.RemoveObjectOptions{})
	writeOnlyVerified := delErr != nil
	return map[string]interface{}{
		"connected":         true,
		"probeKey":          probeKey,
		"etag":              strings.Trim(info.ETag, `"`),
		"writeOnlyVerified": writeOnlyVerified,
		"deleteCheckMsg": map[bool]string{
			true:  "只写防删验证通过：当前凭据调用 DeleteObject 已被拒绝",
			false: "注意：当前凭据仍允许删除对象，请尽快切换为仅 PutObject 只写子账号并开启 Object Lock",
		}[writeOnlyVerified],
	}, nil
}
