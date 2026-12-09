package base

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"terax_server/pkg/jwt"
	rds "terax_server/pkg/redis"
	"terax_server/pkg/response"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
)

const (
	CtxUserID         = "userId"
	CtxUserName       = "userName"
	CtxNickName       = "nickName"
	CtxDeptID         = "deptId"
	CtxDeptName       = "deptName"
	CtxTokenExpiresAt = "tokenExpiresAt"
)

// JWTAuth 管理员认证中间件：支持 Authorization: Bearer 与 HttpOnly Cookie 双通道。
// 当使用 Cookie 认证且为状态变更请求时，强制执行同源检查与 Double-Submit CSRF Token 校验。
func JWTAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.GetBool("public") {
			c.Next()
			return
		}

		tokenStr, viaCookie := ExtractAdminAuthToken(c)
		MarkAPIAccessAdminAttempt(c, tokenStr)
		if tokenStr == "" {
			response.Unauthorized(c, "登录状态已过期")
			return
		}

		if viaCookie && !verifyCookieCSRF(c) {
			response.FailStatus(c, http.StatusForbidden, http.StatusForbidden, "CSRF 校验失败，请刷新页面后重试")
			return
		}

		claims, err := jwt.ParseToken(tokenStr)
		if err != nil || claims.Type != "" || claims.UserID <= 0 {
			response.Unauthorized(c, "登录状态已过期")
			return
		}

		// 验证 token 摘要是否在 Redis 中（Redis 仅存 SHA-256 摘要，绝不存明文 Bearer JWT）
		ctx := context.Background()
		userID := claims.UserID
		digest := AdminTokenDigest(tokenStr)

		isMember, err := rds.Client.SIsMember(ctx, AdminTokens(userID), digest).Result()
		if err != nil && err != redis.Nil {
			response.Unauthorized(c, "登录状态已过期")
			return
		}
		if !isMember {
			storedToken, err := rds.Client.Get(ctx, AdminToken(userID)).Result()
			if err != nil && err != redis.Nil {
				response.Unauthorized(c, "登录状态已过期")
				return
			}
			if storedToken != digest {
				response.Unauthorized(c, "登录状态已过期")
				return
			}
		}

		// 检查密码版本
		pvStr, err := rds.Client.Get(ctx, AdminVersion(userID)).Result()
		if err != nil && err != redis.Nil {
			response.Unauthorized(c, "用户信息已被修改")
			return
		}
		if pvStr == "" {
			response.Unauthorized(c, "用户信息已被修改")
			return
		}
		pv, err := strconv.Atoi(pvStr)
		if err != nil || pv != claims.PV {
			response.Unauthorized(c, "用户信息已被修改")
			return
		}

		// 从 Redis 加载用户信息到 context
		userName, err := rds.Client.Get(ctx, AdminName(userID)).Result()
		if err != nil && err != redis.Nil {
			response.Unauthorized(c, "用户信息已被修改")
			return
		}
		nickName, err := rds.Client.Get(ctx, AdminNickName(userID)).Result()
		if err != nil && err != redis.Nil {
			response.Unauthorized(c, "用户信息已被修改")
			return
		}
		deptID, err := rds.Client.Get(ctx, AdminDeptID(userID)).Result()
		if err != nil && err != redis.Nil {
			response.Unauthorized(c, "用户信息已被修改")
			return
		}
		deptName, err := rds.Client.Get(ctx, AdminDeptName(userID)).Result()
		if err != nil && err != redis.Nil {
			response.Unauthorized(c, "用户信息已被修改")
			return
		}

		c.Set(CtxUserID, userID)
		c.Set(CtxUserName, userName)
		c.Set(CtxNickName, nickName)
		c.Set(CtxDeptID, deptID)
		c.Set(CtxDeptName, deptName)
		c.Set(CtxAuthViaCookie, viaCookie)
		c.Set("token", tokenStr)
		SetAPIAccessAdmin(c, userID, userName, claims.SID, tokenStr)
		if claims.ExpiresAt != nil {
			c.Set(CtxTokenExpiresAt, claims.ExpiresAt.Time)
		}

		c.Next()
	}
}

// ExtractBearerToken 取 Authorization: Bearer 后的 token，缺失返回 ""。
func ExtractBearerToken(c *gin.Context) string {
	auth := c.GetHeader("Authorization")
	if strings.HasPrefix(auth, "Bearer ") {
		return strings.TrimSpace(auth[7:])
	}
	return ""
}
