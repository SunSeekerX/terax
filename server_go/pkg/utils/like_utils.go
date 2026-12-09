package utils

import "strings"

// LIKE 模糊查询转义:用户输入的 %/_ 转成字面量,禁止通配符注入;与 NestJS like_utils.ts 对齐.

// MySQL:! 作 ESCAPE,先转 ! 再转 %/_,调用方必须配 ESCAPE '!'.
func SanitizeLikeMysql(input string) string {
	input = strings.ReplaceAll(input, "!", "!!")
	input = strings.ReplaceAll(input, "%", "!%")
	input = strings.ReplaceAll(input, "_", "!_")
	return input
}

// ClickHouse: 无 ESCAPE 子句,默认反斜杠为转义字符.转义顺序:先转 \ 自身,再转 % 和 _.
func SanitizeClickHouseLike(input string) string {
	input = strings.ReplaceAll(input, `\`, `\\`)
	input = strings.ReplaceAll(input, "%", `\%`)
	input = strings.ReplaceAll(input, "_", `\_`)
	return input
}

// MySQL FULLTEXT BOOLEAN MODE: 运算符(+-><()~*"@)会改变匹配语义/报语法错, 统一剔除后整体加引号短语化(ngram 分词下近似子串匹配).
// 与 NestJS relayutils.ts sanitizeFulltextKeyword 两端口径一致.
func SanitizeFulltextKeyword(keyword string) string {
	cleaned := strings.Map(func(r rune) rune {
		switch r {
		case '"', '+', '-', '>', '<', '(', ')', '~', '*', '@':
			return ' '
		}
		return r
	}, keyword)
	return `"` + strings.TrimSpace(cleaned) + `"`
}
