package base

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"terax_server/config"
	"terax_server/pkg/logger"
	rds "terax_server/pkg/redis"
	"terax_server/pkg/response"
	"terax_server/pkg/tracehdr"
	"terax_server/pkg/types"
)

const apiAccessConfigKey = "api_access_monitor"
const apiAccessQueueSize = 5000
const apiAccessBatchSize = 200
const apiAccessRetentionHours = 14 * 24

type apiAccessInputError struct{ message string }

func (e *apiAccessInputError) Error() string     { return e.message }
func invalidAPIAccessInput(message string) error { return &apiAccessInputError{message: message} }

type APIAccessExemption struct {
	Method string `json:"method" binding:"required"`
	Path   string `json:"path" binding:"required"`
}

type APIAccessConfig struct {
	Enabled       bool                 `json:"enabled"`
	ThresholdMS   int                  `json:"thresholdMs"`
	IgnoreStreams bool                 `json:"ignoreStreams"`
	Exemptions    []APIAccessExemption `json:"exemptions"`
}

type apiAccessConfigInput struct {
	Enabled       *bool                `json:"enabled" binding:"required"`
	ThresholdMS   *int                 `json:"thresholdMs" binding:"required,min=1,max=4294967295"`
	IgnoreStreams *bool                `json:"ignoreStreams" binding:"required"`
	Exemptions    []APIAccessExemption `json:"exemptions" binding:"required,max=100,dive"`
}

func (input apiAccessConfigInput) config() (APIAccessConfig, error) {
	if input.Enabled == nil || input.ThresholdMS == nil || input.IgnoreStreams == nil || input.Exemptions == nil {
		return APIAccessConfig{}, invalidAPIAccessInput("API 访问配置缺少必填字段")
	}
	return APIAccessConfig{Enabled: *input.Enabled, ThresholdMS: *input.ThresholdMS, IgnoreStreams: *input.IgnoreStreams, Exemptions: input.Exemptions}, nil
}

var builtInAPIAccessExemptions = []APIAccessExemption{
	{Method: http.MethodPost, Path: "/relay/access-domains/probe"},
	{Method: http.MethodGet, Path: "/relay/image-playground/tasks/:id/wait"},
	{Method: http.MethodGet, Path: "/relay/public-media/videos/:id/content"},
	{Method: http.MethodGet, Path: "/monitor/diag/report"},
	{Method: http.MethodGet, Path: "/monitor/diag/realtime"},
	{Method: http.MethodGet, Path: "/monitor/diagnostics/realtime"},
}

func matchBuiltInAPIAccessExemption(method, path, route string) string {
	for _, rule := range builtInAPIAccessExemptions {
		if rule.Method == method && (path == rule.Path || route == rule.Path) {
			return rule.Method + " " + rule.Path
		}
	}
	return ""
}

func defaultAPIAccessConfig() APIAccessConfig {
	exemptions := []APIAccessExemption{
		{Method: "GET", Path: "/monitor/diagnostics/cpu-profile"},
		{Method: "GET", Path: "/monitor/diag/cpu-profile"},
	}
	exemptions = append(exemptions, builtInAPIAccessExemptions...)
	return APIAccessConfig{Enabled: true, ThresholdMS: 2000, IgnoreStreams: true, Exemptions: exemptions}
}

type apiAccessPolicy struct {
	Config   APIAccessConfig
	Patterns []*regexp.Regexp
}

func buildAPIAccessPolicy(cfg APIAccessConfig) (*apiAccessPolicy, error) {
	if cfg.ThresholdMS < 1 || uint64(cfg.ThresholdMS) > math.MaxUint32 || len(cfg.Exemptions) > 100 || cfg.Exemptions == nil {
		return nil, invalidAPIAccessInput("阈值须为 1 到 4294967295 毫秒,豁免规则最多 100 条")
	}
	policy := &apiAccessPolicy{Config: cfg, Patterns: make([]*regexp.Regexp, 0, len(cfg.Exemptions))}
	policy.Config.Exemptions = append(make([]APIAccessExemption, 0, len(cfg.Exemptions)), cfg.Exemptions...)
	for index, rule := range policy.Config.Exemptions {
		if !validAPIAccessMethod(rule.Method, true) || len(rule.Path) > 512 || !strings.HasPrefix(rule.Path, "/") || strings.ContainsAny(rule.Path, "?\r\n\t ") {
			return nil, invalidAPIAccessInput(fmt.Sprintf("第 %d 条豁免规则无效:请选择请求方法,路径须以 / 开头且不含参数或空格", index+1))
		}
		rule.Path = apiAccessRoute(rule.Path)
		policy.Config.Exemptions[index] = rule
		pattern := "^" + strings.ReplaceAll(regexp.QuoteMeta(rule.Path), `\*`, ".*") + "$"
		policy.Patterns = append(policy.Patterns, regexp.MustCompile(pattern))
	}
	return policy, nil
}

func validAPIAccessMethod(method string, allowAll bool) bool {
	switch method {
	case "GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS", "WS":
		return true
	case "*":
		return allowAll
	}
	return false
}

func apiAccessPath(path, apiPrefix string) string {
	path = strings.SplitN(path, "?", 2)[0]
	for _, prefix := range []string{apiPrefix, "/api-go", "/api-nest", "/api"} {
		if prefix != "" && (path == prefix || strings.HasPrefix(path, prefix+"/")) {
			path = strings.TrimPrefix(path, prefix)
			break
		}
	}
	if path == "" {
		path = "/"
	}
	return apiAccessText(path, 512)
}

func apiAccessText(value string, limit int) string {
	if len(value) <= limit {
		return value
	}
	value = value[:limit]
	for !utf8.ValidString(value) && len(value) > 0 {
		value = value[:len(value)-1]
	}
	return value
}

func apiAccessRoute(route string) string {
	parts := strings.Split(route, "/")
	for index, part := range parts {
		if strings.HasPrefix(part, ":") {
			parts[index] = ":id"
		}
	}
	return strings.Join(parts, "/")
}

func apiAccessMatchedRoute(route string) string {
	parts := strings.Split(apiAccessRoute(route), "/")
	for index, part := range parts {
		if strings.HasPrefix(part, "*") {
			parts[index] = "*"
		}
	}
	return strings.Join(parts, "/")
}

func (p *apiAccessPolicy) classify(method, path, route string, duration int64, stream, relayForward bool) (bool, string) {
	if p.Config.IgnoreStreams && stream {
		return false, "stream"
	}
	if exemption := matchBuiltInAPIAccessExemption(method, path, route); exemption != "" {
		return false, exemption
	}
	for index, rule := range p.Config.Exemptions {
		if (rule.Method == "*" || rule.Method == method) && (p.Patterns[index].MatchString(path) || p.Patterns[index].MatchString(route)) {
			return false, rule.Method + " " + rule.Path
		}
	}
	if relayForward {
		return false, apiAccessRelayExemption
	}
	return p.Config.Enabled && duration >= int64(p.Config.ThresholdMS), ""
}

// apiAccessRelayExemption 模型转发入口的固定豁免原因, 与 NestJS classifyApiAccess 同值
const apiAccessRelayExemption = "relay"

const apiAccessRelayForwardKey = "api_access_relay_forward"

func MarkAPIAccessRelayForward(c *gin.Context) {
	c.Set(apiAccessRelayForwardKey, true)
}

type APIAccessRow struct {
	securityOnly    bool
	Timestamp       int64   `json:"timestamp"`
	EventID         string  `json:"event_id"`
	Runtime         string  `json:"runtime"`
	WorkerID        string  `json:"worker_id"`
	Method          string  `json:"method"`
	Path            string  `json:"path"`
	Route           string  `json:"route"`
	Query           string  `json:"query"`
	StatusCode      int     `json:"status_code"`
	DurationMS      int64   `json:"duration_ms"`
	ThresholdMS     int     `json:"threshold_ms"`
	IsSlow          uint8   `json:"is_slow"`
	Exemption       string  `json:"exemption"`
	Aborted         uint8   `json:"aborted"`
	IP              string  `json:"client_ip"`
	UserAgent       string  `json:"user_agent"`
	TraceID         string  `json:"trace_id"`
	ClientRequestID string  `json:"client_request_id"`
	AdminUserID     uint64  `json:"admin_user_id"`
	AdminUserName   string  `json:"admin_user_name"`
	AdminSessionID  string  `json:"admin_session_id"`
	AdminTokenHash  string  `json:"admin_token_hash"`
	AdminAuthState  string  `json:"admin_auth_state"`
	PeerIP          string  `json:"peer_ip"`
	RequestHost     string  `json:"request_host"`
	BusinessCode    *int32  `json:"business_code"`
	ResponseBytes   *uint64 `json:"response_bytes"`
	AuditDetail     string  `json:"audit_detail"`
}

type apiAccessAdminIdentity struct {
	UserID                                uint64
	UserName, SessionID, TokenHash, State string
	AuditDetail                           string
}

type apiAccessAdminRequestKey struct{}
type apiAccessTransportRequestKey struct{}

const apiAccessAdminContextKey = "api_access_admin_identity"
const apiAccessAuditDetailKey = "api_access_audit_detail"

// MarkAPIAccessAdminAttempt 只记录认证尝试的指纹,未验证 claims 不参与身份归属.
func MarkAPIAccessAdminAttempt(c *gin.Context, token string) {
	c.Set(apiAccessAdminContextKey, apiAccessAdminIdentity{TokenHash: apiAccessTokenHash(token), State: "rejected"})
}

// SetAPIAccessAdmin 仅在既有认证链通过后调用,不代替身份校验.
func SetAPIAccessAdmin(c *gin.Context, userID int, userName, sessionID, token string) {
	c.Set(apiAccessAdminContextKey, apiAccessAdminIdentity{UserID: uint64(userID), UserName: userName, SessionID: sessionID, TokenHash: apiAccessTokenHash(token), State: "verified"})
}

func apiAccessTokenHash(token string) string {
	if token == "" {
		return ""
	}
	hash := sha256.Sum256([]byte(token))
	return hex.EncodeToString(hash[:])
}

// WrapAPIAccessHTTP 为直接使用 net/http 的认证入口携带诊断身份,不包装 ResponseWriter.
func WrapAPIAccessHTTP(handler http.HandlerFunc) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx, capture := captureAPIAccessAdminContext(c)
		defer capture()
		handler(c.Writer, c.Request.WithContext(ctx))
	}
}

func captureAPIAccessAdminContext(c *gin.Context) (context.Context, func()) {
	identity := &apiAccessAdminIdentity{}
	if value, exists := c.Get(apiAccessAdminContextKey); exists {
		*identity = value.(apiAccessAdminIdentity)
	}
	ctx := context.WithValue(c.Request.Context(), apiAccessAdminRequestKey{}, identity)
	peer, _, err := net.SplitHostPort(c.Request.RemoteAddr)
	if err != nil {
		peer = c.Request.RemoteAddr
	}
	ctx = context.WithValue(ctx, apiAccessTransportRequestKey{}, APIAccessRow{
		Method: c.Request.Method, Path: c.Request.URL.Path,
		IP: apiAccessText(c.ClientIP(), 128), PeerIP: apiAccessText(peer, 128),
		UserAgent: apiAccessText(c.Request.UserAgent(), 512), RequestHost: apiAccessText(c.Request.Host, 255),
		ClientRequestID: apiAccessText(c.GetHeader("X-Client-Request-Id"), 128),
	})
	return ctx, func() {
		c.Set(apiAccessAdminContextKey, *identity)
		if identity.AuditDetail != "" {
			c.Set(apiAccessAuditDetailKey, identity.AuditDetail)
		}
	}
}

// markAPIAccessSessionIssued 在注册 Redis 会话成功后落签发阶段,后续在线/登录日志失败仍可关联.
func markAPIAccessSessionIssued(ctx context.Context, userID int, userName, sessionID, token, authMethod, phase string) {
	if identity, ok := ctx.Value(apiAccessAdminRequestKey{}).(*apiAccessAdminIdentity); ok {
		*identity = apiAccessAdminIdentity{UserID: uint64(userID), UserName: userName, SessionID: sessionID, TokenHash: apiAccessTokenHash(token), State: "verified",
			AuditDetail: fmt.Sprintf(`{"action":"session_issued","resource":"admin_session","userId":%d,"sessionId":%q,"authMethod":%q,"phase":%q}`, userID, sessionID, authMethod, phase)}
	}
}

func MarkRequestAPIAccessAdminAttempt(r *http.Request, token string) {
	if identity, ok := r.Context().Value(apiAccessAdminRequestKey{}).(*apiAccessAdminIdentity); ok {
		*identity = apiAccessAdminIdentity{TokenHash: apiAccessTokenHash(token), State: "rejected"}
	}
}

func SetRequestAPIAccessAdmin(r *http.Request, userID int, userName, sessionID, token string) {
	if identity, ok := r.Context().Value(apiAccessAdminRequestKey{}).(*apiAccessAdminIdentity); ok {
		*identity = apiAccessAdminIdentity{UserID: uint64(userID), UserName: userName, SessionID: sessionID, TokenHash: apiAccessTokenHash(token), State: "verified"}
	}
}

// WebSocketAuditSnapshot copies verified identity and transport metadata without retaining request/context/token.
func WebSocketAuditSnapshot(r *http.Request) APIAccessRow {
	row, _ := r.Context().Value(apiAccessTransportRequestKey{}).(APIAccessRow)
	if identity, ok := r.Context().Value(apiAccessAdminRequestKey{}).(*apiAccessAdminIdentity); ok {
		row.AdminUserID, row.AdminUserName, row.AdminSessionID = identity.UserID, identity.UserName, identity.SessionID
		row.AdminTokenHash, row.AdminAuthState = identity.TokenHash, identity.State
	}
	row.Path = apiAccessPath(r.URL.Path, config.C.App.APIPrefix)
	row.Route = row.Path
	return row
}

// RecordWebSocketAudit uses the existing bounded asynchronous access-log queue.
func RecordWebSocketAudit(snapshot APIAccessRow, detail map[string]interface{}, duration time.Duration) {
	s := apiAccessService.Load()
	if s == nil || s.closed.Load() {
		return
	}
	if !s.policy.Load().Config.Enabled && detail["action"] != "connected" && detail["action"] != "closed" {
		return
	}
	data, err := json.Marshal(detail)
	if err != nil {
		logger.L.Errorf("[APIAccess] WS 审计元数据编码失败: %+v", err)
		return
	}
	if len(data) > 65536 {
		data = []byte(`{"truncated":true}`)
	}
	snapshot.Timestamp, snapshot.EventID = time.Now().UTC().UnixMilli(), uuid.NewString()
	snapshot.Runtime, snapshot.WorkerID, snapshot.Method = "go", s.workerID, "WS"
	snapshot.StatusCode, snapshot.BusinessCode, snapshot.ResponseBytes = 0, nil, nil
	snapshot.DurationMS = min(max(duration.Milliseconds(), 0), int64(math.MaxUint32))
	snapshot.Query, snapshot.AuditDetail = "", string(data)
	snapshot.securityOnly = !s.policy.Load().Config.Enabled
	select {
	case s.queue <- snapshot:
	default:
		logger.AggWarnf("api_access.queue_full", "[APIAccess] 队列已满 max=%d,丢弃本条 WS 审计", apiAccessQueueSize)
	}
}

// SetAPIAccessAuditDetail 仅接收操作/资源标识等元数据,禁止传入凭据或业务正文.
func SetAPIAccessAuditDetail(c *gin.Context, detail map[string]interface{}) {
	data, err := json.Marshal(detail)
	if err != nil {
		logger.L.Errorf("[APIAccess] 审计元数据编码失败: %+v", err)
		return
	}
	c.Set("security_audit_detail_full", string(data))
	if len(data) > 65536 {
		logger.AggWarnf("api_access.audit_detail_limit", "[APIAccess] 审计元数据超出 65536 字节,仅保留截断标记")
		data = []byte(`{"truncated":true}`)
	}
	c.Set(apiAccessAuditDetailKey, string(data))
}

func apiAccessSafeQuery(query string) string {
	parts := strings.Split(query, "&")
	for index, part := range parts {
		name, _, hasValue := strings.Cut(part, "=")
		decoded, err := url.QueryUnescape(name)
		if err != nil {
			decoded = name
		}
		switch strings.ToLower(decoded) {
		case "token", "access_token", "refresh_token", "id_token", "api_key", "apikey", "key", "authorization", "password", "passwd", "client_secret", "ticket", "code":
			if hasValue {
				parts[index] = name + "=[redacted]"
			}
		}
	}
	return apiAccessText(strings.Join(parts, "&"), 2048)
}

func populateAPIAccessAudit(c *gin.Context, row *APIAccessRow) {
	if value, ok := c.Get(apiAccessAdminContextKey); ok {
		identity := value.(apiAccessAdminIdentity)
		row.AdminUserID, row.AdminUserName, row.AdminSessionID = identity.UserID, identity.UserName, identity.SessionID
		row.AdminTokenHash, row.AdminAuthState = identity.TokenHash, identity.State
	}
	peer, _, err := net.SplitHostPort(c.Request.RemoteAddr)
	if err != nil {
		peer = c.Request.RemoteAddr
	}
	row.PeerIP, row.RequestHost = apiAccessText(peer, 128), apiAccessText(c.Request.Host, 255)
	if value, exists := c.Get(response.APIAccessBusinessCodeKey); exists {
		code := int32(value.(int))
		row.BusinessCode = &code
	}
	if size := c.Writer.Size(); size >= 0 {
		bytes := uint64(size)
		row.ResponseBytes = &bytes
	}
	row.AuditDetail = c.GetString(apiAccessAuditDetailKey)
}

type APIAccessService struct {
	DB        *gorm.DB
	CH        *chConn
	workerID  string
	apiPrefix string
	policy    atomic.Pointer[apiAccessPolicy]
	queue     chan APIAccessRow
	cancel    context.CancelFunc
	done      chan struct{}
	closed    atomic.Bool
	retryAt   time.Time
}

var apiAccessService atomic.Pointer[APIAccessService]

func NewAPIAccessService(db *gorm.DB, ch *ClickHouseMonitorService, workerID string) *APIAccessService {
	policy, _ := buildAPIAccessPolicy(defaultAPIAccessConfig())
	ctx, cancel := context.WithCancel(context.Background())
	s := &APIAccessService{DB: db, CH: ch.relay, workerID: workerID, apiPrefix: config.C.App.APIPrefix,
		queue: make(chan APIAccessRow, apiAccessQueueSize), cancel: cancel, done: make(chan struct{})}
	s.policy.Store(policy)
	if _, err := s.LoadConfig(ctx); err != nil {
		logger.L.Errorf("[APIAccess] 配置加载失败: %+v", err)
	}
	apiAccessService.Store(s)
	go s.run(ctx)
	if !config.C.App.DisableCron {
		go func() {
			ticker := time.NewTicker(time.Hour)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					s.cleanupSecurityAudit(ctx)
				}
			}
		}()
	}
	return s
}

// IsSlowAPIRequest 旧诊断视图也使用全局阈值和豁免规则.
func IsSlowAPIRequest(method, path string, duration time.Duration) bool {
	s := apiAccessService.Load()
	if s == nil {
		return duration >= 2*time.Second
	}
	path = apiAccessPath(path, s.apiPrefix)
	slow, _ := s.policy.Load().classify(method, path, path, duration.Milliseconds(), false, false)
	return slow
}

func APIAccess() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		path, query := c.Request.URL.Path, c.Request.URL.RawQuery
		c.Next()
		s := apiAccessService.Load()
		if s == nil || s.closed.Load() {
			return
		}
		policy := s.policy.Load()
		if !policy.Config.Enabled {
			return
		}
		path = apiAccessPath(path, s.apiPrefix)
		route := apiAccessMatchedRoute(apiAccessPath(c.FullPath(), s.apiPrefix))
		if c.FullPath() == "" {
			route = path
		}
		duration := min(time.Since(start).Milliseconds(), int64(math.MaxUint32))
		stream := strings.HasPrefix(c.Writer.Header().Get("Content-Type"), "text/event-stream") || c.Writer.Status() == 101
		slow, exemption := policy.classify(c.Request.Method, path, route, duration, stream, c.GetBool(apiAccessRelayForwardKey))
		row := APIAccessRow{Timestamp: time.Now().UTC().UnixMilli(), EventID: uuid.NewString(), Runtime: "go", WorkerID: s.workerID,
			Method: apiAccessText(c.Request.Method, 16), Path: path, Route: route, Query: apiAccessSafeQuery(query),
			StatusCode: c.Writer.Status(), DurationMS: duration, ThresholdMS: policy.Config.ThresholdMS, Exemption: exemption,
			IP: apiAccessText(c.ClientIP(), 128), UserAgent: apiAccessText(c.Request.UserAgent(), 512),
			TraceID: apiAccessText(c.Writer.Header().Get(tracehdr.Header), 128), ClientRequestID: apiAccessText(c.GetHeader("X-Client-Request-Id"), 128)}
		populateAPIAccessAudit(c, &row)
		if slow {
			row.IsSlow = 1
		}
		if c.Request.Context().Err() != nil {
			row.Aborted = 1
		}
		select {
		case s.queue <- row:
		default:
			logger.AggWarnf("api_access.queue_full", "[APIAccess] 队列已满 max=%d,丢弃本条访问记录", apiAccessQueueSize)
		}
	}
}

func (s *APIAccessService) LoadConfig(ctx context.Context) (APIAccessConfig, error) {
	previous := s.policy.Load()
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var row struct {
		Value string `gorm:"column:config_value"`
	}
	result := s.DB.WithContext(ctx).Table("sys_config").Select("config_value").Where("config_key = ?", apiAccessConfigKey).Limit(1).Find(&row)
	if result.Error != nil {
		return APIAccessConfig{}, result.Error
	}
	cfg := defaultAPIAccessConfig()
	if result.RowsAffected > 0 {
		var input apiAccessConfigInput
		if err := json.Unmarshal([]byte(row.Value), &input); err != nil {
			return APIAccessConfig{}, fmt.Errorf("解析 API 访问配置: %w", err)
		}
		var err error
		cfg, err = input.config()
		if err != nil {
			return APIAccessConfig{}, err
		}
	}
	policy, err := buildAPIAccessPolicy(cfg)
	if err != nil {
		return APIAccessConfig{}, err
	}
	s.policy.CompareAndSwap(previous, policy)
	return s.policy.Load().Config, nil
}

func (s *APIAccessService) SaveConfig(ctx context.Context, cfg APIAccessConfig) error {
	policy, err := buildAPIAccessPolicy(cfg)
	if err != nil {
		return err
	}
	data, err := json.Marshal(policy.Config)
	if err != nil {
		return err
	}
	if len(data) > 65535 {
		return invalidAPIAccessInput("豁免规则内容过长,请减少规则")
	}
	if err := s.DB.WithContext(ctx).Exec("INSERT INTO sys_config (config_name,config_key,config_value,config_type,create_by,create_time,update_by,update_time,remark) VALUES (?, ?, ?, 'N', 'system', UTC_TIMESTAMP(), 'system', UTC_TIMESTAMP(), 'API访问监控配置') ON DUPLICATE KEY UPDATE config_value=VALUES(config_value),update_time=UTC_TIMESTAMP()", apiAccessConfigKey, apiAccessConfigKey, string(data)).Error; err != nil {
		return err
	}
	s.policy.Store(policy)
	if err := rds.Client.Publish(ctx, APIAccessConfigChannel, `{"entity":"api_access_config","action":"reload"}`).Err(); err != nil {
		return fmt.Errorf("API 访问配置已保存,广播失败: %w", err)
	}
	return nil
}

func (s *APIAccessService) run(ctx context.Context) {
	defer close(s.done)
	sub := rds.Client.Subscribe(ctx, APIAccessConfigChannel)
	defer sub.Close()
	messages := sub.Channel()
	tick := time.NewTicker(5 * time.Second)
	refresh := time.NewTicker(10 * time.Second)
	defer tick.Stop()
	defer refresh.Stop()
	batch := make([]APIAccessRow, 0, apiAccessBatchSize)
	for {
		select {
		case row := <-s.queue:
			batch = append(batch, row)
			if len(batch) >= apiAccessBatchSize {
				s.writeBatch(ctx, batch)
				batch = batch[:0]
			}
		case <-tick.C:
			s.writeBatch(ctx, batch)
			batch = batch[:0]
		case <-refresh.C:
			if _, err := s.LoadConfig(ctx); err != nil {
				logger.AggWarnf("api_access.config", "[APIAccess] 配置刷新失败: %+v", err)
			}
		case message, ok := <-messages:
			if !ok {
				messages = nil
				continue
			}
			var event struct{ Entity, Action string }
			if err := json.Unmarshal([]byte(message.Payload), &event); err != nil {
				logger.L.Errorf("[APIAccess] 配置广播解析失败: %+v", err)
				continue
			}
			if event.Entity == "api_access_config" && event.Action == "reload" {
				if _, err := s.LoadConfig(ctx); err != nil {
					logger.L.Errorf("[APIAccess] 配置广播刷新失败: %+v", err)
				}
			}
		case <-ctx.Done():
			shutdown, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			for len(s.queue) > 0 && shutdown.Err() == nil {
				batch = append(batch, <-s.queue)
				if len(batch) >= apiAccessBatchSize {
					s.writeBatch(shutdown, batch)
					batch = batch[:0]
				}
			}
			s.writeBatch(shutdown, batch)
			cancel()
			return
		}
	}
}

func (s *APIAccessService) writeBatch(ctx context.Context, batch []APIAccessRow) {
	if len(batch) == 0 {
		return
	}
	s.persistSessionLifecycle(ctx, batch)
	accessBatch := make([]APIAccessRow, 0, len(batch))
	for _, row := range batch {
		if !row.securityOnly {
			accessBatch = append(accessBatch, row)
		}
	}
	batch = accessBatch
	if len(batch) == 0 {
		return
	}
	if time.Now().Before(s.retryAt) {
		logger.AggWarnf("api_access.write_backoff", "[APIAccess] 写入失败退避中,本批 %d 条访问记录未写入", len(batch))
		return
	}
	if !s.CH.enabled.Load() || s.CH.db == nil {
		logger.AggWarnf("api_access.ch_unavailable", "[APIAccess] 分析库不可用,本批 %d 条访问记录未写入", len(batch))
		return
	}
	groups := make([]string, len(batch))
	args := make([]interface{}, 0, len(batch)*28)
	for index, row := range batch {
		groups[index] = "(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)"
		args = append(args, time.UnixMilli(row.Timestamp).UTC(), row.EventID, row.Runtime, row.WorkerID, row.Method, row.Path, row.Route, row.Query,
			row.StatusCode, row.DurationMS, row.ThresholdMS, row.IsSlow, row.Exemption, row.Aborted, row.IP, row.UserAgent, row.TraceID, row.ClientRequestID,
			row.AdminUserID, row.AdminUserName, row.AdminSessionID, row.AdminTokenHash, row.AdminAuthState, row.PeerIP, row.RequestHost, row.BusinessCode, row.ResponseBytes, row.AuditDetail)
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	_, err := s.CH.db.ExecContext(ctx, "INSERT INTO biz_api_access_log (event_time,event_id,runtime,worker_id,method,path,route,query,status_code,duration_ms,threshold_ms,is_slow,exemption,aborted,client_ip,user_agent,trace_id,client_request_id,admin_user_id,admin_user_name,admin_session_id,admin_token_hash,admin_auth_state,peer_ip,request_host,business_code,response_bytes,audit_detail) VALUES "+strings.Join(groups, ","), args...)
	if err != nil {
		s.retryAt = time.Now().Add(5 * time.Second)
		logger.AggWarnf("api_access.write_failed", "[APIAccess] 批量写入失败 rows=%d,本批不重放: %+v", len(batch), err)
	}
}

func (s *APIAccessService) Shutdown() {
	s.closed.Store(true)
	s.cancel()
	select {
	case <-s.done:
	case <-time.After(3 * time.Second):
		logger.L.Warn("[APIAccess] 关停等待超时,放弃剩余访问记录")
	}
}

type APIAccessQuery struct {
	Hours       int    `form:"hours"`
	PageSize    int    `form:"pageSize"`
	Path        string `form:"path"`
	Method      string `form:"method"`
	Runtime     string `form:"runtime"`
	State       string `form:"state"`
	StatusCode  *int   `form:"statusCode"`
	MinDuration int64  `form:"minDuration"`
	Sort        string `form:"sort"`
	Cursor      string `form:"cursor"`
	EndTime     string `form:"endTime"`
	ClientIP    string `form:"clientIp"`
	UserName    string `form:"userName"`
	SessionID   string `form:"sessionId"`
}

type apiAccessCursor struct {
	Timestamp int64  `json:"timestamp"`
	EventID   string `json:"eventId"`
	Duration  int64  `json:"duration"`
	Sort      string `json:"sort"`
}

type apiAccessSelectedEvent struct {
	Timestamp types.IntID `json:"timestamp" binding:"required,min=1,max=10413791999999"`
	EventID   string      `json:"eventId" binding:"required,len=36"`
}

type apiAccessDeleteInput struct {
	Records []apiAccessSelectedEvent `json:"records" binding:"required,min=1,max=1000,dive"`
}

func (s *APIAccessService) Delete(ctx context.Context, records []apiAccessSelectedEvent) error {
	start, end := int64(records[0].Timestamp), int64(records[0].Timestamp)
	args := make([]interface{}, 0, 2+len(records)*2)
	placeholders := make([]string, 0, len(records))
	for _, record := range records {
		id, err := uuid.Parse(record.EventID)
		if err != nil {
			return invalidAPIAccessInput("访问记录 ID 无效")
		}
		timestamp := int64(record.Timestamp)
		start, end = min(start, timestamp), max(end, timestamp)
		args = append(args, time.UnixMilli(timestamp).UTC(), id.String())
		placeholders = append(placeholders, "(?,?)")
	}
	args = append([]interface{}{time.UnixMilli(start).UTC(), time.UnixMilli(end).UTC()}, args...)
	return s.mutateLogs(ctx, "DELETE FROM biz_api_access_log WHERE event_time >= ? AND event_time <= ? AND (event_time,event_id) IN ("+strings.Join(placeholders, ",")+") SETTINGS lightweight_deletes_sync = 1", args...)
}

func (s *APIAccessService) Clear(ctx context.Context) error {
	return s.mutateLogs(ctx, "TRUNCATE TABLE biz_api_access_log SETTINGS max_table_size_to_drop = 0")
}

func (s *APIAccessService) mutateLogs(ctx context.Context, query string, args ...interface{}) error {
	if s.CH.db == nil || !s.CH.enabled.Load() {
		return fmt.Errorf("统计暂不可用")
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	_, err := s.CH.db.ExecContext(ctx, query, args...)
	return err
}

func (s *APIAccessService) List(ctx context.Context, query APIAccessQuery) (map[string]interface{}, error) {
	if query.Hours < 1 || query.Hours > apiAccessRetentionHours || query.PageSize < 1 || query.PageSize > 1000 || len(query.Path) > 512 || len(query.ClientIP) > 128 || len(query.UserName) > 50 || len(query.SessionID) > 64 || query.MinDuration < 0 || query.MinDuration > math.MaxUint32 ||
		(query.Sort != "time" && query.Sort != "duration") || (query.Method != "" && !validAPIAccessMethod(query.Method, false)) ||
		(query.Runtime != "" && query.Runtime != "go") ||
		(query.State != "" && query.State != "slow" && query.State != "normal" && query.State != "exempt") ||
		(query.StatusCode != nil && (*query.StatusCode < 0 || *query.StatusCode > 599)) {
		return nil, invalidAPIAccessInput("API 访问日志查询参数无效")
	}
	end := time.Now().UTC()
	if query.EndTime != "" {
		parsed, err := time.Parse(time.RFC3339Nano, query.EndTime)
		if err != nil || parsed.After(end.Add(time.Minute)) || parsed.Before(end.Add(-apiAccessRetentionHours*time.Hour)) {
			return nil, invalidAPIAccessInput("查询截止时间无效")
		}
		end = parsed.UTC()
	}
	conditions := []string{"event_time >= ?", "event_time <= ?"}
	args := []interface{}{end.Add(-time.Duration(query.Hours) * time.Hour), end}
	if query.Path != "" {
		conditions = append(conditions, "(positionCaseInsensitive(path,?) > 0 OR positionCaseInsensitive(route,?) > 0)")
		args = append(args, query.Path, query.Path)
	}
	if query.Method != "" {
		conditions = append(conditions, "method = ?")
		args = append(args, query.Method)
	}
	if query.ClientIP != "" {
		conditions = append(conditions, "client_ip = ?")
		args = append(args, query.ClientIP)
	}
	if query.UserName != "" {
		conditions = append(conditions, "positionCaseInsensitive(admin_user_name,?) > 0")
		args = append(args, query.UserName)
	}
	if query.SessionID != "" {
		conditions = append(conditions, "admin_session_id = ?")
		args = append(args, query.SessionID)
	}
	if query.Runtime != "" {
		conditions = append(conditions, "runtime = ?")
		args = append(args, query.Runtime)
	}
	if query.StatusCode != nil {
		conditions = append(conditions, "status_code = ?")
		args = append(args, *query.StatusCode)
	}
	if query.MinDuration > 0 {
		conditions = append(conditions, "duration_ms >= ?")
		args = append(args, query.MinDuration)
	}
	switch query.State {
	case "slow":
		conditions = append(conditions, "is_slow = 1")
	case "normal":
		conditions = append(conditions, "is_slow = 0 AND exemption = ''")
	case "exempt":
		conditions = append(conditions, "exemption != ''")
	}
	if s.CH.db == nil || !s.CH.enabled.Load() {
		return nil, fmt.Errorf("统计暂不可用")
	}
	summaryConditions := append([]string(nil), conditions...)
	summaryArgs := append([]interface{}{}, args...)
	if query.Cursor != "" {
		if len(query.Cursor) > 512 {
			return nil, invalidAPIAccessInput("分页游标无效")
		}
		var cursor apiAccessCursor
		data, err := base64.RawURLEncoding.DecodeString(query.Cursor)
		if len(query.Cursor) > 512 || err != nil || json.Unmarshal(data, &cursor) != nil || cursor.Sort != query.Sort || cursor.Timestamp <= 0 || cursor.Timestamp > end.UnixMilli() || cursor.Duration < 0 || cursor.Duration > math.MaxUint32 {
			return nil, invalidAPIAccessInput("分页游标无效")
		}
		if _, err := uuid.Parse(cursor.EventID); err != nil {
			return nil, invalidAPIAccessInput("分页游标无效")
		}
		if query.Sort == "duration" {
			conditions = append(conditions, "(duration_ms,event_time,event_id) < (?,?,?)")
			args = append(args, cursor.Duration, time.UnixMilli(cursor.Timestamp).UTC(), cursor.EventID)
		} else {
			conditions = append(conditions, "(event_time,event_id) < (?,?)")
			args = append(args, time.UnixMilli(cursor.Timestamp).UTC(), cursor.EventID)
		}
	}
	order := "event_time DESC,event_id DESC"
	if query.Sort == "duration" {
		order = "duration_ms DESC," + order
	}
	args = append(args, query.PageSize+1)

	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()

	var total, slow, exempt uint64
	var maxDuration uint32
	summaryWhere := " WHERE " + strings.Join(summaryConditions, " AND ")
	if err := s.CH.db.QueryRowContext(ctx, "SELECT count(),countIf(is_slow=1),countIf(exemption!=''),max(duration_ms) FROM biz_api_access_log"+summaryWhere, summaryArgs...).Scan(&total, &slow, &exempt, &maxDuration); err != nil {
		return nil, err
	}
	if total == 0 {
		return map[string]interface{}{"rows": []APIAccessRow{}, "total": uint64(0), "nextCursor": "", "endTime": end.Format(time.RFC3339Nano), "summary": map[string]interface{}{"slow": slow, "exempt": exempt, "maxDuration": maxDuration}}, nil
	}
	rows, err := s.CH.db.QueryContext(ctx, "SELECT toUnixTimestamp64Milli(event_time),event_id,runtime,worker_id,method,path,route,query,status_code,duration_ms,threshold_ms,is_slow,exemption,aborted,client_ip,user_agent,trace_id,client_request_id,admin_user_id,admin_user_name,admin_session_id,admin_token_hash,admin_auth_state,peer_ip,request_host,business_code,response_bytes,audit_detail FROM biz_api_access_log WHERE "+strings.Join(conditions, " AND ")+" ORDER BY "+order+" LIMIT ?", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]APIAccessRow, 0, query.PageSize+1)
	for rows.Next() {
		var row APIAccessRow
		if err := rows.Scan(&row.Timestamp, &row.EventID, &row.Runtime, &row.WorkerID, &row.Method, &row.Path, &row.Route, &row.Query, &row.StatusCode, &row.DurationMS, &row.ThresholdMS, &row.IsSlow, &row.Exemption, &row.Aborted, &row.IP, &row.UserAgent, &row.TraceID, &row.ClientRequestID,
			&row.AdminUserID, &row.AdminUserName, &row.AdminSessionID, &row.AdminTokenHash, &row.AdminAuthState, &row.PeerIP, &row.RequestHost, &row.BusinessCode, &row.ResponseBytes, &row.AuditDetail); err != nil {
			return nil, err
		}
		row.Query = apiAccessSafeQuery(row.Query)
		result = append(result, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	next := ""
	if len(result) > query.PageSize {
		result = result[:query.PageSize]
		last := result[len(result)-1]
		data, err := json.Marshal(apiAccessCursor{Timestamp: last.Timestamp, EventID: last.EventID, Duration: last.DurationMS, Sort: query.Sort})
		if err != nil {
			return nil, err
		}
		next = base64.RawURLEncoding.EncodeToString(data)
	}
	return map[string]interface{}{"rows": result, "total": total, "nextCursor": next, "endTime": end.Format(time.RFC3339Nano), "summary": map[string]interface{}{"slow": slow, "exempt": exempt, "maxDuration": maxDuration}}, nil
}

type APIAccessHandler struct{ Service *APIAccessService }

func (h *APIAccessHandler) Delete(c *gin.Context) {
	var input apiAccessDeleteInput
	if err := c.ShouldBindJSON(&input); err != nil {
		response.BindError(c, err)
		return
	}
	err := h.Service.Delete(c.Request.Context(), input.Records)
	h.mutationResponse(c, err)
}

func (h *APIAccessHandler) Clear(c *gin.Context) {
	h.mutationResponse(c, h.Service.Clear(c.Request.Context()))
}

func (h *APIAccessHandler) mutationResponse(c *gin.Context, err error) {
	if err != nil {
		logger.L.Errorf("[APIAccess] 日志清理失败: %+v", err)
		var input *apiAccessInputError
		if errors.As(err, &input) {
			response.FailStatus(c, 400, 400, input.Error())
		} else {
			response.ServiceUnavailable(c, "日志清理结果未确认,请刷新核对")
		}
		return
	}
	response.Ok(c, nil)
}

func (h *APIAccessHandler) List(c *gin.Context) {
	query := APIAccessQuery{Hours: 24, PageSize: 100, Sort: "time"}
	if err := c.ShouldBindQuery(&query); err != nil {
		response.BindError(c, err)
		return
	}
	result, err := h.Service.List(c.Request.Context(), query)
	if err != nil {
		logger.L.Errorf("[APIAccess] 日志查询失败: %+v", err)
		var input *apiAccessInputError
		if errors.As(err, &input) {
			response.FailStatus(c, 400, 400, input.Error())
		} else {
			response.FailStatus(c, 503, 503, "统计暂不可用")
		}
		return
	}
	response.Ok(c, result)
}

func (h *APIAccessHandler) GetConfig(c *gin.Context) {
	cfg, err := h.Service.LoadConfig(c.Request.Context())
	if err != nil {
		logger.L.Errorf("[APIAccess] 配置读取失败: %+v", err)
		response.Fail(c, err.Error())
		return
	}
	response.Ok(c, cfg)
}

func (h *APIAccessHandler) SaveConfig(c *gin.Context) {
	var input apiAccessConfigInput
	if err := c.ShouldBindJSON(&input); err != nil {
		response.BindError(c, err)
		return
	}
	cfg, err := input.config()
	if err != nil {
		response.BindError(c, err)
		return
	}
	if err := h.Service.SaveConfig(c.Request.Context(), cfg); err != nil {
		logger.L.Errorf("[APIAccess] 配置保存失败: %+v", err)
		var input *apiAccessInputError
		if errors.As(err, &input) {
			response.FailStatus(c, 400, 400, input.Error())
		} else {
			response.Fail(c, err.Error())
		}
		return
	}
	response.Ok(c, h.Service.policy.Load().Config)
}
