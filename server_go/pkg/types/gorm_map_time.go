package types

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"reflect"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/schema"

	"terax_server/pkg/utils"
)

var (
	goTimeType   = reflect.TypeFor[time.Time]()
	flexTimeType = reflect.TypeFor[FlexTime]()
)

// RegisterMapTimeNormalizer 全局 Update 回调:map Updates 的时间列字符串转 time.Time,JSON 列 map/slice 序列化.
// DEC_20260611_171423 create_time/update_time 只放行 time.Time/FlexTime,客户端写入一律丢弃.
func RegisterMapTimeNormalizer(db *gorm.DB) error {
	return db.Callback().Update().Before("gorm:update").Register("terax:normalize_map_time", normalizeMapTimeValues)
}

func normalizeMapTimeValues(db *gorm.DB) {
	updates, ok := db.Statement.Dest.(map[string]any)
	if !ok {
		return
	}
	// JSON 列值序列化(不依赖 schema):GORM 对 Updates(map) 里的 map/slice(含 []string/[]int 等 typed slice)不序列化,
	// 裸传 mysql 驱动报 unsupported type.凡非 driver.Valuer,非 []byte 的 map/slice/array 一律 json.Marshal 成
	// []byte(驱动接受, 存进 json 列);已是 JSONMap/JSONArray/StringArray 等 Valuer 的自行序列化,跳过(幂等).
	for key, value := range updates {
		if value == nil {
			continue
		}
		if _, isValuer := value.(driver.Valuer); isValuer {
			continue
		}
		rv := reflect.ValueOf(value)
		switch rv.Kind() {
		case reflect.Map, reflect.Slice, reflect.Array:
			if rv.Kind() != reflect.Map && rv.Type().Elem().Kind() == reflect.Uint8 {
				continue // []byte 是驱动原生 blob,不转
			}
			jsonBytes, err := json.Marshal(value)
			if err != nil {
				db.AddError(fmt.Errorf("JSON 列 %s 序列化失败: %w", key, err))
				return
			}
			updates[key] = jsonBytes
		}
	}
	if db.Statement.Schema == nil {
		return
	}
	for key, value := range updates {
		// 与 GORM 构建 SQL 时相同的 key->字段解析(兼容 camelCase/snake_case)
		field := db.Statement.Schema.LookUpField(key)
		if field == nil {
			continue
		}
		if field.DBName == "create_time" || field.DBName == "update_time" {
			// 审计字段只放行服务端代码设置的时间类型值,客户端 JSON(string/null/number 等)产不出这些类型
			switch value.(type) {
			case time.Time, *time.Time, FlexTime, *FlexTime:
			default:
				delete(updates, key)
			}
			continue
		}
		str, isString := value.(string)
		if !isString {
			continue
		}
		fieldType := field.IndirectFieldType
		if fieldType != goTimeType && fieldType != flexTimeType {
			continue
		}
		if str == "" {
			updates[key] = nil
			continue
		}
		parsed := utils.ParseTimeString(str)
		if parsed == nil {
			db.AddError(fmt.Errorf("时间字段 %s 的值无法解析: %q", key, str))
			return
		}
		updates[key] = *parsed
	}
	ensureMapUpdateTime(db, updates)
}

// ensureMapUpdateTime 给 Updates(map) 补 update_time,与 struct 更新路径一致.
// DEC_20260727_131337 map 更新不触发 BeforeUpdate 写列;统一在回调层补,跳过 AutoUpdateTime/已显式赋值/Schema 为空.
func ensureMapUpdateTime(db *gorm.DB, updates map[string]any) {
	if db.Statement.Schema == nil {
		return
	}
	applyMapUpdateTime(db.Statement.Schema, updates, time.Now().UTC())
}

// applyMapUpdateTime 是上面那三条边界的纯函数实现(不碰 DB,不取当前时间,now 由调用方传入),
// 判定逻辑全收在这里,改动须逐条核对上面那三条边界
func applyMapUpdateTime(s *schema.Schema, updates map[string]any, now time.Time) {
	field := s.LookUpField("update_time")
	if field == nil || field.AutoUpdateTime > 0 {
		return
	}
	// map key 可能是 camelCase 也可能是 snake_case,按 schema 解析后比对字段身份,不能只看字面 key
	for key := range updates {
		if f := s.LookUpField(key); f != nil && f.DBName == field.DBName {
			return
		}
	}
	updates[field.DBName] = now
}
