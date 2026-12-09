package sec_risk

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"terax_server/internal/base"
	"terax_server/pkg/pagination"
	"terax_server/pkg/response"
	"terax_server/pkg/types"
	"terax_server/pkg/utils"
)

type Handler struct {
	Svc *Service
}

func RegisterRoutes(api, auth *gin.RouterGroup, svc *Service) {
	if svc == nil || auth == nil {
		return
	}
	h := &Handler{Svc: svc}
	permView := base.RequiresPermissions([]string{"sec:risk:view"}, "OR")
	permEdit := base.RequiresPermissions([]string{"sec:risk:edit"}, "OR")
	permBan := base.RequiresPermissions([]string{"sec:risk:ban"}, "OR")
	permAudit := base.RequiresPermissions([]string{"sec:risk:audit"}, "OR")

	// 公开接口：返回全站 Turnstile 站点配置（仅暴露 siteKey 与开关，绝不暴露 secretKey）
	if api != nil {
		api.GET("/sec-risk/turnstile-public", h.TurnstilePublic)
	}

	g := auth.Group("/sec-risk")
	{
		// 1. 态势大盘 + SSE 实时卡片推送
		g.GET("/dashboard/summary", permView, h.DashboardSummary)
		g.GET("/dashboard/stream", permView, h.DashboardStream)

		// 2. 全链路 7 层 IP 透视与封禁名单
		g.GET("/ip-list", permView, h.ListIPs)
		g.POST("/ip-list", permBan, base.OperationLog(svc.DB, "整站风控名单", "2"), h.SaveIP)
		g.DELETE("/ip-list/:id", permBan, base.OperationLog(svc.DB, "整站风控名单", "4"), h.DeleteIP)
		g.GET("/ip-inspect", permView, h.InspectIP)
		g.POST("/ip-inspect/unban", permBan, base.OperationLog(svc.DB, "全链路解封IP", "4"), h.UnbanIPGlobal)

		// 3. 评分策略规则与自动熔断控制
		g.GET("/rules", permView, h.ListRules)
		g.PUT("/rules/:id", permEdit, base.OperationLog(svc.DB, "风控策略规则", "3"), h.UpdateRule)
		g.POST("/circuit-breaker/reset", permEdit, base.OperationLog(svc.DB, "重置风控熔断", "3"), h.ResetCircuitBreaker)

		// 4. 5 合 1 智能蜜罐与金丝雀 Key
		g.GET("/honeypots", permView, h.ListHoneypots)
		g.POST("/honeypots", permEdit, base.OperationLog(svc.DB, "蜜罐规则", "2"), h.SaveHoneypot)
		g.PUT("/honeypots/:id", permEdit, base.OperationLog(svc.DB, "蜜罐规则", "3"), h.SaveHoneypot)
		g.DELETE("/honeypots/:id", permEdit, base.OperationLog(svc.DB, "蜜罐规则", "4"), h.DeleteHoneypot)
		g.POST("/honeypots/canary/generate", permEdit, base.OperationLog(svc.DB, "生成金丝雀Key", "2"), h.GenerateCanaryKey)

		// 5. 风险拦截明细事件（ClickHouse）
		g.GET("/events", permView, h.ListRiskEvents)

		// 6. 安全风控事件工单 + 管理员保护锁解锁
		g.GET("/incidents", permView, h.ListIncidents)
		g.POST("/incidents/:id/handle", permEdit, base.OperationLog(svc.DB, "处置风控工单", "3"), h.HandleIncident)
		g.POST("/ledger-lock/:adminId/unlock", permEdit, base.OperationLog(svc.DB, "解除调账保护锁", "3"), h.UnlockAdminLedger)

		// 7. 全 8 域不可篡改安全审计 + 哈希链完整性校验 + RustFS WORM 归档
		g.GET("/audit/checkpoints", permAudit, h.ListAuditCheckpoints)
		g.POST("/audit/verify-chain", permAudit, base.OperationLog(svc.DB, "校验审计哈希链", "3"), h.VerifyAuditChain)
		g.POST("/audit/archive-now", permAudit, base.OperationLog(svc.DB, "触发WORM归档", "3"), h.TriggerArchiveNow)
		g.POST("/audit/test-rustfs", permAudit, h.TestRustFS)

		// 8. 配置管理（引擎 / CF 同步 / RustFS / Turnstile / 反欺诈）
		g.GET("/configs", permView, h.GetConfigs)
		g.PUT("/configs/:key", permEdit, base.OperationLog(svc.DB, "整站风控配置", "3"), h.SaveConfig)
		g.POST("/cf/test", permEdit, h.TestCF)
		g.POST("/cf/reconcile", permEdit, base.OperationLog(svc.DB, "对账CF名单", "3"), h.ReconcileCF)
		g.GET("/cf/waf-templates", permView, h.CFWAFTemplates)
	}
}

func (h *Handler) TurnstilePublic(c *gin.Context) {
	cfg := h.Svc.GetTurnstileConfig()
	response.Ok(c, gin.H{
		"enabled":                    cfg.Enabled && strings.TrimSpace(cfg.SiteKey) != "",
		"siteKey":                    cfg.SiteKey,
		"enforceAdminLoginFailCount": cfg.EnforceAdminLoginFailCount,
	})
}

func (h *Handler) DashboardSummary(c *gin.Context) {
	response.Ok(c, h.Svc.BuildDashboardSummary(c.Request.Context()))
}

func (h *Handler) DashboardStream(c *gin.Context) {
	ctx, cancel := context.WithCancel(c.Request.Context())
	defer cancel()
	stopWatch := base.WatchAdminSessionRevocation(ctx, c, cancel)
	defer stopWatch()

	c.Header("Content-Type", "text/event-stream; charset=utf-8")
	c.Header("Cache-Control", "no-cache, no-store")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no")

	rc := http.NewResponseController(c.Writer)
	_ = rc.SetWriteDeadline(time.Time{})

	sendSnapshot := func(reason string) bool {
		payload := h.Svc.BuildDashboardSummary(ctx)
		payload["trigger"] = reason
		raw, err := json.Marshal(payload)
		if err != nil {
			return false
		}
		if _, err := fmt.Fprintf(c.Writer, "event: snapshot\ndata: %s\n\n", raw); err != nil {
			return false
		}
		c.Writer.Flush()
		return true
	}

	if !sendSnapshot("initial") {
		return
	}
	subCh, unsub := h.Svc.SubscribeSSE()
	defer unsub()

	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case reason, ok := <-subCh:
			if !ok || !sendSnapshot(reason) {
				return
			}
		case <-heartbeat.C:
			if !sendSnapshot("heartbeat") {
				return
			}
		}
	}
}

func (h *Handler) ListIPs(c *gin.Context) {
	pageNum := pagination.QueryInt(c, "pageNum", 1)
	pageSize := pagination.QueryInt(c, "pageSize", 20)
	if pageSize > 200 {
		pageSize = 200
	}
	q := h.Svc.DB.WithContext(c.Request.Context()).Model(&SecIPList{})
	if lt := strings.TrimSpace(c.Query("listType")); lt != "" {
		q = q.Where("`list_type` = ?", lt)
	}
	if src := strings.TrimSpace(c.Query("source")); src != "" {
		q = q.Where("`source` = ?", src)
	}
	if cf := strings.TrimSpace(c.Query("cfSyncStatus")); cf != "" {
		q = q.Where("`cf_sync_status` = ?", cf)
	}
	if kw := strings.TrimSpace(c.Query("keyword")); kw != "" {
		like := "%" + utils.SanitizeLikeMysql(kw) + "%"
		q = q.Where("(`subject_value` LIKE ? ESCAPE '!' OR `reason` LIKE ? ESCAPE '!')", like, like)
	}
	if c.Query("activeOnly") == "true" {
		q = q.Where("`expires_at` IS NULL OR `expires_at` > ?", time.Now().UTC())
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		response.FromError(c, err)
		return
	}
	rows := make([]SecIPList, 0)
	if err := q.Order("`id` DESC").Offset(pagination.Offset(pageNum, pageSize)).Limit(pageSize).Find(&rows).Error; err != nil {
		response.FromError(c, err)
		return
	}
	response.OkPage(c, rows, total)
}

func (h *Handler) SaveIP(c *gin.Context) {
	var req struct {
		ListType     string `json:"listType" binding:"required,oneof=ban whitelist challenge"`
		SubjectType  string `json:"subjectType"`
		SubjectValue string `json:"subjectValue" binding:"required,max=128"`
		Scope        string `json:"scope"`
		Reason       string `json:"reason" binding:"max=480"`
		BanSeconds   int    `json:"banSeconds"`
		PushCF       bool   `json:"pushCf"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}
	subj := strings.TrimSpace(req.SubjectValue)
	subjType := strings.TrimSpace(req.SubjectType)
	if strings.Contains(subj, "/") {
		pref, err := netip.ParsePrefix(subj)
		if err != nil {
			response.BadRequest(c, "CIDR 网段格式无效")
			return
		}
		subj = pref.Masked().String()
		subjType = "cidr"
	} else {
		norm := normalizeIP(subj)
		if norm == "" {
			response.BadRequest(c, "IP 地址格式无效")
			return
		}
		subj = norm
		if subjType == "" {
			subjType = "ip"
		}
	}
	scope := strings.TrimSpace(req.Scope)
	if scope == "" {
		scope = "global"
	}
	if req.ListType == "ban" && h.Svc.IsWhitelistedForScope(subj, scope) {
		response.BadRequest(c, "该 IP 在当前作用域位于不可封禁白名单中，请先移出白名单")
		return
	}
	var expiresAt *time.Time
	if req.ListType == "ban" && req.BanSeconds > 0 {
		t := time.Now().UTC().Add(time.Duration(req.BanSeconds) * time.Second)
		expiresAt = &t
	}
	cfStatus := "none"
	if scope == "global" && req.ListType == "ban" && req.PushCF && h.Svc.GetCFSyncConfig().Enabled {
		cfStatus = "pending_push"
	}
	uid := base.GetUserID(c)
	uname := c.GetString(base.CtxUserName)
	now := time.Now().UTC()
	row := SecIPList{
		ListType: req.ListType, SubjectType: subjType, SubjectValue: subj, Scope: scope,
		Source: "manual", Reason: strings.TrimSpace(req.Reason), Score: 100, Level: banLevelFromDuration(req.BanSeconds),
		ExpiresAt: expiresAt, CFSyncStatus: cfStatus, Version: 1,
		OperatorID: &uid, OperatorName: uname, CreateTime: now, UpdateTime: now,
	}
	if err := h.Svc.DB.WithContext(c.Request.Context()).Save(&row).Error; err != nil {
		response.FromError(c, err)
		return
	}
	_ = h.Svc.ReloadSnapshot(c.Request.Context())
	h.Svc.BroadcastConfigReload(c.Request.Context())
	response.Ok(c, row)
}

func (h *Handler) DeleteIP(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		response.BadRequest(c, "记录 ID 无效")
		return
	}
	var row SecIPList
	if err := h.Svc.DB.WithContext(c.Request.Context()).First(&row, id).Error; err != nil {
		response.NotFound(c, "记录不存在")
		return
	}
	if row.CFSyncStatus == "synced" || row.CFSyncStatus == "pending_push" || row.CFSyncStatus == "pending_remove" || row.CFSyncStatus == "failed" || row.CFOperationID != "" {
		now := time.Now().UTC()
		_ = h.Svc.DB.WithContext(c.Request.Context()).Model(&SecIPList{}).Where("`id` = ?", id).Updates(map[string]interface{}{
			"expires_at":     now.Add(-time.Second),
			"cf_sync_status": "pending_remove",
			"update_time":    now,
		}).Error
	} else {
		_ = h.Svc.DB.WithContext(c.Request.Context()).Delete(&SecIPList{}, id).Error
	}
	_ = h.Svc.ReloadSnapshot(c.Request.Context())
	h.Svc.BroadcastConfigReload(c.Request.Context())
	response.Ok(c, gin.H{"deleted": true})
}

func (h *Handler) InspectIP(c *gin.Context) {
	ip := strings.TrimSpace(c.Query("ip"))
	data, err := h.Svc.InspectIP7Layers(c.Request.Context(), ip)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Ok(c, data)
}

func (h *Handler) UnbanIPGlobal(c *gin.Context) {
	var req struct {
		IP     string `json:"ip" binding:"required,max=128"`
		Source string `json:"source"`
		Reason string `json:"reason" binding:"required,max=400"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}
	if err := h.Svc.ReleaseIPGlobal(c.Request.Context(), req.IP, req.Source, req.Reason, base.GetUserID(c), c.GetString(base.CtxUserName)); err != nil {
		response.UserError(c, "全链路解封失败", err)
		return
	}
	data, _ := h.Svc.InspectIP7Layers(c.Request.Context(), req.IP)
	response.Ok(c, data)
}

func (h *Handler) ListRules(c *gin.Context) {
	rows := make([]SecPolicyRule, 0)
	if err := h.Svc.DB.WithContext(c.Request.Context()).Order("`priority` ASC, `id` ASC").Find(&rows).Error; err != nil {
		response.FromError(c, err)
		return
	}
	response.Ok(c, rows)
}

func (h *Handler) UpdateRule(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		response.BadRequest(c, "规则 ID 无效")
		return
	}
	var req struct {
		Name        string        `json:"name"`
		Mode        string        `json:"mode" binding:"required,oneof=observe enforce disabled"`
		ScoreDelta  *int          `json:"scoreDelta"`
		WindowSec   *int          `json:"windowSec"`
		Threshold   *int          `json:"threshold"`
		ActionJSON  types.JSONMap `json:"actionJson"`
		MatchJSON   types.JSONMap `json:"matchJson"`
		Description string        `json:"description"`
		Enabled     *bool         `json:"enabled"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}
	updates := map[string]interface{}{
		"mode":        req.Mode,
		"version":     gorm.Expr("`version` + 1"),
		"update_time": time.Now().UTC(),
	}
	if req.ScoreDelta != nil {
		updates["score_delta"] = *req.ScoreDelta
	}
	if req.WindowSec != nil {
		updates["window_sec"] = *req.WindowSec
	}
	if req.Threshold != nil {
		updates["threshold"] = *req.Threshold
	}
	if strings.TrimSpace(req.Name) != "" {
		updates["name"] = strings.TrimSpace(req.Name)
	}
	if req.Description != "" {
		updates["description"] = strings.TrimSpace(req.Description)
	}
	if req.ActionJSON != nil {
		updates["action_json"] = req.ActionJSON
	}
	if req.MatchJSON != nil {
		updates["match_json"] = req.MatchJSON
	}
	if req.Enabled != nil {
		updates["enabled"] = *req.Enabled
	}
	if err := h.Svc.DB.WithContext(c.Request.Context()).Model(&SecPolicyRule{}).Where("`id` = ?", id).Updates(updates).Error; err != nil {
		response.FromError(c, err)
		return
	}
	_ = h.Svc.ReloadSnapshot(c.Request.Context())
	h.Svc.BroadcastConfigReload(c.Request.Context())
	var updated SecPolicyRule
	_ = h.Svc.DB.WithContext(c.Request.Context()).First(&updated, id).Error
	response.Ok(c, updated)
}

func (h *Handler) ResetCircuitBreaker(c *gin.Context) {
	cfg := h.Svc.GetEngineConfig()
	cfg.CircuitBreakerActive = false
	raw, _ := json.Marshal(cfg)
	if err := h.Svc.DB.WithContext(c.Request.Context()).Model(&SecConfigRow{}).Where("`config_key` = 'engine_config'").
		Updates(map[string]interface{}{"config_value": string(raw), "update_by": c.GetString(base.CtxUserName), "update_time": time.Now().UTC()}).Error; err != nil {
		response.FromError(c, err)
		return
	}
	if h.Svc.RDB != nil {
		_ = h.Svc.RDB.Del(c.Request.Context(), KeyAutoBanWindow5m).Err()
	}
	base.ResolveAdminNotification(c.Request.Context(), h.Svc.DB, "sec_risk", "circuit_breaker:autoban_5m")
	_ = h.Svc.ReloadSnapshot(c.Request.Context())
	h.Svc.BroadcastConfigReload(c.Request.Context())
	response.Ok(c, cfg)
}

func (h *Handler) ListHoneypots(c *gin.Context) {
	q := h.Svc.DB.WithContext(c.Request.Context()).Model(&SecHoneypotRule{})
	if kind := strings.TrimSpace(c.Query("kind")); kind != "" {
		q = q.Where("`kind` = ?", kind)
	}
	rows := make([]SecHoneypotRule, 0)
	if err := q.Order("`hit_count` DESC, `id` ASC").Find(&rows).Error; err != nil {
		response.FromError(c, err)
		return
	}
	response.Ok(c, rows)
}

func (h *Handler) SaveHoneypot(c *gin.Context) {
	var id uint64
	if rawID := c.Param("id"); rawID != "" {
		parsed, err := strconv.ParseUint(rawID, 10, 64)
		if err != nil || parsed == 0 {
			response.BadRequest(c, "蜜罐 ID 无效")
			return
		}
		id = parsed
	}
	var req struct {
		Name         string  `json:"name" binding:"required,max=128"`
		Kind         string  `json:"kind" binding:"required,oneof=path_trap decoy_admin robots_bait canary_key"`
		Pattern      string  `json:"pattern" binding:"required,max=255"`
		MatchMode    string  `json:"matchMode" binding:"required,oneof=exact prefix contains"`
		ResponseMode string  `json:"responseMode" binding:"required,oneof=fake_404 fake_env decoy_login tarpit"`
		Action       string  `json:"action" binding:"required,oneof=instant_ban perm_ban score_only"`
		BanSeconds   int     `json:"banSeconds"`
		DecoyBody    *string `json:"decoyBody"`
		Enabled      *bool   `json:"enabled"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}
	pattern := strings.TrimSpace(req.Pattern)
	if req.Kind != "canary_key" {
		if !strings.HasPrefix(pattern, "/") {
			response.BadRequest(c, "路径型蜜罐必须以 / 开头")
			return
		}
		lower := strings.ToLower(pattern)
		// 防误配把真实前台/后台/API 前缀设为蜜罐
		for _, protected := range []string{"/", "/admin", "/api", "/api-go", "/api-nest", "/v1", "/v1beta", "/assets", "/upload", "/.well-known", "/robots.txt"} {
			if lower == protected || lower == protected+"/" {
				response.BadRequest(c, "禁止将真实系统入口配置为蜜罐路径: "+pattern)
				return
			}
		}
	}
	now := time.Now().UTC()
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	if id == 0 {
		row := SecHoneypotRule{
			Name: strings.TrimSpace(req.Name), Kind: req.Kind, Pattern: pattern,
			MatchMode: req.MatchMode, ResponseMode: req.ResponseMode, Action: req.Action,
			BanSeconds: req.BanSeconds, DecoyBody: req.DecoyBody, Enabled: enabled,
			CreateTime: now, UpdateTime: now,
		}
		if err := h.Svc.DB.WithContext(c.Request.Context()).Create(&row).Error; err != nil {
			response.FromError(c, err)
			return
		}
		_ = h.Svc.ReloadSnapshot(c.Request.Context())
		h.Svc.BroadcastConfigReload(c.Request.Context())
		response.Ok(c, row)
		return
	}
	if err := h.Svc.DB.WithContext(c.Request.Context()).Model(&SecHoneypotRule{}).Where("`id` = ?", id).Updates(map[string]interface{}{
		"name": strings.TrimSpace(req.Name), "kind": req.Kind, "pattern": pattern,
		"match_mode": req.MatchMode, "response_mode": req.ResponseMode, "action": req.Action,
		"ban_seconds": req.BanSeconds, "decoy_body": req.DecoyBody, "enabled": enabled, "update_time": now,
	}).Error; err != nil {
		response.FromError(c, err)
		return
	}
	_ = h.Svc.ReloadSnapshot(c.Request.Context())
	h.Svc.BroadcastConfigReload(c.Request.Context())
	var row SecHoneypotRule
	_ = h.Svc.DB.WithContext(c.Request.Context()).First(&row, id).Error
	response.Ok(c, row)
}

func (h *Handler) DeleteHoneypot(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		response.BadRequest(c, "蜜罐 ID 无效")
		return
	}
	if err := h.Svc.DB.WithContext(c.Request.Context()).Delete(&SecHoneypotRule{}, id).Error; err != nil {
		response.FromError(c, err)
		return
	}
	_ = h.Svc.ReloadSnapshot(c.Request.Context())
	h.Svc.BroadcastConfigReload(c.Request.Context())
	response.Ok(c, gin.H{"deleted": true})
}

func (h *Handler) GenerateCanaryKey(c *gin.Context) {
	var req struct {
		Name string `json:"name"`
	}
	_ = c.ShouldBindJSON(&req)
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = "金丝雀诱饵 Key " + time.Now().UTC().Format("0102-1504")
	}
	var raw [16]byte
	_, _ = rand.Read(raw[:])
	key := "sk-terax-canary-" + hex.EncodeToString(raw[:])
	now := time.Now().UTC()
	row := SecHoneypotRule{
		Name: name, Kind: "canary_key", Pattern: key, MatchMode: "exact",
		ResponseMode: "fake_404", Action: "perm_ban", BanSeconds: 0, Enabled: true,
		CreateTime: now, UpdateTime: now,
	}
	if err := h.Svc.DB.WithContext(c.Request.Context()).Create(&row).Error; err != nil {
		response.FromError(c, err)
		return
	}
	_ = h.Svc.ReloadSnapshot(c.Request.Context())
	h.Svc.BroadcastConfigReload(c.Request.Context())
	response.Ok(c, row)
}

func (h *Handler) ListRiskEvents(c *gin.Context) {
	hours := pagination.QueryInt(c, "hours", 24)
	if hours < 1 || hours > 24*90 {
		hours = 24
	}
	limit := pagination.QueryInt(c, "pageSize", 100)
	if limit < 1 || limit > 500 {
		limit = 100
	}
	rows := make([]RiskEventRow, 0)
	if h.Svc.CHGetter == nil || h.Svc.CHGetter() == nil {
		response.OkPage(c, rows, 0)
		return
	}
	chDB := h.Svc.CHGetter()
	where := []string{"`event_time` >= now() - INTERVAL ? HOUR"}
	args := []interface{}{hours}
	if cat := strings.TrimSpace(c.Query("category")); cat != "" {
		where = append(where, "`category` = ?")
		args = append(args, cat)
	}
	if act := strings.TrimSpace(c.Query("action")); act != "" {
		where = append(where, "`action` = ?")
		args = append(args, act)
	}
	if ip := strings.TrimSpace(c.Query("clientIp")); ip != "" {
		where = append(where, "`client_ip` = ?")
		args = append(args, ip)
	}
	cond := strings.Join(where, " AND ")
	qCtx, cancel := context.WithTimeout(c.Request.Context(), 8*time.Second)
	defer cancel()
	var total int64
	_ = chDB.QueryRowContext(qCtx, "SELECT count() FROM `sec_risk_event_log` WHERE "+cond, args...).Scan(&total)
	listArgs := append(append([]interface{}{}, args...), limit)
	res, err := chDB.QueryContext(qCtx, "SELECT `event_time`,`event_id`,`runtime`,`worker_id`,`category`,`rule_code`,`mode`,`action`,`severity`,`client_ip`,`peer_ip`,`subnet`,`method`,`raw_path`,`request_host`,`status_code`,`score_delta`,`total_score`,`ban_seconds`,`user_agent`,`detail` FROM `sec_risk_event_log` WHERE "+cond+" ORDER BY `event_time` DESC LIMIT ?", listArgs...)
	if err != nil {
		response.OkPage(c, rows, 0)
		return
	}
	defer res.Close()
	for res.Next() {
		var r RiskEventRow
		if err := res.Scan(&r.EventTime, &r.EventID, &r.Runtime, &r.WorkerID, &r.Category, &r.RuleCode, &r.Mode, &r.Action, &r.Severity, &r.ClientIP, &r.PeerIP, &r.Subnet, &r.Method, &r.RawPath, &r.RequestHost, &r.StatusCode, &r.ScoreDelta, &r.TotalScore, &r.BanSeconds, &r.UserAgent, &r.Detail); err == nil {
			rows = append(rows, r)
		}
	}
	response.OkPage(c, rows, total)
}

func (h *Handler) ListIncidents(c *gin.Context) {
	pageNum := pagination.QueryInt(c, "pageNum", 1)
	pageSize := pagination.QueryInt(c, "pageSize", 20)
	if pageSize > 200 {
		pageSize = 200
	}
	q := h.Svc.DB.WithContext(c.Request.Context()).Model(&SecRiskIncident{})
	if st := strings.TrimSpace(c.Query("status")); st != "" {
		q = q.Where("`status` = ?", st)
	}
	if cat := strings.TrimSpace(c.Query("category")); cat != "" {
		q = q.Where("`category` = ?", cat)
	}
	if sev := strings.TrimSpace(c.Query("severity")); sev != "" {
		q = q.Where("`severity` = ?", sev)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		response.FromError(c, err)
		return
	}
	rows := make([]SecRiskIncident, 0)
	if err := q.Order("`last_seen_at` DESC, `id` DESC").Offset(pagination.Offset(pageNum, pageSize)).Limit(pageSize).Find(&rows).Error; err != nil {
		response.FromError(c, err)
		return
	}
	response.OkPage(c, rows, total)
}

func (h *Handler) HandleIncident(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		response.BadRequest(c, "工单 ID 无效")
		return
	}
	var req struct {
		Status string `json:"status" binding:"required,oneof=approved rejected resolved false_positive open"`
		Remark string `json:"remark" binding:"max=480"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}
	row, err := h.Svc.HandleIncident(c.Request.Context(), id, req.Status, req.Remark, base.GetUserID(c), c.GetString(base.CtxUserName))
	if err != nil {
		response.UserError(c, "风控工单处置失败", err)
		return
	}
	response.Ok(c, row)
}

func (h *Handler) UnlockAdminLedger(c *gin.Context) {
	adminID, err := strconv.Atoi(c.Param("adminId"))
	if err != nil || adminID <= 0 {
		response.BadRequest(c, "管理员 ID 无效")
		return
	}
	if err := h.Svc.UnlockAdminLedger(c.Request.Context(), adminID); err != nil {
		response.FromError(c, err)
		return
	}
	base.ResolveAdminNotification(c.Request.Context(), h.Svc.DB, "sec_risk", fmt.Sprintf("ledger_burst:%d", adminID))
	h.Svc.notifySSE("ledger_unlocked")
	response.Ok(c, gin.H{"unlocked": true, "adminId": adminID})
}

func (h *Handler) ListAuditCheckpoints(c *gin.Context) {
	pageNum := pagination.QueryInt(c, "pageNum", 1)
	pageSize := pagination.QueryInt(c, "pageSize", 20)
	if pageSize > 200 {
		pageSize = 200
	}
	q := h.Svc.DB.WithContext(c.Request.Context()).Model(&SecAuditCheckpoint{})
	var total int64
	if err := q.Count(&total).Error; err != nil {
		response.FromError(c, err)
		return
	}
	rows := make([]SecAuditCheckpoint, 0)
	if err := q.Order("`id` DESC").Offset(pagination.Offset(pageNum, pageSize)).Limit(pageSize).Find(&rows).Error; err != nil {
		response.FromError(c, err)
		return
	}
	response.OkPage(c, rows, total)
}

func (h *Handler) VerifyAuditChain(c *gin.Context) {
	var req struct {
		StartSeq uint64 `json:"startSeq"`
		EndSeq   uint64 `json:"endSeq"`
	}
	_ = c.ShouldBindJSON(&req)
	res, err := base.VerifySecurityAuditChain(c.Request.Context(), h.Svc.DB, req.StartSeq, req.EndSeq)
	if err != nil {
		response.FromError(c, err)
		return
	}
	response.Ok(c, res)
}

func (h *Handler) TriggerArchiveNow(c *gin.Context) {
	cp, err := h.Svc.ArchiveAuditBatchToRustFS(c.Request.Context())
	if err != nil {
		response.UserError(c, "触发异地归档失败", err)
		return
	}
	if cp == nil {
		response.Ok(c, gin.H{"archived": false, "msg": "暂无未归档的安全审计记录"})
		return
	}
	response.Ok(c, gin.H{"archived": true, "checkpoint": cp})
}

func (h *Handler) TestRustFS(c *gin.Context) {
	saved := h.Svc.GetRustFSConfig()
	var cfg RustFSWORMConfig
	if err := c.ShouldBindJSON(&cfg); err != nil {
		cfg = saved
	} else if strings.TrimSpace(cfg.SecretKey) == "" {
		// 仅当目标 Endpoint 与 AccessKey 与已保存配置完全一致时才允许复用已存储密钥，防止重签预言机/凭据外泄
		if strings.EqualFold(strings.TrimSpace(cfg.Endpoint), strings.TrimSpace(saved.Endpoint)) &&
			strings.TrimSpace(cfg.AccessKey) == strings.TrimSpace(saved.AccessKey) {
			cfg.SecretKey = saved.SecretKey
		} else {
			response.BadRequest(c, "变更 RustFS 目标地址或 AccessKey 时必须重新提供 SecretKey")
			return
		}
	}
	res, err := h.Svc.TestRustFSConnection(c.Request.Context(), cfg)
	if err != nil {
		response.UserError(c, "RustFS 连通性测试失败", err)
		return
	}
	response.Ok(c, res)
}

var allowedConfigKeys = map[string]bool{
	"engine_config":           true,
	"cf_sync_config":          true,
	"rustfs_worm_config":      true,
	"turnstile_global_config": true,
	"antifraud_config":        true,
}

func (h *Handler) GetConfigs(c *gin.Context) {
	snap := h.Svc.Snapshot()
	response.Ok(c, gin.H{
		"engine_config":           snap.engine,
		"cf_sync_config":          buildCFSyncConfigView(snap.cfSync),
		"rustfs_worm_config":      buildRustFSWORMConfigView(snap.rustfs),
		"turnstile_global_config": buildTurnstileGlobalConfigView(snap.turnstile),
		"antifraud_config":        snap.antifraud,
	})
}

func (h *Handler) SaveConfig(c *gin.Context) {
	key := strings.TrimSpace(c.Param("key"))
	if !allowedConfigKeys[key] {
		response.BadRequest(c, "不支持的配置项: "+key)
		return
	}
	var body map[string]interface{}
	if err := c.ShouldBindJSON(&body); err != nil {
		response.BindError(c, err)
		return
	}
	raw, err := sealConfigPayloadForStorage(key, body, h.Svc.Snapshot())
	if err != nil {
		response.BadRequest(c, "配置加密或编码失败: "+err.Error())
		return
	}
	now := time.Now().UTC()
	uname := c.GetString(base.CtxUserName)
	if err := h.Svc.DB.WithContext(c.Request.Context()).Exec(
		"INSERT INTO `sec_config` (`config_key`,`config_value`,`update_by`,`create_time`,`update_time`) VALUES (?,?,?,UTC_TIMESTAMP(3),UTC_TIMESTAMP(3)) ON DUPLICATE KEY UPDATE `config_value`=VALUES(`config_value`),`update_by`=VALUES(`update_by`),`update_time`=UTC_TIMESTAMP(3)",
		key, string(raw), uname,
	).Error; err != nil {
		response.FromError(c, err)
		return
	}
	_ = h.Svc.ReloadSnapshot(c.Request.Context())
	h.Svc.BroadcastConfigReload(c.Request.Context())
	response.Ok(c, gin.H{"saved": true, "key": key, "updatedAt": now.Format(time.RFC3339)})
}

func (h *Handler) TestCF(c *gin.Context) {
	saved := h.Svc.GetCFSyncConfig()
	var cfg CFSyncConfig
	if err := c.ShouldBindJSON(&cfg); err != nil {
		cfg = saved
	} else if strings.TrimSpace(cfg.APIToken) == "" {
		// 仅当 AccountID 与已保存配置一致时才允许复用已存储 Cloudflare Token
		if strings.EqualFold(strings.TrimSpace(cfg.AccountID), strings.TrimSpace(saved.AccountID)) {
			cfg.APIToken = saved.APIToken
		} else {
			response.BadRequest(c, "变更 Cloudflare Account ID 时必须重新提供 API Token")
			return
		}
	}
	res, err := h.Svc.TestCloudflareConnection(c.Request.Context(), cfg)
	if err != nil {
		response.UserError(c, "Cloudflare 连通性测试失败", err)
		return
	}
	response.Ok(c, res)
}

func (h *Handler) ReconcileCF(c *gin.Context) {
	count, err := h.Svc.ReconcileCloudflareQueue(c.Request.Context())
	if err != nil {
		response.FromError(c, err)
		return
	}
	response.Ok(c, gin.H{"queued": count})
}

func (h *Handler) CFWAFTemplates(c *gin.Context) {
	response.Ok(c, BuildRecommendedCFWAFRules(c.Query("listV4"), c.Query("listV6")))
}
