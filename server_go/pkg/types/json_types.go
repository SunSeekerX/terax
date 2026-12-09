package types

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// DateOnly MySQL DATE 列类型,统一归一 "2006-01-02";禁止 *string(parseTime 回填 RFC3339 会写回 1292).
type DateOnly string

func (d *DateOnly) Scan(value interface{}) error {
	if value == nil {
		*d = ""
		return nil
	}
	switch v := value.(type) {
	case time.Time:
		*d = DateOnly(v.Format("2006-01-02"))
	case []byte:
		*d = DateOnly(dateOnlyTrim(string(v)))
	case string:
		*d = DateOnly(dateOnlyTrim(v))
	default:
		*d = DateOnly(fmt.Sprintf("%v", v))
	}
	return nil
}

func (d DateOnly) Value() (driver.Value, error) {
	if d == "" {
		return nil, nil
	}
	return string(d), nil
}

func (d DateOnly) MarshalJSON() ([]byte, error) {
	if d == "" {
		return []byte("null"), nil
	}
	return json.Marshal(string(d))
}

func (d *DateOnly) UnmarshalJSON(data []byte) error {
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}
	*d = DateOnly(dateOnlyTrim(s))
	return nil
}

// dateOnlyTrim 取日期部分(前10位 "2006-01-02"),兼容 "2026-07-08" 与 "2026-07-08T00:00:00Z"
func dateOnlyTrim(s string) string {
	if len(s) >= 10 {
		return s[:10]
	}
	return s
}

// JSON 辅助类型,用于 GORM 的 JSON 列
type JSONMap map[string]interface{}

func (j *JSONMap) Scan(value interface{}) error {
	if value == nil {
		*j = nil
		return nil
	}
	bytes, ok := value.([]byte)
	if !ok {
		s, ok := value.(string)
		if !ok {
			return nil
		}
		bytes = []byte(s)
	}
	return json.Unmarshal(bytes, j)
}

func (j JSONMap) Value() (driver.Value, error) {
	if j == nil {
		return nil, nil
	}
	return json.Marshal(j)
}

type JSONArray []interface{}

func (j JSONArray) MarshalJSON() ([]byte, error) {
	if j == nil {
		return []byte("null"), nil
	}
	return json.Marshal([]interface{}(j))
}

func (j *JSONArray) Scan(value interface{}) error {
	if value == nil {
		*j = nil
		return nil
	}
	bytes, ok := value.([]byte)
	if !ok {
		s, ok := value.(string)
		if !ok {
			return nil
		}
		bytes = []byte(s)
	}
	return json.Unmarshal(bytes, j)
}

func (j JSONArray) Value() (driver.Value, error) {
	if j == nil {
		return nil, nil
	}
	return json.Marshal(j)
}

// IntSlice 取 JSON 数组中的整数元素(json.Unmarshal 数字落 float64),非数字元素跳过
func (j JSONArray) IntSlice() []int {
	if len(j) == 0 {
		return nil
	}
	out := make([]int, 0, len(j))
	for _, item := range j {
		switch v := item.(type) {
		case float64:
			out = append(out, int(v))
		case int:
			out = append(out, v)
		}
	}
	return out
}

// Ints 将 JSONArray 转为非 nil []int,兼容进程内 int/int64 与 JSON 反序列化 float64/json.Number
func (a JSONArray) Ints() []int {
	ids := make([]int, 0, len(a))
	for _, item := range a {
		switch value := item.(type) {
		case int:
			ids = append(ids, value)
		case int64:
			ids = append(ids, int(value))
		case float64:
			ids = append(ids, int(value))
		case json.Number:
			if n, err := value.Int64(); err == nil {
				ids = append(ids, int(n))
			}
		}
	}
	return ids
}

// IntsToJSONArray 将 []int 转为非 nil JSONArray
func IntsToJSONArray(ids []int) JSONArray {
	array := make(JSONArray, 0, len(ids))
	for _, id := range ids {
		array = append(array, id)
	}
	return array
}

// IntArray 用于 JSON int 数组列
type IntArray []int

func (a *IntArray) Scan(value interface{}) error {
	if value == nil {
		*a = nil
		return nil
	}
	bytes, ok := value.([]byte)
	if !ok {
		s, ok := value.(string)
		if !ok {
			return nil
		}
		bytes = []byte(s)
	}
	return json.Unmarshal(bytes, a)
}

func (a IntArray) Value() (driver.Value, error) {
	if a == nil {
		return nil, nil
	}
	return json.Marshal(a)
}

// Uint16Slice 用于 JSON uint16 数组列(TLS 指纹配置等)
type Uint16Slice []uint16

func (a *Uint16Slice) Scan(value interface{}) error {
	if value == nil {
		*a = nil
		return nil
	}
	bytes, ok := value.([]byte)
	if !ok {
		s, ok := value.(string)
		if !ok {
			return nil
		}
		bytes = []byte(s)
	}
	return json.Unmarshal(bytes, a)
}

func (a Uint16Slice) Value() (driver.Value, error) {
	if a == nil {
		return nil, nil
	}
	return json.Marshal(a)
}

// StringArray 用于 simple_array 类型列
type StringArray []string

func (s *StringArray) Scan(value interface{}) error {
	if value == nil {
		*s = nil
		return nil
	}
	bytes, ok := value.([]byte)
	if !ok {
		str, ok := value.(string)
		if !ok {
			return nil
		}
		bytes = []byte(str)
	}
	return json.Unmarshal(bytes, s)
}

func (s StringArray) Value() (driver.Value, error) {
	if s == nil {
		return nil, nil
	}
	return json.Marshal(s)
}

// BigIntStr 是 int64 类型但 JSON 序列化为 string(对齐 TypeORM bigint 行为)
type BigIntStr int64

func (b BigIntStr) MarshalJSON() ([]byte, error) {
	return json.Marshal(strconv.FormatInt(int64(b), 10))
}

func (b *BigIntStr) UnmarshalJSON(data []byte) error {
	var s string
	if err := json.Unmarshal(data, &s); err == nil {
		v, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			return err
		}
		*b = BigIntStr(v)
		return nil
	}
	var n int64
	if err := json.Unmarshal(data, &n); err != nil {
		return err
	}
	*b = BigIntStr(n)
	return nil
}

// DecimalStr 是 string 类型,JSON 序列化为 string(对齐 TypeORM decimal 行为)
// GORM 扫描 decimal/numeric 列时直接存为字符串,无需 shopspring/decimal 依赖
type DecimalStr string

func (d DecimalStr) MarshalJSON() ([]byte, error) {
	return json.Marshal(string(d))
}

func (d *DecimalStr) UnmarshalJSON(data []byte) error {
	var s string
	if err := json.Unmarshal(data, &s); err == nil {
		*d = DecimalStr(s)
		return nil
	}
	// 兼容数字类型输入
	var f float64
	if err := json.Unmarshal(data, &f); err != nil {
		return err
	}
	*d = DecimalStr(fmt.Sprintf("%g", f))
	return nil
}

func (d *DecimalStr) Scan(value interface{}) error {
	if value == nil {
		*d = ""
		return nil
	}
	switch v := value.(type) {
	case []byte:
		*d = DecimalStr(v)
	case string:
		*d = DecimalStr(v)
	default:
		*d = DecimalStr(fmt.Sprintf("%v", v))
	}
	return nil
}

func (d DecimalStr) Value() (driver.Value, error) {
	if d == "" {
		return nil, nil
	}
	return string(d), nil
}

// Float64 将 DecimalStr 解析为 float64,解析失败返回 0
func (d DecimalStr) Float64() float64 {
	v, _ := strconv.ParseFloat(string(d), 64)
	return v
}

// Float64Str 是 float64 类型但 JSON 序列化为 string(对齐 TypeORM decimal 行为)
// 适用于需要参与算术运算但 JSON 输出需要字符串的 decimal 列
type Float64Str float64

func (f Float64Str) MarshalJSON() ([]byte, error) {
	return json.Marshal(strconv.FormatFloat(float64(f), 'f', -1, 64))
}

func (f *Float64Str) UnmarshalJSON(data []byte) error {
	var s string
	if err := json.Unmarshal(data, &s); err == nil {
		v, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return err
		}
		*f = Float64Str(v)
		return nil
	}
	var n float64
	if err := json.Unmarshal(data, &n); err != nil {
		return err
	}
	*f = Float64Str(n)
	return nil
}

// FlexInt 底层 int,JSON 反序列化兼容 number 和 string(如 74 或 "74")
type FlexInt int

func (fi FlexInt) MarshalJSON() ([]byte, error) {
	return json.Marshal(int(fi))
}

func (fi *FlexInt) UnmarshalJSON(data []byte) error {
	var n int
	if err := json.Unmarshal(data, &n); err == nil {
		*fi = FlexInt(n)
		return nil
	}
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}
	v, err := strconv.Atoi(s)
	if err != nil {
		return err
	}
	*fi = FlexInt(v)
	return nil
}

func (fi *FlexInt) Scan(value interface{}) error {
	if value == nil {
		*fi = 0
		return nil
	}
	switch v := value.(type) {
	case int64:
		*fi = FlexInt(v)
	case []byte:
		n, _ := strconv.Atoi(string(v))
		*fi = FlexInt(n)
	case string:
		n, _ := strconv.Atoi(v)
		*fi = FlexInt(n)
	}
	return nil
}

// IntID 整数外键的严格 JSON 反序列化: 只收整数值的 JSON number--
// 接受 1 和 1.0(对齐 NestJS @IsInt: JS 中 1.0===1 放行), 拒 1.9(非整数)与 "1"(字符串, 非 number).
// 用途: 与 NestJS @IsInt 外键字段两端严格对齐, 杜绝原生 int 绑定拒 1.0 而 NestJS 放行的 wire-level 漂移 [review]
type IntID int

func (id IntID) MarshalJSON() ([]byte, error) { return json.Marshal(int(id)) }

func (id *IntID) UnmarshalJSON(data []byte) error {
	// 先按整数收(拒 1.0/字符串), 失败再看是否整数值浮点(收 1.0, 仍拒 1.9/字符串)
	var n int64
	if err := json.Unmarshal(data, &n); err == nil {
		*id = IntID(n)
		return nil
	}
	var f float64
	if err := json.Unmarshal(data, &f); err != nil {
		return fmt.Errorf("必须是整数") // 字符串/bool/对象等非 number
	}
	if f != float64(int64(f)) {
		return fmt.Errorf("必须是整数") // 1.9 这类非整数浮点
	}
	*id = IntID(int64(f))
	return nil
}

// IntPtr 把 *IntID 转成 *int(nil 保持 nil), 供 DTO 解出后传给 service 的 *int 参数
func (id *IntID) IntPtr() *int {
	if id == nil {
		return nil
	}
	v := int(*id)
	return &v
}

// IntIDsToInts 把 []IntID 转成 []int, 供 DTO 解出后传给 service 的 []int 参数
func IntIDsToInts(ids []IntID) []int {
	out := make([]int, len(ids))
	for i, v := range ids {
		out[i] = int(v)
	}
	return out
}

// IntNum 整数值标量(status/baseWeight/tier 等写整数列的字段)的 JSON 反序列化:
// 收 number(含 1.0) 与数字字符串("1"/"1.0")-> 整数值; 拒非整数(1.9/"1.9")与非数字("abc"/bool/数组).
// 与 IntID 区别: IntNum 额外收数字字符串(对齐这些字段的 NestJS @IsInt+@Type(()=>Number) coerce);
// IntID 是外键, 不收字符串(NestJS 外键去掉了 @Type).range 约束仍靠 binding tag(底层 Kind=Int)[review]
type IntNum int

func (n IntNum) MarshalJSON() ([]byte, error) { return json.Marshal(int(n)) }

func (n *IntNum) UnmarshalJSON(data []byte) error {
	var i int64
	if err := json.Unmarshal(data, &i); err == nil { // 整数 number(拒 1.0/字符串, 下面补)
		*n = IntNum(i)
		return nil
	}
	var f float64
	if err := json.Unmarshal(data, &f); err == nil { // number 但非整数字面(1.0 收, 1.9 拒)
		if f != float64(int64(f)) {
			return fmt.Errorf("必须是整数")
		}
		*n = IntNum(int64(f))
		return nil
	}
	var s string // 数字字符串: Number(s) 归一后要求整数值(对齐 NestJS @Type(()=>Number)+@IsInt)
	if err := json.Unmarshal(data, &s); err != nil {
		return fmt.Errorf("必须是整数") // bool/数组/对象等
	}
	p, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || p != float64(int64(p)) {
		return fmt.Errorf("必须是整数") // "abc"/"1.9"/空串
	}
	*n = IntNum(int64(p))
	return nil
}

func (fi FlexInt) Value() (driver.Value, error) {
	return int64(fi), nil
}

// FlexString 底层 string,JSON 反序列化兼容 string 和 number(如 "1" 或 1)
type FlexString string

func (fs FlexString) MarshalJSON() ([]byte, error) {
	return json.Marshal(string(fs))
}

func (fs *FlexString) UnmarshalJSON(data []byte) error {
	var s string
	if err := json.Unmarshal(data, &s); err == nil {
		*fs = FlexString(s)
		return nil
	}
	var n json.Number
	if err := json.Unmarshal(data, &n); err != nil {
		return err
	}
	*fs = FlexString(n.String())
	return nil
}

func (fs *FlexString) Scan(value interface{}) error {
	if value == nil {
		*fs = ""
		return nil
	}
	switch v := value.(type) {
	case []byte:
		*fs = FlexString(v)
	case string:
		*fs = FlexString(v)
	default:
		*fs = FlexString(fmt.Sprintf("%v", v))
	}
	return nil
}

func (fs FlexString) Value() (driver.Value, error) {
	return string(fs), nil
}
