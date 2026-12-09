package sec_risk

import (
	"time"

	"terax_server/pkg/types"
)

// SecIPList 整站风控黑白名单与自动封禁表
type SecIPList struct {
	ID                   uint64     `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	ListType             string     `gorm:"column:list_type;size:16;not null;default:ban" json:"listType"`
	SubjectType          string     `gorm:"column:subject_type;size:16;not null;default:ip" json:"subjectType"`
	SubjectValue         string     `gorm:"column:subject_value;size:128;not null" json:"subjectValue"`
	Scope                string     `gorm:"column:scope;size:32;not null;default:global" json:"scope"`
	Source               string     `gorm:"column:source;size:32;not null;default:manual" json:"source"`
	Reason               string     `gorm:"column:reason;size:500;not null;default:''" json:"reason"`
	Score                int        `gorm:"column:score;not null;default:0" json:"score"`
	Level                int8       `gorm:"column:level;not null;default:1" json:"level"`
	ExpiresAt            *time.Time `gorm:"column:expires_at;type:datetime(3)" json:"expiresAt"`
	CFSyncStatus         string     `gorm:"column:cf_sync_status;size:24;not null;default:none" json:"cfSyncStatus"`
	CFOperationID        string     `gorm:"column:cf_operation_id;size:64;not null;default:''" json:"cfOperationId"`
	CFOperationKind      string     `gorm:"column:cf_operation_kind;size:16;not null;default:''" json:"cfOperationKind"`
	CFOperationAccountID string     `gorm:"column:cf_operation_account_id;size:64;not null;default:''" json:"-"`
	CFOperationListID    string     `gorm:"column:cf_operation_list_id;size:64;not null;default:''" json:"-"`
	CFItemID             string     `gorm:"column:cf_item_id;size:128;not null;default:''" json:"cfItemId"`
	CFLastError          string     `gorm:"column:cf_last_error;size:500;not null;default:''" json:"cfLastError"`
	CFSyncedAt           *time.Time `gorm:"column:cf_synced_at;type:datetime(3)" json:"cfSyncedAt"`
	Version              uint32     `gorm:"column:version;not null;default:1" json:"version"`
	OperatorID           *int       `gorm:"column:operator_id" json:"operatorId"`
	OperatorName         string     `gorm:"column:operator_name;size:64;not null;default:''" json:"operatorName"`
	CreateTime           time.Time  `gorm:"column:create_time;type:datetime(3);not null" json:"createTime"`
	UpdateTime           time.Time  `gorm:"column:update_time;type:datetime(3);not null" json:"updateTime"`
}

func (SecIPList) TableName() string { return "sec_ip_list" }

// SecPolicyRule 整站风控评分与处置策略规则
type SecPolicyRule struct {
	ID          uint64        `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	Code        string        `gorm:"column:code;size:64;not null;uniqueIndex" json:"code"`
	Name        string        `gorm:"column:name;size:128;not null" json:"name"`
	Category    string        `gorm:"column:category;size:32;not null" json:"category"`
	Mode        string        `gorm:"column:mode;size:16;not null;default:observe" json:"mode"`
	Priority    int           `gorm:"column:priority;not null;default:100" json:"priority"`
	MatchJSON   types.JSONMap `gorm:"column:match_json;type:json" json:"matchJson"`
	ScoreDelta  int           `gorm:"column:score_delta;not null;default:30" json:"scoreDelta"`
	WindowSec   int           `gorm:"column:window_sec;not null;default:60" json:"windowSec"`
	Threshold   int           `gorm:"column:threshold;not null;default:1" json:"threshold"`
	ActionJSON  types.JSONMap `gorm:"column:action_json;type:json" json:"actionJson"`
	Description string        `gorm:"column:description;size:500;not null;default:''" json:"description"`
	Enabled     bool          `gorm:"column:enabled;not null;default:true" json:"enabled"`
	Version     uint32        `gorm:"column:version;not null;default:1" json:"version"`
	CreateTime  time.Time     `gorm:"column:create_time;type:datetime(3);not null" json:"createTime"`
	UpdateTime  time.Time     `gorm:"column:update_time;type:datetime(3);not null" json:"updateTime"`
}

func (SecPolicyRule) TableName() string { return "sec_policy_rule" }

// SecHoneypotRule 5 合 1 智能蜜罐规则
type SecHoneypotRule struct {
	ID           uint64     `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	Name         string     `gorm:"column:name;size:128;not null" json:"name"`
	Kind         string     `gorm:"column:kind;size:24;not null" json:"kind"`
	Pattern      string     `gorm:"column:pattern;size:255;not null" json:"pattern"`
	MatchMode    string     `gorm:"column:match_mode;size:16;not null;default:prefix" json:"matchMode"`
	ResponseMode string     `gorm:"column:response_mode;size:24;not null;default:fake_404" json:"responseMode"`
	Action       string     `gorm:"column:action;size:24;not null;default:instant_ban" json:"action"`
	BanSeconds   int        `gorm:"column:ban_seconds;not null;default:86400" json:"banSeconds"`
	DecoyBody    *string    `gorm:"column:decoy_body;type:mediumtext" json:"decoyBody"`
	Enabled      bool       `gorm:"column:enabled;not null;default:true" json:"enabled"`
	HitCount     uint64     `gorm:"column:hit_count;not null;default:0" json:"hitCount"`
	LastHitAt    *time.Time `gorm:"column:last_hit_at;type:datetime(3)" json:"lastHitAt"`
	CreateTime   time.Time  `gorm:"column:create_time;type:datetime(3);not null" json:"createTime"`
	UpdateTime   time.Time  `gorm:"column:update_time;type:datetime(3);not null" json:"updateTime"`
}

func (SecHoneypotRule) TableName() string { return "sec_honeypot_rule" }

// SecRiskIncident 安全风险事件与资金反欺诈待审工单
type SecRiskIncident struct {
	ID            uint64        `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	DedupKey      string        `gorm:"column:dedup_key;size:160;not null;default:''" json:"dedupKey"`
	SettlementKey *string       `gorm:"column:settlement_key;size:64;uniqueIndex:uk_sec_incident_settlement" json:"settlementKey"`
	Severity      string        `gorm:"column:severity;size:16;not null;default:high" json:"severity"`
	Category      string        `gorm:"column:category;size:40;not null" json:"category"`
	SubjectType   string        `gorm:"column:subject_type;size:24;not null;default:ip" json:"subjectType"`
	SubjectValue  string        `gorm:"column:subject_value;size:160;not null;default:''" json:"subjectValue"`
	Title         string        `gorm:"column:title;size:200;not null" json:"title"`
	Summary       string        `gorm:"column:summary;size:1000;not null;default:''" json:"summary"`
	EvidenceJSON  types.JSONMap `gorm:"column:evidence_json;type:json" json:"evidenceJson"`
	Status        string        `gorm:"column:status;size:24;not null;default:open" json:"status"`
	Occurrences   uint64        `gorm:"column:occurrences;not null;default:1" json:"occurrences"`
	FirstSeenAt   time.Time     `gorm:"column:first_seen_at;type:datetime(3);not null" json:"firstSeenAt"`
	LastSeenAt    time.Time     `gorm:"column:last_seen_at;type:datetime(3);not null" json:"lastSeenAt"`
	HandledBy     *int          `gorm:"column:handled_by" json:"handledBy"`
	HandledName   string        `gorm:"column:handled_name;size:64;not null;default:''" json:"handledName"`
	HandledRemark string        `gorm:"column:handled_remark;size:500;not null;default:''" json:"handledRemark"`
	HandledAt     *time.Time    `gorm:"column:handled_at;type:datetime(3)" json:"handledAt"`
	CreateTime    time.Time     `gorm:"column:create_time;type:datetime(3);not null" json:"createTime"`
	UpdateTime    time.Time     `gorm:"column:update_time;type:datetime(3);not null" json:"updateTime"`
}

func (SecRiskIncident) TableName() string { return "sec_risk_incident" }

// SecConfigRow sec_config KV 表
type SecConfigRow struct {
	ConfigKey   string    `gorm:"column:config_key;size:80;primaryKey" json:"configKey"`
	ConfigValue string    `gorm:"column:config_value;type:mediumtext;not null" json:"configValue"`
	Description string    `gorm:"column:description;size:255;not null;default:''" json:"description"`
	UpdateBy    string    `gorm:"column:update_by;size:64;not null;default:''" json:"updateBy"`
	CreateTime  time.Time `gorm:"column:create_time;type:datetime(3);not null" json:"createTime"`
	UpdateTime  time.Time `gorm:"column:update_time;type:datetime(3);not null" json:"updateTime"`
}

func (SecConfigRow) TableName() string { return "sec_config" }

// SecAuditCheckpoint 异地 WORM 归档批次与每小时哈希锚点
type SecAuditCheckpoint struct {
	ID             uint64     `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	Kind           string     `gorm:"column:kind;size:24;not null;default:batch" json:"kind"`
	StartSeq       uint64     `gorm:"column:start_seq;not null;default:0" json:"startSeq"`
	EndSeq         uint64     `gorm:"column:end_seq;not null;default:0" json:"endSeq"`
	RecordCount    uint32     `gorm:"column:record_count;not null;default:0" json:"recordCount"`
	RootHash       string     `gorm:"column:root_hash;size:64;not null;default:''" json:"rootHash"`
	FileSHA256     string     `gorm:"column:file_sha256;size:64;not null;default:''" json:"fileSha256"`
	ObjectKey      string     `gorm:"column:object_key;size:512;not null;default:''" json:"objectKey"`
	ObjectSize     uint64     `gorm:"column:object_size;not null;default:0" json:"objectSize"`
	ETag           string     `gorm:"column:etag;size:128;not null;default:''" json:"etag"`
	RetentionUntil *time.Time `gorm:"column:retention_until;type:datetime(3)" json:"retentionUntil"`
	Status         string     `gorm:"column:status;size:24;not null;default:shipped" json:"status"`
	ErrorMsg       string     `gorm:"column:error_msg;size:500;not null;default:''" json:"errorMsg"`
	ShippedAt      *time.Time `gorm:"column:shipped_at;type:datetime(3)" json:"shippedAt"`
	VerifiedAt     *time.Time `gorm:"column:verified_at;type:datetime(3)" json:"verifiedAt"`
	CreateTime     time.Time  `gorm:"column:create_time;type:datetime(3);not null" json:"createTime"`
}

func (SecAuditCheckpoint) TableName() string { return "sec_audit_checkpoint" }

// ========== 配置快照结构体 ==========

type EngineConfig struct {
	Enabled              bool     `json:"enabled"`
	DefaultMode          string   `json:"defaultMode"`
	MaxAutoBan5m         int      `json:"maxAutoBan5m"`
	CircuitBreakerActive bool     `json:"circuitBreakerActive"`
	TarpitEnabled        bool     `json:"tarpitEnabled"`
	TarpitMaxConcurrent  int      `json:"tarpitMaxConcurrent"`
	TarpitDurationSec    int      `json:"tarpitDurationSec"`
	RobotsBaitEnabled    bool     `json:"robotsBaitEnabled"`
	HardWhitelistIPs     []string `json:"hardWhitelistIps"`
}

type CFSyncConfig struct {
	Enabled           bool   `json:"enabled"`
	AccountID         string `json:"accountId"`
	APIToken          string `json:"apiToken"`
	ListIDV4          string `json:"listIdV4"`
	ListIDV6          string `json:"listIdV6"`
	MaxListItems      int    `json:"maxListItems"`
	SyncIntervalSec   int    `json:"syncIntervalSec"`
	AutoPushMinBanSec int    `json:"autoPushMinBanSec"`
}

type RustFSWORMConfig struct {
	Enabled          bool   `json:"enabled"`
	Endpoint         string `json:"endpoint"`
	Region           string `json:"region"`
	Bucket           string `json:"bucket"`
	AccessKey        string `json:"accessKey"`
	SecretKey        string `json:"secretKey"`
	UseSSL           bool   `json:"useSSL"`
	RetentionDays    int    `json:"retentionDays"`
	LifecycleDays    int    `json:"lifecycleDays"`
	BatchIntervalSec int    `json:"batchIntervalSec"`
	BatchMaxRows     int    `json:"batchMaxRows"`
	Prefix           string `json:"prefix"`
}

type TurnstileGlobalConfig struct {
	Enabled                    bool     `json:"enabled"`
	SiteKey                    string   `json:"siteKey"`
	SecretKey                  string   `json:"secretKey"`
	AllowedHostnames           []string `json:"allowedHostnames"`
	EnforceAdminLoginFailCount int      `json:"enforceAdminLoginFailCount"`
	ReplayProtectionSec        int      `json:"replayProtectionSec"`
}

type AntifraudConfig struct {
	Enabled              bool `json:"enabled"`
	LedgerBurstWindowMin int  `json:"ledgerBurstWindowMin"`
	LedgerBurstMaxOps    int  `json:"ledgerBurstMaxOps"`
}

// RiskEventRow ClickHouse sec_risk_event_log 写入与查询结构
type RiskEventRow struct {
	EventTime   time.Time `json:"eventTime"`
	EventID     string    `json:"eventId"`
	Runtime     string    `json:"runtime"`
	WorkerID    string    `json:"workerId"`
	Category    string    `json:"category"`
	RuleCode    string    `json:"ruleCode"`
	Mode        string    `json:"mode"`
	Action      string    `json:"action"`
	Severity    string    `json:"severity"`
	ClientIP    string    `json:"clientIp"`
	PeerIP      string    `json:"peerIp"`
	Subnet      string    `json:"subnet"`
	Method      string    `json:"method"`
	RawPath     string    `json:"rawPath"`
	RequestHost string    `json:"requestHost"`
	StatusCode  uint16    `json:"statusCode"`
	ScoreDelta  int32     `json:"scoreDelta"`
	TotalScore  int32     `json:"totalScore"`
	BanSeconds  int32     `json:"banSeconds"`
	UserAgent   string    `json:"userAgent"`
	Detail      string    `json:"detail"`
}

func DefaultEngineConfig() EngineConfig {
	return EngineConfig{
		Enabled:             true,
		DefaultMode:         "hybrid",
		MaxAutoBan5m:        200,
		TarpitEnabled:       true,
		TarpitMaxConcurrent: 150,
		TarpitDurationSec:   12,
		RobotsBaitEnabled:   true,
		HardWhitelistIPs:    []string{"127.0.0.1", "::1"},
	}
}

func DefaultAntifraudConfig() AntifraudConfig {
	return AntifraudConfig{
		Enabled:              true,
		LedgerBurstWindowMin: 5,
		LedgerBurstMaxOps:    8,
	}
}
