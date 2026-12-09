package redis

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"

	"terax_server/config"
	"terax_server/pkg/logger"
	"terax_server/pkg/server_timing"
)

var Client *redis.Client

func Init(cfg config.RedisConfig) {
	Client = redis.NewClient(&redis.Options{
		Protocol:     2,
		Addr:         fmt.Sprintf("%s:%d", cfg.Host, cfg.Port),
		Password:     cfg.Password,
		DB:           cfg.DB,
		PoolSize:     cfg.PoolSize,
		MinIdleConns: cfg.MinIdleConns,
	})
	if err := Client.Ping(context.Background()).Err(); err != nil {
		panic(fmt.Sprintf("failed to connect redis: %v", err))
	}
	// 慢命令监控 hook(对齐 NestJS redis_timing.hook,仅本进程生效,不影响共享 Redis)
	Client.AddHook(redisTimingHook{})
}

// GetJSON 从 Redis 读取并反序列化 JSON 缓存; 命中返回 (val, true), 未命中/读错/反序列化失败返回 (zero, false) 并记录非 Nil 错误
func GetJSON[T any](ctx context.Context, rdb *redis.Client, key, logTag string) (T, bool) {
	var zero T
	if rdb == nil {
		return zero, false
	}
	raw, err := rdb.Get(ctx, key).Result()
	if err != nil {
		if !errors.Is(err, redis.Nil) {
			logger.L.Errorf("[%s] 读缓存失败 key=%s err=%v", logTag, key, err)
		}
		return zero, false
	}
	var out T
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		logger.L.Errorf("[%s] 缓存反序列化失败 key=%s err=%v", logTag, key, err)
		return zero, false
	}
	return out, true
}

// SetJSON 序列化对象写入 Redis 缓存; 序列化或写入失败记错误日志不向上抛
func SetJSON(ctx context.Context, rdb *redis.Client, key string, val any, ttl time.Duration, logTag string) {
	if rdb == nil {
		return
	}
	payload, err := json.Marshal(val)
	if err != nil {
		logger.L.Errorf("[%s] 缓存序列化失败 key=%s err=%v", logTag, key, err)
		return
	}
	if err := rdb.Set(ctx, key, payload, ttl).Err(); err != nil {
		logger.L.Errorf("[%s] 写缓存失败 key=%s err=%v", logTag, key, err)
	}
}

// ========== 慢命令监控 hook ==========

var slowLog = logger.Named("Redis:slow")

var (
	slowThreshold     = time.Duration(envIntDefault("REDIS_SLOW_THRESHOLD_MS", 200)) * time.Millisecond
	slowPipelineTotal = time.Duration(envIntDefault("REDIS_SLOW_PIPELINE_TOTAL_MS", 500)) * time.Millisecond
)

func envIntDefault(key string, def int) int {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

var monitoredCommands = map[string]bool{
	"get": true, "set": true, "del": true, "hget": true, "hset": true, "hgetall": true, "hdel": true, "hincrby": true, "hincrbyfloat": true,
	"lpush": true, "rpush": true, "lrange": true, "ltrim": true, "llen": true,
	"sadd": true, "srem": true, "smembers": true, "sismember": true, "scard": true,
	"zadd": true, "zrem": true, "zrange": true, "zrangebyscore": true, "zcard": true,
	"eval": true, "evalsha": true, "expire": true, "ttl": true, "exists": true, "keys": true, "scan": true,
	"mget": true, "mset": true,
}

type redisTimingHook struct{}

func (redisTimingHook) DialHook(next redis.DialHook) redis.DialHook { return next }

func (redisTimingHook) ProcessHook(next redis.ProcessHook) redis.ProcessHook {
	return func(ctx context.Context, cmd redis.Cmder) error {
		start := time.Now()
		err := next(ctx, cmd)
		end := time.Now()
		if server_timing.Active(ctx) {
			server_timing.Record(ctx, server_timing.MetricRedis, start, end, 1)
		}
		elapsed := end.Sub(start)
		if monitoredCommands[cmd.Name()] && elapsed > slowThreshold {
			firstArg := ""
			if args := cmd.Args(); len(args) > 1 {
				firstArg = truncateArg(args[1], 80)
			}
			slowLog.Warnf("%s %s %.1fms", cmd.Name(), firstArg, float64(elapsed.Microseconds())/1000.0)
		}
		return err
	}
}

func (redisTimingHook) ProcessPipelineHook(next redis.ProcessPipelineHook) redis.ProcessPipelineHook {
	return func(ctx context.Context, cmds []redis.Cmder) error {
		start := time.Now()
		err := next(ctx, cmds)
		end := time.Now()
		count := len(cmds)
		if count == 0 {
			return err
		}
		if server_timing.Active(ctx) {
			server_timing.Record(ctx, server_timing.MetricRedis, start, end, count)
		}
		elapsed := end.Sub(start)
		avg := elapsed / time.Duration(count)
		if avg > slowThreshold || elapsed > slowPipelineTotal {
			counts := make(map[string]int)
			for _, cmd := range cmds {
				counts[cmd.Name()]++
			}
			parts := make([]string, 0, len(counts))
			for name, n := range counts {
				parts = append(parts, fmt.Sprintf("%s:%d", name, n))
			}
			slowLog.Warnf("pipeline %d cmds %.1fms (avg %.1fms/cmd) [%s]",
				count, float64(elapsed.Microseconds())/1000.0, float64(avg.Microseconds())/1000.0, strings.Join(parts, " "))
		}
		return err
	}
}

func truncateArg(arg interface{}, max int) string {
	s := fmt.Sprintf("%v", arg)
	if len(s) > max {
		return s[:max]
	}
	return s
}
