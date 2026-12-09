package config

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/spf13/viper"
	secretvault "terax_server/internal/kit/secret_vault"
)

// ConfigVaultDomain 为配置文件及 .env.local 密文字段使用的独立加密域。
const ConfigVaultDomain = "terax.config.v1"

// Config 为 TeraX 全局部署期配置；各业务域私有配置请通过 RegisterSection 按域声明，禁止不断向根结构堆砌业务字段。
type Config struct {
	App        AppConfig        `mapstructure:"app"`
	DB         DBConfig         `mapstructure:"db"`
	Redis      RedisConfig      `mapstructure:"redis"`
	ClickHouse ClickHouseConfig `mapstructure:"clickhouse"`
	Log        LogConfig        `mapstructure:"log"`
	Public     PublicConfig     `mapstructure:"public"`
	Monitor    MonitorConfig    `mapstructure:"monitor"`
	Turnstile  TurnstileConfig  `mapstructure:"turnstile"`
	LockWatch  LockWatchConfig  `mapstructure:"lock_watch"`
	Snapshot   SnapshotConfig   `mapstructure:"snapshot"`
	Media      MediaConfig      `mapstructure:"media"`
}

type AppConfig struct {
	Env                    string   `mapstructure:"env"`
	Host                   string   `mapstructure:"host"`
	Port                   int      `mapstructure:"port"`
	APIPrefix              string   `mapstructure:"api_prefix"`
	BizTimezone            string   `mapstructure:"biz_timezone"`
	IsDemoEnv              bool     `mapstructure:"is_demo_env"`
	IsOpenDoc              bool     `mapstructure:"is_open_doc"`
	TokenPeriod            int      `mapstructure:"token_period"`
	DisableCron            bool     `mapstructure:"disable_cron"`
	JwtSecret              string   `mapstructure:"jwt_secret"`
	StreamDrainTimeout     int      `mapstructure:"stream_drain_timeout"`
	UploadPath             string   `mapstructure:"upload_path"`
	EnableServerTiming     bool     `mapstructure:"enable_server_timing"`
	MonDiagPublicEnabled   bool     `mapstructure:"mon_diag_public_enabled"`
	TrustedProxies         []string `mapstructure:"trusted_proxies"`
	TrustCloudflareProxies bool     `mapstructure:"trust_cloudflare_proxies"`
	CORSAllowedOrigins     []string `mapstructure:"cors_allowed_origins"`
}

func (a AppConfig) IsProduction() bool {
	return strings.EqualFold(a.Env, "production")
}

// ListenAddr 返回 HTTP 监听地址；生产环境未显式配置 host 时默认仅绑定 127.0.0.1（防绕过反代直打源站）。
func (a AppConfig) ListenAddr() string {
	host := strings.TrimSpace(a.Host)
	if host == "" && a.IsProduction() {
		host = "127.0.0.1"
	}
	return net.JoinHostPort(host, strconv.Itoa(a.Port))
}

type DBConfig struct {
	Compress          bool   `mapstructure:"compress"`
	Host              string `mapstructure:"host"`
	Port              int    `mapstructure:"port"`
	Database          string `mapstructure:"database"`
	User              string `mapstructure:"user"`
	Password          string `mapstructure:"password"`
	MaxIdleConns      int    `mapstructure:"max_idle_conns"`
	MaxOpenConns      int    `mapstructure:"max_open_conns"`
	PeerReservedConns int    `mapstructure:"peer_reserved_conns"`
	LogMode           bool   `mapstructure:"log_mode"`
}

// DSN 返回运行态主数据库连接串（严禁启用 multiStatements，缩小 SQL 堆叠注入面）。
func (d DBConfig) DSN() string {
	dsn := fmt.Sprintf("%s:%s@tcp(%s:%d)/%s?charset=utf8mb4&parseTime=True&loc=UTC",
		d.User, d.Password, d.Host, d.Port, d.Database)
	if d.Compress {
		dsn += "&compress=true"
	}
	return dsn
}

// MigrationDSN 仅供启动期/离线迁移工具短连接使用（执行多语句嵌入式 SQL 迁移文件后立即关闭）。
func (d DBConfig) MigrationDSN() string {
	return d.DSN() + "&multiStatements=true"
}

type RedisConfig struct {
	Host         string `mapstructure:"host"`
	Port         int    `mapstructure:"port"`
	DB           int    `mapstructure:"db"`
	Password     string `mapstructure:"password"`
	PoolSize     int    `mapstructure:"pool_size"`
	MinIdleConns int    `mapstructure:"min_idle_conns"`
}

type ClickHouseConfig struct {
	DSN string `mapstructure:"dsn"`
}

type LogConfig struct {
	Level string `mapstructure:"level"`
	// Mode 日志模式: compact(简约: 网络请求<=3行, 高频轮询200不打body) | verbose(详细: 完整多行HTTP与2000字入站body)
	// 留空时向下兼容旧配置: 若 http_log_style=compact 则视为 compact, 否则按 verbose 处理
	Mode           string `mapstructure:"mode"`
	HttpLogStyle   string `mapstructure:"http_log_style"`
	GinDebugRoutes bool   `mapstructure:"gin_debug_routes"`
}

type PublicConfig struct {
	Domain          string `mapstructure:"domain"`
	PublicAPIPrefix string `mapstructure:"public_api_prefix"`
}

func (p PublicConfig) GetPublicAPIPrefix() string {
	if p.PublicAPIPrefix != "" {
		return p.PublicAPIPrefix
	}
	return C.App.APIPrefix
}

type MonitorConfig struct {
	Cron string `mapstructure:"cron"`
}

type TurnstileConfig struct {
	SiteKey   string `mapstructure:"site_key"`
	SecretKey string `mapstructure:"secret_key"`
}

type LockWatchConfig struct {
	ProbeIntervalSec   int    `mapstructure:"probe_interval_sec"`
	StallWarnSec       int    `mapstructure:"stall_warn_sec"`
	DumpAfterSec       int    `mapstructure:"dump_after_sec"`
	DumpMinIntervalSec int    `mapstructure:"dump_min_interval_sec"`
	ExitAfterSec       int    `mapstructure:"exit_after_sec"`
	DumpDir            string `mapstructure:"dump_dir"`
	SlowWaitWarnMs     int    `mapstructure:"slow_wait_warn_ms"`
	LongHoldWarnMs     int    `mapstructure:"long_hold_warn_ms"`
}

type SnapshotConfig struct {
	OutputDir             string `mapstructure:"output_dir"`
	PublicDownloadEnabled bool   `mapstructure:"public_download_enabled"`
	ClientToken           string `mapstructure:"client_token"`
	SigningSecret         string `mapstructure:"signing_secret"`
}

type MediaConfig struct {
	Driver            string `mapstructure:"driver"`
	Endpoint          string `mapstructure:"endpoint"`
	PublicBaseURL     string `mapstructure:"public_base_url"`
	Bucket            string `mapstructure:"bucket"`
	Region            string `mapstructure:"region"`
	AccessKey         string `mapstructure:"access_key"`
	SecretKey         string `mapstructure:"secret_key"`
	UseSSL            bool   `mapstructure:"use_ssl"`
	LocalDir          string `mapstructure:"local_dir"`
	LocalPublicPrefix string `mapstructure:"local_public_prefix"`
}

var (
	C        Config
	BuildTag = "development"

	sectionMu sync.RWMutex
	sections  = make(map[string]any)
)

// RegisterSection 允许各垂直模块按需声明专属配置节（位于 yaml 的 modules.<name> 下），避免中心 Config 巨石化。
func RegisterSection(name string, target any) {
	sectionMu.Lock()
	defer sectionMu.Unlock()
	sections[name] = target
	if viper.IsSet("modules." + name) {
		_ = viper.UnmarshalKey("modules."+name, target)
	}
}

func AppInstanceID() string {
	if v := strings.TrimSpace(os.Getenv("GO_APP_INSTANCE")); v != "" {
		return v
	}
	return "0"
}

func AppPortOverride() int {
	parsed, err := strconv.Atoi(os.Getenv("APP_PORT"))
	if err != nil || parsed <= 0 {
		return 0
	}
	return parsed
}

func SecAuditHMACKey() string {
	if v := strings.TrimSpace(os.Getenv("SEC_AUDIT_HMAC_KEY")); v != "" {
		if secretvault.IsProtected(v) {
			plain, err := secretvault.UnprotectWithDomain(v, ConfigVaultDomain)
			if err != nil {
				panic(fmt.Sprintf("decrypt SEC_AUDIT_HMAC_KEY failed: %v", err))
			}
			return plain
		}
		return v
	}
	// 未单独配置 SEC_AUDIT_HMAC_KEY 时，使用域分离 HMAC-SHA256 派生独立子密钥（不直接裸拼接 JWT 密钥）
	mac := hmac.New(sha256.New, []byte("terax.sec_audit_chain.kdf.v1"))
	mac.Write([]byte(C.App.JwtSecret))
	return hex.EncodeToString(mac.Sum(nil))
}

// SecAuditLegacyHMACKey 返回升级前基于 JWT 密钥裸拼接的旧版默认审计链密钥，仅供存量审计链只读验签兼容使用。
// 若已显式配置 SEC_AUDIT_HMAC_KEY，返回空字符串（不启用旧默认派生兼容）。
func SecAuditLegacyHMACKey() string {
	if strings.TrimSpace(os.Getenv("SEC_AUDIT_HMAC_KEY")) != "" || C.App.JwtSecret == "" {
		return ""
	}
	return "terax_sec_audit_chain:" + C.App.JwtSecret
}

// SecAuditHMACVerifyKeys 返回验签候选密钥列表（主密钥优先，未显式配置 SEC_AUDIT_HMAC_KEY 时附带历史兼容派生键）。
func SecAuditHMACVerifyKeys() []string {
	primary := SecAuditHMACKey()
	legacy := SecAuditLegacyHMACKey()
	if legacy == "" || legacy == primary {
		return []string{primary}
	}
	return []string{primary, legacy}
}

// Load 加载配置，优先级从高到低：
// 系统环境变量 > .env.<env>.local > .env.local > config.<env>.local.yaml > config.<env>.yaml > 内置默认值。
// 敏感字段若带金库密文前缀（dpapi:v1: / local:v2: / vault:v1:），自动解密到内存。
func Load(envOverride ...string) {
	env := ""
	if len(envOverride) > 0 && strings.TrimSpace(envOverride[0]) != "" {
		env = strings.TrimSpace(envOverride[0])
	}
	if env == "" {
		env = strings.TrimSpace(os.Getenv("APP_ENV"))
	}
	if env == "" {
		env = "development"
	}

	// 先加载已 gitignore 的 .env.local / .env.<env>.local（绝不覆盖进程既有系统环境变量）
	loadDotEnvFiles(env)

	viper.Reset()
	viper.SetDefault("app.env", env)
	viper.SetDefault("app.host", "")
	viper.SetDefault("app.port", 9811)
	viper.SetDefault("app.api_prefix", "/api")
	viper.SetDefault("app.biz_timezone", "Asia/Shanghai")
	viper.SetDefault("app.token_period", 2592000)
	_ = viper.BindEnv("app.host", "APP_HOST")
	_ = viper.BindEnv("app.jwt_secret", "APP_JWT_SECRET")
	_ = viper.BindEnv("app.mon_diag_public_enabled", "MON_DIAG_PUBLIC_ENABLED")
	_ = viper.BindEnv("app.trust_cloudflare_proxies", "APP_TRUST_CLOUDFLARE_PROXIES")
	viper.SetDefault("app.upload_path", "../server_data/shared/uploads")
	viper.SetDefault("snapshot.output_dir", "../server_data/shared/snapshots")
	viper.SetDefault("snapshot.public_download_enabled", false)
	_ = viper.BindEnv("snapshot.public_download_enabled", "SNAPSHOT_PUBLIC_DOWNLOAD_ENABLED")
	_ = viper.BindEnv("snapshot.client_token", "SNAPSHOT_CLIENT_TOKEN")
	_ = viper.BindEnv("snapshot.signing_secret", "SNAPSHOT_SIGNING_SECRET")
	viper.SetDefault("db.host", "127.0.0.1")
	viper.SetDefault("db.port", 33406)
	viper.SetDefault("db.database", "terax_dev")
	viper.SetDefault("db.user", "root")
	viper.SetDefault("db.password", "root")
	viper.SetDefault("db.max_idle_conns", 10)
	viper.SetDefault("db.max_open_conns", 100)
	viper.SetDefault("redis.host", "127.0.0.1")
	viper.SetDefault("redis.port", 26479)
	viper.SetDefault("redis.db", 0)
	viper.SetDefault("log.level", "info")
	viper.SetDefault("log.http_log_style", "bordered")
	_ = viper.BindEnv("log.level", "LOG_LEVEL")
	_ = viper.BindEnv("log.mode", "LOG_MODE")
	_ = viper.BindEnv("log.http_log_style", "HTTP_LOG_STYLE")
	viper.SetDefault("media.driver", "local")
	viper.SetDefault("media.region", "us-east-1")
	viper.SetDefault("media.use_ssl", true)
	viper.SetDefault("media.local_dir", "../server_data/shared/uploads/terax-media")
	viper.SetDefault("media.local_public_prefix", "/upload/terax-media")

	viper.SetConfigName("config." + env)
	viper.SetConfigType("yaml")
	viper.AddConfigPath("./config")
	viper.AddConfigPath(".")
	viper.AddConfigPath("../config")
	viper.AddConfigPath("../../config")

	if err := viper.ReadInConfig(); err != nil {
		if _, notFound := err.(viper.ConfigFileNotFoundError); !notFound {
			panic(fmt.Sprintf("read config failed: %v", err))
		}
	}
	baseConfigPath := viper.ConfigFileUsed()
	viper.SetConfigName("config." + env + ".local")
	if err := viper.MergeInConfig(); err != nil {
		if _, notFound := err.(viper.ConfigFileNotFoundError); !notFound {
			panic(fmt.Sprintf("merge local config failed: %v", err))
		}
	}
	C = Config{}
	if err := viper.Unmarshal(&C); err != nil {
		panic(fmt.Sprintf("unmarshal config failed: %v", err))
	}
	if C.App.Env == "" {
		C.App.Env = env
	}
	applyEnvOverrides(&C)
	unwrapConfigSecrets(&C)
	configDir := "./config"
	if baseConfigPath != "" {
		configDir = filepath.Dir(baseConfigPath)
	}
	secret, err := resolveJWTSecret(env, C.App.Env, C.App.JwtSecret, filepath.Join(configDir, "jwt_secret.local"))
	if err != nil {
		panic(fmt.Sprintf("JWT configuration failed: %v", err))
	}
	C.App.JwtSecret = secret
	if err := validateProductionSecrets(env, &C); err != nil {
		panic(fmt.Sprintf("production secret validation failed: %v", err))
	}
	if p := AppPortOverride(); p > 0 {
		C.App.Port = p
	}

	sectionMu.RLock()
	for name, target := range sections {
		if viper.IsSet("modules." + name) {
			_ = viper.UnmarshalKey("modules."+name, target)
		}
	}
	sectionMu.RUnlock()
}

func applyEnvOverrides(cfg *Config) {
	if v := strings.TrimSpace(os.Getenv("APP_HOST")); v != "" {
		cfg.App.Host = v
	}
	if v := strings.TrimSpace(os.Getenv("APP_JWT_SECRET")); v != "" {
		cfg.App.JwtSecret = v
	}
	if v := strings.TrimSpace(os.Getenv("MON_DIAG_PUBLIC_ENABLED")); v != "" {
		if b, err := strconv.ParseBool(v); err == nil {
			cfg.App.MonDiagPublicEnabled = b
		}
	}
	if v := strings.TrimSpace(os.Getenv("APP_TRUST_CLOUDFLARE_PROXIES")); v != "" {
		if b, err := strconv.ParseBool(v); err == nil {
			cfg.App.TrustCloudflareProxies = b
		}
	}
	if v := strings.TrimSpace(os.Getenv("APP_TRUSTED_PROXIES")); v != "" {
		cfg.App.TrustedProxies = splitCSVList(v)
	}
	if v := strings.TrimSpace(os.Getenv("APP_CORS_ALLOWED_ORIGINS")); v != "" {
		cfg.App.CORSAllowedOrigins = splitCSVList(v)
	}
	if v := strings.TrimSpace(os.Getenv("DB_HOST")); v != "" {
		cfg.DB.Host = v
	}
	if v := strings.TrimSpace(os.Getenv("DB_PORT")); v != "" {
		if p, err := strconv.Atoi(v); err == nil && p > 0 {
			cfg.DB.Port = p
		}
	}
	if v := strings.TrimSpace(os.Getenv("DB_DATABASE")); v != "" {
		cfg.DB.Database = v
	}
	if v := strings.TrimSpace(os.Getenv("DB_USER")); v != "" {
		cfg.DB.User = v
	}
	if v := strings.TrimSpace(os.Getenv("DB_PASSWORD")); v != "" {
		cfg.DB.Password = v
	}
	if v := strings.TrimSpace(os.Getenv("REDIS_HOST")); v != "" {
		cfg.Redis.Host = v
	}
	if v := strings.TrimSpace(os.Getenv("REDIS_PORT")); v != "" {
		if p, err := strconv.Atoi(v); err == nil && p > 0 {
			cfg.Redis.Port = p
		}
	}
	if v := strings.TrimSpace(os.Getenv("REDIS_DB")); v != "" {
		if db, err := strconv.Atoi(v); err == nil && db >= 0 {
			cfg.Redis.DB = db
		}
	}
	if v := strings.TrimSpace(os.Getenv("REDIS_PASSWORD")); v != "" {
		cfg.Redis.Password = v
	}
	if v := strings.TrimSpace(os.Getenv("CLICKHOUSE_DSN")); v != "" {
		cfg.ClickHouse.DSN = v
	}
	if v := strings.TrimSpace(os.Getenv("TURNSTILE_SITE_KEY")); v != "" {
		cfg.Turnstile.SiteKey = v
	}
	if v := strings.TrimSpace(os.Getenv("TURNSTILE_SECRET_KEY")); v != "" {
		cfg.Turnstile.SecretKey = v
	}
	if v := strings.TrimSpace(os.Getenv("MEDIA_DRIVER")); v != "" {
		cfg.Media.Driver = v
	}
	if v := strings.TrimSpace(os.Getenv("MEDIA_ENDPOINT")); v != "" {
		cfg.Media.Endpoint = v
	}
	if v := strings.TrimSpace(os.Getenv("MEDIA_PUBLIC_BASE_URL")); v != "" {
		cfg.Media.PublicBaseURL = v
	}
	if v := strings.TrimSpace(os.Getenv("MEDIA_BUCKET")); v != "" {
		cfg.Media.Bucket = v
	}
	if v := strings.TrimSpace(os.Getenv("MEDIA_REGION")); v != "" {
		cfg.Media.Region = v
	}
	if v := strings.TrimSpace(os.Getenv("MEDIA_ACCESS_KEY")); v != "" {
		cfg.Media.AccessKey = v
	}
	if v := strings.TrimSpace(os.Getenv("MEDIA_SECRET_KEY")); v != "" {
		cfg.Media.SecretKey = v
	}
	if v := strings.TrimSpace(os.Getenv("MEDIA_USE_SSL")); v != "" {
		if b, err := strconv.ParseBool(v); err == nil {
			cfg.Media.UseSSL = b
		}
	}
}

func unwrapConfigSecrets(cfg *Config) {
	fields := []struct {
		name string
		ptr  *string
	}{
		{"app.jwt_secret", &cfg.App.JwtSecret},
		{"db.password", &cfg.DB.Password},
		{"redis.password", &cfg.Redis.Password},
		{"clickhouse.dsn", &cfg.ClickHouse.DSN},
		{"turnstile.secret_key", &cfg.Turnstile.SecretKey},
		{"snapshot.client_token", &cfg.Snapshot.ClientToken},
		{"snapshot.signing_secret", &cfg.Snapshot.SigningSecret},
		{"media.access_key", &cfg.Media.AccessKey},
		{"media.secret_key", &cfg.Media.SecretKey},
	}
	for _, f := range fields {
		v := strings.TrimSpace(*f.ptr)
		if !secretvault.IsProtected(v) {
			continue
		}
		plain, err := secretvault.UnprotectWithDomain(v, ConfigVaultDomain)
		if err != nil {
			panic(fmt.Sprintf("decrypt config secret %s failed: %v", f.name, err))
		}
		*f.ptr = plain
	}
}

func splitCSVList(raw string) []string {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func isPlaceholderSecretValue(v string) bool {
	lower := strings.ToLower(strings.TrimSpace(v))
	if lower == "" {
		return false
	}
	return strings.Contains(lower, "change_me") || strings.Contains(lower, "replace_me") || lower == "your_secret_here"
}

func validateProductionSecrets(loadEnv string, cfg *Config) error {
	if !strings.EqualFold(loadEnv, "production") && !cfg.App.IsProduction() {
		return nil
	}
	if isPlaceholderSecretValue(cfg.DB.Password) || strings.EqualFold(strings.TrimSpace(cfg.DB.Password), "root") || strings.TrimSpace(cfg.DB.Password) == "" {
		return fmt.Errorf("db.password cannot be empty, 'root', or placeholder in production")
	}
	if isPlaceholderSecretValue(cfg.Redis.Password) {
		return fmt.Errorf("redis.password cannot use placeholder value in production")
	}
	if isPlaceholderSecretValue(cfg.ClickHouse.DSN) {
		return fmt.Errorf("clickhouse.dsn cannot use placeholder value in production")
	}
	if !strings.EqualFold(strings.TrimSpace(cfg.Media.Driver), "local") && strings.TrimSpace(cfg.Media.Driver) != "" {
		if isPlaceholderSecretValue(cfg.Media.AccessKey) || isPlaceholderSecretValue(cfg.Media.SecretKey) {
			return fmt.Errorf("media credentials cannot use placeholder values in production")
		}
	}
	return nil
}
