package base

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"

	"terax_server/pkg/apperr"
	"terax_server/pkg/logger"
	"terax_server/pkg/response"
)

// 扫描无服务端会话,游标可跨 Go/Nest worker 继续;不向被分析的 Redis 写入快照.
const redisExplorerKeyBytes = 4096
const redisExplorerBatchSize = 200
const redisExplorerMutationLimit = 200

type redisMemoryEntry struct {
	ID        string `json:"id"`
	Key       string `json:"key"`
	Bytes     int64  `json:"bytes"`
	Type      string `json:"type"`
	TTL       int64  `json:"ttl"`
	Mutable   bool   `json:"mutable"`
	Binary    bool   `json:"binary"`
	SampledAt string `json:"sampledAt"`
}

type redisMemoryScanInput struct {
	Cursor string `form:"cursor"`
	Prefix string `form:"prefix"`
}

type redisMemoryScanResult struct {
	Cursor  string             `json:"cursor"`
	Entries []redisMemoryEntry `json:"entries"`
	Skipped int                `json:"skipped"`
}

type redisMemoryMutationInput struct {
	IDs     []*string `json:"ids" binding:"required,min=1,max=200"`
	Seconds *int64    `json:"seconds"`
}

type RedisMemoryExplorer struct{ redis *redis.Client }

func NewRedisMemoryExplorer(client *redis.Client) *RedisMemoryExplorer {
	return &RedisMemoryExplorer{redis: client.WithTimeout(5 * time.Second)}
}

func redisExplorerMutable(key string) bool {
	return !strings.HasPrefix(key, "terax:redis_migrate:") && !strings.HasPrefix(key, "terax:db_migrate:")
}

func redisExplorerKey(id string) (string, error) {
	if len(id) > 5464 {
		return "", apperr.BadRequest("Key 超出 4096 字节限制")
	}
	raw, err := base64.StdEncoding.DecodeString(id)
	if err != nil || base64.StdEncoding.EncodeToString(raw) != id || len(raw) > redisExplorerKeyBytes {
		return "", apperr.BadRequest("无效的 Key 标识")
	}
	return string(raw), nil
}

func (s *RedisMemoryExplorer) overview(ctx context.Context) (map[string]interface{}, error) {
	pipeline := s.redis.Pipeline()
	infoCommand := pipeline.Info(ctx, "memory")
	sizeCommand := pipeline.DBSize(ctx)
	if _, err := pipeline.Exec(ctx); err != nil {
		return nil, fmt.Errorf("Redis memory overview: %w", err)
	}
	info := parseRedisInfo(infoCommand.Val())
	result := map[string]interface{}{
		"db": s.redis.Options().DB, "totalKeys": sizeCommand.Val(),
		"sampledAt": time.Now().UTC().Format(time.RFC3339Nano),
		"policy":    info["maxmemory_policy"],
	}
	for field, name := range map[string]string{
		"usedMemory": "used_memory", "rss": "used_memory_rss", "peak": "used_memory_peak",
		"dataset": "used_memory_dataset", "overhead": "used_memory_overhead", "maxMemory": "maxmemory",
		"fragmentationRatio": "mem_fragmentation_ratio", "fragmentationBytes": "mem_fragmentation_bytes",
		"lazyFreePending": "lazyfree_pending_objects",
	} {
		value, err := strconv.ParseFloat(info[name], 64)
		if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
			result[field] = nil
		} else {
			result[field] = value
		}
	}
	return result, nil
}

func (s *RedisMemoryExplorer) entries(ctx context.Context, keys []string) ([]redisMemoryEntry, error) {
	entries := make([]redisMemoryEntry, 0, len(keys))
	for start := 0; start < len(keys); start += redisExplorerBatchSize {
		batch := keys[start:min(start+redisExplorerBatchSize, len(keys))]
		pipeline := s.redis.Pipeline()
		memory := make([]*redis.IntCmd, len(batch))
		types := make([]*redis.StatusCmd, len(batch))
		ttls := make([]*redis.DurationCmd, len(batch))
		for index, key := range batch {
			memory[index] = pipeline.MemoryUsage(ctx, key, 5)
			types[index] = pipeline.Type(ctx, key)
			ttls[index] = pipeline.TTL(ctx, key)
		}
		// MEMORY USAGE 对扫描期间消失的 key 返回 nil;仍逐项检查其他命令的错误.
		if _, err := pipeline.Exec(ctx); err != nil && !errors.Is(err, redis.Nil) {
			return nil, fmt.Errorf("Redis memory scan pipeline: %w", err)
		}
		sampledAt := time.Now().UTC().Format(time.RFC3339Nano)
		for index, key := range batch {
			for _, err := range []error{memory[index].Err(), types[index].Err(), ttls[index].Err()} {
				if err != nil && !errors.Is(err, redis.Nil) {
					return nil, fmt.Errorf("Redis memory key %q: %w", key, err)
				}
			}
			if memory[index].Err() == redis.Nil || types[index].Val() == "none" || ttls[index].Val() == -2 {
				continue
			}
			ttl := int64(ttls[index].Val())
			if ttl >= 0 {
				ttl = int64(ttls[index].Val() / time.Second)
			}
			entries = append(entries, redisMemoryEntry{
				ID: base64.StdEncoding.EncodeToString([]byte(key)), Key: strings.ToValidUTF8(key, "\ufffd"),
				Bytes: memory[index].Val(), Type: types[index].Val(), TTL: ttl,
				Mutable: redisExplorerMutable(key), Binary: !utf8.ValidString(key), SampledAt: sampledAt,
			})
		}
	}
	return entries, nil
}

func (s *RedisMemoryExplorer) scan(ctx context.Context, input redisMemoryScanInput) (*redisMemoryScanResult, error) {
	if input.Cursor == "" {
		input.Cursor = "0"
	}
	cursor, err := strconv.ParseUint(input.Cursor, 10, 64)
	if err != nil || strconv.FormatUint(cursor, 10) != input.Cursor || len(input.Prefix) > redisExplorerKeyBytes {
		return nil, apperr.BadRequest("扫描游标或前缀无效")
	}
	// 用户输入是字面前缀,不是 Redis glob;避免 [] * ? 改变分析范围.
	pattern := strings.NewReplacer("\\", "\\\\", "*", "\\*", "?", "\\?", "[", "\\[", "]", "\\]").Replace(input.Prefix) + "*"
	keys, next, err := s.redis.Scan(ctx, cursor, pattern, redisExplorerBatchSize).Result()
	if err != nil {
		return nil, fmt.Errorf("Redis memory SCAN: %w", err)
	}
	// COUNT 是提示,不允许异常大批次让一次请求无界,也不能悄悄丢掉尾部.
	if len(keys) > 2000 {
		return nil, apperr.BadRequest("扫描单批超过 2000 个 Key,请缩小前缀范围")
	}
	skipped := 0
	boundedKeys := make([]string, 0, len(keys))
	for _, key := range keys {
		if len(key) > redisExplorerKeyBytes {
			skipped++
			continue
		}
		boundedKeys = append(boundedKeys, key)
	}
	entries, err := s.entries(ctx, boundedKeys)
	if err != nil {
		return nil, err
	}
	return &redisMemoryScanResult{Cursor: strconv.FormatUint(next, 10), Entries: entries, Skipped: skipped}, nil
}

func (s *RedisMemoryExplorer) mutate(ctx context.Context, input redisMemoryMutationInput, expire bool) (map[string]interface{}, error) {
	if len(input.IDs) == 0 || len(input.IDs) > redisExplorerMutationLimit {
		return nil, apperr.BadRequest("每次选择 1 到 200 个 Key")
	}
	if expire && (input.Seconds == nil || (*input.Seconds != -1 && (*input.Seconds < 1 || *input.Seconds > 2147483647))) {
		return nil, apperr.BadRequest("TTL 必须是 1 到 2147483647 秒,或 -1 表示永久")
	}
	keys := make([]string, 0, len(input.IDs))
	ids := make([]string, 0, len(input.IDs))
	seen := make(map[string]bool)
	// 全批先校验,不能在遇到保护 key 前已经写入一部分.
	for _, identifier := range input.IDs {
		if identifier == nil {
			return nil, apperr.BadRequest("无效的 Key 标识")
		}
		id := *identifier
		key, err := redisExplorerKey(id)
		if err != nil {
			return nil, err
		}
		if !redisExplorerMutable(key) {
			return nil, apperr.BadRequest("迁移锁不允许在内存分析页修改")
		}
		if !seen[id] {
			seen[id] = true
			keys = append(keys, key)
			ids = append(ids, id)
		}
	}
	pipeline := s.redis.Pipeline()
	for _, key := range keys {
		if !expire {
			pipeline.Unlink(ctx, key)
		} else if *input.Seconds == -1 {
			pipeline.Persist(ctx, key)
		} else {
			pipeline.Expire(ctx, key, time.Duration(*input.Seconds)*time.Second)
		}
	}
	commands, err := pipeline.Exec(ctx)
	if err != nil {
		return nil, fmt.Errorf("Redis memory mutation (可能部分执行,请重新扫描): %w", err)
	}
	changed := 0
	for _, command := range commands {
		if err := command.Err(); err != nil {
			return nil, fmt.Errorf("Redis memory mutation: %w", err)
		}
		switch command := command.(type) {
		case *redis.IntCmd:
			changed += int(command.Val())
		case *redis.BoolCmd:
			if command.Val() {
				changed++
			}
		}
	}
	logger.L.Infow("[RedisMemory] mutation", "expire", expire, "requested", len(ids), "changed", changed)
	entries := make([]redisMemoryEntry, 0)
	if expire {
		entries, err = s.entries(ctx, keys)
		if err != nil {
			return nil, fmt.Errorf("TTL 已执行但读取结果失败: %w", err)
		}
	}
	return map[string]interface{}{"ids": ids, "changed": changed, "entries": entries}, nil
}

// Handlers
type RedisMemoryExplorerHandler struct{ service *RedisMemoryExplorer }

func redisExplorerReply(c *gin.Context, data interface{}, err error) {
	if err != nil {
		logger.L.Errorw("[RedisMemory] request failed", "path", c.Request.URL.Path, "error", err)
		if apperr.IsBadRequest(err) || apperr.IsForbidden(err) {
			response.FromError(c, err)
		} else {
			response.FailStatus(c, 500, 500, err.Error())
		}
		return
	}
	response.Ok(c, data)
}

func (h *RedisMemoryExplorerHandler) Overview(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()
	data, err := h.service.overview(ctx)
	redisExplorerReply(c, data, err)
}

func (h *RedisMemoryExplorerHandler) Scan(c *gin.Context) {
	query := c.Request.URL.Query()
	if (query.Has("cursor") && (len(query["cursor"]) != 1 || query.Get("cursor") == "")) || len(query["prefix"]) > 1 {
		redisExplorerReply(c, nil, apperr.BadRequest("扫描游标或前缀无效"))
		return
	}
	var input redisMemoryScanInput
	if err := c.ShouldBindQuery(&input); err != nil {
		response.BindError(c, err)
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()
	data, err := h.service.scan(ctx, input)
	redisExplorerReply(c, data, err)
}

func (h *RedisMemoryExplorerHandler) Key(c *gin.Context) {
	if len(c.Request.URL.Query()["id"]) != 1 {
		redisExplorerReply(c, nil, apperr.BadRequest("必须提供一个 Key 标识"))
		return
	}
	key, err := redisExplorerKey(c.Query("id"))
	if err != nil {
		redisExplorerReply(c, nil, err)
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()
	entries, err := h.service.entries(ctx, []string{key})
	var entry interface{}
	if len(entries) > 0 {
		entry = entries[0]
	}
	redisExplorerReply(c, entry, err)
}

func (h *RedisMemoryExplorerHandler) Unlink(c *gin.Context) { h.mutate(c, false) }
func (h *RedisMemoryExplorerHandler) Expire(c *gin.Context) { h.mutate(c, true) }

func (h *RedisMemoryExplorerHandler) mutate(c *gin.Context, expire bool) {
	var input redisMemoryMutationInput
	if err := c.ShouldBindJSON(&input); err != nil {
		response.BindError(c, err)
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()
	data, err := h.service.mutate(ctx, input, expire)
	redisExplorerReply(c, data, err)
}
