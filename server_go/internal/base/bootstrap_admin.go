package base

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	"terax_server/config"
	"terax_server/pkg/logger"
	"terax_server/pkg/types"
	"terax_server/pkg/utils"
)

// knownInsecureDefaultAdminHash 历史上公开文档/模板中广泛传播的默认 bcrypt 哈希（admin123），生产环境禁止保留。
const knownInsecureDefaultAdminHash = "$2a$10$7JB720yubVSZvUI0rEqK/.VqGOZTH.ulu33dHOiBE8ByOhJIrdAu2"

const (
	EnvBootstrapAdminPassword = "BOOTSTRAP_ADMIN_PASSWORD"
	EnvAllowWeakDevAdmin      = "TERAX_ALLOW_WEAK_DEV_ADMIN"
)

// EnsureBootstrapAdmin 确保系统存在初始超级管理员账号，并阻断生产环境保留公开弱默认口令。
// - 若 admin 账号尚不存在：优先读取 BOOTSTRAP_ADMIN_PASSWORD（至少 12 位）；未设置时使用 crypto/rand 生成一次性强口令，
//   并在 stderr 与 0600 一次性引导文件中提示首次登录密码（仅打印一次，严禁写死 admin123）。
// - 若 admin 账号已存在且在 production 环境下仍命中公开默认口令 admin123，直接返回错误拒绝启动。
func EnsureBootstrapAdmin(db *gorm.DB, env string) error {
	if db == nil {
		return nil
	}
	isProd := strings.EqualFold(strings.TrimSpace(env), "production") || config.C.App.IsProduction()

	var existing SysUser
	err := db.Where("user_name = ? AND del_flag = '0'", "admin").First(&existing).Error
	if err == nil {
		if isProd {
			weakMatched, _ := utils.CheckPasswordDual("admin123", existing.Salt, existing.Password)
			if existing.Password == knownInsecureDefaultAdminHash ||
				bcrypt.CompareHashAndPassword([]byte(existing.Password), []byte("admin123")) == nil ||
				weakMatched {
				return errors.New("security block: production admin account still uses known weak default password; rotate password before starting")
			}
		}
		return nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return fmt.Errorf("bootstrap admin lookup: %w", err)
	}

	rawPassword := strings.TrimSpace(os.Getenv(EnvBootstrapAdminPassword))
	generated := false
	if rawPassword != "" {
		if isProd && (len(rawPassword) < 12 || strings.EqualFold(rawPassword, "admin123") || strings.Contains(strings.ToLower(rawPassword), "change_me")) {
			return errors.New("security block: BOOTSTRAP_ADMIN_PASSWORD must be at least 12 characters and non-default in production")
		}
	} else {
		var genErr error
		rawPassword, genErr = generateStrongBootstrapPassword(20)
		if genErr != nil {
			return fmt.Errorf("generate bootstrap admin password: %w", genErr)
		}
		generated = true
	}

	hash, err := utils.HashBcrypt(rawPassword)
	if err != nil {
		return fmt.Errorf("hash bootstrap admin password: %w", err)
	}

	deptID := 100
	now := time.Now().UTC()
	adminUser := SysUser{
		UserID:            1,
		UserName:          "admin",
		NickName:          "TeraX 管理员",
		UserType:          "00",
		Email:             "admin@terax.example",
		Phonenumber:       "",
		Sex:               "0",
		Avatar:            "",
		Password:          hash,
		Salt:              "",
		Status:            "0",
		DelFlag:           "0",
		DeptID:            &deptID,
		CreateBy:          "system",
		CreateTime:        types.FlexTime{Time: now},
		UpdateBy:          "system",
		UpdateTime:        types.FlexTime{Time: now},
		Remark:            "系统引导初始化超级管理员",
		AllowMultiSession: 1,
	}

	if err := db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&adminUser).Error; err != nil {
			return err
		}
		return tx.Exec("INSERT IGNORE INTO `sys_user_role` (`user_id`,`role_id`) VALUES (?, 1)", adminUser.UserID).Error
	}); err != nil {
		return fmt.Errorf("create bootstrap admin: %w", err)
	}

	if generated {
		notePath := writeBootstrapCredentialNotice(rawPassword)
		if notePath != "" {
			logger.L.Warnf("[Bootstrap] 已创建初始超级管理员账号 admin；一次性随机口令已写入权限 0600 文件 %s（首次登录后请立即修改密码并删除该文件）", notePath)
		} else {
			fmt.Fprintf(os.Stderr, "\n[TeraX Bootstrap] Initial admin account created. Username: admin | One-time password: %s (change immediately after first login)\n\n", rawPassword)
		}
	} else {
		logger.L.Infof("[Bootstrap] 已按 %s 初始化超级管理员账号 admin", EnvBootstrapAdminPassword)
	}
	return nil
}

func generateStrongBootstrapPassword(numBytes int) (string, error) {
	if numBytes < 16 {
		numBytes = 16
	}
	buf := make([]byte, numBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func writeBootstrapCredentialNotice(password string) string {
	dir := filepath.Join(".", "logs")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return ""
	}
	target := filepath.Join(dir, "bootstrap_admin_once.txt")
	content := fmt.Sprintf("TeraX Initial Admin Credentials (UTC %s)\nusername=admin\npassword=%s\n# Change password immediately after first login and delete this file.\n",
		time.Now().UTC().Format(time.RFC3339), password)
	if err := os.WriteFile(target, []byte(content), 0o600); err != nil {
		return ""
	}
	return target
}
