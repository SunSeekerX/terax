package base

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"terax_server/config"
)

type recordingFailureSink struct {
	records []ApiFailureRecord
}

func (s *recordingFailureSink) RecordApiFailure(record ApiFailureRecord) {
	s.records = append(s.records, record)
}

func TestApiStatsRecordsFailureDiagnostics(t *testing.T) {
	gin.SetMode(gin.TestMode)
	prevPrefix := config.C.App.APIPrefix
	config.C.App.APIPrefix = "/api"
	t.Cleanup(func() {
		config.C.App.APIPrefix = prevPrefix
		SetApiFailureRecorder(nil)
	})

	sink := &recordingFailureSink{}
	SetApiFailureRecorder(sink)

	router := gin.New()
	router.Use(ApiStats())
	router.GET("/api/terax/items", func(c *gin.Context) {
		switch c.Query("status") {
		case "200":
			c.JSON(http.StatusOK, gin.H{"code": 200, "data": []string{}})
		case "400":
			c.JSON(http.StatusBadRequest, gin.H{"code": 400, "msg": "bad param"})
		case "500":
			c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "msg": "internal error"})
		}
	})

	for _, u := range []string{
		"/api/terax/items?status=200",
		"/api/terax/items?status=400",
		"/api/terax/items?status=500",
	} {
		req := httptest.NewRequest(http.MethodGet, u, nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
	}

	if len(sink.records) != 2 {
		t.Fatalf("expected 2 observed failures (400 + 500), got %d: %+v", len(sink.records), sink.records)
	}
	if sink.records[0].StatusCode != http.StatusBadRequest || sink.records[0].Message != "bad param" {
		t.Fatalf("unexpected first failure record: %+v", sink.records[0])
	}
	if sink.records[1].StatusCode != http.StatusInternalServerError || sink.records[1].Message != "internal error" {
		t.Fatalf("unexpected second failure record: %+v", sink.records[1])
	}
}
