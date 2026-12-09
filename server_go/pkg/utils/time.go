package utils

import (
	"fmt"
	"time"
	// DEC_20260927_224818 嵌入 IANA 时区库,Windows/精简镜像缺系统 tzdata 时仍可加载业务时区
	_ "time/tzdata"
)

const (
	TimeFormatDate     = "2006-01-02"
	TimeFormatDateTime = "2006-01-02 15:04:05"
	TimeFormatMilli    = "2006-01-02 15:04:05.000"
	TimeFormatHour     = "2006-01-02 15"
	TimeFormatMinute   = "2006-01-02 15:04"
	TimeFormatMonth    = "2006-01"
)

// BizLoc 业务时区,默认 Asia/Shanghai,启动时由 InitBizTimezone 覆盖
var BizLoc = time.FixedZone("CST", 8*3600)

// BizTzName 业务时区 IANA 名(用于 ClickHouse toTimeZone SQL 等需要字符串的场景)
var BizTzName = "Asia/Shanghai"

// InitBizTimezone 从配置的时区名初始化 BizLoc 和 BizTzName(启动时调用一次)
func InitBizTimezone(tzName string) {
	loc, err := time.LoadLocation(tzName)
	if err != nil {
		panic(fmt.Sprintf("invalid biz_timezone %q: %v", tzName, err))
	}
	BizLoc = loc
	BizTzName = tzName
}

// FormatBizTime UTC 时间转业务时区时间字符串(yyyy-MM-dd HH:mm:ss)
func FormatBizTime(t time.Time) string {
	return t.In(BizLoc).Format(TimeFormatDateTime)
}

// FormatBizDate UTC 时间转业务时区日期字符串(yyyy-MM-dd)
func FormatBizDate(t time.Time) string {
	return t.In(BizLoc).Format(TimeFormatDate)
}

// DEC_20260723_000000 BizMonth 当前业务月 yyyy-MM(部门月预算分桶)
func BizMonth() string {
	return time.Now().In(BizLoc).Format("2006-01")
}

// SecondsToBizMidnight 到业务时区午夜的剩余秒数(日桶 TTL)
func SecondsToBizMidnight() time.Duration {
	now := time.Now().In(BizLoc)
	nextMidnight := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, BizLoc).AddDate(0, 0, 1)
	return nextMidnight.Sub(now) + time.Second
}

// SecondsToBizMonthEnd 到业务时区月末的剩余秒数(月桶 TTL 自然过期到下月)
func SecondsToBizMonthEnd() time.Duration {
	now := time.Now().In(BizLoc)
	firstNextMonth := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, BizLoc).AddDate(0, 1, 0)
	return firstNextMonth.Sub(now) + time.Second
}

// ParseBizTime 业务时区时间字符串转 UTC time.Time
// 支持 yyyy-MM-dd HH:mm:ss / yyyy-MM-ddTHH:mm:ss / yyyy-MM-dd,全仓唯一实现
func ParseBizTime(s string) (time.Time, error) {
	for _, layout := range []string{TimeFormatDateTime, "2006-01-02T15:04:05", TimeFormatDate} {
		if t, err := time.ParseInLocation(layout, s, BizLoc); err == nil {
			return t.UTC(), nil
		}
	}
	return time.Time{}, fmt.Errorf("cannot parse biz time: %s", s)
}

// FormatUtcMinute 跨端共享 Redis 结构的 UTC 分钟键(YYYY-MM-DDTHH:mmZ)
// 跨模块与统计指标统一采用 UTC 分钟键格式(terax:rpm:*)
func FormatUtcMinute(t time.Time) string {
	return t.UTC().Format("2006-01-02T15:04") + "Z"
}

// ParseTimeString 兼容多格式的时间字符串解析:RFC3339 自带时区直接转 UTC.
// 无时区字符串按业务时区解析转 UTC,解析失败返回 nil
func ParseTimeString(s string) *time.Time {
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		utc := t.UTC()
		return &utc
	}
	for _, layout := range []string{TimeFormatDateTime, TimeFormatDate} {
		if t, err := time.ParseInLocation(layout, s, BizLoc); err == nil {
			utc := t.UTC()
			return &utc
		}
	}
	return nil
}
