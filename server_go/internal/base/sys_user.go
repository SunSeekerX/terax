package base

import (
	"terax_server/pkg/types"
	"time"
)

// SysUser 对应 sys_user
type SysUser struct {
	UserID            int        `gorm:"column:user_id;primaryKey;autoIncrement;comment:用户ID" json:"userId"`
	DeptID            *int       `gorm:"column:dept_dept_id;comment:部门ID" json:"deptId"`
	UserName          string     `gorm:"column:user_name;size:30;not null;comment:用户账号" json:"userName"`
	NickName          string     `gorm:"column:nick_name;size:30;not null;comment:用户昵称" json:"nickName"`
	UserType          string     `gorm:"column:user_type;size:2;default:00;not null;comment:用户类型(00系统用户)" json:"userType"`
	Email             string     `gorm:"column:email;size:50;comment:用户邮箱;nullable" json:"email"`
	Phonenumber       string     `gorm:"column:phonenumber;size:11;comment:手机号码;nullable" json:"phonenumber"`
	Sex               string     `gorm:"column:sex;type:char(1);default:0;not null;comment:用户性别(0男 1女 2未知)" json:"sex"`
	Avatar            string     `gorm:"column:avatar;size:100;not null;default:'';comment:头像地址" json:"avatar"`
	Password          string     `gorm:"column:password;size:100;not null;default:'';comment:密码" json:"-"`
	Salt              string     `gorm:"column:salt;size:100;not null;default:'';comment:盐加密" json:"-"`
	Status            string     `gorm:"column:status;type:char(1);default:0;not null;comment:帐号状态(0正常 1停用)" json:"status"`
	DelFlag           string     `gorm:"column:del_flag;type:char(1);default:0;not null;comment:删除标志(0代表存在 2代表删除)" json:"delFlag"`
	LoginIP           string     `gorm:"column:login_ip;size:128;not null;default:'';comment:最后登录IP" json:"loginIp"`
	LoginDate         *time.Time `gorm:"column:login_date;comment:最后登录时间" json:"loginDate"`
	AllowMultiSession int        `gorm:"column:allow_multi_session;default:0;not null;comment:允许多会话登录(0否 1是)" json:"allowMultiSession"`
	DeptDeptName      string     `gorm:"column:dept_dept_name;->;-:migration" json:"-"`
	Dept              *UserDept  `gorm:"-" json:"dept"`
	Posts             *[]SysPost `gorm:"-" json:"posts,omitempty"`
	Roles             *[]SysRole `gorm:"-" json:"roles,omitempty"`
	types.BaseEntity
}

func (SysUser) TableName() string { return "sys_user" }

// UserDept 用户列表中嵌套的部门信息
type UserDept struct {
	DeptName string `json:"deptName"`
}

// SysRole 对应 sys_role
type SysRole struct {
	RoleID            int    `gorm:"column:role_id;primaryKey;autoIncrement;comment:角色ID" json:"roleId"`
	RoleName          string `gorm:"column:role_name;size:30;not null;comment:角色名称" json:"roleName"`
	RoleKey           string `gorm:"column:role_key;size:100;not null;comment:角色权限字符串" json:"roleKey"`
	RoleSort          int    `gorm:"column:role_sort;not null;comment:显示顺序" json:"roleSort"`
	DataScope         string `gorm:"column:data_scope;type:char(1);default:1;not null;comment:数据范围(1:全部数据权限 2:自定数据权限 3:本部门数据权限 4:本部门及以下数据权限 5:仅本人数据权限)" json:"dataScope"`
	MenuCheckStrictly bool   `gorm:"column:menu_check_strictly;default:1;not null;comment:菜单树选择项是否关联显示" json:"menuCheckStrictly"`
	DeptCheckStrictly bool   `gorm:"column:dept_check_strictly;default:1;not null;comment:部门树选择项是否关联显示" json:"deptCheckStrictly"`
	Status            string `gorm:"column:status;type:char(1);not null;comment:角色状态(0正常 1停用)" json:"status"`
	DelFlag           string `gorm:"column:del_flag;type:char(1);default:0;not null;comment:删除标志(0代表存在 2代表删除)" json:"delFlag"`
	types.SysBaseEntity
}

func (SysRole) TableName() string { return "sys_role" }

// SysMenu 对应 sys_menu
type SysMenu struct {
	MenuID   int    `gorm:"column:menu_id;primaryKey;autoIncrement;comment:菜单ID" json:"menuId"`
	MenuName string `gorm:"column:menu_name;size:50;not null;comment:菜单名称" json:"menuName"`
	// DEC_20260726_000000 ParentID 本字段是 DB 列类型(int),但**对外 wire 类型是字符串**
	// NestJS sys_menu.service.ts:144/174/192 用 addSelect('ifnull(menu.parentMenuId,0)','parentId'),
	// 该表达式列在 mysql2 里是 LONGLONG 且 TypeORM 默认 bigNumberStrings=true,故 wire 上是字符串('0'/'1').
	// 项目既有口径是"对齐 NestJS 出字符串"--sys_dept 侧早已用 CAST(ifnull(parent_dept_id,0) AS CHAR)
	// 对齐(dept_dict_config_service.go:43/59/210,commit a26ac8a3 专为此改),菜单侧曾漏改.
	// 故 handler 输出走 role_menu_handler.go 的 menuParentIDStr(),不要直接把 FlexInt 塞进响应(它 MarshalJSON 出数字).
	ParentID  types.FlexInt    `gorm:"column:parent_menu_id;type:int;comment:父菜单ID;nullable" json:"parentId"`
	OrderNum  int              `gorm:"column:order_num;not null;comment:显示顺序" json:"orderNum"`
	Path      *string          `gorm:"column:path;size:200;not null;default:'';comment:路由地址" json:"path"`
	Component *string          `gorm:"column:component;size:255;comment:组件路径" json:"component"`
	Query     *string          `gorm:"column:query;size:255;comment:路由参数" json:"query"`
	IsFrame   types.FlexString `gorm:"column:is_frame;type:int;default:1;not null;comment:是否为外链(0是 1否)" json:"isFrame"`
	IsCache   types.FlexString `gorm:"column:is_cache;type:char(1);default:0;not null;comment:是否缓存(0缓存 1不缓存)" json:"isCache"`
	MenuType  string           `gorm:"column:menu_type;type:char(1);not null;default:'';comment:菜单类型(M目录 C菜单 F按钮)" json:"menuType"`
	Visible   string           `gorm:"column:visible;type:char(1);default:0;not null;comment:菜单状态(0显示 1隐藏)" json:"visible"`
	Status    string           `gorm:"column:status;type:char(1);default:0;not null;comment:菜单状态(0正常 1停用)" json:"status"`
	Perms     *string          `gorm:"column:perms;size:100;comment:权限标识" json:"perms"`
	Icon      string           `gorm:"column:icon;type:char(100);default:#;not null;comment:菜单图标" json:"icon"`
	Mpath     string           `gorm:"column:mpath;size:255;not null;default:'';comment:树形物化路径(各级祖先ID以点结尾,如 1.3.5.)" json:"mpath"`
	types.SysBaseEntity
}

func (SysMenu) TableName() string { return "sys_menu" }
