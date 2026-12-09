package base

import (
	"context"
	"net"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"terax_server/pkg/logger"
	rds "terax_server/pkg/redis"

	"github.com/gin-gonic/gin"
	driver "github.com/go-sql-driver/mysql"
	"github.com/redis/go-redis/v9"
	gormmysql "gorm.io/driver/mysql"
	"gorm.io/gorm"
)

// Started only by the Windows integration runner against its task-owned databases.
// Fixture identity replaces login/JWT; the actual permission middleware is exercised.
func TestFrontendObservabilityHTTPFixture(t *testing.T) {
	dsn := os.Getenv("FRONTEND_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("task-owned frontend integration environment required")
	}
	cfg, err := driver.ParseDSN(dsn)
	if err != nil {
		t.Fatal(err)
	}
	host, _, err := net.SplitHostPort(cfg.Addr)
	if err != nil || host != "127.0.0.1" || !strings.HasPrefix(cfg.DBName, "terax_frontend_test_") {
		t.Fatal("requires task-owned local database")
	}
	db, err := gorm.Open(gormmysql.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := db.DB()
	defer sqlDB.Close()
	rds.Client = redis.NewClient(&redis.Options{Addr: os.Getenv("FRONTEND_TEST_REDIS_ADDR")})
	defer rds.Client.Close()
	logger.Init("error", "development")
	ch := NewClickHouseMonitorService(os.Getenv("FRONTEND_TEST_CH_DSN"), "")
	if ch.relay.db != nil {
		defer ch.relay.db.Close()
	}
	s := NewFrontendObservabilityService(db, ch)
	frontendCORSService = s
	defer func() { frontendCORSService = nil }()
	h := &FrontendObservabilityHandler{Service: s}
	gin.SetMode(gin.ReleaseMode)
	router := gin.New()
	router.Use(gin.Recovery())
	router.Use(CORS())
	router.Use(func(c *gin.Context) {
		if c.Request.Method == "POST" && c.Request.URL.Path == "/monitor/frontend/events" {
			c.Next()
			return
		}
		switch c.GetHeader("Authorization") {
		case "Bearer fixture-edit":
			c.Set(CtxUserID, 42)
		case "Bearer fixture-read":
			c.Set(CtxUserID, 43)
		case "Bearer fixture-none":
			c.Set(CtxUserID, 44)
		default:
			c.AbortWithStatus(401)
			return
		}
		c.Next()
	})
	read := RequiresPermissions([]string{"monitor:frontend:list"}, "OR")
	edit := RequiresPermissions([]string{"monitor:frontend:edit"}, "OR")
	router.POST("/monitor/frontend/events", h.Ingest)
	router.GET("/monitor/frontend/events", read, h.Events)
	router.GET("/monitor/frontend/summary", read, h.Summary)
	router.GET("/monitor/frontend/config", read, h.GetConfig)
	router.PUT("/monitor/frontend/config", edit, h.SaveConfig)
	router.POST("/fixture/maintain", edit, func(c *gin.Context) {
		if err := s.Maintain(c.Request.Context()); err != nil {
			c.JSON(500, gin.H{"error": err.Error()})
			return
		}
		c.JSON(200, gin.H{"code": 200})
	})
	listener, err := net.Listen("tcp", "127.0.0.1:"+os.Getenv("FRONTEND_TEST_GO_PORT"))
	if err != nil {
		t.Fatal(err)
	}
	server := &http.Server{Handler: router, ReadHeaderTimeout: 5 * time.Second}
	done := make(chan struct{}, 1)
	router.POST("/fixture/stop", edit, func(c *gin.Context) { c.JSON(200, gin.H{"code": 200}); done <- struct{}{} })
	go server.Serve(listener)
	select {
	case <-done:
	case <-time.After(10 * time.Minute):
		t.Error("fixture total timeout")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = server.Shutdown(ctx)
}
