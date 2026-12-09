package main

import (
	"os"
	"regexp"
	"strconv"
	"strings"
)

// sqlBaselineScalar 记录 migrations/mysql/003_terax_seed_init.sql 中人工策划的国行定价与标定天梯分基线，
// 防止自动美元汇率换算或公式评分覆盖已有权威基线。
type sqlBaselineScalar struct {
	Category     string
	MsrpCNY      float64
	RefStreetCNY float64
	TierScore    float64
	TDPWatts     float64
}

var reSQLProductRow = regexp.MustCompile(
	`VALUES\s*\('([^']+)',\s*(?:NULL|\(SELECT[^)]+\)),\s*'([^']+)',\s*'([^']+)',\s*'([^']+)',\s*'([^']+)',\s*(\d+),\s*([\d.]+),\s*([\d.]+),\s*([\d.]+),\s*([\d.]+),`,
)

func loadSQLBaselineScalars(path string) (map[string]sqlBaselineScalar, error) {
	out := make(map[string]sqlBaselineScalar)
	if strings.TrimSpace(path) == "" {
		return out, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return out, nil
		}
		return nil, err
	}
	for _, line := range strings.Split(string(raw), "\n") {
		if !strings.Contains(line, "INSERT INTO `terax_product`") {
			continue
		}
		m := reSQLProductRow.FindStringSubmatch(line)
		if len(m) != 11 {
			continue
		}
		msrp, _ := strconv.ParseFloat(m[7], 64)
		street, _ := strconv.ParseFloat(m[8], 64)
		tier, _ := strconv.ParseFloat(m[9], 64)
		tdp, _ := strconv.ParseFloat(m[10], 64)
		out[m[1]] = sqlBaselineScalar{
			Category:     m[2],
			MsrpCNY:      msrp,
			RefStreetCNY: street,
			TierScore:    tier,
			TDPWatts:     tdp,
		}
	}
	return out, nil
}
