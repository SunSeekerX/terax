package base

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"strings"
	"testing"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type relationRecorder struct {
	queries                    []string
	params                     [][]driver.NamedValue
	commits, rollbacks, failAt int
}

type relationResult struct{}

func (relationResult) LastInsertId() (int64, error) { return 0, nil }
func (relationResult) RowsAffected() (int64, error) { return 1, nil }

func (r *relationRecorder) Connect(context.Context) (driver.Conn, error) { return r, nil }
func (r *relationRecorder) Driver() driver.Driver                        { return r }
func (r *relationRecorder) Open(string) (driver.Conn, error)             { return r, nil }
func (r *relationRecorder) Close() error                                 { return nil }
func (r *relationRecorder) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("unexpected prepare")
}
func (r *relationRecorder) Begin() (driver.Tx, error) { return r, nil }
func (r *relationRecorder) Commit() error             { r.commits++; return nil }
func (r *relationRecorder) Rollback() error           { r.rollbacks++; return nil }
func (r *relationRecorder) ExecContext(_ context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	r.queries = append(r.queries, query)
	r.params = append(r.params, append([]driver.NamedValue(nil), args...))
	if r.failAt == len(r.queries) {
		return nil, errors.New("injected write failure")
	}
	return relationResult{}, nil
}

func relationTestDB(t *testing.T, recorder *relationRecorder) *gorm.DB {
	t.Helper()
	conn := sql.OpenDB(recorder)
	t.Cleanup(func() { _ = conn.Close() })
	db, err := gorm.Open(mysql.New(mysql.Config{Conn: conn, SkipInitializeWithVersion: true}), &gorm.Config{DisableAutomaticPing: true, Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	return db
}

func TestORMRelationBatchingAndRollback(t *testing.T) {
	rows := make([][2]int, 1001)
	for index := range rows {
		rows[index] = [2]int{index + 1, 7}
	}
	for _, failAt := range []int{0, 2} {
		recorder := &relationRecorder{failAt: failAt}
		db := relationTestDB(t, recorder)
		err := batchInsertPairs(db, "sys_user_role", "user_id", "role_id", rows, true)
		if (err != nil) != (failAt > 0) {
			t.Fatalf("failAt=%d err=%v", failAt, err)
		}
		if len(recorder.queries) != 2 || len(recorder.params[0]) != 2000 || len(recorder.params[1]) != 2 {
			t.Fatalf("batch shape: queries=%d params=%v", len(recorder.queries), recorder.params)
		}
		for _, query := range recorder.queries {
			if !strings.HasPrefix(query, "INSERT IGNORE INTO `sys_user_role`") || strings.Contains(query, "UPDATE") {
				t.Fatalf("idempotent grant changed existing bindings: %s", query)
			}
		}
		if failAt == 0 && (recorder.commits != 1 || recorder.rollbacks != 0) {
			t.Fatalf("commit: %+v", recorder)
		}
		if failAt > 0 && (recorder.commits != 0 || recorder.rollbacks != 1) {
			t.Fatalf("rollback: %+v", recorder)
		}
	}
}

func TestORMRelationEmptyAndStrictWrites(t *testing.T) {
	recorder := &relationRecorder{}
	db := relationTestDB(t, recorder)
	if err := batchInsertPairs(db, "sys_user_post", "user_id", "post_id", nil, false); err != nil {
		t.Fatal(err)
	}
	if len(recorder.queries) != 0 {
		t.Fatal("empty relation list wrote to the database")
	}
	if err := batchInsertPairs(db, "sys_user_post", "user_id", "post_id", [][2]int{{4, 9}}, false); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(recorder.queries[0], "IGNORE") {
		t.Fatal("ordinary relation replacement must preserve duplicate failures")
	}
	if err := db.Table("sys_user_post").Where("`user_id` = ?", 4).Delete(&struct{}{}).Error; err != nil {
		t.Fatal(err)
	}
	if recorder.queries[1] != "DELETE FROM `sys_user_post` WHERE `user_id` = ?" || recorder.params[1][0].Value != int64(4) {
		t.Fatalf("unmapped relation delete lost its owner condition: %s %v", recorder.queries[1], recorder.params[1])
	}
}
