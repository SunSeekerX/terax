package base

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"terax_server/config"
	"terax_server/pkg/logger"
	rds "terax_server/pkg/redis"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"golang.org/x/sync/singleflight"
)

// ReloadPermissionsFn 权限缓存重建回调,由 routes.go 注入 authSvc.ReloadPermissionCache
// 对齐 NestJS RolePermissionAuthGuard: 缓存缺失时从 DB 重新加载而非直接 401
var ReloadPermissionsFn func(userID int) error

var reloadGroup singleflight.Group

// getWithReload 从 Redis 读 key,缓存缺失时通过 singleflight 去重调用 ReloadPermissionsFn 重建后重试
func getWithReload(ctx context.Context, key string, uid int) (string, error) {
	if rds.Client == nil {
		return "", fmt.Errorf("redis client not initialized")
	}
	val, err := rds.Client.Get(ctx, key).Result()
	if err != redis.Nil {
		return val, err
	}
	// 缓存缺失:必须有 ReloadPermissionsFn 才能继续
	if ReloadPermissionsFn == nil {
		return "", fmt.Errorf("permission cache missing and reload function not registered")
	}
	_, reloadErr, _ := reloadGroup.Do(fmt.Sprintf("reload:%d", uid), func() (interface{}, error) {
		return nil, ReloadPermissionsFn(uid)
	})
	if reloadErr != nil {
		logger.L.Warnf("[middleware] reload permissions failed uid=%d: %v", uid, reloadErr)
		return "", reloadErr
	}
	return rds.Client.Get(ctx, key).Result()
}

// Public 标记路由为公开(跳过 JWT 验证)
func Public() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Set("public", true)
		c.Next()
	}
}

// RequiresRoles 声明 + 校验角色(合一,不再依赖全局 RoleAuth)
func HasRole(ctx context.Context, uid int, role string) (bool, error) {
	raw, err := getWithReload(ctx, AdminRoleKeys(uid), uid)
	if err != nil {
		return false, err
	}
	var roles []string
	if err := json.Unmarshal([]byte(raw), &roles); err != nil {
		return false, err
	}
	for _, value := range roles {
		if value == role {
			return true, nil
		}
	}
	return false, nil
}

func RequiresRoles(roles []string, logical string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if logical == "" {
			logical = "OR"
		}
		userID, _ := c.Get(CtxUserID)
		uid, _ := userID.(int)
		ctx := context.Background()
		rolesJSON, err := getWithReload(ctx, AdminRoleKeys(uid), uid)
		if err != nil && err != redis.Nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, map[string]interface{}{
				"code": 401, "msg": "登录状态已过期",
			})
			return
		}
		var userRoles []string
		if rolesJSON != "" {
			if err := json.Unmarshal([]byte(rolesJSON), &userRoles); err != nil {
				c.AbortWithStatusJSON(http.StatusUnauthorized, map[string]interface{}{
					"code": 401, "msg": "登录状态已过期",
				})
				return
			}
		}

		// admin 角色自动通过
		for _, r := range userRoles {
			if r == "admin" {
				c.Next()
				return
			}
		}
		if checkAccess(roles, userRoles, logical) {
			c.Next()
			return
		}
		c.AbortWithStatusJSON(http.StatusForbidden, map[string]interface{}{
			"code": 403, "msg": "没有权限访问",
		})
	}
}

// RequiresPermissions 声明 + 校验权限(合一,不再依赖全局 PermissionAuth)
func RequiresPermissions(perms []string, logical string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if logical == "" {
			logical = "OR"
		}
		userID, _ := c.Get(CtxUserID)
		uid, _ := userID.(int)
		ctx := context.Background()
		permsJSON, err := getWithReload(ctx, AdminPermissions(uid), uid)
		if err != nil && err != redis.Nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, map[string]interface{}{
				"code": 401, "msg": "登录状态已过期",
			})
			return
		}
		var userPerms []string
		if permsJSON != "" {
			if err := json.Unmarshal([]byte(permsJSON), &userPerms); err != nil {
				c.AbortWithStatusJSON(http.StatusUnauthorized, map[string]interface{}{
					"code": 401, "msg": "登录状态已过期",
				})
				return
			}
		}

		// *:*:* 权限自动通过
		for _, p := range userPerms {
			if p == "*:*:*" {
				c.Next()
				return
			}
		}
		if checkAccess(perms, userPerms, logical) {
			c.Next()
			return
		}
		c.AbortWithStatusJSON(http.StatusForbidden, map[string]interface{}{
			"code": 403, "msg": "没有权限访问",
		})
	}
}

// CORS 跨域中间件：支持配置白名单（带 Credentials），生产未配置白名单时仅对公开无凭证读取放行，不向未知源回显 Credentials。
func CORS() gin.HandlerFunc {
	return func(c *gin.Context) {
		if frontendCORS(c) {
			return
		}
		origin := strings.TrimSpace(c.GetHeader("Origin"))
		allowed := false
		if origin != "" {
			for _, o := range config.C.App.CORSAllowedOrigins {
				if strings.EqualFold(strings.TrimSpace(o), origin) {
					allowed = true
					break
				}
			}
		}
		if allowed {
			c.Header("Access-Control-Allow-Origin", origin)
			c.Header("Access-Control-Allow-Credentials", "true")
			c.Header("Vary", "Origin")
		} else if !config.C.App.IsProduction() && origin != "" {
			// 开发模式便于本地 Vite dev server 联调 Cookie + CSRF
			c.Header("Access-Control-Allow-Origin", origin)
			c.Header("Access-Control-Allow-Credentials", "true")
			c.Header("Vary", "Origin")
		} else if len(config.C.App.CORSAllowedOrigins) == 0 && strings.HasPrefix(c.Request.URL.Path, config.C.App.APIPrefix+"/terax/") && !strings.HasPrefix(c.Request.URL.Path, config.C.App.APIPrefix+"/terax/admin") {
			// 公开只读硬件图谱 API 允许匿名跨站读取（不带 Allow-Credentials）
			c.Header("Access-Control-Allow-Origin", "*")
		}
		c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		c.Header("Access-Control-Allow-Headers", "Origin, Content-Type, Authorization, X-CSRF-Token, X-Admin-UI-Request, X-User-UI-Request, X-Terax-Sync-Token, X-Terax-Sync-Timestamp, X-Terax-Sync-Nonce, X-Terax-Sync-Signature")
		c.Header("Access-Control-Expose-Headers", "Server-Timing, X-Export-Truncated, X-Export-Row-Limit, X-Export-Row-Count, X-Export-Window")
		c.Header("Access-Control-Max-Age", "86400")
		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}

// GetUserID 从 context 获取用户 ID
func GetUserID(c *gin.Context) int {
	v, _ := c.Get(CtxUserID)
	uid, _ := v.(int)
	return uid
}

// GetUserName 从 context 获取用户名
func GetUserName(c *gin.Context) string {
	v, _ := c.Get(CtxUserName)
	s, _ := v.(string)
	return s
}

func checkAccess(required, owned []string, logical string) bool {
	ownedSet := make(map[string]bool, len(owned))
	for _, o := range owned {
		ownedSet[o] = true
	}

	if logical == "AND" {
		for _, r := range required {
			if !ownedSet[r] {
				return false
			}
		}
		return true
	}

	// OR
	for _, r := range required {
		if ownedSet[r] {
			return true
		}
	}
	return false
}

// HasPermissions 在 handler 内二次鉴权(如 import 路由在 overwrite 时再要 edit).
func HasPermissions(c *gin.Context, perms []string, logical string) bool {
	if logical == "" {
		logical = "OR"
	}
	userID, _ := c.Get(CtxUserID)
	uid, _ := userID.(int)
	ctx := context.Background()
	permsJSON, err := getWithReload(ctx, AdminPermissions(uid), uid)
	if err != nil && err != redis.Nil {
		return false
	}
	var userPerms []string
	if permsJSON != "" {
		if err := json.Unmarshal([]byte(permsJSON), &userPerms); err != nil {
			return false
		}
	}
	for _, p := range userPerms {
		if p == "*:*:*" {
			return true
		}
	}
	return checkAccess(perms, userPerms, logical)
}
