// distributed_lock 分布式锁 - 对应 distributed_lock.service.ts
package redis

import (
	"context"
	"errors"
	"time"

	"github.com/redis/go-redis/v9"

	"terax_server/pkg/logger"
	"terax_server/pkg/utils"
)

const defaultLockTTL = 30 * time.Second

var (
	ErrLockNotAcquired = errors.New("distributed lock: failed to acquire")

	luaLockRenew = redis.NewScript(`
if redis.call('GET', KEYS[1]) == ARGV[1] then
  redis.call('PEXPIRE', KEYS[1], tonumber(ARGV[2]))
  return 1
end
return 0
`)

	luaLockRelease = redis.NewScript(`
if redis.call('GET', KEYS[1]) == ARGV[1] then
  redis.call('DEL', KEYS[1])
  return 1
end
return 0
`)
)

func generateToken() (string, error) {
	return utils.RandomHexE(16)
}

func TryAcquire(ctx context.Context, rdb *redis.Client, key string, ttl time.Duration) (string, error) {
	if ttl <= 0 {
		ttl = defaultLockTTL
	}
	token, err := generateToken()
	if err != nil {
		return "", err
	}
	ok, err := rdb.SetNX(ctx, key, token, ttl).Result()
	if err != nil {
		return "", err
	}
	if !ok {
		return "", ErrLockNotAcquired
	}
	return token, nil
}

// AcquireWait 限时自旋获取: wait 内每 50ms 重试, 拿不到返回 ErrLockNotAcquired; 调用方负责 Release(与 NestJS acquireWait 语义一致)
func AcquireWait(ctx context.Context, rdb *redis.Client, key string, ttl, wait time.Duration) (string, error) {
	deadline := time.Now().Add(wait)
	for {
		token, err := TryAcquire(ctx, rdb, key, ttl)
		if err == nil {
			return token, nil
		}
		if !errors.Is(err, ErrLockNotAcquired) {
			return "", err
		}
		if time.Now().After(deadline) {
			return "", ErrLockNotAcquired
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
	}
}

func Renew(ctx context.Context, rdb *redis.Client, key string, token string, ttl time.Duration) (bool, error) {
	result, err := luaLockRenew.Run(ctx, rdb, []string{key}, token, ttl.Milliseconds()).Int()
	if err != nil {
		return false, err
	}
	return result == 1, nil
}

func Release(ctx context.Context, rdb *redis.Client, key string, token string) (bool, error) {
	result, err := luaLockRelease.Run(ctx, rdb, []string{key}, token).Int()
	if err != nil {
		return false, err
	}
	return result == 1, nil
}

func WithLock(ctx context.Context, rdb *redis.Client, key string, ttl time.Duration, fn func(ctx context.Context) error, wait ...time.Duration) error {
	if ttl <= 0 {
		ttl = defaultLockTTL
	}

	var token string
	var err error
	if len(wait) > 0 && wait[0] > 0 {
		token, err = AcquireWait(ctx, rdb, key, ttl, wait[0])
	} else {
		token, err = TryAcquire(ctx, rdb, key, ttl)
	}
	if err != nil {
		return err
	}

	renewInterval := ttl / 3
	if renewInterval < time.Second {
		renewInterval = time.Second
	}

	renewCtx, cancelRenew := context.WithCancel(ctx)
	defer cancelRenew()

	// DEC_20260727_121925 续租失败必须分两类处置,且要把结论交给回调(对齐项目铁律"有租约的占用必须有续租,
	// 且续租失败要有归宿"):
	//    Redis 抛错/不可达 = 瞬态:绝不据此停止续租,靠下一轮重试.旧实现 err != nil 就 return,
	//      一次网络抖动即永久停续租,长任务后半程裸奔在过期锁上.
	//    Lua 明确返 0 = 锁已不属于我们(被过期清理/人为删/FLUSHDB):无法恢复,取消传给 fn 的 ctx.
	// fn 拿到的是可被取消的 ctx--花钱路径(补货下单等)必须在每次外部副作用前查一次 ctx.Err(),
	// 锁没了还继续下单就是重复扣费.不看 ctx 的既有调用零行为变化.
	fnCtx, cancelFn := context.WithCancel(ctx)
	defer cancelFn()

	go func() {
		ticker := time.NewTicker(renewInterval)
		defer ticker.Stop()
		for {
			select {
			case <-renewCtx.Done():
				return
			case <-ticker.C:
				renewed, err := Renew(renewCtx, rdb, key, token, ttl)
				if err != nil {
					// 瞬态:只记日志,留在循环里等下一轮(此刻锁在 Redis 里通常仍然有效)
					logger.L.Warnf("[DistLock] 锁续租异常(瞬态,下轮重试): %s: %v", key, err)
					continue
				}
				if !renewed {
					// 明确返 0:锁已不是我们的,通知 fn 停手
					logger.L.Infof("[DistLock] 锁已丢失(续租返回 0,可能被过期清理或人为删除): %s", key)
					cancelFn()
					return
				}
			}
		}
	}()

	fnErr := fn(fnCtx)

	cancelRenew()
	if _, err := Release(context.Background(), rdb, key, token); err != nil {
		logger.L.Warnf("[DistLock] 锁释放错误: %s: %v", key, err)
	}

	return fnErr
}
