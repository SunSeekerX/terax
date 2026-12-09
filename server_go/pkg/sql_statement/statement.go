// SQL 迁移语句纯函数工具: 拆分/分类/静态检查/CH mutation 解析/@include-create 展开
// 参考实现是 NestJS server/src/common/sql_statement_utils.ts, 修改语义必须两端同步
// 与 internal/base/service 的 splitChSqlStatements(CH 专用/未导出)共存: 本包是迁移中心专用超集(双引号/# 注释/反斜杠转义)
package sql_statement

import (
	"fmt"
	"regexp"
	"strings"
)

// 分类值与 NestJS 序列化一致: safe|dml|dangerous|script|select|mutation|other
const (
	CategorySafe      = "safe"
	CategoryDml       = "dml"
	CategoryDangerous = "dangerous"
	CategoryScript    = "script"
	CategorySelect    = "select"
	CategoryMutation  = "mutation"
	CategoryOther     = "other"
)

// StatementIndex 为 -1 表示针对整个脚本而非某条语句
type SqlCheckItem struct {
	Level          string `json:"level"`
	StatementIndex int    `json:"statementIndex"`
	Message        string `json:"message"`
}

type ChMutationTarget struct {
	// 空串 = 语句未带库前缀(调用方回退默认库)
	Database string
	Table    string
}

// CH 两库成对规则的默认库对(CLAUDE.md: 每条变更必须同时操作 relay. 和 relay_dev.)
var DefaultChDatabasePair = []string{"terax_ch", "terax_ch_dev"}

// 状态机分割 SQL: 跟踪单引号/双引号/反引号状态, 只在引号外的 ; 处分割, 跳过 --,#,/* */ 注释
// 引号内支持反斜杠转义与双写转义(" / "")
func SplitSQLStatements(sqlText string) []string {
	statements := make([]string, 0)
	var current strings.Builder
	inSingle, inDouble, inBacktick := false, false, false
	i := 0

	appendCurrent := func() {
		if trimmed := strings.TrimSpace(current.String()); trimmed != "" {
			statements = append(statements, trimmed)
		}
		current.Reset()
	}

	for i < len(sqlText) {
		ch := sqlText[i]

		if inSingle || inDouble {
			quote := byte('\'')
			if inDouble {
				quote = '"'
			}
			current.WriteByte(ch)
			if ch == '\\' && i+1 < len(sqlText) {
				current.WriteByte(sqlText[i+1])
				i += 2
				continue
			}
			if ch == quote && i+1 < len(sqlText) && sqlText[i+1] == quote {
				current.WriteByte(quote)
				i += 2
				continue
			}
			if ch == quote {
				inSingle, inDouble = false, false
			}
			i++
			continue
		}

		if inBacktick {
			current.WriteByte(ch)
			if ch == '`' {
				inBacktick = false
			}
			i++
			continue
		}

		// 行注释: -- 与 #(MySQL 语法, CH 合法 SQL 中不会裸出现 #)
		if (ch == '-' && i+1 < len(sqlText) && sqlText[i+1] == '-') || ch == '#' {
			newline := strings.IndexByte(sqlText[i:], '\n')
			if newline == -1 {
				i = len(sqlText)
			} else {
				i += newline + 1
			}
			continue
		}

		// 块注释
		if ch == '/' && i+1 < len(sqlText) && sqlText[i+1] == '*' {
			end := strings.Index(sqlText[i+2:], "*/")
			if end == -1 {
				i = len(sqlText)
			} else {
				i += 2 + end + 2
			}
			continue
		}

		switch ch {
		case '\'':
			inSingle = true
			current.WriteByte(ch)
			i++
		case '"':
			inDouble = true
			current.WriteByte(ch)
			i++
		case '`':
			inBacktick = true
			current.WriteByte(ch)
			i++
		case ';':
			appendCurrent()
			i++
		default:
			current.WriteByte(ch)
			i++
		}
	}
	appendCurrent()

	return statements
}

var (
	mysqlScriptHeadPattern  = regexp.MustCompile(`(?i)^(SET|PREPARE|EXECUTE|DEALLOCATE|DO|USE)\b`)
	selectHeadPattern       = regexp.MustCompile(`(?i)^(SELECT|WITH|SHOW|EXPLAIN|DESC|DESCRIBE)\b`)
	chSelectHeadPattern     = regexp.MustCompile(`(?i)^(SELECT|WITH|SHOW|EXPLAIN)\b`)
	dangerousHeadPattern    = regexp.MustCompile(`(?i)^(DROP|TRUNCATE|RENAME)\b`)
	alterHeadPattern        = regexp.MustCompile(`(?i)^ALTER\b`)
	createHeadPattern       = regexp.MustCompile(`(?i)^CREATE\b`)
	mysqlDmlHeadPattern     = regexp.MustCompile(`(?i)^(INSERT|UPDATE|DELETE|REPLACE)\b`)
	chInsertHeadPattern     = regexp.MustCompile(`(?i)^INSERT\b`)
	mysqlAlterDangerPattern = regexp.MustCompile(`(?i)\b(DROP|MODIFY|CHANGE)\b`)
	chAlterDangerPattern    = regexp.MustCompile(`(?i)\bDROP\s+(COLUMN|INDEX|PROJECTION|PARTITION)\b`)
	updateDeleteHeadPattern = regexp.MustCompile(`(?i)^(UPDATE|DELETE)\b`)
	wherePattern            = regexp.MustCompile(`(?i)\bWHERE\b`)
	delimiterPattern        = regexp.MustCompile(`(?im)^\s*DELIMITER\b`)
)

// MySQL 语句分类: script 中性(会话变量/动态执行骨架) / safe 结构增量 / dangerous 结构破坏(复合 ALTER 从严) / dml / select
func ClassifyMysqlStatement(statement string) string {
	head := strings.TrimLeft(statement, " \t\r\n")
	switch {
	case mysqlScriptHeadPattern.MatchString(head):
		return CategoryScript
	case selectHeadPattern.MatchString(head):
		return CategorySelect
	case dangerousHeadPattern.MatchString(head):
		return CategoryDangerous
	case alterHeadPattern.MatchString(head):
		if mysqlAlterDangerPattern.MatchString(head) {
			return CategoryDangerous
		}
		return CategorySafe
	case createHeadPattern.MatchString(head):
		return CategorySafe
	case mysqlDmlHeadPattern.MatchString(head):
		return CategoryDml
	}
	return CategoryOther
}

var (
	alterTableTargetPattern = regexp.MustCompile("(?i)^\\s*ALTER\\s+TABLE\\s+(?:`?(\\w+)`?\\.)?`?(\\w+)`?")
	chMutationPatterns      = []*regexp.Regexp{
		regexp.MustCompile(`(?i)\bDELETE\s+WHERE\b`),
		regexp.MustCompile(`(?i)\bDELETE\s+IN\s+PARTITION\b`),
		regexp.MustCompile(`(?is)\bUPDATE\b.+\bWHERE\b`),
		regexp.MustCompile(`(?i)\bMATERIALIZE\s+(INDEX|COLUMN|PROJECTION|TTL)\b`),
		regexp.MustCompile(`(?i)\bCLEAR\s+(COLUMN|INDEX)\b`),
		regexp.MustCompile(`(?i)\bAPPLY\s+DELETED\s+MASK\b`),
	}
)

// CH mutation 解析: ALTER TABLE 的 DELETE/UPDATE/MATERIALIZE/CLEAR 系子命令是异步 mutation, 返回目标库表供 system.mutations 轮询
// 宁可误判(字符串里出现关键字)也不漏判: 误判只是多等一轮立即返回的空查询, 漏判会破坏迁移顺序约束
func ParseChMutationTarget(statement string) *ChMutationTarget {
	match := alterTableTargetPattern.FindStringSubmatch(statement)
	if match == nil {
		return nil
	}
	isMutation := false
	for _, pattern := range chMutationPatterns {
		if pattern.MatchString(statement) {
			isMutation = true
			break
		}
	}
	if !isMutation {
		return nil
	}
	return &ChMutationTarget{Database: match[1], Table: match[2]}
}

// CH 语句分类
func ClassifyChStatement(statement string) string {
	if ParseChMutationTarget(statement) != nil {
		return CategoryMutation
	}
	head := strings.TrimLeft(statement, " \t\r\n")
	switch {
	case chSelectHeadPattern.MatchString(head):
		return CategorySelect
	case dangerousHeadPattern.MatchString(head):
		return CategoryDangerous
	case alterHeadPattern.MatchString(head):
		if chAlterDangerPattern.MatchString(head) {
			return CategoryDangerous
		}
		return CategorySafe
	case createHeadPattern.MatchString(head):
		return CategorySafe
	case chInsertHeadPattern.MatchString(head):
		return CategoryDml
	}
	return CategoryOther
}

var chTargetDatabasePattern = regexp.MustCompile("(?i)\\b(?:TABLE|INTO|VIEW|FROM)\\s+(?:IF\\s+(?:NOT\\s+)?EXISTS\\s+)?`?(\\w+)`?\\.`?\\w+`?")
var chExchangeDatabasePattern = regexp.MustCompile("(?i)\\bEXCHANGE\\s+TABLES\\s+`?(\\w+)`?\\.")
var chCreateDatabasePattern = regexp.MustCompile("(?i)^\\s*CREATE\\s+DATABASE\\s+(?:IF\\s+NOT\\s+EXISTS\\s+)?`?(\\w+)`?")

// 提取 CH 语句的目标库名(ALTER/CREATE/DROP/TRUNCATE/INSERT/SELECT FROM/EXCHANGE/CREATE DATABASE 等)
// DEC_20260818_230156 EXCHANGE TABLES db.a AND db.b 不含 TABLE/INTO/FROM,旧正则抽不出库名
// DEC_20260829_000000 CREATE DATABASE 也必须可过滤,否则 prod 会建 relay_dev,dev 会建 relay
func ExtractChTargetDatabase(statement string) string {
	if m := chCreateDatabasePattern.FindStringSubmatch(statement); m != nil {
		return m[1]
	}
	if m := chExchangeDatabasePattern.FindStringSubmatch(statement); m != nil {
		return m[1]
	}
	match := chTargetDatabasePattern.FindStringSubmatch(statement)
	if match == nil {
		return ""
	}
	return match[1]
}

var includeDirectivePattern = regexp.MustCompile(`^\s*--\s*@include-create\s+(\S+)\s*$`)

// 展开 -- @include-create <库>.<对象名> 指令: 从 clickhouse_ddl.sql 内联对应 CREATE TABLE/CREATE MATERIALIZED VIEW 完整定义
// 目的: 定义只保留 clickhouse_ddl.sql 单一源, 迁移脚本又能单命令跑完(MV 重建不再要求人工拷贝)
func ResolveChIncludeDirectives(pendingSQL string, ddlFileSQL string) (string, []string) {
	if !strings.Contains(pendingSQL, "@include-create") {
		return pendingSQL, nil
	}

	ddlStatements := SplitSQLStatements(ddlFileSQL)
	errorMessages := make([]string, 0)
	lines := strings.Split(pendingSQL, "\n")

	for lineIndex, line := range lines {
		match := includeDirectivePattern.FindStringSubmatch(line)
		if match == nil {
			continue
		}
		objectName := match[1]
		dotIndex := strings.Index(objectName, ".")
		if dotIndex == -1 {
			errorMessages = append(errorMessages, fmt.Sprintf("@include-create %s: 必须写成 库.对象名", objectName))
			continue
		}
		database := objectName[:dotIndex]
		name := objectName[dotIndex+1:]
		createPattern := regexp.MustCompile("(?i)^\\s*CREATE\\s+(TABLE|MATERIALIZED\\s+VIEW)\\s+(IF\\s+NOT\\s+EXISTS\\s+)?`?" +
			regexp.QuoteMeta(database) + "`?\\.`?" + regexp.QuoteMeta(name) + "`?\\b")
		found := ""
		for _, ddlStatement := range ddlStatements {
			if createPattern.MatchString(ddlStatement) {
				found = ddlStatement
				break
			}
		}
		if found == "" {
			errorMessages = append(errorMessages, fmt.Sprintf("@include-create %s: clickhouse_ddl.sql 中未找到该对象的 CREATE 定义", objectName))
			continue
		}
		lines[lineIndex] = found + ";"
	}

	return strings.Join(lines, "\n"), errorMessages
}

// MySQL 迁移静态检查: error 阻断执行
// 裸 SELECT 是硬规则(返回结果集会阻断 mysql 批量执行链, 见 server_go/migrations/README.md 头注释)
func StaticCheckMysql(rawSQL string, statements []string) []SqlCheckItem {
	items := make([]SqlCheckItem, 0)

	if delimiterPattern.MatchString(rawSQL) {
		items = append(items, SqlCheckItem{Level: "error", StatementIndex: -1, Message: "DELIMITER 是客户端指令, 服务端不识别, 禁止用于迁移脚本"})
	}

	for index, statement := range statements {
		if ClassifyMysqlStatement(statement) == CategorySelect {
			items = append(items, SqlCheckItem{Level: "error", StatementIndex: index,
				Message: fmt.Sprintf("第 %d 条是裸 SELECT: 迁移脚本禁裸 SELECT(阻断批量执行链), 诊断查询移到注释区", index+1)})
		}
		head := strings.TrimLeft(statement, " \t\r\n")
		if updateDeleteHeadPattern.MatchString(head) && !wherePattern.MatchString(statement) {
			items = append(items, SqlCheckItem{Level: "warning", StatementIndex: index,
				Message: fmt.Sprintf("第 %d 条无 WHERE 将影响全表, 请确认是否有意", index+1)})
		}
	}

	return items
}

var (
	chAddGuardScanPattern       = regexp.MustCompile(`(?i)\bADD\s+(COLUMN|INDEX|PROJECTION)\s+`)
	chDropGuardScanPattern      = regexp.MustCompile(`(?i)\bDROP\s+(COLUMN|INDEX|PROJECTION)\s+`)
	ifNotExistsHeadPattern      = regexp.MustCompile(`(?i)^IF\s+NOT\s+EXISTS\b`)
	ifExistsHeadPattern         = regexp.MustCompile(`(?i)^IF\s+EXISTS\b`)
	dropTableHeadPattern        = regexp.MustCompile(`(?i)^\s*DROP\s+TABLE\s+`)
	modifyOrderByPattern        = regexp.MustCompile(`(?i)\bMODIFY\s+ORDER\s+BY\b`)
	removeTTLPattern            = regexp.MustCompile(`(?i)\bREMOVE\s+TTL\b`)
	modifyTTLPattern            = regexp.MustCompile(`(?i)\bMODIFY\s+TTL\b`)
	chAddColumnNamePattern      = regexp.MustCompile("(?i)\\bADD\\s+COLUMN\\s+(?:IF\\s+NOT\\s+EXISTS\\s+)?`?(\\w+)`?")
	chModifyColumnNamePattern   = regexp.MustCompile("(?i)\\bMODIFY\\s+COLUMN\\s+(?:IF\\s+EXISTS\\s+)?`?(\\w+)`?")
	chDropColumnNamePattern     = regexp.MustCompile("(?i)\\bDROP\\s+COLUMN\\s+(?:IF\\s+EXISTS\\s+)?`?(\\w+)`?")
	chModifyOrderByTailPattern  = regexp.MustCompile(`(?is)\bMODIFY\s+ORDER\s+BY\b(.+)`)
	chRemoveDefaultPattern      = regexp.MustCompile(`(?i)\bREMOVE\s+DEFAULT\b`)
	chDefaultKeywordPattern     = regexp.MustCompile(`(?i)\bDEFAULT\b`)
	chSingleQuotedStringPattern = regexp.MustCompile(`'(?:[^']|'')*'`)
	chAlterTableNamePattern     = regexp.MustCompile("(?i)\\bALTER\\s+TABLE\\s+((?:`?\\w+`?\\.)?`?\\w+`?)")
	whitespacePattern           = regexp.MustCompile(`\s+`)
)

// SplitTopLevelComma 按顶层逗号拆 SQL 片段(括号深度感知+单引号字符串跳过), 供 ALTER 子命令与建表列定义拆分共用
func SplitTopLevelComma(sql string) []string {
	parts := make([]string, 0)
	var current strings.Builder
	depth := 0
	inSingleQuote := false
	for i := 0; i < len(sql); i++ {
		ch := sql[i]
		if inSingleQuote {
			current.WriteByte(ch)
			if ch == '\'' && i+1 < len(sql) && sql[i+1] == '\'' {
				current.WriteByte('\'')
				i++
			} else if ch == '\'' {
				inSingleQuote = false
			}
			continue
		}
		switch ch {
		case '\'':
			inSingleQuote = true
			current.WriteByte(ch)
		case '(':
			depth++
			current.WriteByte(ch)
		case ')':
			depth--
			current.WriteByte(ch)
		case ',':
			if depth == 0 {
				parts = append(parts, current.String())
				current.Reset()
				continue
			}
			current.WriteByte(ch)
		default:
			current.WriteByte(ch)
		}
	}
	parts = append(parts, current.String())
	return parts
}

// RE2 不支持负向前瞻, 用"扫描全部子命令 + 检查后随守卫"等价实现
func hasUnguardedSubcommand(statement string, scanPattern *regexp.Regexp, guardPattern *regexp.Regexp) bool {
	for _, loc := range scanPattern.FindAllStringIndex(statement, -1) {
		if !guardPattern.MatchString(statement[loc[1]:]) {
			return true
		}
	}
	return false
}

type ChCheckOptions struct {
	AllowUnpaired bool
	DatabasePair  []string
}

// CH 迁移静态检查: error 阻断执行
// 硬规则(CLAUDE.md CH 迁移强制规则): 所有 ALTER 带 IF NOT EXISTS / IF EXISTS; 每条变更 relay./relay_dev. 两库成对; 进排序键的新列与 MODIFY ORDER BY 同条 ALTER 且不带 DEFAULT
// AllowUnpaired 显式放行成对性(基线单库 rewrite 或修复单库漂移场景), 跳过两库成对检查
func StaticCheckClickhouse(statements []string, options *ChCheckOptions) []SqlCheckItem {
	allowUnpaired := options != nil && options.AllowUnpaired
	databasePair := DefaultChDatabasePair
	if options != nil && len(options.DatabasePair) == 2 {
		databasePair = options.DatabasePair
	}
	items := make([]SqlCheckItem, 0)

	// 新增列状态机: 按语句顺序跟踪本文件内新增列的新增语句位置(addedIndex)与 DEFAULT 存续(hasDefault/index=当前 DEFAULT 来源语句), 供 MODIFY ORDER BY 时点判定(状态转移见循环内注释); slice 保迭代顺序确定
	type chAddedColumnState struct {
		columnName string
		hasDefault bool
		index      int
		addedIndex int
	}
	addedColumnState := make(map[string][]*chAddedColumnState)
	// 本文件内已被 MODIFY TTL 占位保护的表(供 REMOVE TTL 幂等判定, 见循环内注释)
	ttlGuardedTables := make(map[string]bool)
	findAddedColumn := func(tableKey string, columnName string) *chAddedColumnState {
		for _, tracked := range addedColumnState[tableKey] {
			if strings.EqualFold(tracked.columnName, columnName) {
				return tracked
			}
		}
		return nil
	}
	recordAddedColumn := func(tableKey string, columnName string, hasDefault bool, index int) {
		if tracked := findAddedColumn(tableKey, columnName); tracked != nil {
			tracked.hasDefault = hasDefault
			tracked.index = index
			tracked.addedIndex = index
			return
		}
		addedColumnState[tableKey] = append(addedColumnState[tableKey], &chAddedColumnState{columnName: columnName, hasDefault: hasDefault, index: index, addedIndex: index})
	}
	removeAddedColumn := func(tableKey string, columnName string) {
		entries := addedColumnState[tableKey]
		for i, tracked := range entries {
			if strings.EqualFold(tracked.columnName, columnName) {
				addedColumnState[tableKey] = append(entries[:i], entries[i+1:]...)
				return
			}
		}
	}

	for index, statement := range statements {
		if alterHeadPattern.MatchString(strings.TrimLeft(statement, " \t\r\n")) {
			if hasUnguardedSubcommand(statement, chAddGuardScanPattern, ifNotExistsHeadPattern) {
				items = append(items, SqlCheckItem{Level: "error", StatementIndex: index,
					Message: fmt.Sprintf("第 %d 条 ADD COLUMN/INDEX/PROJECTION 缺 IF NOT EXISTS(老环境重跑安全, 强制规则)", index+1)})
			}
			if hasUnguardedSubcommand(statement, chDropGuardScanPattern, ifExistsHeadPattern) {
				items = append(items, SqlCheckItem{Level: "error", StatementIndex: index,
					Message: fmt.Sprintf("第 %d 条 DROP COLUMN/INDEX/PROJECTION 缺 IF EXISTS(老环境重跑安全, 强制规则)", index+1)})
			}
			if modifyOrderByPattern.MatchString(statement) {
				items = append(items, SqlCheckItem{Level: "warning", StatementIndex: index,
					Message: fmt.Sprintf("第 %d 条含 MODIFY ORDER BY 非幂等: 排序键已含目标列时重跑会报错, 重跑前先 SHOW CREATE TABLE 确认", index+1)})
			}
			// DEC_20260731_120242 裸 REMOVE TTL 非幂等: 表上已无 TTL 时报 BAD_ARGUMENTS 36
			// "Table doesn't have any table TTL expression, cannot remove"(26.6.1 实测), 且 CH 无 REMOVE TTL IF EXISTS 变体.
			// 迁移中心是 fail-stop(一条报错后续全部 skipped), 裸写一条就让"本文件全部幂等可重跑"这条硬约束失效 --
			// 重跑必卡在此,后面的 CH 语句一条不跑.故本条是 error 不是 warning: 有确定的正确写法, 不需要人工权衡.
			// 正确写法 = 同表先来一条 MODIFY TTL 占位(永不触发的超长表达式 + materialize_ttl_after_modify=0), 保证 REMOVE 一定有得删,
			// 两条组合后无论表上原本有没有 TTL 终态都是无 TTL,可任意重跑(判例见 server_go/migrations/README.md).
			// 占位是[一次性消耗品]不是永久开关: MODIFY TTL 置位,REMOVE TTL 消费掉它.
			// 写成布尔常驻会漏掉"MODIFY 一次,REMOVE 两次"--第二条 REMOVE 在首轮执行时就撞 fail-stop(前一条已把 TTL 删了),
			// 而守卫却因为该表曾出现过 MODIFY TTL 放行.每个 REMOVE 都必须有自己的那一条占位配对.与 NestJS staticCheckClickhouse 逐字对齐
			ttlTableKey := ""
			if ttlTableMatch := chAlterTableNamePattern.FindStringSubmatch(statement); ttlTableMatch != nil {
				ttlTableKey = strings.ToLower(strings.ReplaceAll(ttlTableMatch[1], "`", ""))
			}
			if ttlTableKey != "" && modifyTTLPattern.MatchString(statement) {
				ttlGuardedTables[ttlTableKey] = true
			}
			if removeTTLPattern.MatchString(statement) {
				if ttlTableKey != "" && ttlGuardedTables[ttlTableKey] {
					delete(ttlGuardedTables, ttlTableKey)
				} else {
					items = append(items, SqlCheckItem{Level: "error", StatementIndex: index,
						Message: fmt.Sprintf("第 %d 条 REMOVE TTL 非幂等且无配对的 MODIFY TTL 占位: 表上已无 TTL 时报 BAD_ARGUMENTS 36, 迁移中心 fail-stop 会让后续语句全部跳过.紧邻前面加一条 MODIFY TTL <超长表达式> SETTINGS materialize_ttl_after_modify = 0(每个 REMOVE 各配一条, 占位一次只够删一次)", index+1)})
				}
			}
			// CH 硬限制两条, 均拒 BAD_ARGUMENTS 36(判例: 同条 ALTER 分支 2026-07-26 org_id 拆分写法首跑即炸, DEFAULT 分支 2026-07-06 endpoint_type 本地彩排炸出):
			//  进排序键的新列必须与 MODIFY ORDER BY 同一条 ALTER--CH 只认"本条 ALTER 刚 ADD 的列", 拆成两条后列已是存量列被拒(Existing column ... sorting key),
			//    且 ADD 的 IF NOT EXISTS 命中已存在列时是 no-op 救不回, 只能 DROP 后同条 ALTER 重加(DROP 破坏性, 须先实测列无真实数据且人工监督, 禁止预埋迁移脚本);
			//  带 DEFAULT 表达式的新增列进排序键被拒, String 类型默认即空串,去掉 DEFAULT 语义不变.
			// 按子命令顺序推进状态: ADD COLUMN 记录新增语句位置与 DEFAULT 有无; MODIFY COLUMN 带 DEFAULT 置位,REMOVE DEFAULT 清位; DROP COLUMN 清跟踪(重新 ADD 按新语句位置起算, 不误伤);
			// 合并/拆分多条 ALTER,(a,b)/tuple(a,b)/裸单列/函数表达式各种 ORDER BY 写法均拦截; 关键字检测先掐掉字符串字面量;
			// 只跟踪本文件新增列, 历史旧列进排序键属运行库 schema,静态不可知(凭 MODIFY ORDER BY 的非幂等 warning 人工确认)
			if tableMatch := chAlterTableNamePattern.FindStringSubmatch(statement); tableMatch != nil {
				tableKey := strings.ToLower(strings.ReplaceAll(tableMatch[1], "`", ""))
				for _, subcommand := range SplitTopLevelComma(statement) {
					cleaned := chSingleQuotedStringPattern.ReplaceAllString(subcommand, "''")
					if addMatch := chAddColumnNamePattern.FindStringSubmatch(cleaned); addMatch != nil {
						recordAddedColumn(tableKey, addMatch[1], chDefaultKeywordPattern.MatchString(cleaned), index)
						continue
					}
					if modifyMatch := chModifyColumnNamePattern.FindStringSubmatch(cleaned); modifyMatch != nil {
						if tracked := findAddedColumn(tableKey, modifyMatch[1]); tracked != nil {
							if chRemoveDefaultPattern.MatchString(cleaned) {
								tracked.hasDefault = false
							} else if chDefaultKeywordPattern.MatchString(cleaned) {
								tracked.hasDefault = true
								tracked.index = index
							}
						}
						continue
					}
					if dropMatch := chDropColumnNamePattern.FindStringSubmatch(cleaned); dropMatch != nil {
						removeAddedColumn(tableKey, dropMatch[1])
						continue
					}
					orderByMatch := chModifyOrderByTailPattern.FindStringSubmatch(cleaned)
					if orderByMatch == nil {
						continue
					}
					for _, tracked := range addedColumnState[tableKey] {
						namePattern := regexp.MustCompile(`(?i)\b` + regexp.QuoteMeta(tracked.columnName) + `\b`)
						if !namePattern.MatchString(orderByMatch[1]) {
							continue
						}
						if tracked.addedIndex != index {
							items = append(items, SqlCheckItem{Level: "error", StatementIndex: index,
								Message: fmt.Sprintf("第 %d 条 MODIFY ORDER BY 引用第 %d 条新增的列 %s: ClickHouse 只认同一条 ALTER 里刚 ADD 的列(BAD_ARGUMENTS 36 Existing column), 将 ADD COLUMN 并入本条 ALTER", index+1, tracked.addedIndex+1, tracked.columnName)})
						}
						if !tracked.hasDefault {
							continue
						}
						if tracked.index == index {
							items = append(items, SqlCheckItem{Level: "error", StatementIndex: index,
								Message: fmt.Sprintf("第 %d 条新增列 %s 带 DEFAULT 且进入 MODIFY ORDER BY: ClickHouse 禁止(BAD_ARGUMENTS 36), 去掉 DEFAULT(String 类型默认即空串)", index+1, tracked.columnName)})
						} else {
							items = append(items, SqlCheckItem{Level: "error", StatementIndex: index,
								Message: fmt.Sprintf("第 %d 条 MODIFY ORDER BY 引用第 %d 条以 DEFAULT 新增的列 %s: ClickHouse 禁止(BAD_ARGUMENTS 36), 去掉 DEFAULT(String 类型默认即空串)", index+1, tracked.index+1, tracked.columnName)})
						}
					}
				}
			}
		}
		if loc := dropTableHeadPattern.FindStringIndex(statement); loc != nil {
			if !ifExistsHeadPattern.MatchString(statement[loc[1]:]) {
				items = append(items, SqlCheckItem{Level: "error", StatementIndex: index,
					Message: fmt.Sprintf("第 %d 条 DROP TABLE 缺 IF EXISTS(老环境重跑安全, 强制规则)", index+1)})
			}
		}
		if ClassifyChStatement(statement) == CategorySelect {
			items = append(items, SqlCheckItem{Level: "warning", StatementIndex: index,
				Message: fmt.Sprintf("第 %d 条 SELECT 执行器不回显结果, 诊断查询请使用独立查询工具", index+1)})
		}
	}

	// 两库成对检查: 去库前缀归一化后, 同一语句应在库对两侧各出现一次
	// DEC_20260829_210706 001 基线 AllowUnpaired:runner 按环境 rewrite 成单库后成对检查必噪,跳过不刷 WARN
	if allowUnpaired {
		return items
	}
	escapedPair := make([]string, 0, len(databasePair))
	for _, pairDatabase := range databasePair {
		escapedPair = append(escapedPair, regexp.QuoteMeta(pairDatabase))
	}
	pairNames := strings.Join(escapedPair, "|")
	pairPattern := regexp.MustCompile("(?i)(?:\\b(?:" + pairNames + ")|`(?:" + pairNames + ")`)\\.")

	type pairGroup struct {
		indexes   []int
		databases map[string]bool
	}
	groups := make(map[string]*pairGroup)
	groupKeysInOrder := make([]string, 0)
	for index, statement := range statements {
		database := strings.ToLower(ExtractChTargetDatabase(statement))
		if database == "" {
			continue
		}
		inPair := false
		for _, pairDatabase := range databasePair {
			if strings.EqualFold(pairDatabase, database) {
				inPair = true
				break
			}
		}
		if !inPair {
			continue
		}
		normalizedKey := strings.ToLower(strings.TrimSpace(whitespacePattern.ReplaceAllString(pairPattern.ReplaceAllString(statement, "@db@."), " ")))
		group, ok := groups[normalizedKey]
		if !ok {
			group = &pairGroup{databases: map[string]bool{}}
			groups[normalizedKey] = group
			groupKeysInOrder = append(groupKeysInOrder, normalizedKey)
		}
		group.indexes = append(group.indexes, index)
		group.databases[database] = true
	}
	for _, key := range groupKeysInOrder {
		group := groups[key]
		if len(group.databases) >= 2 {
			continue
		}
		onlyDatabase := ""
		for database := range group.databases {
			onlyDatabase = database
		}
		missingDatabase := ""
		for _, pairDatabase := range databasePair {
			if !strings.EqualFold(pairDatabase, onlyDatabase) {
				missingDatabase = pairDatabase
				break
			}
		}
		indexTexts := make([]string, 0, len(group.indexes))
		for _, statementIndex := range group.indexes {
			indexTexts = append(indexTexts, fmt.Sprintf("%d", statementIndex+1))
		}
		items = append(items, SqlCheckItem{Level: "error", StatementIndex: group.indexes[0],
			Message: fmt.Sprintf("第 %s 条仅操作 %s. 库, 缺 %s. 对应语句(每条变更必须两库成对, 强制规则; 修复单库漂移需显式允许单库)",
				strings.Join(indexTexts, "/"), onlyDatabase, missingDatabase)})
	}

	return items
}

var (
	chDecimalRe        = regexp.MustCompile(`^Decimal(\d+)\((\d+)\)$`)
	chWrapperRe        = regexp.MustCompile(`^(Nullable|LowCardinality|Array)\((.+)\)$`)
	chDecimalPrecision = map[string]int{"32": 9, "64": 18, "128": 38, "256": 76}
)

// NormalizeChType 归一 ClickHouse 列类型: Decimal128(6) -> Decimal(38, 6) 等, 递归处理 Nullable/LowCardinality/Array 包裹
func NormalizeChType(t string) string {
	s := strings.TrimSpace(t)
	if m := chDecimalRe.FindStringSubmatch(s); m != nil {
		if p, ok := chDecimalPrecision[m[1]]; ok {
			return fmt.Sprintf("Decimal(%d, %s)", p, m[2])
		}
	}
	if wm := chWrapperRe.FindStringSubmatch(s); wm != nil {
		return fmt.Sprintf("%s(%s)", wm[1], NormalizeChType(wm[2]))
	}
	return s
}
