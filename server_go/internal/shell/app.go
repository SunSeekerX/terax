package shell

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"

	"terax_server/config"
	"terax_server/internal/base"
	"terax_server/internal/core/dbmigrate"
	"terax_server/internal/core/host"
	_ "terax_server/internal/drivers/categories/all"
	_ "terax_server/internal/drivers/ingestors/all"
	ingcontract "terax_server/internal/drivers/ingestors/contract"
	"terax_server/internal/modules/ai_lab"
	"terax_server/internal/modules/catalog"
	"terax_server/internal/modules/compare"
	"terax_server/internal/modules/gaming"
	"terax_server/internal/modules/offline_sync"
	"terax_server/internal/modules/pc_builder"
	"terax_server/internal/modules/sec_risk"
	"terax_server/internal/modules/verify_kit"
	"terax_server/internal/modules/video_lab"
	"terax_server/pkg/apperr"
	"terax_server/pkg/jwt"
	"terax_server/pkg/lockwatch"
	"terax_server/pkg/logger"
	rds "terax_server/pkg/redis"
	"terax_server/pkg/response"
	"terax_server/pkg/server_timing"
	"terax_server/pkg/types"
	"terax_server/pkg/utils"
)

var appLog = logger.Named("App")

// App 是 L4 极薄装配外壳：仅负责启动基础资源、挂载公共中间件并按行注册所有垂直积木模块。
type App struct {
	Engine *gin.Engine
	DB     *gorm.DB
	Host   *host.Host
	SecSvc *sec_risk.Service
}

// ApplyEmbeddedSeeds 按 schema_migrations 账本幂等导入内嵌全品类硬件 zstd 种子包（migrations/seeds/*.json.zst）。
func ApplyEmbeddedSeeds(ctx context.Context, db *gorm.DB, sqlDB *sql.DB) error {
	catSvc := catalog.NewService(db, nil)
	return dbmigrate.ApplyEmbeddedSeeds(ctx, sqlDB, func(c context.Context, name string, rawJSON []byte) error {
		var bundle ingcontract.CanonicalSeedBundle
		if err := json.Unmarshal(rawJSON, &bundle); err != nil {
			return fmt.Errorf("parse %s: %w", name, err)
		}
		counts, err := catSvc.ImportSeedBundle(c, &bundle)
		if err != nil {
			return err
		}
		appLog.Infof("内嵌种子包 %s 导入完成: chips=%d products=%d variants=%d benchmarks=%d",
			name, counts["chips"], counts["products"], counts["variants"], counts["benchmarks"])
		return nil
	})
}

// DefaultModules 返回全部 TeraX 垂直业务积木（唯一装配点：删 1 行即干净摘除该业务域）。
func DefaultModules() []host.Module {
	return []host.Module{
		catalog.New(),
		compare.New(),
		ai_lab.New(),
		gaming.New(),
		video_lab.New(),
		pc_builder.New(),
		verify_kit.New(),
		offline_sync.New(),
	}
}

func New(envOverride ...string) *App {
	config.Load(envOverride...)
	cfg := config.C

	logger.InitBizTimezone(cfg.App.BizTimezone)
	utils.InitBizTimezone(cfg.App.BizTimezone)
	logger.Init(cfg.Log.Level, cfg.App.Env)
	if cfg.App.Env == "development" {
		killPort(cfg.App.Port)
	}
	jwt.Init(cfg.App.JwtSecret)

	lockwatch.Start(lockwatch.Config{
		ProbeIntervalSec:   cfg.LockWatch.ProbeIntervalSec,
		StallWarnSec:       cfg.LockWatch.StallWarnSec,
		DumpAfterSec:       cfg.LockWatch.DumpAfterSec,
		DumpMinIntervalSec: cfg.LockWatch.DumpMinIntervalSec,
		ExitAfterSec:       cfg.LockWatch.ExitAfterSec,
		DumpDir:            cfg.LockWatch.DumpDir,
		SlowWaitWarnMs:     cfg.LockWatch.SlowWaitWarnMs,
		LongHoldWarnMs:     cfg.LockWatch.LongHoldWarnMs,
	})

	db, err := OpenDB(cfg.DB)
	if err != nil {
		panic(fmt.Sprintf("failed to connect database: %v", err))
	}
	if err := types.RegisterMapTimeNormalizer(db); err != nil {
		panic(fmt.Sprintf("failed to register map time normalizer: %v", err))
	}
	if cfg.App.EnableServerTiming {
		if err := server_timing.RegisterGORM(db); err != nil {
			panic(fmt.Sprintf("failed to register server-timing gorm callback: %v", err))
		}
	}
	appLog.Info("数据库连接成功")
	checkDbPoolBudget(db, cfg.DB)

	rds.Init(cfg.Redis)
	appLog.Infof("连接 Redis %s:%d/%d", cfg.Redis.Host, cfg.Redis.Port, cfg.Redis.DB)
	appLog.Infof("Redis 连接池就绪(%d 连接)", rds.Client.Options().PoolSize)
	appLog.Infof("运行模型: 单实例 worker, workerId=%d_go", os.Getpid())

	sqlDB, _ := db.DB()
	migCtx, migCancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer migCancel()
	migSQLDB, migErr := OpenMigrationSQLDB(cfg.DB)
	if migErr != nil {
		panic(fmt.Sprintf("open migration db failed: %v", migErr))
	}
	if err := dbmigrate.ApplyMySQL(migCtx, migSQLDB); err != nil {
		_ = migSQLDB.Close()
		panic(fmt.Sprintf("dbmigrate failed (refusing to listen): %v", err))
	}
	_ = migSQLDB.Close()
	if err := base.EnsureBootstrapAdmin(db, cfg.App.Env); err != nil {
		panic(fmt.Sprintf("bootstrap admin security check failed (refusing to listen): %v", err))
	}
	if err := ApplyEmbeddedSeeds(migCtx, db, sqlDB); err != nil {
		panic(fmt.Sprintf("embedded seed import failed (refusing to listen): %v", err))
	}
	if cfg.ClickHouse.DSN != "" {
		if err := dbmigrate.ApplyClickHouse(migCtx, sqlDB, cfg.ClickHouse.DSN); err != nil {
			appLog.Warnf("ClickHouse 迁移跳过/告警: %v", err)
		}
	}
	appLog.Info("数据库迁移追齐完成(与生产启动同路径)")

	if cfg.App.IsProduction() || !cfg.Log.GinDebugRoutes {
		gin.SetMode(gin.ReleaseMode)
	} else {
		gin.SetMode(gin.DebugMode)
	}
	engine := gin.New()
	response.InitBindFieldNames()
	engine.RedirectTrailingSlash = false
	engine.RedirectFixedPath = false
	engine.SetTrustedProxies(base.TrustedProxyCIDRs())
	engine.RemoteIPHeaders = []string{"X-Forwarded-For", "X-Real-Ip"}
	engine.MaxMultipartMemory = 50 << 20
	engine.Use(gin.CustomRecovery(func(c *gin.Context, recovered any) {
		c.Set(apperr.ObservabilityFailureKey, apperr.FailureDiagnostic{
			Message: fmt.Sprintf("panic: %v", recovered), Stack: string(debug.Stack()), BusinessCode: http.StatusInternalServerError,
		})
		c.AbortWithStatus(http.StatusInternalServerError)
	}))
	engine.Use(base.APIAccess())
	secSvc := sec_risk.NewService(db, rds.Client, "", base.GlobalClickHouseDB)
	sec_risk.SetGlobalService(secSvc)
	engine.Use(secSvc.PostResponseMiddleware())
	engine.Use(base.CORS())
	engine.Use(base.SecurityHeaders())
	engine.Use(base.ServerTiming(cfg.App.EnableServerTiming))
	engine.Use(base.ApiStats())
	engine.Use(base.Throttle(300, 60))
	engine.Use(base.LogInterceptor())
	engine.Use(base.DemoEnvGuard())

	uploadPath := cfg.App.UploadPath
	if uploadPath == "" {
		uploadPath = "../server_data/shared/uploads"
	}
	registerSandboxedUploadRoute(engine, uploadPath)

	engine.GET("/", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"code": http.StatusOK,
			"msg":  "TeraX Online",
			"data": gin.H{
				"service":    "terax",
				"buildTag":   config.BuildTag,
				"serverTime": time.Now().UTC().Format(time.RFC3339),
			},
		})
	})

	api := engine.Group(cfg.App.APIPrefix)
	api.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"code": 200, "msg": "ok"})
	})

	auth, baseShutdown, monitorSvc := base.RegisterRoutes(api, db)
	if monitorSvc != nil {
		secSvc.WorkerID = monitorSvc.GetWorkerID()
	}
	base.SetAdminLoginSecurityHook(
		func(ctx context.Context, ip string, failCount int, turnstileToken string) error {
			if !secSvc.ShouldRequireTurnstileForAdminLogin(ctx, ip, failCount) {
				return nil
			}
			return secSvc.VerifyGlobalTurnstile(ctx, turnstileToken, ip, "admin_login")
		},
		func(ctx context.Context, ip, username, reason string) {
			secSvc.RecordAuthOrEnumFailure(ctx, "auth_brute_enum", "admin_login", ip, "/api/login", "user="+username+" "+reason)
		},
		func(ctx context.Context, ip string, failCount int) (bool, string) {
			if !secSvc.ShouldRequireTurnstileForAdminLogin(ctx, ip, failCount) {
				return false, ""
			}
			return true, secSvc.GetTurnstileConfig().SiteKey
		},
	)
	sec_risk.RegisterRoutes(api, auth, secSvc)
	secSvc.Start(!cfg.App.DisableCron)
	h := host.New(db, rds.Client, cfg.ClickHouse.DSN, api, auth)
	h.AddShutdownHook(func(_ context.Context) error {
		secSvc.Stop()
		return nil
	})
	if baseShutdown != nil {
		h.AddShutdownHook(func(_ context.Context) error {
			baseShutdown()
			return nil
		})
	}
	if err := h.RegisterModules(DefaultModules()...); err != nil {
		panic(fmt.Sprintf("terax: register modules failed: %v", err))
	}

	api.GET("/terax/health", func(c *gin.Context) {
		raw := h.HealthCheck(c.Request.Context())
		safe := make([]gin.H, 0, len(raw))
		for _, st := range raw {
			safe = append(safe, gin.H{"moduleId": st.ModuleID, "healthy": st.Healthy})
		}
		c.JSON(http.StatusOK, gin.H{"code": 200, "data": safe})
	})

	return &App{Engine: engine, DB: db, Host: h, SecSvc: secSvc}
}

// registerSandboxedUploadRoute 安全托管上传文件：强制沙箱 CSP、nosniff，对非安全栅格图片强制作为附件下载，严禁同源渲染 HTML/SVG。
func registerSandboxedUploadRoute(engine *gin.Engine, uploadPath string) {
	absRoot, err := filepath.Abs(uploadPath)
	if err != nil {
		absRoot = filepath.Clean(uploadPath)
	}
	fs := http.StripPrefix("/upload/", http.FileServer(http.Dir(absRoot)))
	serve := func(c *gin.Context) {
		rel := strings.TrimPrefix(c.Param("filepath"), "/")
		if rel == "" || strings.Contains(rel, "..") || strings.ContainsRune(rel, '\x00') {
			c.AbortWithStatus(http.StatusNotFound)
			return
		}
		cleaned := filepath.Clean(filepath.FromSlash(rel))
		full := filepath.Join(absRoot, cleaned)
		if relCheck, err := filepath.Rel(absRoot, full); err != nil || strings.HasPrefix(relCheck, "..") {
			c.AbortWithStatus(http.StatusNotFound)
			return
		}
		ext := strings.ToLower(filepath.Ext(cleaned))
		switch ext {
		case ".html", ".htm", ".svg", ".svgz", ".js", ".mjs", ".xml", ".xhtml":
			c.AbortWithStatus(http.StatusForbidden)
			return
		}
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("Content-Security-Policy", "default-src 'none'; sandbox")
		c.Header("Cross-Origin-Resource-Policy", "same-origin")
		switch ext {
		case ".png", ".jpg", ".jpeg", ".webp", ".gif":
			c.Header("Cache-Control", "public, max-age=86400")
		default:
			c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filepath.Base(cleaned)))
		}
		fs.ServeHTTP(c.Writer, c.Request)
	}
	engine.GET("/upload/*filepath", serve)
	engine.HEAD("/upload/*filepath", serve)
}

// OpenMigrationSQLDB 打开专供 SQL 迁移的短连接（开启 multiStatements，用毕立即 Close），运行态主连接池恒禁用 multiStatements。
func OpenMigrationSQLDB(cfg config.DBConfig) (*sql.DB, error) {
	db, err := sql.Open("mysql", cfg.MigrationDSN())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(2)
	db.SetMaxIdleConns(1)
	return db, nil
}

func OpenDB(cfg config.DBConfig) (*gorm.DB, error) {
	gormCfg := &gorm.Config{
		Logger: logger.NewSlowQueryLogger(5*time.Second, cfg.LogMode),
	}
	db, err := gorm.Open(mysql.Open(cfg.DSN()), gormCfg)
	if err != nil {
		return nil, err
	}
	sqlDB, err := db.DB()
	if err != nil {
		return nil, err
	}
	sqlDB.SetMaxIdleConns(cfg.MaxIdleConns)
	sqlDB.SetMaxOpenConns(cfg.MaxOpenConns)
	sqlDB.SetConnMaxLifetime(30 * time.Minute)
	sqlDB.SetConnMaxIdleTime(10 * time.Minute)
	return db, nil
}

// pathGuard 在进入风控与路由前拦截原始路径穿越或控制字符，并联动 sec_risk 计分。
func pathGuard(onTraversal func(*http.Request), next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw := r.URL.Path
		rawEscaped := r.URL.RawPath
		check := strings.ToLower(raw + " " + rawEscaped)
		if strings.Contains(check, "..") || strings.Contains(check, "%2e%2e") || strings.Contains(check, "%00") || strings.ContainsRune(raw, '\x00') || strings.ContainsRune(raw, '\\') {
			if onTraversal != nil {
				onTraversal(r)
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"code":400,"msg":"非法请求路径"}`))
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (a *App) Run() {
	cfg := config.C
	addr := cfg.App.ListenAddr()
	var rootHandler http.Handler = a.Engine
	if a.SecSvc != nil {
		rootHandler = pathGuard(a.SecSvc.RecordPathTraversal, a.SecSvc.IngressMiddleware(a.Engine))
	} else {
		rootHandler = pathGuard(nil, a.Engine)
	}
	srv := &http.Server{
		Addr:              addr,
		Handler:           rootHandler,
		ConnContext:       base.RequestConnectionContext,
		ReadHeaderTimeout: 10 * time.Second,
		WriteTimeout:      120 * time.Second,
		IdleTimeout:       180 * time.Second,
	}

	listener, err := net.Listen("tcp", addr)
	if err != nil {
		panic(fmt.Sprintf("端口绑定失败: %v", err))
	}

	localIP := base.LocalIP()
	appPrefix := cfg.App.APIPrefix
	fmt.Printf("\n     \x1b[36m[Worker 0 / PID %d] App running at:\x1b[0m\n"+
		"     - APP_ENV:  \x1b[32m%s\x1b[0m\n"+
		"     - 日志模式: \x1b[36m%s\x1b[0m\n"+
		"     - Locale:   \x1b[32m%s\x1b[0m\n"+
		"     - 业务时区: \x1b[33m%s\x1b[0m\n"+
		"     - Local:    \x1b[32mhttp://localhost:%d%s/\x1b[0m\n"+
		"     - Network:  \x1b[32mhttp://%s:%d%s/\x1b[0m\n\n",
		os.Getpid(), cfg.App.Env, logger.LogModeSummary(), time.Now().String(),
		utils.FormatBizTime(time.Now()),
		cfg.App.Port, appPrefix, localIP, cfg.App.Port, appPrefix)

	go func() {
		if err := srv.Serve(listener); err != nil && err != http.ErrServerClosed {
			panic(err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	sig := <-quit
	appLog.Infof("收到 %v,开始优雅关闭...", sig)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		appLog.Errorf("server shutdown error: %v", err)
	}
	if a.Host != nil {
		_ = a.Host.Shutdown(ctx)
	}
	if sqlDB, err := a.DB.DB(); err == nil {
		_ = sqlDB.Close()
	}
	if rds.Client != nil {
		_ = rds.Client.Close()
	}
	appLog.Info("服务已退出")
}

func checkDbPoolBudget(db *gorm.DB, dbCfg config.DBConfig) {
	var row struct {
		Variable string `gorm:"column:Variable_name"`
		Value    string `gorm:"column:Value"`
	}
	if err := db.Raw("SHOW VARIABLES LIKE 'max_connections'").Scan(&row).Error; err != nil {
		appLog.Warnf("[DB连接池] 自检失败: %v", err)
		return
	}
	maxConnections, err := strconv.Atoi(row.Value)
	if err != nil {
		appLog.Warnf("[DB连接池] 自检失败: 无法解析 max_connections=%q: %v", row.Value, err)
		return
	}
	totalBudget := dbCfg.MaxOpenConns + dbCfg.PeerReservedConns
	if totalBudget > maxConnections {
		appLog.Warnf("[DB连接池] 本实例满载 %d + 预留 %d = %d 超过 MySQL max_connections=%d，请调高 max_connections 或下调 max_open_conns",
			dbCfg.MaxOpenConns, dbCfg.PeerReservedConns, totalBudget, maxConnections)
	} else {
		appLog.Infof("[DB连接池] 连接预算 %d(本实例 %d + 预留 %d) / max_connections=%d",
			totalBudget, dbCfg.MaxOpenConns, dbCfg.PeerReservedConns, maxConnections)
	}
}

func killPort(port int) {
	if runtime.GOOS == "windows" {
		killPortWindows(port)
	} else {
		killPortUnix(port)
	}
}

func killPortWindows(port int) {
	out, err := exec.Command("cmd", "/C", fmt.Sprintf("netstat -ano | findstr :%d | findstr LISTENING", port)).Output()
	if err != nil || len(out) == 0 {
		appLog.Infof("[PortCleanup] port %d is free", port)
		return
	}
	selfPID := strconv.Itoa(os.Getpid())
	pids := make(map[string]bool)
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		parts := strings.Fields(strings.TrimSpace(line))
		if len(parts) == 0 {
			continue
		}
		pid := parts[len(parts)-1]
		if pid != "" && pid != "0" && pid != selfPID {
			pids[pid] = true
		}
	}
	if len(pids) == 0 {
		appLog.Infof("[PortCleanup] port %d is free", port)
		return
	}
	for pid := range pids {
		appLog.Infof("[PortCleanup] killing PID %s on port %d", pid, port)
		if killOut, killErr := exec.Command("taskkill", "/PID", pid, "/F").CombinedOutput(); killErr != nil {
			appLog.Warnf("[PortCleanup] failed to kill PID %s: %s %v", pid, string(killOut), killErr)
		} else {
			appLog.Infof("[PortCleanup] killed PID %s", pid)
		}
	}
	time.Sleep(500 * time.Millisecond)
}

func killPortUnix(port int) {
	out, err := exec.Command("lsof", "-ti", fmt.Sprintf(":%d", port)).Output()
	if err != nil || len(out) == 0 {
		appLog.Infof("[PortCleanup] port %d is free", port)
		return
	}
	selfPID := strconv.Itoa(os.Getpid())
	for _, pid := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		pid = strings.TrimSpace(pid)
		if pid == "" || pid == selfPID {
			continue
		}
		appLog.Infof("[PortCleanup] killing PID %s on port %d", pid, port)
		if killOut, killErr := exec.Command("kill", "-9", pid).CombinedOutput(); killErr != nil {
			appLog.Warnf("[PortCleanup] failed to kill PID %s: %s %v", pid, string(killOut), killErr)
		} else {
			appLog.Infof("[PortCleanup] killed PID %s", pid)
		}
	}
	time.Sleep(500 * time.Millisecond)
}
