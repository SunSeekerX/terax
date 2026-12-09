package sec_risk

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	rds "terax_server/pkg/redis"
	"terax_server/pkg/utils"
)

var (
	cfAPIBaseURL       = "https://api.cloudflare.com/client/v4"
	cfBulkPollInterval = 500 * time.Millisecond
	cfBulkPollMaxTries = 40
)

var cfHTTPClient = &http.Client{Timeout: 15 * time.Second}

func (s *Service) runCFSyncWorker() {
	defer s.wg.Done()
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-s.stopCh:
			return
		case <-ticker.C:
			cfg := s.GetCFSyncConfig()
			if !cfg.Enabled || cfg.AccountID == "" || cfg.APIToken == "" || (cfg.ListIDV4 == "" && cfg.ListIDV6 == "") {
				continue
			}
			if s.RDB == nil {
				_ = s.SyncCloudflareBatch(context.Background())
				continue
			}
			_ = rds.WithLock(context.Background(), s.RDB, KeyLeaderCFSync, TTLLeaderLock, func(ctx context.Context) error {
				return s.SyncCloudflareBatch(ctx)
			})
		}
	}
}

// SyncCloudflareBatch 批量同步 pending_push / 到期 / pending_remove 到 Cloudflare Account Custom Lists
func (s *Service) SyncCloudflareBatch(ctx context.Context) error {
	if s.DB == nil {
		return nil
	}
	cfg := s.GetCFSyncConfig()
	if !cfg.Enabled || cfg.AccountID == "" || cfg.APIToken == "" {
		return nil
	}
	now := time.Now().UTC()
	if err := s.resumeCFOperations(ctx, cfg); err != nil {
		return err
	}
	var edgeRows []SecIPList
	if err := s.DB.WithContext(ctx).Select("`id`", "`subject_value`").Where("`scope` = 'global' AND `cf_sync_status` IN ('synced','pending_push','failed')").Find(&edgeRows).Error; err != nil {
		return err
	}
	exemptIDs := []uint64{}
	for _, row := range edgeRows {
		if s.edgeExempt(row.SubjectValue) {
			exemptIDs = append(exemptIDs, row.ID)
		}
	}
	if len(exemptIDs) > 0 {
		if err := s.DB.WithContext(ctx).Model(&SecIPList{}).Where("`id` IN ?", exemptIDs).Update("cf_sync_status", "pending_remove").Error; err != nil {
			return err
		}
	}
	// 收回局部封禁的旧边缘项，保持源站局部封禁期限不变。
	if err := s.DB.WithContext(ctx).Model(&SecIPList{}).Where("`scope` <> 'global' AND `cf_sync_status` IN ('synced','pending_push','failed')").Update("cf_sync_status", "pending_remove").Error; err != nil {
		return err
	}
	if err := s.DB.WithContext(ctx).Model(&SecIPList{}).Where("`scope` = 'global' AND `cf_sync_status` = 'failed' AND `cf_operation_id` = '' AND (`expires_at` IS NULL OR `expires_at` > ?)", now).Update("cf_sync_status", "pending_push").Error; err != nil {
		return err
	}

	// 1. 将已过期的 synced 记录标记为 pending_remove
	_ = s.DB.WithContext(ctx).Model(&SecIPList{}).
		Where("`list_type` = 'ban' AND `cf_sync_status` IN ('synced','pending_push','failed') AND `expires_at` IS NOT NULL AND `expires_at` <= ?", now).
		Updates(map[string]interface{}{"cf_sync_status": "pending_remove", "update_time": now}).Error

	// 2. 容量保护：接近上限 85% 时淘汰最早过期的低危项
	maxItems := cfg.MaxListItems
	if maxItems <= 0 {
		maxItems = 8000
	}
	var syncedCount int64
	_ = s.DB.WithContext(ctx).Model(&SecIPList{}).Where("`cf_sync_status` = 'synced'").Count(&syncedCount).Error
	if int(syncedCount) >= maxItems*85/100 {
		evictCount := int(syncedCount) - maxItems*75/100
		if evictCount > 0 {
			var victims []SecIPList
			_ = s.DB.WithContext(ctx).
				Where("`cf_sync_status` = 'synced' AND `expires_at` IS NOT NULL").
				Order("`level` ASC, `expires_at` ASC").Limit(evictCount).Find(&victims).Error
			for _, v := range victims {
				_ = s.DB.WithContext(ctx).Model(&SecIPList{}).Where("`id` = ?", v.ID).
					Updates(map[string]interface{}{"cf_sync_status": "pending_remove", "update_time": now}).Error
			}
		}
	}

	// 3. 批量推送 pending_push（按 IPv4 / IPv6 分桶）
	var toPush []SecIPList
	if err := s.DB.WithContext(ctx).
		Where("`list_type` = 'ban' AND `scope` = 'global' AND `cf_sync_status` = 'pending_push' AND `cf_operation_id` = '' AND (`expires_at` IS NULL OR `expires_at` > ?)", now).
		Order("`level` DESC, `id` ASC").Limit(100).Find(&toPush).Error; err == nil && len(toPush) > 0 {
		s.pushCFItems(ctx, cfg, toPush)
	}

	// 4. 批量摘除 pending_remove
	var toRemove []SecIPList
	if err := s.DB.WithContext(ctx).
		Where("`cf_sync_status` = 'pending_remove' AND `cf_operation_id` = ''").
		Order("`update_time` ASC").Limit(100).Find(&toRemove).Error; err == nil && len(toRemove) > 0 {
		s.removeCFItems(ctx, cfg, toRemove)
	}
	return nil
}

func isIPv6Subject(subject string) bool {
	s := strings.TrimSpace(subject)
	if strings.Contains(s, "/") {
		if p, err := netip.ParsePrefix(s); err == nil {
			return p.Addr().Unmap().Is6()
		}
	}
	if a, err := netip.ParseAddr(s); err == nil {
		return a.Unmap().Is6()
	}
	return strings.Contains(s, ":")
}

func (s *Service) resumeCFOperations(ctx context.Context, cfg CFSyncConfig) error {
	var pending []SecIPList
	if err := s.DB.WithContext(ctx).Where("`cf_operation_id` <> ''").Order("`update_time` ASC").Limit(200).Find(&pending).Error; err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, receipt := range pending {
		key := receipt.CFOperationAccountID + ":" + receipt.CFOperationID
		if seen[key] {
			continue
		}
		seen[key] = true
		var response struct {
			Result struct {
				Status string `json:"status"`
				Error  string `json:"error"`
			} `json:"result"`
		}
		validAccountID, verr := validateCloudflareID("Account ID", receipt.CFOperationAccountID)
		if verr != nil {
			continue
		}
		endpoint := fmt.Sprintf("%s/accounts/%s/rules/lists/bulk_operations/%s", cfAPIBaseURL, url.PathEscape(validAccountID), url.PathEscape(receipt.CFOperationID))
		if err := cfAPIRequest(ctx, cfg.APIToken, http.MethodGet, endpoint, nil, &response); err != nil {
			secLog.Warnf("[CFSync] 操作 %s 尚未确认: %v", receipt.CFOperationID, err)
			continue
		}
		if response.Result.Status != "completed" && response.Result.Status != "failed" {
			continue
		}
		if err := s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			var rows []SecIPList
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("`cf_operation_id` = ? AND `cf_operation_account_id` = ?", receipt.CFOperationID, receipt.CFOperationAccountID).Find(&rows).Error; err != nil {
				return err
			}
			now := time.Now().UTC()
			groups := map[string][]uint64{}
			for _, row := range rows {
				active := row.Scope == "global" && row.ListType == "ban" && (row.ExpiresAt == nil || row.ExpiresAt.After(now))
				status := "removed"
				if row.CFOperationKind == "push" {
					status = "synced"
					if response.Result.Status == "failed" {
						status = "pending_push"
					}
					if !active || row.CFSyncStatus == "pending_remove" {
						status = "pending_remove"
					}
				} else if response.Result.Status == "failed" {
					status = "pending_remove"
				} else if active && row.CFSyncStatus == "pending_push" {
					status = "pending_push"
				}
				groups[status] = append(groups[status], row.ID)
			}
			for status, ids := range groups {
				if err := tx.Model(&SecIPList{}).Where("`id` IN ?", ids).Updates(map[string]any{
					"cf_sync_status": status, "cf_operation_id": "", "cf_operation_kind": "", "cf_operation_account_id": "", "cf_operation_list_id": "",
					"cf_last_error": utils.TruncateRunes(response.Result.Error, 480), "cf_synced_at": now, "update_time": now,
				}).Error; err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			return err
		}
	}
	return nil
}

type cfBulkOpResponse struct {
	Result struct {
		OperationID string `json:"operation_id"`
	} `json:"result"`
}

func waitCFBulkOperation(ctx context.Context, token, accountID, opID string) error {
	opID = strings.TrimSpace(opID)
	if opID == "" {
		return errors.New("CF 响应缺少异步 operation_id，无法确认最终生效状态")
	}
	validAccountID, verr := validateCloudflareID("Account ID", accountID)
	if verr != nil {
		return verr
	}
	endpoint := fmt.Sprintf("%s/accounts/%s/rules/lists/bulk_operations/%s", cfAPIBaseURL, url.PathEscape(validAccountID), url.PathEscape(opID))
	for attempt := 0; attempt < cfBulkPollMaxTries; attempt++ {
		var statusResp struct {
			Result struct {
				ID     string `json:"id"`
				Status string `json:"status"`
				Error  string `json:"error"`
			} `json:"result"`
		}
		if err := cfAPIRequest(ctx, token, http.MethodGet, endpoint, nil, &statusResp); err != nil {
			return fmt.Errorf("查询 CF 异步操作 %s 失败: %w", opID, err)
		}
		switch strings.ToLower(strings.TrimSpace(statusResp.Result.Status)) {
		case "completed":
			return nil
		case "failed":
			errText := strings.TrimSpace(statusResp.Result.Error)
			if errText == "" {
				errText = "bulk operation failed"
			}
			return fmt.Errorf("CF 异步操作 %s 执行失败: %s", opID, errText)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(cfBulkPollInterval):
		}
	}
	return fmt.Errorf("CF 异步操作 %s 轮询超时，稍后自动重试", opID)
}

func (s *Service) pushCFItems(ctx context.Context, cfg CFSyncConfig, rows []SecIPList) {
	byList := map[string][]SecIPList{}
	for _, row := range rows {
		if row.Scope != "global" || s.edgeExempt(row.SubjectValue) {
			continue
		}
		listID := cfg.ListIDV4
		if isIPv6Subject(row.SubjectValue) {
			listID = cfg.ListIDV6
		}
		if listID == "" {
			continue
		}
		byList[listID] = append(byList[listID], row)
	}
	for listID, items := range byList {
		payload := make([]map[string]string, 0, len(items))
		for _, it := range items {
			payload = append(payload, map[string]string{
				"ip":      it.SubjectValue,
				"comment": utils.TruncateRunes(fmt.Sprintf("terax[%s]: %s", it.Source, it.Reason), 240),
			})
		}
		var opResp cfBulkOpResponse
		var err error
		validAccountID, err := validateCloudflareID("Account ID", cfg.AccountID)
		var validListID string
		if err == nil {
			validListID, err = validateCloudflareID("List ID", listID)
		}
		if err == nil {
			err = cfAPIRequest(ctx, cfg.APIToken, http.MethodPost,
				fmt.Sprintf("%s/accounts/%s/rules/lists/%s/items", cfAPIBaseURL, url.PathEscape(validAccountID), url.PathEscape(validListID)), payload, &opResp)
		}
		if err == nil && opResp.Result.OperationID == "" {
			err = errors.New("CF 未返回操作回执")
		}
		now := time.Now().UTC()
		ids := make([]uint64, len(items))
		for i, it := range items {
			ids[i] = it.ID
		}
		if err != nil {
			secLog.Warnf("[CFSync] 推送列表 %s 失败 count=%d: %v", listID, len(items), err)
			_ = s.DB.WithContext(ctx).Model(&SecIPList{}).Where("`id` IN ?", ids).Updates(map[string]interface{}{
				"cf_sync_status": "failed",
				"cf_last_error":  utils.TruncateRunes(err.Error(), 480),
				"update_time":    now,
			}).Error
			continue
		}
		_ = s.DB.WithContext(ctx).Model(&SecIPList{}).Where("`id` IN ?", ids).Updates(map[string]interface{}{
			"cf_operation_id":         opResp.Result.OperationID,
			"cf_operation_kind":       "push",
			"cf_operation_account_id": cfg.AccountID,
			"cf_operation_list_id":    listID,
			"cf_last_error":           "",
			"update_time":             now,
		}).Error
		s.notifySSE("cf_synced")
	}
}

func (s *Service) removeCFItems(ctx context.Context, cfg CFSyncConfig, rows []SecIPList) {
	var active []SecIPList
	if err := s.DB.WithContext(ctx).Select("`id`", "`subject_value`").Where("`list_type` = 'ban' AND `scope` = 'global' AND `cf_sync_status` IN ('synced','pending_push','failed') AND (`expires_at` IS NULL OR `expires_at` > ?)", time.Now().UTC()).Find(&active).Error; err != nil {
		return
	}
	retained := make(map[string]bool, len(active))
	for _, row := range active {
		if !s.edgeExempt(row.SubjectValue) {
			retained[canonicalCFSubjectKey(row.SubjectValue)] = true
		}
	}
	byList := map[string][]SecIPList{}
	for _, row := range rows {
		if retained[canonicalCFSubjectKey(row.SubjectValue)] {
			if err := s.DB.WithContext(ctx).Model(&SecIPList{}).Where("`id` = ? AND `cf_operation_id` = ''", row.ID).Updates(map[string]any{"cf_sync_status": "removed", "update_time": time.Now().UTC()}).Error; err != nil {
				return
			}
			continue
		}
		listID := cfg.ListIDV4
		if isIPv6Subject(row.SubjectValue) {
			listID = cfg.ListIDV6
		}
		if listID == "" {
			_ = s.DB.WithContext(ctx).Model(&SecIPList{}).Where("`id` = ?", row.ID).
				Updates(map[string]interface{}{"cf_sync_status": "removed", "update_time": time.Now().UTC()}).Error
			continue
		}
		byList[listID] = append(byList[listID], row)
	}
	for listID, items := range byList {
		// 全游标分页拉取 CF 列表全部项反查 item id，确保 >500 条时绝不漏删
		itemIDByIP, err := listCFItemsByIP(ctx, cfg.APIToken, cfg.AccountID, listID)
		if err != nil {
			secLog.Warnf("[CFSync] 读取列表 %s 失败: %v", listID, err)
			now := time.Now().UTC()
			ids := make([]uint64, len(items))
			for i, it := range items {
				ids[i] = it.ID
			}
			_ = s.DB.WithContext(ctx).Model(&SecIPList{}).Where("`id` IN ?", ids).Updates(map[string]interface{}{
				"cf_last_error": utils.TruncateRunes(err.Error(), 480),
				"update_time":   now,
			}).Error
			continue
		}
		delIDs := make([]map[string]string, 0, len(items))
		rowIDs := make([]uint64, 0, len(items))
		for _, it := range items {
			rowIDs = append(rowIDs, it.ID)
			key := canonicalCFSubjectKey(it.SubjectValue)
			if cfID, ok := itemIDByIP[key]; ok && cfID != "" {
				delIDs = append(delIDs, map[string]string{"id": cfID})
			} else if cfID, ok := itemIDByIP[it.SubjectValue]; ok && cfID != "" {
				delIDs = append(delIDs, map[string]string{"id": cfID})
			}
		}
		operationID := ""
		if len(delIDs) > 0 {
			var opResp cfBulkOpResponse
			validAccountID, err := validateCloudflareID("Account ID", cfg.AccountID)
			var validListID string
			if err == nil {
				validListID, err = validateCloudflareID("List ID", listID)
			}
			if err == nil {
				err = cfAPIRequest(ctx, cfg.APIToken, http.MethodDelete,
					fmt.Sprintf("%s/accounts/%s/rules/lists/%s/items", cfAPIBaseURL, url.PathEscape(validAccountID), url.PathEscape(validListID)),
					map[string]interface{}{"items": delIDs}, &opResp)
			}
			if err == nil && opResp.Result.OperationID == "" {
				err = errors.New("CF 未返回操作回执")
			}
			if err != nil {
				secLog.Warnf("[CFSync] 删除列表 %s 失败: %v", listID, err)
				_ = s.DB.WithContext(ctx).Model(&SecIPList{}).Where("`id` IN ?", rowIDs).Updates(map[string]interface{}{
					"cf_last_error": utils.TruncateRunes(err.Error(), 480),
					"update_time":   time.Now().UTC(),
				}).Error
				continue
			}
			operationID = opResp.Result.OperationID
		}
		status := "removed"
		if operationID != "" {
			status = "pending_remove"
		}
		_ = s.DB.WithContext(ctx).Model(&SecIPList{}).Where("`id` IN ?", rowIDs).Updates(map[string]interface{}{
			"cf_sync_status":          status,
			"cf_operation_id":         operationID,
			"cf_operation_kind":       "remove",
			"cf_operation_account_id": cfg.AccountID,
			"cf_operation_list_id":    listID,
			"cf_last_error":           "",
			"update_time":             time.Now().UTC(),
		}).Error
		s.notifySSE("cf_synced")
	}
}

func canonicalCFSubjectKey(raw string) string {
	s := strings.TrimSpace(raw)
	if strings.Contains(s, "/") {
		if pref, err := netip.ParsePrefix(s); err == nil {
			if pref.Bits() == pref.Addr().BitLen() {
				return pref.Addr().Unmap().String()
			}
			return pref.Masked().String()
		}
	}
	if norm := normalizeIP(s); norm != "" {
		return norm
	}
	return s
}

func listCFItemsByIP(ctx context.Context, token, accountID, listID string) (map[string]string, error) {
	validAccountID, err := validateCloudflareID("Account ID", accountID)
	if err != nil {
		return nil, err
	}
	validListID, err := validateCloudflareID("List ID", listID)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string)
	cursor := ""
	seenCursors := make(map[string]bool)
	for page := 0; page < 200; page++ {
		endpoint := fmt.Sprintf("%s/accounts/%s/rules/lists/%s/items?per_page=500", cfAPIBaseURL, url.PathEscape(validAccountID), url.PathEscape(validListID))
		if cursor != "" {
			endpoint += "&cursor=" + url.QueryEscape(cursor)
		}
		var resp struct {
			Result []struct {
				ID string `json:"id"`
				IP string `json:"ip"`
			} `json:"result"`
			ResultInfo struct {
				Cursors struct {
					Before string `json:"before"`
					After  string `json:"after"`
				} `json:"cursors"`
			} `json:"result_info"`
		}
		if err := cfAPIRequest(ctx, token, http.MethodGet, endpoint, nil, &resp); err != nil {
			return nil, err
		}
		for _, it := range resp.Result {
			if it.IP != "" && it.ID != "" {
				out[it.IP] = it.ID
				out[canonicalCFSubjectKey(it.IP)] = it.ID
			}
		}
		nextCursor := strings.TrimSpace(resp.ResultInfo.Cursors.After)
		if nextCursor == "" {
			return out, nil
		}
		if seenCursors[nextCursor] {
			return nil, errors.New("CF 列表游标循环，未完成全量读取")
		}
		seenCursors[nextCursor] = true
		cursor = nextCursor
	}
	return nil, errors.New("CF 列表超过分页安全上限，未完成全量读取")
}

var reCloudflareHexID = regexp.MustCompile(`^[a-fA-F0-9]{32}$`)

func validateCloudflareID(label, id string) (string, error) {
	trimmed := strings.TrimSpace(id)
	if !reCloudflareHexID.MatchString(trimmed) {
		return "", fmt.Errorf("无效的 Cloudflare %s（需为 32 位十六进制标识）", label)
	}
	return trimmed, nil
}

// TestCloudflareConnection 验证 CF Token 与 Account List 连通性
func (s *Service) TestCloudflareConnection(ctx context.Context, cfg CFSyncConfig) (map[string]interface{}, error) {
	if strings.TrimSpace(cfg.AccountID) == "" || strings.TrimSpace(cfg.APIToken) == "" {
		return nil, errors.New("请先填写 Cloudflare Account ID 与 API Token")
	}
	accountID, err := validateCloudflareID("Account ID", cfg.AccountID)
	if err != nil {
		return nil, err
	}
	res := map[string]interface{}{"connected": false}
	var verifyResp struct {
		Success bool `json:"success"`
		Result  struct {
			Status string `json:"status"`
		} `json:"result"`
	}
	if err := cfAPIRequest(ctx, cfg.APIToken, http.MethodGet, cfAPIBaseURL+"/user/tokens/verify", nil, &verifyResp); err != nil {
		return nil, fmt.Errorf("Token 校验失败: %w", err)
	}
	res["tokenStatus"] = verifyResp.Result.Status

	checkList := func(label, listID string) (map[string]interface{}, error) {
		if strings.TrimSpace(listID) == "" {
			return nil, nil
		}
		validListID, err := validateCloudflareID(label, listID)
		if err != nil {
			return nil, err
		}
		var listResp struct {
			Result struct {
				ID       string `json:"id"`
				Name     string `json:"name"`
				Kind     string `json:"kind"`
				NumItems int    `json:"num_items"`
			} `json:"result"`
		}
		if err := cfAPIRequest(ctx, cfg.APIToken, http.MethodGet,
			fmt.Sprintf("%s/accounts/%s/rules/lists/%s", cfAPIBaseURL, url.PathEscape(accountID), url.PathEscape(validListID)), nil, &listResp); err != nil {
			return nil, err
		}
		return map[string]interface{}{
			"id": listResp.Result.ID, "name": listResp.Result.Name,
			"kind": listResp.Result.Kind, "numItems": listResp.Result.NumItems,
		}, nil
	}
	if v4, err := checkList("IPv4 List ID", cfg.ListIDV4); err != nil {
		return nil, fmt.Errorf("IPv4 List 校验失败: %w", err)
	} else if v4 != nil {
		res["listV4"] = v4
	}
	if v6, err := checkList("IPv6 List ID", cfg.ListIDV6); err != nil {
		return nil, fmt.Errorf("IPv6 List 校验失败: %w", err)
	} else if v6 != nil {
		res["listV6"] = v6
	}
	res["connected"] = true
	return res, nil
}

// ReconcileCloudflareQueue 将所有活跃封禁与失败项重新排队推送，并清理已过期项
func (s *Service) ReconcileCloudflareQueue(ctx context.Context) (int64, error) {
	if s.DB == nil {
		return 0, nil
	}
	now := time.Now().UTC()
	res := s.DB.WithContext(ctx).Model(&SecIPList{}).
		Where("`list_type` = 'ban' AND `scope` = 'global' AND `cf_operation_id` = '' AND `cf_sync_status` IN ('none','failed') AND (`expires_at` IS NULL OR `expires_at` > ?)", now).
		Updates(map[string]interface{}{"cf_sync_status": "pending_push", "update_time": now})
	if res.Error != nil {
		return 0, res.Error
	}
	return res.RowsAffected, nil
}

// BuildRecommendedCFWAFRules 生成分泳道最佳实践 CF WAF 规则表达式
func BuildRecommendedCFWAFRules(listNameV4, listNameV6 string) []map[string]string {
	if listNameV4 == "" {
		listNameV4 = "terax_auto_ban_v4"
	}
	if listNameV6 == "" {
		listNameV6 = "terax_auto_ban_v6"
	}
	return []map[string]string{
		{
			"name":        "1. 全站自动封禁名单拦截（Account Custom Lists 联动）",
			"action":      "Block",
			"expression":  fmt.Sprintf("(ip.src in $%s or ip.src in $%s)", listNameV4, listNameV6),
			"description": "Account-Level Custom List 实时同步，源站发现恶意扫描/蜜罐/Webhook 探测后秒级在 CF 全球边缘直接阻断，零流量回源。",
		},
		{
			"name":        "2. 公开接口与用户登录高危网段托管质询（按需替换为实际域名）",
			"action":      "Managed Challenge",
			"expression":  `(http.host eq "terax.example.com" and (starts_with(http.request.uri.path, "/api/auth/") or starts_with(http.request.uri.path, "/api/terax/")) and (cf.threat_score gt 15 or cf.bot_management.score lt 30))`,
			"description": "仅对浏览器交互的高威胁请求弹出 Managed Challenge，可根据业务路径自行调整。",
		},
		{
			"name":        "3. Webhook 回调路径跳过挑战（保第三方回调正常入账）",
			"action":      "Skip (Managed Rules / Super Bot Fight)",
			"expression":  `(starts_with(http.request.uri.path, "/api/webhook/") or starts_with(http.request.uri.path, "/api/payment/webhook/"))`,
			"description": "避免 CF 误拦第三方 Webhook 回调；伪造回调探测交由本系统 Webhook 防护规则验签失败自动拉黑并回推规则 1。",
		},
	}
}

func cfAPIRequest(ctx context.Context, token, method, endpoint string, payload interface{}, out interface{}) error {
	var bodyReader io.Reader
	if payload != nil {
		raw, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		bodyReader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, bodyReader)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(token))
	req.Header.Set("Content-Type", "application/json")
	resp, err := cfHTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return err
	}
	var envelope struct {
		Success bool `json:"success"`
		Errors  []struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"errors"`
	}
	_ = json.Unmarshal(body, &envelope)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 || !envelope.Success {
		if len(envelope.Errors) > 0 {
			return fmt.Errorf("CF HTTP %d (%d): %s", resp.StatusCode, envelope.Errors[0].Code, envelope.Errors[0].Message)
		}
		return fmt.Errorf("CF HTTP %d", resp.StatusCode)
	}
	if out != nil {
		return json.Unmarshal(body, out)
	}
	return nil
}
