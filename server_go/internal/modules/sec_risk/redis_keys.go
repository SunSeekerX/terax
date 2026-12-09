package sec_risk

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"time"
)

// Redis Schema Registry - 整站风控域

const (
	SecPrefix              = "terax:sec:"
	KeyBanActive           = "terax:sec:ban:active"
	ChannelBanDelta        = "terax:sec:ban:delta"
	ChannelConfigReload    = "terax:sec:config:reload"
	KeyAutoBanWindow5m     = "terax:sec:cb:autoban_5m"
	KeyLeaderCFSync        = "terax:sec:leader:cf_sync"
	KeyLeaderRustFSArchive = "terax:sec:leader:rustfs_archive"
	KeyLeaderAuditSeal     = "terax:sec:leader:audit_seal"
)

func hashDim(v string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(v))))
	return hex.EncodeToString(sum[:16])
}

func KeyRiskScore(dim, subject string) string {
	return fmt.Sprintf("terax:sec:score:%s:%s", dim, hashDim(subject))
}

func KeyScan404Set(ip string) string {
	return fmt.Sprintf("terax:sec:404:%s", hashDim(ip))
}

func KeyWebhookFail(ip string) string {
	return fmt.Sprintf("terax:sec:wh_fail:%s", hashDim(ip))
}

func KeyRuleCounter(ruleCode, subject string) string {
	return fmt.Sprintf("terax:sec:cnt:%s:%s", ruleCode, hashDim(subject))
}

func KeySubnetBanSet(subnet string) string {
	return fmt.Sprintf("terax:sec:subnet_ban:%s", hashDim(subnet))
}

func KeySubnetSuspect(subnet string) string {
	return fmt.Sprintf("terax:sec:subnet_suspect:%s", hashDim(subnet))
}

func KeyLedgerBurstOps(adminID int) string {
	return fmt.Sprintf("terax:sec:ledger:ops:%d", adminID)
}

func KeyLedgerBurstAmount(adminID int, currency string) string {
	return fmt.Sprintf("terax:sec:ledger:amt:%d:%s", adminID, strings.ToUpper(currency))
}

func KeyLedgerAdminLock(adminID int) string {
	return fmt.Sprintf("terax:sec:ledger:lock:%d", adminID)
}

const (
	TTLScoreWindow = 1 * time.Hour
	TTLLeaderLock  = 30 * time.Second
)

// LuaAddCounterAndScore 原子递增窗口计数与累计风险分
// KEYS[1]=ruleCounterKey, KEYS[2]=riskScoreKey
// ARGV[1]=windowSec, ARGV[2]=scoreDelta, ARGV[3]=scoreTTLSec
// 返回: {counter, totalScore}
const LuaAddCounterAndScore = `
local cnt = redis.call('INCR', KEYS[1])
if cnt == 1 then
  redis.call('EXPIRE', KEYS[1], tonumber(ARGV[1]))
end
local score = redis.call('INCRBY', KEYS[2], tonumber(ARGV[2]))
if redis.call('TTL', KEYS[2]) == -1 then
  redis.call('EXPIRE', KEYS[2], tonumber(ARGV[3]))
end
return {cnt, score}
`

// LuaTrackUniqueSet 原子追踪去重集合基数（如 404 独立路径、同 /24 被封 IP、同订单多 IP）
// KEYS[1]=setKey
// ARGV[1]=member, ARGV[2]=windowSec, ARGV[3]=maxMembers
// 返回: {cardinality, added}
const LuaTrackUniqueSet = `
local card = redis.call('SCARD', KEYS[1])
local added = 0
if card < tonumber(ARGV[3]) then
  added = redis.call('SADD', KEYS[1], ARGV[1])
  if added == 1 then
    card = card + 1
  end
end
if redis.call('TTL', KEYS[1]) == -1 then
  redis.call('EXPIRE', KEYS[1], tonumber(ARGV[2]))
end
return {card, added}
`

// LuaAutoBanCircuitBreaker 记录 5 分钟窗口内自动封禁 IP 数，用于防止配置失误引发全站误封
// KEYS[1]=zsetKey
// ARGV[1]=nowMs, ARGV[2]=windowMs, ARGV[3]=member
// 返回: countInWindow
const LuaAutoBanCircuitBreaker = `
local nowMs = tonumber(ARGV[1])
local cutoff = nowMs - tonumber(ARGV[2])
redis.call('ZREMRANGEBYSCORE', KEYS[1], '-inf', cutoff)
redis.call('ZADD', KEYS[1], nowMs, ARGV[3])
redis.call('PEXPIRE', KEYS[1], tonumber(ARGV[2]) + 60000)
return redis.call('ZCARD', KEYS[1])
`

// LuaLedgerBurstCheck 原子累计管理员 N 分钟内调账笔数与累计增额（单位分/厘整数）
// KEYS[1]=opsKey, KEYS[2]=amtKey
// ARGV[1]=windowSec, ARGV[2]=deltaCents
// 返回: {opsCount, totalCents}
const LuaLedgerBurstCheck = `
local ops = redis.call('INCR', KEYS[1])
if ops == 1 then
  redis.call('EXPIRE', KEYS[1], tonumber(ARGV[1]))
end
local amt = redis.call('INCRBY', KEYS[2], tonumber(ARGV[2]))
if redis.call('TTL', KEYS[2]) == -1 then
  redis.call('EXPIRE', KEYS[2], tonumber(ARGV[1]))
end
return {ops, amt}
`
