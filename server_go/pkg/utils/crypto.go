package utils

import (
	"crypto/md5"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"strings"

	"golang.org/x/crypto/bcrypt"
)

// MD5 与 NestJS SharedService.md5() 一致
func MD5(s string) string {
	h := md5.New()
	h.Write([]byte(s))
	return hex.EncodeToString(h.Sum(nil))
}

// Sha256Hex sha256 十六进制小写(对齐 NestJS createHash('sha256').update(s).digest('hex'))
func Sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// RandomHex crypto/rand 生成 nBytes 字节并转 hex(长度 2*nBytes),对齐 NestJS randomBytes(n).toString('hex');
// crypto/rand 读失败在现代 Go 运行时不会返回错误,与存量调用方一致不处理
func RandomHex(nBytes int) string {
	b := make([]byte, nBytes)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// RandomHexE crypto/rand 生成 nBytes 字节并转 hex(长度 2*nBytes),返回底层错误供严格路径校验
func RandomHexE(nBytes int) (string, error) {
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// PKCS7Pad 按 blockSize 对字节切片执行 PKCS#7 填充
func PKCS7Pad(data []byte, blockSize int) []byte {
	pad := blockSize - len(data)%blockSize
	out := make([]byte, len(data)+pad)
	copy(out, data)
	for i := len(data); i < len(out); i++ {
		out[i] = byte(pad)
	}
	return out
}

// CheckPasswordDual 双模式密码校验: bcrypt 优先,MD5 兜底
// 返回 ok=是否匹配, isMD5=是否走的 MD5 路径(用于自动迁移)
func CheckPasswordDual(password, salt, hashed string) (ok bool, isMD5 bool) {
	if strings.HasPrefix(hashed, "$2") {
		// bcrypt 模式(salt 不参与)
		err := bcrypt.CompareHashAndPassword([]byte(hashed), []byte(password))
		return err == nil, false
	}
	// MD5 模式
	return MD5(password+salt) == hashed, true
}

// HashBcrypt 生成 bcrypt 哈希
func HashBcrypt(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(hash), err
}
