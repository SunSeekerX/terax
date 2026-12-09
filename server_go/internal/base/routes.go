package base

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"terax_server/config"
	rds "terax_server/pkg/redis"
)

// RegisterRoutes 注册系统管理基础路由,返回 auth 路由组和 shutdown hook
func RegisterRoutes(api *gin.RouterGroup, db *gorm.DB) (*gin.RouterGroup, func(), *MonitorService) {
	// 权限声明辅助函数
	perm := func(p string) gin.HandlerFunc {
		return RequiresPermissions([]string{p}, "OR")
	}
	permOr := func(ps ...string) gin.HandlerFunc {
		return RequiresPermissions(ps, "OR")
	}
	// 操作日志辅助函数(businessType 对齐 NestJS decorators.ts:53: "2"=新增 "3"=修改 "4"=删除 "5"=授权 "6"=导出 "7"=导入 "8"=强退 "9"=清空)
	opLog := func(title, businessType string) gin.HandlerFunc {
		return OperationLog(db, title, businessType)
	}
	// 防重复提交(5 秒间隔)
	noRepeat := RepeatSubmit(5)

	authSvc := NewAuthService(db)
	ReloadPermissionsFn = authSvc.ReloadPermissionCache
	menuSvc := NewMenuService(db)
	userSvc := NewUserService(db)
	deptSvc := NewDeptService(db)
	deptSvc.UserSvc = userSvc
	roleSvc := NewRoleService(db)
	roleSvc.SetUserService(userSvc)
	roleSvc.DeptSvc = deptSvc
	dictSvc := NewDictService(db)
	configSvc := NewConfigService(db)
	uiPrefSvc := NewUiPrefService(db)

	monitorSvc := NewMonitorService(db, rds.Client)
	redisMemGuard := NewRedisMemoryGuard(rds.Client)
	redisMemGuard.Start()
	diagSvc := NewMonDiagService(db, monitorSvc)
	databaseSvc := NewDatabaseService(db)
	onlineSvc := NewOnlineService(rds.Client)
	chMonSvc := NewClickHouseMonitorService(config.C.ClickHouse.DSN, "")
	apiAccessSvc := NewAPIAccessService(db, chMonSvc, monitorSvc.workerID)
	apiAccessH := &APIAccessHandler{Service: apiAccessSvc}
	frontendSvc := NewFrontendObservabilityService(db, chMonSvc)
	frontendH := &FrontendObservabilityHandler{Service: frontendSvc}
	frontendCORSService = frontendSvc
	if !config.C.App.DisableCron {
		frontendSvc.Start()
	}
	obsErrSvc := NewObservabilityErrorService(chMonSvc)
	obsErrH := &ObservabilityErrorHandler{Service: obsErrSvc}
	SetApiFailureRecorder(obsErrSvc)
	notificationH := &AdminNotificationHandler{DB: db}
	notificationShutdown := func() {}
	if !config.C.App.DisableCron {
		notificationShutdown = StartAdminNotificationCleanup(db)
	}

	authH := NewAuthHandler(authSvc, menuSvc)
	userH := NewUserHandler(userSvc)
	userH.ConfigSvc = configSvc
	userH.UiPrefSvc = uiPrefSvc
	roleH := NewRoleHandler(roleSvc)
	menuH := NewMenuHandler(menuSvc)
	monitorH := NewMonitorHandler(monitorSvc, databaseSvc, onlineSvc)
	goMemoryH := &GoMemoryHandler{Service: monitorSvc.GoMemory}
	monitorH.ChMonSvc = chMonSvc
	diagH := NewMonDiagHandler(diagSvc, monitorSvc)

	deptH := NewDeptHandler(deptSvc)
	dictH := NewDictHandler(dictSvc)
	configH := NewConfigHandler(configSvc)
	postH := NewPostHandler(db)
	noticeH := NewNoticeHandler(db)
	operLogH := NewOperLogHandler(db)
	loginLogH := NewLoginLogHandler(db)
	uploadH := NewUploadHandler()

	// ========== 公开路由 ==========
	api.POST("/login", Public(), authH.Login)
	api.POST("/monitor/frontend/events", Public(), Throttle(120, 60), frontendH.Ingest)
	api.POST("/monitor/observability/client-errors", Public(), Throttle(60, 60), obsErrH.IngestClientErrors)
	// 公开注册入口已下线:不再暴露 /register 直接创建 sys_user(防外网自助开后台账号,对齐 NestJS 注册走租户流程)
	api.GET("/captchaImage", Public(), PublicRateLimit("admin_captcha", 20, 60), authH.CaptchaImage)
	api.GET("/check-captcha-required", Public(), authH.CheckCaptchaRequired)

	// logout 公开路由(对齐 NestJS @Public():有 token 就删,没 token 也返回成功)
	api.POST("/logout", Public(), authH.Logout)

	// OIDC/SSO 管理后台登录(对齐 NestJS oidc.service.ts)
	oidcH := &OidcHandler{DB: db, AuthSvc: authSvc}
	api.GET("/oidc/status", Public(), oidcH.Status)
	api.GET("/oidc/start", Public(), oidcH.Start)
	api.GET("/oidc/callback", Public(), oidcH.Callback)

	// ========== 公开诊断通道(X-Diag-Key 认证 + 限流,对齐 NestJS MonDiagController)==========
	api.GET("/monitor/diag/index", Public(), Throttle(30, 60), diagH.DiagIndex)
	api.GET("/monitor/diag/report", Public(), Throttle(10, 60), diagH.DiagReport)
	api.GET("/monitor/diag/cpu-profile", Public(), Throttle(6, 60), diagH.DiagCpuProfile)
	api.GET("/monitor/diag/realtime", Public(), Throttle(30, 60), diagH.DiagRealtime)
	api.GET("/monitor/diag/workers", Public(), Throttle(30, 60), diagH.DiagWorkers)

	// ========== 需要认证的路由 ==========
	auth := api.Group("")
	auth.Use(JWTAuth())
	auth.Use(SecurityAuditWriteMiddleware(db))
	auth.POST("/ws-ticket", authH.WebSocketTicket)
	auth.GET("/monitor/security-audit/logs", perm("monitor:api_access:list"), apiAccessH.SecurityAuditList)
	auth.GET("/monitor/frontend/config", perm("monitor:frontend:list"), frontendH.GetConfig)
	auth.PUT("/monitor/frontend/config", perm("monitor:frontend:edit"), opLog("前端性能监控", "3"), frontendH.SaveConfig)
	auth.GET("/monitor/frontend/summary", PanelRateLimit(false), perm("monitor:frontend:list"), frontendH.Summary)
	auth.GET("/monitor/frontend/events", PanelRateLimit(false), perm("monitor:frontend:list"), frontendH.Events)
	auth.GET("/monitor/observability-errors", PanelRateLimit(true), perm("monitor:resource:list"), obsErrH.List)
	auth.POST("/monitor/observability-errors/batch-delete", RequiresRoles([]string{"admin"}, "OR"), opLog("错误观测日志", "4"), obsErrH.BatchDelete)
	auth.DELETE("/monitor/observability-errors", RequiresRoles([]string{"admin"}, "OR"), opLog("错误观测日志", "9"), obsErrH.Clear)
	{
		auth.GET("/getInfo", authH.GetInfo)
		auth.GET("/getRouters", authH.GetRouters)

		// ========== 用户管理 ==========
		sysUser := auth.Group("/system/user")
		{
			sysUser.GET("/list", perm("system:user:query"), DataScope("dept", "user2"), userH.List)
			sysUser.GET("", permOr("system:user:add", "system:user:edit"), userH.GetPostAndRole)
			sysUser.GET("/profile", userH.GetProfile)
			sysUser.PUT("/profile", noRepeat, opLog("个人信息", "3"), userH.UpdateProfile)
			sysUser.PUT("/profile/updatePwd", noRepeat, opLog("个人信息", "3"), userH.UpdatePwd)
			sysUser.POST("/profile/avatar", noRepeat, userH.UploadAvatar)
			sysUser.GET("/pref/pagination", userH.PaginationPref)
			sysUser.PUT("/pref/pagination", userH.UpdatePaginationPref)
			sysUser.POST("/export", perm("system:user:export"), noRepeat, opLog("用户管理", "6"), userH.Export)
			sysUser.POST("/importTemplate", perm("system:user:import"), noRepeat, userH.ImportTemplate)
			sysUser.POST("/importData", perm("system:user:import"), noRepeat, opLog("用户管理", "7"), userH.ImportData)
			sysUser.GET("/authRole/:userId", perm("system:user:edit"), userH.GetAuthRole)
			sysUser.PUT("/authRole", perm("system:user:edit"), noRepeat, opLog("用户管理", "5"), userH.UpdateAuthRole)
			sysUser.GET("/:userId", perm("system:user:query"), userH.GetUserInfoByID)
			sysUser.POST("", perm("system:user:add"), noRepeat, opLog("用户管理", "2"), userH.Create)
			sysUser.PUT("", perm("system:user:edit"), noRepeat, opLog("用户管理", "3"), userH.Update)
			sysUser.DELETE("/:userIds", perm("system:user:remove"), opLog("用户管理", "4"), userH.Delete)
			sysUser.PUT("/resetPwd", perm("system:user:resetPwd"), noRepeat, opLog("用户管理", "3"), userH.ResetPwd)
			sysUser.PUT("/changeStatus", perm("system:user:edit"), noRepeat, opLog("用户管理", "3"), userH.ChangeStatus)
		}

		// ========== 角色管理 ==========
		sysRole := auth.Group("/system/role")
		{
			sysRole.GET("/list", perm("system:role:query"), roleH.List)
			sysRole.GET("/deptTree/:roleId", perm("system:role:query"), deptH.DeptTreeByRole)
			sysRole.PUT("/dataScope", perm("system:role:edit"), noRepeat, opLog("角色管理", "5"), roleH.DataScope)
			sysRole.PUT("/changeStatus", perm("system:role:edit"), noRepeat, opLog("角色管理", "3"), roleH.ChangeStatus)
			sysRole.GET("/authUser/allocatedList", perm("system:role:query"), roleH.AllocatedList)
			sysRole.GET("/authUser/unallocatedList", perm("system:role:query"), roleH.UnallocatedList)
			sysRole.PUT("/authUser/cancel", perm("system:role:edit"), noRepeat, opLog("角色管理", "5"), roleH.CancelAuthUser)
			sysRole.PUT("/authUser/cancelAll", perm("system:role:edit"), noRepeat, opLog("角色管理", "5"), roleH.CancelAllAuthUser)
			sysRole.PUT("/authUser/selectAll", perm("system:role:edit"), noRepeat, opLog("角色管理", "5"), roleH.SelectAllAuthUser)
			sysRole.POST("/export", perm("system:role:export"), noRepeat, opLog("角色管理", "6"), roleH.Export)
			sysRole.GET("/:roleId", perm("system:role:query"), roleH.GetByID)
			sysRole.POST("", perm("system:role:add"), noRepeat, opLog("角色管理", "2"), roleH.Create)
			sysRole.PUT("", perm("system:role:edit"), noRepeat, opLog("角色管理", "3"), roleH.Update)
			sysRole.DELETE("/:roleIds", perm("system:role:remove"), opLog("角色管理", "4"), roleH.Delete)
		}

		// ========== 菜单管理 ==========
		sysMenu := auth.Group("/system/menu")
		{
			sysMenu.GET("/list", perm("system:menu:query"), menuH.List)
			sysMenu.GET("/list/exclude/:menuId", perm("system:menu:query"), menuH.ListExclude)
			sysMenu.GET("/treeselect", perm("system:menu:query"), menuH.Treeselect)
			sysMenu.GET("/roleMenuTreeselect/:roleId", perm("system:menu:query"), menuH.RoleMenuTreeselect)
			sysMenu.GET("/:menuId", perm("system:menu:query"), menuH.GetByID)
			sysMenu.POST("", perm("system:menu:add"), noRepeat, opLog("菜单管理", "2"), menuH.Create)
			sysMenu.PUT("", perm("system:menu:edit"), noRepeat, opLog("菜单管理", "3"), menuH.Update)
			sysMenu.DELETE("/:menuId", perm("system:menu:remove"), opLog("菜单管理", "4"), menuH.Delete)
		}

		// ========== 部门管理 ==========
		sysDept := auth.Group("/system/dept")
		{
			sysDept.GET("/list", perm("system:dept:query"), deptH.List)
			sysDept.GET("/treeselect", perm("system:dept:query"), DataScope("dept", "user"), deptH.Treeselect)
			sysDept.GET("/list/exclude/:deptId", perm("system:dept:query"), deptH.ListExclude)
			sysDept.GET("/roleDeptTreeselect/:roleId", perm("system:dept:query"), deptH.DeptTreeByRole)
			sysDept.GET("/:deptId", perm("system:dept:query"), deptH.GetByID)
			sysDept.POST("", perm("system:dept:add"), noRepeat, opLog("部门管理", "2"), deptH.Create)
			sysDept.PUT("", perm("system:dept:edit"), noRepeat, opLog("部门管理", "3"), deptH.Update)
			sysDept.DELETE("/:deptId", perm("system:dept:remove"), opLog("部门管理", "4"), deptH.Delete)
		}

		// ========== 字典管理 ==========
		sysDict := auth.Group("/system/dict")
		{
			sysDict.GET("/type/list", perm("system:dict:query"), dictH.ListTypes)
			sysDict.GET("/type/optionselect", perm("system:dict:query"), dictH.OptionSelectTypes)
			sysDict.DELETE("/type/refreshCache", perm("system:dict:remove"), dictH.RefreshDictCache)
			sysDict.GET("/type/:typeId", perm("system:dict:query"), dictH.GetTypeByID)
			sysDict.POST("/type/export", perm("system:dict:export"), noRepeat, opLog("字典类型", "6"), dictH.ExportTypes)
			sysDict.POST("/type", perm("system:dict:add"), noRepeat, opLog("字典类型", "2"), dictH.CreateType)
			sysDict.PUT("/type", perm("system:dict:edit"), noRepeat, opLog("字典类型", "3"), dictH.UpdateType)
			sysDict.DELETE("/type/:typeIds", perm("system:dict:remove"), opLog("字典类型", "4"), dictH.DeleteTypes)
			sysDict.GET("/data/list", perm("system:dict:query"), dictH.ListData)
			sysDict.GET("/data/type/:dictType", perm("system:dict:query"), dictH.ListDataByType)
			sysDict.GET("/data/:dictCode", perm("system:dict:query"), dictH.GetDataByCode)
			sysDict.POST("/data/export", perm("system:dict:export"), noRepeat, opLog("字典数据", "6"), dictH.ExportData)
			sysDict.POST("/data", perm("system:dict:add"), noRepeat, opLog("字典数据", "2"), dictH.CreateData)
			sysDict.PUT("/data", perm("system:dict:edit"), noRepeat, opLog("字典数据", "3"), dictH.UpdateData)
			sysDict.DELETE("/data/:dictDatas", perm("system:dict:remove"), opLog("字典数据", "4"), dictH.DeleteData)
		}

		// ========== 系统配置 ==========
		sysConfig := auth.Group("/system/config")
		{
			sysConfig.GET("/list", perm("system:config:query"), configH.List)
			sysConfig.GET("/configKey/:configKey", perm("system:config:query"), configH.GetByKey)
			sysConfig.DELETE("/refreshCache", perm("system:config:remove"), opLog("参数设置", "9"), configH.RefreshConfigCache)
			sysConfig.GET("/:configId", perm("system:config:query"), configH.GetByID)
			sysConfig.POST("/export", perm("system:config:export"), noRepeat, opLog("参数设置", "6"), configH.Export)
			sysConfig.POST("", perm("system:config:add"), noRepeat, opLog("参数设置", "2"), configH.Create)
			sysConfig.PUT("", perm("system:config:edit"), noRepeat, opLog("参数设置", "3"), configH.Update)
			sysConfig.DELETE("/:configIds", perm("system:config:remove"), opLog("参数设置", "4"), configH.DeleteConfigs)
		}

		// ========== 岗位管理 ==========
		sysPost := auth.Group("/system/post")
		{
			sysPost.GET("/list", perm("system:post:query"), postH.List)
			sysPost.GET("/:postId", perm("system:post:query"), postH.GetByID)
			sysPost.POST("/export", perm("system:post:export"), noRepeat, opLog("岗位管理", "6"), postH.Export)
			sysPost.POST("", perm("system:post:add"), noRepeat, opLog("岗位管理", "2"), postH.Create)
			sysPost.PUT("", perm("system:post:edit"), noRepeat, opLog("岗位管理", "3"), postH.Update)
			sysPost.DELETE("/:postIds", perm("system:post:remove"), opLog("岗位管理", "4"), postH.Delete)
		}

		// ========== 通知公告 ==========
		sysNotice := auth.Group("/system/notice")
		{
			sysNotice.GET("/list", perm("system:notice:query"), noticeH.List)
			sysNotice.GET("/:noticeId", perm("system:notice:query"), noticeH.GetByID)
			sysNotice.POST("", perm("system:notice:add"), noRepeat, opLog("通知公告", "2"), noticeH.Create)
			sysNotice.PUT("", perm("system:notice:edit"), noRepeat, opLog("通知公告", "3"), noticeH.Update)
			sysNotice.DELETE("/:noticeIds", perm("system:notice:remove"), opLog("通知公告", "4"), noticeH.Delete)
		}

		// ========== 文件上传(需认证+权限) ==========
		auth.POST("/common/upload", perm("common:upload:upload"), uploadH.Upload)
		auth.POST("/common/uploads", perm("common:upload:upload"), uploadH.Uploads)

		// ========== 监控 ==========
		auth.GET("/monitor/dashboard", PanelRateLimit(false), perm("monitor:dashboard:query"), monitorH.Dashboard)
		auth.GET("/monitor/dashboard/stream", PanelRateLimit(false), perm("monitor:dashboard:query"), monitorH.DashboardStream)
		auth.GET("/monitor/server", perm("monitor:server:query"), monitorH.Server)
		// 缓存键值查看与清理可能触及运行态数据，与数据库/Redis 浏览器一致锁死超管角色并审计敏感读取
		dbBrowseAdmin := RequiresRoles([]string{"admin"}, "OR")
		auth.GET("/monitor/cache", perm("monitor:cache:query"), monitorH.CacheOverview)
		auth.GET("/monitor/cache/getNames", perm("monitor:cache:query"), monitorH.CacheNames)
		auth.GET("/monitor/cache/getKeys/:cacheName", dbBrowseAdmin, monitorH.CacheKeys)
		auth.GET("/monitor/cache/getValue/:cacheName/*cacheKey", dbBrowseAdmin, SecurityAuditReadMiddleware(db, "sensitive_read", "cache_value_read", "monitor_cache", "high"), monitorH.CacheValue)
		auth.DELETE("/monitor/cache/clearCacheName/:cacheName", dbBrowseAdmin, opLog("缓存清理", "9"), monitorH.ClearCacheName)
		auth.DELETE("/monitor/cache/clearCacheKey/*cacheKey", dbBrowseAdmin, opLog("缓存清理", "9"), monitorH.ClearCacheKey)
		auth.DELETE("/monitor/cache/clearCacheAll", dbBrowseAdmin, opLog("缓存清理", "9"), monitorH.ClearCacheAll)
		// 数据库行浏览=全库读(含凭据表),锁超管;聚合资源指标仍走 monitor:resource:list
		auth.GET("/monitor/database/tables", dbBrowseAdmin, monitorH.ListTables)
		auth.GET("/monitor/database/columns/:tableName", dbBrowseAdmin, monitorH.GetColumns)
		auth.GET("/monitor/database/indexes/:tableName", dbBrowseAdmin, monitorH.GetIndexes)
		auth.GET("/monitor/database/data/:tableName", dbBrowseAdmin, SecurityAuditReadMiddleware(db, "sensitive_read", "db_table_read", "monitor_database", "high"), monitorH.GetTableData)
		auth.GET("/monitor/database/create-sql/:tableName", dbBrowseAdmin, monitorH.GetCreateSQL)
		auth.GET("/monitor/resource/table-sizes", perm("monitor:resource:list"), monitorH.GetTableSizes)
		auth.GET("/monitor/resource/table-sizes/trend", perm("monitor:resource:list"), monitorH.GetTableSizeTrend)
		auth.GET("/monitor/resource/redis-memory", perm("monitor:resource:list"), monitorH.GetRedisMemory)
		auth.GET("/monitor/resource/redis-memory/history", perm("monitor:resource:list"), monitorH.GetRedisMemoryHistory)
		// Key 名称可能包含身份数据,分析及管理均与数据库浏览一样限超管.
		redisExplorer := &RedisMemoryExplorerHandler{service: NewRedisMemoryExplorer(rds.Client)}
		auth.GET("/monitor/redis_memory/overview", perm("monitor:resource:list"), redisExplorer.Overview)
		auth.GET("/monitor/redis_memory/scan", dbBrowseAdmin, redisExplorer.Scan)
		auth.GET("/monitor/redis_memory/key", dbBrowseAdmin, SecurityAuditReadMiddleware(db, "sensitive_read", "redis_key_read", "monitor_redis", "high"), redisExplorer.Key)
		auth.POST("/monitor/redis_memory/unlink", dbBrowseAdmin, opLog("Redis 内存清理", "9"), redisExplorer.Unlink)
		auth.PUT("/monitor/redis_memory/expire", dbBrowseAdmin, opLog("Redis 过期时间", "3"), redisExplorer.Expire)
		// 全局 API 访问日志与慢请求设置.
		auth.GET("/monitor/api-access/logs", perm("monitor:api_access:list"), apiAccessH.List)
		auth.POST("/monitor/api-access/logs/batch-delete", perm("monitor:api_access:edit"), opLog("API 访问日志", "4"), apiAccessH.Delete)
		auth.DELETE("/monitor/api-access/logs", perm("monitor:api_access:edit"), opLog("API 访问日志", "9"), apiAccessH.Clear)
		auth.GET("/monitor/api-access/config", perm("monitor:api_access:list"), apiAccessH.GetConfig)
		auth.PUT("/monitor/api-access/config", perm("monitor:api_access:edit"), opLog("API 访问监控", "3"), apiAccessH.SaveConfig)

		// 应用级 Redis 内存护栏(全站入口,挂工具/监控)
		guardH := NewRedisMemoryGuardHandler(redisMemGuard)
		auth.GET("/monitor/redis_memory_guard/config", perm("monitor:resource:list"), guardH.GetConfig)
		auth.PUT("/monitor/redis_memory_guard/config", dbBrowseAdmin, opLog("Redis 内存护栏", "3"), guardH.UpdateConfig)
		auth.GET("/monitor/redis_memory_guard/snapshot", perm("monitor:resource:list"), guardH.GetSnapshot)
		auth.GET("/monitor/redis_memory_guard/modules", perm("monitor:resource:list"), guardH.GetModules)
		auth.GET("/monitor/worker/list", perm("monitor:resource:list"), monitorH.GetWorkerList)
		auth.GET("/monitor/worker/metrics", perm("monitor:resource:list"), monitorH.GetWorkerMetrics)
		auth.GET("/monitor/dashboard/worker-stream", PanelRateLimit(false), perm("monitor:resource:list"), monitorH.WorkerStream)
		auth.GET("/monitor/worker/trends", perm("monitor:resource:list"), monitorH.GetWorkerTrends)
		auth.GET("/monitor/online/list", perm("monitor:online:query"), monitorH.ListOnline)
		auth.DELETE("/monitor/online/:tokenKey", perm("monitor:online:forceLogout"), opLog("在线用户", "8"), monitorH.ForceLogout)

		// 性能诊断(管理端通道,对齐 NestJS @RequiresRoles('admin'))
		adminDiag := auth.Group("", RequiresRoles([]string{"admin"}, "OR"))
		adminDiag.GET("/monitor/go_memory/config", goMemoryH.GetConfig)
		adminDiag.PUT("/monitor/go_memory/config", opLog("Go 内存软上限", "3"), goMemoryH.SaveConfig)
		adminDiag.GET("/monitor/notifications/summary", perm("monitor:notification:list"), notificationH.Summary)
		adminDiag.GET("/monitor/notifications", perm("monitor:notification:list"), notificationH.List)
		adminDiag.POST("/monitor/notifications/read-all", perm("monitor:notification:list"), notificationH.ReadAll)
		adminDiag.DELETE("/monitor/notifications", perm("monitor:notification:edit"), opLog("管理员通知", "9"), notificationH.Clear)
		adminDiag.DELETE("/monitor/notifications/:id", perm("monitor:notification:edit"), opLog("管理员通知", "4"), notificationH.Delete)
		adminDiag.POST("/monitor/notifications/:id/read", perm("monitor:notification:list"), notificationH.Read)
		adminDiag.POST("/monitor/notifications/:id/handle", perm("monitor:notification:edit"), notificationH.Handle)
		adminDiag.GET("/monitor/diagnostics/cpu-profile", diagH.DiagnosticsCpuProfile)
		adminDiag.GET("/monitor/diagnostics/workers", diagH.DiagnosticsWorkers)
		adminDiag.GET("/monitor/diagnostics/realtime", diagH.DiagnosticsRealtime)
		adminDiag.GET("/monitor/diagnostics/report", diagH.DiagnosticsReport)
		adminDiag.GET("/monitor/diagnostics/diag-key", diagH.DiagnosticsGetKey)
		adminDiag.POST("/monitor/diagnostics/diag-key/regenerate", opLog("诊断密钥轮换", "3"), diagH.DiagnosticsRegenerateKey)

		// 操作日志
		auth.GET("/monitor/operlog/list", perm("monitor:operlog:query"), operLogH.List)
		auth.POST("/monitor/operlog/export", perm("monitor:operlog:export"), noRepeat, opLog("操作日志", "6"), operLogH.Export)
		auth.DELETE("/monitor/operlog/:operLogIds", perm("monitor:operlog:remove"), opLog("操作日志", "4"), operLogH.Delete)
		auth.DELETE("/monitor/operlog/clean", perm("monitor:operlog:remove"), opLog("操作日志", "9"), operLogH.Clean)

		// 登录日志
		auth.GET("/monitor/logininfor/list", perm("monitor:logininfor:query"), loginLogH.List)
		auth.POST("/monitor/logininfor/export", perm("monitor:logininfor:export"), noRepeat, opLog("登录日志", "6"), loginLogH.Export)
		auth.GET("/monitor/logininfor/unlock/:userName", perm("monitor:logininfor:unlock"), loginLogH.Unlock)
		auth.DELETE("/monitor/logininfor/clean", perm("monitor:logininfor:remove"), opLog("登录日志", "9"), loginLogH.Clean)
		auth.DELETE("/monitor/logininfor/:logininforIds", perm("monitor:logininfor:remove"), opLog("登录日志", "4"), loginLogH.Delete)
	}

	return auth, func() {
		obsErrSvc.Shutdown()
		frontendSvc.Shutdown()
		monitorH.dashboardFeed.stop(nil)
		notificationShutdown()
		apiAccessSvc.Shutdown()
		redisMemGuard.Shutdown()
		monitorSvc.DeregisterWorker()
		monitorSvc.GoMemory.Shutdown()
	}, monitorSvc
}
