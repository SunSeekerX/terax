package sn_decode

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"terax_server/internal/core/contract"
)

type Result struct {
	Matched           bool   `json:"matched"`
	Brand             string `json:"brand"`
	RuleName          string `json:"ruleName,omitempty"`
	SerialNumber      string `json:"serialNumber"`
	ManufactureYear   int    `json:"manufactureYear,omitempty"`
	ManufactureMonth  int    `json:"manufactureMonth,omitempty"`
	ManufactureLabel  string `json:"manufactureLabel,omitempty"`
	MiningEraRisk     string `json:"miningEraRisk"` // high | low | unknown
	MiningEraSummary  string `json:"miningEraSummary"`
	EstWarrantyUntil  string `json:"estWarrantyUntil,omitempty"`
	InWarranty        bool   `json:"inWarranty"`
	PersonalRMA       bool   `json:"personalRma"`
	Notes             string `json:"notes,omitempty"`
}

var asusYearMap = map[string]int{
	"K": 2019, "L": 2020, "M": 2021, "N": 2022, "P": 2023, "R": 2024, "S": 2025, "T": 2026, "U": 2027,
}

var samsungYearMap = map[string]int{
	"A": 2010, "B": 2011, "C": 2012, "D": 2013, "F": 2014, "G": 2015,
	"H": 2016, "J": 2017, "K": 2018, "M": 2019, "N": 2020,
	"R": 2021, "T": 2022, "W": 2023, "X": 2024, "Y": 2025, "Z": 2026,
}

// Apple 12-char legacy SN (2010-2020): 4th char encodes year + half-year (1=H1, 2=H2).
type appleHalfYear struct {
	year int
	half int
}

var appleHalfYearMap = map[string]appleHalfYear{
	"C": {2010, 1}, "D": {2010, 2},
	"F": {2011, 1}, "G": {2011, 2},
	"H": {2012, 1}, "J": {2012, 2},
	"K": {2013, 1}, "L": {2013, 2},
	"M": {2014, 1}, "N": {2014, 2},
	"P": {2015, 1}, "Q": {2015, 2},
	"R": {2016, 1}, "S": {2016, 2},
	"T": {2017, 1}, "V": {2017, 2},
	"W": {2018, 1}, "X": {2018, 2},
	"Y": {2019, 1}, "Z": {2019, 2},
}

const appleWeekAlphabet = "123456789CDFGHJKLMNPQRSTVWXYZ"

func Decode(brand, rawSN string, rules []contract.SNRule, now time.Time) Result {
	sn := strings.ToUpper(strings.TrimSpace(rawSN))
	if now.IsZero() {
		now = time.Now()
	}
	res := Result{
		Brand:            brand,
		SerialNumber:     sn,
		MiningEraRisk:    "unknown",
		MiningEraSummary: "未匹配到该品牌 SN 编码规则，请核对位数或手动对照官方保修查询。",
	}
	if sn == "" {
		return res
	}
	for _, r := range rules {
		if brand != "" && !strings.EqualFold(r.Brand, brand) {
			continue
		}
		re, err := regexp.Compile(r.Pattern)
		if err != nil {
			continue
		}
		m := re.FindStringSubmatch(sn)
		if len(m) == 0 || r.YearGroup >= len(m) || r.MonthGroup >= len(m) {
			continue
		}
		// Lookup-only / randomized serial rules (no plaintext manufacture date encoded in S/N)
		if (r.YearGroup == 0 && r.MonthGroup == 0) || r.YearFormat == "lookup_only" || r.YearFormat == "randomized" {
			res.Matched = true
			res.Brand = r.Brand
			res.RuleName = r.RuleName
			res.PersonalRMA = r.PersonalRMA
			res.Notes = r.Notes
			res.MiningEraRisk = "unknown"
			res.MiningEraSummary = "已匹配该品牌序列号格式，但序列号未明文编码出厂日期，请参考下方官方保修或 OSD 核验指引。"
			return res
		}
		yr, half, okY := parseYear(m[r.YearGroup], r.YearFormat, now)
		mo, okM := parseMonth(m[r.MonthGroup], r.MonthFormat, half)
		if !okY || !okM {
			continue
		}
		res.Matched = true
		res.Brand = r.Brand
		res.RuleName = r.RuleName
		res.ManufactureYear = yr
		res.ManufactureMonth = mo
		res.ManufactureLabel = fmt.Sprintf("%04d-%02d", yr, mo)
		res.PersonalRMA = r.PersonalRMA
		res.Notes = r.Notes

		if strings.EqualFold(r.Category, "monitor") {
			res.MiningEraRisk = "low"
			res.MiningEraSummary = "已解码显示器出厂年月，常规核验屏幕坏点、漏光/OLED 通电时长与保修状态即可。"
		} else {
			// 以太坊矿潮核心高危期：2020-09 至 2022-09
			ym := yr*100 + mo
			if ym >= 202009 && ym <= 202209 {
				res.MiningEraRisk = "high"
				res.MiningEraSummary = "出厂日期落在 2020-09 ~ 2022-09 矿潮高危窗口，若为 30 系/6000 系无原始购买凭证卡需重点验焊点、核心周边变色与显存温度。"
			} else {
				res.MiningEraRisk = "low"
				res.MiningEraSummary = "出厂日期不在以太坊大规模矿潮窗口内，常规验外观、烤机温度与保修即可。"
			}
		}

		if r.WarrantyYears > 0 {
			exp := time.Date(yr+r.WarrantyYears, time.Month(mo), 28, 0, 0, 0, 0, time.UTC)
			res.EstWarrantyUntil = exp.Format("2006-01")
			res.InWarranty = exp.After(now)
		}
		return res
	}
	return res
}

func parseYear(token, format string, now time.Time) (int, int, bool) {
	switch format {
	case "yyyy":
		y, err := strconv.Atoi(token)
		return y, 0, err == nil && y >= 2015 && y <= 2035
	case "yy":
		y, err := strconv.Atoi(token)
		return 2000 + y, 0, err == nil && y >= 15 && y <= 35
	case "y_single_decade":
		d, err := strconv.Atoi(token)
		if err != nil || d < 0 || d > 9 {
			return 0, 0, false
		}
		curYear := now.Year()
		if curYear < 2020 {
			curYear = 2026
		}
		yr := (curYear/10)*10 + d
		if yr > curYear {
			yr -= 10
		}
		return yr, 0, true
	case "alpha_asus":
		y, ok := asusYearMap[strings.ToUpper(token)]
		return y, 0, ok
	case "alpha_samsung":
		y, ok := samsungYearMap[strings.ToUpper(token)]
		return y, 0, ok
	case "apple_halfyear":
		hy, ok := appleHalfYearMap[strings.ToUpper(token)]
		return hy.year, hy.half, ok
	default:
		y, err := strconv.Atoi(token)
		if err == nil && y < 100 {
			return 2000 + y, 0, true
		}
		return y, 0, err == nil
	}
}

func parseMonth(token, format string, halfYear int) (int, bool) {
	switch format {
	case "hex_1_c":
		t := strings.ToUpper(token)
		switch t {
		case "A":
			return 10, true
		case "B":
			return 11, true
		case "C":
			return 12, true
		default:
			m, err := strconv.Atoi(t)
			return m, err == nil && m >= 1 && m <= 9
		}
	case "week_ww":
		w, err := strconv.Atoi(token)
		if err != nil || w < 1 || w > 53 {
			return 0, false
		}
		m := int(float64(w-1)/4.4) + 1
		if m > 12 {
			m = 12
		}
		return m, true
	case "apple_week":
		idx := strings.Index(appleWeekAlphabet, strings.ToUpper(token))
		if idx < 0 {
			return 0, false
		}
		// idx 0..26 maps across 6 months within the half-year
		offset := (idx * 6) / 27
		if offset > 5 {
			offset = 5
		}
		if halfYear == 2 {
			return 7 + offset, true
		}
		return 1 + offset, true
	default:
		m, err := strconv.Atoi(token)
		return m, err == nil && m >= 1 && m <= 12
	}
}
