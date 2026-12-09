package base

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"

	"terax_server/config"
	secretvault "terax_server/internal/kit/secret_vault"
	"terax_server/pkg/jwt"
	"terax_server/pkg/ssrfguard"
)

func TestSecurityCookieAndCSRFVerification(t *testing.T) {
	gin.SetMode(gin.TestMode)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "https://terax.example/api/login", nil)
	csrf := SetAdminSessionCookies(c, "sample-jwt-token")
	if len(csrf) < 32 {
		t.Fatalf("expected strong csrf token, got len=%d", len(csrf))
	}

	cookies := w.Result().Cookies()
	var sessCookie, csrfCookie *http.Cookie
	for _, ck := range cookies {
		switch ck.Name {
		case AdminSessionCookieName:
			sessCookie = ck
		case AdminCSRFCookieName:
			csrfCookie = ck
		}
	}
	if sessCookie == nil || !sessCookie.HttpOnly || !sessCookie.Secure || sessCookie.SameSite != http.SameSiteLaxMode {
		t.Fatalf("session cookie not hardened: %+v", sessCookie)
	}
	if csrfCookie == nil || csrfCookie.HttpOnly || !csrfCookie.Secure {
		t.Fatalf("csrf cookie misconfigured: %+v", csrfCookie)
	}

	// Missing X-CSRF-Token must fail
	req1 := httptest.NewRequest(http.MethodPost, "https://terax.example/api/terax/admin/products", nil)
	req1.Host = "terax.example"
	req1.Header.Set("Origin", "https://terax.example")
	req1.AddCookie(sessCookie)
	req1.AddCookie(csrfCookie)
	c1, _ := gin.CreateTestContext(httptest.NewRecorder())
	c1.Request = req1
	if verifyCookieCSRF(c1) {
		t.Fatal("cookie POST without X-CSRF-Token should be rejected")
	}

	// Cross-origin Origin must fail even with matching CSRF token
	req2 := httptest.NewRequest(http.MethodPost, "https://terax.example/api/terax/admin/products", nil)
	req2.Host = "terax.example"
	req2.Header.Set("Origin", "https://evil.example")
	req2.Header.Set(AdminCSRFHeaderName, csrf)
	req2.AddCookie(sessCookie)
	req2.AddCookie(csrfCookie)
	c2, _ := gin.CreateTestContext(httptest.NewRecorder())
	c2.Request = req2
	if verifyCookieCSRF(c2) {
		t.Fatal("cross-origin cookie POST must be rejected")
	}

	// Same-origin + matching CSRF token must succeed
	req3 := httptest.NewRequest(http.MethodPost, "https://terax.example/api/terax/admin/products", nil)
	req3.Host = "terax.example"
	req3.Header.Set("Origin", "https://terax.example")
	req3.Header.Set(AdminCSRFHeaderName, csrf)
	req3.AddCookie(sessCookie)
	req3.AddCookie(csrfCookie)
	c3, _ := gin.CreateTestContext(httptest.NewRecorder())
	c3.Request = req3
	if !verifyCookieCSRF(c3) {
		t.Fatal("valid same-origin CSRF request was rejected")
	}
}

func TestSecurityProtectedCacheKeysAndSlowLogScrub(t *testing.T) {
	for _, key := range []string{
		"terax:admin:token:1",
		"terax:admin:tokens:1",
		"terax:admin:online:1:abc",
		"terax:admin:oidc_flow:state",
		"terax:admin:login_lock:1.2.3.4",
		"terax:captcha:uuid-1",
		"terax:sec:ban:active",
	} {
		if !isProtectedCacheKey(key) {
			t.Fatalf("expected protected cache key %q to be blocked", key)
		}
	}
	if isProtectedCacheKey("terax:sys:dict:demo") {
		t.Fatal("non-sensitive dict cache key was wrongly blocked")
	}

	if got := sanitizeSlowLogCommand([]any{"AUTH", "super-secret-pass"}); strings.Contains(got, "super-secret-pass") {
		t.Fatalf("AUTH password leaked in slowlog: %s", got)
	}
	if got := sanitizeSlowLogCommand([]any{"SET", "terax:admin:token:1", "eyJhbGciOi..."}); strings.Contains(got, "eyJhbGciOi") {
		t.Fatalf("JWT leaked in slowlog: %s", got)
	}
}

func TestSecurityUploadAllowlistAndNoticeSanitizer(t *testing.T) {
	prev := config.C.App.UploadPath
	config.C.App.UploadPath = t.TempDir()
	t.Cleanup(func() { config.C.App.UploadPath = prev })

	for _, name := range []string{"evil.html", "xss.svg", "payload.js", "doc.xhtml", "shell.php"} {
		if _, _, err := saveFile(name, ""); err == nil {
			t.Fatalf("dangerous upload extension %q was allowed", name)
		}
	}
	if _, _, err := saveFile("photo.webp", "image/webp"); err != nil {
		t.Fatalf("safe webp extension was rejected: %v", err)
	}

	dirty := `<p>Hello</p><script>alert(1)</script><img src=x onerror="alert(2)"><a href="javascript:alert(3)">x</a>`
	clean := sanitizeNoticeHTML(dirty)
	for _, bad := range []string{"<script", "onerror", "javascript:"} {
		if strings.Contains(strings.ToLower(clean), bad) {
			t.Fatalf("notice sanitizer kept dangerous token %q: %s", bad, clean)
		}
	}
}

func TestSecuritySSRFGuardAndJWTEmptySecretPanic(t *testing.T) {
	if !ssrfguard.IsLoopbackHostname("localhost.") || !ssrfguard.IsLoopbackHostname("sub.localhost.") {
		t.Fatal("trailing-dot localhost bypassed IsLoopbackHostname")
	}
	for _, rawIP := range []string{"64:ff9b::7f00:1", "2002:7f00:0001::1", "2001:0::1", "::ffff:169.254.169.254"} {
		ip := net.ParseIP(rawIP)
		if ip == nil || !ssrfguard.IsPrivateIP(ip) {
			t.Fatalf("special IPv6 range %s bypassed IsPrivateIP", rawIP)
		}
	}

	defer func() {
		if recover() == nil {
			t.Fatal("jwt.Init(\"\") must panic instead of falling back to hardcoded default secret")
		}
	}()
	jwt.Init("")
}

func TestSecurityAuditCoversSensitiveMonitorMutations(t *testing.T) {
	mustAudit := [][2]string{
		{http.MethodPost, "/monitor/diagnostics/diag-key/regenerate"},
		{http.MethodDelete, "/monitor/cache/clearCacheAll"},
		{http.MethodDelete, "/monitor/cache/clearCacheName/foo"},
		{http.MethodPost, "/monitor/redis_memory/unlink"},
		{http.MethodPut, "/monitor/redis_memory/expire"},
		{http.MethodPut, "/monitor/api-access/config"},
		{http.MethodPost, "/monitor/observability-errors/batch-delete"},
		{http.MethodDelete, "/monitor/observability-errors"},
		{http.MethodPut, "/monitor/go_memory/config"},
		{http.MethodPut, "/monitor/redis_memory_guard/config"},
	}
	for _, tc := range mustAudit {
		if !securityOperation(tc[0], tc[1]) {
			t.Fatalf("expected %s %s to require Fail-Closed security audit", tc[0], tc[1])
		}
	}
}

func TestSecurityHardeningAllRound2Guards(t *testing.T) {
	gin.SetMode(gin.TestMode)

	// #3: Audit HMAC key derivation retains legacy verify compatibility & monotonic transition
	t.Setenv("SEC_AUDIT_HMAC_KEY", "")
	prevSecret := config.C.App.JwtSecret
	config.C.App.JwtSecret = "test-jwt-secret-0123456789abcdef0123456789"
	t.Cleanup(func() { config.C.App.JwtSecret = prevSecret })

	verifyKeys := config.SecAuditHMACVerifyKeys()
	if len(verifyKeys) != 2 || verifyKeys[0] == verifyKeys[1] {
		t.Fatalf("expected primary + legacy audit verify keys, got %d keys", len(verifyKeys))
	}
	now := time.Now().UTC().Truncate(time.Millisecond)
	rec1 := SecurityAuditRecord{ID: "1", SeqNo: 1, Domain: "admin", Severity: "info", EventTime: now, Action: "old", Resource: "sys", Phase: "completed", PrevHash: AuditChainGenesisHash}
	rec1.RecordHash = ComputeSecurityAuditHash(verifyKeys[1], rec1) // signed with legacy key
	rec2 := SecurityAuditRecord{ID: "2", SeqNo: 2, Domain: "admin", Severity: "info", EventTime: now, Action: "new", Resource: "sys", Phase: "completed", PrevHash: rec1.RecordHash}
	rec2.RecordHash = ComputeSecurityAuditHash(verifyKeys[0], rec2) // signed with new KDF key

	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()
	gormDB, err := gorm.Open(mysql.New(mysql.Config{Conn: sqlDB, SkipInitializeWithVersion: true}), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	cols := []string{"id", "seq_no", "domain", "severity", "prev_hash", "record_hash", "shipped_at", "event_time", "user_id", "user_name", "session_id", "token_hash", "action", "resource", "phase", "method", "path", "ip", "peer_ip", "user_agent", "request_id", "detail", "completed_at"}
	// SealSecurityAuditChain pre-pass (0 pending rows)
	mock.ExpectBegin()
	mock.ExpectQuery("SELECT .* FROM `sec_audit_chain_head`").
		WillReturnRows(sqlmock.NewRows([]string{"id", "last_seq_no", "last_hash", "update_time"}).AddRow(1, 2, rec2.RecordHash, now))
	mock.ExpectExec("UPDATE `mon_security_audit`").
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectQuery("SELECT .* FROM `mon_security_audit`").
		WillReturnRows(sqlmock.NewRows(cols))
	mock.ExpectCommit()
	// VerifySecurityAuditChain queries
	mock.ExpectQuery("SELECT count\\(\\*\\) FROM `mon_security_audit`").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	mock.ExpectQuery("SELECT .* FROM `sec_audit_chain_head`").
		WillReturnRows(sqlmock.NewRows([]string{"id", "last_seq_no", "last_hash", "update_time"}).AddRow(1, 2, rec2.RecordHash, now))
	mock.ExpectQuery("SELECT .* FROM `sec_audit_checkpoint`").
		WillReturnRows(sqlmock.NewRows([]string{"end_seq", "root_hash"}))
	mock.ExpectQuery("SELECT .* FROM `mon_security_audit`").
		WillReturnRows(sqlmock.NewRows(cols).
			AddRow(rec1.ID, rec1.SeqNo, rec1.Domain, rec1.Severity, rec1.PrevHash, rec1.RecordHash, nil, rec1.EventTime, 0, "", "", "", rec1.Action, rec1.Resource, rec1.Phase, "", "", "", "", "", "", "", nil).
			AddRow(rec2.ID, rec2.SeqNo, rec2.Domain, rec2.Severity, rec2.PrevHash, rec2.RecordHash, nil, rec2.EventTime, 0, "", "", "", rec2.Action, rec2.Resource, rec2.Phase, "", "", "", "", "", "", "", nil))

	verifyRes, verr := VerifySecurityAuditChain(context.Background(), gormDB, 1, 2)
	if verr != nil || !verifyRes.Valid || verifyRes.CheckedCount != 2 {
		t.Fatalf("mixed legacy->new audit chain must verify valid: res=%+v err=%v", verifyRes, verr)
	}

	// #4: DataScope subset guard blocks dept-only operator from escalating to all-data or foreign depts
	deptCap := operatorDataScopeCap{hasDept: true, deptIDSet: map[int]struct{}{101: {}}}
	if deptCap.allows("1", nil) {
		t.Fatal("dept-only operator must not be allowed to grant dataScope=1 (all)")
	}
	if deptCap.allows("4", nil) {
		t.Fatal("dept-only operator must not be allowed to grant dataScope=4 (dept+sub)")
	}
	if deptCap.allows("2", []int{101, 202}) {
		t.Fatal("dept-only operator must not be allowed to grant foreign dept 202")
	}
	if !deptCap.allows("3", nil) || !deptCap.allows("5", nil) || !deptCap.allows("2", []int{101}) {
		t.Fatal("dept-only operator should be allowed to grant subset scopes 3, 5, and own dept 101")
	}

	// #5 & #6: Login rejects cross-origin, text/plain, and >64 KiB body before binding
	ah := &AuthHandler{}
	r := gin.New()
	r.POST("/login", ah.Login)

	reqText := httptest.NewRequest(http.MethodPost, "https://terax.example/login", strings.NewReader(`{"username":"admin","password":"x"}`))
	reqText.Host = "terax.example"
	reqText.Header.Set("Content-Type", "text/plain")
	wText := httptest.NewRecorder()
	r.ServeHTTP(wText, reqText)
	if wText.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("text/plain login must be rejected with 415, got %d", wText.Code)
	}

	reqCross := httptest.NewRequest(http.MethodPost, "https://terax.example/login", strings.NewReader(`{"username":"admin","password":"x"}`))
	reqCross.Host = "terax.example"
	reqCross.Header.Set("Origin", "https://evil.example")
	reqCross.Header.Set("Content-Type", "application/json")
	wCross := httptest.NewRecorder()
	r.ServeHTTP(wCross, reqCross)
	if wCross.Code != http.StatusForbidden {
		t.Fatalf("cross-origin login must be rejected with 403, got %d", wCross.Code)
	}

	hugePayload := `{"username":"admin","pad":"` + strings.Repeat("a", 80<<10) + `"}`
	reqHuge := httptest.NewRequest(http.MethodPost, "https://terax.example/login", strings.NewReader(hugePayload))
	reqHuge.Host = "terax.example"
	reqHuge.Header.Set("Content-Type", "application/json")
	wHuge := httptest.NewRecorder()
	r.ServeHTTP(wHuge, reqHuge)
	if wHuge.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized login payload must be rejected with 413, got %d", wHuge.Code)
	}

	// #6b: Avatar upload rejects oversized body pre-parse with 413 (both ContentLength and chunked unknown-length)
	uh := &UserHandler{}
	r.POST("/avatar", func(c *gin.Context) {
		c.Set(CtxUserID, 1)
		uh.UploadAvatar(c)
	})
	var mpBuf bytes.Buffer
	mpBuf.WriteString("------teraxboundary\r\nContent-Disposition: form-data; name=\"avatarfile\"; filename=\"big.png\"\r\nContent-Type: image/png\r\n\r\n")
	mpBuf.Write(bytes.Repeat([]byte("A"), 3<<20))
	mpBuf.WriteString("\r\n------teraxboundary--\r\n")

	reqAv := httptest.NewRequest(http.MethodPost, "https://terax.example/avatar", bytes.NewReader(mpBuf.Bytes()))
	reqAv.Header.Set("Content-Type", "multipart/form-data; boundary=----teraxboundary")
	wAv := httptest.NewRecorder()
	r.ServeHTTP(wAv, reqAv)
	if wAv.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized avatar upload (with Content-Length) must be rejected with 413, got %d", wAv.Code)
	}

	reqAvChunked := httptest.NewRequest(http.MethodPost, "https://terax.example/avatar", bytes.NewReader(mpBuf.Bytes()))
	reqAvChunked.ContentLength = -1
	reqAvChunked.Header.Set("Content-Type", "multipart/form-data; boundary=----teraxboundary")
	wAvChunked := httptest.NewRecorder()
	r.ServeHTTP(wAvChunked, reqAvChunked)
	if wAvChunked.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized chunked avatar upload must be rejected with 413 pre-parse, got %d", wAvChunked.Code)
	}

	// #8 & #9: Sensitive sys_config masked-placeholder preservation & OIDC issuer/clientId change guard
	mk, _ := secretvault.GenerateMasterKeyHex()
	t.Setenv(secretvault.EnvMasterKey, mk)

	keptDiag, err := sealSensitiveSysConfig("mon_diag_api_key", "******", "real-diag-secret-value")
	if err != nil || keptDiag != "real-diag-secret-value" {
		t.Fatalf("saving masked placeholder on mon_diag_api_key must preserve existing secret, got %q err=%v", keptDiag, err)
	}
	if _, err := sealSensitiveSysConfig("mon_diag_api_key", "******", ""); err == nil {
		t.Fatal("creating new sensitive config with literal ****** must fail")
	}

	sealedOIDC, err := sealSensitiveSysConfig("oidc_config", `{"issuer":"https://idp-a.example","clientId":"cid-1","clientSecret":"top-secret-a"}`, "")
	if err != nil {
		t.Fatalf("seal initial oidc_config: %v", err)
	}
	// Same issuer & clientId with ****** -> preserves existing encrypted secret
	keptOIDC, err := sealSensitiveSysConfig("oidc_config", `{"issuer":"https://idp-a.example","clientId":"cid-1","clientSecret":"******"}`, sealedOIDC)
	if err != nil {
		t.Fatalf("preserving oidc secret with unchanged issuer/clientId failed: %v", err)
	}
	var parsedKept map[string]any
	_ = json.Unmarshal([]byte(keptOIDC), &parsedKept)
	if !secretvault.IsProtected(parsedKept["clientSecret"].(string)) {
		t.Fatalf("preserved oidc secret must remain encrypted")
	}
	// Changing issuer while leaving clientSecret masked -> MUST be rejected!
	if _, err := sealSensitiveSysConfig("oidc_config", `{"issuer":"https://evil-idp.example","clientId":"cid-1","clientSecret":"******"}`, sealedOIDC); err == nil {
		t.Fatal("changing OIDC issuer without new clientSecret must be rejected")
	}
	// Changing clientId while leaving clientSecret empty -> MUST be rejected!
	if _, err := sealSensitiveSysConfig("oidc_config", `{"issuer":"https://idp-a.example","clientId":"cid-2","clientSecret":""}`, sealedOIDC); err == nil {
		t.Fatal("changing OIDC clientId without new clientSecret must be rejected")
	}

	// #2: Sensitive path suppresses diag-key plaintext in OperationLog
	if !isSensitiveOperLogResponsePath("/api/monitor/diagnostics/diag-key/regenerate") {
		t.Fatal("diag-key regenerate path must be flagged for response suppression")
	}
}

func TestSecurityHardeningRound3EdgeGuards(t *testing.T) {
	gin.SetMode(gin.TestMode)

	// R3-#1: Cross-department DataScope grant must be rejected on capability check AND every binding/edit handler
	deptCap := operatorDataScopeCap{opUserID: 10, opDeptID: 101, hasDept: true, deptIDSet: map[int]struct{}{101: {}}}
	if deptCap.allows("3", nil, 202) {
		t.Fatal("dept-101 operator must NOT be allowed to grant dataScope=3 to dept-202 user")
	}
	if !deptCap.allows("3", nil, 101) {
		t.Fatal("dept-101 operator should be allowed to grant dataScope=3 to dept-101 user")
	}
	if deptCap.allowsTargetUser(20, 202) {
		t.Fatal("dept-101 operator must NOT target user in foreign dept 202")
	}
	if !deptCap.allowsTargetUser(11, 101) {
		t.Fatal("dept-101 operator should be allowed to target user in own dept 101")
	}

	// Handler-level reproduction: dept-101 operator tries UpdateAuthRole & SelectAllAuthUser on dept-202 user
	{
		sqlDB, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		defer sqlDB.Close()
		gormDB, err := gorm.Open(mysql.New(mysql.Config{Conn: sqlDB, SkipInitializeWithVersion: true}), &gorm.Config{DisableAutomaticPing: true})
		if err != nil {
			t.Fatal(err)
		}

		// Case 1a: PUT /system/user/authRole?userId=20&roleIds=30 (target user 20 in dept 202 -> 403)
		mock.ExpectQuery("SELECT r\\.role_id, r\\.role_key, r\\.data_scope FROM sys_role r").
			WithArgs(10).
			WillReturnRows(sqlmock.NewRows([]string{"role_id", "role_key", "data_scope"}).AddRow(2, "dept_mgr", "3"))
		mock.ExpectQuery("SELECT user_id, dept_dept_id FROM `sys_user`").
			WithArgs(20).
			WillReturnRows(sqlmock.NewRows([]string{"user_id", "dept_dept_id"}).AddRow(20, 202))

		uh := NewUserHandler(NewUserService(gormDB))
		w1 := httptest.NewRecorder()
		c1, _ := gin.CreateTestContext(w1)
		c1.Request = httptest.NewRequest(http.MethodPut, "/system/user/authRole?userId=20&roleIds=30", nil)
		c1.Set(CtxUserID, 10)
		c1.Set(CtxDeptID, "101")
		uh.UpdateAuthRole(c1)
		if w1.Code != http.StatusForbidden {
			t.Fatalf("cross-dept UpdateAuthRole must return 403, got %d body=%s", w1.Code, w1.Body.String())
		}

		// Case 1b: PUT /system/role/authUser/selectAll?roleId=30&userIds=20 (target user 20 in dept 202 -> 403)
		mock.ExpectQuery("SELECT r\\.role_id, r\\.role_key, r\\.data_scope FROM sys_role r").
			WithArgs(10).
			WillReturnRows(sqlmock.NewRows([]string{"role_id", "role_key", "data_scope"}).AddRow(2, "dept_mgr", "3"))
		mock.ExpectQuery("SELECT user_id, dept_dept_id FROM `sys_user`").
			WithArgs(20).
			WillReturnRows(sqlmock.NewRows([]string{"user_id", "dept_dept_id"}).AddRow(20, 202))

		rh := NewRoleHandler(&RoleService{DB: gormDB})
		w2 := httptest.NewRecorder()
		c2, _ := gin.CreateTestContext(w2)
		c2.Request = httptest.NewRequest(http.MethodPut, "/system/role/authUser/selectAll?roleId=30&userIds=20", nil)
		c2.Set(CtxUserID, 10)
		c2.Set(CtxDeptID, "101")
		rh.SelectAllAuthUser(c2)
		if w2.Code != http.StatusForbidden {
			t.Fatalf("cross-dept SelectAllAuthUser must return 403, got %d body=%s", w2.Code, w2.Body.String())
		}

		// Case 1c: POST /system/user creating user in dept 202 -> 403
		mock.ExpectQuery("SELECT r\\.role_id, r\\.role_key, r\\.data_scope FROM sys_role r").
			WithArgs(10).
			WillReturnRows(sqlmock.NewRows([]string{"role_id", "role_key", "data_scope"}).AddRow(2, "dept_mgr", "3"))

		w3 := httptest.NewRecorder()
		c3, _ := gin.CreateTestContext(w3)
		c3.Request = httptest.NewRequest(http.MethodPost, "/system/user", strings.NewReader(`{"userName":"cross","nickName":"Cross","deptId":202,"roleIds":[30]}`))
		c3.Request.Header.Set("Content-Type", "application/json")
		c3.Set(CtxUserID, 10)
		c3.Set(CtxDeptID, "101")
		uh.Create(c3)
		if w3.Code != http.StatusForbidden {
			t.Fatalf("cross-dept User Create must return 403, got %d body=%s", w3.Code, w3.Body.String())
		}

		// Case 1d: PUT /system/user moving own-dept user 11 to foreign dept 202 -> 403
		mock.ExpectQuery("SELECT r\\.role_id, r\\.role_key, r\\.data_scope FROM sys_role r").
			WithArgs(10).
			WillReturnRows(sqlmock.NewRows([]string{"role_id", "role_key", "data_scope"}).AddRow(2, "dept_mgr", "3"))
		mock.ExpectQuery("SELECT user_id, dept_dept_id FROM `sys_user`").
			WithArgs(11, 1).
			WillReturnRows(sqlmock.NewRows([]string{"user_id", "dept_dept_id"}).AddRow(11, 101))

		w4 := httptest.NewRecorder()
		c4, _ := gin.CreateTestContext(w4)
		c4.Request = httptest.NewRequest(http.MethodPut, "/system/user", strings.NewReader(`{"userId":11,"deptId":202,"roleIds":[30]}`))
		c4.Request.Header.Set("Content-Type", "application/json")
		c4.Set(CtxUserID, 10)
		c4.Set(CtxDeptID, "101")
		uh.Update(c4)
		if w4.Code != http.StatusForbidden {
			t.Fatalf("moving user to foreign dept must return 403, got %d body=%s", w4.Code, w4.Body.String())
		}

		// Case 1e: PUT /system/role/dataScope setting role 31 (already bound to dept-202 user) to dataScope=3 -> 403
		// 1) assertOperatorRoleSubset checks existing role 31 (currently dataScope=5, no menu perms)
		mock.ExpectQuery("SELECT r\\.role_id, r\\.role_key, r\\.data_scope FROM sys_role r").
			WithArgs(10).
			WillReturnRows(sqlmock.NewRows([]string{"role_id", "role_key", "data_scope"}).AddRow(2, "dept_mgr", "3"))
		mock.ExpectQuery("SELECT role_id, role_key, data_scope FROM `sys_role`").
			WithArgs(31).
			WillReturnRows(sqlmock.NewRows([]string{"role_id", "role_key", "data_scope"}).AddRow(31, "shared_role", "5"))
		mock.ExpectQuery("SELECT DISTINCT m\\.perms FROM sys_menu m").
			WithArgs(31).
			WillReturnRows(sqlmock.NewRows([]string{"perms"}))
		// 2) loadRoleBoundUserDeptIDs returns dept 202
		mock.ExpectQuery("SELECT DISTINCT u\\.dept_dept_id FROM sys_user_role ur").
			WithArgs(31).
			WillReturnRows(sqlmock.NewRows([]string{"dept_dept_id"}).AddRow(202))
		// 3) assertOperatorDataScopeSubset loads operator cap and rejects dataScope=3 for bound dept 202
		mock.ExpectQuery("SELECT r\\.role_id, r\\.role_key, r\\.data_scope FROM sys_role r").
			WithArgs(10).
			WillReturnRows(sqlmock.NewRows([]string{"role_id", "role_key", "data_scope"}).AddRow(2, "dept_mgr", "3"))

		w5 := httptest.NewRecorder()
		c5, _ := gin.CreateTestContext(w5)
		c5.Request = httptest.NewRequest(http.MethodPut, "/system/role/dataScope", strings.NewReader(`{"roleId":31,"dataScope":"3"}`))
		c5.Request.Header.Set("Content-Type", "application/json")
		c5.Set(CtxUserID, 10)
		c5.Set(CtxDeptID, "101")
		rh.DataScope(c5)
		if w5.Code != http.StatusForbidden {
			t.Fatalf("escalating DataScope=3 on role bound to dept-202 user must return 403, got %d body=%s", w5.Code, w5.Body.String())
		}

		// Case 1f: Positive control — binding dataScope=3 role (no extra menus) to dept-101 user passes guard
		mock.ExpectQuery("SELECT r\\.role_id, r\\.role_key, r\\.data_scope FROM sys_role r").
			WithArgs(10).
			WillReturnRows(sqlmock.NewRows([]string{"role_id", "role_key", "data_scope"}).AddRow(2, "dept_mgr", "3"))
		mock.ExpectQuery("SELECT user_id, dept_dept_id FROM `sys_user`").
			WithArgs(11).
			WillReturnRows(sqlmock.NewRows([]string{"user_id", "dept_dept_id"}).AddRow(11, 101))
		mock.ExpectQuery("SELECT role_id, role_key, data_scope FROM `sys_role`").
			WithArgs(30).
			WillReturnRows(sqlmock.NewRows([]string{"role_id", "role_key", "data_scope"}).AddRow(30, "dept_staff", "3"))
		mock.ExpectQuery("SELECT DISTINCT m\\.perms FROM sys_menu m").
			WithArgs(30).
			WillReturnRows(sqlmock.NewRows([]string{"perms"}))

		w6 := httptest.NewRecorder()
		c6, _ := gin.CreateTestContext(w6)
		c6.Request = httptest.NewRequest(http.MethodPut, "/system/user/authRole?userId=11&roleIds=30", nil)
		c6.Set(CtxUserID, 10)
		c6.Set(CtxDeptID, "101")
		if !assertOperatorRoleBindForUsers(c6, gormDB, []int{30}, []int{11}) {
			t.Fatalf("same-dept role binding should be allowed, got status=%d body=%s", w6.Code, w6.Body.String())
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatalf("unmet sqlmock expectations in cross-dept guard test: %v", err)
		}
	}

	// R3-#2: OIDC case-insensitive JSON canonicalization (ClientSecret / Issuer / ClientId)
	{
		mk, _ := secretvault.GenerateMasterKeyHex()
		t.Setenv(secretvault.EnvMasterKey, mk)

		// Mixed-case ClientSecret MUST be encrypted and stored under canonical keys
		sealedMixed, err := sealSensitiveSysConfig(
			"oidc_config",
			`{"enabled":true,"Issuer":"https://idp-mixed.example","ClientId":"cid-mixed","ClientSecret":"top-secret-mixed"}`,
			"",
		)
		if err != nil {
			t.Fatalf("seal mixed-case oidc_config failed: %v", err)
		}
		if strings.Contains(sealedMixed, "top-secret-mixed") {
			t.Fatalf("mixed-case ClientSecret leaked plaintext after seal: %s", sealedMixed)
		}
		var canonical oidcConfig
		if err := json.Unmarshal([]byte(sealedMixed), &canonical); err != nil {
			t.Fatalf("unmarshal canonical sealed oidc_config: %v", err)
		}
		if !secretvault.IsProtected(canonical.ClientSecret) {
			t.Fatalf("canonical clientSecret must be encrypted, got %q", canonical.ClientSecret)
		}

		// Masking raw mixed-case ClientSecret MUST NOT expose plaintext
		maskedRaw := maskSysConfigValue("oidc_config", `{"Issuer":"https://idp-mixed.example","ClientSecret":"top-secret-mixed"}`)
		if strings.Contains(maskedRaw, "top-secret-mixed") || !strings.Contains(maskedRaw, `"clientSecret":"******"`) {
			t.Fatalf("maskSysConfigValue leaked or failed to mask mixed-case ClientSecret: %s", maskedRaw)
		}

		// Legacy stored uppercase Issuer MUST block silent secret inheritance when switching Issuer
		legacyStored := `{"enabled":true,"Issuer":"https://old-idp.example","ClientId":"cid-old","ClientSecret":"` + canonical.ClientSecret + `"}`
		if _, err := sealSensitiveSysConfig(
			"oidc_config",
			`{"enabled":true,"issuer":"https://evil-idp.example","clientId":"cid-old","clientSecret":"******"}`,
			legacyStored,
		); err == nil {
			t.Fatal("changing issuer against legacy uppercase-Issuer stored config must be rejected")
		}

		// Case-duplicate key smuggling MUST be rejected on write and redacted on read
		smuggled := `{"issuer":"https://old-idp.example","clientId":"cid-old","clientSecret":"******","ClientSecret":"smuggled-secret"}`
		if _, err := sealSensitiveSysConfig("oidc_config", smuggled, sealedMixed); err == nil {
			t.Fatal("duplicate case-variant OIDC keys must be rejected")
		}
		if got := maskSysConfigValue("oidc_config", smuggled); got != "[REDACTED]" {
			t.Fatalf("duplicate case-variant OIDC keys must redact fail-closed, got %q", got)
		}
	}

	// R3-#4: Partial-range audit chain verification (startSeq=3) MUST detect key downgrade from earlier seq=1
	{
		t.Setenv("SEC_AUDIT_HMAC_KEY", "")
		prevSecret := config.C.App.JwtSecret
		config.C.App.JwtSecret = "test-jwt-secret-0123456789abcdef0123456789"
		t.Cleanup(func() { config.C.App.JwtSecret = prevSecret })

		verifyKeys := config.SecAuditHMACVerifyKeys()
		primaryKey, legacyKey := verifyKeys[0], verifyKeys[1]
		now := time.Now().UTC().Truncate(time.Millisecond)

		rec1 := SecurityAuditRecord{ID: "1", SeqNo: 1, Domain: "admin", Severity: "info", EventTime: now, Action: "a1", Resource: "sys", Phase: "completed", PrevHash: AuditChainGenesisHash}
		rec1.RecordHash = ComputeSecurityAuditHash(primaryKey, rec1) // primary!
		rec2 := SecurityAuditRecord{ID: "2", SeqNo: 2, Domain: "admin", Severity: "info", EventTime: now, Action: "a2", Resource: "sys", Phase: "completed", PrevHash: rec1.RecordHash}
		rec2.RecordHash = ComputeSecurityAuditHash(legacyKey, rec2) // downgraded!
		rec3 := SecurityAuditRecord{ID: "3", SeqNo: 3, Domain: "admin", Severity: "info", EventTime: now, Action: "a3", Resource: "sys", Phase: "completed", PrevHash: rec2.RecordHash}
		rec3.RecordHash = ComputeSecurityAuditHash(legacyKey, rec3) // still downgraded!

		sqlDB, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		defer sqlDB.Close()
		gormDB, err := gorm.Open(mysql.New(mysql.Config{Conn: sqlDB, SkipInitializeWithVersion: true}), &gorm.Config{DisableAutomaticPing: true})
		if err != nil {
			t.Fatal(err)
		}
		cols := []string{"id", "seq_no", "domain", "severity", "prev_hash", "record_hash", "shipped_at", "event_time", "user_id", "user_name", "session_id", "token_hash", "action", "resource", "phase", "method", "path", "ip", "peer_ip", "user_agent", "request_id", "detail", "completed_at"}
		addAuditRow := func(rows *sqlmock.Rows, r SecurityAuditRecord) *sqlmock.Rows {
			return rows.AddRow(r.ID, r.SeqNo, r.Domain, r.Severity, r.PrevHash, r.RecordHash, nil, r.EventTime, 0, "", "", "", r.Action, r.Resource, r.Phase, "", "", "", "", "", "", "", nil)
		}

		// SealSecurityAuditChain pre-pass (0 pending rows)
		mock.ExpectBegin()
		mock.ExpectQuery("SELECT .* FROM `sec_audit_chain_head`").
			WillReturnRows(sqlmock.NewRows([]string{"id", "last_seq_no", "last_hash", "update_time"}).AddRow(1, 3, rec3.RecordHash, now))
		mock.ExpectExec("UPDATE `mon_security_audit`").WillReturnResult(sqlmock.NewResult(0, 0))
		mock.ExpectQuery("SELECT .* FROM `mon_security_audit`").WillReturnRows(sqlmock.NewRows(cols))
		mock.ExpectCommit()

		// VerifySecurityAuditChain(startSeq=3, endSeq=3):
		mock.ExpectQuery("SELECT count\\(\\*\\) FROM `mon_security_audit`").
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
		mock.ExpectQuery("SELECT .* FROM `sec_audit_chain_head`").
			WillReturnRows(sqlmock.NewRows([]string{"id", "last_seq_no", "last_hash", "update_time"}).AddRow(1, 3, rec3.RecordHash, now))
		mock.ExpectQuery("SELECT .* FROM `sec_audit_checkpoint`").
			WillReturnRows(sqlmock.NewRows([]string{"end_seq", "root_hash"}))
		// Batch fetch [seq=3]
		mock.ExpectQuery("SELECT .* FROM `mon_security_audit`").
			WillReturnRows(addAuditRow(sqlmock.NewRows(cols), rec3))
		// Immediate prior [seq=2] (legacy)
		mock.ExpectQuery("SELECT .* FROM `mon_security_audit`").
			WillReturnRows(addAuditRow(sqlmock.NewRows(cols), rec2))
		// Backtrack scan seq < 2 finds [seq=1] (primary) -> seenPrimaryKey = true!
		mock.ExpectQuery("SELECT .* FROM `mon_security_audit`").
			WillReturnRows(addAuditRow(sqlmock.NewRows(cols), rec1))

		res, verr := VerifySecurityAuditChain(context.Background(), gormDB, 3, 3)
		if verr != nil {
			t.Fatalf("VerifySecurityAuditChain(3,3) unexpected err: %v", verr)
		}
		if res.Valid || len(res.BrokenSeqs) == 0 || res.BrokenSeqs[0] != 3 {
			t.Fatalf("partial-range verify on [primary, legacy, legacy] from seq=3 must fail at seq=3, got %+v", res)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatalf("unmet sqlmock expectations in audit range downgrade test: %v", err)
		}
	}
}
