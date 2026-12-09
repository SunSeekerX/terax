package base

import (
	"context"
	"fmt"
	"gorm.io/gorm"
	"terax_server/pkg/logger"
	"terax_server/pkg/pagination"
	rds "terax_server/pkg/redis"
	"terax_server/pkg/types"
	"terax_server/pkg/utils"
	"strconv"
	"strings"
	"time"
)

// ========== DeptService ==========

type DeptService struct {
	DB      *gorm.DB
	UserSvc *UserService
}

func NewDeptService(db *gorm.DB) *DeptService {
	return &DeptService{DB: db}
}

// clearDeptUserCache 清除该部门及子部门下所有用户的权限缓存(对齐 NestJS clearDeptUserCache)
func (s *DeptService) clearDeptUserCache(deptID int) error {
	if s.UserSvc == nil {
		return nil
	}
	var userIDs []int
	if err := s.DB.Table("sys_user u").
		Joins("INNER JOIN sys_dept d ON u.dept_dept_id = d.dept_id").
		Where("u.del_flag = '0' AND concat('.',d.mpath) LIKE ?", "%."+strconv.Itoa(deptID)+".%").
		Pluck("u.user_id", &userIDs).Error; err != nil {
		return err
	}
	return s.UserSvc.clearAllUserCacheBatch(userIDs)
}

func (s *DeptService) List(deptName, status string) ([]map[string]interface{}, error) {
	q := s.DB.Table("sys_dept").
		Select("dept_id AS deptId, dept_name AS deptName, order_num AS orderNum, status, CAST(ifnull(parent_dept_id,0) AS CHAR) AS parentId, create_time AS createTime").
		Where("del_flag = '0'")
	if deptName != "" {
		q = q.Where("dept_name LIKE ? ESCAPE '!'", "%"+utils.SanitizeLikeMysql(deptName)+"%")
	}
	if status != "" {
		q = q.Where("status = ?", status)
	}
	results := make([]map[string]interface{}, 0)
	err := q.Order("order_num ASC, create_time ASC").Find(&results).Error
	return results, err
}

func (s *DeptService) GetByID(deptID int) (map[string]interface{}, error) {
	var result map[string]interface{}
	err := s.DB.Table("sys_dept").
		Select("dept_id AS deptId, dept_name AS deptName, order_num AS orderNum, status, leader, phone, email, CAST(ifnull(parent_dept_id,0) AS CHAR) AS parentId, create_time AS createTime").
		Where("del_flag = '0' AND dept_id = ?", deptID).
		Take(&result).Error
	return result, err
}

func (s *DeptService) AddOrUpdate(parentId, deptId int, deptName, leader, phone, email, status, createBy, updateBy string, orderNum int) (int, error) {
	now := time.Now().UTC()
	var parentMpath string
	if parentId > 0 {
		var parentDept SysDept
		if err := s.DB.Where("dept_id = ?", parentId).First(&parentDept).Error; err != nil {
			return 0, fmt.Errorf("父部门不存在")
		}
		parentMpath = parentDept.Mpath
	}
	isUpdate := deptId > 0
	if isUpdate && parentId > 0 {
		if strings.Contains("."+parentMpath, "."+strconv.Itoa(deptId)+".") {
			return 0, fmt.Errorf("不能将部门挂载到自身或其子部门下")
		}
	}
	savedDeptID := deptId
	err := s.DB.Transaction(func(tx *gorm.DB) error {
		var oldMpath string
		if isUpdate {
			if err := tx.Table("sys_dept").Select("mpath").Where("dept_id = ?", deptId).Take(&oldMpath).Error; err != nil {
				return fmt.Errorf("读取部门 mpath 失败: %w", err)
			}
			if err := tx.Table("sys_dept").Where("dept_id = ?", deptId).Updates(map[string]interface{}{
				"dept_name":      deptName,
				"parent_dept_id": parentId,
				"order_num":      orderNum,
				"leader":         leader,
				"phone":          phone,
				"email":          email,
				"status":         status,
				"update_by":      updateBy,
				"update_time":    now,
			}).Error; err != nil {
				return fmt.Errorf("更部门失败: %w", err)
			}
			newMpath := parentMpath + strconv.Itoa(deptId) + "."
			if oldMpath != newMpath {
				if err := tx.Table("sys_dept").Where("dept_id = ?", deptId).Update("mpath", newMpath).Error; err != nil {
					return fmt.Errorf("更新 mpath 失败: %w", err)
				}
				if oldMpath != "" {
					if err := tx.Table("sys_dept").Where("mpath LIKE ? AND dept_id != ?", oldMpath+"%", deptId).
						Update("mpath", gorm.Expr("REPLACE(mpath, ?, ?)", oldMpath, newMpath)).Error; err != nil {
						return fmt.Errorf("级联更新子部门 mpath 失败: %w", err)
					}
				}
			}
		} else {
			var pDeptId *int
			if parentId > 0 {
				pDeptId = &parentId
			}
			dept := SysDept{
				ParentDeptID: pDeptId,
				DeptName:     deptName,
				OrderNum:     orderNum,
				Leader:       leader,
				Phone:        phone,
				Email:        email,
				Status:       status,
			}
			dept.CreateBy = createBy
			dept.UpdateBy = updateBy
			dept.CreateTime = types.FlexTime{Time: now}
			dept.UpdateTime = types.FlexTime{Time: now}
			if err := tx.Create(&dept).Error; err != nil {
				return err
			}
			savedDeptID = dept.DeptID
			newMpath := parentMpath + strconv.Itoa(dept.DeptID) + "."
			if err := tx.Table("sys_dept").Where("dept_id = ?", dept.DeptID).Update("mpath", newMpath).Error; err != nil {
				return fmt.Errorf("设置新部门 mpath 失败: %w", err)
			}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	if isUpdate && status == "1" {
		if err := s.clearDeptUserCache(deptId); err != nil {
			return 0, err
		}
	}
	return savedDeptID, nil
}

func (s *DeptService) Delete(deptID int, updateBy string) error {
	var childCount int64
	if err := s.DB.Model(&SysDept{}).Where("parent_dept_id = ? AND del_flag = '0'", deptID).Count(&childCount).Error; err != nil {
		return err
	}
	if childCount > 0 {
		return fmt.Errorf("存在子部门,不允许删除")
	}
	if err := s.DB.Table("sys_dept").Where("dept_id = ?", deptID).Updates(map[string]interface{}{
		"del_flag":    "2",
		"update_by":   updateBy,
		"update_time": time.Now().UTC(),
	}).Error; err != nil {
		return err
	}
	if err := s.clearDeptUserCache(deptID); err != nil {
		return err
	}
	return nil
}

// DeptTreeselect 部门树(用于下拉选择,不带数据权限过滤)
func (s *DeptService) DeptTreeselect() ([]*TreeNode, error) {
	return s.DeptTreeselectFiltered("")
}

// DeptTreeselectFiltered 部门树(带数据权限过滤,对齐 NestJS treeselectByOrg: innerJoin sys_user)
func (s *DeptService) DeptTreeselectFiltered(dataScope string) ([]*TreeNode, error) {
	var depts []struct {
		DeptID   int    `gorm:"column:dept_id"`
		DeptName string `gorm:"column:dept_name"`
		ParentID int    `gorm:"column:parent_dept_id"`
	}
	q := s.DB.Table("sys_dept AS dept").
		Joins("INNER JOIN sys_user AS user ON dept.create_by = user.user_name").
		Select("dept.dept_id, dept.dept_name, dept.parent_dept_id").
		Where("dept.del_flag = '0'")
	if dataScope != "" {
		q = q.Where(dataScope)
	}
	if err := q.Group("dept.dept_id").Order("dept.parent_dept_id, dept.order_num").Find(&depts).Error; err != nil {
		return nil, err
	}

	nodes := make([]*TreeNode, 0, len(depts))
	for _, d := range depts {
		nodes = append(nodes, &TreeNode{
			ID:       d.DeptID,
			Label:    d.DeptName,
			ParentID: treeParentPtr(d.ParentID),
		})
	}
	return buildTree(nodes, 0), nil
}

// ListExclude 查询排除自身及子部门的部门列表(对齐 NestJS outList)
func (s *DeptService) ListExclude(deptID int) ([]map[string]interface{}, error) {
	results := make([]map[string]interface{}, 0)
	err := s.DB.Table("sys_dept").
		Select("dept_id AS deptId, dept_name AS deptName, order_num AS orderNum, status, CAST(ifnull(parent_dept_id,0) AS CHAR) AS parentId, create_time AS createTime").
		Where("del_flag = '0'").
		Where("concat('.',mpath) NOT LIKE ?", "%."+strconv.Itoa(deptID)+".%").
		Find(&results).Error
	return results, err
}

func (s *DeptService) FindChildsByParentID(parentID int) ([]SysDept, error) {
	var list []SysDept
	err := s.DB.Where("del_flag = '0' AND parent_dept_id = ?", parentID).Find(&list).Error
	return list, err
}

// ListByIdArrFilter 通过 id 数组查询,只取最深节点
// 对齐 NestJS sys_dept.service.ts:222 - 过滤掉"在 deptIdArr 中有后代"的条目
func (s *DeptService) ListByIdArrFilter(deptIdArr []int) ([]int, error) {
	if len(deptIdArr) == 0 {
		return deptIdArr, nil
	}
	var result []int
	if err := s.DB.Raw(`
		SELECT d.dept_id FROM sys_dept d
		WHERE d.del_flag = '0' AND d.dept_id IN ?
		AND NOT EXISTS (
			SELECT 1 FROM sys_dept d2
			WHERE d2.del_flag = '0' AND d2.dept_id != d.dept_id
			AND d2.dept_id IN ?
			AND CONCAT('.', d2.mpath) LIKE CONCAT('%.', d.dept_id, '.%')
		)
	`, deptIdArr, deptIdArr).Scan(&result).Error; err != nil {
		return nil, err
	}
	return result, nil
}

// DeptTreeByRoleID 获取角色的部门权限树
func (s *DeptService) DeptTreeByRoleID(roleID int) (map[string]interface{}, error) {
	tree, err := s.DeptTreeselect()
	if err != nil {
		return nil, err
	}

	var checkedKeys []int
	if err := s.DB.Table("sys_dept d").
		Joins("INNER JOIN sys_role_dept rd ON rd.dept_id = d.dept_id").
		Where("rd.role_id = ? AND d.del_flag = '0'", roleID).
		Pluck("d.dept_id", &checkedKeys).Error; err != nil {
		return nil, err
	}
	if checkedKeys == nil {
		checkedKeys = []int{}
	}

	return map[string]interface{}{
		"depts":       tree,
		"checkedKeys": checkedKeys,
	}, nil
}

// TreeNode 和 buildTree 定义在 menu_service.go 中,同包共用

// ========== DictService ==========

type DictService struct {
	DB *gorm.DB
}

func NewDictService(db *gorm.DB) *DictService {
	return &DictService{DB: db}
}

func (s *DictService) ListTypes(dictName, dictType, status, beginTime, endTime string, pageNum, pageSize int) ([]SysDictType, int64, error) {
	list := make([]SysDictType, 0)
	var total int64
	q := s.DB.Model(&SysDictType{})
	if dictName != "" {
		q = q.Where("dict_name LIKE ? ESCAPE '!'", "%"+utils.SanitizeLikeMysql(dictName)+"%")
	}
	if dictType != "" {
		q = q.Where("dict_type LIKE ? ESCAPE '!'", "%"+utils.SanitizeLikeMysql(dictType)+"%")
	}
	if status != "" {
		q = q.Where("status = ?", status)
	}
	if beginTime != "" {
		q = q.Where("create_time >= ?", beginTime)
	}
	if endTime != "" {
		q = q.Where("create_time < DATE_ADD(?, INTERVAL 1 DAY)", endTime)
	}
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	err := q.Offset(pagination.Offset(pageNum, pageSize)).Limit(pageSize).Find(&list).Error
	return list, total, err
}

func (s *DictService) ListDataByType(dictType string) ([]SysDictData, error) {
	list := make([]SysDictData, 0)
	err := s.DB.Table("sys_dict_data AS d").
		Joins("INNER JOIN sys_dict_type AS t ON t.dict_id = d.dict_type_dict_id AND t.status = '0'").
		Where("t.dict_type = ? AND d.status = '0'", dictType).
		Order("d.dict_sort").Find(&list).Error
	for i := range list {
		list[i].DictType = dictType
	}
	return list, err
}

// GetTypeByID 根据 ID 获取字典类型
func (s *DictService) GetTypeByID(dictID int) (*SysDictType, error) {
	var dt SysDictType
	err := s.DB.Where("dict_id = ?", dictID).First(&dt).Error
	return &dt, err
}

// CreateType 创建字典类型
func (s *DictService) CreateType(dt *SysDictType) error {
	now := time.Now().UTC()
	dt.CreateTime = types.FlexTime{Time: now}
	dt.UpdateTime = types.FlexTime{Time: now}
	return s.DB.Create(dt).Error
}

// UpdateType 更新字典类型
func (s *DictService) UpdateType(dt *SysDictType) error {
	return s.DB.Model(&SysDictType{}).Where("dict_id = ?", dt.DictID).Updates(map[string]interface{}{
		"dict_name":   dt.DictName,
		"dict_type":   dt.DictType,
		"status":      dt.Status,
		"remark":      dt.Remark,
		"update_by":   dt.UpdateBy,
		"update_time": time.Now().UTC(),
	}).Error
}

// DeleteTypes 删除字典类型(对齐 NestJS: 存在字典值时拒绝删除)
func (s *DictService) DeleteTypes(dictIDs []int) error {
	// 一次 GROUP BY 查出仍有字典值的 dictID,再一次 IN 取名(等价逐个 Count+First)
	var withData []struct {
		DictTypeID int `gorm:"column:dict_type_dict_id"`
	}
	if err := s.DB.Model(&SysDictData{}).
		Select("dict_type_dict_id").
		Where("dict_type_dict_id IN ?", dictIDs).
		Group("dict_type_dict_id").
		Having("COUNT(*) > 0").
		Scan(&withData).Error; err != nil {
		return err
	}
	hasDataSet := make(map[int]bool, len(withData))
	for _, row := range withData {
		hasDataSet[row.DictTypeID] = true
	}
	var errorNames []string
	if len(hasDataSet) > 0 {
		hasDataIDs := make([]int, 0, len(hasDataSet))
		for id := range hasDataSet {
			hasDataIDs = append(hasDataIDs, id)
		}
		var dictTypes []SysDictType
		if err := s.DB.Where("dict_id IN ?", hasDataIDs).Find(&dictTypes).Error; err != nil {
			return err
		}
		nameMap := make(map[int]string, len(dictTypes))
		for _, dt := range dictTypes {
			nameMap[dt.DictID] = dt.DictName
		}
		// 保持与 dictIDs 相同顺序拼接错误名
		for _, dictID := range dictIDs {
			if hasDataSet[dictID] {
				errorNames = append(errorNames, nameMap[dictID])
			}
		}
	}
	if len(errorNames) > 0 {
		return fmt.Errorf("%s已分配,不能删除", strings.Join(errorNames, ","))
	}
	return s.DB.Where("dict_id IN ?", dictIDs).Delete(&SysDictType{}).Error
}

// OptionSelectTypes 获取所有字典类型(用于下拉选项)
func (s *DictService) OptionSelectTypes() ([]SysDictType, error) {
	list := make([]SysDictType, 0)
	err := s.DB.Order("dict_id").Find(&list).Error
	return list, err
}

// ListData 分页查询字典数据
func (s *DictService) ListData(dictType, dictLabel, status string, pageNum, pageSize int) ([]SysDictData, int64, error) {
	list := make([]SysDictData, 0)
	var total int64
	q := s.DB.Table("sys_dict_data AS d")
	if dictType != "" {
		q = q.Joins("INNER JOIN sys_dict_type AS t ON t.dict_id = d.dict_type_dict_id").
			Where("t.dict_type = ?", dictType)
	}
	if dictLabel != "" {
		q = q.Where("d.dict_label LIKE ? ESCAPE '!'", "%"+utils.SanitizeLikeMysql(dictLabel)+"%")
	}
	if status != "" {
		q = q.Where("d.status = ?", status)
	}
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	err := q.Order("d.dict_sort").Offset(pagination.Offset(pageNum, pageSize)).Limit(pageSize).Find(&list).Error
	if dictType != "" {
		for i := range list {
			list[i].DictType = dictType
		}
	}
	return list, total, err
}

// DictDataDetailView 单条字典详情:实体 + JOIN 填充的 dictType(仅详情用,列表不吐该键)
type DictDataDetailView struct {
	*SysDictData
	DictType string `json:"dictType"`
}

// GetDataByCode 根据 dictCode 获取字典数据(含 dictType 字符串)
func (s *DictService) GetDataByCode(dictCode int) (*DictDataDetailView, error) {
	var dd SysDictData
	err := s.DB.Where("dict_data = ?", dictCode).First(&dd).Error
	if err != nil {
		return nil, err
	}
	if dd.DictTypeID != nil {
		var dictType string
		s.DB.Table("sys_dict_type").Select("dict_type").Where("dict_id = ?", *dd.DictTypeID).Take(&dictType)
		dd.DictType = dictType
	}
	return &DictDataDetailView{SysDictData: &dd, DictType: dd.DictType}, nil
}

// CreateData 创建字典数据(前端传 dictType 字符串,转为 FK)
func (s *DictService) CreateData(dd *SysDictData) error {
	if err := s.resolveDictTypeFK(dd); err != nil {
		return err
	}
	now := time.Now().UTC()
	dd.CreateTime = types.FlexTime{Time: now}
	dd.UpdateTime = types.FlexTime{Time: now}
	return s.DB.Create(dd).Error
}

// UpdateData 更新字典数据.
// remarkProvided = 请求体里是否显式出现过 remark 键,用于区分"未提供(保持原值)"与"显式传空串(清空)"--
// 对齐 NestJS save(整实体) 语义:base_entity.ts:13 的 remark 是 @IsOptional(),未提供则不动库值.
// DEC_20260726_000000 不能无条件写(省略字段会误清旧备注),也不能按 `!= ""` 条件写(清空静默失败)
func (s *DictService) UpdateData(dd *SysDictData, remarkProvided bool) error {
	if err := s.resolveDictTypeFK(dd); err != nil {
		return err
	}
	updates := map[string]interface{}{
		"dict_label":  dd.DictLabel,
		"dict_value":  dd.DictValue,
		"dict_sort":   dd.DictSort,
		"css_class":   dd.CSSClass,
		"list_class":  dd.ListClass,
		"is_default":  dd.IsDefault,
		"status":      dd.Status,
		"update_time": time.Now().UTC(),
	}
	// 外键只在能解析出目标时才写:两者都没传时(dictType 空且 dictTypeId 空)保持原归属,
	// 否则会把 dict_type_dict_id 清成 NULL 让该行脱离字典类型,列表里再也查不到
	if dd.DictTypeID != nil {
		updates["dict_type_dict_id"] = dd.DictTypeID
	}
	// 只有请求显式带了 remark 才写:带了就落库(含空串=清空),没带则保持原值
	if remarkProvided {
		updates["remark"] = dd.Remark
	}
	return s.DB.Model(&SysDictData{}).Where("dict_data = ?", dd.DictCode).Updates(updates).Error
}

// resolveDictTypeFK 从 DictType 字符串解析 FK(dictType 有值时总是重新解析)
func (s *DictService) resolveDictTypeFK(dd *SysDictData) error {
	if dd.DictType != "" {
		var dictID int
		if err := s.DB.Table("sys_dict_type").Select("dict_id").Where("dict_type = ?", dd.DictType).Take(&dictID).Error; err != nil {
			return fmt.Errorf("字典类型不存在: %s", dd.DictType)
		}
		dd.DictTypeID = &dictID
	}
	return nil
}

// DeleteData 删除字典数据
func (s *DictService) DeleteData(dictCodes []int) error {
	return s.DB.Where("dict_data IN ?", dictCodes).Delete(&SysDictData{}).Error
}

// ========== ConfigService ==========

type ConfigService struct {
	DB *gorm.DB
}

func NewConfigService(db *gorm.DB) *ConfigService {
	return &ConfigService{DB: db}
}

type ConfigListOpts struct {
	ConfigName string
	ConfigKey  string
	ConfigType string
	BeginTime  string
	EndTime    string
	PageNum    int
	PageSize   int
}

func (s *ConfigService) List(opts ConfigListOpts) ([]SysConfig, int64, error) {
	list := make([]SysConfig, 0)
	var total int64
	q := s.DB.Model(&SysConfig{})
	if opts.ConfigName != "" {
		q = q.Where("config_name LIKE ? ESCAPE '!'", "%"+utils.SanitizeLikeMysql(opts.ConfigName)+"%")
	}
	if opts.ConfigKey != "" {
		q = q.Where("config_key LIKE ? ESCAPE '!'", "%"+utils.SanitizeLikeMysql(opts.ConfigKey)+"%")
	}
	if opts.ConfigType != "" {
		q = q.Where("config_type = ?", opts.ConfigType)
	}
	if opts.BeginTime != "" {
		q = q.Where("create_time >= ?", opts.BeginTime)
	}
	if opts.EndTime != "" {
		q = q.Where("create_time < DATE_ADD(?, INTERVAL 1 DAY)", opts.EndTime)
	}
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	err := q.Offset(pagination.Offset(opts.PageNum, opts.PageSize)).Limit(opts.PageSize).Find(&list).Error
	return list, total, err
}

func (s *ConfigService) GetByKey(configKey string) (string, error) {
	var cfg SysConfig
	err := s.DB.Where("config_key = ?", configKey).First(&cfg).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return "", nil
		}
		return "", err
	}
	return cfg.ConfigValue, nil
}

// GetByID 根据 ID 获取配置
func (s *ConfigService) GetByID(configID int) (*SysConfig, error) {
	var cfg SysConfig
	err := s.DB.Where("config_id = ?", configID).First(&cfg).Error
	return &cfg, err
}

// InvalidateConfigCache 清 sys_config Redis 缓存(terax:sys:config:<key>)
// DEC_20260729_070451 lazyFind 加缓存后写入点必须失效,否则后台改参登录口吃旧值到 TTL
func (s *ConfigService) InvalidateConfigCache(configKeys ...string) {
	ctx := context.Background()
	for _, k := range configKeys {
		if k == "" {
			continue
		}
		if err := rds.Client.Del(ctx, SysConfigKey(k)).Err(); err != nil {
			logger.L.Warnf("[sys_config] 清缓存失败 key=%s: %v(改动已落库, 最长 %s 后随 TTL 生效)", k, err, TTLConfigCache)
		}
	}
}

// Create 创建配置
func (s *ConfigService) Create(cfg *SysConfig) error {
	var count int64
	if err := s.DB.Model(&SysConfig{}).Where("config_key = ?", cfg.ConfigKey).Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return fmt.Errorf("参数键值已存在,请更换")
	}
	now := time.Now().UTC()
	cfg.CreateTime = types.FlexTime{Time: now}
	cfg.UpdateTime = types.FlexTime{Time: now}
	if err := s.DB.Create(cfg).Error; err != nil {
		return err
	}
	// 新建也要清:读侧对"缺行"会缓存空串(防穿透),不清则新建的键在 TTL 内一直读到空串
	s.InvalidateConfigCache(cfg.ConfigKey)
	return nil
}

// Update 更新配置
func (s *ConfigService) Update(cfg *SysConfig) error {
	var count int64
	if err := s.DB.Model(&SysConfig{}).Where("config_key = ? AND config_id != ?", cfg.ConfigKey, cfg.ConfigID).Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return fmt.Errorf("参数键值已存在,请更换")
	}
	// 先取库里的旧 key:本次可能改了 config_key,只清新 key 会把旧 key 的缓存留在 Redis 里,
	// 旧 key 的消费方继续读到已被改名前的值(且再也不会被任何写入清掉)
	var oldKey string
	s.DB.Model(&SysConfig{}).Where("config_id = ?", cfg.ConfigID).Select("config_key").Scan(&oldKey)
	if err := s.DB.Model(&SysConfig{}).Where("config_id = ?", cfg.ConfigID).Updates(map[string]interface{}{
		"config_name":  cfg.ConfigName,
		"config_key":   cfg.ConfigKey,
		"config_value": cfg.ConfigValue,
		"config_type":  cfg.ConfigType,
		"remark":       cfg.Remark,
		"update_by":    cfg.UpdateBy,
		"update_time":  time.Now().UTC(),
	}).Error; err != nil {
		return err
	}
	s.InvalidateConfigCache(cfg.ConfigKey, oldKey)
	return nil
}

// DeleteConfigs 删除配置
func (s *ConfigService) DeleteConfigs(configIDs []int) error {
	// 删除前取 key:删完就查不到了,而读侧缓存是按 key 存的,不清则被删的键在 TTL 内仍读到旧值
	var keys []string
	s.DB.Model(&SysConfig{}).Where("config_id IN ?", configIDs).Pluck("config_key", &keys)
	if err := s.DB.Where("config_id IN ?", configIDs).Delete(&SysConfig{}).Error; err != nil {
		return err
	}
	s.InvalidateConfigCache(keys...)
	return nil
}
