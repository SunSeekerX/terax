package base

import (
	"fmt"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"terax_server/pkg/pagination"
	"terax_server/pkg/response"
	"terax_server/pkg/types"
	"terax_server/pkg/utils"
	"strconv"
	"strings"
)

// ========== RoleHandler ==========

type RoleHandler struct {
	RoleSvc *RoleService
}

func NewRoleHandler(roleSvc *RoleService) *RoleHandler {
	return &RoleHandler{RoleSvc: roleSvc}
}

func (h *RoleHandler) List(c *gin.Context) {
	var req RoleListReq
	c.ShouldBindQuery(&req)
	roles, total, err := h.RoleSvc.List(req)
	if err != nil {
		response.Fail(c, "查询失败")
		return
	}
	// 对齐 NestJS: 只返回这几个字段
	rows := make([]map[string]interface{}, 0, len(roles))
	for _, r := range roles {
		rows = append(rows, map[string]interface{}{
			"roleId":     r.RoleID,
			"roleName":   r.RoleName,
			"roleKey":    r.RoleKey,
			"roleSort":   r.RoleSort,
			"status":     r.Status,
			"createTime": r.CreateTime,
			"createBy":   r.CreateBy,
			"remark":     r.Remark,
		})
	}
	response.OkPage(c, rows, total)
}

func (h *RoleHandler) GetByID(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("roleId"))
	role, err := h.RoleSvc.GetByID(id)
	if err != nil {
		response.Fail(c, "角色不存在")
		return
	}
	response.Ok(c, role)
}

type operatorDataScopeCap struct {
	opUserID  int
	opDeptID  int
	allData   bool
	hasDept   bool
	hasSub    bool
	deptIDSet map[int]struct{}
}

func loadOperatorDataScopeCap(c *gin.Context, db *gorm.DB) (operatorDataScopeCap, error) {
	uid := GetUserID(c)
	capInfo := operatorDataScopeCap{
		opUserID:  uid,
		deptIDSet: make(map[int]struct{}),
	}
	isAdmin, err := HasRole(c.Request.Context(), uid, "admin")
	if err == nil && isAdmin {
		capInfo.allData = true
		return capInfo, nil
	}
	var opRoles []struct {
		RoleID    int    `gorm:"column:role_id"`
		RoleKey   string `gorm:"column:role_key"`
		DataScope string `gorm:"column:data_scope"`
	}
	if err := db.Table("sys_role r").
		Select("r.role_id, r.role_key, r.data_scope").
		Joins("INNER JOIN sys_user_role ur ON ur.role_id = r.role_id").
		Where("ur.user_id = ? AND r.del_flag = '0' AND r.status = '0'", uid).
		Find(&opRoles).Error; err != nil {
		return capInfo, err
	}
	var opDeptID int
	if deptStr, ok := c.Get(CtxDeptID); ok {
		if s, ok := deptStr.(string); ok {
			opDeptID, _ = strconv.Atoi(strings.TrimSpace(s))
		}
	}
	if opDeptID <= 0 {
		var uDept struct {
			DeptID *int `gorm:"column:dept_dept_id"`
		}
		if err := db.Table("sys_user").Select("dept_dept_id").Where("user_id = ?", uid).Take(&uDept).Error; err == nil && uDept.DeptID != nil {
			opDeptID = *uDept.DeptID
		}
	}
	capInfo.opDeptID = opDeptID
	customRoleIDs := make([]int, 0)
	for _, r := range opRoles {
		if r.RoleID == 1 || strings.EqualFold(strings.TrimSpace(r.RoleKey), "admin") || r.DataScope == "1" {
			capInfo.allData = true
			return capInfo, nil
		}
		switch r.DataScope {
		case "2":
			customRoleIDs = append(customRoleIDs, r.RoleID)
		case "3":
			if opDeptID > 0 {
				capInfo.hasDept = true
				capInfo.deptIDSet[opDeptID] = struct{}{}
			}
		case "4":
			if opDeptID > 0 {
				capInfo.hasDept = true
				capInfo.hasSub = true
			}
		}
	}
	if len(customRoleIDs) > 0 {
		var depts []int
		if err := db.Table("sys_role_dept").Where("role_id IN ?", customRoleIDs).Pluck("dept_id", &depts).Error; err != nil {
			return capInfo, err
		}
		for _, did := range depts {
			if did > 0 {
				capInfo.deptIDSet[did] = struct{}{}
			}
		}
	}
	if capInfo.hasSub && opDeptID > 0 {
		var subDepts []int
		likePattern := fmt.Sprintf("%%.%d.%%", opDeptID)
		if err := db.Table("sys_dept").
			Where("del_flag = '0' AND (dept_id = ? OR CONCAT('.', mpath) LIKE ?)", opDeptID, likePattern).
			Pluck("dept_id", &subDepts).Error; err != nil {
			return capInfo, err
		}
		capInfo.deptIDSet[opDeptID] = struct{}{}
		for _, did := range subDepts {
			if did > 0 {
				capInfo.deptIDSet[did] = struct{}{}
			}
		}
	}
	return capInfo, nil
}

func (capInfo operatorDataScopeCap) defaultNewRoleScope() string {
	switch {
	case capInfo.allData:
		return "1"
	case capInfo.hasSub:
		return "4"
	case capInfo.hasDept:
		return "3"
	default:
		return "5"
	}
}

func (capInfo operatorDataScopeCap) allowsTargetDept(deptID int) bool {
	if capInfo.allData {
		return true
	}
	if deptID <= 0 {
		return false
	}
	_, ok := capInfo.deptIDSet[deptID]
	return ok
}

func (capInfo operatorDataScopeCap) allowsTargetUser(userID int, deptID int) bool {
	if capInfo.allData {
		return true
	}
	if deptID > 0 {
		_, ok := capInfo.deptIDSet[deptID]
		return ok
	}
	return userID > 0 && userID == capInfo.opUserID
}

func (capInfo operatorDataScopeCap) allows(targetScope string, roleDeptIDs []int, targetUserDeptIDs ...int) bool {
	if capInfo.allData {
		return true
	}
	switch strings.TrimSpace(targetScope) {
	case "1":
		return false
	case "4":
		if !capInfo.hasSub {
			return false
		}
		for _, did := range targetUserDeptIDs {
			if did <= 0 {
				continue
			}
			if _, ok := capInfo.deptIDSet[did]; !ok {
				return false
			}
		}
		return true
	case "3":
		if !capInfo.hasDept && !capInfo.hasSub {
			return false
		}
		for _, did := range targetUserDeptIDs {
			if did <= 0 {
				continue
			}
			if _, ok := capInfo.deptIDSet[did]; !ok {
				return false
			}
		}
		return true
	case "2":
		if len(roleDeptIDs) == 0 {
			return true
		}
		for _, did := range roleDeptIDs {
			if did <= 0 {
				continue
			}
			if _, ok := capInfo.deptIDSet[did]; !ok {
				return false
			}
		}
		return true
	case "5":
		return true
	default:
		return false
	}
}

func (capInfo operatorDataScopeCap) allowsWithDB(db *gorm.DB, targetScope string, roleDeptIDs []int, targetUserDeptIDs []int) (bool, error) {
	if !capInfo.allows(targetScope, roleDeptIDs, targetUserDeptIDs...) {
		return false, nil
	}
	if capInfo.allData {
		return true, nil
	}
	if strings.TrimSpace(targetScope) == "4" && db != nil {
		for _, did := range uniquePositiveInts(targetUserDeptIDs) {
			var subDepts []int
			likePattern := fmt.Sprintf("%%.%d.%%", did)
			if err := db.Table("sys_dept").
				Where("del_flag = '0' AND (dept_id = ? OR CONCAT('.', mpath) LIKE ?)", did, likePattern).
				Pluck("dept_id", &subDepts).Error; err != nil {
				return false, err
			}
			for _, sid := range subDepts {
				if sid <= 0 {
					continue
				}
				if _, ok := capInfo.deptIDSet[sid]; !ok {
					return false, nil
				}
			}
		}
	}
	return true, nil
}

func loadRoleBoundUserDeptIDs(db *gorm.DB, roleID int) ([]int, error) {
	var depts []int
	if err := db.Table("sys_user_role ur").
		Joins("INNER JOIN sys_user u ON u.user_id = ur.user_id").
		Where("ur.role_id = ? AND u.del_flag = '0' AND u.dept_dept_id IS NOT NULL AND u.dept_dept_id > 0", roleID).
		Distinct("u.dept_dept_id").
		Pluck("u.dept_dept_id", &depts).Error; err != nil {
		return nil, err
	}
	return depts, nil
}

// assertOperatorDataScopeSubset 校验目标数据范围是否不超过操作者自身有效数据权限集合（含目标用户所属部门校验）。
func assertOperatorDataScopeSubset(c *gin.Context, db *gorm.DB, targetScope string, roleDeptIDs []int, targetUserDeptIDs ...int) bool {
	capInfo, err := loadOperatorDataScopeCap(c, db)
	if err != nil {
		response.Fail(c, "校验数据权限范围失败")
		return false
	}
	ok, err := capInfo.allowsWithDB(db, targetScope, roleDeptIDs, targetUserDeptIDs)
	if err != nil {
		response.Fail(c, "校验数据权限范围失败")
		return false
	}
	if !ok {
		response.FailStatus(c, 403, 403, "禁止分配超出自身数据权限范围的角色或部门权限")
		return false
	}
	return true
}

func assertOperatorRoleSubsetWithCap(c *gin.Context, db *gorm.DB, capInfo operatorDataScopeCap, roleIDs []int, targetUserDeptIDs []int, includeRoleBoundUsers bool) bool {
	uniqRoleIDs := uniquePositiveInts(roleIDs)
	if len(uniqRoleIDs) == 0 {
		return true
	}
	var roles []struct {
		RoleID    int    `gorm:"column:role_id"`
		RoleKey   string `gorm:"column:role_key"`
		DataScope string `gorm:"column:data_scope"`
	}
	if err := db.Table("sys_role").Select("role_id, role_key, data_scope").Where("role_id IN ? AND del_flag = '0'", uniqRoleIDs).Find(&roles).Error; err != nil {
		response.Fail(c, "校验角色权限失败")
		return false
	}
	if len(roles) != len(uniqRoleIDs) {
		response.FailStatus(c, 400, 400, "包含不存在或已停用的角色")
		return false
	}
	for _, r := range roles {
		if r.RoleID == 1 || strings.EqualFold(strings.TrimSpace(r.RoleKey), "admin") {
			response.FailStatus(c, 403, 403, "仅超级管理员可分配超级管理员角色")
			return false
		}
		var roleDeptIDs []int
		if r.DataScope == "2" {
			if err := db.Table("sys_role_dept").Where("role_id = ?", r.RoleID).Pluck("dept_id", &roleDeptIDs).Error; err != nil {
				response.Fail(c, "校验角色部门范围失败")
				return false
			}
		}
		effectiveUserDepts := targetUserDeptIDs
		if includeRoleBoundUsers && !capInfo.allData && (r.DataScope == "3" || r.DataScope == "4") {
			boundDepts, err := loadRoleBoundUserDeptIDs(db, r.RoleID)
			if err != nil {
				response.Fail(c, "校验角色关联用户部门失败")
				return false
			}
			if len(boundDepts) > 0 {
				effectiveUserDepts = append(append([]int(nil), targetUserDeptIDs...), boundDepts...)
			}
		}
		ok, err := capInfo.allowsWithDB(db, r.DataScope, roleDeptIDs, effectiveUserDepts)
		if err != nil {
			response.Fail(c, "校验角色数据权限失败")
			return false
		}
		if !ok {
			response.FailStatus(c, 403, 403, "禁止分配超出自身数据权限范围的角色")
			return false
		}
	}
	var perms []string
	if err := db.Table("sys_menu m").
		Joins("INNER JOIN sys_role_menu rm ON rm.menu_id = m.menu_id").
		Where("rm.role_id IN ? AND m.perms <> ''", uniqRoleIDs).
		Distinct("m.perms").
		Pluck("m.perms", &perms).Error; err != nil {
		response.Fail(c, "校验角色菜单权限失败")
		return false
	}
	for _, p := range perms {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if strings.Contains(p, "*") || !HasPermissions(c, []string{p}, "OR") {
			response.FailStatus(c, 403, 403, "禁止分配超出自身权限范围的角色")
			return false
		}
	}
	return true
}

// assertOperatorRoleSubset 校验非超管操作者不得操作超管角色或包含超出自身菜单/数据权限集合的角色。
func assertOperatorRoleSubset(c *gin.Context, db *gorm.DB, roleIDs []int) bool {
	if len(roleIDs) == 0 {
		return true
	}
	uid := GetUserID(c)
	isAdmin, err := HasRole(c.Request.Context(), uid, "admin")
	if err == nil && isAdmin {
		return true
	}
	capInfo, err := loadOperatorDataScopeCap(c, db)
	if err != nil {
		response.Fail(c, "校验角色数据权限失败")
		return false
	}
	return assertOperatorRoleSubsetWithCap(c, db, capInfo, roleIDs, nil, true)
}

// assertOperatorRoleBindForUsers 校验目标用户均属于操作者数据权限范围内，且授予的角色（结合目标用户部门后）不超过操作者自身权限子集。
func assertOperatorRoleBindForUsers(c *gin.Context, db *gorm.DB, roleIDs []int, targetUserIDs []int) bool {
	uid := GetUserID(c)
	isAdmin, err := HasRole(c.Request.Context(), uid, "admin")
	if err == nil && isAdmin {
		return true
	}
	capInfo, err := loadOperatorDataScopeCap(c, db)
	if err != nil {
		response.Fail(c, "校验数据权限范围失败")
		return false
	}
	uniqUserIDs := uniquePositiveInts(targetUserIDs)
	targetDeptIDs := make([]int, 0, len(uniqUserIDs))
	if len(uniqUserIDs) > 0 {
		var users []struct {
			UserID int  `gorm:"column:user_id"`
			DeptID *int `gorm:"column:dept_dept_id"`
		}
		if err := db.Table("sys_user").Select("user_id, dept_dept_id").Where("user_id IN ? AND del_flag = '0'", uniqUserIDs).Find(&users).Error; err != nil {
			response.Fail(c, "校验目标用户部门范围失败")
			return false
		}
		if len(users) != len(uniqUserIDs) {
			response.FailStatus(c, 400, 400, "包含不存在或已删除的用户")
			return false
		}
		for _, u := range users {
			deptID := 0
			if u.DeptID != nil {
				deptID = *u.DeptID
			}
			if !capInfo.allowsTargetUser(u.UserID, deptID) {
				response.FailStatus(c, 403, 403, "禁止跨部门为超出自身数据权限范围的用户分配角色")
				return false
			}
			if deptID > 0 {
				targetDeptIDs = append(targetDeptIDs, deptID)
			}
		}
	}
	return assertOperatorRoleSubsetWithCap(c, db, capInfo, roleIDs, targetDeptIDs, false)
}

// assertOperatorUserWriteScope 校验创建/更新用户时的目标用户原部门、变更后部门与角色数据范围均不超过操作者自身数据权限。
func assertOperatorUserWriteScope(c *gin.Context, db *gorm.DB, existingUserID int, incomingDeptID *int, roleIDs []int) bool {
	uid := GetUserID(c)
	isAdmin, err := HasRole(c.Request.Context(), uid, "admin")
	if err == nil && isAdmin {
		return true
	}
	capInfo, err := loadOperatorDataScopeCap(c, db)
	if err != nil {
		response.Fail(c, "校验数据权限范围失败")
		return false
	}
	effectiveDeptID := 0
	if existingUserID > 0 {
		var existing struct {
			UserID int  `gorm:"column:user_id"`
			DeptID *int `gorm:"column:dept_dept_id"`
		}
		if err := db.Table("sys_user").Select("user_id, dept_dept_id").Where("user_id = ? AND del_flag = '0'", existingUserID).Take(&existing).Error; err != nil {
			response.FailStatus(c, 400, 400, "该用户不存在")
			return false
		}
		existingDeptID := 0
		if existing.DeptID != nil {
			existingDeptID = *existing.DeptID
		}
		if !capInfo.allowsTargetUser(existing.UserID, existingDeptID) {
			response.FailStatus(c, 403, 403, "禁止跨部门操作超出自身数据权限范围的用户")
			return false
		}
		effectiveDeptID = existingDeptID
		if incomingDeptID != nil && *incomingDeptID > 0 && *incomingDeptID != existingDeptID {
			if !capInfo.allowsTargetDept(*incomingDeptID) {
				response.FailStatus(c, 403, 403, "禁止将用户调整至超出自身数据权限范围的部门")
				return false
			}
			effectiveDeptID = *incomingDeptID
		}
	} else if incomingDeptID != nil && *incomingDeptID > 0 {
		if !capInfo.allowsTargetDept(*incomingDeptID) {
			response.FailStatus(c, 403, 403, "禁止在超出自身数据权限范围的部门创建用户")
			return false
		}
		effectiveDeptID = *incomingDeptID
	}
	var targetDepts []int
	if effectiveDeptID > 0 {
		targetDepts = []int{effectiveDeptID}
	}
	return assertOperatorRoleSubsetWithCap(c, db, capInfo, roleIDs, targetDepts, false)
}

func uniquePositiveInts(in []int) []int {
	seen := make(map[int]struct{}, len(in))
	out := make([]int, 0, len(in))
	for _, v := range in {
		if v <= 0 {
			continue
		}
		if _, ok := seen[v]; ok {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	return out
}

func (h *RoleHandler) assertOperatorMenuSubset(c *gin.Context, menuIDs []int) bool {
	if len(menuIDs) == 0 {
		return true
	}
	uid := GetUserID(c)
	isAdmin, err := HasRole(c.Request.Context(), uid, "admin")
	if err == nil && isAdmin {
		return true
	}
	var perms []string
	if err := h.RoleSvc.DB.Table("sys_menu").Where("menu_id IN ? AND perms <> ''", menuIDs).Pluck("perms", &perms).Error; err != nil {
		response.Fail(c, "校验菜单权限失败")
		return false
	}
	for _, p := range perms {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if strings.Contains(p, "*") || !HasPermissions(c, []string{p}, "OR") {
			response.FailStatus(c, 403, 403, "禁止分配超出自身权限范围的菜单权限")
			return false
		}
	}
	return true
}

func (h *RoleHandler) Create(c *gin.Context) {
	var req CreateRoleReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}
	if !h.assertOperatorMenuSubset(c, req.MenuIds) {
		return
	}
	capInfo, err := loadOperatorDataScopeCap(c, h.RoleSvc.DB)
	if err != nil {
		response.Fail(c, "校验数据权限范围失败")
		return
	}
	role := req.ToModel()
	if strings.TrimSpace(role.DataScope) == "" {
		role.DataScope = capInfo.defaultNewRoleScope()
	}
	if !capInfo.allows(role.DataScope, nil) {
		response.FailStatus(c, 403, 403, "禁止创建超出自身数据权限范围的角色")
		return
	}
	operator := GetUserName(c)
	role.CreateBy = operator
	role.UpdateBy = operator
	if err := h.RoleSvc.CreateWithMenus(&role, req.MenuIds); err != nil {
		response.Fail(c, "创建失败")
		return
	}
	response.Created(c, map[string]int{"roleId": role.RoleID})
}

func (h *RoleHandler) Update(c *gin.Context) {
	var req UpdateRoleReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}
	if req.MenuIds != nil && !h.assertOperatorMenuSubset(c, req.MenuIds) {
		return
	}
	if req.RoleID > 0 {
		if !assertOperatorRoleSubset(c, h.RoleSvc.DB, []int{req.RoleID}) {
			return
		}
	}
	role := req.ToModel()
	role.UpdateBy = GetUserName(c)
	if req.MenuIds != nil {
		if err := h.RoleSvc.UpdateWithMenus(&role, req.MenuIds); err != nil {
			response.Fail(c, "更新失败")
			return
		}
	} else {
		if err := h.RoleSvc.Update(&role); err != nil {
			response.Fail(c, "更新失败")
			return
		}
	}
	response.Ok(c)
}

func (h *RoleHandler) Delete(c *gin.Context) {
	idsStr := c.Param("roleIds")
	var ids []int
	for _, s := range strings.Split(idsStr, ",") {
		id, _ := strconv.Atoi(s)
		if id > 0 {
			ids = append(ids, id)
		}
	}
	if err := h.RoleSvc.Delete(ids, GetUserName(c)); err != nil {
		response.Fail(c, "删除失败")
		return
	}
	response.Ok(c)
}

func (h *RoleHandler) Export(c *gin.Context) {
	var req RoleListReq
	if err := c.ShouldBind(&req); err != nil {
		response.BindError(c, err)
		return
	}
	req.PageNum = 1
	req.PageSize = 10000

	roles, _, err := h.RoleSvc.List(req)
	if err != nil {
		response.Fail(c, "导出失败")
		return
	}

	rows := make([]map[string]interface{}, 0, len(roles))
	for _, role := range roles {
		rows = append(rows, map[string]interface{}{
			"roleId":   role.RoleID,
			"roleName": role.RoleName,
			"roleKey":  role.RoleKey,
			"roleSort": role.RoleSort,
			"status":   role.Status,
		})
	}
	content, err := writeExcelWorkbook([]excelColumn{
		{key: "roleId", label: "角色ID"},
		{key: "roleName", label: "角色名称"},
		{key: "roleKey", label: "角色权限字符串"},
		{key: "roleSort", label: "显示顺序"},
		{key: "status", label: "角色状态"},
	}, rows)
	if err != nil {
		response.Fail(c, "导出失败")
		return
	}
	sendExcelFile(c, "role.xlsx", content)
}

// DataScope PUT /system/role/dataScope
func (h *RoleHandler) DataScope(c *gin.Context) {
	var req RoleDataScopeReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}
	if req.RoleID <= 0 {
		response.BadRequest(c, "无效的角色 ID")
		return
	}
	if !assertOperatorRoleSubset(c, h.RoleSvc.DB, []int{req.RoleID}) {
		return
	}
	deptIDs := req.DeptIDs
	if req.DeptCheckStrictly != nil && *req.DeptCheckStrictly && h.RoleSvc.DeptSvc != nil {
		filteredIDs, err := h.RoleSvc.DeptSvc.ListByIdArrFilter(deptIDs)
		if err != nil {
			response.Fail(c, "查询部门权限失败")
			return
		}
		deptIDs = filteredIDs
	}
	var boundUserDeptIDs []int
	if req.DataScope == "3" || req.DataScope == "4" {
		if isAdmin, err := HasRole(c.Request.Context(), GetUserID(c), "admin"); err != nil || !isAdmin {
			var berr error
			boundUserDeptIDs, berr = loadRoleBoundUserDeptIDs(h.RoleSvc.DB, req.RoleID)
			if berr != nil {
				response.Fail(c, "校验角色关联用户部门失败")
				return
			}
		}
	}
	if !assertOperatorDataScopeSubset(c, h.RoleSvc.DB, req.DataScope, deptIDs, boundUserDeptIDs...) {
		return
	}
	if err := h.RoleSvc.UpdateDataScope(req.RoleID, req.DataScope, deptIDs, req.DeptCheckStrictly, GetUserName(c)); err != nil {
		response.Fail(c, "操作失败")
		return
	}
	response.Ok(c)
}

// ChangeStatus PUT /system/role/changeStatus
func (h *RoleHandler) ChangeStatus(c *gin.Context) {
	var req RoleChangeStatusReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}
	if err := h.RoleSvc.ChangeStatus(req.RoleID, req.Status, GetUserName(c)); err != nil {
		response.Fail(c, "操作失败")
		return
	}
	response.Ok(c)
}

// AllocatedList GET /system/role/authUser/allocatedList
func (h *RoleHandler) AllocatedList(c *gin.Context) {
	roleID, _ := strconv.Atoi(c.Query("roleId"))
	pageNum, pageSize := pagination.ParsePageLimit(c, 10, 0)
	users, total, err := h.RoleSvc.AllocatedUserList(roleID, c.Query("userName"), c.Query("phonenumber"), pageNum, pageSize)
	if err != nil {
		response.Fail(c, "查询失败")
		return
	}
	response.OkPage(c, users, total)
}

// UnallocatedList GET /system/role/authUser/unallocatedList
func (h *RoleHandler) UnallocatedList(c *gin.Context) {
	roleID, _ := strconv.Atoi(c.Query("roleId"))
	pageNum, pageSize := pagination.ParsePageLimit(c, 10, 0)
	users, total, err := h.RoleSvc.UnallocatedUserList(roleID, c.Query("userName"), c.Query("phonenumber"), pageNum, pageSize)
	if err != nil {
		response.Fail(c, "查询失败")
		return
	}
	response.OkPage(c, users, total)
}

// CancelAuthUser PUT /system/role/authUser/cancel
func (h *RoleHandler) CancelAuthUser(c *gin.Context) {
	var req CancelAuthUserReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}
	if err := h.RoleSvc.CancelAuthUser(req.RoleID, []int{req.UserID}); err != nil {
		response.Fail(c, "操作失败")
		return
	}
	response.Ok(c)
}

// CancelAllAuthUser PUT /system/role/authUser/cancelAll (query: roleId, userIds)
func (h *RoleHandler) CancelAllAuthUser(c *gin.Context) {
	roleID, _ := strconv.Atoi(c.Query("roleId"))
	userIdsStr := c.Query("userIds")
	var userIDs []int
	for _, s := range strings.Split(userIdsStr, ",") {
		id, _ := strconv.Atoi(strings.TrimSpace(s))
		if id > 0 {
			userIDs = append(userIDs, id)
		}
	}
	if err := h.RoleSvc.CancelAuthUser(roleID, userIDs); err != nil {
		response.Fail(c, "操作失败")
		return
	}
	response.Ok(c)
}

// SelectAllAuthUser PUT /system/role/authUser/selectAll (query: roleId, userIds)
func (h *RoleHandler) SelectAllAuthUser(c *gin.Context) {
	roleID, _ := strconv.Atoi(c.Query("roleId"))
	if roleID <= 0 {
		response.BadRequest(c, "无效的角色 ID")
		return
	}
	userIdsStr := c.Query("userIds")
	var userIDs []int
	for _, s := range strings.Split(userIdsStr, ",") {
		id, _ := strconv.Atoi(strings.TrimSpace(s))
		if id > 0 {
			userIDs = append(userIDs, id)
		}
	}
	if !assertOperatorRoleBindForUsers(c, h.RoleSvc.DB, []int{roleID}, userIDs) {
		return
	}
	if err := h.RoleSvc.SelectAllAuthUser(roleID, userIDs); err != nil {
		response.Fail(c, "操作失败")
		return
	}
	response.Ok(c)
}

// ========== MenuHandler ==========

// menuIsFrame 将 isFrame 字符串转为 int(对齐 NestJS 返回 number)
func menuIsFrame(s types.FlexString) int {
	if s == "0" {
		return 0
	}
	return 1
}

// menuParentIDStr parentId 序列化为字符串(对齐 NestJS ifnull 表达式经 bigNumberStrings 的 string 口径)
func menuParentIDStr(p types.FlexInt) string {
	return strconv.Itoa(int(p))
}

// ptrStrOrNil 解引用 *string,nil 返回 nil(JSON null),非 nil 空字符串也返回 nil(对齐 NestJS nullable 语义)
func ptrStrOrNil(s *string) interface{} {
	if s == nil || *s == "" {
		return nil
	}
	return *s
}

// menuToListVO 菜单列表与详情 VO(对齐 NestJS: 不含 remark/mpath/updateTime/createBy)
func menuToListVO(m SysMenu) map[string]interface{} {
	component := ptrStrOrNil(m.Component)
	query := ptrStrOrNil(m.Query)
	perms := ptrStrOrNil(m.Perms)
	return map[string]interface{}{
		"menuId":     m.MenuID,
		"menuName":   m.MenuName,
		"parentId":   menuParentIDStr(m.ParentID),
		"orderNum":   m.OrderNum,
		"path":       utils.Deref(m.Path, ""), // nil 返回 ""(对齐 NestJS 返回 "" 而非 null)
		"component":  component,
		"query":      query,
		"isFrame":    menuIsFrame(m.IsFrame),
		"isCache":    m.IsCache,
		"menuType":   m.MenuType,
		"visible":    m.Visible,
		"status":     m.Status,
		"perms":      perms,
		"icon":       m.Icon,
		"createTime": m.CreateTime,
	}
}

// menuToExcludeVO 排除列表 VO(上级菜单下拉,字段集比 list 窄,对齐 NestJS outList 白名单)
func menuToExcludeVO(m SysMenu) map[string]interface{} {
	return map[string]interface{}{
		"menuId":     m.MenuID,
		"menuName":   m.MenuName,
		"parentId":   menuParentIDStr(m.ParentID),
		"orderNum":   m.OrderNum,
		"component":  ptrStrOrNil(m.Component),
		"menuType":   m.MenuType,
		"status":     m.Status,
		"perms":      ptrStrOrNil(m.Perms),
		"icon":       m.Icon,
		"createTime": m.CreateTime,
	}
}

type MenuHandler struct {
	MenuSvc *MenuService
}

func NewMenuHandler(menuSvc *MenuService) *MenuHandler {
	return &MenuHandler{MenuSvc: menuSvc}
}

func (h *MenuHandler) List(c *gin.Context) {
	menuName := c.Query("menuName")
	status := c.Query("status")
	menus, err := h.MenuSvc.ListMenus(menuName, status)
	if err != nil {
		response.Fail(c, "查询失败")
		return
	}
	rows := make([]map[string]interface{}, 0, len(menus))
	for _, m := range menus {
		rows = append(rows, menuToListVO(m))
	}
	response.Ok(c, rows)
}

func (h *MenuHandler) GetByID(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("menuId"))
	menu, err := h.MenuSvc.GetMenuByID(id)
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			response.Ok(c)
			return
		}
		response.Fail(c, "查询失败")
		return
	}
	response.Ok(c, menuToListVO(*menu))
}

func (h *MenuHandler) assertSafeMenuPerms(c *gin.Context, perms *string) bool {
	if perms == nil {
		return true
	}
	trimmed := strings.TrimSpace(*perms)
	if trimmed == "" {
		return true
	}
	isAdmin, err := HasRole(c.Request.Context(), GetUserID(c), "admin")
	if err == nil && isAdmin {
		return true
	}
	if strings.Contains(trimmed, "*") {
		response.FailStatus(c, 403, 403, "仅超级管理员可配置通配权限标识")
		return false
	}
	if !HasPermissions(c, []string{trimmed}, "OR") {
		response.FailStatus(c, 403, 403, "禁止配置超出自身权限范围的菜单权限标识")
		return false
	}
	return true
}

func (h *MenuHandler) Create(c *gin.Context) {
	var menu SysMenu
	if err := c.ShouldBindJSON(&menu); err != nil {
		response.BindError(c, err)
		return
	}
	if !h.assertSafeMenuPerms(c, menu.Perms) {
		return
	}
	operator := GetUserName(c)
	menu.CreateBy = operator
	menu.UpdateBy = operator
	if err := h.MenuSvc.CreateMenu(&menu); err != nil {
		response.Fail(c, "创建失败")
		return
	}
	response.Created(c, map[string]int{"menuId": menu.MenuID})
}

func (h *MenuHandler) Update(c *gin.Context) {
	var menu SysMenu
	if err := c.ShouldBindJSON(&menu); err != nil {
		response.BindError(c, err)
		return
	}
	if !h.assertSafeMenuPerms(c, menu.Perms) {
		return
	}
	menu.UpdateBy = GetUserName(c)
	if err := h.MenuSvc.UpdateMenu(&menu); err != nil {
		response.Fail(c, "更新失败")
		return
	}
	response.Ok(c)
}

func (h *MenuHandler) Delete(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("menuId"))
	if err := h.MenuSvc.DeleteMenu(id); err != nil {
		response.Fail(c, "删除失败")
		return
	}
	response.Ok(c)
}

// ListExclude GET /system/menu/list/exclude/:menuId - 排除自身及子菜单
func (h *MenuHandler) ListExclude(c *gin.Context) {
	menuID, _ := strconv.Atoi(c.Param("menuId"))
	menus, err := h.MenuSvc.ListMenusExclude(menuID)
	if err != nil {
		response.Fail(c, "查询失败")
		return
	}
	rows := make([]map[string]interface{}, 0, len(menus))
	for _, m := range menus {
		rows = append(rows, menuToExcludeVO(m))
	}
	response.Ok(c, rows)
}

// Treeselect GET /system/menu/treeselect
func (h *MenuHandler) Treeselect(c *gin.Context) {
	tree, err := h.MenuSvc.MenuTreeselect()
	if err != nil {
		response.Fail(c, "查询失败")
		return
	}
	response.Ok(c, tree)
}

// RoleMenuTreeselect GET /system/menu/roleMenuTreeselect/:roleId
func (h *MenuHandler) RoleMenuTreeselect(c *gin.Context) {
	roleID, _ := strconv.Atoi(c.Param("roleId"))
	data, err := h.MenuSvc.RoleMenuTreeselect(roleID)
	if err != nil {
		response.Fail(c, "查询失败")
		return
	}
	response.Ok(c, data)
}
