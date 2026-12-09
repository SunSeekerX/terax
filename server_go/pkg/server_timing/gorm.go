package server_timing

import (
	"time"

	"gorm.io/gorm"
)

// gormStartKey GORM Statement.Settings 里存本次 SQL 起点(每个 *gorm.DB 语句独立,Instance 级 Set/Get)
const gormStartKey = "server_timing:start"

// RegisterGORM 给 GORM 注册全局回调,把每次 SQL 执行耗时打进请求 collector(db metric).
// 仅当请求 context 携带活跃 collector 时记录(非 Admin UI 请求零开销).
// 覆盖 query/create/update/delete/row/raw 六类操作;Before 记起点,After 记区间(count=1/次 SQL).
func RegisterGORM(db *gorm.DB) error {
	c := db.Callback()
	if err := c.Query().Before("gorm:query").Register("server_timing:before_query", stBefore); err != nil {
		return err
	}
	if err := c.Query().After("gorm:query").Register("server_timing:after_query", stAfter); err != nil {
		return err
	}
	if err := c.Create().Before("gorm:create").Register("server_timing:before_create", stBefore); err != nil {
		return err
	}
	if err := c.Create().After("gorm:create").Register("server_timing:after_create", stAfter); err != nil {
		return err
	}
	if err := c.Update().Before("gorm:update").Register("server_timing:before_update", stBefore); err != nil {
		return err
	}
	if err := c.Update().After("gorm:update").Register("server_timing:after_update", stAfter); err != nil {
		return err
	}
	if err := c.Delete().Before("gorm:delete").Register("server_timing:before_delete", stBefore); err != nil {
		return err
	}
	if err := c.Delete().After("gorm:delete").Register("server_timing:after_delete", stAfter); err != nil {
		return err
	}
	if err := c.Row().Before("gorm:row").Register("server_timing:before_row", stBefore); err != nil {
		return err
	}
	if err := c.Row().After("gorm:row").Register("server_timing:after_row", stAfter); err != nil {
		return err
	}
	if err := c.Raw().Before("gorm:raw").Register("server_timing:before_raw", stBefore); err != nil {
		return err
	}
	if err := c.Raw().After("gorm:raw").Register("server_timing:after_raw", stAfter); err != nil {
		return err
	}
	return nil
}

func stBefore(db *gorm.DB) {
	if db.Statement == nil || db.Statement.Context == nil || !Active(db.Statement.Context) {
		return
	}
	db.InstanceSet(gormStartKey, time.Now())
}

func stAfter(db *gorm.DB) {
	if db.Statement == nil || db.Statement.Context == nil {
		return
	}
	v, ok := db.InstanceGet(gormStartKey)
	if !ok {
		return
	}
	start, ok := v.(time.Time)
	if !ok {
		return
	}
	Record(db.Statement.Context, MetricDatabase, start, time.Now(), 1)
}
