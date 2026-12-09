package base

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func TestWebSocketAuditRecordsIdentityBeforeDisconnectWithoutRetainingCredentials(t *testing.T) {
	service := &APIAccessService{workerID: "fixture_go", queue: make(chan APIAccessRow, 2)}
	policy, err := buildAPIAccessPolicy(defaultAPIAccessConfig())
	if err != nil {
		t.Fatal(err)
	}
	service.policy.Store(policy)
	previous := apiAccessService.Swap(service)
	t.Cleanup(func() { apiAccessService.Store(previous) })
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodGet, "http://terax.example/ws/monitor?token=fixture-secret", nil)
	c.Request.RemoteAddr = "192.0.2.7:1234"
	c.Request.Header.Set("User-Agent", "fixture-client")
	var snapshot APIAccessRow
	WrapAPIAccessHTTP(func(_ http.ResponseWriter, r *http.Request) {
		SetRequestAPIAccessAdmin(r, 3, "ops", "session-fixture", "fixture-secret")
		snapshot = WebSocketAuditSnapshot(r)
		RecordWebSocketAudit(snapshot, map[string]interface{}{"action": "connected", "outcome": "verified"}, time.Millisecond)
		select {
		case row := <-service.queue:
			if row.Method != "WS" || row.StatusCode != 0 || row.BusinessCode != nil || row.ResponseBytes != nil || row.AdminUserID != 3 || row.AdminSessionID != "session-fixture" || row.AdminAuthState != "verified" || row.Query != "" || row.UserAgent != "fixture-client" || row.PeerIP != "192.0.2.7" {
				t.Fatalf("invalid immediate audit: %+v", row)
			}
			if strings.Contains(row.AuditDetail, "fixture-secret") || row.AdminTokenHash == "fixture-secret" || len(row.AdminTokenHash) != 64 {
				t.Fatal("raw credential escaped")
			}
		default:
			t.Fatal("connection audit waited for handler/disconnect")
		}
	})(c)
	SetAPIAccessAdmin(c, 9, "changed", "other", "other-token")
	RecordWebSocketAudit(snapshot, map[string]interface{}{"action": "subscribe", "outcome": "accepted"}, time.Millisecond)
	row := <-service.queue
	if row.AdminUserID != 3 || row.AdminUserName != "ops" {
		t.Fatalf("snapshot retained mutable request identity: %+v", row)
	}
	if !validAPIAccessMethod("WS", false) {
		t.Fatal("WS filter is unavailable")
	}
}
