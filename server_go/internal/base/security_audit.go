package base

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"terax_server/config"
	"terax_server/pkg/logger"
	"terax_server/pkg/response"
	"terax_server/pkg/utils"
)

const SecurityAuditRetentionDays = 90

func securityAuditRequestedChanges(body []byte) map[string]interface{} {
	var input map[string]interface{}
	_ = json.Unmarshal(body, &input)
	output := make(map[string]interface{})
	primitive := func(value interface{}) bool {
		switch value.(type) {
		case nil, string, float64, bool:
			return true
		}
		return false
	}
	for _, field := range []string{"userId", "userName", "nickName", "deptId", "email", "phonenumber", "sex", "status", "remark", "allowMultiSession", "roleId", "roleIds", "roleName", "roleKey", "roleSort", "dataScope", "menuCheckStrictly", "deptCheckStrictly", "menuIds", "deptIds", "userIds", "menuId", "menuName", "parentId", "orderNum", "path", "component", "isFrame", "isCache", "menuType", "visible", "perms", "icon"} {
		value, exists := input[field]
		if !exists {
			continue
		}
		valid := primitive(value)
		if values, ok := value.([]interface{}); ok {
			valid = true
			for _, child := range values {
				if !primitive(child) {
					valid = false
					break
				}
			}
		}
		if valid {
			output[field] = value
		}
	}
	for _, field := range []string{"password", "newPassword"} {
		if value, ok := input[field].(string); ok && value != "" {
			output["passwordChangeRequested"] = true
		}
	}
	return output
}

func (s *APIAccessService) persistSessionLifecycle(ctx context.Context, batch []APIAccessRow) {
	var records []SecurityAuditRecord
	for _, row := range batch {
		if row.Method != "WS" {
			continue
		}
		var detail struct {
			Action string `json:"action"`
		}
		if json.Unmarshal([]byte(row.AuditDetail), &detail) != nil || (detail.Action != "connected" && detail.Action != "closed") {
			continue
		}
		now := time.UnixMilli(row.Timestamp).UTC()
		records = append(records, SecurityAuditRecord{ID: row.EventID, EventTime: now, CompletedAt: &now,
			UserID: row.AdminUserID, UserName: row.AdminUserName, SessionID: row.AdminSessionID, TokenHash: row.AdminTokenHash,
			Action: "ws_" + detail.Action, Resource: "admin_session", Phase: "completed", Method: "WS", Path: row.Path,
			IP: row.IP, PeerIP: row.PeerIP, UserAgent: row.UserAgent, RequestID: row.ClientRequestID, Detail: row.AuditDetail})
	}
	if len(records) == 0 {
		return
	}
	if err := s.DB.WithContext(ctx).Create(&records).Error; err != nil {
		logger.L.Errorf("[SecurityAudit] WS会话事件保存失败 rows=%d: %+v", len(records), err)
	}
}

// SecurityAuditRecord 独立保留,不受普通操作/访问日志手动清空影响.
type SecurityAuditRecord struct {
	ID          string     `gorm:"column:id;size:36;primaryKey" json:"id"`
	SeqNo       uint64     `gorm:"column:seq_no;not null;default:0;index:idx_security_audit_seq" json:"seqNo"`
	Domain      string     `gorm:"column:domain;size:40;not null;default:legacy" json:"domain"`
	Severity    string     `gorm:"column:severity;size:16;not null;default:info" json:"severity"`
	PrevHash    string     `gorm:"column:prev_hash;size:64;not null;default:''" json:"prevHash"`
	RecordHash  string     `gorm:"column:record_hash;size:64;not null;default:''" json:"recordHash"`
	ShippedAt   *time.Time `gorm:"column:shipped_at;type:datetime(3)" json:"shippedAt"`
	EventTime   time.Time  `gorm:"column:event_time;type:datetime(3);not null;index:idx_security_audit_time" json:"eventTime"`
	UserID      uint64     `gorm:"column:user_id;not null" json:"userId"`
	UserName    string     `gorm:"column:user_name;size:200;not null" json:"userName"`
	SessionID   string     `gorm:"column:session_id;size:64;not null" json:"sessionId"`
	TokenHash   string     `gorm:"column:token_hash;size:64;not null" json:"tokenHash"`
	Action      string     `gorm:"column:action;size:80;not null" json:"action"`
	Resource    string     `gorm:"column:resource;size:80;not null" json:"resource"`
	Phase       string     `gorm:"column:phase;size:16;not null" json:"phase"`
	Method      string     `gorm:"column:method;size:16;not null" json:"method"`
	Path        string     `gorm:"column:path;size:1024;not null" json:"path"`
	IP          string     `gorm:"column:ip;size:128;not null" json:"ip"`
	PeerIP      string     `gorm:"column:peer_ip;size:128;not null" json:"peerIp"`
	UserAgent   string     `gorm:"column:user_agent;type:text;not null" json:"userAgent"`
	RequestID   string     `gorm:"column:request_id;size:128;not null" json:"requestId"`
	Detail      string     `gorm:"column:detail;type:mediumtext;not null" json:"detail"`
	CompletedAt *time.Time `gorm:"column:completed_at;type:datetime(3)" json:"completedAt"`
}

func (SecurityAuditRecord) TableName() string { return "mon_security_audit" }

type AuditChainHead struct {
	ID         uint8     `gorm:"column:id;primaryKey"`
	LastSeqNo  uint64    `gorm:"column:last_seq_no;not null;default:0"`
	LastHash   string    `gorm:"column:last_hash;size:64;not null;default:''"`
	UpdateTime time.Time `gorm:"column:update_time;type:datetime(3);not null"`
}

func (AuditChainHead) TableName() string { return "sec_audit_chain_head" }

const AuditChainGenesisHash = "0000000000000000000000000000000000000000000000000000000000000000"

// ClassifySecurityAuditDomain 将操作按全站 8 大安全域与严重级别归类
func ClassifySecurityAuditDomain(method, path, resource string) (string, string) {
	p := apiAccessPath(path, config.C.App.APIPrefix)
	r := strings.ToLower(strings.TrimSpace(resource))
	switch {
	case strings.HasPrefix(p, "/sec-risk/audit") || strings.Contains(r, "audit_chain") || strings.Contains(r, "worm"):
		return "audit_integrity", "high"
	case strings.HasPrefix(p, "/sec-risk/"):
		if strings.Contains(p, "/circuit-breaker") || strings.Contains(p, "/clear") {
			return "risk_action", "high"
		}
		if strings.Contains(p, "/config") || strings.Contains(p, "/rules") || strings.Contains(p, "/honeypots") {
			return "rbac_config", "medium"
		}
		return "risk_action", "medium"
	case strings.HasPrefix(p, "/monitor/database/data") || strings.HasPrefix(p, "/monitor/redis_memory/key") || strings.HasPrefix(p, "/monitor/cache/"):
		return "sensitive_read", "high"
	case strings.HasPrefix(p, "/terax/admin"):
		if strings.Contains(p, "/delete") || method == "DELETE" {
			return "catalog_admin", "high"
		}
		return "catalog_admin", "medium"
	case p == "/login" || p == "/logout" || strings.HasPrefix(p, "/oidc/") || strings.HasPrefix(p, "/monitor/online") || r == "admin_session":
		if strings.Contains(r, "failed") {
			return "auth_session", "medium"
		}
		return "auth_session", "info"
	case strings.HasPrefix(p, "/system/user") || strings.HasPrefix(p, "/system/role") || strings.HasPrefix(p, "/system/menu") ||
		strings.HasPrefix(p, "/system/config") || strings.HasPrefix(p, "/monitor/operlog") ||
		strings.HasPrefix(p, "/monitor/logininfor") || strings.HasPrefix(p, "/monitor/api-access/logs"):
		return "rbac_config", "high"
	default:
		return "rbac_config", "info"
	}
}

// ComputeSecurityAuditHash 计算单条审计记录的 HMAC-SHA256 链式防篡改哈希（全字段覆盖，Go/Nest 逐字节一致）
func ComputeSecurityAuditHash(hmacKey string, rec SecurityAuditRecord) string {
	var completedMs int64
	if rec.CompletedAt != nil {
		completedMs = rec.CompletedAt.UTC().UnixMilli()
	}
	mac := hmac.New(sha256.New, []byte(hmacKey))
	canonical := fmt.Sprintf("%d|%s|%s|%d|%d|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%d|%s",
		rec.SeqNo, rec.PrevHash, rec.ID, rec.EventTime.UTC().UnixMilli(),
		rec.UserID, rec.UserName, rec.SessionID, rec.TokenHash,
		rec.Action, rec.Resource, rec.Domain, rec.Severity, rec.Phase,
		rec.Method, rec.Path, rec.IP, rec.PeerIP, rec.UserAgent, rec.RequestID,
		completedMs, rec.Detail)
	_, _ = mac.Write([]byte(canonical))
	return hex.EncodeToString(mac.Sum(nil))
}

const staleAbandonedAuditAge = 2 * time.Hour

// SealSecurityAuditChain 顺序为已终态且 seq_no=0 的审计记录分配单调序号与 HMAC 哈希链。
// 严禁对仍在执行中的 started 记录封链；超过 2 小时未收尾的孤儿 started 记录先原子转成 abandoned 再封链。
func SealSecurityAuditChain(ctx context.Context, db *gorm.DB, limit int) (int, uint64, string, error) {
	if db == nil {
		return 0, 0, "", nil
	}
	if limit <= 0 || limit > 1000 {
		limit = 500
	}
	hmacKey := config.SecAuditHMACKey()
	var sealed int
	var lastSeq uint64
	var lastHash string
	err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var head AuditChainHead
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("`id` = 1").First(&head).Error; err != nil {
			if err == gorm.ErrRecordNotFound {
				head = AuditChainHead{ID: 1, LastSeqNo: 0, LastHash: AuditChainGenesisHash, UpdateTime: time.Now().UTC().Truncate(time.Millisecond)}
				if createErr := tx.Create(&head).Error; createErr != nil {
					return createErr
				}
			} else {
				return err
			}
		}
		if head.LastHash == "" {
			head.LastHash = AuditChainGenesisHash
		}
		now := time.Now().UTC().Truncate(time.Millisecond)
		abandonedCutoff := now.Add(-staleAbandonedAuditAge)
		// 先将超过 2 小时仍停留在 started 的孤儿记录转为不可变终态 abandoned，避免正常长操作被过早封链后改写破链
		if err := tx.Model(&SecurityAuditRecord{}).
			Where("`seq_no` = 0 AND `phase` = 'started' AND `event_time` < ?", abandonedCutoff).
			Updates(map[string]interface{}{
				"phase":        "abandoned",
				"completed_at": now,
			}).Error; err != nil {
			return err
		}
		var pending []SecurityAuditRecord
		if err := tx.Where("`seq_no` = 0 AND `phase` <> 'started'").
			Order("`event_time` ASC, `id` ASC").Limit(limit).Find(&pending).Error; err != nil {
			return err
		}
		if len(pending) == 0 {
			lastSeq, lastHash = head.LastSeqNo, head.LastHash
			return nil
		}
		seq := head.LastSeqNo
		prev := head.LastHash
		for i := range pending {
			seq++
			pending[i].SeqNo = seq
			pending[i].PrevHash = prev
			if pending[i].Domain == "" || pending[i].Domain == "legacy" {
				d, sev := ClassifySecurityAuditDomain(pending[i].Method, pending[i].Path, pending[i].Resource)
				pending[i].Domain = d
				if pending[i].Severity == "" || pending[i].Severity == "info" {
					pending[i].Severity = sev
				}
			}
			hash := ComputeSecurityAuditHash(hmacKey, pending[i])
			pending[i].RecordHash = hash
			res := tx.Model(&SecurityAuditRecord{}).Where("`id` = ? AND `seq_no` = 0 AND `phase` <> 'started'", pending[i].ID).
				Updates(map[string]interface{}{
					"seq_no":      seq,
					"domain":      pending[i].Domain,
					"severity":    pending[i].Severity,
					"prev_hash":   prev,
					"record_hash": hash,
				})
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected != 1 {
				seq--
				continue
			}
			prev = hash
			sealed++
		}
		if sealed > 0 {
			if err := tx.Model(&AuditChainHead{}).Where("`id` = 1").Updates(map[string]interface{}{
				"last_seq_no": seq,
				"last_hash":   prev,
				"update_time": now,
			}).Error; err != nil {
				return err
			}
		}
		lastSeq, lastHash = seq, prev
		return nil
	})
	return sealed, lastSeq, lastHash, err
}

type SecurityAuditChainVerifyResult struct {
	Valid         bool     `json:"valid"`
	CheckedCount  int      `json:"checkedCount"`
	UnsealedCount int64    `json:"unsealedCount"`
	FirstSeq      uint64   `json:"firstSeq"`
	LastSeq       uint64   `json:"lastSeq"`
	HeadSeq       uint64   `json:"headSeq"`
	CheckpointSeq uint64   `json:"checkpointSeq"`
	BrokenSeqs    []uint64 `json:"brokenSeqs"`
	Message       string   `json:"message"`
}

// VerifySecurityAuditChain 分批全量校验指定序号区间（默认全链）的防篡改哈希链连续性、HMAC 完整性以及链头/WORM 检查点尾部一致性
func VerifySecurityAuditChain(ctx context.Context, db *gorm.DB, startSeq, endSeq uint64) (*SecurityAuditChainVerifyResult, error) {
	result := &SecurityAuditChainVerifyResult{Valid: true, BrokenSeqs: make([]uint64, 0)}
	if db == nil {
		result.Message = "数据库未初始化"
		return result, nil
	}
	// 先分批封链所有已终态待封链记录（上限 20 轮防止单次请求过长）
	for round := 0; round < 20; round++ {
		sealed, _, _, err := SealSecurityAuditChain(ctx, db, 500)
		if err != nil {
			return nil, err
		}
		if sealed < 500 {
			break
		}
	}
	_ = db.WithContext(ctx).Model(&SecurityAuditRecord{}).Where("`seq_no` = 0").Count(&result.UnsealedCount).Error

	var head AuditChainHead
	hasHead := db.WithContext(ctx).Where("`id` = 1").First(&head).Error == nil
	if hasHead {
		result.HeadSeq = head.LastSeqNo
	}
	var latestCP struct {
		EndSeq   uint64 `gorm:"column:end_seq"`
		RootHash string `gorm:"column:root_hash"`
	}
	hasCP := db.WithContext(ctx).Table("sec_audit_checkpoint").
		Select("`end_seq`, `root_hash`").
		Where("`status` = 'shipped'").
		Order("`end_seq` DESC").Limit(1).Take(&latestCP).Error == nil
	if hasCP {
		result.CheckpointSeq = latestCP.EndSeq
	}

	verifyKeys := config.SecAuditHMACVerifyKeys()
	primaryKey := verifyKeys[0]
	legacyKey := ""
	if len(verifyKeys) > 1 {
		legacyKey = verifyKeys[1]
	}
	// 单调升级守卫：一旦审计链中出现由新版主密钥封链的记录，后续记录禁止回退至旧版兼容派生键
	seenPrimaryKey := false
	const batchSize = 2000
	var cursor uint64
	if startSeq > 1 {
		cursor = startSeq - 1
	}
	var expectedSeq uint64
	var expectedPrev string
	var lastHash string
	checkpointChecked := false
	checkpointValid := false
	tailIssues := make([]string, 0, 2)

	appendBroken := func(seq uint64) {
		result.Valid = false
		if len(result.BrokenSeqs) < 50 {
			result.BrokenSeqs = append(result.BrokenSeqs, seq)
		}
	}

	for {
		q := db.WithContext(ctx).Model(&SecurityAuditRecord{}).Where("`seq_no` > ?", cursor)
		if endSeq > 0 {
			q = q.Where("`seq_no` <= ?", endSeq)
		}
		var batch []SecurityAuditRecord
		if err := q.Order("`seq_no` ASC").Limit(batchSize).Find(&batch).Error; err != nil {
			return nil, err
		}
		if len(batch) == 0 {
			break
		}
		if result.CheckedCount == 0 {
			result.FirstSeq = batch[0].SeqNo
			if startSeq > 0 && batch[0].SeqNo != startSeq {
				appendBroken(startSeq)
			}
			if batch[0].SeqNo == 1 {
				expectedPrev = AuditChainGenesisHash
				expectedSeq = 1
			} else {
				var prior SecurityAuditRecord
				scanBefore := batch[0].SeqNo
				if err := db.WithContext(ctx).Where("`seq_no` = ?", batch[0].SeqNo-1).First(&prior).Error; err == nil {
					expectedPrev = prior.RecordHash
					expectedSeq = batch[0].SeqNo
					if prior.RecordHash == ComputeSecurityAuditHash(primaryKey, prior) {
						seenPrimaryKey = true
					}
					scanBefore = batch[0].SeqNo - 1
				} else {
					expectedPrev = batch[0].PrevHash
					expectedSeq = batch[0].SeqNo
				}
				if legacyKey != "" && !seenPrimaryKey && scanBefore > 1 {
					earlierPrimary, err := hasEarlierPrimaryKeyRecord(ctx, db, scanBefore, primaryKey)
					if err != nil {
						return nil, err
					}
					if earlierPrimary {
						seenPrimaryKey = true
					}
				}
			}
		}
		for _, rec := range batch {
			result.CheckedCount++
			matched := false
			if rec.RecordHash == ComputeSecurityAuditHash(primaryKey, rec) {
				matched = true
				seenPrimaryKey = true
			} else if !seenPrimaryKey && legacyKey != "" && rec.RecordHash == ComputeSecurityAuditHash(legacyKey, rec) {
				matched = true
			}
			if rec.SeqNo != expectedSeq || rec.PrevHash != expectedPrev || !matched {
				appendBroken(rec.SeqNo)
			}
			if hasCP && latestCP.EndSeq > 0 && rec.SeqNo == latestCP.EndSeq {
				checkpointChecked = true
				checkpointValid = rec.RecordHash == latestCP.RootHash
				if !checkpointValid {
					appendBroken(rec.SeqNo)
					tailIssues = append(tailIssues, fmt.Sprintf("WORM 检查点 #%d 根哈希不匹配", latestCP.EndSeq))
				}
			}
			expectedSeq = rec.SeqNo + 1
			expectedPrev = rec.RecordHash
			result.LastSeq = rec.SeqNo
			lastHash = rec.RecordHash
			cursor = rec.SeqNo
		}
		if len(batch) < batchSize {
			break
		}
	}

	if result.CheckedCount == 0 {
		if hasHead && head.LastSeqNo > 0 && (startSeq == 0 || startSeq <= head.LastSeqNo) {
			appendBroken(head.LastSeqNo)
			result.Message = fmt.Sprintf("警告：链头期望已封链至 #%d，但数据库中未查到对应记录，疑似审计表被删行或清空", head.LastSeqNo)
			return result, nil
		}
		if hasCP && latestCP.EndSeq > 0 && (startSeq == 0 || startSeq <= latestCP.EndSeq) {
			appendBroken(latestCP.EndSeq)
			result.Message = fmt.Sprintf("警告：已归档 WORM 检查点 #%d 对应记录在数据库中缺失，疑似审计表被篡改或清空", latestCP.EndSeq)
			return result, nil
		}
		result.Message = "当前范围内暂无已封链审计记录"
		return result, nil
	}

	// 校验尾部是否与链头一致（防止删除尾部记录逃避校验）
	if endSeq == 0 && hasHead && head.LastSeqNo > 0 {
		if result.LastSeq != head.LastSeqNo || lastHash != head.LastHash {
			appendBroken(head.LastSeqNo)
			tailIssues = append(tailIssues, fmt.Sprintf("链尾与链头不匹配（实测 #%d，链头期望 #%d）", result.LastSeq, head.LastSeqNo))
		}
	}
	// 校验最新已归档 WORM 检查点（防止同时删除链尾并回滚链头）
	if hasCP && latestCP.EndSeq > 0 && latestCP.EndSeq >= result.FirstSeq && (endSeq == 0 || latestCP.EndSeq <= endSeq) {
		if !checkpointChecked {
			appendBroken(latestCP.EndSeq)
			tailIssues = append(tailIssues, fmt.Sprintf("已归档 WORM 检查点 #%d 缺失（疑似尾部删行）", latestCP.EndSeq))
		}
	}

	if result.Valid {
		result.Message = fmt.Sprintf("校验通过：已全量验证 %d 条审计链记录（#%d ~ #%d），链头与 WORM 检查点均一致", result.CheckedCount, result.FirstSeq, result.LastSeq)
	} else if len(tailIssues) > 0 {
		result.Message = fmt.Sprintf("警告：检测到哈希链异常（%s；共 %d 处异常）", strings.Join(tailIssues, "；"), len(result.BrokenSeqs))
	} else {
		result.Message = fmt.Sprintf("警告：检测到 %d 处哈希链断裂或内容篡改（首个异常序号 #%d）", len(result.BrokenSeqs), result.BrokenSeqs[0])
	}
	return result, nil
}

// hasEarlierPrimaryKeyRecord 在区间校验（startSeq > 1）且紧邻前驱并非新版主密钥签名时，
// 按批回溯扫描更早的已封链记录，防止攻击者在早先已升级新版主密钥后又回退到旧版兼容键而逃过区间校验。
func hasEarlierPrimaryKeyRecord(ctx context.Context, db *gorm.DB, beforeSeq uint64, primaryKey string) (bool, error) {
	if beforeSeq <= 1 {
		return false, nil
	}
	const scanBatch = 2000
	upper := beforeSeq
	for upper > 1 {
		var rows []SecurityAuditRecord
		if err := db.WithContext(ctx).Model(&SecurityAuditRecord{}).
			Where("`seq_no` > 0 AND `seq_no` < ?", upper).
			Order("`seq_no` DESC").
			Limit(scanBatch).
			Find(&rows).Error; err != nil {
			return false, err
		}
		if len(rows) == 0 {
			return false, nil
		}
		for _, r := range rows {
			if r.RecordHash == ComputeSecurityAuditHash(primaryKey, r) {
				return true, nil
			}
		}
		upper = rows[len(rows)-1].SeqNo
		if len(rows) < scanBatch {
			return false, nil
		}
	}
	return false, nil
}

// RecordSecurityAuditEvent 写入单次即完成的安全审计记录（供风控封禁、高敏读、资金/卡密反欺诈调用）
func RecordSecurityAuditEvent(ctx context.Context, db *gorm.DB, source APIAccessRow, domain, severity, action, resource, phase string, detail interface{}) error {
	if db == nil {
		return nil
	}
	encoded, err := json.Marshal(detail)
	if err != nil {
		return err
	}
	if domain == "" {
		domain, _ = ClassifySecurityAuditDomain(source.Method, source.Path, resource)
	}
	if severity == "" {
		_, severity = ClassifySecurityAuditDomain(source.Method, source.Path, resource)
	}
	if phase == "" {
		phase = "completed"
	}
	now := time.Now().UTC()
	rec := SecurityAuditRecord{
		ID: uuid.NewString(), Domain: domain, Severity: severity,
		EventTime: now, CompletedAt: &now,
		UserID: source.AdminUserID, UserName: source.AdminUserName,
		SessionID: source.AdminSessionID, TokenHash: source.AdminTokenHash,
		Action: action, Resource: resource, Phase: phase,
		Method: source.Method, Path: source.Path,
		IP: source.IP, PeerIP: source.PeerIP,
		UserAgent: source.UserAgent, RequestID: source.ClientRequestID,
		Detail: string(encoded),
	}
	return db.WithContext(ctx).Create(&rec).Error
}

// SecurityAuditReadMiddleware 为极高敏只读接口（DB原始表浏览、Redis原文读取、TOTP保险库、卡密导出）强制落 Fail-Closed 审计
func SecurityAuditReadMiddleware(db *gorm.DB, domain, action, resource, severity string) gin.HandlerFunc {
	return func(c *gin.Context) {
		detail := map[string]interface{}{
			"query":  utils.ScrubQueryString(c.Request.URL.RawQuery),
			"params": c.Params,
		}
		audit, err := BeginRequestSecurityAuditWithMeta(c, db, domain, severity, action, resource, detail)
		if err != nil {
			logger.L.Errorf("[SecurityAudit] 高敏读取审计不可用,拒绝访问 path=%s: %+v", c.Request.URL.Path, err)
			response.ServiceUnavailable(c, "安全审计暂不可用,操作未执行")
			c.Abort()
			return
		}
		c.Next()
		phase := "completed"
		if c.Writer.Status() >= 400 {
			phase = "failed"
		}
		detail["httpStatus"] = c.Writer.Status()
		if err := audit.Finish(c.Request.Context(), phase, detail); err != nil {
			logger.L.Errorf("[SecurityAudit] 高敏读取结果审计未确认 id=%s: %+v", audit.Record.ID, err)
		}
	}
}

type SecurityAuditOperation struct {
	db     *gorm.DB
	Record SecurityAuditRecord
}

// BeginSecurityAudit 先持久记录意图;失败时调用方不得执行关键操作.
func BeginSecurityAudit(ctx context.Context, db *gorm.DB, source APIAccessRow, action, resource string, detail interface{}) (*SecurityAuditOperation, error) {
	domain, severity := ClassifySecurityAuditDomain(source.Method, source.Path, resource)
	return BeginSecurityAuditWithMeta(ctx, db, source, domain, severity, action, resource, detail)
}

func BeginSecurityAuditWithMeta(ctx context.Context, db *gorm.DB, source APIAccessRow, domain, severity, action, resource string, detail interface{}) (*SecurityAuditOperation, error) {
	encoded, err := json.Marshal(detail)
	if err != nil {
		return nil, fmt.Errorf("安全审计编码失败: %w", err)
	}
	if domain == "" {
		domain, _ = ClassifySecurityAuditDomain(source.Method, source.Path, resource)
	}
	if severity == "" {
		_, severity = ClassifySecurityAuditDomain(source.Method, source.Path, resource)
	}
	record := SecurityAuditRecord{ID: uuid.NewString(), Domain: domain, Severity: severity, EventTime: time.Now().UTC().Truncate(time.Millisecond), UserID: source.AdminUserID,
		UserName: source.AdminUserName, SessionID: source.AdminSessionID, TokenHash: source.AdminTokenHash,
		Action: action, Resource: resource, Phase: "started", Method: source.Method, Path: source.Path,
		IP: source.IP, PeerIP: source.PeerIP, UserAgent: source.UserAgent, RequestID: source.ClientRequestID, Detail: string(encoded)}
	if err := db.WithContext(ctx).Create(&record).Error; err != nil {
		return nil, fmt.Errorf("安全审计保存失败,操作未执行: %w", err)
	}
	return &SecurityAuditOperation{db: db, Record: record}, nil
}

func BeginRequestSecurityAudit(c *gin.Context, db *gorm.DB, action, resource string, detail interface{}) (*SecurityAuditOperation, error) {
	row := APIAccessRow{Method: c.Request.Method, Path: c.Request.URL.Path, IP: c.ClientIP(),
		UserAgent: c.Request.UserAgent(), ClientRequestID: c.GetHeader("X-Client-Request-Id")}
	populateAPIAccessAudit(c, &row)
	return BeginSecurityAudit(c.Request.Context(), db, row, action, resource, detail)
}

func BeginRequestSecurityAuditWithMeta(c *gin.Context, db *gorm.DB, domain, severity, action, resource string, detail interface{}) (*SecurityAuditOperation, error) {
	row := APIAccessRow{Method: c.Request.Method, Path: c.Request.URL.Path, IP: c.ClientIP(),
		UserAgent: c.Request.UserAgent(), ClientRequestID: c.GetHeader("X-Client-Request-Id")}
	populateAPIAccessAudit(c, &row)
	return BeginSecurityAuditWithMeta(c.Request.Context(), db, row, domain, severity, action, resource, detail)
}

// Finish 只更新未封链记录（seq_no = 0）；若记录已封链（例如超 2h 被标为 abandoned），严禁覆写原行，改为追加一条补偿终态记录以保持哈希链完整。
func (s *SecurityAuditOperation) Finish(ctx context.Context, phase string, detail interface{}) error {
	encoded, err := json.Marshal(detail)
	if err != nil {
		return err
	}
	now := time.Now().UTC().Truncate(time.Millisecond)
	updates := map[string]interface{}{"phase": phase, "detail": string(encoded)}
	if phase != "started" {
		updates["completed_at"] = now
	}
	result := s.db.WithContext(ctx).Model(&SecurityAuditRecord{}).Where("`id` = ? AND `seq_no` = 0", s.Record.ID).Updates(updates)
	if result.Error != nil {
		return fmt.Errorf("安全审计结果未确认: %w", result.Error)
	}
	if result.RowsAffected == 1 {
		return nil
	}
	var existing SecurityAuditRecord
	if err := s.db.WithContext(ctx).Where("`id` = ?", s.Record.ID).First(&existing).Error; err != nil {
		return fmt.Errorf("安全审计记录缺失")
	}
	if existing.SeqNo == 0 {
		return fmt.Errorf("安全审计记录更新冲突")
	}
	if phase == "started" {
		return nil
	}
	// 原记录已被封链（极长操作超时后完成），追加一条新的补偿终态记录，绝不篡改已封链记录
	compPayload, _ := json.Marshal(map[string]interface{}{
		"originalAuditId": existing.ID,
		"originalSeqNo":   existing.SeqNo,
		"lateFinish":      true,
		"detail":          json.RawMessage(encoded),
	})
	comp := SecurityAuditRecord{
		ID: uuid.NewString(), Domain: existing.Domain, Severity: existing.Severity,
		EventTime: now, CompletedAt: &now,
		UserID: existing.UserID, UserName: existing.UserName,
		SessionID: existing.SessionID, TokenHash: existing.TokenHash,
		Action: existing.Action + "_late_finish", Resource: existing.Resource, Phase: phase,
		Method: existing.Method, Path: existing.Path,
		IP: existing.IP, PeerIP: existing.PeerIP,
		UserAgent: existing.UserAgent, RequestID: existing.RequestID,
		Detail: string(compPayload),
	}
	if err := s.db.WithContext(ctx).Create(&comp).Error; err != nil {
		return fmt.Errorf("安全审计补偿记录保存失败: %w", err)
	}
	return nil
}

// EnrichRequestSecurityAudit 在业务变更前丰富当前请求已打开的 Fail-Closed 安全审计元数据（未打开则 Fail-Closed 新建）。
// 仅在 phase='started' 阶段更新元数据，不提前写入 completed；若审计写入失败直接返回错误阻断业务变更。
func EnrichRequestSecurityAudit(c *gin.Context, db *gorm.DB, domain, severity, action, resource string, detail map[string]interface{}) error {
	if db == nil {
		return fmt.Errorf("安全审计数据库未初始化")
	}
	if value, exists := c.Get("security_audit_operation"); exists {
		if op, ok := value.(*SecurityAuditOperation); ok && op != nil {
			c.Set("security_audit_enriched_detail", detail)
			encoded, err := json.Marshal(detail)
			if err != nil {
				return err
			}
			updates := map[string]interface{}{
				"domain":   domain,
				"severity": severity,
				"action":   action,
				"resource": resource,
				"detail":   string(encoded),
			}
			res := db.WithContext(c.Request.Context()).Model(&SecurityAuditRecord{}).
				Where("`id` = ? AND `seq_no` = 0", op.Record.ID).Updates(updates)
			if res.Error != nil {
				return fmt.Errorf("安全审计记录更新失败: %w", res.Error)
			}
			if res.RowsAffected == 1 {
				op.Record.Domain = domain
				op.Record.Severity = severity
				op.Record.Action = action
				op.Record.Resource = resource
			}
			return nil
		}
	}
	// 无外层中间件时（例如直接单元测试调用），Fail-Closed 新建 started 记录并在 context 中挂起
	op, err := BeginRequestSecurityAuditWithMeta(c, db, domain, severity, action, resource, detail)
	if err != nil {
		return err
	}
	c.Set("security_audit_operation", op)
	c.Set("security_audit_enriched_detail", detail)
	return nil
}

// SecurityAuditWriteMiddleware 统一挂载于 auth 路由组，确保关键写操作（含硬件目录管理、风控配置、RBAC、会话安全）
// 全部经由 Fail-Closed 审计进入 mon_security_audit 与 HMAC/WORM 链路，与 NestJS OperationLogInterceptor 逐域对齐。
func SecurityAuditWriteMiddleware(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		path := apiAccessPath(c.Request.URL.Path, config.C.App.APIPrefix)
		if !securityOperation(c.Request.Method, path) {
			c.Next()
			return
		}
		bestEffort := strings.HasPrefix(path, "/monitor/online/") && c.Request.Method == "DELETE"
		// 读取并还原非 multipart 请求体
		multipart := strings.HasPrefix(strings.ToLower(c.GetHeader("Content-Type")), "multipart/form-data")
		var bodyBytes []byte
		if !multipart && c.Request.Body != nil {
			var err error
			bodyBytes, err = io.ReadAll(io.LimitReader(c.Request.Body, maxAuditRequestBodyBytes+1))
			if err != nil {
				logger.L.Errorf("[SecurityAudit] 读取请求体失败 url=%s method=%s err=%v", c.Request.URL.Path, c.Request.Method, err)
				bodyBytes = nil
			} else if int64(len(bodyBytes)) > maxAuditRequestBodyBytes {
				response.FailStatus(c, 413, 413, "请求体超出大小限制")
				c.Abort()
				return
			}
			c.Request.Body = io.NopCloser(bytes.NewReader(bodyBytes))
		}
		resource, permissionIDs := permissionAuditTargets(c, bodyBytes, nil)
		requestedChanges := securityAuditRequestedChanges(bodyBytes)
		c.Set("security_audit_requested_changes", requestedChanges)

		var permissionBefore *permissionAuditSnapshot
		if resource != "" && !bestEffort {
			var err error
			permissionBefore, err = permissionSnapshot(c.Request.Context(), db, resource, permissionIDs)
			if err != nil {
				logger.L.Errorf("[SecurityAudit] 权限变更前快照读取失败: %+v", err)
				response.ServiceUnavailable(c, "安全审计暂不可用,操作未执行")
				c.Abort()
				return
			}
		}

		action := "write_" + strings.ToLower(c.Request.Method)
		resLabel := resource
		if resLabel == "" {
			resLabel = path
		}
		initDetail := map[string]interface{}{
			"path":             path,
			"before":           permissionBefore,
			"requestedChanges": requestedChanges,
		}
		security, err := BeginRequestSecurityAudit(c, db, action, resLabel, initDetail)
		if err != nil {
			if bestEffort {
				logger.L.Errorf("[SecurityAudit] 强退审计不可用,继续撤销访问: %+v", err)
			} else {
				logger.L.Errorf("[SecurityAudit] 关键写操作审计不可用,拒绝执行 path=%s: %+v", path, err)
				response.ServiceUnavailable(c, "安全审计暂不可用,操作未执行")
				c.Abort()
				return
			}
		}
		if security != nil {
			c.Set("security_audit_operation", security)
			c.Set("security_audit_middleware_active", true)
		}

		capture := &responseCapture{body: &bytes.Buffer{}, ResponseWriter: c.Writer, hold: security != nil && !bestEffort}
		c.Writer = capture
		c.Next()

		if security == nil {
			return
		}
		phase := "completed"
		if code, exists := c.Get(response.APIAccessBusinessCodeKey); c.Writer.Status() >= 400 || (exists && code.(int) != 200) {
			phase = "failed"
		}
		detail := map[string]interface{}{
			"httpStatus":       c.Writer.Status(),
			"requestedChanges": requestedChanges,
		}
		if title := c.GetString("security_audit_operlog_title"); title != "" {
			detail["title"] = title
		}
		if bt := c.GetString("security_audit_operlog_business_type"); bt != "" {
			detail["businessType"] = bt
		}
		if enriched, ok := c.Get("security_audit_enriched_detail"); ok && enriched != nil {
			detail["ledger"] = enriched
		}
		if permissionBefore != nil {
			_, targetIDs := permissionAuditTargets(c, bodyBytes, capture.body.Bytes())
			after, err := permissionSnapshot(c.Request.Context(), db, resource, targetIDs)
			if err != nil {
				phase = "unknown"
				logger.L.Errorf("[SecurityAudit] 权限变更后快照读取失败: %+v", err)
			}
			detail["before"], detail["after"] = permissionBefore, after
			SetAPIAccessAuditDetail(c, map[string]interface{}{"action": "permission_changed", "resource": resource, "targetIds": targetIDs, "before": permissionBefore, "after": after})
		}
		raw := c.GetString("security_audit_detail_full")
		if raw == "" {
			raw = c.GetString(apiAccessAuditDetailKey)
		}
		if raw != "" {
			detail["operation"] = json.RawMessage(raw)
			var snapshot struct {
				After struct {
					State string `json:"state"`
				} `json:"after"`
			}
			if json.Unmarshal([]byte(raw), &snapshot) == nil && snapshot.After.State == "unknown" && phase == "completed" {
				phase = "unknown"
			}
		}
		if err := security.Finish(c.Request.Context(), phase, detail); err != nil {
			logger.L.Errorf("[SecurityAudit] 关键操作结果未确认 id=%s: %+v", security.Record.ID, err)
			if !bestEffort {
				c.Writer = capture.ResponseWriter
				c.Header("Content-Type", "")
				c.Header("Content-Length", "")
				c.Header("Content-Disposition", "")
				response.ServiceUnavailable(c, "操作结果未能完成审计,请刷新核对后再操作")
				c.Abort()
				return
			}
		}
		if phase == "unknown" {
			c.Writer = capture.ResponseWriter
			c.Header("Content-Type", "")
			c.Header("Content-Length", "")
			c.Header("Content-Disposition", "")
			response.ServiceUnavailable(c, "操作结果尚未确认,请刷新核对后再操作")
			c.Abort()
			return
		}
		if capture.hold {
			capture.hold = false
			if _, err := capture.ResponseWriter.Write(capture.body.Bytes()); err != nil {
				logger.L.Errorf("[SecurityAudit] 响应交付失败 id=%s: %+v", security.Record.ID, err)
			}
		}
	}
}

func PrepareRequestSecurityAudit(c *gin.Context, detail interface{}) error {
	if value, exists := c.Get("security_audit_operation"); exists {
		return value.(*SecurityAuditOperation).Finish(c.Request.Context(), "started", detail)
	}
	return nil
}

func (s *AuthService) beginLoginSecurityAudit(ctx context.Context, user SysUser, sessionID, token, method, ip, userAgent string) (*SecurityAuditOperation, error) {
	row, _ := ctx.Value(apiAccessTransportRequestKey{}).(APIAccessRow)
	row.AdminUserID, row.AdminUserName, row.AdminSessionID = uint64(user.UserID), user.UserName, sessionID
	row.AdminTokenHash, row.IP, row.UserAgent = apiAccessTokenHash(token), ip, userAgent
	return BeginSecurityAudit(ctx, s.DB, row, "session_issued", "admin_session", map[string]interface{}{"authMethod": method, "sessionId": sessionID})
}

func (s *AuthService) completeLoginSecurityAudit(ctx context.Context, audit *SecurityAuditOperation, log SysLoginLog, now time.Time) error {
	return s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&SysUser{}).Where("`user_id` = ?", log.UserID).
			Updates(map[string]interface{}{"login_ip": log.IPAddr, "login_date": now, "update_time": now}).Error; err != nil {
			return err
		}
		if err := tx.Create(&log).Error; err != nil {
			return err
		}
		transactionAudit := *audit
		transactionAudit.db = tx
		return transactionAudit.Finish(ctx, "completed", map[string]interface{}{"authMethod": log.AuthMethod, "sessionId": log.SessionID, "loginInfoId": log.InfoID})
	})
}

func (s *AuthService) cancelFailedLogin(audit *SecurityAuditOperation, userID int, sessionID, token string) {
	ctx := context.Background()
	if err := revokeFailedAdminSession(ctx, userID, sessionID, token); err != nil {
		logger.L.Errorf("[SecurityAudit] 登录未完成,新会话回收失败 userId=%d session=%s: %+v", userID, sessionID, err)
	}
	if err := audit.Finish(ctx, "failed", map[string]interface{}{"sessionId": sessionID, "reason": "login_not_completed"}); err != nil {
		logger.L.Errorf("[SecurityAudit] 登录失败结果未确认 id=%s: %+v", audit.Record.ID, err)
	}
}

type permissionAuditSnapshot struct {
	Resource    string                   `json:"resource"`
	TargetIDs   []int                    `json:"targetIds"`
	Records     []map[string]interface{} `json:"records"`
	Menus       []map[string]interface{} `json:"menus"`
	Users       []map[string]interface{} `json:"users"`
	Departments []map[string]interface{} `json:"departments"`
}

func permissionAuditTargets(c *gin.Context, body, result []byte) (string, []int) {
	path := apiAccessPath(c.Request.URL.Path, config.C.App.APIPrefix)
	resource, field := "", ""
	if path == "/system/role" || strings.HasPrefix(path, "/system/role/") {
		resource, field = "system_role", "roleId"
	}
	if path == "/system/menu" || strings.HasPrefix(path, "/system/menu/") {
		resource, field = "system_menu", "menuId"
	}
	if resource == "" {
		return "", nil
	}
	var input map[string]interface{}
	_ = json.Unmarshal(body, &input)
	values := []interface{}{input[field], c.Param(field), c.Param(field + "s"), c.Query(field), c.Query(field + "s")}
	var output struct {
		Data map[string]interface{} `json:"data"`
	}
	if json.Unmarshal(result, &output) == nil {
		values = append(values, output.Data[field])
	}
	seen := make(map[int]bool)
	ids := make([]int, 0)
	for _, value := range values {
		for _, part := range strings.Split(fmt.Sprint(value), ",") {
			id, err := strconv.Atoi(part)
			if err == nil && id > 0 && !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
	}
	return resource, ids
}

func permissionSnapshot(ctx context.Context, db *gorm.DB, resource string, ids []int) (*permissionAuditSnapshot, error) {
	if resource == "" {
		return nil, nil
	}
	result := &permissionAuditSnapshot{Resource: resource, TargetIDs: ids, Records: make([]map[string]interface{}, 0), Menus: make([]map[string]interface{}, 0), Users: make([]map[string]interface{}, 0), Departments: make([]map[string]interface{}, 0)}
	if len(ids) == 0 {
		return result, nil
	}
	if resource == "system_menu" {
		columns := "`menu_id`,`menu_name`,`parent_menu_id`,`order_num`,`path`,`component`,`is_frame`,`is_cache`,`menu_type`,`visible`,`status`,`perms`,`icon`"
		return result, db.WithContext(ctx).Model(&SysMenu{}).Select(columns).Where("`menu_id` IN ?", ids).Order("`menu_id`").Find(&result.Records).Error
	}
	if err := db.WithContext(ctx).Model(&SysRole{}).Select("`role_id`,`role_name`,`role_key`,`role_sort`,`data_scope`,`menu_check_strictly`,`dept_check_strictly`,`status`,`del_flag`").Where("`role_id` IN ?", ids).Order("`role_id`").Find(&result.Records).Error; err != nil {
		return nil, err
	}
	for _, relation := range []struct {
		table, columns, join string
		destination          *[]map[string]interface{}
	}{
		{"sys_role_menu", "`rel`.`role_id`,`rel`.`menu_id`,`obj`.`menu_name`", "LEFT JOIN `sys_menu` AS `obj` ON `obj`.`menu_id` = `rel`.`menu_id`", &result.Menus},
		{"sys_user_role", "`rel`.`role_id`,`rel`.`user_id`,`obj`.`user_name`", "LEFT JOIN `sys_user` AS `obj` ON `obj`.`user_id` = `rel`.`user_id`", &result.Users},
		{"sys_role_dept", "`rel`.`role_id`,`rel`.`dept_id`,`obj`.`dept_name`", "LEFT JOIN `sys_dept` AS `obj` ON `obj`.`dept_id` = `rel`.`dept_id`", &result.Departments},
	} {
		if err := db.WithContext(ctx).Table(relation.table+" AS rel").Select(relation.columns).Joins(relation.join).Where("`rel`.`role_id` IN ?", ids).Find(relation.destination).Error; err != nil {
			return nil, err
		}
	}
	return result, nil
}

func securityAuditTargets(detail interface{}) string {
	names := make(map[string]bool)
	var visit func(interface{})
	visit = func(value interface{}) {
		switch item := value.(type) {
		case []interface{}:
			for _, child := range item {
				visit(child)
			}
		case map[string]interface{}:
			for _, field := range []string{"userName", "role_name", "menu_name", "targetUserName", "name"} {
				if text, ok := item[field].(string); ok && text != "" {
					names[text] = true
				}
			}
			if name, ok := item["name"].(string); !ok || name == "" {
				if email, ok := item["accountEmail"].(string); ok && email != "" {
					names[email] = true
				}
			}
			for _, child := range item {
				visit(child)
			}
		}
	}
	visit(detail)
	values := make([]string, 0, len(names))
	for name := range names {
		values = append(values, name)
	}
	sort.Strings(values)
	return strings.Join(values, ", ")
}

func securityOperation(method, path string) bool {
	if method == "GET" || method == "HEAD" || method == "OPTIONS" {
		return false
	}
	if path == "/system/user/profile/avatar" || path == "/system/user/importTemplate" || path == "/system/user/pref/pagination" {
		return false
	}
	for _, prefix := range []string{
		"/system/user", "/system/role", "/system/menu", "/system/config",
		"/monitor/online", "/monitor/operlog", "/monitor/logininfor",
		"/monitor/api-access", "/monitor/cache", "/monitor/redis_memory",
		"/monitor/redis_memory_guard", "/monitor/go_memory",
		"/monitor/observability-errors", "/monitor/diagnostics/diag-key",
		"/terax/admin",
		"/sec-risk",
	} {
		if path == prefix || len(path) > len(prefix) && path[:len(prefix)] == prefix && path[len(prefix)] == '/' {
			return true
		}
	}
	return false
}

func (s *APIAccessService) cleanupSecurityAudit(ctx context.Context) {
	cutoff := time.Now().UTC().AddDate(0, 0, -SecurityAuditRetentionDays)
	// 限批过期删除,避免清理增长型审计表时形成长事务.
	for {
		result := s.DB.WithContext(ctx).Exec("DELETE FROM `mon_security_audit` WHERE `event_time` < ? LIMIT 1000", cutoff)
		if result.Error != nil {
			logger.L.Errorf("[SecurityAudit] 过期审计清理失败: %+v", result.Error)
			return
		}
		if result.RowsAffected < 1000 {
			return
		}
	}
}

func (h *APIAccessHandler) SecurityAuditList(c *gin.Context) {
	query := APIAccessQuery{Hours: 24, PageSize: 100}
	if err := c.ShouldBindQuery(&query); err != nil {
		response.BindError(c, err)
		return
	}
	if query.Hours < 1 || query.Hours > SecurityAuditRetentionDays*24 || query.PageSize < 1 || query.PageSize > 1000 ||
		len(query.UserName) > 50 || len(query.ClientIP) > 128 || len(query.SessionID) > 64 || len(query.Path) > 512 || len(query.Cursor) > 512 || !validAPIAccessMethod(query.Method, true) {
		response.BadRequest(c, "安全审计查询参数无效")
		return
	}
	end := time.Now().UTC()
	if query.EndTime != "" {
		value, err := time.Parse(time.RFC3339Nano, query.EndTime)
		if err != nil || value.After(end) {
			response.BadRequest(c, "查询截止时间无效")
			return
		}
		end = value.UTC()
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 8*time.Second)
	defer cancel()
	q := h.Service.DB.WithContext(ctx).Model(&SecurityAuditRecord{}).
		Where("`event_time` >= ? AND `event_time` <= ?", end.Add(-time.Duration(query.Hours)*time.Hour), end)
	if query.UserName != "" {
		q = q.Where("`user_name` LIKE ? ESCAPE '!'", "%"+utils.SanitizeLikeMysql(query.UserName)+"%")
	}
	if query.ClientIP != "" {
		q = q.Where("`ip` = ?", query.ClientIP)
	}
	if query.SessionID != "" {
		q = q.Where("`session_id` = ?", query.SessionID)
	}
	if query.Path != "" {
		q = q.Where("`path` LIKE ? ESCAPE '!'", "%"+utils.SanitizeLikeMysql(query.Path)+"%")
	}
	if query.Method != "" {
		q = q.Where("`method` = ?", strings.ToUpper(query.Method))
	}
	if domain := strings.TrimSpace(c.Query("domain")); domain != "" && len(domain) <= 40 {
		q = q.Where("`domain` = ?", domain)
	}
	if severity := strings.TrimSpace(c.Query("severity")); severity != "" && len(severity) <= 16 {
		q = q.Where("`severity` = ?", severity)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		logger.L.Errorf("[SecurityAudit] 查询总数失败: %+v", err)
		response.ServiceUnavailable(c, "安全审计暂不可用")
		return
	}
	if query.Cursor != "" {
		var cursor apiAccessCursor
		decoded, err := base64.RawURLEncoding.DecodeString(query.Cursor)
		if err != nil || json.Unmarshal(decoded, &cursor) != nil || cursor.Sort != "security" || cursor.Timestamp <= 0 || cursor.Timestamp > end.UnixMilli() {
			response.BadRequest(c, "安全审计分页游标无效")
			return
		}
		if _, err := uuid.Parse(cursor.EventID); err != nil {
			response.BadRequest(c, "安全审计分页游标无效")
			return
		}
		q = q.Where("((`event_time` < ?) OR (`event_time` = ? AND `id` < ?))", time.UnixMilli(cursor.Timestamp).UTC(), time.UnixMilli(cursor.Timestamp).UTC(), cursor.EventID)
	}
	var records []SecurityAuditRecord
	if err := q.Order("`event_time` DESC,`id` DESC").Limit(query.PageSize + 1).Find(&records).Error; err != nil {
		logger.L.Errorf("[SecurityAudit] 查询明细失败: %+v", err)
		response.ServiceUnavailable(c, "安全审计暂不可用")
		return
	}
	next := ""
	if len(records) > query.PageSize {
		records = records[:query.PageSize]
		last := records[len(records)-1]
		value, _ := json.Marshal(apiAccessCursor{Timestamp: last.EventTime.UnixMilli(), EventID: last.ID, Sort: "security"})
		next = base64.RawURLEncoding.EncodeToString(value)
	}
	rows := make([]map[string]interface{}, 0, len(records))
	for _, item := range records {
		var detail interface{}
		if err := json.Unmarshal([]byte(item.Detail), &detail); err != nil {
			detail = map[string]string{"state": "unavailable"}
		}
		encoded, _ := json.Marshal(map[string]interface{}{"action": item.Action, "resource": item.Resource, "phase": item.Phase, "detail": detail})
		target := securityAuditTargets(detail)
		if target == "" && item.Resource == "admin_session" {
			target = item.UserName
		}
		authState := ""
		if item.UserID > 0 {
			authState = "verified"
		}
		var shippedAtMs *int64
		if item.ShippedAt != nil {
			ms := item.ShippedAt.UTC().UnixMilli()
			shippedAtMs = &ms
		}
		rows = append(rows, map[string]interface{}{"timestamp": item.EventTime.UnixMilli(), "event_id": item.ID, "method": item.Method,
			"path": item.Path, "route": item.Path, "query": "", "status_code": 0, "duration_ms": 0, "runtime": "", "worker_id": "",
			"admin_user_id": item.UserID, "admin_user_name": item.UserName, "admin_session_id": item.SessionID, "admin_token_hash": item.TokenHash,
			"admin_auth_state": authState, "client_ip": item.IP, "peer_ip": item.PeerIP, "user_agent": item.UserAgent,
			"client_request_id": item.RequestID, "business_code": nil, "response_bytes": nil, "audit_detail": string(encoded), "security_action": item.Resource, "security_phase": item.Phase, "security_target": target,
			"seq_no": item.SeqNo, "domain": item.Domain, "severity": item.Severity, "prev_hash": item.PrevHash, "record_hash": item.RecordHash, "shipped_at": shippedAtMs})
	}
	response.Ok(c, map[string]interface{}{"rows": rows, "total": total, "nextCursor": next, "endTime": end.Format(time.RFC3339Nano), "summary": map[string]int{"slow": 0, "exempt": 0, "maxDuration": 0}})
}
