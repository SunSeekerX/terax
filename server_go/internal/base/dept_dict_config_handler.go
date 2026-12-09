package base

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"terax_server/config"
	secretvault "terax_server/internal/kit/secret_vault"
	"terax_server/pkg/pagination"
	rds "terax_server/pkg/redis"
	"terax_server/pkg/response"
	"terax_server/pkg/types"
	"terax_server/pkg/utils"
)

const (
	typeIDParam         = "typeId"
	typeIDsParam        = "typeIds"
	dictDatasParam      = "dictDatas"
	configIDsParam      = "configIds"
	postIDsParam        = "postIds"
	noticeIDsParam      = "noticeIds"
	legacyDictIDParam   = "dictId"
	legacyDictCodeParam = "dictCode"
	legacyConfigIDParam = "configId"
	legacyPostIDParam   = "postId"
	legacyNoticeIDParam = "noticeId"
)

func getPathParam(c *gin.Context, keys ...string) string {
	for _, key := range keys {
		value := c.Param(key)
		if value != "" {
			return value
		}
	}
	return ""
}

// ========== DeptHandler ==========

type DeptHandler struct{ Svc *DeptService }

func NewDeptHandler(s *DeptService) *DeptHandler { return &DeptHandler{Svc: s} }

func (h *DeptHandler) List(c *gin.Context) {
	list, err := h.Svc.List(c.Query("deptName"), c.Query("status"))
	if err != nil {
		response.Fail(c, err.Error())
		return
	}
	response.Ok(c, list)
}

func (h *DeptHandler) GetByID(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("deptId"))
	dept, err := h.Svc.GetByID(id)
	if err != nil {
		response.Fail(c, err.Error())
		return
	}
	response.Ok(c, dept)
}

func (h *DeptHandler) Create(c *gin.Context) {
	var req CreateDeptReq
	if c.ShouldBindJSON(&req) != nil {
		response.Fail(c, "参数错误")
		return
	}
	operator := GetUserName(c)
	id, err := h.Svc.AddOrUpdate(req.ParentId, 0, req.DeptName, req.Leader, req.Phone, req.Email, req.Status, operator, operator, req.OrderNum)
	if err != nil {
		response.Fail(c, err.Error())
		return
	}
	response.Created(c, map[string]int{"deptId": id})
}

func (h *DeptHandler) Update(c *gin.Context) {
	var req UpdateDeptReq
	if c.ShouldBindJSON(&req) != nil {
		response.Fail(c, "参数错误")
		return
	}
	if _, err := h.Svc.AddOrUpdate(req.ParentId, req.DeptId, req.DeptName, req.Leader, req.Phone, req.Email, req.Status, "", GetUserName(c), req.OrderNum); err != nil {
		response.Fail(c, err.Error())
		return
	}
	response.Ok(c)
}

func (h *DeptHandler) Delete(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("deptId"))
	childs, err := h.Svc.FindChildsByParentID(id)
	if err != nil {
		response.Fail(c, err.Error())
		return
	}
	if len(childs) != 0 {
		response.Fail(c, "该部门下还存在其他部门,无法删除")
		return
	}
	if err := h.Svc.Delete(id, GetUserName(c)); err != nil {
		response.Fail(c, err.Error())
		return
	}
	response.Ok(c)
}

// Treeselect GET /system/dept/treeselect
func (h *DeptHandler) Treeselect(c *gin.Context) {
	dataScope, _ := c.Get(CtxDataScope)
	dataScopeStr, _ := dataScope.(string)
	tree, err := h.Svc.DeptTreeselectFiltered(dataScopeStr)
	if err != nil {
		response.Fail(c, err.Error())
		return
	}
	if tree == nil {
		tree = []*TreeNode{}
	}
	response.Ok(c, tree)
}

// ListExclude GET /system/dept/list/exclude/:deptId
func (h *DeptHandler) ListExclude(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("deptId"))
	depts, err := h.Svc.ListExclude(id)
	if err != nil {
		response.Fail(c, err.Error())
		return
	}
	response.Ok(c, depts)
}

// DeptTreeByRole GET /system/role/deptTree/:roleId (注册在 role 路由组下)
func (h *DeptHandler) DeptTreeByRole(c *gin.Context) {
	roleID, _ := strconv.Atoi(c.Param("roleId"))
	data, err := h.Svc.DeptTreeByRoleID(roleID)
	if err != nil {
		response.Fail(c, err.Error())
		return
	}
	response.Ok(c, data)
}

// ========== DictHandler ==========

type DictHandler struct{ Svc *DictService }

func NewDictHandler(s *DictService) *DictHandler { return &DictHandler{Svc: s} }

func (h *DictHandler) ListTypes(c *gin.Context) {
	pageNum, pageSize := pagination.ParsePageLimit(c, 10, 0)
	list, total, err := h.Svc.ListTypes(c.Query("dictName"), c.Query("dictType"), c.Query("status"), c.Query("params[beginTime]"), c.Query("params[endTime]"), pageNum, pageSize)
	if err != nil {
		response.Fail(c, err.Error())
		return
	}
	response.OkPage(c, list, total)
}

func (h *DictHandler) ListDataByType(c *gin.Context) {
	list, err := h.Svc.ListDataByType(c.Param("dictType"))
	if err != nil {
		response.Fail(c, err.Error())
		return
	}
	response.Ok(c, list)
}

// GetTypeByID GET /system/dict/type/:typeId
func (h *DictHandler) GetTypeByID(c *gin.Context) {
	id, _ := strconv.Atoi(getPathParam(c, typeIDParam, legacyDictIDParam))
	dt, err := h.Svc.GetTypeByID(id)
	if err != nil {
		response.Fail(c, "字典类型不存在")
		return
	}
	response.Ok(c, dt)
}

// CreateType POST /system/dict/type
func (h *DictHandler) CreateType(c *gin.Context) {
	var dt SysDictType
	if c.ShouldBindJSON(&dt) != nil {
		response.Fail(c, "参数错误")
		return
	}
	operator := GetUserName(c)
	dt.CreateBy = operator
	dt.UpdateBy = operator
	if err := h.Svc.CreateType(&dt); err != nil {
		response.Fail(c, "创建失败")
		return
	}
	response.Created(c, map[string]int{"dictId": dt.DictID})
}

// UpdateType PUT /system/dict/type
func (h *DictHandler) UpdateType(c *gin.Context) {
	var dt SysDictType
	if c.ShouldBindJSON(&dt) != nil {
		response.Fail(c, "参数错误")
		return
	}
	dt.UpdateBy = GetUserName(c)
	if err := h.Svc.UpdateType(&dt); err != nil {
		response.Fail(c, "更新失败")
		return
	}
	response.Ok(c)
}

// DeleteTypes DELETE /system/dict/type/:typeIds
func (h *DictHandler) DeleteTypes(c *gin.Context) {
	idsStr := getPathParam(c, typeIDsParam, legacyDictIDParam)
	var ids []int
	for _, s := range strings.Split(idsStr, ",") {
		id, _ := strconv.Atoi(s)
		if id > 0 {
			ids = append(ids, id)
		}
	}
	if err := h.Svc.DeleteTypes(ids); err != nil {
		response.Fail(c, "删除失败")
		return
	}
	response.Ok(c)
}

// OptionSelectTypes GET /system/dict/type/optionselect
func (h *DictHandler) OptionSelectTypes(c *gin.Context) {
	list, err := h.Svc.OptionSelectTypes()
	if err != nil {
		response.Fail(c, err.Error())
		return
	}
	response.Ok(c, list)
}

// RefreshDictCache DELETE /system/dict/type/refreshCache
func (h *DictHandler) RefreshDictCache(c *gin.Context) {
	// Go 后端每次读取直接查 DB,无 L1 缓存,等价于已刷新
	response.Ok(c)
}

// ListData GET /system/dict/data/list
func (h *DictHandler) ListData(c *gin.Context) {
	pageNum, pageSize := pagination.ParsePageLimit(c, 10, 0)
	list, total, err := h.Svc.ListData(c.Query("dictType"), c.Query("dictLabel"), c.Query("status"), pageNum, pageSize)
	if err != nil {
		response.Fail(c, err.Error())
		return
	}
	response.OkPage(c, list, total)
}

// GetDataByCode GET /system/dict/data/:dictCode
func (h *DictHandler) GetDataByCode(c *gin.Context) {
	code, _ := strconv.Atoi(getPathParam(c, legacyDictCodeParam, dictDatasParam))
	dd, err := h.Svc.GetDataByCode(code)
	if err != nil {
		response.FailStatus(c, 500, 500, "字典数据不存在")
		return
	}
	response.Ok(c, dd)
}

// CreateData POST /system/dict/data
func (h *DictHandler) CreateData(c *gin.Context) {
	// 必须走 DictDataReq: 直绑 model 会丢掉 dictType(它是 json:"-") 致外键落 NULL 成孤儿行,
	// 且会把 dictTypeId/dictCode 暴露成可写入参绕过契约, 见 DTO 定义处注释
	var req DictDataReq
	if c.ShouldBindJSON(&req) != nil {
		response.Fail(c, "参数错误")
		return
	}
	if err := req.Validate(true); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	// forCreate=true: 忽略客户端自带的 dictCode(主键自增), 对齐 NestJS ReqAddSysDictDataDto 的 Omit
	dd := req.ToModel(true)
	operator := GetUserName(c)
	dd.CreateBy = operator
	dd.UpdateBy = operator
	if err := h.Svc.CreateData(&dd); err != nil {
		response.Fail(c, "创建失败")
		return
	}
	response.Created(c, map[string]int{"dictCode": dd.DictCode})
}

// UpdateData PUT /system/dict/data
func (h *DictHandler) UpdateData(c *gin.Context) {
	// 用 DictDataReq 而非直接绑 SysDictData: dictType 要收且必填,dictTypeId 不许客户端指定,
	// remark 的"未提供 vs 空串"要可区分, 见其定义处注释
	var req DictDataReq
	if c.ShouldBindJSON(&req) != nil {
		response.Fail(c, "参数错误")
		return
	}
	if err := req.Validate(false); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	dd := req.ToModel(false)
	dd.UpdateBy = GetUserName(c)
	if err := h.Svc.UpdateData(&dd, req.HasRemark); err != nil {
		response.Fail(c, "更新失败")
		return
	}
	response.Ok(c)
}

// DeleteData DELETE /system/dict/data/:dictDatas
func (h *DictHandler) DeleteData(c *gin.Context) {
	codesStr := getPathParam(c, dictDatasParam, legacyDictCodeParam)
	var codes []int
	for _, s := range strings.Split(codesStr, ",") {
		code, _ := strconv.Atoi(s)
		if code > 0 {
			codes = append(codes, code)
		}
	}
	if err := h.Svc.DeleteData(codes); err != nil {
		response.Fail(c, "删除失败")
		return
	}
	response.Ok(c)
}

func (h *DictHandler) ExportTypes(c *gin.Context) {
	pageNum, _ := strconv.Atoi(c.DefaultPostForm("pageNum", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultPostForm("pageSize", "10000"))
	list, _, err := h.Svc.ListTypes(c.PostForm("dictName"), c.PostForm("dictType"), c.PostForm("status"), c.PostForm("params[beginTime]"), c.PostForm("params[endTime]"), pageNum, pageSize)
	if err != nil {
		response.Fail(c, "导出失败")
		return
	}
	rows := make([]map[string]interface{}, 0, len(list))
	for _, item := range list {
		rows = append(rows, map[string]interface{}{
			"dictId":   item.DictID,
			"dictName": item.DictName,
			"dictType": item.DictType,
			"status":   item.Status,
		})
	}
	content, err := writeExcelWorkbook([]excelColumn{
		{key: "dictId", label: "字典编码"},
		{key: "dictName", label: "字典名称"},
		{key: "dictType", label: "字典类型"},
		{key: "status", label: "状态"},
	}, rows)
	if err != nil {
		response.Fail(c, "导出失败")
		return
	}
	sendExcelFile(c, "dict_type.xlsx", content)
}

func (h *DictHandler) ExportData(c *gin.Context) {
	pageNum, _ := strconv.Atoi(c.DefaultPostForm("pageNum", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultPostForm("pageSize", "10000"))
	list, _, err := h.Svc.ListData(c.PostForm("dictType"), c.PostForm("dictLabel"), c.PostForm("status"), pageNum, pageSize)
	if err != nil {
		response.Fail(c, "导出失败")
		return
	}
	rows := make([]map[string]interface{}, 0, len(list))
	for _, item := range list {
		rows = append(rows, map[string]interface{}{
			"dictCode":  item.DictCode,
			"dictSort":  item.DictSort,
			"dictLabel": item.DictLabel,
			"dictValue": item.DictValue,
			"cssClass":  item.CSSClass,
			"listClass": item.ListClass,
			"status":    item.Status,
		})
	}
	content, err := writeExcelWorkbook([]excelColumn{
		{key: "dictCode", label: "字典编码"},
		{key: "dictSort", label: "字典排序"},
		{key: "dictLabel", label: "字典标签"},
		{key: "dictValue", label: "字典键值"},
		{key: "cssClass", label: "样式属性(其他样式扩展)"},
		{key: "listClass", label: "表格回显样式"},
		{key: "status", label: "状态"},
	}, rows)
	if err != nil {
		response.Fail(c, "导出失败")
		return
	}
	sendExcelFile(c, "dict_data.xlsx", content)
}

// ========== ConfigHandler ==========

type ConfigHandler struct{ Svc *ConfigService }

func NewConfigHandler(s *ConfigService) *ConfigHandler { return &ConfigHandler{Svc: s} }

// isSensitiveSysConfigKey 判定是否属于高敏感认证/诊断配置键（仅超管可读写，且密文字段加密落库、列表与导出脱敏）。
func isSensitiveSysConfigKey(key string) bool {
	lower := strings.ToLower(strings.TrimSpace(key))
	if lower == "oidc_config" || lower == "mon_diag_api_key" {
		return true
	}
	for _, kw := range []string{"secret", "token", "password", "api_key", "apikey", "private_key"} {
		if strings.Contains(lower, kw) {
			return true
		}
	}
	return false
}

func isOperatorSuperAdmin(c *gin.Context) bool {
	ok, err := HasRole(c.Request.Context(), GetUserID(c), "admin")
	return err == nil && ok
}

// parseCanonicalOIDCConfig 通过运行时同一 oidcConfig 结构体解析 OIDC JSON，确保大小写变体（如 ClientSecret / Issuer / ClientId）
// 在加密、脱敏、Issuer/ClientID 变更检测与运行时读取之间 100% 同构；当 rejectCaseDuplicates=true 时拒绝大小写冲突的重复键。
func parseCanonicalOIDCConfig(raw string, rejectCaseDuplicates bool) (oidcConfig, error) {
	dec := json.NewDecoder(strings.NewReader(raw))
	tok, err := dec.Token()
	if err != nil {
		return oidcConfig{}, err
	}
	delim, ok := tok.(json.Delim)
	if !ok || delim != '{' {
		return oidcConfig{}, errors.New("OIDC 配置必须是 JSON 对象")
	}
	seenKeys := make([]string, 0, 8)
	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return oidcConfig{}, err
		}
		keyStr, ok := keyTok.(string)
		if !ok {
			return oidcConfig{}, errors.New("OIDC 配置字段名非法")
		}
		if rejectCaseDuplicates {
			for _, prev := range seenKeys {
				if strings.EqualFold(prev, keyStr) {
					return oidcConfig{}, errors.New("OIDC 配置存在重复或大小写冲突的字段: " + keyStr)
				}
			}
		}
		seenKeys = append(seenKeys, keyStr)
		var discard json.RawMessage
		if err := dec.Decode(&discard); err != nil {
			return oidcConfig{}, err
		}
	}
	endTok, err := dec.Token()
	if err != nil {
		return oidcConfig{}, err
	}
	if endDelim, ok := endTok.(json.Delim); !ok || endDelim != '}' {
		return oidcConfig{}, errors.New("OIDC 配置 JSON 对象未正确闭合")
	}
	var trailing interface{}
	if err := dec.Decode(&trailing); err != io.EOF {
		return oidcConfig{}, errors.New("OIDC 配置包含多余内容")
	}
	var cfg oidcConfig
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return oidcConfig{}, err
	}
	return cfg, nil
}

func maskSysConfigValue(key, raw string) string {
	lower := strings.ToLower(strings.TrimSpace(key))
	if lower == "oidc_config" && strings.TrimSpace(raw) != "" {
		cfg, err := parseCanonicalOIDCConfig(raw, true)
		if err == nil {
			if strings.TrimSpace(cfg.ClientSecret) != "" {
				cfg.ClientSecret = "******"
			}
			if b, merr := json.Marshal(cfg); merr == nil {
				return string(b)
			}
		}
		return "[REDACTED]"
	}
	if isSensitiveSysConfigKey(key) && strings.TrimSpace(raw) != "" {
		return "******"
	}
	return raw
}

func sealSensitiveSysConfig(key, incoming, existing string) (string, error) {
	trimmedKey := strings.TrimSpace(key)
	trimmedIncoming := strings.TrimSpace(incoming)
	if !isSensitiveSysConfigKey(trimmedKey) {
		return incoming, nil
	}
	if !strings.EqualFold(trimmedKey, "oidc_config") {
		if trimmedIncoming == "******" || trimmedIncoming == "[REDACTED]" {
			if strings.TrimSpace(existing) != "" {
				return existing, nil
			}
			return "", errors.New("敏感配置不能提交脱敏占位符，请填写真实配置值")
		}
		return incoming, nil
	}
	if trimmedIncoming == "" {
		return incoming, nil
	}
	inCfg, err := parseCanonicalOIDCConfig(incoming, true)
	if err != nil {
		return "", err
	}
	var oldCfg oidcConfig
	if strings.TrimSpace(existing) != "" {
		if parsedOld, oerr := parseCanonicalOIDCConfig(existing, false); oerr == nil {
			oldCfg = parsedOld
		}
	}
	trimmed := strings.TrimSpace(inCfg.ClientSecret)
	if trimmed == "" || trimmed == "******" || trimmed == "[REDACTED]" {
		if strings.TrimSpace(oldCfg.ClientSecret) != "" {
			if strings.TrimSpace(inCfg.Issuer) != strings.TrimSpace(oldCfg.Issuer) ||
				strings.TrimSpace(inCfg.ClientID) != strings.TrimSpace(oldCfg.ClientID) {
				return "", errors.New("变更 OIDC Issuer 或 Client ID 时必须重新填写 Client Secret")
			}
			preserved := strings.TrimSpace(oldCfg.ClientSecret)
			if !secretvault.IsProtected(preserved) {
				sealed, serr := secretvault.ProtectWithDomain(preserved, config.ConfigVaultDomain)
				if serr != nil {
					return "", serr
				}
				preserved = sealed
			}
			inCfg.ClientSecret = preserved
		} else if trimmed == "******" || trimmed == "[REDACTED]" {
			return "", errors.New("OIDC Client Secret 不能提交脱敏占位符")
		}
	} else if !secretvault.IsProtected(trimmed) {
		sealed, err := secretvault.ProtectWithDomain(trimmed, config.ConfigVaultDomain)
		if err != nil {
			return "", err
		}
		inCfg.ClientSecret = sealed
	}
	b, err := json.Marshal(inCfg)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func (h *ConfigHandler) List(c *gin.Context) {
	pageNum, pageSize := pagination.ParsePageLimit(c, 10, 0)
	list, total, err := h.Svc.List(ConfigListOpts{
		ConfigName: c.Query("configName"),
		ConfigKey:  c.Query("configKey"),
		ConfigType: c.Query("configType"),
		BeginTime:  c.Query("params[beginTime]"),
		EndTime:    c.Query("params[endTime]"),
		PageNum:    pageNum,
		PageSize:   pageSize,
	})
	if err != nil {
		response.Fail(c, "查询失败")
		return
	}
	configKeys := make([]string, 0, len(list))
	for i := range list {
		configKeys = append(configKeys, list[i].ConfigKey)
		if isSensitiveSysConfigKey(list[i].ConfigKey) {
			list[i].ConfigValue = maskSysConfigValue(list[i].ConfigKey, list[i].ConfigValue)
		}
	}
	SetAPIAccessAuditDetail(c, map[string]interface{}{"action": "read_sensitive", "resource": "system_config", "configKeys": configKeys, "returnedCount": len(list), "sensitiveFields": []string{"configValue"}, "configValuesIncluded": len(list) > 0})
	response.OkPage(c, list, total)
}

func (h *ConfigHandler) GetByKey(c *gin.Context) {
	key := c.Param("configKey")
	if isSensitiveSysConfigKey(key) && !isOperatorSuperAdmin(c) {
		response.FailStatus(c, 403, 403, "仅超级管理员可访问敏感系统配置")
		return
	}
	val, err := h.Svc.GetByKey(key)
	if err != nil {
		response.Fail(c, "查询失败")
		return
	}
	if isSensitiveSysConfigKey(key) {
		val = maskSysConfigValue(key, val)
	}
	SetAPIAccessAuditDetail(c, map[string]interface{}{"action": "read_sensitive", "resource": "system_config", "configKeys": []string{key}, "returnedCount": 1, "responseShape": "value", "sensitiveFields": []string{"configValue"}, "configValuesIncluded": true})
	response.Ok(c, val)
}

// GetByID GET /system/config/:configId
func (h *ConfigHandler) GetByID(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("configId"))
	cfg, err := h.Svc.GetByID(id)
	if err != nil {
		response.Fail(c, "配置不存在")
		return
	}
	if isSensitiveSysConfigKey(cfg.ConfigKey) {
		if !isOperatorSuperAdmin(c) {
			response.FailStatus(c, 403, 403, "仅超级管理员可访问敏感系统配置")
			return
		}
		cfg.ConfigValue = maskSysConfigValue(cfg.ConfigKey, cfg.ConfigValue)
	}
	response.Ok(c, cfg)
}

// Create POST /system/config
func (h *ConfigHandler) Create(c *gin.Context) {
	var cfg SysConfig
	if c.ShouldBindJSON(&cfg) != nil {
		response.Fail(c, "参数错误")
		return
	}
	if isSensitiveSysConfigKey(cfg.ConfigKey) && !isOperatorSuperAdmin(c) {
		response.FailStatus(c, 403, 403, "仅超级管理员可修改敏感系统配置")
		return
	}
	sealed, err := sealSensitiveSysConfig(cfg.ConfigKey, cfg.ConfigValue, "")
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	cfg.ConfigValue = sealed
	operator := GetUserName(c)
	cfg.CreateBy = operator
	cfg.UpdateBy = operator
	if err := h.Svc.Create(&cfg); err != nil {
		response.Fail(c, "创建失败")
		return
	}
	response.Created(c, map[string]int{"configId": cfg.ConfigID})
}

// Update PUT /system/config
func (h *ConfigHandler) Update(c *gin.Context) {
	var cfg SysConfig
	if c.ShouldBindJSON(&cfg) != nil {
		response.Fail(c, "参数错误")
		return
	}
	existing, _ := h.Svc.GetByID(cfg.ConfigID)
	checkKey := cfg.ConfigKey
	if existing != nil && isSensitiveSysConfigKey(existing.ConfigKey) {
		checkKey = existing.ConfigKey
	}
	if isSensitiveSysConfigKey(checkKey) && !isOperatorSuperAdmin(c) {
		response.FailStatus(c, 403, 403, "仅超级管理员可修改敏感系统配置")
		return
	}
	existingVal := ""
	if existing != nil {
		existingVal = existing.ConfigValue
	}
	sealed, err := sealSensitiveSysConfig(checkKey, cfg.ConfigValue, existingVal)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	cfg.ConfigValue = sealed
	cfg.UpdateBy = GetUserName(c)
	if err := h.Svc.Update(&cfg); err != nil {
		response.Fail(c, "更新失败")
		return
	}
	response.Ok(c)
}

// DeleteConfigs DELETE /system/config/:configIds
func (h *ConfigHandler) DeleteConfigs(c *gin.Context) {
	idsStr := getPathParam(c, configIDsParam, legacyConfigIDParam)
	var ids []int
	for _, s := range strings.Split(idsStr, ",") {
		id, _ := strconv.Atoi(s)
		if id > 0 {
			ids = append(ids, id)
		}
	}
	if !isOperatorSuperAdmin(c) {
		for _, id := range ids {
			if existing, err := h.Svc.GetByID(id); err == nil && isSensitiveSysConfigKey(existing.ConfigKey) {
				response.FailStatus(c, 403, 403, "仅超级管理员可删除敏感系统配置")
				return
			}
		}
	}
	if err := h.Svc.DeleteConfigs(ids); err != nil {
		response.Fail(c, "删除失败")
		return
	}
	response.Ok(c)
}

// RefreshConfigCache DELETE /system/config/refreshCache
// DEC_20260729_070451 sys_config 有 Redis 缓存,按前缀 SCAN 全量清(对齐 NestJS refreshCache).
func (h *ConfigHandler) RefreshConfigCache(c *gin.Context) {
	ctx := context.Background()
	var cursor uint64
	for {
		keys, next, err := rds.Client.Scan(ctx, cursor, SysConfigKey("*"), 200).Result()
		if err != nil {
			response.Fail(c, "刷新缓存失败: "+err.Error())
			return
		}
		if len(keys) > 0 {
			rds.Client.Del(ctx, keys...)
		}
		cursor = next
		if cursor == 0 {
			break
		}
	}
	response.Ok(c)
}

func (h *ConfigHandler) Export(c *gin.Context) {
	pageNum, _ := strconv.Atoi(c.DefaultPostForm("pageNum", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultPostForm("pageSize", "10000"))
	list, _, err := h.Svc.List(ConfigListOpts{
		ConfigName: c.PostForm("configName"),
		ConfigKey:  c.PostForm("configKey"),
		ConfigType: c.PostForm("configType"),
		BeginTime:  c.PostForm("params[beginTime]"),
		EndTime:    c.PostForm("params[endTime]"),
		PageNum:    pageNum,
		PageSize:   pageSize,
	})
	if err != nil {
		response.Fail(c, "导出失败")
		return
	}
	rows := make([]map[string]interface{}, 0, len(list))
	for _, item := range list {
		val := item.ConfigValue
		if isSensitiveSysConfigKey(item.ConfigKey) {
			val = "[REDACTED]"
		}
		rows = append(rows, map[string]interface{}{
			"configId":    item.ConfigID,
			"configName":  item.ConfigName,
			"configKey":   item.ConfigKey,
			"configValue": val,
			"configType":  item.ConfigType,
		})
	}
	content, err := writeExcelWorkbook([]excelColumn{
		{key: "configId", label: "参数主键"},
		{key: "configName", label: "参数名称"},
		{key: "configKey", label: "参数键名"},
		{key: "configValue", label: "参数键值"},
		{key: "configType", label: "系统内置"},
	}, rows)
	if err != nil {
		response.Fail(c, "导出失败")
		return
	}
	sendExcelFile(c, "config.xlsx", content)
}

// ========== PostHandler ==========

type PostHandler struct{ DB *gorm.DB }

func NewPostHandler(db *gorm.DB) *PostHandler { return &PostHandler{DB: db} }

func (h *PostHandler) List(c *gin.Context) {
	var list []SysPost
	var total int64
	pageNum, pageSize := pagination.ParsePageLimit(c, 10, 0)
	q := h.DB.Model(&SysPost{})
	if name := c.Query("postName"); name != "" {
		q = q.Where("post_name LIKE ? ESCAPE '!'", "%"+utils.SanitizeLikeMysql(name)+"%")
	}
	if postCode := c.Query("postCode"); postCode != "" {
		q = q.Where("post_code LIKE ? ESCAPE '!'", "%"+utils.SanitizeLikeMysql(postCode)+"%")
	}
	if status := c.Query("status"); status != "" {
		q = q.Where("status = ?", status)
	}
	if err := q.Count(&total).Error; err != nil {
		response.Fail(c, "查询失败")
		return
	}
	if err := q.Order("post_sort").Offset(pagination.Offset(pageNum, pageSize)).Limit(pageSize).Find(&list).Error; err != nil {
		response.Fail(c, "查询失败")
		return
	}
	// 对齐 NestJS: 只返回这几个字段
	rows := make([]map[string]interface{}, 0, len(list))
	for _, p := range list {
		rows = append(rows, map[string]interface{}{
			"postId":     p.PostID,
			"postCode":   p.PostCode,
			"postName":   p.PostName,
			"postSort":   p.PostSort,
			"status":     p.Status,
			"createTime": p.CreateTime,
			"createBy":   p.CreateBy,
			"remark":     p.Remark,
		})
	}
	response.OkPage(c, rows, total)
}

func (h *PostHandler) Create(c *gin.Context) {
	var post SysPost
	if c.ShouldBindJSON(&post) != nil {
		response.Fail(c, "参数错误")
		return
	}
	operator := GetUserName(c)
	post.CreateBy = operator
	post.UpdateBy = operator
	now := time.Now().UTC()
	post.CreateTime = types.FlexTime{Time: now}
	post.UpdateTime = types.FlexTime{Time: now}
	if err := h.DB.Create(&post).Error; err != nil {
		response.Fail(c, "创建失败")
		return
	}
	response.Created(c, map[string]int{"postId": post.PostID})
}

func (h *PostHandler) Update(c *gin.Context) {
	var post SysPost
	if c.ShouldBindJSON(&post) != nil {
		response.Fail(c, "参数错误")
		return
	}
	post.UpdateBy = GetUserName(c)
	if err := h.DB.Model(&SysPost{}).Where("post_id = ?", post.PostID).Updates(map[string]interface{}{
		"post_code":   post.PostCode,
		"post_name":   post.PostName,
		"post_sort":   post.PostSort,
		"status":      post.Status,
		"remark":      post.Remark,
		"update_by":   post.UpdateBy,
		"update_time": time.Now().UTC(),
	}).Error; err != nil {
		response.Fail(c, "更新失败")
		return
	}
	response.Ok(c)
}

func (h *PostHandler) Delete(c *gin.Context) {
	idsStr := getPathParam(c, postIDsParam, legacyPostIDParam)
	now := time.Now().UTC()
	if err := h.DB.Model(&SysPost{}).Where("post_id IN (?)", strings.Split(idsStr, ",")).Updates(map[string]interface{}{
		"update_by":   GetUserName(c),
		"update_time": now,
	}).Error; err != nil {
		response.Fail(c, "删除失败")
		return
	}
	if err := h.DB.Where("post_id IN (?)", strings.Split(idsStr, ",")).Delete(&SysPost{}).Error; err != nil {
		response.Fail(c, "删除失败")
		return
	}
	response.Ok(c)
}

func (h *PostHandler) GetByID(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("postId"))
	var post SysPost
	if err := h.DB.Where("post_id = ?", id).First(&post).Error; err != nil {
		response.Fail(c, "岗位不存在")
		return
	}
	response.Ok(c, post)
}

func (h *PostHandler) Export(c *gin.Context) {
	var list []SysPost
	query := h.DB.Model(&SysPost{})
	if postName := c.PostForm("postName"); postName != "" {
		query = query.Where("post_name LIKE ? ESCAPE '!'", "%"+utils.SanitizeLikeMysql(postName)+"%")
	}
	if postCode := c.PostForm("postCode"); postCode != "" {
		query = query.Where("post_code LIKE ? ESCAPE '!'", "%"+utils.SanitizeLikeMysql(postCode)+"%")
	}
	if status := c.PostForm("status"); status != "" {
		query = query.Where("status = ?", status)
	}
	if err := query.Order("post_sort").Limit(10000).Find(&list).Error; err != nil {
		response.Fail(c, "导出失败")
		return
	}
	rows := make([]map[string]interface{}, 0, len(list))
	for _, item := range list {
		rows = append(rows, map[string]interface{}{
			"postId":   item.PostID,
			"postCode": item.PostCode,
			"postName": item.PostName,
			"postSort": item.PostSort,
			"status":   item.Status,
		})
	}
	content, err := writeExcelWorkbook([]excelColumn{
		{key: "postId", label: "岗位ID"},
		{key: "postCode", label: "岗位编码"},
		{key: "postName", label: "岗位名称"},
		{key: "postSort", label: "显示顺序"},
		{key: "status", label: "状态"},
	}, rows)
	if err != nil {
		response.Fail(c, "导出失败")
		return
	}
	sendExcelFile(c, "post.xlsx", content)
}

// ========== NoticeHandler ==========

type NoticeHandler struct{ DB *gorm.DB }

func NewNoticeHandler(db *gorm.DB) *NoticeHandler { return &NoticeHandler{DB: db} }

func (h *NoticeHandler) List(c *gin.Context) {
	var list []SysNotice
	var total int64
	pageNum, pageSize := pagination.ParsePageLimit(c, 10, 0)
	q := h.DB.Model(&SysNotice{})
	if title := c.Query("noticeTitle"); title != "" {
		q = q.Where("notice_title LIKE ? ESCAPE '!'", "%"+utils.SanitizeLikeMysql(title)+"%")
	}
	if createBy := c.Query("createBy"); createBy != "" {
		q = q.Where("create_by LIKE ? ESCAPE '!'", "%"+utils.SanitizeLikeMysql(createBy)+"%")
	}
	if noticeType := c.Query("noticeType"); noticeType != "" {
		q = q.Where("notice_type = ?", noticeType)
	}
	if err := q.Count(&total).Error; err != nil {
		response.Fail(c, "查询失败")
		return
	}
	if err := q.Order("notice_id DESC").Offset(pagination.Offset(pageNum, pageSize)).Limit(pageSize).Find(&list).Error; err != nil {
		response.Fail(c, "查询失败")
		return
	}
	// 对齐 NestJS: 只返回这几个字段
	noticeRows := make([]map[string]interface{}, 0, len(list))
	for _, n := range list {
		noticeRows = append(noticeRows, map[string]interface{}{
			"noticeId":    n.NoticeID,
			"noticeTitle": n.NoticeTitle,
			"noticeType":  n.NoticeType,
			"status":      n.Status,
			"createBy":    n.CreateBy,
			"createTime":  n.CreateTime,
		})
	}
	response.OkPage(c, noticeRows, total)
}

var (
	reDangerousHTMLBlock = regexp.MustCompile(`(?is)<\s*(script|iframe|object|embed|applet|svg|math|form|style|link|meta|base)\b[^>]*>.*?<\s*/\s*(script|iframe|object|embed|applet|svg|math|form|style|link|meta|base)\s*>`)
	reDangerousHTMLTag   = regexp.MustCompile(`(?is)<\s*/?\s*(script|iframe|object|embed|applet|svg|math|form|style|link|meta|base)\b[^>]*>`)
	reInlineEventAttr    = regexp.MustCompile(`(?i)\s+on[a-z]+\s*=\s*(?:"[^"]*"|'[^']*'|[^\s>]+)`)
	reDangerousHrefProto = regexp.MustCompile(`(?i)(href|src|action|xlink:href)\s*=\s*(?:"\s*(?:javascript|vbscript|data:text/html)[^"]*"|'\s*(?:javascript|vbscript|data:text/html)[^']*'|[^\s>]*javascript:[^\s>]*)`)
)

// sanitizeNoticeHTML 服务端纵深净化富文本公告 HTML，配合前端 DOMPurify 防御存储型 XSS。
func sanitizeNoticeHTML(raw string) string {
	s := reDangerousHTMLBlock.ReplaceAllString(raw, "")
	s = reDangerousHTMLTag.ReplaceAllString(s, "")
	s = reInlineEventAttr.ReplaceAllString(s, "")
	s = reDangerousHrefProto.ReplaceAllString(s, `$1="#"`)
	return s
}

func (h *NoticeHandler) Create(c *gin.Context) {
	var notice SysNotice
	if c.ShouldBindJSON(&notice) != nil {
		response.Fail(c, "参数错误")
		return
	}
	notice.NoticeContent = sanitizeNoticeHTML(notice.NoticeContent)
	operator := GetUserName(c)
	notice.CreateBy = operator
	notice.UpdateBy = operator
	now := time.Now().UTC()
	notice.CreateTime = types.FlexTime{Time: now}
	notice.UpdateTime = types.FlexTime{Time: now}
	if err := h.DB.Create(&notice).Error; err != nil {
		response.Fail(c, "创建失败")
		return
	}
	response.Created(c, map[string]int{"noticeId": notice.NoticeID})
}

func (h *NoticeHandler) Update(c *gin.Context) {
	var notice SysNotice
	if c.ShouldBindJSON(&notice) != nil {
		response.Fail(c, "参数错误")
		return
	}
	notice.NoticeContent = sanitizeNoticeHTML(notice.NoticeContent)
	notice.UpdateBy = GetUserName(c)
	if err := h.DB.Model(&SysNotice{}).Where("notice_id = ?", notice.NoticeID).Updates(map[string]interface{}{
		"notice_title":   notice.NoticeTitle,
		"notice_type":    notice.NoticeType,
		"notice_content": notice.NoticeContent,
		"status":         notice.Status,
		"remark":         notice.Remark,
		"update_by":      notice.UpdateBy,
		"update_time":    time.Now().UTC(),
	}).Error; err != nil {
		response.Fail(c, "更新失败")
		return
	}
	response.Ok(c)
}

func (h *NoticeHandler) Delete(c *gin.Context) {
	idsStr := getPathParam(c, noticeIDsParam, legacyNoticeIDParam)
	now := time.Now().UTC()
	if err := h.DB.Model(&SysNotice{}).Where("notice_id IN (?)", strings.Split(idsStr, ",")).Updates(map[string]interface{}{
		"update_by":   GetUserName(c),
		"update_time": now,
	}).Error; err != nil {
		response.Fail(c, "删除失败")
		return
	}
	if err := h.DB.Where("notice_id IN (?)", strings.Split(idsStr, ",")).Delete(&SysNotice{}).Error; err != nil {
		response.Fail(c, "删除失败")
		return
	}
	response.Ok(c)
}

func (h *NoticeHandler) GetByID(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("noticeId"))
	var notice SysNotice
	if err := h.DB.Where("notice_id = ?", id).First(&notice).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			response.Ok(c, nil)
			return
		}
		response.Fail(c, "公告不存在")
		return
	}
	response.Ok(c, notice)
}

// ========== OperLogHandler ==========

type OperLogHandler struct{ DB *gorm.DB }

func NewOperLogHandler(db *gorm.DB) *OperLogHandler { return &OperLogHandler{DB: db} }

var operLogSortWhitelist = map[string]string{
	"operId": "oper_id", "title": "title", "businessType": "business_type",
	"operName": "oper_name", "operTime": "oper_time", "status": "status",
}

func (h *OperLogHandler) List(c *gin.Context) {
	list := make([]SysOperLog, 0)
	var total int64
	pageNum, pageSize := pagination.ParsePageLimit(c, 10, 0)
	q := h.DB.Model(&SysOperLog{})
	if title := c.Query("title"); title != "" {
		q = q.Where("title LIKE ? ESCAPE '!'", "%"+utils.SanitizeLikeMysql(title)+"%")
	}
	if operName := c.Query("operName"); operName != "" {
		q = q.Where("oper_name LIKE ? ESCAPE '!'", "%"+utils.SanitizeLikeMysql(operName)+"%")
	}
	if businessType := c.Query("businessType"); businessType != "" {
		q = q.Where("business_type = ?", businessType)
	}
	if status := c.Query("status"); status != "" {
		q = q.Where("status = ?", status)
	}
	if beginTime := c.Query("params[beginTime]"); beginTime != "" {
		q = q.Where("oper_time >= ?", beginTime)
	}
	if endTime := c.Query("params[endTime]"); endTime != "" {
		q = q.Where("oper_time < DATE_ADD(?, INTERVAL 1 DAY)", endTime)
	}
	if err := q.Count(&total).Error; err != nil {
		response.Fail(c, "查询失败")
		return
	}
	if col := c.Query("orderByColumn"); col != "" {
		if dbCol, ok := operLogSortWhitelist[col]; ok {
			dir := "ASC"
			if c.Query("isAsc") == "descending" {
				dir = "DESC"
			}
			q = q.Order(dbCol + " " + dir)
		}
	}
	q = q.Order("oper_time DESC")
	if err := q.Offset(pagination.Offset(pageNum, pageSize)).Limit(pageSize).Find(&list).Error; err != nil {
		response.Fail(c, "查询失败")
		return
	}
	response.OkPage(c, list, total)
}

func (h *OperLogHandler) Delete(c *gin.Context) {
	ids := getPathParam(c, "operLogIds", "operIds")
	result := h.DB.Where("oper_id IN (?)", ids).Delete(&SysOperLog{})
	if result.Error != nil {
		response.Fail(c, "删除失败")
		return
	}
	SetAPIAccessAuditDetail(c, map[string]interface{}{"action": "delete_logs", "resource": "mon_oper_log", "requestedIds": ids, "affectedRows": result.RowsAffected})
	response.Ok(c)
}

func (h *OperLogHandler) Clean(c *gin.Context) {
	result := h.DB.Where("1 = 1").Delete(&SysOperLog{})
	if result.Error != nil {
		response.Fail(c, "清空失败")
		return
	}
	SetAPIAccessAuditDetail(c, map[string]interface{}{"action": "clear_logs", "resource": "mon_oper_log", "scope": "all", "affectedRows": result.RowsAffected})
	response.Ok(c)
}

func (h *OperLogHandler) Export(c *gin.Context) {
	var list []SysOperLog
	query := h.DB.Model(&SysOperLog{})
	if title := c.PostForm("title"); title != "" {
		query = query.Where("title LIKE ? ESCAPE '!'", "%"+utils.SanitizeLikeMysql(title)+"%")
	}
	if operName := c.PostForm("operName"); operName != "" {
		query = query.Where("oper_name LIKE ? ESCAPE '!'", "%"+utils.SanitizeLikeMysql(operName)+"%")
	}
	if businessType := c.PostForm("businessType"); businessType != "" {
		query = query.Where("business_type = ?", businessType)
	}
	if status := c.PostForm("status"); status != "" {
		query = query.Where("status = ?", status)
	}
	if beginTime := c.PostForm("params[beginTime]"); beginTime != "" {
		query = query.Where("oper_time >= ?", beginTime)
	}
	if endTime := c.PostForm("params[endTime]"); endTime != "" {
		query = query.Where("oper_time < DATE_ADD(?, INTERVAL 1 DAY)", endTime)
	}
	if err := query.Order("oper_id DESC").Limit(10000).Find(&list).Error; err != nil {
		response.Fail(c, "导出失败")
		return
	}
	rows := make([]map[string]interface{}, 0, len(list))
	for _, item := range list {
		rows = append(rows, map[string]interface{}{
			"operId":        item.OperID,
			"title":         item.Title,
			"requestMethod": item.RequestMethod,
			"operName":      item.OperName,
			"deptName":      item.DeptName,
			"operIp":        item.OperIP,
			"operLocation":  item.OperLocation,
			"status":        item.Status,
			"errorMsg":      item.ErrorMsg,
			"operTime":      item.OperTime,
		})
	}
	content, err := writeExcelWorkbook([]excelColumn{
		{key: "operId", label: "访问编号"},
		{key: "title", label: "系统模块"},
		{key: "requestMethod", label: "请求方式"},
		{key: "operName", label: "操作人员"},
		{key: "deptName", label: "部门名称"},
		{key: "operIp", label: "主机"},
		{key: "operLocation", label: "操作地点"},
		{key: "status", label: "操作状态"},
		{key: "errorMsg", label: "错误消息"},
		{key: "operTime", label: "操作日期"},
	}, rows)
	if err != nil {
		response.Fail(c, "导出失败")
		return
	}
	sendExcelFile(c, "operlog.xlsx", content)
}

// ========== LoginLogHandler ==========

type LoginLogHandler struct{ DB *gorm.DB }

func NewLoginLogHandler(db *gorm.DB) *LoginLogHandler { return &LoginLogHandler{DB: db} }

var loginLogSortWhitelist = map[string]string{
	"infoId": "info_id", "userName": "user_name", "ipaddr": "ipaddr",
	"loginTime": "login_time", "status": "status", "riskScore": "risk_score",
}

func (h *LoginLogHandler) List(c *gin.Context) {
	list := make([]SysLoginLog, 0)
	var total int64
	pageNum, pageSize := pagination.ParsePageLimit(c, 10, 0)
	q := h.DB.Model(&SysLoginLog{})
	if name := c.Query("userName"); name != "" {
		q = q.Where("user_name LIKE ? ESCAPE '!'", "%"+utils.SanitizeLikeMysql(name)+"%")
	}
	if ipaddr := c.Query("ipaddr"); ipaddr != "" {
		q = q.Where("ipaddr LIKE ? ESCAPE '!'", "%"+utils.SanitizeLikeMysql(ipaddr)+"%")
	}
	if status := c.Query("status"); status != "" {
		q = q.Where("status = ?", status)
	}
	if beginTime := c.Query("params[beginTime]"); beginTime != "" {
		q = q.Where("login_time >= ?", beginTime)
	}
	if endTime := c.Query("params[endTime]"); endTime != "" {
		q = q.Where("login_time < DATE_ADD(?, INTERVAL 1 DAY)", endTime)
	}
	if err := q.Count(&total).Error; err != nil {
		response.Fail(c, "查询失败")
		return
	}
	hasSort := false
	if col := c.Query("orderByColumn"); col != "" {
		if dbCol, ok := loginLogSortWhitelist[col]; ok {
			dir := "ASC"
			if c.Query("isAsc") == "descending" {
				dir = "DESC"
			}
			q = q.Order(dbCol + " " + dir)
			hasSort = true
		}
	}
	if !hasSort {
		q = q.Order("info_id DESC")
	}
	if err := q.Offset(pagination.Offset(pageNum, pageSize)).Limit(pageSize).Find(&list).Error; err != nil {
		response.Fail(c, "查询失败")
		return
	}
	response.OkPage(c, list, total)
}

func (h *LoginLogHandler) Delete(c *gin.Context) {
	ids := getPathParam(c, "logininforIds", "infoIds")
	result := h.DB.Where("info_id IN (?)", ids).Delete(&SysLoginLog{})
	if result.Error != nil {
		response.Fail(c, "删除失败")
		return
	}
	SetAPIAccessAuditDetail(c, map[string]interface{}{"action": "delete_logs", "resource": "mon_logininfor", "requestedIds": ids, "affectedRows": result.RowsAffected})
	response.Ok(c)
}

func (h *LoginLogHandler) Clean(c *gin.Context) {
	result := h.DB.Where("1 = 1").Delete(&SysLoginLog{})
	if result.Error != nil {
		response.Fail(c, "清空失败")
		return
	}
	SetAPIAccessAuditDetail(c, map[string]interface{}{"action": "clear_logs", "resource": "mon_logininfor", "scope": "all", "affectedRows": result.RowsAffected})
	response.Ok(c)
}

func (h *LoginLogHandler) Unlock(c *gin.Context) {
	response.OkMsg(c, "解锁成功")
}

func (h *LoginLogHandler) Export(c *gin.Context) {
	var list []SysLoginLog
	query := h.DB.Model(&SysLoginLog{})
	if userName := c.PostForm("userName"); userName != "" {
		query = query.Where("user_name LIKE ? ESCAPE '!'", "%"+utils.SanitizeLikeMysql(userName)+"%")
	}
	if ipaddr := c.PostForm("ipaddr"); ipaddr != "" {
		query = query.Where("ipaddr LIKE ? ESCAPE '!'", "%"+utils.SanitizeLikeMysql(ipaddr)+"%")
	}
	if status := c.PostForm("status"); status != "" {
		query = query.Where("status = ?", status)
	}
	if beginTime := c.PostForm("params[beginTime]"); beginTime != "" {
		query = query.Where("login_time >= ?", beginTime)
	}
	if endTime := c.PostForm("params[endTime]"); endTime != "" {
		query = query.Where("login_time < DATE_ADD(?, INTERVAL 1 DAY)", endTime)
	}
	if err := query.Order("info_id DESC").Limit(10000).Find(&list).Error; err != nil {
		response.Fail(c, "导出失败")
		return
	}
	rows := make([]map[string]interface{}, 0, len(list))
	for _, item := range list {
		userAgent := ""
		if item.UserAgent != nil {
			userAgent = *item.UserAgent
		}
		rows = append(rows, map[string]interface{}{
			"infoId":        item.InfoID,
			"userId":        item.UserID,
			"userName":      item.UserName,
			"userAgent":     userAgent,
			"sessionId":     item.SessionID,
			"authMethod":    item.AuthMethod,
			"ipaddr":        item.IPAddr,
			"loginLocation": item.LoginLoc,
			"browser":       item.Browser,
			"os":            item.OS,
			"status":        item.Status,
			"msg":           item.Msg,
			"loginTime":     item.LoginTime,
			"riskScore":     item.RiskScore,
			"riskDetail":    item.RiskDetail,
		})
	}
	content, err := writeExcelWorkbook([]excelColumn{
		{key: "infoId", label: "访问编号"},
		{key: "userId", label: "用户ID"},
		{key: "userName", label: "用户名称"},
		{key: "userAgent", label: "原始User-Agent"},
		{key: "sessionId", label: "会话标识"},
		{key: "authMethod", label: "认证方式"},
		{key: "ipaddr", label: "地址"},
		{key: "loginLocation", label: "登录地点"},
		{key: "browser", label: "浏览器"},
		{key: "os", label: "操作系统"},
		{key: "status", label: "登录状态"},
		{key: "msg", label: "描述"},
		{key: "loginTime", label: "访问时间"},
		{key: "riskScore", label: "风险评分"},
		{key: "riskDetail", label: "风险详情"},
	}, rows)
	if err != nil {
		response.Fail(c, "导出失败")
		return
	}
	sendExcelFile(c, "logininfor.xlsx", content)
}
