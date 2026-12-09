package base

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	rds "terax_server/pkg/redis"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

func createAdminWebSocketTicket(ctx context.Context, token string) (string, error) {
	var random [32]byte
	if _, err := rand.Read(random[:]); err != nil {
		return "", err
	}
	ticket := hex.EncodeToString(random[:])
	stored, err := rds.Client.SetNX(ctx, AdminWebSocketTicket(apiAccessTokenHash(ticket)), token, TTLAdminWebSocketTicket).Result()
	if err != nil {
		return "", err
	}
	if !stored {
		return "", fmt.Errorf("WebSocket票据冲突")
	}
	return ticket, nil
}

// ConsumeAdminWebSocketTicket 原子消费后仍须走完整JWT/成员/版本/角色鉴权.
func ConsumeAdminWebSocketTicket(ctx context.Context, ticket string) (string, error) {
	if len(ticket) != AdminWebSocketTicketLength {
		return "", redis.Nil
	}
	if _, err := hex.DecodeString(ticket); err != nil {
		return "", redis.Nil
	}
	return rds.Client.GetDel(ctx, AdminWebSocketTicket(apiAccessTokenHash(ticket))).Result()
}

func revokeFailedAdminSession(ctx context.Context, userID int, sessionID, token string) error {
	digest := AdminTokenDigest(token)
	const script = `redis.call('SREM',KEYS[1],ARGV[1]); if redis.call('GET',KEYS[2]) == ARGV[1] then redis.call('DEL',KEYS[2]) end; redis.call('DEL',KEYS[3]); return 1`
	if err := rds.Client.Eval(ctx, script, []string{AdminTokens(userID), AdminToken(userID), AdminOnlineSession(userID, sessionID)}, digest).Err(); err != nil {
		return err
	}
	if err := unindexAdminSession(ctx, rds.Client, userID, sessionID); err != nil {
		return err
	}
	return publishAdminSessionRevocation(ctx, rds.Client, userID, token, "login_failed")
}

func revokeAdminToken(ctx context.Context, client *redis.Client, userID int, tokenOrDigest string) error {
	digest := AdminTokenDigest(tokenOrDigest)
	const script = `redis.call('SREM',KEYS[1],ARGV[1]); if redis.call('GET',KEYS[2]) == ARGV[1] then redis.call('DEL',KEYS[2]) end; return 1`
	return client.Eval(ctx, script, []string{AdminTokens(userID), AdminToken(userID)}, digest).Err()
}

// tokenOrDigest 为空时撤销该用户全部连接,否则仅撤销该 token 对应的连接.
func publishAdminSessionRevocation(ctx context.Context, client *redis.Client, userID int, tokenOrDigest, reason string) error {
	event := map[string]interface{}{"userId": userID, "reason": reason}
	if tokenOrDigest != "" {
		event["tokenHash"] = adminTokenHashFromStored(tokenOrDigest)
	}
	payload, err := json.Marshal(event)
	if err != nil {
		return err
	}
	return client.Publish(ctx, AdminSessionKickChannel, payload).Err()
}

func storeSingleAdminToken(ctx context.Context, userID int, token string, ttl time.Duration) error {
	digest := AdminTokenDigest(token)
	previous, err := rds.Client.SetArgs(ctx, AdminToken(userID), digest, redis.SetArgs{TTL: ttl, Get: true}).Result()
	if err != nil && err != redis.Nil {
		return err
	}
	if previous != "" && previous != digest {
		return publishAdminSessionRevocation(ctx, rds.Client, userID, previous, "session_replaced")
	}
	return nil
}

// ========== 会话索引 ==========

func adminSessionMember(userID int, sessionID string) string {
	return strconv.Itoa(userID) + ":" + sessionID
}

// indexAdminSession 登记会话并清掉已过期成员, 使索引条目数以未过期会话为界
func indexAdminSession(ctx context.Context, userID int, sessionID string, ttl time.Duration) error {
	if rds.Client == nil {
		return nil
	}
	now := time.Now()
	pipe := rds.Client.Pipeline()
	pipe.ZRemRangeByScore(ctx, AdminSessionIndex, "-inf", "("+strconv.FormatInt(now.Unix(), 10))
	pipe.ZAdd(ctx, AdminSessionIndex, redis.Z{Score: float64(now.Add(ttl).Unix()), Member: adminSessionMember(userID, sessionID)})
	_, err := pipe.Exec(ctx)
	return err
}

func unindexAdminSession(ctx context.Context, client *redis.Client, userID int, sessionID string) error {
	return client.ZRem(ctx, AdminSessionIndex, adminSessionMember(userID, sessionID)).Err()
}

// adminSessionMembers 返回未过期的会话成员({userId}:{sessionId})
func adminSessionMembers(ctx context.Context, client *redis.Client) ([]string, error) {
	return client.ZRangeByScore(ctx, AdminSessionIndex, &redis.ZRangeBy{Min: strconv.FormatInt(time.Now().Unix(), 10), Max: "+inf"}).Result()
}

// registeredAdminTokens 某用户已登记的全部 token(单会话 String + 多会话 Set)
func registeredAdminTokens(ctx context.Context, client *redis.Client, uid int) ([]string, error) {
	values := make(map[string]bool)
	single, err := client.Get(ctx, AdminToken(uid)).Result()
	if err != nil && err != redis.Nil {
		return nil, err
	}
	if single != "" {
		values[single] = true
	}
	var cursor uint64
	for {
		batch, next, err := client.SScan(ctx, AdminTokens(uid), cursor, "", 200).Result()
		if err != nil {
			return nil, err
		}
		for _, token := range batch {
			values[token] = true
		}
		cursor = next
		if cursor == 0 {
			break
		}
	}
	tokens := make([]string, 0, len(values))
	for token := range values {
		tokens = append(tokens, token)
	}
	return tokens, nil
}

func clearAdminOnlineSessions(ctx context.Context, userID int) error {
	return clearAdminOnlineSessionsBatch(ctx, []int{userID})
}

// clearAdminOnlineSessionsBatch 按会话索引删除这些用户的在线记录与索引成员
func clearAdminOnlineSessionsBatch(ctx context.Context, userIDs []int) error {
	if rds.Client == nil || len(userIDs) == 0 {
		return nil
	}
	uidSet := make(map[string]bool, len(userIDs))
	for _, userID := range userIDs {
		uidSet[strconv.Itoa(userID)] = true
	}
	members, err := adminSessionMembers(ctx, rds.Client)
	if err != nil {
		return err
	}
	keys := make([]string, 0)
	matched := make([]interface{}, 0)
	for _, member := range members {
		if idx := strings.IndexByte(member, ':'); idx > 0 && uidSet[member[:idx]] {
			keys = append(keys, AdminOnlinePrefix+member)
			matched = append(matched, member)
		}
	}
	for start := 0; start < len(keys); start += AdminSessionRedisKeyLimitsBatch {
		end := min(start+AdminSessionRedisKeyLimitsBatch, len(keys))
		if err := rds.Client.Del(ctx, keys[start:end]...).Err(); err != nil {
			return err
		}
		if err := rds.Client.ZRem(ctx, AdminSessionIndex, matched[start:end]...).Err(); err != nil {
			return err
		}
	}
	return nil
}

func ensureAdminVersion(ctx context.Context, userID int) (int, error) {
	if rds.Client == nil {
		return 1, nil
	}

	result, err := rds.Client.Eval(
		ctx,
		"redis.call('SET', KEYS[1], ARGV[1], 'NX'); return redis.call('GET', KEYS[1])",
		[]string{AdminVersion(userID)},
		"1",
	).Text()
	if err != nil {
		return 0, err
	}

	version, err := strconv.Atoi(result)
	if err != nil || version < 1 {
		if err := rds.Client.Set(ctx, AdminVersion(userID), "1", 0).Err(); err != nil {
			return 0, err
		}
		return 1, nil
	}
	return version, nil
}

func bumpAdminVersionIfExists(ctx context.Context, userID int) error {
	if rds.Client == nil {
		return nil
	}

	exists, err := rds.Client.Exists(ctx, AdminVersion(userID)).Result()
	if err != nil || exists == 0 {
		return err
	}
	if err := rds.Client.Incr(ctx, AdminVersion(userID)).Err(); err != nil {
		return err
	}
	return nil
}
