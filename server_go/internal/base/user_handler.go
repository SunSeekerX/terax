package base

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"terax_server/pkg/response"
)

type UserHandler struct {
	UserSvc   *UserService
	ConfigSvc *ConfigService
	UiPrefSvc *UiPrefService
}

func NewUserHandler(userSvc *UserService) *UserHandler {
	return &UserHandler{UserSvc: userSvc}
}

func (h *UserHandler) beginAudit(c *gin.Context, action string, ids []int) func(bool, []int, bool) {
	before := userAuditSnapshot{State: "not_applicable", Users: nil}
	if len(ids) > 0 {
		before = h.UserSvc.auditSnapshot(c.Request.Context(), ids)
	}
	if before.State == "unknown" {
		response.ServiceUnavailable(c, "变更前状态无法审计,操作未执行")
		c.Abort()
	}
	detail := map[string]interface{}{"action": action, "resource": "system_user", "targetIds": ids, "phase": "attempted", "before": before}
	if requested, ok := c.Get("security_audit_requested_changes"); ok {
		detail["requestedChanges"] = requested
	}
	SetAPIAccessAuditDetail(c, detail)
	if err := PrepareRequestSecurityAudit(c, detail); err != nil {
		response.ServiceUnavailable(c, "安全审计暂不可用,操作未执行")
		c.Abort()
	}
	return func(completed bool, targetIDs []int, passwordChanged bool) {
		detail["targetIds"] = targetIDs
		detail["phase"] = "failed"
		if completed {
			detail["phase"] = "completed"
		}
		after := userAuditSnapshot{State: "unknown", Users: nil}
		if len(targetIDs) > 0 {
			after = h.UserSvc.auditSnapshot(c.Request.Context(), targetIDs)
		}
		detail["after"] = after
		if completed && passwordChanged && after.State == "known" && len(after.Users) > 0 {
			detail["passwordChanged"] = true
		}
		SetAPIAccessAuditDetail(c, detail)
	}
}

// List GET /system/user/list
func (h *UserHandler) List(c *gin.Context) {
	var req UserListReq
	if err := c.ShouldBindQuery(&req); err != nil {
		response.BindError(c, err)
		return
	}
	// 从 DataScope middleware 取数据权限条件
	dataScope, _ := c.Get(CtxDataScope)
	dataScopeStr, _ := dataScope.(string)
	users, total, err := h.UserSvc.List(req, dataScopeStr)
	if err != nil {
		response.Fail(c, "查询失败")
		return
	}
	response.OkPage(c, users, total)
}

// GetByID GET /system/user/:userId
func (h *UserHandler) GetByID(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("userId"))
	user, err := h.UserSvc.GetByID(id)
	if err != nil {
		response.Fail(c, "用户不存在")
		return
	}
	response.Ok(c, user)
}

// Create POST /system/user
func (h *UserHandler) Create(c *gin.Context) {
	var req CreateUserReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}
	if !assertOperatorUserWriteScope(c, h.UserSvc.DB, 0, req.User.DeptID, req.RoleIds) {
		return
	}
	req.User.CreateBy = GetUserName(c)
	audit, completed := h.beginAudit(c, "user_created", nil), false
	if c.IsAborted() {
		return
	}
	defer func() {
		ids := []int{}
		if completed {
			ids = []int{req.User.UserID}
		}
		audit(completed, ids, req.User.Password != "")
	}()
	if err := h.UserSvc.CreateWithRelations(&req); err != nil {
		msg := err.Error()
		if msg == "该用户名已存在,请更换" || msg == "密码加密失败" {
			response.Fail(c, msg)
		} else {
			response.Fail(c, "创建失败")
		}
		return
	}
	completed = true
	response.Created(c, map[string]int{"userId": req.User.UserID})
}

// Update PUT /system/user
func (h *UserHandler) Update(c *gin.Context) {
	var req UpdateUserReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}
	if !assertOperatorUserWriteScope(c, h.UserSvc.DB, req.User.UserID, req.User.DeptID, req.RoleIds) {
		return
	}
	req.User.UpdateBy = GetUserName(c)
	ids := []int{req.User.UserID}
	audit, completed := h.beginAudit(c, "user_updated", ids), false
	if c.IsAborted() {
		return
	}
	defer func() { audit(completed, ids, false) }()
	if err := h.UserSvc.UpdateWithRelations(&req); err != nil {
		response.Fail(c, "更新失败")
		return
	}
	completed = true
	response.Ok(c)
}

// Delete DELETE /system/user/:userIds
func (h *UserHandler) Delete(c *gin.Context) {
	idsStr := c.Param("userIds")
	var ids []int
	for _, s := range strings.Split(idsStr, ",") {
		id, _ := strconv.Atoi(s)
		if id > 0 {
			ids = append(ids, id)
		}
	}
	audit, completed := h.beginAudit(c, "user_deleted", ids), false
	if c.IsAborted() {
		return
	}
	defer func() { audit(completed, ids, false) }()
	if err := h.UserSvc.Delete(ids, GetUserName(c)); err != nil {
		response.Fail(c, "删除失败")
		return
	}
	completed = true
	response.Ok(c)
}

// ResetPwd PUT /system/user/resetPwd
func (h *UserHandler) ResetPwd(c *gin.Context) {
	var req ResetPwdReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}
	ids := []int{req.UserID}
	audit, completed := h.beginAudit(c, "user_password_reset", ids), false
	if c.IsAborted() {
		return
	}
	defer func() { audit(completed, ids, true) }()
	if err := h.UserSvc.ResetPassword(req.UserID, req.Password, GetUserName(c)); err != nil {
		response.Fail(c, "重置失败")
		return
	}
	completed = true
	response.Ok(c)
}

// ChangeStatus PUT /system/user/changeStatus
func (h *UserHandler) ChangeStatus(c *gin.Context) {
	var req UserChangeStatusReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}
	ids := []int{req.UserID}
	audit, completed := h.beginAudit(c, "user_status_changed", ids), false
	if c.IsAborted() {
		return
	}
	defer func() { audit(completed, ids, false) }()
	if err := h.UserSvc.UpdateStatus(req.UserID, req.Status, GetUserName(c)); err != nil {
		response.Fail(c, "操作失败")
		return
	}
	completed = true
	response.Ok(c)
}

func (h *UserHandler) Export(c *gin.Context) {
	var req UserListReq
	if err := c.ShouldBind(&req); err != nil {
		response.BindError(c, err)
		return
	}
	req.PageNum = 1
	req.PageSize = 10000

	dataScope, _ := c.Get(CtxDataScope)
	dataScopeStr, _ := dataScope.(string)
	users, _, err := h.UserSvc.List(req, dataScopeStr)
	if err != nil {
		response.Fail(c, "导出失败")
		return
	}

	rows := make([]map[string]interface{}, 0, len(users))
	for _, user := range users {
		rows = append(rows, map[string]interface{}{
			"userId":      user.UserID,
			"userName":    user.UserName,
			"nickName":    user.NickName,
			"phonenumber": user.Phonenumber,
			"status":      user.Status,
		})
	}
	content, err := writeExcelWorkbook([]excelColumn{
		{key: "userId", label: "用户Id"},
		{key: "userName", label: "用户账号"},
		{key: "nickName", label: "用户昵称"},
		{key: "phonenumber", label: "手机号码"},
		{key: "status", label: "帐号状态"},
	}, rows)
	if err != nil {
		response.Fail(c, "导出失败")
		return
	}
	sendExcelFile(c, "user.xlsx", content)
}

func (h *UserHandler) ImportTemplate(c *gin.Context) {
	content, err := writeExcelTemplate(
		[]string{"userName", "nickName", "phonenumber", "password", "status"},
		[]string{"用户账号", "用户昵称", "手机号码", "密码", "帐号状态"},
	)
	if err != nil {
		response.Fail(c, "生成模板失败")
		return
	}
	sendExcelFile(c, "user_template.xlsx", content)
}

func (h *UserHandler) ImportData(c *gin.Context) {
	fileHeader, err := c.FormFile("file")
	if err != nil {
		response.Fail(c, "请选择导入文件")
		return
	}
	rows, err := readExcelRows(fileHeader)
	if err != nil || len(rows) < 2 {
		response.Fail(c, "文件格式错误")
		return
	}

	expected := []string{"userName", "nickName", "phonenumber", "password", "status"}
	for index, key := range expected {
		if index >= len(rows[0]) || strings.TrimSpace(rows[0][index]) != key {
			response.Fail(c, "文件格式错误")
			return
		}
	}

	importRows := make([]ImportedUserRow, 0, len(rows))
	for _, row := range rows[2:] {
		if len(row) == 0 {
			continue
		}
		record := ImportedUserRow{}
		if len(row) > 0 {
			record.UserName = strings.TrimSpace(row[0])
		}
		if len(row) > 1 {
			record.NickName = strings.TrimSpace(row[1])
		}
		if len(row) > 2 {
			record.Phonenumber = strings.TrimSpace(row[2])
		}
		if len(row) > 3 {
			record.Password = strings.TrimSpace(row[3])
		}
		if len(row) > 4 {
			record.Status = strings.TrimSpace(row[4])
		}
		if record.UserName == "" && record.NickName == "" && record.Phonenumber == "" && record.Password == "" && record.Status == "" {
			continue
		}
		importRows = append(importRows, record)
	}

	targets := make([]map[string]interface{}, 0, len(importRows))
	for _, row := range importRows {
		targets = append(targets, map[string]interface{}{"userName": row.UserName, "nickName": row.NickName, "status": row.Status})
	}
	if err := PrepareRequestSecurityAudit(c, map[string]interface{}{"action": "users_imported", "resource": "system_user", "requestedTargets": targets, "phase": "attempted"}); err != nil {
		response.ServiceUnavailable(c, "安全审计暂不可用,操作未执行")
		return
	}
	createdIDs, importErr := h.UserSvc.ImportUsers(importRows, GetUserName(c))
	detail := map[string]interface{}{"action": "users_imported", "resource": "system_user", "requestedTargets": targets, "targetIds": createdIDs, "createdCount": len(createdIDs), "phase": "failed"}
	if importErr == nil {
		detail["phase"] = "completed"
		detail["after"] = h.UserSvc.auditSnapshot(c.Request.Context(), createdIDs)
	}
	SetAPIAccessAuditDetail(c, detail)
	if importErr != nil {
		response.Fail(c, importErr.Error())
		return
	}
	response.OkMsg(c, fmt.Sprintf("导入成功,共新增 %d 条", len(createdIDs)))
}

// GetPostAndRole GET /system/user - 新增/编辑弹窗获取角色和岗位列表
func (h *UserHandler) GetPostAndRole(c *gin.Context) {
	data, err := h.UserSvc.GetUserWithRolesAndPosts(0)
	if err != nil {
		response.Fail(c, "查询失败")
		return
	}
	response.Ok(c, data)
}

// GetUserInfoByID GET /system/user/:userId - 编辑时带用户信息
func (h *UserHandler) GetUserInfoByID(c *gin.Context) {
	userID, _ := strconv.Atoi(c.Param("userId"))
	if userID <= 0 {
		response.Fail(c, "参数错误")
		return
	}
	data, err := h.UserSvc.GetUserWithRolesAndPosts(userID)
	if err != nil {
		response.Fail(c, "查询失败")
		return
	}
	response.Ok(c, data)
}

// GetProfile GET /system/user/profile
func (h *UserHandler) GetProfile(c *gin.Context) {
	userID := GetUserID(c)
	data, err := h.UserSvc.GetProfile(userID)
	if err != nil {
		response.Fail(c, "获取用户信息失败")
		return
	}
	response.Ok(c, data)
}

// PaginationPref GET /system/user/pref/pagination - 个人分页偏好(挡位配置 + 各位置选择的 pageSize),登录即可访问
func (h *UserHandler) PaginationPref(c *gin.Context) {
	userID := GetUserID(c)
	configValue, err := h.ConfigSvc.GetByKey("pagination_page_sizes_admin")
	if err != nil {
		response.Fail(c, "查询失败")
		return
	}
	prefMap, err := h.UiPrefSvc.GetPagination(userID)
	if err != nil {
		response.Fail(c, "查询失败")
		return
	}
	response.Ok(c, gin.H{"pageSizes": ParsePageSizes(configValue), "pagination": prefMap})
}

// UpdatePaginationPref PUT /system/user/pref/pagination - 保存个人某位置选择的 pageSize
func (h *UserHandler) UpdatePaginationPref(c *gin.Context) {
	var req UpdatePaginationPrefReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}
	userID := GetUserID(c)
	if err := h.UiPrefSvc.SetPagination(userID, req.Key, req.Size); err != nil {
		response.Fail(c, "保存失败")
		return
	}
	response.Ok(c, nil)
}

// UpdateProfile PUT /system/user/profile
func (h *UserHandler) UpdateProfile(c *gin.Context) {
	var req map[string]interface{}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}
	userID := GetUserID(c)
	// 只允许更新安全字段
	allowed := map[string]string{
		"nickName":    "nick_name",
		"email":       "email",
		"phonenumber": "phonenumber",
		"sex":         "sex",
	}
	updates := make(map[string]interface{})
	for jsonKey, dbCol := range allowed {
		if v, ok := req[jsonKey]; ok {
			updates[dbCol] = v
		}
	}
	if len(updates) == 0 {
		response.Ok(c)
		return
	}
	ids := []int{userID}
	audit, completed := h.beginAudit(c, "user_profile_updated", ids), false
	if c.IsAborted() {
		return
	}
	defer func() { audit(completed, ids, false) }()
	if err := h.UserSvc.UpdateProfile(userID, updates); err != nil {
		response.Fail(c, "更新失败")
		return
	}
	completed = true
	response.Ok(c)
}

// UpdatePwd PUT /system/user/profile/updatePwd
func (h *UserHandler) UpdatePwd(c *gin.Context) {
	var req UpdatePwdReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}
	userID := GetUserID(c)
	ids := []int{userID}
	audit, completed := h.beginAudit(c, "user_password_changed", ids), false
	if c.IsAborted() {
		return
	}
	defer func() { audit(completed, ids, true) }()
	if err := h.UserSvc.UpdateSelfPassword(userID, req.OldPassword, req.NewPassword); err != nil {
		response.Fail(c, err.Error())
		return
	}
	completed = true
	response.Ok(c)
}

// UploadAvatar POST /system/user/profile/avatar
// 解析前以 ContentLength + MaxBytesReader 硬上限拦截超大载荷，随后经 WebP 重编码清洗，防 HTML/SVG 同源 XSS 与图片炸弹。
func (h *UserHandler) UploadAvatar(c *gin.Context) {
	userID := GetUserID(c)
	const maxBody = maxAvatarUploadBytes + (256 << 10)
	if c.Request.ContentLength > maxBody {
		response.FailStatus(c, http.StatusRequestEntityTooLarge, 413, "头像请求体超过 2MB 上限")
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBody)
	file, err := c.FormFile("avatarfile")
	if err != nil {
		if isRequestBodyTooLarge(err) {
			response.FailStatus(c, http.StatusRequestEntityTooLarge, 413, "头像请求体超过 2MB 上限")
			return
		}
		response.Fail(c, "请选择头像文件")
		return
	}
	urlPath, err := saveAvatarWebP(file)
	if err != nil {
		response.UserError(c, "头像上传失败", err)
		return
	}
	updates := map[string]interface{}{"avatar": urlPath}
	if err := h.UserSvc.UpdateProfile(userID, updates); err != nil {
		response.Fail(c, "更新失败")
		return
	}
	response.Ok(c, map[string]interface{}{
		"imgUrl": urlPath,
	})
}

// GetAuthRole GET /system/user/authRole/:userId
func (h *UserHandler) GetAuthRole(c *gin.Context) {
	userID, _ := strconv.Atoi(c.Param("userId"))
	data, err := h.UserSvc.GetAuthRole(userID)
	if err != nil {
		response.Fail(c, "查询失败")
		return
	}
	response.Ok(c, data)
}

// UpdateAuthRole PUT /system/user/authRole (query: userId, roleIds)
func (h *UserHandler) UpdateAuthRole(c *gin.Context) {
	userID, _ := strconv.Atoi(c.Query("userId"))
	if userID <= 0 {
		response.BadRequest(c, "无效的用户 ID")
		return
	}
	roleIdsStr := c.Query("roleIds")
	var roleIDs []int
	for _, s := range strings.Split(roleIdsStr, ",") {
		id, _ := strconv.Atoi(strings.TrimSpace(s))
		if id > 0 {
			roleIDs = append(roleIDs, id)
		}
	}
	if !assertOperatorRoleBindForUsers(c, h.UserSvc.DB, roleIDs, []int{userID}) {
		return
	}
	ids := []int{userID}
	audit, completed := h.beginAudit(c, "user_roles_changed", ids), false
	if c.IsAborted() {
		return
	}
	defer func() { audit(completed, ids, false) }()
	if err := h.UserSvc.UpdateAuthRole(userID, roleIDs, GetUserName(c)); err != nil {
		response.Fail(c, "操作失败")
		return
	}
	completed = true
	response.Ok(c)
}
