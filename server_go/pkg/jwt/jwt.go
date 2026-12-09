package jwt

import (
	"errors"
	"strings"
	"time"

	gojwt "github.com/golang-jwt/jwt/v5"

	"terax_server/config"
)

// Claims 管理员 JWT 载荷。
type Claims struct {
	UserID int    `json:"userId"`
	PV     int    `json:"pv"` // password version
	SID    string `json:"sid,omitempty"`
	Type   string `json:"type,omitempty"` // 管理员令牌必须为空
	gojwt.RegisteredClaims
}

var jwtSecret []byte

// Init 初始化 JWT 签名密钥；禁止空密钥回退至静态弱口令。
func Init(secret string) {
	trimmed := strings.TrimSpace(secret)
	if trimmed == "" {
		panic("jwt: signing secret must not be empty")
	}
	jwtSecret = []byte(trimmed)
}

func GenerateToken(userID, pv int, sessionID string) (string, error) {
	if len(jwtSecret) == 0 {
		return "", errors.New("jwt: signing secret not initialized")
	}
	claims := Claims{
		UserID: userID,
		PV:     pv,
		SID:    sessionID,
		RegisteredClaims: gojwt.RegisteredClaims{
			ExpiresAt: gojwt.NewNumericDate(time.Now().Add(time.Duration(config.C.App.TokenPeriod) * time.Second)),
			IssuedAt:  gojwt.NewNumericDate(time.Now()),
		},
	}
	token := gojwt.NewWithClaims(gojwt.SigningMethodHS256, claims)
	return token.SignedString(jwtSecret)
}

func ParseToken(tokenStr string) (*Claims, error) {
	if len(jwtSecret) == 0 {
		return nil, errors.New("jwt: signing secret not initialized")
	}
	token, err := gojwt.ParseWithClaims(
		tokenStr,
		&Claims{},
		func(t *gojwt.Token) (interface{}, error) {
			return jwtSecret, nil
		},
		gojwt.WithValidMethods([]string{gojwt.SigningMethodHS256.Alg()}),
	)
	if err != nil {
		return nil, err
	}
	if claims, ok := token.Claims.(*Claims); ok && token.Valid {
		return claims, nil
	}
	return nil, gojwt.ErrTokenInvalidClaims
}

// ParseTokenIgnoreExpiry 解析 token 但容忍纯过期错误(用于 logout 清除已过期 token 的服务端状态)
// 仅当错误集合里只有 ErrTokenExpired 时放行,混合了 nbf/iat/签名等其他错误时仍拒绝
func ParseTokenIgnoreExpiry(tokenStr string) (*Claims, error) {
	if len(jwtSecret) == 0 {
		return nil, errors.New("jwt: signing secret not initialized")
	}
	token, err := gojwt.ParseWithClaims(
		tokenStr,
		&Claims{},
		func(t *gojwt.Token) (interface{}, error) {
			return jwtSecret, nil
		},
		gojwt.WithValidMethods([]string{gojwt.SigningMethodHS256.Alg()}),
	)
	if err != nil {
		if !errors.Is(err, gojwt.ErrTokenExpired) {
			return nil, err
		}
		if errors.Is(err, gojwt.ErrTokenNotValidYet) ||
			errors.Is(err, gojwt.ErrTokenUsedBeforeIssued) ||
			errors.Is(err, gojwt.ErrTokenMalformed) ||
			errors.Is(err, gojwt.ErrTokenSignatureInvalid) ||
			errors.Is(err, gojwt.ErrTokenUnverifiable) {
			return nil, err
		}
	}
	if claims, ok := token.Claims.(*Claims); ok {
		return claims, nil
	}
	return nil, gojwt.ErrTokenInvalidClaims
}
