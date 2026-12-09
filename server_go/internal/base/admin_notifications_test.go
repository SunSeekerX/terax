package base

import (
	"context"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

func TestAdminNotificationDeleteScopeAndRollback(t *testing.T) {
	for _, test := range []struct {
		name     string
		id       uint64
		operator string
		failRead bool
	}{
		{name: "single shared notification", id: 42, operator: "="},
		{name: "all notifications preserve read watermark", operator: ">"},
		{name: "receipt failure rolls back notification deletion", id: 42, operator: "=", failRead: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			connection, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = connection.Close() })
			db, err := gorm.Open(mysql.New(mysql.Config{Conn: connection, SkipInitializeWithVersion: true}), &gorm.Config{DisableAutomaticPing: true})
			if err != nil {
				t.Fatal(err)
			}
			var argument driver.Value = int64(test.id)
			failure := errors.New("receipt deletion failed")
			mock.ExpectBegin()
			mock.ExpectExec("DELETE FROM `mon_notification` WHERE `id` " + test.operator + " ?").WithArgs(argument).WillReturnResult(sqlmock.NewResult(0, 1))
			receipts := mock.ExpectExec("DELETE FROM `mon_notification_read` WHERE `notification_id` " + test.operator + " ?").WithArgs(argument)
			if test.failRead {
				receipts.WillReturnError(failure)
				mock.ExpectRollback()
			} else {
				receipts.WillReturnResult(sqlmock.NewResult(0, 2))
				mock.ExpectCommit()
			}
			err = deleteAdminNotifications(context.Background(), db, test.id)
			if test.failRead && !errors.Is(err, failure) || !test.failRead && err != nil {
				t.Fatalf("unexpected deletion result: %v", err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestAdminNotificationDeleteRejectsInvalidIDWithoutClearing(t *testing.T) {
	for _, id := range []string{"0", "invalid", "18446744073709551616"} {
		recorder := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(recorder)
		c.Request = httptest.NewRequest("DELETE", "/monitor/notifications/"+id, nil)
		c.Params = gin.Params{{Key: "id", Value: id}}
		(&AdminNotificationHandler{}).Delete(c)
		var result struct{ Code int }
		if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil || result.Code != 400 {
			t.Fatalf("invalid ID %q must not reach notification deletion: %s", id, recorder.Body.String())
		}
	}
}
