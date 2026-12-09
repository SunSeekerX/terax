package base

// base_dto.go - base/handler 请求 DTO;校验写 binding tag;ToModel 只做字段搬运,操作人由 handler 补设

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
)

// ========== Role 角色 ==========

type CreateRoleReq struct {
	RoleName          string `json:"roleName"`
	RoleKey           string `json:"roleKey"`
	RoleSort          int    `json:"roleSort"`
	Status            string `json:"status"`
	MenuCheckStrictly *bool  `json:"menuCheckStrictly"`
	DeptCheckStrictly *bool  `json:"deptCheckStrictly"`
	MenuIds           []int  `json:"menuIds"`
	Remark            string `json:"remark"`
}

func (r CreateRoleReq) ToModel() SysRole {
	role := SysRole{
		RoleName: r.RoleName,
		RoleKey:  r.RoleKey,
		RoleSort: r.RoleSort,
		Status:   r.Status,
	}
	role.Remark = r.Remark
	role.MenuCheckStrictly = r.MenuCheckStrictly != nil && *r.MenuCheckStrictly
	role.DeptCheckStrictly = r.DeptCheckStrictly != nil && *r.DeptCheckStrictly
	return role
}

type UpdateRoleReq struct {
	RoleID            int    `json:"roleId"`
	RoleName          string `json:"roleName"`
	RoleKey           string `json:"roleKey"`
	RoleSort          int    `json:"roleSort"`
	Status            string `json:"status"`
	MenuCheckStrictly *bool  `json:"menuCheckStrictly"`
	DeptCheckStrictly *bool  `json:"deptCheckStrictly"`
	MenuIds           []int  `json:"menuIds"`
	Remark            string `json:"remark"`
}

func (r UpdateRoleReq) ToModel() SysRole {
	role := SysRole{
		RoleID:   r.RoleID,
		RoleName: r.RoleName,
		RoleKey:  r.RoleKey,
		RoleSort: r.RoleSort,
		Status:   r.Status,
	}
	role.Remark = r.Remark
	role.MenuCheckStrictly = r.MenuCheckStrictly != nil && *r.MenuCheckStrictly
	role.DeptCheckStrictly = r.DeptCheckStrictly != nil && *r.DeptCheckStrictly
	return role
}

type RoleDataScopeReq struct {
	RoleID            int    `json:"roleId"`
	DataScope         string `json:"dataScope"`
	DeptIDs           []int  `json:"deptIds"`
	DeptCheckStrictly *bool  `json:"deptCheckStrictly"`
}

type RoleChangeStatusReq struct {
	RoleID int    `json:"roleId"`
	Status string `json:"status"`
}

type CancelAuthUserReq struct {
	UserID int `json:"userId"`
	RoleID int `json:"roleId"`
}

// ========== User 用户 ==========

type ResetPwdReq struct {
	UserID   int    `json:"userId"`
	Password string `json:"password"`
}

type UserChangeStatusReq struct {
	UserID int    `json:"userId"`
	Status string `json:"status"`
}

type UpdatePaginationPrefReq struct {
	Key  string `json:"key" binding:"required,max=100"`
	Size int    `json:"size" binding:"required,min=1,max=1000"`
}

type UpdatePwdReq struct {
	OldPassword string `json:"oldPassword"`
	NewPassword string `json:"newPassword"`
}

// ========== Auth 登录/注册 ==========

type LoginReq struct {
	UserName       string `json:"userName"`
	Username       string `json:"username"`
	Password       string `json:"password" binding:"required"`
	Code           string `json:"code"`
	UUID           string `json:"uuid"`
	CaptchaToken   string `json:"captchaToken"`
	TurnstileToken string `json:"turnstileToken"`
}

type RegisterReq struct {
	UserName    string `json:"userName"`
	Username    string `json:"username"`
	Password    string `json:"password" binding:"required"`
	NickName    string `json:"nickName"`
	Email       string `json:"email"`
	Phonenumber string `json:"phonenumber"`
}

// ResolvedName 用户名兼容 username(新前端)与 userName(旧客户端),纯 req 逻辑
func (r RegisterReq) ResolvedName() string {
	if r.Username != "" {
		return r.Username
	}
	return r.UserName
}

func (r RegisterReq) ToModel() SysUser {
	name := r.ResolvedName()
	user := SysUser{
		UserName:    name,
		NickName:    r.NickName,
		Email:       r.Email,
		Phonenumber: r.Phonenumber,
		Password:    r.Password,
		Status:      "0",
		DelFlag:     "0",
	}
	if user.NickName == "" {
		user.NickName = name
	}
	return user
}

// ========== Dept 部门 ==========

type CreateDeptReq struct {
	ParentId int    `json:"parentId"`
	DeptName string `json:"deptName"`
	OrderNum int    `json:"orderNum"`
	Leader   string `json:"leader"`
	Phone    string `json:"phone"`
	Email    string `json:"email"`
	Status   string `json:"status"`
}

type UpdateDeptReq struct {
	DeptId   int    `json:"deptId"`
	ParentId int    `json:"parentId"`
	DeptName string `json:"deptName"`
	OrderNum int    `json:"orderNum"`
	Leader   string `json:"leader"`
	Phone    string `json:"phone"`
	Email    string `json:"email"`
	Status   string `json:"status"`
}

// ========== Dict 字典数据 ==========

// DictDataReq 字典数据创建/更新请求
// DEC_20260726_000000 须收 dictType;remark 区分未提供与空串;不内嵌 model(收窄到 NestJS Omit 契约)
type DictDataReq struct {
	// DictCode 仅更新用;创建接口必须忽略它(见 CreateData 注释),对齐 ReqAddSysDictDataDto 的 Omit
	DictCode  int     `json:"dictCode"`
	DictSort  int     `json:"dictSort"`
	DictLabel string  `json:"dictLabel"`
	DictValue string  `json:"dictValue"`
	CSSClass  *string `json:"cssClass"`
	ListClass string  `json:"listClass"`
	IsDefault string  `json:"isDefault"`
	Status    string  `json:"status"`
	Remark    string  `json:"remark"`
	// DictType 字典类型字符串,NestJS 侧是必填(@IsString() 无 @IsOptional());
	// service 据它解析 dict_type_dict_id 外键.不接收 dictTypeId:外键不是客户端可指定的输入.
	DictType string `json:"dictType"`
	// HasRemark = 请求体里是否显式出现过 remark 键(无论其值是否为空串)
	HasRemark bool `json:"-"`
	// presentKeys = 请求体里出现过的全部键,供 Validate 判必填(必填=键存在,非值非零)
	presentKeys map[string]bool `json:"-"`
}

func (r *DictDataReq) UnmarshalJSON(data []byte) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	// 用同结构别名解本体,避免递归调用本方法
	type plain DictDataReq
	if err := json.Unmarshal(data, (*plain)(r)); err != nil {
		return err
	}
	_, r.HasRemark = raw["remark"]
	// presentKeys 只收"键存在且值不是 JSON null"的键:
	// class-validator 的 @IsNumber()/@IsString() 对 null 判失败,而 Go 的 json.Unmarshal 遇 null
	// 是"保持零值且不报错",若只按键存在性判必填,{"dictSort":null,...} 这类输入会被放行 -> 与 NestJS 分叉.
	// 其余类型错误(string->int / number->string)由 Unmarshal 自己拦下并让 handler 返 400,无需在此重复判.
	// 注: remark 的 HasRemark 有意不做 null 过滤 -- 它对齐 NestJS save(整实体) 语义, 传 null 即落库清空.
	r.presentKeys = make(map[string]bool, len(raw))
	for k, v := range raw {
		if isJSONNull(v) {
			continue
		}
		r.presentKeys[k] = true
	}
	return nil
}

// isJSONNull 判断一段 raw JSON 是否为字面量 null(容忍前后空白)
func isJSONNull(raw json.RawMessage) bool {
	return string(bytes.TrimSpace(raw)) == "null"
}

// dictDataRequiredKeys NestJS 无 @IsOptional 的字段
var dictDataRequiredKeys = []string{"dictSort", "dictLabel", "dictValue", "status", "dictType"}

// DEC_20260726_000000 Validate 对齐 NestJS 必填集合 键出现且非 null;forCreate 不要求 dictCode
func (r *DictDataReq) Validate(forCreate bool) error {
	// presentKeys 由 UnmarshalJSON 填;nil 意味着请求体不是 JSON 对象(空体等),一律按缺字段拒
	for _, key := range dictDataRequiredKeys {
		if !r.presentKeys[key] {
			return errors.New(key + " 不能为空")
		}
	}
	// dictType 额外判内容:空串/纯空白过不了 resolveDictTypeFK,会让外键落 NULL 成孤儿行
	if strings.TrimSpace(r.DictType) == "" {
		return errors.New("dictType 不能为空")
	}
	if !forCreate && !r.presentKeys["dictCode"] {
		return errors.New("dictCode 不能为空")
	}
	return nil
}

// ToModel 搬运成 model.dictTypeId 有意不从入参取(由 service 按 dictType 解析),
// forCreate=true 时连 dictCode 也不带(主键自增,对齐 ReqAddSysDictDataDto 的 Omit)
func (r *DictDataReq) ToModel(forCreate bool) SysDictData {
	dd := SysDictData{
		DictSort:  r.DictSort,
		DictLabel: r.DictLabel,
		DictValue: r.DictValue,
		DictType:  r.DictType,
		CSSClass:  r.CSSClass,
		ListClass: r.ListClass,
		IsDefault: r.IsDefault,
		Status:    r.Status,
	}
	dd.Remark = r.Remark
	if !forCreate {
		dd.DictCode = r.DictCode
	}
	return dd
}
