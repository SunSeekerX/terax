package pc_builder

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"terax_server/internal/core/contract"
	"terax_server/internal/drivers/calculators/compat_power"
)

func TestSavedBuildRejectsInvalidPartsAndPreservesResolvedResults(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cases := []struct {
		name        string
		parts       string
		queryErr    error
		notFound    bool
		catalogErr  error
		wantCode    int
		wantStatus  string
		wantRules   []string
		wantMissing []string
		wantPrice   float64
		wantWatts   int
		wantBatch   int
	}{
		{name: "malformed_json", parts: `[{]`, wantCode: http.StatusInternalServerError},
		{name: "invalid_root_shape", parts: `{}`, wantCode: http.StatusInternalServerError},
		{name: "empty_array", parts: `[]`, wantCode: http.StatusOK, wantStatus: "error", wantRules: []string{"empty_parts"}},
		{name: "null_array", parts: `null`, wantCode: http.StatusOK, wantStatus: "error", wantRules: []string{"empty_parts"}},
		{name: "empty_object", parts: `[{}]`, wantCode: http.StatusOK, wantStatus: "error", wantRules: []string{"invalid_part"}},
		{name: "null_entry", parts: `[null]`, wantCode: http.StatusOK, wantStatus: "error", wantRules: []string{"invalid_part"}},
		{name: "null_slug", parts: `[{"slug":null}]`, wantCode: http.StatusOK, wantStatus: "error", wantRules: []string{"invalid_part"}},
		{name: "blank_slug", parts: `[{"slug":" \t "}]`, wantCode: http.StatusOK, wantStatus: "error", wantRules: []string{"invalid_part"}},
		{
			name: "resolved_and_invalid", parts: `[{"slug":"显卡","count":2},null]`,
			wantCode: http.StatusOK, wantStatus: "error", wantRules: []string{"invalid_part"}, wantPrice: 2000, wantWatts: 500, wantBatch: 1,
		},
		{
			name: "resolved_and_archived", parts: `[{"slug":"显卡","count":2},{"slug":"archived_gpu","count":1}]`,
			wantCode: http.StatusOK, wantStatus: "error", wantRules: []string{"missing_part"}, wantMissing: []string{"archived_gpu"},
			wantPrice: 2000, wantWatts: 500, wantBatch: 1,
		},
		{
			name: "resolved_invalid_and_missing", parts: `[{"slug":"显卡","count":2},{},{"slug":"missing_gpu"}]`,
			wantCode: http.StatusOK, wantStatus: "error", wantRules: []string{"invalid_part", "missing_part"}, wantMissing: []string{"missing_gpu"},
			wantPrice: 2000, wantWatts: 500, wantBatch: 1,
		},
		{
			name: "normal_unicode_and_default_count", parts: `[{"slug":" 显卡 ","count":0}]`,
			wantCode: http.StatusOK, wantStatus: "ok", wantRules: []string{"all_clear"}, wantPrice: 1000, wantWatts: 250, wantBatch: 1,
		},
		{
			name: "normal_count_cap", parts: `[{"slug":"显卡","count":99}]`,
			wantCode: http.StatusOK, wantStatus: "ok", wantRules: []string{"all_clear"}, wantPrice: 16000, wantWatts: 4000, wantBatch: 1,
		},
		{name: "catalog_error", parts: `[{"slug":"显卡"}]`, catalogErr: errors.New("catalog unavailable"), wantCode: http.StatusInternalServerError, wantBatch: 1},
		{name: "record_not_found", notFound: true, wantCode: http.StatusNotFound},
		{name: "main_query_error", queryErr: errors.New("database connection lost"), wantCode: http.StatusInternalServerError},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sqlDB, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer sqlDB.Close()
			db, err := gorm.Open(mysql.New(mysql.Config{Conn: sqlDB, SkipInitializeWithVersion: true}), &gorm.Config{
				Logger: gormlogger.Default.LogMode(gormlogger.Silent),
			})
			if err != nil {
				t.Fatal(err)
			}
			stub := &stubBuilderCatalog{
				items: map[string]contract.EffectiveHardwareItem{
					"显卡": {Slug: "显卡", Category: "desktop_gpu", DisplayName: "测试显卡", RefStreetCNY: 1000, TDPWatts: 250},
				},
				batchErr: tc.catalogErr,
			}
			m := &Module{db: db, catalog: stub}
			r := gin.New()
			r.GET("/builds/:code", m.handleGetBuild)
			query := mock.ExpectQuery("SELECT \\* FROM `terax_pc_build` WHERE `share_code` = \\?").WithArgs("TXsaved", 1)
			if tc.queryErr != nil {
				query.WillReturnError(tc.queryErr)
			} else {
				rows := sqlmock.NewRows([]string{"id", "share_code", "parts_json"})
				if !tc.notFound {
					rows.AddRow(1, "TXsaved", tc.parts)
				}
				query.WillReturnRows(rows)
			}
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/builds/TXsaved", nil))
			var result struct {
				Code int `json:"code"`
				Data *struct {
					Check        compat_power.Result `json:"check"`
					MissingParts []string            `json:"missingParts"`
				} `json:"data"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if result.Code != tc.wantCode {
				t.Fatalf("want business code %d, got %d: %s", tc.wantCode, result.Code, w.Body.String())
			}
			if result.Code == http.StatusOK {
				if result.Data == nil {
					t.Fatal("missing saved build result")
				}
				check := result.Data.Check
				if check.Status != tc.wantStatus || check.TotalPriceCNY != tc.wantPrice || check.ContinuousWatts != tc.wantWatts {
					t.Fatalf("unexpected check result: %+v", check)
				}
				rules := make([]string, 0, len(check.Issues))
				for _, issue := range check.Issues {
					rules = append(rules, issue.Rule)
					if issue.Rule == "invalid_part" && !strings.Contains(issue.Message, "第 ") {
						t.Fatalf("invalid part issue omitted its position: %+v", issue)
					}
				}
				if !reflect.DeepEqual(rules, tc.wantRules) {
					t.Fatalf("want issues %v, got %v", tc.wantRules, rules)
				}
				if strings.Join(result.Data.MissingParts, ",") != strings.Join(tc.wantMissing, ",") {
					t.Fatalf("unexpected missing parts: %v", result.Data.MissingParts)
				}
			} else if result.Data != nil {
				t.Fatal("failed lookup returned a successful compatibility result")
			}
			if stub.batchCalls != tc.wantBatch {
				t.Fatalf("want %d catalog batches, got %d", tc.wantBatch, stub.batchCalls)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
