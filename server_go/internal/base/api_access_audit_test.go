package base

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2"
	"github.com/gin-gonic/gin"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"

	"terax_server/pkg/clickhousefixture"
	"terax_server/pkg/response"
)

func TestAPIAccessUsesForwardDispatchAndBuiltInProbeExemption(t *testing.T) {
	cfg := defaultAPIAccessConfig()
	cfg.ThresholdMS, cfg.Exemptions = 1, []APIAccessExemption{}
	policy, err := buildAPIAccessPolicy(cfg)
	if err != nil {
		t.Fatal(err)
	}
	service := &APIAccessService{apiPrefix: "/api", queue: make(chan APIAccessRow, 4)}
	service.policy.Store(policy)
	previous := apiAccessService.Swap(service)
	t.Cleanup(func() { apiAccessService.Store(previous) })
	router := gin.New()
	router.Use(APIAccess())
	for _, row := range []struct {
		method, route, path, exemption string
		forward                        bool
	}{
		{http.MethodGet, "/api/common/v1/models", "/api/common/v1/models", "", false},
		{http.MethodGet, "/api/common/v1/balance", "/api/common/v1/balance", "", false},
		{http.MethodPost, "/api/gpt/key/v1/responses", "/api/gpt/key/v1/responses", "relay", true},
		{http.MethodPost, "/api/relay/access-domains/probe", "/api/relay/access-domains/probe", "POST /relay/access-domains/probe", false},
		{http.MethodGet, "/api/relay/image-playground/tasks/:id/wait", "/api/relay/image-playground/tasks/42/wait", "GET /relay/image-playground/tasks/:id/wait", false},
		{http.MethodGet, "/api/relay/public-media/videos/:id/content", "/api/relay/public-media/videos/99/content", "GET /relay/public-media/videos/:id/content", false},
		{http.MethodGet, "/api/monitor/diag/report", "/api/monitor/diag/report", "GET /monitor/diag/report", false},
		{http.MethodGet, "/api/monitor/diag/realtime", "/api/monitor/diag/realtime", "GET /monitor/diag/realtime", false},
		{http.MethodGet, "/api/monitor/diagnostics/realtime", "/api/monitor/diagnostics/realtime", "GET /monitor/diagnostics/realtime", false},
	} {
		router.Handle(row.method, row.route, func(c *gin.Context) {
			if row.forward {
				MarkAPIAccessRelayForward(c)
			}
			time.Sleep(2 * time.Millisecond)
			c.Status(http.StatusOK)
		})
		router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(row.method, row.path, nil))
		actual := <-service.queue
		if actual.Exemption != row.exemption || (actual.IsSlow == 1) != (row.exemption == "") {
			t.Fatalf("%s %s classified incorrectly: %+v", row.method, row.path, actual)
		}
	}
}

func TestLoginRejectionsRetainRawUserAgentAndAuthenticationMethod(t *testing.T) {
	db, err := gorm.Open(mysql.New(mysql.Config{
		DSN: "fixture:fixture@tcp(127.0.0.1:1)/fixture", SkipInitializeWithVersion: true,
	}), &gorm.Config{DryRun: true, DisableAutomaticPing: true, SkipDefaultTransaction: true})
	if err != nil {
		t.Fatal(err)
	}
	logs := make(chan SysLoginLog, 2)
	if err := db.Callback().Create().After("gorm:create").Register("capture_login_audit", func(query *gorm.DB) {
		if row, ok := query.Statement.Dest.(*SysLoginLog); ok {
			logs <- *row
		}
	}); err != nil {
		t.Fatal(err)
	}
	service := &AuthService{DB: db}
	for _, method := range []string{"password", "oidc"} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodPost, "/login", strings.NewReader("{"))
		c.Request.Header.Set("Content-Type", "application/json")
		ua := "fixture-agent/" + strings.Repeat("long-ua-", 150)
		c.Request.Header.Set("User-Agent", ua)
		if method == "password" {
			(&AuthHandler{AuthSvc: service}).Login(c)
		} else {
			(&OidcHandler{AuthSvc: service}).Callback(c)
		}
		select {
		case row := <-logs:
			if row.AuthMethod != method || row.UserAgent == nil || *row.UserAgent != ua || row.Status != "1" || row.UserID != 0 || row.SessionID != "" {
				t.Fatalf("failure audit lost raw device data or invented identity: %+v", row)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("%s early rejection did not write its login audit", method)
		}
	}
}

func TestAPIAccessAuditSeparatesIdentityFromHTTPAndBusinessResults(t *testing.T) {
	service := &APIAccessService{workerID: "fixture_go", apiPrefix: "/api", queue: make(chan APIAccessRow, 3)}
	policy, err := buildAPIAccessPolicy(defaultAPIAccessConfig())
	if err != nil {
		t.Fatal(err)
	}
	service.policy.Store(policy)
	previous := apiAccessService.Swap(service)
	t.Cleanup(func() { apiAccessService.Store(previous) })
	router := gin.New()
	router.Use(APIAccess())
	router.GET("/api/private", func(c *gin.Context) {
		SetAPIAccessAdmin(c, 3, "ops", "session_fixture", "fixture-admin-token")
		SetAPIAccessAuditDetail(c, map[string]interface{}{"action": "export", "ids": []int{1, 2}, "count": 2})
		response.Fail(c, "fixture business error")
	})
	router.GET("/api/rejected", JWTAuth(), func(c *gin.Context) { t.Fatal("invalid JWT reached handler") })
	router.GET("/api/public", func(c *gin.Context) { c.String(200, "plain") })
	request := httptest.NewRequest(http.MethodGet, "http://terax.example/api/private?ids=1%2C2&t%6fken=fixture-secret&Token=another&filter=a%26b", nil)
	request.RemoteAddr = "192.0.2.7:1234"
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	row := <-service.queue
	if row.AdminUserID != 3 || row.AdminUserName != "ops" || row.AdminSessionID != "session_fixture" || row.AdminAuthState != "verified" || len(row.AdminTokenHash) != 64 || row.AdminTokenHash == "fixture-admin-token" {
		t.Fatalf("verified identity missing or unsafe: %+v", row)
	}
	if row.StatusCode != 200 || row.BusinessCode == nil || *row.BusinessCode != 500 || row.ResponseBytes == nil || *row.ResponseBytes != uint64(recorder.Body.Len()) || row.PeerIP != "192.0.2.7" || row.RequestHost != "terax.example" {
		t.Fatalf("HTTP/business/bytes/peer mixed: %+v", row)
	}
	if row.Query != "ids=1%2C2&t%6fken=[redacted]&Token=[redacted]&filter=a%26b" || !strings.Contains(row.AuditDetail, `"count":2`) {
		t.Fatalf("unsafe query or lost audit metadata: %+v", row)
	}
	request = httptest.NewRequest(http.MethodGet, "/api/rejected", nil)
	request.Header.Set("Authorization", "Bearer invalid-jwt")
	router.ServeHTTP(httptest.NewRecorder(), request)
	row = <-service.queue
	if row.AdminAuthState != "rejected" || row.AdminUserID != 0 || row.AdminSessionID != "" || row.BusinessCode == nil || *row.BusinessCode != 401 {
		t.Fatalf("rejected credentials attributed as a user: %+v", row)
	}
	router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/public", nil))
	row = <-service.queue
	if row.AdminAuthState != "" || row.BusinessCode != nil || row.ResponseBytes == nil || *row.ResponseBytes != 5 {
		t.Fatalf("public unknown business result invented: %+v", row)
	}
}

func TestAPIAccessHTTPBridgeRetainsWriterAndVerifiedSession(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodGet, "/ws/monitor?token=secret", nil)
	writer := c.Writer
	WrapAPIAccessHTTP(func(w http.ResponseWriter, r *http.Request) {
		if w != writer {
			t.Fatal("writer was wrapped and may lose streaming interfaces")
		}
		MarkRequestAPIAccessAdminAttempt(r, "fixture-token")
		SetRequestAPIAccessAdmin(r, 1, "admin", "session_ws", "fixture-token")
	})(c)
	var row APIAccessRow
	populateAPIAccessAudit(c, &row)
	if row.AdminAuthState != "verified" || row.AdminUserID != 1 || row.AdminSessionID != "session_ws" || len(row.AdminTokenHash) != 64 || row.ResponseBytes != nil {
		t.Fatalf("WS identity or unknown bytes changed: %+v", row)
	}
	SetAPIAccessAuditDetail(c, map[string]interface{}{"ids": strings.Repeat("x", 65537)})
	if json.Valid([]byte(c.GetString(apiAccessAuditDetailKey))) == false || c.GetString(apiAccessAuditDetailKey) != `{"truncated":true}` {
		t.Fatal("oversized audit metadata became partial JSON")
	}
}

func TestAPIAccessRetainsStoredSessionWhenLaterLoginStepFails(t *testing.T) {
	for _, phase := range []string{"token_stored", "completed"} {
		recorder := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(recorder)
		c.Request = httptest.NewRequest(http.MethodPost, "/login", nil)
		func() {
			MarkAPIAccessAdminAttempt(c, "")
			ctx, capture := captureAPIAccessAdminContext(c)
			defer capture()
			markAPIAccessSessionIssued(ctx, 1, "admin", "issued_fixture", "fixture-issued-secret", "password", phase)
			if phase == "token_stored" {
				response.Fail(c, "fixture login-log write failure")
			} else {
				response.Created(c, map[string]string{"token": "client-response-token"})
			}
		}()
		var row APIAccessRow
		populateAPIAccessAudit(c, &row)
		var detail map[string]interface{}
		if err := json.Unmarshal([]byte(row.AuditDetail), &detail); err != nil {
			t.Fatal(err)
		}
		if row.AdminUserID != 1 || row.AdminSessionID != "issued_fixture" || row.AdminAuthState != "verified" || detail["phase"] != phase || detail["authMethod"] != "password" || detail["resource"] != "admin_session" {
			t.Fatalf("issued session lost after later failure: %+v", row)
		}
		if phase == "token_stored" && (row.BusinessCode == nil || *row.BusinessCode != 500 || strings.Contains(recorder.Body.String(), "fixture-issued-secret")) {
			t.Fatalf("failed issuance response lost failure or exposed token: %s %+v", recorder.Body.String(), row)
		}
	}
}

func TestAPIAccessAuditFiltersUseActualClickHouseDriverBinding(t *testing.T) {
	payload := clickhousefixture.HTTPHello(t, "26.5.1")
	queries := make(chan string, 2)
	fixture := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		body, err := io.ReadAll(request.Body)
		if err != nil {
			t.Error(err)
			return
		}
		query := string(body)
		if strings.HasPrefix(query, "SELECT displayName()") {
			_, _ = writer.Write(payload)
			return
		}
		queries <- query
		writer.Header().Set("Content-Length", "0")
	}))
	defer fixture.Close()
	db := clickhouse.OpenDB(&clickhouse.Options{Protocol: clickhouse.HTTP, Addr: []string{strings.TrimPrefix(fixture.URL, "http://")}, DialTimeout: time.Second})
	defer db.Close()
	connection := &chConn{db: db}
	connection.enabled.Store(true)
	service := &APIAccessService{CH: connection}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for _, filter := range []APIAccessQuery{
		{Hours: 1, PageSize: 10, Sort: "time"},
		{Hours: 1, PageSize: 10, Sort: "time", ClientIP: "192.0.2.1", UserName: "ops'?%", SessionID: "session'fixture"},
	} {
		_, _ = service.List(ctx, filter) // Empty fixture result stops after the count; assert the driver-emitted SQL.
		query := <-queries
		if !strings.Contains(query, "event_time >= toDateTime('") || !strings.Contains(query, "event_time <= toDateTime('") {
			t.Fatalf("time bounds not bound: %s", query)
		}
		if filter.ClientIP == "" {
			if strings.Contains(query, "admin_user_name") {
				t.Fatalf("unrequested filter applied: %s", query)
			}
			continue
		}
		for _, want := range []string{"client_ip = '192.0.2.1'", `positionCaseInsensitive(admin_user_name,'ops\'?%') > 0`, `admin_session_id = 'session\'fixture'`} {
			if !strings.Contains(query, want) {
				t.Fatalf("filter binding lost %q: %s", want, query)
			}
		}
	}
}
