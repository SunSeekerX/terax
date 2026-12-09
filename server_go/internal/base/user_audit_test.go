package base

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

func TestUserAuditSnapshotsPreserveIdentityAndExcludeSecrets(t *testing.T) {
	connection, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer connection.Close()
	db, err := gorm.Open(mysql.New(mysql.Config{Conn: connection, SkipInitializeWithVersion: true}), &gorm.Config{DisableAutomaticPing: true})
	if err != nil {
		t.Fatal(err)
	}
	service := NewUserService(db)
	columns := []string{"user_id", "user_name", "nick_name", "user_type", "email", "phonenumber", "sex", "avatar", "remark", "status", "del_flag", "dept_dept_id", "allow_multi_session"}
	userQuery := "SELECT `user_id`,`user_name`,`nick_name`,`user_type`,`email`,`phonenumber`,`sex`,`avatar`,`remark`,`status`,`del_flag`,`dept_dept_id`,`allow_multi_session` FROM `sys_user`"
	mock.ExpectQuery(userQuery).WithArgs(3).WillReturnRows(sqlmock.NewRows(columns).AddRow(3, "ops", "Operator", "00", "ops@example.test", nil, "0", "", "fixture", "0", "0", nil, 1))
	mock.ExpectQuery("SELECT `user_id`,`role_id` FROM `sys_user_role`").WithArgs(3).WillReturnRows(sqlmock.NewRows([]string{"user_id", "role_id"}).AddRow(3, 1))
	before := service.auditSnapshot(context.Background(), []int{3})
	if before.State != "known" || len(before.Users) != 1 || before.Users[0].UserName != "ops" || before.Users[0].RoleIDs[0] != 1 || before.Users[0].Phonenumber != nil {
		t.Fatalf("lost actual snapshot: %+v", before)
	}
	raw, err := json.Marshal(before)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"password", "salt", "token", "jwt"} {
		if strings.Contains(string(raw), secret) {
			t.Fatalf("audit included secret column %s: %s", secret, raw)
		}
	}
	mock.ExpectQuery(userQuery).WithArgs(3).WillReturnError(errors.New("fixture snapshot unavailable"))
	after := service.auditSnapshot(context.Background(), []int{3})
	if after.State != "unknown" || after.Users != nil {
		t.Fatalf("unavailable snapshot became an empty known user set: %+v", after)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestUserAuditFailureDoesNotClaimPasswordChanged(t *testing.T) {
	connection, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer connection.Close()
	db, err := gorm.Open(mysql.New(mysql.Config{Conn: connection, SkipInitializeWithVersion: true}), &gorm.Config{DisableAutomaticPing: true})
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		mock.ExpectQuery("SELECT .* FROM `sys_user`").WithArgs(3).WillReturnError(errors.New("fixture audit failure"))
	}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("PUT", "/system/user/resetPwd", nil)
	finish := NewUserHandler(NewUserService(db)).beginAudit(c, "user_password_reset", []int{3})
	finish(false, []int{3}, true)
	var detail map[string]interface{}
	if err := json.Unmarshal([]byte(c.GetString(apiAccessAuditDetailKey)), &detail); err != nil {
		t.Fatal(err)
	}
	if detail["phase"] != "failed" || detail["passwordChanged"] != nil || detail["before"].(map[string]interface{})["state"] != "unknown" || detail["after"].(map[string]interface{})["state"] != "unknown" {
		t.Fatalf("failed operation fabricated a change: %+v", detail)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
