package base

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin/binding"
	"terax_server/pkg/types"
)

type apiAccessMutationRecorder struct {
	queries []string
	args    [][]driver.NamedValue
	failure error
}

func (recorder *apiAccessMutationRecorder) Connect(context.Context) (driver.Conn, error) {
	return &apiAccessMutationConnection{recorder: recorder}, nil
}
func (recorder *apiAccessMutationRecorder) Driver() driver.Driver {
	return &apiAccessMutationDriver{recorder: recorder}
}

type apiAccessMutationDriver struct{ recorder *apiAccessMutationRecorder }

func (driver *apiAccessMutationDriver) Open(string) (driver.Conn, error) {
	return &apiAccessMutationConnection{recorder: driver.recorder}, nil
}

type apiAccessMutationConnection struct{ recorder *apiAccessMutationRecorder }

func (*apiAccessMutationConnection) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("fixture does not prepare statements")
}
func (*apiAccessMutationConnection) Close() error { return nil }
func (*apiAccessMutationConnection) Begin() (driver.Tx, error) {
	return nil, errors.New("fixture does not start transactions")
}
func (connection *apiAccessMutationConnection) ExecContext(_ context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	connection.recorder.queries = append(connection.recorder.queries, query)
	connection.recorder.args = append(connection.recorder.args, append([]driver.NamedValue(nil), args...))
	return driver.RowsAffected(1), connection.recorder.failure
}

func TestAPIAccessDeleteValidatesSelectedRecords(t *testing.T) {
	for _, test := range []struct {
		name, payload string
		valid         bool
	}{
		{"valid", `{"records":[{"timestamp":1791829328000,"eventId":"a1b2c3d4-1234-5678-90ab-1234567890ab"}]}`, true},
		{"integer_value_float", `{"records":[{"timestamp":1791829328000.0,"eventId":"a1b2c3d4-1234-5678-90ab-1234567890ab"}]}`, true},
		{"empty", `{"records":[]}`, false},
		{"null_record", `{"records":[null]}`, false},
		{"wrong_type", `{"records":[{"timestamp":"1791829328000","eventId":"a1b2c3d4-1234-5678-90ab-1234567890ab"}]}`, false},
		{"overflow", `{"records":[{"timestamp":10413792000000,"eventId":"a1b2c3d4-1234-5678-90ab-1234567890ab"}]}`, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			var input apiAccessDeleteInput
			err := binding.JSON.BindBody([]byte(test.payload), &input)
			if (err == nil) != test.valid {
				t.Fatalf("valid=%t err=%v", test.valid, err)
			}
		})
	}
}

func TestAPIAccessMutationTargetsSelectedTimesAndPropagatesFailure(t *testing.T) {
	recorder := &apiAccessMutationRecorder{}
	db := sql.OpenDB(recorder)
	t.Cleanup(func() { db.Close() })
	connection := &chConn{db: db}
	connection.enabled.Store(true)
	service := &APIAccessService{CH: connection}
	first, second := int64(1791829328000), int64(1791829329000)
	records := []apiAccessSelectedEvent{
		{Timestamp: types.IntID(second), EventID: "A1B2C3D4-1234-5678-90AB-1234567890AB"},
		{Timestamp: types.IntID(first), EventID: "e1b2c3d4-1234-5678-90ab-1234567890ab"},
	}
	if err := service.Delete(context.Background(), records); err != nil {
		t.Fatal(err)
	}
	query, args := recorder.queries[0], recorder.args[0]
	if !strings.HasPrefix(query, "DELETE FROM biz_api_access_log WHERE event_time >= ? AND event_time <= ? AND (event_time,event_id) IN") || !strings.Contains(query, "lightweight_deletes_sync = 1") {
		t.Fatalf("delete lost bounded synchronous selection: %s", query)
	}
	if len(args) != 6 || !args[0].Value.(time.Time).Equal(time.UnixMilli(first)) || !args[1].Value.(time.Time).Equal(time.UnixMilli(second)) || args[3].Value != strings.ToLower(records[0].EventID) {
		t.Fatalf("selected identities or time bounds changed: %+v", args)
	}
	if err := service.Clear(context.Background()); err != nil || recorder.queries[1] != "TRUNCATE TABLE biz_api_access_log SETTINGS max_table_size_to_drop = 0" {
		t.Fatalf("clear targeted another table: %v %v", err, recorder.queries)
	}
	recorder.failure = errors.New("fixture mutation failure")
	if err := service.Clear(context.Background()); !errors.Is(err, recorder.failure) || len(recorder.queries) != 3 {
		t.Fatalf("unknown mutation result was swallowed or retried: %v %v", err, recorder.queries)
	}
}
