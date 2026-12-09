// Package pagination 全项目分页解析与 offset 计算唯一实现
package pagination

import (
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

// MaxOffset 深分页护栏,offset 超限静默钳制--保护 DB,正常翻页永远到不了
const MaxOffset = 100000

// maxPageSize pageSize 通用上限
const maxPageSize = 500

// Offset 计算分页 offset,pageNum<1 按 1 处理,结果钳制在 MaxOffset 以内
func Offset(pageNum, pageSize int) int {
	if pageNum <= 1 || pageSize <= 0 {
		return 0
	}
	// 先比较再乘,避免超大页码在深分页限幅前发生整数溢出.
	if pageNum-1 > MaxOffset/pageSize {
		return MaxOffset
	}
	return (pageNum - 1) * pageSize
}

// ParsePage 解析 query 参数 pageNum/pageSize,默认 1/defaultSize,钳 pageSize[1,500],pageNum>=1
func ParsePage(c *gin.Context, defaultSize int) (pageNum, pageSize int) {
	return ParsePageStrings(c.Query("pageNum"), c.Query("pageSize"), defaultSize)
}

// ParsePageLimit 同 ParsePage,但 pageSize 上限由调用方给定;maxSize<=0 表示不设上限(仅供存量无上限入口保留原语义)
func ParsePageLimit(c *gin.Context, defaultSize, maxSize int) (pageNum, pageSize int) {
	return ParsePageStringsLimit(c.Query("pageNum"), c.Query("pageSize"), defaultSize, maxSize)
}

// ParsePageStrings 解析字符串形式的分页参数(非 gin query 场景),钳制规则同 ParsePage
func ParsePageStrings(pageNumStr, pageSizeStr string, defaultSize int) (pageNum, pageSize int) {
	return ParsePageStringsLimit(pageNumStr, pageSizeStr, defaultSize, maxPageSize)
}

// ParsePageStringsLimit 同 ParsePageStrings,pageSize 上限由调用方给定;maxSize<=0 表示不设上限
func ParsePageStringsLimit(pageNumStr, pageSizeStr string, defaultSize, maxSize int) (pageNum, pageSize int) {
	pageNum = parsePageIntLike(pageNumStr)
	pageSize = parsePageIntLike(pageSizeStr)
	if pageNum < 1 {
		pageNum = 1
	}
	if pageSize < 1 {
		pageSize = defaultSize
	}
	if maxSize > 0 && pageSize > maxSize {
		pageSize = maxSize
	}
	return pageNum, pageSize
}

// QueryInt 解析整数 query 参数;缺失或非整数返回 def
func QueryInt(c *gin.Context, key string, def int) int {
	value, err := strconv.Atoi(c.Query(key))
	if err != nil {
		return def
	}
	return value
}

// ParamInt 解析整数路径参数;ok=false 表示缺失或非整数,正负校验由调用方按各自契约处理
func ParamInt(c *gin.Context, key string) (int, bool) {
	value, err := strconv.Atoi(c.Param(key))
	if err != nil {
		return 0, false
	}
	return value, true
}

// NormalizeLimitOffset 规整分页参数并计算 offset: pageNum<1 取 1, pageSize<=0 取 defaultSize, maxSize>0 且超限时钳制
func NormalizeLimitOffset(pageNum, pageSize, defaultSize, maxSize int) (page, size, offset int) {
	page = pageNum
	if page < 1 {
		page = 1
	}
	size = pageSize
	if size <= 0 {
		size = defaultSize
	}
	if maxSize > 0 && size > maxSize {
		size = maxSize
	}
	return page, size, (page - 1) * size
}

// OptionalInt 可选整数参数解析: 空串或非整数返回 nil(表示"不筛此条件"), 而非 0
func OptionalInt(raw string) *int {
	if raw == "" {
		return nil
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		return nil
	}
	return &v
}

// parsePageIntLike 解析分页参数的整数值字符串:
// 收 "2"/"2.0" 这类整数值写法, 非整数("2.5")或非数字("abc")回 0 交上层按默认值兜底.
// 对齐 NestJS PaginationPipe 的整数值小数串语义, 消除 Go 对 "2.0" 直接回默认的反向漂移.
func parsePageIntLike(v string) int {
	v = strings.TrimSpace(v)
	if v == "" {
		return 0
	}
	if n, err := strconv.Atoi(v); err == nil {
		return n
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil || f != float64(int64(f)) {
		return 0
	}
	return int(f)
}
