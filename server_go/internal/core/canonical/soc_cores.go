package canonical

import (
	"regexp"
	"strconv"
	"strings"
)

var (
	reBraceStrip    = regexp.MustCompile(`\{[^}]*\}`)
	reExplicitCores = regexp.MustCompile(`(?i)(?:\d+\s*\+\s*)+\d+\s*\((\d{1,2})\)\s*cores?\b`)
	reCTCore        = regexp.MustCompile(`(?i)\b(\d{1,2})C\s*/\s*\d{1,2}T\b`)
	reGroupedPlus   = regexp.MustCompile(`\(\s*(\d{1,2}\s*\+\s*\d{1,2})\s*\)\s*\+\s*(\d{1,2})\s*[×xX*]`)
	rePlusCluster   = regexp.MustCompile(`(?i)(?:^|[\s:(])(\d{1,2}(?:\s*\+\s*\d{1,2})+)\s*(?:cores?\b|[×xX*])`)
	reParenStrip    = regexp.MustCompile(`\([^)]*\)`)
	reMulCore       = regexp.MustCompile(`(?:^|[\s+,/:(])(\d{1,2})\s*[×xX*]\s*(?:[A-Za-z]|\d+(?:\.\d+)?\s*[GM]Hz)`)
	reCortexX       = regexp.MustCompile(`(?i)\bCortex-X\d+\b`)
	reHasMul        = regexp.MustCompile(`\d+\s*[×xX*]`)
	reNamedCluster    = regexp.MustCompile(`(?i)\b(\d{1,2})\s+(?:Gold|Silver|Prime|Big|Little|Performance|Efficiency|Large|Small)\b`)
	reBoostCoreClause = regexp.MustCompile(`(?i)(?:(?:single|dual|tri|triple|quad|\d{1,2})\s*-?\s*(?:cores?\s*)?(?:and|&|/|or)\s*)*(?:single|dual|tri|triple|quad|\d{1,2})\s*-?\s*cores?\s+(?:boost|turbo|load|peak|clock)`)
	reWordCore        = regexp.MustCompile(`(?i)(?:^|[\s+,(/-]|Hz)(single|dual|tri|triple|quad|penta|hexa|hepta|octa|nona|deca|dodeca|hexadeca)\s*-?\s*cores?`)
	reNumCore       = regexp.MustCompile(`(?i)(?:^|[\s+,(/-]|Hz)(\d{1,2})\s*-?\s*cores?\b`)
	reOldSingleCore = regexp.MustCompile(`(?i)\b(?:ARM7|ARM9|ARM11)[A-Z0-9-]*|\b(?:Cortex-A8|Cortex-A5|XScale|Scorpion|StrongARM)\b`)
)

var wordCoreMap = map[string]int{
	"single": 1, "dual": 2, "tri": 3, "triple": 3, "quad": 4,
	"penta": 5, "hexa": 6, "hepta": 7, "octa": 8, "nona": 9,
	"deca": 10, "dodeca": 12, "hexadeca": 16,
}

func sumPlusInts(expr string) int {
	total := 0
	for _, part := range strings.Split(expr, "+") {
		digits := strings.Map(func(r rune) rune {
			if r >= '0' && r <= '9' {
				return r
			}
			return -1
		}, part)
		if n, err := strconv.Atoi(digits); err == nil && n > 0 && n <= 64 {
			total += n
		}
	}
	return total
}

func parseMulCoreSum(source string) int {
	matches := reMulCore.FindAllStringSubmatch(source, -1)
	sum := 0
	for _, m := range matches {
		if n, err := strconv.Atoi(m[1]); err == nil && n > 0 && n <= 64 {
			sum += n
		}
	}
	if sum > 0 {
		segs := strings.Split(source, "+")
		if len(segs) > len(matches) {
			for _, seg := range segs {
				if !reHasMul.MatchString(seg) && reCortexX.MatchString(seg) {
					sum++
				}
			}
		}
		if sum <= 64 {
			return sum
		}
	}
	return 0
}

// DeriveSocCoreCount 从 SoC 的 cpu_cluster 文本精确解析物理核心数（先剥离花括号子说明避免如 Snapdragon 8 Gen 2 重复累加）。
func DeriveSocCoreCount(cluster string) int {
	text := strings.TrimSpace(reBraceStrip.ReplaceAllString(cluster, " "))
	if text == "" {
		return 0
	}
	if strings.Contains(strings.ToUpper(text), "DMIPS") && !strings.Contains(strings.ToLower(text), "core") && !strings.Contains(text, "×") {
		return 0
	}
	if m := reExplicitCores.FindStringSubmatch(text); len(m) == 2 {
		if n, _ := strconv.Atoi(m[1]); n > 0 && n <= 64 {
			return n
		}
	}
	if m := reCTCore.FindStringSubmatch(text); len(m) == 2 {
		if n, _ := strconv.Atoi(m[1]); n > 0 && n <= 64 {
			return n
		}
	}
	if m := reGroupedPlus.FindStringSubmatch(text); len(m) == 3 {
		tail, _ := strconv.Atoi(m[2])
		if n := sumPlusInts(m[1]) + tail; n > 0 && n <= 64 {
			return n
		}
	}
	if m := rePlusCluster.FindStringSubmatch(text); len(m) == 2 {
		if n := sumPlusInts(m[1]); n > 0 && n <= 64 {
			return n
		}
	}
	stripped := reParenStrip.ReplaceAllString(text, " ")
	if n := parseMulCoreSum(stripped); n > 0 {
		return n
	}
	if n := parseMulCoreSum(text); n > 0 {
		return n
	}
	namedSum := 0
	for _, m := range reNamedCluster.FindAllStringSubmatch(stripped, -1) {
		if n, _ := strconv.Atoi(m[1]); n > 0 && n <= 32 {
			namedSum += n
		}
	}
	if namedSum > 0 {
		return namedSum
	}
	noBoostStripped := reBoostCoreClause.ReplaceAllString(stripped, " ")
	noBoostText := reBoostCoreClause.ReplaceAllString(text, " ")
	matchWords := func(src string) int {
		tot := 0
		for _, m := range reWordCore.FindAllStringSubmatch(src, -1) {
			tot += wordCoreMap[strings.ToLower(m[1])]
		}
		if tot > 0 && tot <= 64 {
			return tot
		}
		return 0
	}
	matchNums := func(src string) int {
		tot := 0
		for _, m := range reNumCore.FindAllStringSubmatch(src, -1) {
			if n, _ := strconv.Atoi(m[1]); n > 0 && n <= 64 {
				tot += n
			}
		}
		if tot > 0 && tot <= 64 {
			return tot
		}
		return 0
	}
	// 优先在剥离括号与睿频子句的主干中同时尝试英文倍词与数字核数（避免把括号内的 single/dual-core boost 误判为总核数）
	if n := matchWords(noBoostStripped); n > 0 {
		return n
	}
	if n := matchNums(noBoostStripped); n > 0 {
		return n
	}
	if n := matchWords(noBoostText); n > 0 {
		return n
	}
	if n := matchNums(noBoostText); n > 0 {
		return n
	}
	if !strings.Contains(text, "+") && reOldSingleCore.MatchString(text) {
		return 1
	}
	return 0
}
