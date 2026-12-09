package base

import (
	"context"
	"encoding/json"
	"fmt"
	"terax_server/pkg/jwt"
	"terax_server/pkg/logger"
	"terax_server/pkg/utils"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

var onlineLog = logger.Named("OnlineService")

// OnlineService 在线用户服务
type OnlineService struct {
	Redis *redis.Client
}

func NewOnlineService(rds *redis.Client) *OnlineService {
	return &OnlineService{Redis: rds}
}

// logoutAuditTarget 读取既有会话显示快照,不把 tokenKey 或 jwtToken 原文放入审计.
func (s *OnlineService) logoutAuditTarget(ctx context.Context, tokenKey string) map[string]interface{} {
	parts := strings.Split(tokenKey, ":")
	sessionID, scope := "", "all"
	userIDText := parts[len(parts)-1]
	if (strings.HasPrefix(tokenKey, AdminOnlinePrefix) || strings.HasPrefix(tokenKey, AdminSessionFingerprintPrefix)) && len(parts) == 5 {
		userIDText, sessionID, scope = parts[3], parts[4], "session"
	}
	uid, err := strconv.Atoi(userIDText)
	detail := map[string]interface{}{"action": "session_force_logout", "resource": "admin_session", "targetIds": []int{}, "targetSessionId": sessionID, "scope": scope, "snapshotState": "unknown", "phase": "attempted"}
	if err != nil || uid <= 0 {
		return detail
	}
	detail["targetIds"] = []int{uid}
	name, err := s.Redis.Get(ctx, AdminName(uid)).Result()
	if err != nil && err != redis.Nil {
		onlineLog.Errorf("读取强退账号审计快照失败 userId=%d: %+v", uid, err)
		return detail
	}
	if name != "" {
		detail["targetUserName"], detail["snapshotState"] = name, "known"
	}
	if strings.HasPrefix(tokenKey, AdminSessionFingerprintPrefix) {
		detail["targetTokenHash"], detail["targetSessionId"] = sessionID, ""
		return detail
	}
	if scope == "session" {
		detail["sessionRecordState"] = "missing"
		value, readErr := s.Redis.Get(ctx, tokenKey).Result()
		if readErr != nil && readErr != redis.Nil {
			detail["snapshotState"], detail["sessionRecordState"] = "unknown", "unknown"
			onlineLog.Errorf("读取强退会话审计快照失败 userId=%d sessionId=%s: %+v", uid, sessionID, readErr)
			return detail
		}
		if value != "" {
			var online OnlineInfo
			if err := json.Unmarshal([]byte(value), &online); err != nil {
				detail["snapshotState"], detail["sessionRecordState"] = "unknown", "unknown"
				onlineLog.Errorf("解析强退会话审计快照失败 userId=%d sessionId=%s: %+v", uid, sessionID, err)
				return detail
			}
			detail["sessionRecordState"] = "known"
			if online.UserName != "" {
				detail["targetUserName"], detail["snapshotState"] = online.UserName, "known"
			}
			if online.TokenHash != "" {
				detail["targetTokenHash"] = online.TokenHash
			}
		}
	}
	return detail
}

// ResOnlineUser 在线用户响应投影(对齐 NestJS online());显式剔除 jwtToken.
type ResOnlineUser struct {
	TokenHash       string `json:"tokenHash"`
	CredentialState string `json:"credentialState"`
	RecordState     string `json:"recordState"`
	TokenID         string `json:"tokenId"`
	UserID          int    `json:"userId"`
	UserName        string `json:"userName"`
	UserAgent       string `json:"userAgent"`
	Browser         string `json:"browser"`
	DeptName        string `json:"deptName"`
	IPAddr          string `json:"ipaddr"`
	LoginTime       string `json:"loginTime"`
	OS              string `json:"os"`
	LoginLocation   string `json:"loginLocation"`
	Status          string `json:"status"`
	Msg             string `json:"msg"`
	RiskScore       int    `json:"riskScore"`
	RiskDetail      string `json:"riskDetail"`
	SessionID       string `json:"sessionId"`
	// 会话剩余有效期:不在 Redis JSON 里,由读取侧的 TTL 命令填充(-1=无过期时间)
	ExpireSec  int64  `json:"expireSec"`
	ExpireTime string `json:"expireTime"`
}

type OnlineListResult struct {
	Rows  []ResOnlineUser `json:"rows"`
	Total int             `json:"total"`
}

// ListOnline 查询在线用户
func (s *OnlineService) ListOnline(ipaddr, userName string) (*OnlineListResult, error) {
	ctx := context.Background()

	// 会话索引给出全部未过期会话: 成员即在线记录 key 的后缀, 同时提供有凭据但缺显示记录的用户集合
	members, err := adminSessionMembers(ctx, s.Redis)
	if err != nil {
		return nil, err
	}
	onlineKeys := make([]string, 0, len(members))
	users := make(map[int]bool)
	for _, member := range members {
		onlineKeys = append(onlineKeys, AdminOnlinePrefix+member)
		if idx := strings.IndexByte(member, ':'); idx > 0 {
			if uid, err := strconv.Atoi(member[:idx]); err == nil && uid > 0 {
				users[uid] = true
			}
		}
	}

	// 批量读取显示记录;凭据有效期以验签后的JWT为准.
	var records []interface{}
	if len(onlineKeys) > 0 {
		if records, err = s.Redis.MGet(ctx, onlineKeys...).Result(); err != nil {
			return nil, err
		}
	}

	var rows []ResOnlineUser
	seen := make(map[string]bool)
	for i, record := range records {
		val, ok := record.(string)
		if !ok {
			continue
		}
		// 反序列化到响应投影:jwtToken 不在结构内,自然被丢弃
		var user ResOnlineUser
		if err := json.Unmarshal([]byte(val), &user); err != nil {
			continue
		}
		if user.UserID == 0 {
			parts := strings.Split(onlineKeys[i], ":")
			if len(parts) >= 4 {
				user.UserID, _ = strconv.Atoi(parts[3])
			}
		}
		var meta struct {
			TokenHash     string `json:"tokenHash"`
			ExpiresAtUnix int64  `json:"expiresAt"`
			PV            int    `json:"pv"`
			JWTToken      string `json:"jwtToken"` // 仅兼容平滑读取极少数历史残留记录，不再写入
		}
		_ = json.Unmarshal([]byte(val), &meta)
		user.RecordState, user.CredentialState = "recorded", "unknown"
		tokenHash := strings.TrimSpace(meta.TokenHash)
		if tokenHash == "" && meta.JWTToken != "" {
			tokenHash = apiAccessTokenHash(meta.JWTToken)
		}
		if tokenHash != "" {
			user.TokenHash = tokenHash
			seen[tokenHash] = true
			valid, err := s.validOnlineDigest(ctx, user.UserID, "sha256:"+tokenHash, meta.PV, meta.ExpiresAtUnix)
			if err != nil {
				return nil, err
			}
			if valid {
				user.CredentialState = "valid"
			} else {
				user.CredentialState = "invalid"
			}
		}
		if ipaddr != "" && !strings.Contains(user.IPAddr, ipaddr) {
			continue
		}
		user.ExpireSec, user.ExpireTime = -1, ""
		if meta.ExpiresAtUnix > 0 {
			expAt := time.Unix(meta.ExpiresAtUnix, 0).UTC()
			user.ExpireSec = max(0, int64(time.Until(expAt).Seconds()))
			user.ExpireTime = expAt.Format(utils.TimeFormatDateTime)
		} else if meta.JWTToken != "" {
			if claims, err := jwt.ParseTokenIgnoreExpiry(meta.JWTToken); err == nil && claims.ExpiresAt != nil {
				user.ExpireSec = max(0, int64(time.Until(claims.ExpiresAt.Time).Seconds()))
				user.ExpireTime = claims.ExpiresAt.Time.UTC().Format(utils.TimeFormatDateTime)
			}
		}
		if userName != "" && !strings.Contains(user.UserName, userName) {
			continue
		}
		rows = append(rows, user)
	}
	for uid := range users {
		tokens, err := registeredAdminTokens(ctx, s.Redis, uid)
		if err != nil {
			return nil, err
		}
		for _, stored := range tokens {
			hash := adminTokenHashFromStored(stored)
			if hash == "" || seen[hash] {
				continue
			}
			valid, err := s.validOnlineDigest(ctx, uid, stored, 0, 0)
			if err != nil {
				return nil, err
			}
			if !valid {
				continue
			}
			name, err := s.Redis.Get(ctx, AdminName(uid)).Result()
			if err != nil && err != redis.Nil {
				return nil, err
			}
			user := ResOnlineUser{TokenID: AdminSessionFingerprintPrefix + strconv.Itoa(uid) + ":" + hash, UserID: uid, UserName: name, TokenHash: hash, CredentialState: "valid", RecordState: "missing", ExpireSec: -1}
			if !strings.HasPrefix(stored, "sha256:") {
				if claims, err := jwt.ParseTokenIgnoreExpiry(stored); err == nil {
					user.SessionID = claims.SID
					if claims.ExpiresAt != nil {
						user.ExpireSec = max(0, int64(time.Until(claims.ExpiresAt.Time).Seconds()))
						user.ExpireTime = claims.ExpiresAt.Time.UTC().Format(utils.TimeFormatDateTime)
					}
				}
			}
			if ipaddr != "" || userName != "" && !strings.Contains(name, userName) {
				continue
			}
			rows = append(rows, user)
			seen[hash] = true
		}
	}

	if rows == nil {
		rows = []ResOnlineUser{}
	}
	return &OnlineListResult{Rows: rows, Total: len(rows)}, nil
}

func (s *OnlineService) validOnlineDigest(ctx context.Context, uid int, storedOrDigest string, pv int, expiresAtUnix int64) (bool, error) {
	if expiresAtUnix > 0 && time.Now().Unix() > expiresAtUnix {
		return false, nil
	}
	if !strings.HasPrefix(storedOrDigest, "sha256:") {
		claims, err := jwt.ParseToken(storedOrDigest)
		if err != nil || claims.UserID != uid || claims.Type != "" {
			return false, nil
		}
		pv = claims.PV
	}
	digest := AdminTokenDigest(storedOrDigest)
	member, err := s.Redis.SIsMember(ctx, AdminTokens(uid), digest).Result()
	if err != nil {
		return false, err
	}
	if !member {
		single, err := s.Redis.Get(ctx, AdminToken(uid)).Result()
		if err != nil && err != redis.Nil {
			return false, err
		}
		if single != digest {
			return false, nil
		}
	}
	version, err := s.Redis.Get(ctx, AdminVersion(uid)).Result()
	if err != nil && err != redis.Nil {
		return false, err
	}
	curPV, parseErr := strconv.Atoi(version)
	if parseErr != nil {
		return false, nil
	}
	if pv > 0 && curPV != pv {
		return false, nil
	}
	return true, nil
}

// ForceLogout 强退用户
func (s *OnlineService) ForceLogout(tokenKey string) error {
	ctx := context.Background()
	if strings.HasPrefix(tokenKey, AdminSessionFingerprintPrefix) {
		parts := strings.Split(strings.TrimPrefix(tokenKey, AdminSessionFingerprintPrefix), ":")
		if len(parts) != 2 || len(parts[1]) != 64 {
			return fmt.Errorf("会话指纹无效")
		}
		uid, err := strconv.Atoi(parts[0])
		if err != nil || uid <= 0 {
			return fmt.Errorf("用户标识无效")
		}
		tokens, err := registeredAdminTokens(ctx, s.Redis, uid)
		if err != nil {
			return err
		}
		for _, stored := range tokens {
			if adminTokenHashFromStored(stored) != parts[1] {
				continue
			}
			if err := revokeAdminToken(ctx, s.Redis, uid, stored); err != nil {
				return err
			}
			return publishAdminSessionRevocation(ctx, s.Redis, uid, stored, "force_logout")
		}
		return nil
	}

	if strings.HasPrefix(tokenKey, AdminOnlinePrefix) && strings.Contains(strings.TrimPrefix(tokenKey, AdminOnlinePrefix), ":") {
		parts := strings.Split(strings.TrimPrefix(tokenKey, AdminOnlinePrefix), ":")
		if len(parts) != 2 || parts[1] == "" {
			return fmt.Errorf("在线会话标识无效")
		}
		uid, err := strconv.Atoi(parts[0])
		if err != nil || uid <= 0 {
			return fmt.Errorf("在线会话标识无效")
		}
		val, err := s.Redis.Get(ctx, tokenKey).Result()
		if err != nil && err != redis.Nil {
			return err
		}
		if val != "" {
			var online map[string]interface{}
			if err := json.Unmarshal([]byte(val), &online); err != nil {
				return err
			}
			tokenRef := ""
			if tokenHash, ok := online["tokenHash"].(string); ok && len(tokenHash) == 64 {
				tokenRef = "sha256:" + tokenHash
			} else if jwtToken, ok := online["jwtToken"].(string); ok && jwtToken != "" {
				tokenRef = jwtToken
			}
			if tokenRef != "" {
				if err := revokeAdminToken(ctx, s.Redis, uid, tokenRef); err != nil {
					return err
				}
				// 保留 online 记录直至广播成功,失败重试仍能找到该会话的 token 摘要.
				if err := publishAdminSessionRevocation(ctx, s.Redis, uid, tokenRef, "force_logout"); err != nil {
					return err
				}
			}
		}
		if err := s.Redis.Del(ctx, tokenKey).Err(); err != nil {
			return err
		}
		return unindexAdminSession(ctx, s.Redis, uid, parts[1])
	}

	userIDStr := tokenKey
	if strings.Contains(tokenKey, ":") {
		parts := strings.Split(tokenKey, ":")
		userIDStr = parts[len(parts)-1]
	}
	uid, err := strconv.Atoi(userIDStr)
	if err != nil || uid <= 0 {
		return fmt.Errorf("用户标识无效")
	}

	if err := s.Redis.Del(ctx, AdminToken(uid)).Err(); err != nil {
		return err
	}
	if err := s.Redis.Del(ctx, AdminTokens(uid)).Err(); err != nil {
		return err
	}
	if err := publishAdminSessionRevocation(ctx, s.Redis, uid, "", "force_logout"); err != nil {
		return err
	}
	if err := s.Redis.Del(ctx, AdminOnlinePrefix+strconv.Itoa(uid)).Err(); err != nil {
		return err
	}
	return clearAdminOnlineSessions(ctx, uid)
}
