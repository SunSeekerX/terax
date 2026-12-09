package base

import (
	"github.com/gin-gonic/gin"
	"terax_server/pkg/response"
)

// RedisMemoryGuardHandler 应用级 Redis 内存护栏(监控入口)
type RedisMemoryGuardHandler struct {
	Guard *RedisMemoryGuard
}

func NewRedisMemoryGuardHandler(g *RedisMemoryGuard) *RedisMemoryGuardHandler {
	return &RedisMemoryGuardHandler{Guard: g}
}

func (h *RedisMemoryGuardHandler) GetConfig(c *gin.Context) {
	if h.Guard == nil {
		response.Fail(c, "护栏未装配")
		return
	}
	response.Ok(c, h.Guard.GetConfig())
}

func (h *RedisMemoryGuardHandler) UpdateConfig(c *gin.Context) {
	if h.Guard == nil {
		response.Fail(c, "护栏未装配")
		return
	}
	var cfg RedisMemoryGuardConfig
	if err := c.ShouldBindJSON(&cfg); err != nil {
		response.BindError(c, err)
		return
	}
	if err := h.Guard.SaveConfig(cfg); err != nil {
		response.Fail(c, err.Error())
		return
	}
	response.Ok(c, map[string]interface{}{"message": "ok"})
}

func (h *RedisMemoryGuardHandler) GetSnapshot(c *gin.Context) {
	if h.Guard == nil {
		response.Fail(c, "护栏未装配")
		return
	}
	response.Ok(c, h.Guard.GetSnapshot())
}

func (h *RedisMemoryGuardHandler) GetModules(c *gin.Context) {
	response.Ok(c, AllModules())
}
