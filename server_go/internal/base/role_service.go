package base

import (
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"terax_server/pkg/pagination"
	"terax_server/pkg/types"
	"terax_server/pkg/utils"
)

// batchInsertPairs 二元关联按 1000 行分批写入,ignore 保留幂等授权语义.
func batchInsertPairs(tx *gorm.DB, table, col1, col2 string, rows [][2]int, ignore bool) error {
	if len(rows) == 0 {
		return nil
	}
	query := tx.Table(table)
	if ignore {
		query = query.Clauses(clause.Insert{Modifier: "IGNORE"})
	}
	values := make([]map[string]interface{}, 0, len(rows))
	for _, row := range rows {
		values = append(values, map[string]interface{}{col1: row[0], col2: row[1]})
	}
	return query.CreateInBatches(values, 1000).Error
}

type RoleService struct {
	DB      *gorm.DB
	UserSvc *UserService
	DeptSvc *DeptService
}

func NewRoleService(db *gorm.DB) *RoleService {
	return &RoleService{DB: db}
}

// SetUserService 注入 UserService(避免循环依赖,在 routes.go 中调用)
func (s *RoleService) SetUserService(userSvc *UserService) {
	s.UserSvc = userSvc
}

// clearAffectedUsers 清除角色下所有用户的缓存(踢下线)
func (s *RoleService) clearAffectedUsers(roleID int) error {
	if s.UserSvc == nil {
		return nil
	}
	userIDs := s.UserSvc.GetUserIDsByRoleID(roleID)
	return s.UserSvc.ClearAllUserCacheBatch(userIDs)
}

type RoleListReq struct {
	RoleName  string `form:"roleName"`
	RoleKey   string `form:"roleKey"`
	Status    string `form:"status"`
	BeginTime string `form:"params[beginTime]"`
	EndTime   string `form:"params[endTime]"`
	PageNum   int    `form:"pageNum,default=1"`
	PageSize  int    `form:"pageSize,default=10"`
}

func (s *RoleService) List(req RoleListReq) ([]SysRole, int64, error) {
	var roles []SysRole
	var total int64
	q := s.DB.Where("del_flag = '0'")
	if req.RoleName != "" {
		q = q.Where("role_name LIKE ? ESCAPE '!'", "%"+utils.SanitizeLikeMysql(req.RoleName)+"%")
	}
	if req.RoleKey != "" {
		q = q.Where("role_key LIKE ? ESCAPE '!'", "%"+utils.SanitizeLikeMysql(req.RoleKey)+"%")
	}
	if req.Status != "" {
		q = q.Where("status = ?", req.Status)
	}
	if req.BeginTime != "" {
		q = q.Where("create_time >= ?", req.BeginTime)
	}
	if req.EndTime != "" {
		q = q.Where("create_time < DATE_ADD(?, INTERVAL 1 DAY)", req.EndTime)
	}
	if err := q.Model(&SysRole{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	offset := pagination.Offset(req.PageNum, req.PageSize)
	err := q.Offset(offset).Limit(req.PageSize).Order("role_sort").Find(&roles).Error
	return roles, total, err
}

func (s *RoleService) GetByID(roleID int) (*SysRole, error) {
	var role SysRole
	err := s.DB.Where("role_id = ?", roleID).First(&role).Error
	return &role, err
}

// CreateWithMenus 在一个事务里创建角色并写菜单关联
func (s *RoleService) CreateWithMenus(role *SysRole, menuIDs []int) error {
	role.RoleKey = strings.TrimSpace(role.RoleKey)
	if role.RoleKey == "" || strings.EqualFold(role.RoleKey, "admin") {
		return fmt.Errorf("禁止创建超级管理员或空权限字符角色")
	}
	var dup int64
	if err := s.DB.Model(&SysRole{}).Where("LOWER(role_key) = LOWER(?) AND del_flag = '0'", role.RoleKey).Count(&dup).Error; err != nil {
		return err
	}
	if dup > 0 {
		return fmt.Errorf("角色权限字符已存在")
	}
	err := s.DB.Transaction(func(tx *gorm.DB) error {
		now := time.Now().UTC()
		role.CreateTime = types.FlexTime{Time: now}
		role.UpdateTime = types.FlexTime{Time: now}
		if err := tx.Create(role).Error; err != nil {
			return err
		}
		menuRows := make([][2]int, 0, len(menuIDs))
		for _, mid := range menuIDs {
			menuRows = append(menuRows, [2]int{role.RoleID, mid})
		}
		return batchInsertPairs(tx, "sys_role_menu", "role_id", "menu_id", menuRows, false)
	})
	return err
}

// isSuperAdminRole 超级管理员角色(role_key='admin' 或 role_id=1)是权限锚点,禁止修改/删除
func (s *RoleService) isSuperAdminRole(roleID int) bool {
	var role SysRole
	if err := s.DB.Select("role_id", "role_key").Where("role_id = ?", roleID).First(&role).Error; err != nil {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(role.RoleKey), "admin") || role.RoleID == 1
}

func (s *RoleService) validateRoleKeyForUpdate(role *SysRole) error {
	role.RoleKey = strings.TrimSpace(role.RoleKey)
	if role.RoleKey == "" || strings.EqualFold(role.RoleKey, "admin") {
		return fmt.Errorf("禁止将角色权限字符修改为超级管理员标识")
	}
	var dup int64
	if err := s.DB.Model(&SysRole{}).Where("LOWER(role_key) = LOWER(?) AND role_id <> ? AND del_flag = '0'", role.RoleKey, role.RoleID).Count(&dup).Error; err != nil {
		return err
	}
	if dup > 0 {
		return fmt.Errorf("角色权限字符已存在")
	}
	return nil
}

func (s *RoleService) Update(role *SysRole) error {
	if s.isSuperAdminRole(role.RoleID) {
		return fmt.Errorf("超级管理员角色受保护,不允许修改或删除")
	}
	if err := s.validateRoleKeyForUpdate(role); err != nil {
		return err
	}
	updates := map[string]interface{}{
		"role_name":           role.RoleName,
		"role_key":            role.RoleKey,
		"role_sort":           role.RoleSort,
		"status":              role.Status,
		"menu_check_strictly": role.MenuCheckStrictly,
		"dept_check_strictly": role.DeptCheckStrictly,
		"remark":              role.Remark,
		"update_by":           role.UpdateBy,
		"update_time":         time.Now().UTC(),
	}
	if err := s.DB.Model(&SysRole{}).Where("role_id = ?", role.RoleID).Updates(updates).Error; err != nil {
		return err
	}
	return s.clearAffectedUsers(role.RoleID)
}

// UpdateWithMenus 在一个事务里更新角色并重写菜单关联
func (s *RoleService) UpdateWithMenus(role *SysRole, menuIDs []int) error {
	if s.isSuperAdminRole(role.RoleID) {
		return fmt.Errorf("超级管理员角色受保护,不允许修改或删除")
	}
	if err := s.validateRoleKeyForUpdate(role); err != nil {
		return err
	}
	err := s.DB.Transaction(func(tx *gorm.DB) error {
		updates := map[string]interface{}{
			"role_name":           role.RoleName,
			"role_key":            role.RoleKey,
			"role_sort":           role.RoleSort,
			"status":              role.Status,
			"menu_check_strictly": role.MenuCheckStrictly,
			"dept_check_strictly": role.DeptCheckStrictly,
			"remark":              role.Remark,
			"update_by":           role.UpdateBy,
			"update_time":         time.Now().UTC(),
		}
		if err := tx.Model(&SysRole{}).Where("role_id = ?", role.RoleID).Updates(updates).Error; err != nil {
			return err
		}
		if err := tx.Table("sys_role_menu").Where("`role_id` = ?", role.RoleID).Delete(&struct{}{}).Error; err != nil {
			return err
		}
		menuRows := make([][2]int, 0, len(menuIDs))
		for _, mid := range menuIDs {
			menuRows = append(menuRows, [2]int{role.RoleID, mid})
		}
		return batchInsertPairs(tx, "sys_role_menu", "role_id", "menu_id", menuRows, false)
	})
	if err != nil {
		return err
	}
	return s.clearAffectedUsers(role.RoleID)
}

func (s *RoleService) Delete(roleIDs []int, updateBy string) error {
	for _, rid := range roleIDs {
		if s.isSuperAdminRole(rid) {
			return fmt.Errorf("超级管理员角色受保护,不允许修改或删除")
		}
	}
	if err := s.DB.Model(&SysRole{}).Where("role_id IN ?", roleIDs).
		Updates(map[string]interface{}{
			"del_flag":    "2",
			"update_by":   updateBy,
			"update_time": time.Now().UTC(),
		}).Error; err != nil {
		return err
	}
	// 删除角色后清除受影响用户缓存
	for _, rid := range roleIDs {
		if err := s.clearAffectedUsers(rid); err != nil {
			return err
		}
	}
	return nil
}

// UpdateDataScope 更新角色数据权限;deptCheckStrictly 非 nil 才落库.
func (s *RoleService) UpdateDataScope(roleID int, dataScope string, deptIDs []int, deptCheckStrictly *bool, updateBy string) error {
	if s.isSuperAdminRole(roleID) {
		return fmt.Errorf("超级管理员角色受保护,不允许修改或删除")
	}
	err := s.DB.Transaction(func(tx *gorm.DB) error {
		updates := map[string]interface{}{
			"data_scope":  dataScope,
			"update_by":   updateBy,
			"update_time": time.Now().UTC(),
		}
		if deptCheckStrictly != nil {
			updates["dept_check_strictly"] = *deptCheckStrictly
		}
		if err := tx.Model(&SysRole{}).Where("role_id = ?", roleID).Updates(updates).Error; err != nil {
			return err
		}
		if err := tx.Table("sys_role_dept").Where("`role_id` = ?", roleID).Delete(&struct{}{}).Error; err != nil {
			return err
		}
		deptRows := make([][2]int, 0, len(deptIDs))
		for _, did := range deptIDs {
			deptRows = append(deptRows, [2]int{roleID, did})
		}
		return batchInsertPairs(tx, "sys_role_dept", "role_id", "dept_id", deptRows, false)
	})
	if err != nil {
		return err
	}
	return s.clearAffectedUsers(roleID)
}

// ChangeStatus 修改角色状态
func (s *RoleService) ChangeStatus(roleID int, status, updateBy string) error {
	if s.isSuperAdminRole(roleID) {
		return fmt.Errorf("超级管理员角色受保护,不允许修改或删除")
	}
	if err := s.DB.Model(&SysRole{}).Where("role_id = ?", roleID).
		Updates(map[string]interface{}{
			"status":      status,
			"update_by":   updateBy,
			"update_time": time.Now().UTC(),
		}).Error; err != nil {
		return err
	}
	// 对齐 NestJS:只有停用角色时才踢相关用户下线
	if status == "1" {
		return s.clearAffectedUsers(roleID)
	}
	return nil
}

// AllocatedUserList 查询角色下已分配的用户
func (s *RoleService) AllocatedUserList(roleID int, userName, phonenumber string, pageNum, pageSize int) ([]SysUser, int64, error) {
	users := make([]SysUser, 0)
	var total int64
	q := s.DB.Table("sys_user u").
		Joins("INNER JOIN sys_user_role ur ON ur.user_id = u.user_id").
		Where("ur.role_id = ? AND u.del_flag = '0'", roleID)
	if userName != "" {
		q = q.Where("u.user_name LIKE ? ESCAPE '!'", "%"+utils.SanitizeLikeMysql(userName)+"%")
	}
	if phonenumber != "" {
		q = q.Where("u.phonenumber LIKE ? ESCAPE '!'", "%"+utils.SanitizeLikeMysql(phonenumber)+"%")
	}
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	err := q.Select("u.*").Offset(pagination.Offset(pageNum, pageSize)).Limit(pageSize).Find(&users).Error
	return users, total, err
}

// UnallocatedUserList 查询角色下未分配的用户
func (s *RoleService) UnallocatedUserList(roleID int, userName, phonenumber string, pageNum, pageSize int) ([]SysUser, int64, error) {
	users := make([]SysUser, 0)
	var total int64
	q := s.DB.Table("sys_user u").
		Where("u.del_flag = '0' AND u.user_id NOT IN (SELECT user_id FROM sys_user_role WHERE role_id = ?)", roleID)
	if userName != "" {
		q = q.Where("u.user_name LIKE ? ESCAPE '!'", "%"+utils.SanitizeLikeMysql(userName)+"%")
	}
	if phonenumber != "" {
		q = q.Where("u.phonenumber LIKE ? ESCAPE '!'", "%"+utils.SanitizeLikeMysql(phonenumber)+"%")
	}
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	err := q.Select("u.*").Offset(pagination.Offset(pageNum, pageSize)).Limit(pageSize).Find(&users).Error
	return users, total, err
}

// CancelAuthUser 取消用户角色授权
func (s *RoleService) CancelAuthUser(roleID int, userIDs []int) error {
	if s.isSuperAdminRole(roleID) {
		return fmt.Errorf("超级管理员角色成员受保护,不允许变更")
	}
	if err := s.DB.Table("sys_user_role").Where("`role_id` = ? AND `user_id` IN ?", roleID, userIDs).Delete(&struct{}{}).Error; err != nil {
		return err
	}
	// 取消授权后清除受影响用户缓存
	if s.UserSvc != nil {
		return s.UserSvc.ClearAllUserCacheBatch(userIDs)
	}
	return nil
}

// SelectAllAuthUser 给角色批量分配用户
func (s *RoleService) SelectAllAuthUser(roleID int, userIDs []int) error {
	if s.isSuperAdminRole(roleID) {
		return fmt.Errorf("超级管理员角色成员受保护,不允许变更")
	}
	err := s.DB.Transaction(func(tx *gorm.DB) error {
		userRoleRows := make([][2]int, 0, len(userIDs))
		for _, uid := range userIDs {
			userRoleRows = append(userRoleRows, [2]int{uid, roleID})
		}
		return batchInsertPairs(tx, "sys_user_role", "user_id", "role_id", userRoleRows, true)
	})
	if err != nil {
		return err
	}
	// 分配角色后清除受影响用户缓存
	if s.UserSvc != nil {
		return s.UserSvc.ClearAllUserCacheBatch(userIDs)
	}
	return nil
}

// RoleMenuTreeselect 获取角色菜单树
func (s *RoleService) RoleMenuTreeselect(roleID int) (map[string]interface{}, error) {
	var checkedKeys []int
	if err := s.DB.Table("sys_role_menu rm").
		Joins("INNER JOIN sys_menu m ON m.menu_id = rm.menu_id").
		Where("rm.role_id = ?", roleID).
		Pluck("rm.menu_id", &checkedKeys).Error; err != nil {
		return nil, err
	}

	return map[string]interface{}{
		"checkedKeys": checkedKeys,
	}, nil
}
