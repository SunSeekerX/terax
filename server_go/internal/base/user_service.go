package base

import (
	"context"
	"encoding/json"
	"fmt"
	"gorm.io/gorm"
	"terax_server/pkg/logger"
	"terax_server/pkg/pagination"
	rds "terax_server/pkg/redis"
	"terax_server/pkg/types"
	"terax_server/pkg/utils"
	"strings"
	"time"
)

type UserService struct {
	DB *gorm.DB
}

func NewUserService(db *gorm.DB) *UserService {
	return &UserService{DB: db}
}

type userAuditSnapshot struct {
	State string            `json:"state"`
	Users []userAuditRecord `json:"users"`
}

type userAuditRecord struct {
	UserID            int     `gorm:"column:user_id" json:"userId"`
	UserName          string  `gorm:"column:user_name" json:"userName"`
	NickName          string  `gorm:"column:nick_name" json:"nickName"`
	UserType          string  `gorm:"column:user_type" json:"userType"`
	Email             *string `gorm:"column:email" json:"email"`
	Phonenumber       *string `gorm:"column:phonenumber" json:"phonenumber"`
	Sex               string  `gorm:"column:sex" json:"sex"`
	Avatar            string  `gorm:"column:avatar" json:"avatar"`
	Remark            string  `gorm:"column:remark" json:"remark"`
	Status            string  `gorm:"column:status" json:"status"`
	DelFlag           string  `gorm:"column:del_flag" json:"delFlag"`
	DeptID            *int    `gorm:"column:dept_dept_id" json:"deptId"`
	AllowMultiSession int     `gorm:"column:allow_multi_session" json:"allowMultiSession"`
	RoleIDs           []int   `gorm:"-" json:"roleIds"`
}

// auditSnapshot 仅读取审计白名单列;失败不影响原业务操作,不把缺失快照伪装为空用户.
func (s *UserService) auditSnapshot(ctx context.Context, userIDs []int) userAuditSnapshot {
	result := userAuditSnapshot{State: "known", Users: make([]userAuditRecord, 0)}
	if len(userIDs) == 0 {
		return result
	}
	if err := s.DB.WithContext(ctx).Model(&SysUser{}).
		Select("`user_id`,`user_name`,`nick_name`,`user_type`,`email`,`phonenumber`,`sex`,`avatar`,`remark`,`status`,`del_flag`,`dept_dept_id`,`allow_multi_session`").
		Where("`user_id` IN ?", userIDs).Order("`user_id`").Find(&result.Users).Error; err != nil {
		logger.L.Errorf("[UserAudit] 读取用户快照失败 ids=%v: %+v", userIDs, err)
		return userAuditSnapshot{State: "unknown", Users: nil}
	}
	var roles []struct {
		UserID int `gorm:"column:user_id"`
		RoleID int `gorm:"column:role_id"`
	}
	if err := s.DB.WithContext(ctx).Table("sys_user_role").Select("`user_id`,`role_id`").Where("`user_id` IN ?", userIDs).Order("`user_id`,`role_id`").Find(&roles).Error; err != nil {
		logger.L.Errorf("[UserAudit] 读取角色快照失败 ids=%v: %+v", userIDs, err)
		return userAuditSnapshot{State: "unknown", Users: nil}
	}
	rolesByUser := make(map[int][]int, len(result.Users))
	for _, role := range roles {
		rolesByUser[role.UserID] = append(rolesByUser[role.UserID], role.RoleID)
	}
	for index := range result.Users {
		result.Users[index].RoleIDs = append([]int{}, rolesByUser[result.Users[index].UserID]...)
	}
	return result
}

type UserListReq struct {
	UserName    string `form:"userName"`
	Phonenumber string `form:"phonenumber"`
	Status      string `form:"status"`
	DeptID      *int   `form:"deptId"`
	BeginTime   string `form:"params[beginTime]"`
	EndTime     string `form:"params[endTime]"`
	PageNum     int    `form:"pageNum,default=1"`
	PageSize    int    `form:"pageSize,default=10"`
}

func (s *UserService) List(req UserListReq, dataScope string) ([]SysUser, int64, error) {
	users := make([]SysUser, 0)
	var total int64

	// LEFT JOIN:create_by 为空或不对应现存用户的行同样保留
	q := s.DB.Table("sys_user AS user").
		Joins("LEFT JOIN sys_user AS user2 ON user.create_by = user2.user_name").
		Joins("LEFT JOIN sys_dept AS dept ON user.dept_dept_id = dept.dept_id").
		Where("user.del_flag = '0'")

	if req.UserName != "" {
		q = q.Where("user.user_name LIKE ? ESCAPE '!'", "%"+utils.SanitizeLikeMysql(req.UserName)+"%")
	}
	if req.Phonenumber != "" {
		q = q.Where("user.phonenumber LIKE ? ESCAPE '!'", "%"+utils.SanitizeLikeMysql(req.Phonenumber)+"%")
	}
	if req.Status != "" {
		q = q.Where("user.status = ?", req.Status)
	}
	if req.DeptID != nil {
		// 部门筛选: 包含子部门(对齐 NestJS mpath 语义)
		q = q.Where("concat('.',dept.mpath) LIKE ?", fmt.Sprintf("%%.%d.%%", *req.DeptID))
	}
	if req.BeginTime != "" {
		q = q.Where("user.create_time >= ?", req.BeginTime)
	}
	if req.EndTime != "" {
		q = q.Where("user.create_time < DATE_ADD(?, INTERVAL 1 DAY)", req.EndTime)
	}
	if dataScope != "" {
		q = q.Where(dataScope)
	}

	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	offset := pagination.Offset(req.PageNum, req.PageSize)
	err := q.Select("user.*, dept.dept_name AS dept_dept_name").Offset(offset).Limit(req.PageSize).Order("user.create_time ASC").Find(&users).Error
	for i := range users {
		// deptId 为 0 时对齐 NestJS 返回 null
		if users[i].DeptID != nil && *users[i].DeptID == 0 {
			users[i].DeptID = nil
		}
		if users[i].DeptDeptName != "" {
			users[i].Dept = &UserDept{DeptName: users[i].DeptDeptName}
		} else {
			// 无部门时对齐 NestJS 返回 null
			users[i].Dept = nil
		}
	}
	return users, total, err
}

func (s *UserService) GetByID(userID int) (*SysUser, error) {
	var user SysUser
	err := s.DB.Where("user_id = ? AND del_flag = '0'", userID).First(&user).Error
	return &user, err
}

// CreateUserReq 新增用户请求(含岗位和角色关联)
type CreateUserReq struct {
	User    SysUser `json:"-"`
	PostIds []int   `json:"postIds"`
	RoleIds []int   `json:"roleIds"`
}

// UnmarshalJSON 自定义反序列化:SysUser 的 Password 有 json:"-",需要手动解析
func (r *CreateUserReq) UnmarshalJSON(data []byte) error {
	// 用 map 解析所有字段,避免 json:"-" 导致 password 丢失
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	json.Unmarshal(data, &r.User)
	// 手动解析 password(json:"-" 会跳过)
	if pwd, ok := raw["password"]; ok {
		var password string
		json.Unmarshal(pwd, &password)
		r.User.Password = password
	}
	if v, ok := raw["postIds"]; ok {
		json.Unmarshal(v, &r.PostIds)
	}
	if v, ok := raw["roleIds"]; ok {
		json.Unmarshal(v, &r.RoleIds)
	}
	return nil
}

func (s *UserService) Create(user *SysUser) error {
	// 新增用户密码统一用 bcrypt(对齐 NestJS)
	if user.Password != "" {
		hash, err := utils.HashBcrypt(user.Password)
		if err != nil {
			return fmt.Errorf("密码加密失败")
		}
		user.Password = hash
		user.Salt = ""
	}
	return s.DB.Create(user).Error
}

// CreateWithRelations 新增用户 + 写 sys_user_post/sys_user_role 关联(对齐 NestJS sys_user.service.ts:160-174)
func (s *UserService) CreateWithRelations(req *CreateUserReq) error {
	var count int64
	if err := s.DB.Model(&SysUser{}).Where("user_name = ? AND del_flag = '0'", req.User.UserName).Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return fmt.Errorf("该用户名已存在,请更换")
	}
	if err := s.assertNoSuperAdminRole(req.RoleIds); err != nil {
		return err
	}

	return s.DB.Transaction(func(tx *gorm.DB) error {
		// 密码 bcrypt
		if req.User.Password != "" {
			hash, err := utils.HashBcrypt(req.User.Password)
			if err != nil {
				return fmt.Errorf("密码加密失败")
			}
			req.User.Password = hash
			req.User.Salt = ""
		}
		now := time.Now().UTC()
		req.User.CreateTime = types.FlexTime{Time: now}
		req.User.UpdateTime = types.FlexTime{Time: now}
		if err := tx.Create(&req.User).Error; err != nil {
			return err
		}
		uid := req.User.UserID
		postRows := make([][2]int, 0, len(req.PostIds))
		for _, postId := range req.PostIds {
			postRows = append(postRows, [2]int{uid, postId})
		}
		if err := batchInsertPairs(tx, "sys_user_post", "user_id", "post_id", postRows, false); err != nil {
			return err
		}
		roleRows := make([][2]int, 0, len(req.RoleIds))
		for _, roleId := range req.RoleIds {
			roleRows = append(roleRows, [2]int{uid, roleId})
		}
		return batchInsertPairs(tx, "sys_user_role", "user_id", "role_id", roleRows, false)
	})
}

// UpdateUserReq 编辑用户请求(含岗位和角色关联)
type UpdateUserReq struct {
	User                 SysUser `json:"-"`
	PostIds              []int   `json:"postIds"`
	RoleIds              []int   `json:"roleIds"`
	HasAllowMultiSession bool    `json:"-"` // JSON 中是否显式提供了 allowMultiSession
	// 请求体里显式出现过的可清空字段(值->零值时 GORM struct Updates 会跳过,需靠 map 强制写)
	presentZeroableKeys map[string]bool
}

func (r *UpdateUserReq) UnmarshalJSON(data []byte) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	json.Unmarshal(data, &r.User)
	if v, ok := raw["postIds"]; ok {
		json.Unmarshal(v, &r.PostIds)
	}
	if v, ok := raw["roleIds"]; ok {
		json.Unmarshal(v, &r.RoleIds)
	}
	_, r.HasAllowMultiSession = raw["allowMultiSession"]
	// 记录 zeroable 字段是否被显式提供: NestJS 走 manager.save(entity, dto),只要 key 出现就写库(含 ""/0)
	// Go 的 Updates(struct) 按零值跳过,故 email/phonenumber/remark 清空,allowMultiSession 关闭都会静默不落库
	r.presentZeroableKeys = make(map[string]bool, len(zeroableUserUpdateColumns))
	for jsonKey := range zeroableUserUpdateColumns {
		if _, ok := raw[jsonKey]; ok {
			r.presentZeroableKeys[jsonKey] = true
		}
	}
	return nil
}

// zeroableUserUpdateColumns 编辑用户时"显式零值也必须落库"的字段 -> DB 列名
// 对齐 NestJS ReqUpdateSysUserDto(= SysUser 去 password)的 save 语义:请求带上该 key 就写,不看值是否零值
// 只收这几个是因为它们的合法值包含零值(邮箱/手机号/备注可清空,多端登录开关可关)
var zeroableUserUpdateColumns = map[string]string{
	"allowMultiSession": "allow_multi_session",
	"email":             "email",
	"phonenumber":       "phonenumber",
	"remark":            "remark",
}

// zeroableUpdates 取本次请求里显式提供的 zeroable 字段值,供 map Updates 强制写库
func (r *UpdateUserReq) zeroableUpdates() map[string]interface{} {
	updates := make(map[string]interface{}, len(r.presentZeroableKeys))
	for jsonKey := range r.presentZeroableKeys {
		switch jsonKey {
		case "allowMultiSession":
			updates[zeroableUserUpdateColumns[jsonKey]] = r.User.AllowMultiSession
		case "email":
			updates[zeroableUserUpdateColumns[jsonKey]] = r.User.Email
		case "phonenumber":
			updates[zeroableUserUpdateColumns[jsonKey]] = r.User.Phonenumber
		case "remark":
			updates[zeroableUserUpdateColumns[jsonKey]] = r.User.Remark
		}
	}
	return updates
}

func (s *UserService) Update(user *SysUser) error {
	return s.DB.Model(user).Where("user_id = ?", user.UserID).
		Omit("password", "salt").Updates(user).Error
}

// UpdateWithRelations 编辑用户 + 重建 sys_user_post/sys_user_role 关联(对齐 NestJS sys_user.service.ts:212)
func (s *UserService) UpdateWithRelations(req *UpdateUserReq) error {
	userId := req.User.UserID

	// 超管账号(user_id=1)不经用户管理编辑(防剥离其 admin 角色锚点)
	if isSuperAdminUser(userId) {
		return fmt.Errorf("超级管理员账号受保护,不允许该操作")
	}

	// 查变更前的用户状态,用于安全缓存失效判断
	var existingUser SysUser
	if err := s.DB.Where("user_id = ? AND del_flag = '0'", userId).First(&existingUser).Error; err != nil {
		return fmt.Errorf("该用户不存在")
	}

	// userName 唯一性(排除自身)
	if req.User.UserName != "" {
		var sameNameUser SysUser
		err := s.DB.Where("user_name = ? AND del_flag = '0' AND user_id != ?", req.User.UserName, userId).First(&sameNameUser).Error
		if err == nil {
			return fmt.Errorf("该用户名已存在,请更换")
		}
		if err != gorm.ErrRecordNotFound {
			return fmt.Errorf("用户名查重失败")
		}
	}

	// 记录变更前的角色
	var currentRoleIDs []int
	if err := s.DB.Table("sys_user_role").Where("`user_id` = ?", userId).Pluck("role_id", &currentRoleIDs).Error; err != nil {
		return fmt.Errorf("查询原角色失败")
	}
	currentRoleSet := make(map[int]bool, len(currentRoleIDs))
	for _, id := range currentRoleIDs {
		currentRoleSet[id] = true
	}

	if err := s.assertNoSuperAdminRole(req.RoleIds); err != nil {
		return err
	}
	err := s.DB.Transaction(func(tx *gorm.DB) error {
		req.User.UpdateTime = types.FlexTime{Time: time.Now().UTC()}
		if err := tx.Model(&req.User).Where("user_id = ?", userId).
			Omit("password", "salt").Updates(&req.User).Error; err != nil {
			return err
		}
		// 补一刀 map Updates 强制写显式零值列(struct Updates 已跳过它们)
		// 邮箱/手机号/备注清空,多端登录开关关闭都是合法编辑动作,缺这刀表现为"改了保存成功但回显还是旧值"
		if zeroable := req.zeroableUpdates(); len(zeroable) > 0 {
			if err := tx.Model(&SysUser{}).Where("user_id = ?", userId).
				Updates(zeroable).Error; err != nil {
				return err
			}
		}
		// 删旧关联
		if err := tx.Table("sys_user_post").Where("`user_id` = ?", userId).Delete(&struct{}{}).Error; err != nil {
			return err
		}
		if err := tx.Table("sys_user_role").Where("`user_id` = ?", userId).Delete(&struct{}{}).Error; err != nil {
			return err
		}
		postRows := make([][2]int, 0, len(req.PostIds))
		for _, postId := range req.PostIds {
			postRows = append(postRows, [2]int{userId, postId})
		}
		if err := batchInsertPairs(tx, "sys_user_post", "user_id", "post_id", postRows, false); err != nil {
			return err
		}
		roleRows := make([][2]int, 0, len(req.RoleIds))
		for _, roleId := range req.RoleIds {
			roleRows = append(roleRows, [2]int{userId, roleId})
		}
		return batchInsertPairs(tx, "sys_user_role", "user_id", "role_id", roleRows, false)
	})
	if err != nil {
		return err
	}

	// 安全字段变更检测(对齐 NestJS sys_user.service.ts:239-267)
	newRoleSet := make(map[int]bool, len(req.RoleIds))
	for _, id := range req.RoleIds {
		newRoleSet[id] = true
	}
	roleChanged := len(currentRoleSet) != len(newRoleSet)
	if !roleChanged {
		for id := range currentRoleSet {
			if !newRoleSet[id] {
				roleChanged = true
				break
			}
		}
	}

	oldDeptID := 0
	if existingUser.DeptID != nil {
		oldDeptID = *existingUser.DeptID
	}
	newDeptID := 0
	if req.User.DeptID != nil {
		newDeptID = *req.User.DeptID
	}
	deptChanged := oldDeptID != newDeptID

	statusChanged := req.User.Status != "" && existingUser.Status != req.User.Status

	multiSessionTurnedOff := req.HasAllowMultiSession && req.User.AllowMultiSession == 0 && existingUser.AllowMultiSession != 0

	securityFieldChanged := roleChanged || deptChanged || statusChanged || multiSessionTurnedOff

	if securityFieldChanged {
		if err := s.invalidateSecurityCache(userId, true); err != nil {
			return err
		}
	} else {
		// 非安全字段:刷新在线会话的 Redis 显示缓存(不踢下线)
		ctx := context.Background()
		nameTTL := rds.Client.TTL(ctx, AdminName(userId)).Val()
		if nameTTL > 0 {
			pipe := rds.Client.Pipeline()
			if req.User.UserName != "" {
				pipe.Set(ctx, AdminName(userId), req.User.UserName, nameTTL)
			}
			if req.User.NickName != "" {
				pipe.Set(ctx, AdminNickName(userId), req.User.NickName, nameTTL)
			}
			if _, err := pipe.Exec(ctx); err != nil {
				logger.L.Warnf("[UserService] refresh display cache failed user=%d: %v", userId, err)
			}
		}
	}
	return nil
}

// isSuperAdminUser 超级管理员账号固定 user_id=1,受保护:禁止停用/改角色/重置密码/删除
func isSuperAdminUser(userID int) bool { return userID == 1 }

// assertNoSuperAdminRole 禁止经管理接口把超级管理员角色(role_key='admin')授予账号,防绕过角色锚点保护
func (s *UserService) assertNoSuperAdminRole(roleIDs []int) error {
	if len(roleIDs) == 0 {
		return nil
	}
	var count int64
	if err := s.DB.Model(&SysRole{}).Where("role_id IN ? AND role_key = 'admin'", roleIDs).Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return fmt.Errorf("超级管理员角色不允许通过该接口分配")
	}
	return nil
}

func (s *UserService) Delete(userIDs []int, updateBy string) error {
	for _, userID := range userIDs {
		if isSuperAdminUser(userID) {
			return fmt.Errorf("超级管理员账号不允许删除")
		}
	}
	if err := s.DB.Model(&SysUser{}).Where("user_id IN ?", userIDs).
		Updates(map[string]interface{}{
			"del_flag":    "2",
			"update_by":   updateBy,
			"update_time": time.Now().UTC(),
		}).Error; err != nil {
		return err
	}
	return s.clearAllUserCacheBatch(userIDs)
}

func (s *UserService) ResetPassword(userID int, password, updateBy string) error {
	if isSuperAdminUser(userID) {
		return fmt.Errorf("超级管理员账号受保护,不允许该操作")
	}
	// 新密码用 bcrypt(对齐 NestJS sys_user.service.ts:308-316)
	hash, err := utils.HashBcrypt(password)
	if err != nil {
		return fmt.Errorf("密码加密失败")
	}
	if err := s.DB.Model(&SysUser{}).Where("user_id = ?", userID).
		Updates(map[string]interface{}{
			"password":    hash,
			"salt":        "",
			"update_by":   updateBy,
			"update_time": time.Now().UTC(),
		}).Error; err != nil {
		return err
	}
	return s.invalidateUserSessions(userID, true)
}

func (s *UserService) UpdateStatus(userID int, status, updateBy string) error {
	if isSuperAdminUser(userID) {
		return fmt.Errorf("超级管理员账号受保护,不允许该操作")
	}
	var existing SysUser
	if err := s.DB.Select("user_id", "status").Where("user_id = ?", userID).First(&existing).Error; err != nil {
		return err
	}

	if err := s.DB.Model(&SysUser{}).Where("user_id = ?", userID).
		Updates(map[string]interface{}{
			"status":      status,
			"update_by":   updateBy,
			"update_time": time.Now().UTC(),
		}).Error; err != nil {
		return err
	}

	if existing.Status != status {
		return s.invalidateSecurityCache(userID, true)
	}
	return nil
}

// GetUserWithRolesAndPosts 获取用户详情 + 角色 + 岗位(编辑弹窗用)
func (s *UserService) GetUserWithRolesAndPosts(userID int) (map[string]interface{}, error) {
	// 所有岗位和角色(给下拉框用)
	var posts []SysPost
	if err := s.DB.Order("post_sort").Find(&posts).Error; err != nil {
		return nil, err
	}
	var roles []SysRole
	if err := s.DB.Where("del_flag = '0'").Order("role_sort").Find(&roles).Error; err != nil {
		return nil, err
	}

	// 顶层 posts/roles 用精简 VO(对齐 NestJS getUserInfoForAdd 只返回有限字段)
	postListVOs := make([]map[string]interface{}, 0, len(posts))
	for _, p := range posts {
		postListVOs = append(postListVOs, postToAddFormVO(p))
	}
	roleListVOs := make([]map[string]interface{}, 0, len(roles))
	for _, r := range roles {
		roleListVOs = append(roleListVOs, roleToAddFormVO(r))
	}

	result := map[string]interface{}{
		"posts": postListVOs,
		"roles": roleListVOs,
	}

	// 如果有指定用户,还要带出用户信息和已选 IDs
	if userID > 0 {
		var user SysUser
		if err := s.DB.Where("user_id = ? AND del_flag = '0'", userID).First(&user).Error; err != nil {
			return nil, err
		}

		postIDs := []int{}
		if err := s.DB.Table("sys_user_post").Where("`user_id` = ?", userID).Pluck("post_id", &postIDs).Error; err != nil {
			return nil, err
		}
		roleIDs := []int{}
		if err := s.DB.Table("sys_user_role").Where("`user_id` = ?", userID).Pluck("role_id", &roleIDs).Error; err != nil {
			return nil, err
		}

		// 加载 dept(对齐 NestJS userAllInfo leftJoinAndMapOne dept)
		var deptMap interface{}
		if user.DeptID != nil {
			var dept SysDept
			if err := s.DB.Where("dept_id = ? AND del_flag = '0'", *user.DeptID).First(&dept).Error; err == nil {
				user.Dept = &UserDept{DeptName: dept.DeptName}
				deptMap = map[string]interface{}{
					"deptId":       dept.DeptID,
					"parentDeptId": dept.ParentDeptID,
					"deptName":     dept.DeptName,
					"orderNum":     dept.OrderNum,
					"leader":       dept.Leader,
					"phone":        dept.Phone,
					"email":        dept.Email,
					"status":       dept.Status,
					"delFlag":      dept.DelFlag,
					"mpath":        dept.Mpath,
					"remark":       dept.Remark,
					"createTime":   dept.CreateTime,
					"updateTime":   dept.UpdateTime,
					"createBy":     dept.CreateBy,
					"updateBy":     dept.UpdateBy,
				}
			}
		}

		// 加载用户自己的 posts/roles(对齐 NestJS userAllInfo leftJoinAndMapMany)
		var userPosts []SysPost
		if err := userPostsQuery(s.DB, userID).Scan(&userPosts).Error; err != nil {
			return nil, err
		}
		if userPosts == nil {
			userPosts = []SysPost{}
		}
		var userRoles []SysRole
		if err := userUndeletedRolesQuery(s.DB, userID).Scan(&userRoles).Error; err != nil {
			return nil, err
		}
		if userRoles == nil {
			userRoles = []SysRole{}
		}

		// 构建精简 VO(对齐 NestJS 只返回有限字段)
		postVOs := make([]map[string]interface{}, 0, len(userPosts))
		for _, p := range userPosts {
			postVOs = append(postVOs, postToUserVO(p))
		}
		roleVOs := make([]map[string]interface{}, 0, len(userRoles))
		for _, r := range userRoles {
			roleVOs = append(roleVOs, roleToUserVO(r))
		}

		// 序列化 user 为 map,注入精简 posts/roles/dept
		userJSON, err := json.Marshal(user)
		if err != nil {
			return nil, err
		}
		var userData map[string]interface{}
		if err := json.Unmarshal(userJSON, &userData); err != nil {
			return nil, err
		}
		if deptMap != nil {
			userData["dept"] = deptMap
		}
		userData["posts"] = postVOs
		userData["roles"] = roleVOs
		// data.postIds/data.roleIds 恒为空数组: 对齐 NestJS one() 里 `user.postIds = []; user.roleIds = []`
		// 缺这两个键会让前端 `form.postIds` 从 data 取到 undefined,编辑弹窗岗位/角色选择框回填成空而非受控数组
		userData["postIds"] = []int{}
		userData["roleIds"] = []int{}

		result["data"] = userData
		result["postIds"] = postIDs
		result["roleIds"] = roleIDs
	}

	return result, nil
}

// GetProfile 获取当前用户的 profile 信息(对齐 NestJS: 包含 dept/posts/roles 对象)
func (s *UserService) GetProfile(userID int) (map[string]interface{}, error) {
	var user SysUser
	if err := s.DB.Where("user_id = ? AND del_flag = '0'", userID).First(&user).Error; err != nil {
		return nil, err
	}

	// 加载 dept 信息(前端读 data.dept.deptName)
	var dept *SysDept
	if user.DeptID != nil {
		var d SysDept
		if err := s.DB.Where("dept_id = ? AND del_flag = '0'", *user.DeptID).First(&d).Error; err == nil {
			dept = &d
		}
	}

	// 用户的角色对象
	var roleObjs []SysRole
	if err := activeUserRolesQuery(s.DB, userID).Select("r.*").Scan(&roleObjs).Error; err != nil {
		return nil, err
	}
	if roleObjs == nil {
		roleObjs = []SysRole{}
	}

	// 用户的岗位对象
	var postObjs []SysPost
	if err := userPostsQuery(s.DB, userID).Scan(&postObjs).Error; err != nil {
		return nil, err
	}
	if postObjs == nil {
		postObjs = []SysPost{}
	}

	roleNames := make([]string, 0, len(roleObjs))
	for _, r := range roleObjs {
		roleNames = append(roleNames, r.RoleName)
	}
	postNames := make([]string, 0, len(postObjs))
	for _, p := range postObjs {
		postNames = append(postNames, p.PostName)
	}

	roleGroup := joinStrings(roleNames, ",")
	postGroup := joinStrings(postNames, ",")

	// 把 dept/posts/roles 放入 user data 中(对齐 NestJS userAllInfo)
	userData := map[string]interface{}{}
	userJSON, err := json.Marshal(user)
	if err != nil {
		return nil, fmt.Errorf("用户数据序列化失败: %w", err)
	}
	if err := json.Unmarshal(userJSON, &userData); err != nil {
		return nil, fmt.Errorf("用户数据解析失败: %w", err)
	}
	if dept != nil {
		var parentDeptID interface{}
		if dept.ParentDeptID != nil && *dept.ParentDeptID != 0 {
			parentDeptID = dept.ParentDeptID
		}
		userData["dept"] = map[string]interface{}{
			"deptId":       dept.DeptID,
			"parentDeptId": parentDeptID,
			"deptName":     dept.DeptName,
			"orderNum":     dept.OrderNum,
			"leader":       dept.Leader,
			"phone":        dept.Phone,
			"email":        dept.Email,
			"status":       dept.Status,
			"delFlag":      dept.DelFlag,
			"mpath":        dept.Mpath,
			"remark":       dept.Remark,
			"createTime":   dept.CreateTime,
			"updateTime":   dept.UpdateTime,
			"createBy":     dept.CreateBy,
			"updateBy":     dept.UpdateBy,
		}
	} else {
		userData["dept"] = nil
	}
	postVOs := make([]map[string]interface{}, 0, len(postObjs))
	for _, p := range postObjs {
		postVOs = append(postVOs, postToUserVO(p))
	}
	roleVOs := make([]map[string]interface{}, 0, len(roleObjs))
	for _, r := range roleObjs {
		roleVOs = append(roleVOs, roleToUserVO(r))
	}
	userData["posts"] = postVOs
	userData["roles"] = roleVOs

	return map[string]interface{}{
		"data":      userData,
		"roleGroup": roleGroup,
		"postGroup": postGroup,
	}, nil
}

// UpdateProfile 更新个人资料
func (s *UserService) UpdateProfile(userID int, data map[string]interface{}) error {
	data["update_time"] = time.Now().UTC()
	return s.DB.Model(&SysUser{}).Where("user_id = ?", userID).Updates(data).Error
}

// UpdateSelfPassword 修改自身密码(支持 bcrypt + MD5 双模式)
func (s *UserService) UpdateSelfPassword(userID int, oldPassword, newPassword string) error {
	var user SysUser
	if err := s.DB.Where("user_id = ?", userID).First(&user).Error; err != nil {
		return fmt.Errorf("用户不存在")
	}
	ok, _ := utils.CheckPasswordDual(oldPassword, user.Salt, user.Password)
	if !ok {
		return fmt.Errorf("旧密码错误")
	}
	// 新密码统一用 bcrypt
	hash, err := utils.HashBcrypt(newPassword)
	if err != nil {
		return fmt.Errorf("密码加密失败")
	}
	if err := s.DB.Model(&SysUser{}).Where("user_id = ?", userID).
		Updates(map[string]interface{}{
			"password":    hash,
			"salt":        "",
			"update_time": time.Now().UTC(),
		}).Error; err != nil {
		return err
	}
	return s.invalidateUserSessions(userID, true)
}

// GetAuthRole 获取用户被分配的角色和角色列表
func (s *UserService) GetAuthRole(userID int) (map[string]interface{}, error) {
	var user SysUser
	if err := s.DB.Where("user_id = ? AND del_flag = '0'", userID).First(&user).Error; err != nil {
		return nil, err
	}

	// 所有角色
	var allRoles []SysRole
	if err := s.DB.Where("del_flag = '0'").Order("role_sort").Find(&allRoles).Error; err != nil {
		return nil, err
	}

	// 用户当前角色 IDs
	var userRoleIDs []int
	if err := s.DB.Table("sys_user_role").Where("`user_id` = ?", userID).Pluck("role_id", &userRoleIDs).Error; err != nil {
		return nil, err
	}
	userRoleSet := make(map[int]bool)
	for _, id := range userRoleIDs {
		userRoleSet[id] = true
	}

	// 加载 dept(对齐 NestJS getAuthRole 返回 user.dept 对象)
	var deptMap interface{}
	if user.DeptID != nil {
		var dept SysDept
		if err := s.DB.Where("dept_id = ? AND del_flag = '0'", *user.DeptID).First(&dept).Error; err == nil {
			var parentDeptID interface{}
			if dept.ParentDeptID != nil && *dept.ParentDeptID != 0 {
				parentDeptID = dept.ParentDeptID
			}
			deptMap = map[string]interface{}{
				"deptId":       dept.DeptID,
				"parentDeptId": parentDeptID,
				"deptName":     dept.DeptName,
				"orderNum":     dept.OrderNum,
				"leader":       dept.Leader,
				"phone":        dept.Phone,
				"email":        dept.Email,
				"status":       dept.Status,
				"delFlag":      dept.DelFlag,
				"mpath":        dept.Mpath,
				"remark":       dept.Remark,
				"createTime":   dept.CreateTime,
				"updateTime":   dept.UpdateTime,
				"createBy":     dept.CreateBy,
				"updateBy":     dept.UpdateBy,
			}
		}
	}

	// 加载用户的 posts/roles 对象(对齐 NestJS getAuthRole 返回 user.posts/user.roles)
	var userPosts []SysPost
	if err := userPostsQuery(s.DB, userID).Scan(&userPosts).Error; err != nil {
		return nil, err
	}
	if userPosts == nil {
		userPosts = []SysPost{}
	}
	var userRoles []SysRole
	if err := userUndeletedRolesQuery(s.DB, userID).Scan(&userRoles).Error; err != nil {
		return nil, err
	}
	if userRoles == nil {
		userRoles = []SysRole{}
	}

	// 给每个角色加 flag 标记(对齐 NestJS 只返回有限字段,不含 dataScope/updateBy)
	roleVOs := make([]map[string]interface{}, 0, len(allRoles))
	for _, r := range allRoles {
		vo := roleToAddFormVO(r)
		vo["flag"] = userRoleSet[r.RoleID]
		roleVOs = append(roleVOs, vo)
	}

	// 序列化 user 为 map,注入 dept/posts/roles
	userJSON, err := json.Marshal(user)
	if err != nil {
		return nil, err
	}
	var userData map[string]interface{}
	if err := json.Unmarshal(userJSON, &userData); err != nil {
		return nil, err
	}
	userData["dept"] = deptMap
	postVOs := make([]map[string]interface{}, 0, len(userPosts))
	for _, p := range userPosts {
		postVOs = append(postVOs, postToUserVO(p))
	}
	roleUserVOs := make([]map[string]interface{}, 0, len(userRoles))
	for _, r := range userRoles {
		roleUserVOs = append(roleUserVOs, roleToUserVO(r))
	}
	userData["posts"] = postVOs
	userData["roles"] = roleUserVOs

	return map[string]interface{}{
		"user":  userData,
		"roles": roleVOs,
	}, nil
}

// UpdateAuthRole 给用户分配角色(对齐 NestJS sys_user.service.ts:341-357)
func (s *UserService) UpdateAuthRole(userID int, roleIDs []int, updateBy string) error {
	if isSuperAdminUser(userID) {
		return fmt.Errorf("超级管理员账号受保护,不允许该操作")
	}
	if err := s.assertNoSuperAdminRole(roleIDs); err != nil {
		return err
	}
	err := s.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&SysUser{}).Where("user_id = ?", userID).Updates(map[string]interface{}{
			"update_by":   updateBy,
			"update_time": time.Now().UTC(),
		}).Error; err != nil {
			return err
		}
		if err := tx.Table("sys_user_role").Where("`user_id` = ?", userID).Delete(&struct{}{}).Error; err != nil {
			return err
		}
		rows := make([][2]int, 0, len(roleIDs))
		for _, rid := range roleIDs {
			rows = append(rows, [2]int{userID, rid})
		}
		return batchInsertPairs(tx, "sys_user_role", "user_id", "role_id", rows, false)
	})
	if err != nil {
		return err
	}
	return s.invalidateSecurityCache(userID, true)
}

// roleToUserVO 角色嵌入用户响应时返回完整字段(含 updateTime/updateBy/dataScope)
func roleToUserVO(r SysRole) map[string]interface{} {
	return map[string]interface{}{
		"roleId":            r.RoleID,
		"roleName":          r.RoleName,
		"roleKey":           r.RoleKey,
		"roleSort":          r.RoleSort,
		"dataScope":         r.DataScope,
		"menuCheckStrictly": r.MenuCheckStrictly,
		"deptCheckStrictly": r.DeptCheckStrictly,
		"delFlag":           r.DelFlag,
		"status":            r.Status,
		"createTime":        r.CreateTime,
		"updateTime":        r.UpdateTime,
		"createBy":          r.CreateBy,
		"updateBy":          r.UpdateBy,
		"remark":            r.Remark,
	}
}

// roleToAddFormVO 新增用户表单中角色下拉列表的精简 VO(对齐 NestJS getUserInfoForAdd)
func roleToAddFormVO(r SysRole) map[string]interface{} {
	return map[string]interface{}{
		"roleId":     r.RoleID,
		"roleName":   r.RoleName,
		"roleKey":    r.RoleKey,
		"roleSort":   r.RoleSort,
		"status":     r.Status,
		"createTime": r.CreateTime,
		"createBy":   r.CreateBy,
		"remark":     r.Remark,
	}
}

// postToUserVO 岗位嵌入用户响应时返回完整字段(含 updateTime/updateBy)
func postToUserVO(p SysPost) map[string]interface{} {
	return map[string]interface{}{
		"postId":     p.PostID,
		"postCode":   p.PostCode,
		"postName":   p.PostName,
		"postSort":   p.PostSort,
		"status":     p.Status,
		"createTime": p.CreateTime,
		"updateTime": p.UpdateTime,
		"createBy":   p.CreateBy,
		"updateBy":   p.UpdateBy,
		"remark":     p.Remark,
	}
}

// postToAddFormVO 新增用户表单中岗位下拉列表的精简 VO(对齐 NestJS getUserInfoForAdd)
func postToAddFormVO(p SysPost) map[string]interface{} {
	return map[string]interface{}{
		"postId":     p.PostID,
		"postCode":   p.PostCode,
		"postName":   p.PostName,
		"postSort":   p.PostSort,
		"status":     p.Status,
		"createTime": p.CreateTime,
		"createBy":   p.CreateBy,
		"remark":     p.Remark,
	}
}

func joinStrings(ss []string, sep string) string {
	result := ""
	for i, s := range ss {
		if i > 0 {
			result += sep
		}
		result += s
	}
	return result
}

// clearAllUserCacheBatch 跨多个用户合并清缓存:所有用户的 9 个 Del key 合进一个 pipeline
// 在线会话 key 一次性 SCAN 收集后一次 Del
func (s *UserService) clearAllUserCacheBatch(userIDs []int) error {
	if len(userIDs) == 0 {
		return nil
	}
	ctx := context.Background()
	pipe := rds.Client.Pipeline()
	for _, userID := range userIDs {
		pipe.Del(ctx, AdminToken(userID))
		pipe.Del(ctx, AdminTokens(userID))
		pipe.Del(ctx, AdminName(userID))
		pipe.Del(ctx, AdminNickName(userID))
		pipe.Del(ctx, AdminDeptID(userID))
		pipe.Del(ctx, AdminDeptName(userID))
		pipe.Del(ctx, AdminPermissions(userID))
		pipe.Del(ctx, AdminRoleKeys(userID))
		pipe.Del(ctx, AdminRoles(userID))
	}
	if _, err := pipe.Exec(ctx); err != nil {
		return err
	}
	if err := clearAdminOnlineSessionsBatch(ctx, userIDs); err != nil {
		return err
	}
	// 与 invalidateUserSessions 同理:清缓存对已建立的 WS 长连接无效,须广播踢下线
	// 本路径不经 invalidateUserSessions(它是自成一套的批量版),故单独发
	for _, userID := range userIDs {
		kickAdminSessions(ctx, userID, "cache_cleared_batch")
	}
	return nil
}

func (s *UserService) invalidateUserSessions(userID int, bumpVersion bool) error {
	ctx := context.Background()
	pipe := rds.Client.Pipeline()
	pipe.Del(ctx, AdminToken(userID))
	pipe.Del(ctx, AdminTokens(userID))
	if _, err := pipe.Exec(ctx); err != nil {
		return err
	}
	if err := clearAdminOnlineSessions(ctx, userID); err != nil {
		return err
	}
	if bumpVersion {
		if err := bumpAdminVersionIfExists(ctx, userID); err != nil {
			return err
		}
	}
	// 上面清 token/在线会话 + INCR version 只影响"下次握手",对已建立的后台 WS 长连接一律无效
	// 故广播踢下线,让前端重连走完整鉴权.放在这个最内层收口:上层 invalidateSecurityCache 与其余 6 个调用点都经它,逐处写必漏一条
	kickAdminSessions(ctx, userID, "sessions_invalidated")
	return nil
}

// kickAdminSessions 广播踢掉某用户的后台 WS 长连接(两端共享通道,NestJS 侧同名逻辑见 sys_redis_keys.ts kickUserSessions)
// 纯运行态失效通知:发失败只告警不阻断主流程--调用方的清缓存/INCR version 已完成,下次握手照样被拒
func kickAdminSessions(ctx context.Context, userID int, reason string) {
	payload, err := json.Marshal(map[string]interface{}{"userId": userID, "reason": reason})
	if err != nil {
		logger.L.Warnf("[UserService] 会话失效广播序列化失败 user=%d: %v", userID, err)
		return
	}
	if err := rds.Client.Publish(ctx, AdminSessionKickChannel, payload).Err(); err != nil {
		logger.L.Warnf("[UserService] 会话失效广播失败 user=%d: %v", userID, err)
	}
}

func (s *UserService) invalidateSecurityCache(userID int, bumpVersion bool) error {
	ctx := context.Background()
	if err := s.invalidateUserSessions(userID, bumpVersion); err != nil {
		return err
	}
	pipe := rds.Client.Pipeline()
	pipe.Del(ctx, AdminPermissions(userID))
	pipe.Del(ctx, AdminRoleKeys(userID))
	pipe.Del(ctx, AdminRoles(userID))
	pipe.Del(ctx, AdminDeptID(userID))
	pipe.Del(ctx, AdminDeptName(userID))
	if _, err := pipe.Exec(ctx); err != nil {
		return err
	}
	return nil
}

// ClearAllUserCacheBatch 批量清除多个用户的所有缓存(供角色服务在角色权限变更时批量踢人)
func (s *UserService) ClearAllUserCacheBatch(userIDs []int) error {
	return s.clearAllUserCacheBatch(userIDs)
}

// GetUserIDsByRoleID 通过角色 ID 查询该角色下的所有 userId
func (s *UserService) GetUserIDsByRoleID(roleID int) []int {
	var userIDs []int
	if err := s.DB.Table("sys_user_role").Where("`role_id` = ?", roleID).Pluck("user_id", &userIDs).Error; err != nil {
		return nil
	}
	return userIDs
}

type ImportedUserRow struct {
	UserName    string
	NickName    string
	Phonenumber string
	Password    string
	Status      string
}

func (s *UserService) ImportUsers(rows []ImportedUserRow, operator string) ([]int, error) {
	createdIDs := make([]int, 0, len(rows))

	err := s.DB.Transaction(func(tx *gorm.DB) error {
		for _, row := range rows {
			if strings.TrimSpace(row.UserName) == "" || strings.TrimSpace(row.NickName) == "" || strings.TrimSpace(row.Password) == "" {
				return fmt.Errorf("用户账号,用户昵称,用户密码不能为空")
			}

			status := row.Status
			if status == "" {
				status = "0"
			}

			var existing SysUser
			err := tx.Where("user_name = ? AND del_flag = '0'", row.UserName).First(&existing).Error
			if err == nil {
				return fmt.Errorf("用户账号已存在,请检查")
			}
			if err != gorm.ErrRecordNotFound {
				return err
			}

			hash, hashErr := utils.HashBcrypt(row.Password)
			if hashErr != nil {
				return fmt.Errorf("密码加密失败")
			}
			defaultDeptID := 1
			user := SysUser{
				DeptID:      &defaultDeptID,
				UserName:    row.UserName,
				NickName:    row.NickName,
				Phonenumber: row.Phonenumber,
				Password:    hash,
				Salt:        "",
				Status:      status,
			}
			user.CreateBy = operator
			user.UpdateBy = operator
			if createErr := tx.Create(&user).Error; createErr != nil {
				return fmt.Errorf("用户 %q 写入失败（可能存在重复账号或非法字段）", row.UserName)
			}
			createdIDs = append(createdIDs, user.UserID)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return createdIDs, nil
}
