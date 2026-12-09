package base

import "terax_server/pkg/types"

// SysDept 对应 sys_dept
type SysDept struct {
	DeptID       int    `gorm:"column:dept_id;primaryKey;autoIncrement;comment:部门id" json:"deptId"`
	ParentDeptID *int   `gorm:"column:parent_dept_id;comment:父部门ID" json:"parentDeptId,omitempty"`
	ParentID     int    `gorm:"-" json:"parentId"` // 前端契约字段,不映射 DB
	Mpath        string `gorm:"column:mpath;size:255;default:'';not null;comment:树形物化路径(各级祖先ID以点结尾,如 1.3.5.)" json:"mpath,omitempty"`
	DeptName     string `gorm:"column:dept_name;size:50;not null;default:'';comment:部门名称" json:"deptName"`
	OrderNum     int    `gorm:"column:order_num;default:0;not null;comment:显示顺序" json:"orderNum"`
	Leader       string `gorm:"column:leader;size:20;comment:负责人;nullable" json:"leader"`
	Phone        string `gorm:"column:phone;size:11;comment:联系电话;nullable" json:"phone"`
	Email        string `gorm:"column:email;size:50;comment:邮箱;nullable" json:"email"`
	Status       string `gorm:"column:status;type:char(1);default:0;not null;comment:部门状态(0正常 1停用)" json:"status"`
	DelFlag      string `gorm:"column:del_flag;type:char(1);default:0;not null;comment:删除标志(0代表存在 2代表删除)" json:"delFlag"`
	types.SysBaseEntity
}

func (SysDept) TableName() string { return "sys_dept" }

// SysDictType 对应 sys_dict_type
type SysDictType struct {
	DictID   int    `gorm:"column:dict_id;primaryKey;autoIncrement;comment:字典类型ID" json:"dictId"`
	DictName string `gorm:"column:dict_name;size:100;not null;default:'';comment:字典名称" json:"dictName"`
	DictType string `gorm:"column:dict_type;size:100;uniqueIndex:uk_dict_type;not null;default:'';comment:字典类型" json:"dictType"`
	Status   string `gorm:"column:status;type:char(1);default:0;not null;comment:状态(0正常 1停用)" json:"status"`
	types.SysBaseEntity
}

func (SysDictType) TableName() string { return "sys_dict_type" }

// SysDictData 对应 sys_dict_data
type SysDictData struct {
	DictCode   int     `gorm:"column:dict_data;primaryKey;autoIncrement;comment:字典编码" json:"dictCode"`
	DictSort   int     `gorm:"column:dict_sort;default:0;not null;comment:字典排序" json:"dictSort"`
	DictLabel  string  `gorm:"column:dict_label;size:100;not null;default:'';comment:字典标签" json:"dictLabel"`
	DictValue  string  `gorm:"column:dict_value;size:100;not null;default:'';comment:字典键值" json:"dictValue"`
	DictTypeID *int    `gorm:"column:dict_type_dict_id;comment:字典类型ID" json:"dictTypeId,omitempty"`
	DictType   string  `gorm:"-" json:"-"` // 前端契约字段,JOIN 填充或前端传入,不在列表中返回
	CSSClass   *string `gorm:"column:css_class;size:100;comment:样式属性(其他样式扩展)" json:"cssClass"`
	ListClass  string  `gorm:"column:list_class;size:100;comment:表格回显样式;nullable" json:"listClass"`
	IsDefault  string  `gorm:"column:is_default;type:char(1);default:N;not null;comment:是否默认(Y是 N否)" json:"isDefault"`
	Status     string  `gorm:"column:status;type:char(1);default:0;not null;comment:状态(0正常 1停用)" json:"status"`
	types.SysBaseEntity
}

func (SysDictData) TableName() string { return "sys_dict_data" }

// SysConfig 对应 sys_config
type SysConfig struct {
	ConfigID   int    `gorm:"column:config_id;primaryKey;autoIncrement;comment:参数主键" json:"configId"`
	ConfigName string `gorm:"column:config_name;size:100;not null;default:'';comment:参数名称" json:"configName"`
	// DEC_20260725_211820 此列刻意不声明索引:NestJS SysConfig 实体(system.entities.ts)没有任何 @Index,
	// 而 NestJS entity 是 MySQL schema 的唯一权威,Go tag 只是期望态镜像.原先 Go 单方面声明 uniqueIndex,
	// 会让迁移中心稳定产出一条"库里没有,模型要建"的多余 CREATE.若日后确需唯一约束,
	// 必须先在 NestJS entity 加具名 @Index,再把同名索引补到这里--不要只改单端.
	ConfigKey   string `gorm:"column:config_key;size:100;not null;default:'';comment:参数键名" json:"configKey"`
	ConfigValue string `gorm:"column:config_value;size:500;not null;default:'';comment:参数键值" json:"configValue"`
	ConfigType  string `gorm:"column:config_type;type:char(1);default:N;not null;comment:系统内置(Y是 N否)" json:"configType"`
	types.SysBaseEntity
}

func (SysConfig) TableName() string { return "sys_config" }

// SysUiPref 后台用户界面偏好(分页挡位记忆等),对应 sys_ui_pref
// DEC_20260611_160039 分页 pageSize 按位置 key 记忆:登录用户存 DB,匿名用户存前端 localStorage
// DEC_20260611_173100 偏好按域分表:本表仅服务后台 SysUser;relay/contrib 用户偏好在各自 biz 域表
type SysUiPref struct {
	ID         int     `gorm:"column:id;primaryKey;autoIncrement;comment:主键" json:"id"`
	UserID     int     `gorm:"column:user_id;not null;comment:后台用户ID" json:"userId"`
	Pagination *string `gorm:"column:pagination;type:text;comment:分页偏好 JSON({位置key: pageSize})" json:"pagination"`
	types.SysBaseEntity
}

func (SysUiPref) TableName() string { return "sys_ui_pref" }

// SysPost 对应 sys_post
type SysPost struct {
	PostID   int    `gorm:"column:post_id;primaryKey;autoIncrement;comment:岗位ID" json:"postId"`
	PostCode string `gorm:"column:post_code;size:64;not null;comment:岗位编码" json:"postCode"`
	PostName string `gorm:"column:post_name;size:50;not null;comment:岗位名称" json:"postName"`
	PostSort int    `gorm:"column:post_sort;not null;comment:显示顺序" json:"postSort"`
	Status   string `gorm:"column:status;type:char(1);not null;comment:状态(0正常 1停用)" json:"status"`
	types.SysBaseEntity
}

func (SysPost) TableName() string { return "sys_post" }

// SysNotice 对应 sys_notice
type SysNotice struct {
	NoticeID      int    `gorm:"column:notice_id;primaryKey;autoIncrement;comment:公告id" json:"noticeId"`
	NoticeTitle   string `gorm:"column:notice_title;size:50;not null;comment:公告标题" json:"noticeTitle"`
	NoticeType    string `gorm:"column:notice_type;type:char(1);not null;comment:公告类型(1通知 2公告)" json:"noticeType"`
	NoticeContent string `gorm:"column:notice_content;type:longtext;comment:公告内容;nullable" json:"noticeContent"`
	Status        string `gorm:"column:status;type:char(1);default:0;not null;comment:公告状态(0正常 1关闭)" json:"status"`
	types.SysBaseEntity
}

func (SysNotice) TableName() string { return "sys_notice" }

// SysOperLog 对应 mon_oper_log(对齐 NestJS mon_log_oper.entity.ts)
type SysOperLog struct {
	OperID        int    `gorm:"column:oper_id;primaryKey;autoIncrement;comment:日志主键" json:"operId"`
	Title         string `gorm:"column:title;size:50;not null;default:'';comment:模块标题" json:"title"`
	BusinessType  string `gorm:"column:business_type;type:char(1);default:0;not null;comment:业务类型" json:"businessType"`
	Method        string `gorm:"column:method;size:100;not null;default:'';comment:方法名称" json:"method"`
	RequestMethod string `gorm:"column:request_method;size:10;not null;default:'';comment:请求方式" json:"requestMethod"`
	OperatorType  string `gorm:"column:operator_type;type:char(1);default:0;not null;comment:操作类别(0其它 1后台用户 2手机端用户)" json:"operatorType"`
	OperName      string `gorm:"column:oper_name;size:50;not null;default:'';comment:操作人员" json:"operName"`
	DeptName      string `gorm:"column:dept_name;size:50;not null;default:'';comment:部门名称" json:"deptName"`
	OperURL       string `gorm:"column:oper_url;size:255;not null;default:'';comment:请求URL" json:"operUrl"`
	OperIP        string `gorm:"column:oper_ip;size:128;not null;default:'';comment:主机地址" json:"operIp"`
	OperLocation  string `gorm:"column:oper_location;size:255;not null;default:'';comment:操作地点" json:"operLocation"`
	OperParam     string `gorm:"column:oper_param;size:2000;not null;default:'';comment:请求参数" json:"operParam"`
	JSONResult    string `gorm:"column:json_result;size:2000;not null;default:'';comment:返回参数" json:"jsonResult"`
	Status        int    `gorm:"column:status;default:0;not null;comment:操作状态(0正常 1异常)" json:"status"`
	ErrorMsg      string `gorm:"column:error_msg;size:2000;not null;default:'';comment:错误消息" json:"errorMsg"`
	OperTime      string `gorm:"column:oper_time;type:datetime;not null;comment:操作时间" json:"operTime"`
}

func (SysOperLog) TableName() string { return "mon_oper_log" }

// SysLoginLog 对应 mon_logininfor(对齐 NestJS mon_log_logininfor.entity.ts)
type SysLoginLog struct {
	InfoID     int     `gorm:"column:info_id;primaryKey;autoIncrement;comment:访问ID" json:"infoId"`
	UserID     int     `gorm:"column:user_id;type:int;not null;default:0;comment:登录时用户ID,0表示未确认" json:"userId"`
	UserName   string  `gorm:"column:user_name;size:50;not null;default:'';comment:用户账号" json:"userName"`
	UserAgent  *string `gorm:"column:user_agent;type:mediumtext;comment:原始User-Agent,历史未记录为NULL" json:"userAgent"`
	SessionID  string  `gorm:"column:session_id;size:64;not null;default:'';comment:登录会话标识" json:"sessionId"`
	AuthMethod string  `gorm:"column:auth_method;size:16;not null;default:'';comment:认证方式,password或oidc" json:"authMethod"`
	IPAddr     string  `gorm:"column:ipaddr;size:128;not null;default:'';comment:登录IP地址" json:"ipaddr"`
	LoginLoc   string  `gorm:"column:login_location;size:255;not null;default:'';comment:登录地点" json:"loginLocation"`
	Browser    string  `gorm:"column:browser;size:50;not null;default:'';comment:浏览器类型" json:"browser"`
	OS         string  `gorm:"column:os;size:50;not null;default:'';comment:浏览器操作系统类型" json:"os"`
	Status     string  `gorm:"column:status;type:char(1);default:0;not null;comment:登录状态(0成功 1失败)" json:"status"`
	Msg        string  `gorm:"column:msg;size:255;not null;default:'';comment:提示消息" json:"msg"`
	LoginTime  string  `gorm:"column:login_time;type:datetime;not null;comment:访问时间" json:"loginTime"`
	RiskScore  int     `gorm:"column:risk_score;type:tinyint unsigned;default:0;not null;comment:风险评分 0-100" json:"riskScore"`
	RiskDetail string  `gorm:"column:risk_detail;size:255;default:'';not null;comment:风险明细 JSON" json:"riskDetail"`
}

func (SysLoginLog) TableName() string { return "mon_logininfor" }
