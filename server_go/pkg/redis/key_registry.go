package redis

import (
	"context"
	"fmt"
	"strconv"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

// KeyRegistry 是稀疏运行态 key 的过期索引.首次读取补登记旧 key,稳态只枚举索引.
// 索引无 key TTL,成员以 payload TTL 为分数,每次读写清理过期成员;容量由所属业务声明.
type KeyRegistry struct {
	Key, Pattern string
	Capacity     int
	mu           sync.Mutex
	seededFor    *redis.Client
}

const RegistryBatchSize = 200
const RegistryMemberBytes = 512
const RegistryNoExpiry int64 = 9007199254740991

const LuaRegistrySeed = `
local now = tonumber(ARGV[1])
local capacity = tonumber(ARGV[2])
for i = 2, #KEYS do
  local key = KEYS[i]
  if redis.call('TYPE', key).ok == 'hash' and not redis.call('ZSCORE', KEYS[1], key) then
    if string.len(key) > 512 then return redis.error_reply('runtime registry member too long') end
    if redis.call('ZCARD', KEYS[1]) >= capacity then return redis.error_reply('runtime registry capacity exceeded') end
    local ttl = redis.call('PTTL', key)
    local expires = 9007199254740991
    if ttl >= 0 then expires = now + ttl end
    redis.call('ZADD', KEYS[1], 'NX', expires, key)
  end
end
return 1
`

const LuaIndexedHashWrite = `
local now = tonumber(ARGV[1])
local expired = redis.call('ZRANGEBYSCORE', KEYS[2], '-inf', now, 'LIMIT', 0, 200)
if #expired > 0 then redis.call('ZREM', KEYS[2], unpack(expired)) end
if string.len(KEYS[1]) > 512 then return redis.error_reply('runtime registry member too long') end
if not redis.call('ZSCORE', KEYS[2], KEYS[1]) and redis.call('ZCARD', KEYS[2]) >= tonumber(ARGV[3]) then
  return redis.error_reply('runtime registry capacity exceeded')
end
for i = 4, #ARGV, 2 do redis.call('HSET', KEYS[1], ARGV[i], ARGV[i+1]) end
local expires = 9007199254740991
local ttl = tonumber(ARGV[2])
if ttl > 0 then
  redis.call('PEXPIRE', KEYS[1], ttl)
  expires = now + ttl
end
redis.call('ZADD', KEYS[2], expires, KEYS[1])
return 1
`

const LuaIndexedHashDelete = `
redis.call('DEL', KEYS[1])
redis.call('ZREM', KEYS[2], KEYS[1])
return 1
`

var registrySeedScript = redis.NewScript(LuaRegistrySeed)
var indexedHashWriteScript = redis.NewScript(LuaIndexedHashWrite)
var indexedHashDeleteScript = redis.NewScript(LuaIndexedHashDelete)

func (registry *KeyRegistry) Keys(ctx context.Context, client *redis.Client) ([]string, error) {
	registry.mu.Lock()
	if registry.seededFor != client {
		if err := client.ZRemRangeByScore(ctx, registry.Key, "-inf", strconv.FormatInt(time.Now().UnixMilli(), 10)).Err(); err != nil {
			registry.mu.Unlock()
			return nil, err
		}
		var cursor uint64
		for {
			keys, next, err := client.Scan(ctx, cursor, registry.Pattern, 1000).Result()
			if err != nil {
				registry.mu.Unlock()
				return nil, err
			}
			for start := 0; start < len(keys); start += RegistryBatchSize {
				batch := keys[start:min(start+RegistryBatchSize, len(keys))]
				if err := registrySeedScript.Run(ctx, client, append([]string{registry.Key}, batch...), time.Now().UnixMilli(), registry.Capacity).Err(); err != nil {
					registry.mu.Unlock()
					return nil, err
				}
			}
			cursor = next
			if cursor == 0 {
				break
			}
		}
		registry.seededFor = client
	}
	registry.mu.Unlock()
	if err := client.ZRemRangeByScore(ctx, registry.Key, "-inf", strconv.FormatInt(time.Now().UnixMilli(), 10)).Err(); err != nil {
		return nil, err
	}
	return client.ZRange(ctx, registry.Key, 0, -1).Result()
}

func (registry *KeyRegistry) WriteHash(ctx context.Context, client *redis.Client, key string, fields map[string]interface{}, ttl time.Duration) error {
	args := []interface{}{time.Now().UnixMilli(), ttl.Milliseconds(), registry.Capacity}
	for field, value := range fields {
		args = append(args, field, value)
	}
	if len(fields) == 0 {
		return fmt.Errorf("indexed hash requires fields")
	}
	return indexedHashWriteScript.Run(ctx, client, []string{key, registry.Key}, args...).Err()
}

func (registry *KeyRegistry) DeleteHash(ctx context.Context, client *redis.Client, key string) error {
	return indexedHashDeleteScript.Run(ctx, client, []string{key, registry.Key}).Err()
}
