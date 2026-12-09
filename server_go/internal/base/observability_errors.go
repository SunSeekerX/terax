package base

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/ClickHouse/clickhouse-go/v2"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"terax_server/config"
	"terax_server/pkg/logger"
	rds "terax_server/pkg/redis"
	"terax_server/pkg/response"
	"terax_server/pkg/types"
)

const (
	observabilityInsertPrefix = "INSERT INTO biz_observability_error_log " +
		"(event_time,source,app,runtime,error_type,fingerprint,message,stack,method,path,route,status_code,duration_ms,trace_id,client_request_id,release,session_id,user_agent,client_ip,metadata,event_id,occurred_at,category,business_code) VALUES"
	observabilityValueGroup     = "(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)"
	observabilityCategorySQL    = "if(category != '', category, multiIf(error_type = 'layout_warning' OR startsWith(message, 'ResizeObserver loop'), 'layout', if(status_code >= 400, status_code, business_code) IN (408,502,503,504,520,521,522,523,524,525,526,529), 'environment', if(status_code >= 400, status_code, business_code) >= 400 AND if(status_code >= 400, status_code, business_code) < 500 OR if(status_code >= 400, status_code, business_code) = 601, 'access', error_type IN ('api_error','network_error','timeout_error') AND if(status_code >= 400, status_code, business_code) = 0, 'environment', 'application'))"
	observabilityTraceSuffix    = " ?[(]trace: [A-Za-z0-9._:-]{1,128}[)]$"
	observabilityTraceSuffixSQL = "concat(' ?[(]trace: [A-Za-z0-9._:-]',char(123),'1,128',char(125),'[)]$')"
	observabilityTrimCharsSQL   = "concat(char(9,10,11,12,13,32),unhex('c285c2a0e19a80e28080e28081e28082e28083e28084e28085e28086e28087e28088e28089e2808ae280a8e280a9e280afe2819fe38080efbbbf'))"
	observabilityMessageSQL     = "replaceRegexpAll(replaceRegexpAll(message,concat('[ ',char(9),char(10),char(13),']+'),' '),concat('^['," + observabilityTrimCharsSQL + ",']+|['," + observabilityTrimCharsSQL + ",']+$'),'')"
	observabilityNormMsgSQL     = "replaceRegexpOne(" + observabilityMessageSQL + "," + observabilityTraceSuffixSQL + ",'')"
	observabilityNormPathSQL    = "arrayStringConcat(arrayMap(part -> if(match(part,'^[0-9]+$'),':id',part),splitByChar('/',replaceRegexpOne(path,'^/api(-go|-nest)?/','/'))),'/')"
	observabilityStackLinesSQL  = "arraySlice(splitByChar(char(10),stack),1,5)"
	observabilityNormStackSQL   = "arrayStringConcat(arrayMap((line,index) -> if(startsWith(stack,'goroutine '),if(index=1,'goroutine',replaceRegexpAll(line,'0x[0-9a-fA-F]+','0x...')),line)," + observabilityStackLinesSQL + ",arrayEnumerate(" + observabilityStackLinesSQL + ")),char(10))"
	observabilityCanonFPSQL     = "substring(lower(hex(SHA256(concat(source,char(10),error_type,char(10),upper(method),char(10)," + observabilityNormPathSQL + ",char(10),toString(status_code),char(10),toString(business_code),char(10)," + observabilityNormMsgSQL + ",char(10)," + observabilityNormStackSQL + ")))),1,32)"
	observabilityFingerprintSQL = "if(event_id != '' AND (position(message,'trace: ') = 0 OR NOT match(" + observabilityMessageSQL + "," + observabilityTraceSuffixSQL + ")),fingerprint," + observabilityCanonFPSQL + ")"
	observabilitySelectFields   = "`event_time`,toUnixTimestamp64Milli(`event_time`) AS `timestamp`,`occurred_at`,`event_id`,`source`,`app`,`runtime`,`error_type`," +
		observabilityCategorySQL + " AS `event_category`," + observabilityFingerprintSQL + " AS `error_fingerprint`," +
		"`message`,`stack`,`method`,`path`,`route`,`status_code`,`business_code`,`duration_ms`,`trace_id`,`client_request_id`,`release`,`session_id`,`user_agent`,`client_ip`,`metadata`"
)

var (
	obsEventIDPat      = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9:_-]*$`)
	obsPrefixPat       = regexp.MustCompile(`^/api(-go|-nest)?/`)
	obsWhitespacePat   = regexp.MustCompile("[ \t\r\n]+")
	obsTrimPat         = regexp.MustCompile("^[[:space:]\\p{Zs}\\x{0085}\\x{2028}\\x{2029}\\x{FEFF}]+|[[:space:]\\p{Zs}\\x{0085}\\x{2028}\\x{2029}\\x{FEFF}]+$")
	obsTraceSuffixPat  = regexp.MustCompile(observabilityTraceSuffix)
	obsStackAddressPat = regexp.MustCompile(`0x[0-9a-fA-F]+`)
)

type FrontendErrorEvent struct {
	EventID         string                 `json:"eventId"`
	OccurredAt      *int64                 `json:"occurredAt"`
	Type            string                 `json:"type"`
	Message         string                 `json:"message"`
	Stack           string                 `json:"stack"`
	Path            string                 `json:"path"`
	Route           string                 `json:"route"`
	Method          string                 `json:"method"`
	Status          int                    `json:"status"`
	Code            int                    `json:"code"`
	DurationMs      int64                  `json:"durationMs"`
	TraceID         string                 `json:"traceId"`
	ClientRequestID string                 `json:"clientRequestId"`
	Release         string                 `json:"release"`
	SessionID       string                 `json:"sessionId"`
	UserAgent       string                 `json:"userAgent"`
	Metadata        map[string]interface{} `json:"metadata"`
}

type FrontendErrorBatch struct {
	Events []*FrontendErrorEvent `json:"events"`
}

type FrontendErrorReceipt struct {
	Accepted         int      `json:"accepted"`
	AcceptedEventIDs []string `json:"acceptedEventIds"`
}

type ObservabilityQuery struct {
	Hours      int    `form:"hours,default=24" binding:"min=1,max=2160"`
	Page       int    `form:"page,default=1" binding:"min=1,max=100000"`
	Limit      int    `form:"limit,default=100" binding:"min=1,max=1000"`
	Category   string `form:"category" binding:"omitempty,oneof=application access environment layout"`
	App        string `form:"app" binding:"omitempty,oneof=admin client"`
	Source     string `form:"source" binding:"omitempty,oneof=frontend backend"`
	Runtime    string `form:"runtime" binding:"omitempty,oneof=browser nest go"`
	ErrorType  string `form:"errorType" binding:"max=64"`
	TraceID    string `form:"traceId" binding:"max=128"`
	Path       string `form:"path" binding:"max=256"`
	StatusCode *int   `form:"statusCode" binding:"omitempty,min=0,max=65535"`
	EndTime    string `form:"endTime"`
}

type ObservabilitySelectedEvent struct {
	Timestamp   types.IntID `json:"timestamp" binding:"required,min=1,max=10413791999999"`
	EventID     *string     `json:"eventId" binding:"required,max=128"`
	Fingerprint string      `json:"fingerprint" binding:"required,len=32,hexadecimal"`
}

type ObservabilityDeleteInput struct {
	Records []ObservabilitySelectedEvent `json:"records" binding:"required,min=1,max=1000,dive"`
}

// ObservabilityErrorService 统一承载前端控制台异常上报与后端 API/Panic 失败观测（入 ClickHouse biz_observability_error_log）。
type ObservabilityErrorService struct {
	ch       *ClickHouseMonitorService
	queue    chan []interface{}
	stopOnce sync.Once
	done     chan struct{}
}

func NewObservabilityErrorService(ch *ClickHouseMonitorService) *ObservabilityErrorService {
	s := &ObservabilityErrorService{
		ch:    ch,
		queue: make(chan []interface{}, 2048),
		done:  make(chan struct{}),
	}
	go s.runWriter()
	return s
}

func (s *ObservabilityErrorService) Shutdown() {
	s.stopOnce.Do(func() {
		close(s.queue)
		select {
		case <-s.done:
		case <-time.After(5 * time.Second):
		}
	})
}

func (s *ObservabilityErrorService) chDB() *sql.DB {
	if s == nil || s.ch == nil || s.ch.relay == nil {
		return nil
	}
	return s.ch.relay.db
}

func (s *ObservabilityErrorService) runWriter() {
	defer close(s.done)
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()
	var batch [][]interface{}
	flush := func() {
		if len(batch) == 0 {
			return
		}
		db := s.chDB()
		if db == nil {
			batch = batch[:0]
			return
		}
		placeholders := make([]string, len(batch))
		args := make([]interface{}, 0, len(batch)*24)
		for i, row := range batch {
			placeholders[i] = observabilityValueGroup
			args = append(args, row...)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		_, err := db.ExecContext(ctx, observabilityInsertPrefix+strings.Join(placeholders, ","), args...)
		cancel()
		if err != nil {
			logger.L.Warnf("[ObservabilityError] 批量写入失败 rows=%d: %v", len(batch), err)
		}
		batch = batch[:0]
	}
	for {
		select {
		case row, ok := <-s.queue:
			if !ok {
				flush()
				return
			}
			batch = append(batch, row)
			if len(batch) >= 64 {
				flush()
			}
		case <-ticker.C:
			flush()
		}
	}
}

func (s *ObservabilityErrorService) enqueue(row map[string]interface{}) {
	if s == nil {
		return
	}
	defer func() { _ = recover() }()
	select {
	case s.queue <- obsArgs(row):
	default:
	}
}

func (s *ObservabilityErrorService) RecordApiFailure(record ApiFailureRecord) {
	row := obsEmptyRow(record.Timestamp)
	row["source"], row["runtime"], row["errorType"] = "backend", "go", "api_error"
	row["release"] = config.BuildTag
	if record.StatusCode < 400 && record.BusinessCode >= 400 {
		row["errorType"] = "business_error"
	}
	row["method"], row["path"], row["route"] = record.Method, obsNormalizePath(record.Path), record.Route
	row["statusCode"], row["businessCode"], row["durationMs"] = record.StatusCode, record.BusinessCode, record.Duration.Milliseconds()
	row["message"], row["stack"] = record.Message, record.Stack
	if record.Message == "" {
		row["message"] = fmt.Sprintf("HTTP %d", record.StatusCode)
	}
	row["traceId"], row["clientRequestId"], row["userAgent"], row["clientIp"] = record.TraceID, record.ClientRequestID, record.UserAgent, record.IP
	s.enqueue(row)
}

func (s *ObservabilityErrorService) RecordFrontendBatch(ctx context.Context, batch FrontendErrorBatch, ip, userAgent string) (*FrontendErrorReceipt, error) {
	checks := make(map[int]*redis.BoolCmd)
	if rds.Client != nil {
		pipeline := rds.Client.Pipeline()
		for index, event := range batch.Events {
			hash := obsFrontendEventHash(*event)
			if hash != "" {
				checks[index] = pipeline.SetNX(ctx, ObservabilityClientEvent(hash), "1", ObservabilityRedisKeyTTLClientEvent)
			}
		}
		if len(checks) > 0 {
			if _, err := pipeline.Exec(ctx); err != nil {
				return nil, fmt.Errorf("错误事件去重: %w", err)
			}
		}
	}
	receipt := &FrontendErrorReceipt{Accepted: len(batch.Events), AcceptedEventIDs: make([]string, 0, len(batch.Events))}
	for index, event := range batch.Events {
		shouldWrite := true
		if cmd := checks[index]; cmd != nil {
			res, err := cmd.Result()
			if err != nil {
				return nil, fmt.Errorf("错误事件去重结果: %w", err)
			}
			shouldWrite = res
		}
		if shouldWrite {
			now := time.Now().UTC()
			row := obsEmptyRow(now)
			if event.EventID != "" {
				row["eventId"] = event.EventID
			}
			if event.OccurredAt != nil {
				row["occurredAt"] = time.UnixMilli(*event.OccurredAt).UTC()
			}
			row["source"], row["runtime"], row["errorType"] = "frontend", "browser", event.Type
			if event.Type == "" {
				row["errorType"] = "runtime_error"
			}
			row["message"], row["stack"], row["method"] = event.Message, event.Stack, event.Method
			row["path"], row["route"] = obsNormalizePath(event.Path), event.Route
			row["statusCode"], row["businessCode"], row["durationMs"] = event.Status, event.Code, event.DurationMs
			row["traceId"], row["clientRequestId"], row["release"], row["sessionId"] = event.TraceID, event.ClientRequestID, event.Release, event.SessionID
			row["userAgent"], row["clientIp"] = event.UserAgent, ip
			if event.UserAgent == "" {
				row["userAgent"] = userAgent
			}
			if app, ok := event.Metadata["app"].(string); ok && (app == "admin" || app == "client") {
				row["app"] = app
			}
			if ext, ok := event.Metadata["externalResource"].(bool); ok && ext {
				row["externalResource"] = true
			}
			meta, _ := obsMetadata(event.Metadata)
			row["metadata"] = meta
			s.enqueue(row)
		}
		if event.EventID != "" {
			receipt.AcceptedEventIDs = append(receipt.AcceptedEventIDs, event.EventID)
		}
	}
	return receipt, nil
}

func (s *ObservabilityErrorService) Query(ctx context.Context, query ObservabilityQuery) (map[string]interface{}, error) {
	db := s.chDB()
	if db == nil {
		return nil, fmt.Errorf("ClickHouse not enabled")
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	if query.Hours == 0 {
		query.Hours = 24
	}
	if query.Page == 0 {
		query.Page = 1
	}
	if query.Limit == 0 {
		query.Limit = 100
	}
	end := time.Now().UTC()
	if query.EndTime != "" {
		parsed, err := time.Parse(time.RFC3339Nano, query.EndTime)
		if err != nil {
			return nil, fmt.Errorf("时间格式: %w", err)
		}
		end = parsed.UTC()
	}
	conditions := []string{"`event_time` >= parseDateTime64BestEffort(@start)", "`event_time` < parseDateTime64BestEffort(@end)"}
	args := []interface{}{
		clickhouse.Named("start", end.Add(-time.Duration(query.Hours)*time.Hour).Format(time.RFC3339Nano)),
		clickhouse.Named("end", end.Format(time.RFC3339Nano)),
	}
	for _, filter := range []struct{ value, column string }{
		{query.Category, observabilityCategorySQL}, {query.App, "app"}, {query.Source, "source"}, {query.Runtime, "runtime"}, {query.ErrorType, "error_type"}, {query.TraceID, "trace_id"},
	} {
		if filter.value != "" {
			name := "filter" + strconv.Itoa(len(args))
			column := "`" + filter.column + "`"
			if filter.column == observabilityCategorySQL {
				column = observabilityCategorySQL
			}
			conditions = append(conditions, column+" = @"+name)
			args = append(args, clickhouse.Named(name, filter.value))
		}
	}
	if query.Path != "" {
		conditions = append(conditions, "positionCaseInsensitiveUTF8(`path`, @path) > 0")
		args = append(args, clickhouse.Named("path", query.Path))
	}
	if query.StatusCode != nil {
		conditions = append(conditions, "`status_code` = @statusCode")
		args = append(args, clickhouse.Named("statusCode", *query.StatusCode))
	}
	where := strings.Join(conditions, " AND ")
	rowArgs := append(append([]interface{}{}, args...), clickhouse.Named("limit", query.Limit), clickhouse.Named("offset", (query.Page-1)*query.Limit))
	rows, err := obsQueryRows(ctx, db, "SELECT "+observabilitySelectFields+" FROM `biz_observability_error_log` WHERE "+where+
		" ORDER BY `event_time` DESC,`event_id` DESC,`client_request_id` DESC,`path` DESC LIMIT @limit OFFSET @offset", rowArgs...)
	if err != nil {
		return nil, err
	}
	totals, err := obsQueryRows(ctx, db, "SELECT count() AS `total`,countIf(`source`='frontend') AS `frontend`,countIf(`source`='backend') AS `backend`,uniqExact("+observabilityFingerprintSQL+
		") AS `fingerprints` FROM `biz_observability_error_log` WHERE "+where, args...)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		row["category"], row["fingerprint"] = row["event_category"], row["error_fingerprint"]
		delete(row, "event_category")
		delete(row, "error_fingerprint")
	}
	counts := map[string]interface{}{"frontend": 0, "backend": 0, "fingerprints": 0}
	total := 0
	if len(totals) > 0 {
		total = obsInt(totals[0]["total"])
		for field := range counts {
			counts[field] = obsInt(totals[0][field])
		}
	}
	return map[string]interface{}{"hours": query.Hours, "page": query.Page, "limit": query.Limit, "endTime": end.Format(time.RFC3339Nano), "total": total, "rows": rows, "counts": counts}, nil
}

func (s *ObservabilityErrorService) Delete(ctx context.Context, records []ObservabilitySelectedEvent) error {
	db := s.chDB()
	if db == nil {
		return fmt.Errorf("ClickHouse not enabled")
	}
	start, end := int64(records[0].Timestamp), int64(records[0].Timestamp)
	args := make([]interface{}, 0, len(records)*3+2)
	placeholders := make([]string, 0, len(records))
	for _, record := range records {
		ts := int64(record.Timestamp)
		start, end = min(start, ts), max(end, ts)
		name := strconv.Itoa(len(placeholders))
		placeholders = append(placeholders, "(parseDateTime64BestEffort(@time"+name+"),@id"+name+",@fingerprint"+name+")")
		args = append(args,
			clickhouse.Named("time"+name, time.UnixMilli(ts).UTC().Format(time.RFC3339Nano)),
			clickhouse.Named("id"+name, *record.EventID),
			clickhouse.Named("fingerprint"+name, record.Fingerprint),
		)
	}
	args = append([]interface{}{
		clickhouse.Named("start", time.UnixMilli(start).UTC().Format(time.RFC3339Nano)),
		clickhouse.Named("end", time.UnixMilli(end).UTC().Format(time.RFC3339Nano)),
	}, args...)
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	_, err := db.ExecContext(ctx, "DELETE FROM `biz_observability_error_log` WHERE `event_time` >= parseDateTime64BestEffort(@start) AND `event_time` <= parseDateTime64BestEffort(@end) AND (`event_time`,`event_id`,"+observabilityFingerprintSQL+") IN ("+strings.Join(placeholders, ",")+") SETTINGS lightweight_deletes_sync = 1", args...)
	return err
}

func (s *ObservabilityErrorService) Clear(ctx context.Context) error {
	db := s.chDB()
	if db == nil {
		return fmt.Errorf("ClickHouse not enabled")
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	_, err := db.ExecContext(ctx, "TRUNCATE TABLE biz_observability_error_log SETTINGS max_table_size_to_drop = 0")
	return err
}

type ObservabilityErrorHandler struct {
	Service *ObservabilityErrorService
}

func (h *ObservabilityErrorHandler) IngestClientErrors(c *gin.Context) {
	if h.Service == nil {
		response.ServiceUnavailable(c, "错误日志接收暂不可用")
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 512*1024)
	var batch FrontendErrorBatch
	decoder := json.NewDecoder(c.Request.Body)
	decoder.DisallowUnknownFields()
	err := decoder.Decode(&batch)
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		response.FailStatus(c, http.StatusRequestEntityTooLarge, http.StatusRequestEntityTooLarge, "请求体过大")
		return
	}
	if err != nil || batch.Events == nil || len(batch.Events) > ObservabilityRedisKeyLimitsBatchEvents {
		response.BadRequest(c, "错误事件格式无效")
		return
	}
	var trailing interface{}
	if err := decoder.Decode(&trailing); err != io.EOF {
		response.BadRequest(c, "错误事件格式无效")
		return
	}
	if err := obsValidateBatch(batch); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	receipt, err := h.Service.RecordFrontendBatch(c.Request.Context(), batch, c.ClientIP(), c.GetHeader("User-Agent"))
	if err != nil {
		response.UserError(c, "错误日志接收暂不可用", err)
		return
	}
	c.JSON(http.StatusAccepted, gin.H{"code": 200, "msg": "Ok", "data": receipt})
}

func (h *ObservabilityErrorHandler) List(c *gin.Context) {
	var q ObservabilityQuery
	if err := c.ShouldBindQuery(&q); err != nil {
		response.BadRequestErr(c, "筛选参数无效", err)
		return
	}
	data, err := h.Service.Query(c.Request.Context(), q)
	if err != nil {
		response.ServiceUnavailable(c, "错误日志暂不可用")
		return
	}
	response.Ok(c, data)
}

func (h *ObservabilityErrorHandler) BatchDelete(c *gin.Context) {
	var in ObservabilityDeleteInput
	if err := c.ShouldBindJSON(&in); err != nil {
		response.BadRequestErr(c, "记录参数无效", err)
		return
	}
	if err := h.Service.Delete(c.Request.Context(), in.Records); err != nil {
		response.ServiceUnavailable(c, "日志清理失败")
		return
	}
	response.Ok(c, nil)
}

func (h *ObservabilityErrorHandler) Clear(c *gin.Context) {
	if err := h.Service.Clear(c.Request.Context()); err != nil {
		response.ServiceUnavailable(c, "日志清理失败")
		return
	}
	response.Ok(c, nil)
}

func obsValidateBatch(batch FrontendErrorBatch) error {
	for _, ev := range batch.Events {
		if ev == nil {
			return fmt.Errorf("错误事件不能为空")
		}
		if ev.EventID != "" && !obsEventIDPat.MatchString(ev.EventID) {
			return fmt.Errorf("事件 ID 无效")
		}
		if ev.Status < 0 || ev.Status > 65535 || ev.Code < 0 || ev.Code > 65535 {
			return fmt.Errorf("错误事件数值无效")
		}
		if _, err := obsMetadata(ev.Metadata); err != nil {
			return fmt.Errorf("错误附加信息无效")
		}
	}
	return nil
}

func obsEmptyRow(now time.Time) map[string]interface{} {
	return map[string]interface{}{
		"eventTime": now, "occurredAt": now, "eventId": uuid.NewString(), "source": "", "app": "", "runtime": "", "errorType": "",
		"message": "", "stack": "", "method": "", "path": "", "route": "", "statusCode": 0, "businessCode": 0, "durationMs": int64(0),
		"traceId": "", "clientRequestId": "", "release": "", "sessionId": "", "userAgent": "", "clientIp": "", "metadata": "",
	}
}

func obsFrontendEventHash(event FrontendErrorEvent) string {
	var fields []string
	if event.EventID != "" {
		fields = []string{"id", event.EventID}
	} else if event.ClientRequestID != "" {
		fields = []string{"request", event.SessionID, event.ClientRequestID, event.Type, event.Path, strconv.Itoa(event.Status)}
	} else {
		return ""
	}
	hash := sha256.Sum256([]byte(strings.Join(fields, "\n")))
	return hex.EncodeToString(hash[:])
}

func obsCategory(errorType string, status, code int, message string, externalResource ...bool) string {
	if errorType == "layout_warning" || strings.HasPrefix(message, "ResizeObserver loop") {
		return "layout"
	}
	if errorType == "resource_error" && len(externalResource) > 0 && externalResource[0] {
		return "environment"
	}
	effective := code
	if status >= 400 {
		effective = status
	}
	switch effective {
	case 408, 502, 503, 504, 520, 521, 522, 523, 524, 525, 526, 529:
		return "environment"
	}
	if (effective >= 400 && effective < 500) || effective == 601 {
		return "access"
	}
	if effective == 0 && (errorType == "api_error" || errorType == "network_error" || errorType == "timeout_error") {
		return "environment"
	}
	return "application"
}

func obsFingerprint(source, errorType, method, path string, status, code int, message, stack string) string {
	path = obsPrefixPat.ReplaceAllString(path, "/")
	segments := strings.Split(path, "/")
	for i, seg := range segments {
		if seg != "" && strings.Trim(seg, "0123456789") == "" {
			segments[i] = ":id"
		}
	}
	stackLines := strings.Split(stack, "\n")
	if len(stackLines) > 5 {
		stackLines = stackLines[:5]
	}
	if strings.HasPrefix(stack, "goroutine ") {
		stackLines[0] = "goroutine"
		for i := 1; i < len(stackLines); i++ {
			stackLines[i] = obsStackAddressPat.ReplaceAllString(stackLines[i], "0x...")
		}
	}
	msg := obsTraceSuffixPat.ReplaceAllString(obsTrimPat.ReplaceAllString(obsWhitespacePat.ReplaceAllString(message, " "), ""), "")
	fields := []string{source, errorType, strings.ToUpper(method), strings.Join(segments, "/"), strconv.Itoa(status), strconv.Itoa(code), msg, strings.Join(stackLines, "\n")}
	hash := sha256.Sum256([]byte(strings.Join(fields, "\n")))
	return hex.EncodeToString(hash[:])[:32]
}

func obsArgs(row map[string]interface{}) []interface{} {
	text := func(field string, limit int) string { return obsCap(row[field], limit) }
	source, errorType, method, path, message, stack := text("source", 32), text("errorType", 64), text("method", 16), text("path", 512), text("message", 4000), text("stack", 12000)
	status, code := obsBoundedStatus(row["statusCode"]), obsBoundedStatus(row["businessCode"])
	ext, _ := row["externalResource"].(bool)
	return []interface{}{
		row["eventTime"], source, text("app", 16), text("runtime", 32), errorType,
		obsFingerprint(source, errorType, method, path, status, code, message, stack), message, stack, method, path, text("route", 256), status,
		obsBoundedDuration(row["durationMs"]), text("traceId", 128), text("clientRequestId", 128), text("release", 128), text("sessionId", 128),
		text("userAgent", 512), text("clientIp", 128), text("metadata", 4000), text("eventId", 128), row["occurredAt"], obsCategory(errorType, status, code, message, ext), code,
	}
}

func obsNormalizePath(raw string) string {
	if raw == "" {
		return ""
	}
	raw = obsCap(raw, 1024)
	if parsed, err := url.Parse(raw); err == nil {
		origin := url.URL{Scheme: "http", Host: "observability.invalid", Path: "/"}
		return obsCap(origin.ResolveReference(parsed).EscapedPath(), 512)
	}
	return obsCap(strings.Split(strings.Split(raw, "?")[0], "#")[0], 512)
}

func obsMetadata(value map[string]interface{}) (string, error) {
	if value == nil {
		return "", nil
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(value); err != nil {
		return "", err
	}
	return strings.TrimSuffix(buf.String(), "\n"), nil
}

func obsCap(value interface{}, limit int) string {
	if value == nil {
		return ""
	}
	s := fmt.Sprint(value)
	if len(s) <= limit {
		return s
	}
	for limit > 0 && !utf8.RuneStart(s[limit]) {
		limit--
	}
	return s[:limit]
}

func obsBoundedStatus(v interface{}) int {
	n := obsInt(v)
	if n < 0 {
		return 0
	}
	if n > 65535 {
		return 65535
	}
	return n
}

func obsBoundedDuration(v interface{}) int64 {
	n := int64(obsInt(v))
	if n < 0 {
		return 0
	}
	if n > 4294967295 {
		return 4294967295
	}
	return n
}

func obsInt(v interface{}) int {
	switch n := v.(type) {
	case int:
		return n
	case int64:
		return int(n)
	case uint64:
		return int(n)
	case uint32:
		return int(n)
	case float64:
		return int(n)
	case string:
		p, _ := strconv.Atoi(n)
		return p
	default:
		return 0
	}
}

func obsQueryRows(ctx context.Context, db *sql.DB, query string, args ...interface{}) ([]map[string]interface{}, error) {
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		logger.L.Errorf("[ObservabilityError] query failed: %v", err)
		return nil, err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	result := make([]map[string]interface{}, 0)
	for rows.Next() {
		vals := make([]interface{}, len(cols))
		ptrs := make([]interface{}, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		row := make(map[string]interface{}, len(cols))
		for i, col := range cols {
			if b, ok := vals[i].([]byte); ok {
				row[col] = string(b)
			} else {
				row[col] = vals[i]
			}
		}
		result = append(result, row)
	}
	return result, rows.Err()
}
