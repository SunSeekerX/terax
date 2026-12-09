package base

import (
	"context"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"

	"terax_server/pkg/response"
)

func securityAuditFixture(t *testing.T) (*gorm.DB, sqlmock.Sqlmock) {
	t.Helper()
	connection, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { connection.Close() })
	db, err := gorm.Open(mysql.New(mysql.Config{Conn: connection, SkipInitializeWithVersion: true}), &gorm.Config{SkipDefaultTransaction: true, DisableAutomaticPing: true})
	if err != nil {
		t.Fatal(err)
	}
	return db, mock
}

func TestSecurityAuditFailureBlocksPrivilegeChangesButNotRevocation(t *testing.T) {
	for _, revoke := range []bool{false, true} {
		t.Run(map[bool]string{false: "change", true: "revoke"}[revoke], func(t *testing.T) {
			db, mock := securityAuditFixture(t)
			mock.ExpectExec("INSERT INTO `mon_security_audit`").WillReturnError(errors.New("fixture audit unavailable"))
			logged := make(chan struct{}, 1)
			if revoke {
				mock.ExpectExec("INSERT INTO `mon_oper_log`").WillReturnResult(sqlmock.NewResult(1, 1))
				db.Callback().Create().After("gorm:create").Register("ordinary_log_finished", func(query *gorm.DB) {
					if _, ok := query.Statement.Dest.(*SysOperLog); ok {
						logged <- struct{}{}
					}
				})
			}
			method, path := "PUT", "/system/user"
			if revoke {
				method, path = "DELETE", "/monitor/online/session"
			}
			executed := false
			router := gin.New()
			router.Handle(method, path, OperationLog(db, "安全操作", "3"), func(c *gin.Context) { executed = true; response.Ok(c) })
			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, httptest.NewRequest(method, path, nil))
			if executed != revoke {
				t.Fatalf("revoke=%t executed=%t", revoke, executed)
			}
			if revoke {
				select {
				case <-logged:
				case <-time.After(time.Second):
					t.Fatal("ordinary log did not settle")
				}
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestSecurityAuditResultFailureDoesNotDeliverSuccess(t *testing.T) {
	db, mock := securityAuditFixture(t)
	mock.ExpectExec("INSERT INTO `mon_security_audit`").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("UPDATE `mon_security_audit`").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("UPDATE `mon_security_audit`").WillReturnError(errors.New("fixture result unavailable"))
	router := gin.New()
	executed := false
	router.PUT("/system/user", OperationLog(db, "用户管理", "3"), func(c *gin.Context) {
		executed = true
		c.Header("Content-Type", "text/csv")
		c.Header("Content-Disposition", "attachment; filename=fixture.csv")
		response.Ok(c, "fixture-success")
	})
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest("PUT", "/system/user", nil))
	if !executed || strings.Contains(recorder.Body.String(), "fixture-success") || !strings.Contains(recorder.Body.String(), "请刷新核对") {
		t.Fatalf("uncertain outcome was reported as success: %s", recorder.Body.String())
	}
	if recorder.Header().Get("Content-Disposition") != "" || !strings.HasPrefix(recorder.Header().Get("Content-Type"), "application/json") {
		t.Fatal("audit failure retained attachment headers")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestHistoricalAPIAccessListRedactsStoredCredentials(t *testing.T) {
	connection, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer connection.Close()
	ch := &chConn{db: connection}
	ch.enabled.Store(true)
	mock.ExpectQuery("SELECT count\\(\\)").WillReturnRows(sqlmock.NewRows([]string{"total", "slow", "exempt", "max"}).AddRow(1, 0, 0, 0))
	columns := make([]string, 28)
	for i := range columns {
		columns[i] = string(rune('a' + i))
	}
	mock.ExpectQuery("SELECT toUnixTimestamp64Milli").WillReturnRows(sqlmock.NewRows(columns).AddRow(time.Now().UnixMilli(), "fixture", "go", "worker", "GET", "/ws/relay", "/ws/relay", "ToKeN=old-secret&ticket=old-ticket&ids=1,2", 101, 0, 0, 0, "", 0, "ip", "ua", "", "", 0, "", "", "", "", "peer", "host", nil, nil, ""))
	result, err := (&APIAccessService{CH: ch}).List(context.Background(), APIAccessQuery{Hours: 24, PageSize: 100, Sort: "time"})
	if err != nil {
		t.Fatal(err)
	}
	rows := result["rows"].([]APIAccessRow)
	if len(rows) != 1 || rows[0].Query != "ToKeN=[redacted]&ticket=[redacted]&ids=1,2" {
		t.Fatalf("historical secret escaped: %+v", rows)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestSecurityAuditCleanupDrainsExpiredBatches(t *testing.T) {
	db, mock := securityAuditFixture(t)
	mock.ExpectExec("DELETE FROM `mon_security_audit` WHERE `event_time` < \\? LIMIT 1000").WithArgs(sqlmock.AnyArg()).WillReturnResult(sqlmock.NewResult(0, 1000))
	mock.ExpectExec("DELETE FROM `mon_security_audit` WHERE `event_time` < \\? LIMIT 1000").WithArgs(sqlmock.AnyArg()).WillReturnResult(sqlmock.NewResult(0, 2))
	(&APIAccessService{DB: db}).cleanupSecurityAudit(context.Background())
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestSecurityAuditSessionEventPersistsDuringAccessBackoff(t *testing.T) {
	db, mock := securityAuditFixture(t)
	mock.ExpectExec("INSERT INTO `mon_security_audit`").WillReturnResult(sqlmock.NewResult(0, 1))
	service := &APIAccessService{DB: db, retryAt: time.Now().Add(time.Hour)}
	service.writeBatch(context.Background(), []APIAccessRow{{securityOnly: true, Timestamp: time.Now().UnixMilli(), EventID: "fixture-event", Method: "WS", AuditDetail: `{"action":"connected"}`, AdminUserID: 42}})
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
