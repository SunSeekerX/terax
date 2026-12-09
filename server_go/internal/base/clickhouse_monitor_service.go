package base

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	_ "github.com/ClickHouse/clickhouse-go/v2"
	"github.com/shopspring/decimal"

	"terax_server/pkg/logger"
	"terax_server/pkg/sql_statement"
)

var (
	chMonLog           = logger.Named("ClickHouseMonitor")
	globalClickHouseDB atomic.Pointer[sql.DB]
)

// GlobalClickHouseDB 返回主业务 ClickHouse *sql.DB（未配置或未启用时返回 nil），供 sec_risk 等可选分析模块复用。
func GlobalClickHouseDB() *sql.DB {
	return globalClickHouseDB.Load()
}

// chConn 单条 CH 连接(业务/语料各一条): lazy 池句柄 + 探活维护的可用性 + 库名
type chConn struct {
	db *sql.DB
	// DEC_20260605_220728 可用性由探活动态维护: 临时不可达走后台重试自愈, 永久配置错误保持禁用
	enabled    atomic.Bool
	configured bool // DSN 是否配置(corpus 未配则 false); DDL 文件读取不依赖连接, GetDdlContent 用它拦未配置态
	database   string
	endpoint   string
	label      string // 日志标签(业务/语料)
}

// newChConn 建一条 CH 连接并启动探活; dsn 为空返回禁用实例(enabled/configured 恒 false)
func newChConn(label, dsn string) *chConn {
	c := &chConn{label: label}
	if dsn == "" {
		if label == "语料" {
			chMonLog.Debugf("[ClickHouseMonitor] %s DSN 为空,该来源已禁用", label)
		} else {
			chMonLog.Warnf("[ClickHouseMonitor] %s DSN 为空,该来源已禁用", label)
		}
		return c
	}
	c.configured = true
	if parsed, err := url.Parse(dsn); err == nil {
		if (parsed.Scheme == "http" && parsed.Port() == "80") || (parsed.Scheme == "https" && parsed.Port() == "443") {
			parsed.Host = parsed.Hostname()
		}
		c.endpoint = strings.ToLower(parsed.Scheme + "://" + parsed.Host)
		if parsed.Scheme == "http" || parsed.Scheme == "https" {
			c.endpoint += strings.TrimRight(parsed.EscapedPath(), "/")
		}
	}
	db, err := sql.Open("clickhouse", dsn)
	if err != nil {
		chMonLog.Errorf("[ClickHouseMonitor] %s 连接失败: %v", label, err)
		return c
	}
	if label != "语料" {
		globalClickHouseDB.Store(db)
	}
	db.SetMaxOpenConns(5)
	db.SetMaxIdleConns(2)
	db.SetConnMaxLifetime(time.Hour)

	// sql.Open 是 lazy 池句柄, 启动探活失败不丢弃 db(database/sql 池在 CH 恢复后自动重连)
	// DEC_20260605_220728 enabled 由探活动态维护: 临时不可达走后台重试自愈, 永久配置错误保持禁用, 与 relay stats CH 同口径
	c.db = db
	c.database = extractDatabaseFromDSN(dsn)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		chMonLog.Warnf("[ClickHouseMonitor] %s 启动探活失败, 后台 30s 间隔重试(临时故障恢复后自动启用, 持续失败说明配置错误): %v", label, err)
		go c.retryProbe()
	} else {
		c.enabled.Store(true)
		chMonLog.Infof("[ClickHouseMonitor] %s 连接成功", label)
	}
	return c
}

// retryProbe 后台周期探活: 仅做"未启用 -> 启用"单向翻转, 成功后退出
func (c *chConn) retryProbe() {
	for {
		time.Sleep(30 * time.Second)
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		err := c.db.PingContext(ctx)
		cancel()
		if err == nil {
			c.enabled.Store(true)
			chMonLog.Infof("[ClickHouseMonitor] %s 探活成功, 已启用", c.label)
			return
		}
		chMonLog.Errorf("[ClickHouseMonitor] %s 探活失败(30s 后重试): %v", c.label, err)
	}
}

// ClickHouseMonitorService ClickHouse 管理监控服务(业务 CH + 对话语料独立 CH 两来源)
type ClickHouseMonitorService struct {
	relay  *chConn
	corpus *chConn
}

// NewClickHouseMonitorService dsn=业务 CH, corpusDSN=对话语料独立 CH(空则语料来源禁用)
// DDL 只读 migrations embed(ddl/*.sql), 不再读磁盘 clickhouse_ddl_dir, 避免权威与副本双源漂移
func NewClickHouseMonitorService(dsn, corpusDSN string) *ClickHouseMonitorService {
	return &ClickHouseMonitorService{
		relay:  newChConn("业务", dsn),
		corpus: newChConn("语料", corpusDSN),
	}
}

// extractDatabaseFromDSN 从 CH DSN 取库名, 兼容原生(clickhouse://user:pass@host:9000/db)与
// HTTP(http://host:18123?database=db&...)两种形态.生产三端 CH 均用 HTTP DSN(见 config.production.yaml),
// 必须先认 database= 查询参数, 否则会把 host:port 误当库名致 schema-diff 比错库,execute-ddl 全跳过.
// 与 CLI 侧 parseDsnDatabase 同口径(本层不反向依赖 CLI 故就地实现)
func extractDatabaseFromDSN(dsn string) string {
	if idx := strings.Index(dsn, "database="); idx != -1 {
		rest := dsn[idx+len("database="):]
		if amp := strings.IndexByte(rest, '&'); amp != -1 {
			rest = rest[:amp]
		}
		if rest != "" {
			return rest
		}
	}
	// 原生 DSN: 取最后一段路径, 去掉 ? 查询串
	parts := strings.Split(dsn, "/")
	if len(parts) > 0 {
		dbPart := parts[len(parts)-1]
		if idx := strings.Index(dbPart, "?"); idx >= 0 {
			dbPart = dbPart[:idx]
		}
		if dbPart != "" {
			return dbPart
		}
	}
	return "default"
}

// ========== Dashboard 概览 ==========
// DEC_20260810_084152 行数/字节数对外输出字符串 UInt64 作 JSON number 会在浏览器失真,全库总和更易越界.
type ChOverviewTable struct {
	Database      string  `json:"database"`
	TableName     string  `json:"tableName"`
	Engine        string  `json:"engine"`
	Rows          *string `json:"rows"`
	Bytes         *string `json:"bytes"`
	ActiveBytes   *string `json:"activeBytes"`
	InactiveBytes string  `json:"inactiveBytes"`
}

type ChOverviewTopTable struct {
	ChOverviewTable
	Source string `json:"source"`
	Label  string `json:"label"`
}

type ChOverviewDatabase struct {
	Database   string            `json:"database"`
	Engine     string            `json:"engine"`
	TableCount int               `json:"tableCount"`
	TotalRows  string            `json:"totalRows"`
	TotalBytes string            `json:"totalBytes"`
	Tables     []ChOverviewTable `json:"tables"`
}

type ChOverviewSource struct {
	Target        string               `json:"target"`
	Label         string               `json:"label"`
	Connected     bool                 `json:"connected"`
	Version       string               `json:"version"`
	Uptime        string               `json:"uptime"`
	DatabaseCount int                  `json:"databaseCount"`
	TableCount    int                  `json:"tableCount"`
	TotalRows     string               `json:"totalRows"`
	TotalBytes    string               `json:"totalBytes"`
	Databases     []ChOverviewDatabase `json:"databases"`
}

type ChOverview struct {
	Connected     bool                 `json:"connected"`
	DatabaseCount int                  `json:"databaseCount"`
	TableCount    int                  `json:"tableCount"`
	TotalRows     string               `json:"totalRows"`
	TotalBytes    string               `json:"totalBytes"`
	TopTables     []ChOverviewTopTable `json:"topTables"`
	Sources       []ChOverviewSource   `json:"sources"`
}

// 只读系统元数据,包含空表和视图;MergeTree 占用包含尚未清理的 inactive parts,行数只累计 active parts.
// Memory/Buffer 等引擎的 total_bytes 是内存指标,不能作为落盘占用;无磁盘指标的表保留 null.
const chOverviewBusinessDatabases = "'terax_ch', 'terax_ch_dev'"

const chOverviewTablesSQL = `
	SELECT catalog.database AS databaseName, catalog.name AS tableName, catalog.engine AS tableEngine,
		toString(if(endsWith(catalog.engine, 'MergeTree'), ifNull(partStats.activeRows, toUInt64(0)), catalog.total_rows)) AS rowCount,
		toString(if(endsWith(catalog.engine, 'MergeTree'), ifNull(partStats.diskBytes, toUInt64(0)),
			if(catalog.engine IN ('Log', 'TinyLog', 'StripeLog'), catalog.total_bytes, NULL))) AS diskBytes,
		if(endsWith(catalog.engine, 'MergeTree'), toString(ifNull(partStats.activeBytes, toUInt64(0))), diskBytes) AS activeBytes,
		toString(ifNull(partStats.inactiveBytes, toUInt64(0))) AS inactiveBytes
	FROM system.tables AS catalog
	LEFT JOIN (
		SELECT database, table, sumIf(rows, active = 1) AS activeRows,
			sum(bytes_on_disk) AS diskBytes, sumIf(bytes_on_disk, active = 1) AS activeBytes,
			sumIf(bytes_on_disk, active = 0) AS inactiveBytes
		FROM system.parts WHERE database IN (` + chOverviewBusinessDatabases + `) GROUP BY database, table
	) AS partStats ON catalog.database = partStats.database AND catalog.name = partStats.table
	WHERE catalog.is_temporary = 0 AND catalog.database IN (` + chOverviewBusinessDatabases + `)
	ORDER BY toUInt64OrNull(diskBytes) DESC NULLS LAST, databaseName, tableName
`

const chOverviewDatabasesSQL = `SELECT name, engine FROM system.databases WHERE name IN (` + chOverviewBusinessDatabases + `) ORDER BY name`

func chOverviewAdd(total, value string) string {
	return decimal.RequireFromString(total).Add(decimal.RequireFromString(value)).String()
}

func chOverviewCount(value sql.Null[uint64]) *string {
	if !value.Valid {
		return nil
	}
	formatted := strconv.FormatUint(value.V, 10)
	return &formatted
}

func (c *chConn) getOverviewSource(ctx context.Context, target, label string) (ChOverviewSource, error) {
	source := ChOverviewSource{Target: target, Label: label, TotalRows: "0", TotalBytes: "0", Databases: make([]ChOverviewDatabase, 0)}
	if !c.enabled.Load() {
		return source, nil
	}
	var uptimeSeconds uint64
	if err := c.db.QueryRowContext(ctx, `SELECT version(), toUInt64(uptime())`).Scan(&source.Version, &uptimeSeconds); err != nil {
		return source, fmt.Errorf("查询实例信息: %w", err)
	}
	databaseRows, err := c.db.QueryContext(ctx, chOverviewDatabasesSQL)
	if err != nil {
		return source, fmt.Errorf("查询数据库目录: %w", err)
	}
	defer databaseRows.Close()
	databaseIndexes := make(map[string]int)
	for databaseRows.Next() {
		database := ChOverviewDatabase{TotalRows: "0", TotalBytes: "0", Tables: make([]ChOverviewTable, 0)}
		if err := databaseRows.Scan(&database.Database, &database.Engine); err != nil {
			return source, fmt.Errorf("读取数据库目录: %w", err)
		}
		databaseIndexes[database.Database] = len(source.Databases)
		source.Databases = append(source.Databases, database)
	}
	if err := databaseRows.Err(); err != nil {
		return source, fmt.Errorf("读取数据库目录: %w", err)
	}
	tableRows, err := c.db.QueryContext(ctx, chOverviewTablesSQL)
	if err != nil {
		return source, fmt.Errorf("查询表占用: %w", err)
	}
	defer tableRows.Close()
	for tableRows.Next() {
		var table ChOverviewTable
		var rows, bytes, activeBytes sql.Null[uint64]
		var inactiveBytes uint64
		if err := tableRows.Scan(&table.Database, &table.TableName, &table.Engine, &rows, &bytes, &activeBytes, &inactiveBytes); err != nil {
			return source, fmt.Errorf("读取表占用: %w", err)
		}
		table.Rows, table.Bytes, table.ActiveBytes = chOverviewCount(rows), chOverviewCount(bytes), chOverviewCount(activeBytes)
		table.InactiveBytes = strconv.FormatUint(inactiveBytes, 10)
		index, exists := databaseIndexes[table.Database]
		if !exists {
			// 两次目录查询之间新建的数据库也保留其表.
			index = len(source.Databases)
			databaseIndexes[table.Database] = index
			source.Databases = append(source.Databases, ChOverviewDatabase{Database: table.Database, TotalRows: "0", TotalBytes: "0", Tables: make([]ChOverviewTable, 0)})
		}
		database := &source.Databases[index]
		database.Tables = append(database.Tables, table)
		database.TableCount++
		if table.Rows != nil {
			database.TotalRows = chOverviewAdd(database.TotalRows, *table.Rows)
		}
		if table.Bytes != nil {
			database.TotalBytes = chOverviewAdd(database.TotalBytes, *table.Bytes)
		}
	}
	if err := tableRows.Err(); err != nil {
		return source, fmt.Errorf("读取表占用: %w", err)
	}
	sort.Slice(source.Databases, func(left, right int) bool {
		comparison := decimal.RequireFromString(source.Databases[left].TotalBytes).Cmp(decimal.RequireFromString(source.Databases[right].TotalBytes))
		if comparison != 0 {
			return comparison > 0
		}
		return source.Databases[left].Database < source.Databases[right].Database
	})
	for _, database := range source.Databases {
		source.TableCount += database.TableCount
		source.TotalRows = chOverviewAdd(source.TotalRows, database.TotalRows)
		source.TotalBytes = chOverviewAdd(source.TotalBytes, database.TotalBytes)
	}
	source.Connected = true
	source.DatabaseCount = len(source.Databases)
	source.Uptime = fmt.Sprintf("%d天%d小时%d分钟", uptimeSeconds/86400, (uptimeSeconds%86400)/3600, (uptimeSeconds%3600)/60)
	return source, nil
}

// GetOverview 合并同地址的业务/语料来源,不同地址独立查询;CH 不可用不阻塞其他仪表盘卡片.
func (s *ClickHouseMonitorService) GetOverview(parent context.Context) ChOverview {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()
	type sourceGroup struct {
		target string
		label  string
		conns  []*chConn
	}
	groups := make([]sourceGroup, 0, 2)
	for _, entry := range []struct {
		target string
		conn   *chConn
	}{{"relay", s.relay}, {"corpus", s.corpus}} {
		if !entry.conn.configured {
			continue
		}
		if len(groups) > 0 && entry.conn.endpoint != "" && entry.conn.endpoint == groups[0].conns[0].endpoint {
			groups[0].label += " / " + entry.conn.label
			groups[0].conns = append(groups[0].conns, entry.conn)
		} else {
			groups = append(groups, sourceGroup{target: entry.target, label: entry.conn.label, conns: []*chConn{entry.conn}})
		}
	}
	result := ChOverview{TotalRows: "0", TotalBytes: "0", TopTables: make([]ChOverviewTopTable, 0), Sources: make([]ChOverviewSource, len(groups))}
	var wait sync.WaitGroup
	for index, group := range groups {
		wait.Go(func() {
			for _, conn := range group.conns {
				source, err := conn.getOverviewSource(ctx, group.target, group.label)
				if err != nil {
					chMonLog.Errorf("[ClickHouseMonitor] %s GetOverview 失败: %v", conn.label, err)
					source = ChOverviewSource{Target: group.target, Label: group.label, TotalRows: "0", TotalBytes: "0", Databases: make([]ChOverviewDatabase, 0)}
				}
				result.Sources[index] = source
				if source.Connected {
					break
				}
			}
		})
	}
	wait.Wait()
	for _, source := range result.Sources {
		result.Connected = result.Connected || source.Connected
		result.DatabaseCount += source.DatabaseCount
		result.TableCount += source.TableCount
		result.TotalRows = chOverviewAdd(result.TotalRows, source.TotalRows)
		result.TotalBytes = chOverviewAdd(result.TotalBytes, source.TotalBytes)
		for _, database := range source.Databases {
			for _, table := range database.Tables {
				if table.Bytes != nil {
					result.TopTables = append(result.TopTables, ChOverviewTopTable{ChOverviewTable: table, Source: source.Target, Label: source.Label})
				}
			}
		}
	}
	sort.Slice(result.TopTables, func(left, right int) bool {
		first, second := result.TopTables[left], result.TopTables[right]
		comparison := decimal.RequireFromString(*first.Bytes).Cmp(decimal.RequireFromString(*second.Bytes))
		if comparison != 0 {
			return comparison > 0
		}
		if first.Source != second.Source {
			return first.Source < second.Source
		}
		if first.Database != second.Database {
			return first.Database < second.Database
		}
		return first.TableName < second.TableName
	})
	if len(result.TopTables) > 5 {
		result.TopTables = result.TopTables[:5]
	}
	return result
}

// ========== DDL 解析辅助 ==========

// splitChSqlStatements 按 ; 分割 SQL,跳过引号和注释内的分号
func splitChSqlStatements(content string) []string {
	var statements []string
	var current strings.Builder
	inSingleQuote := false
	inBacktick := false
	i := 0

	for i < len(content) {
		ch := content[i]

		if inSingleQuote {
			current.WriteByte(ch)
			if ch == '\'' && i+1 < len(content) && content[i+1] == '\'' {
				current.WriteByte('\'')
				i += 2
				continue
			}
			if ch == '\'' {
				inSingleQuote = false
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

		// 行注释
		if ch == '-' && i+1 < len(content) && content[i+1] == '-' {
			newline := strings.Index(content[i:], "\n")
			if newline == -1 {
				i = len(content)
			} else {
				i += newline + 1
			}
			continue
		}

		// 块注释
		if ch == '/' && i+1 < len(content) && content[i+1] == '*' {
			end := strings.Index(content[i+2:], "*/")
			if end == -1 {
				i = len(content)
			} else {
				i += end + 4
			}
			continue
		}

		if ch == '\'' {
			inSingleQuote = true
			current.WriteByte(ch)
			i++
			continue
		}
		if ch == '`' {
			inBacktick = true
			current.WriteByte(ch)
			i++
			continue
		}

		if ch == ';' {
			trimmed := strings.TrimSpace(current.String())
			if trimmed != "" {
				statements = append(statements, trimmed)
			}
			current.Reset()
			i++
			continue
		}

		current.WriteByte(ch)
		i++
	}

	trimmed := strings.TrimSpace(current.String())
	if trimmed != "" {
		statements = append(statements, trimmed)
	}
	return statements
}

// ========== DDL 解析(完整实现,对齐 NestJS mon_clickhouse.service.ts) ==========

type parsedColumn struct {
	Name              string
	Type              string
	DefaultKind       string
	DefaultExpression string
}

type parsedIndex struct {
	Name        string
	Expression  string
	Type        string
	Granularity string
}

type parsedTable struct {
	Columns      []parsedColumn
	Indexes      []parsedIndex
	EngineFull   string
	PartitionKey string
	SortingKey   string
	TTL          string
}

type parsedMaterializedView struct {
	Name       string
	ToTable    string
	SelectBody string
}

var (
	chCreateTableRe            = regexp.MustCompile(`(?i)CREATE\s+TABLE\s+(?:IF\s+NOT\s+EXISTS\s+)?(\w+)\.(\w+)\s*\(`)
	chCloneRe                  = regexp.MustCompile(`(?i)CREATE\s+TABLE\s+(?:IF\s+NOT\s+EXISTS\s+)?(\w+)\.(\w+)\s+AS\s+(\w+)\.(\w+)`)
	chAlterTableHeadRe         = regexp.MustCompile(`(?i)^\s*ALTER\s+TABLE\s+(\w+)\.(\w+)\s+`)
	chAlterAddColHeadRe        = regexp.MustCompile(`(?i)^ADD\s+COLUMN\s+(?:IF\s+NOT\s+EXISTS\s+)?`)
	chAlterModifyColHeadRe     = regexp.MustCompile(`(?i)^MODIFY\s+COLUMN\s+(?:IF\s+EXISTS\s+)?`)
	chAlterAddIndexHeadRe      = regexp.MustCompile(`(?is)^ADD\s+INDEX\s+(?:IF\s+NOT\s+EXISTS\s+)?` + "`?" + `(\w+)` + "`?" + `\s+(.+?)\s+TYPE\s+(.+?)\s+GRANULARITY\s+(\d+)\s*$`)
	chAlterModifyOrderByHeadRe = regexp.MustCompile(`(?is)^MODIFY\s+ORDER\s+BY\s+(.+)$`)
	chIndexClauseRe            = regexp.MustCompile(`(?is)\bINDEX\s+(?:IF\s+NOT\s+EXISTS\s+)?` + "`?" + `(\w+)` + "`?" + `\s+(.+?)\s+TYPE\s+(.+?)\s+GRANULARITY\s+(\d+)`)
	chMvRe                     = regexp.MustCompile(`(?is)CREATE\s+MATERIALIZED\s+VIEW\s+(?:IF\s+NOT\s+EXISTS\s+)?(\w+)\.(\w+)\s+TO\s+(?:\w+\.)?(\w+)\s+(?:\([^;]*?\)\s*)?AS\s+(SELECT\b.+)`)
	chEngineRe                 = regexp.MustCompile(`(?i)\)\s*ENGINE\s*=\s*(\w+(?:\([^)]*\))?)`)
	chColumnNameRe             = regexp.MustCompile("^`?(\\w+)`?\\s+")
	chTtlRe                    = regexp.MustCompile(`(?i)\bTTL\s+(.+?)(?:\s+SETTINGS\b|\s*$)`)
	chEnginePartRe             = regexp.MustCompile(`^(\w+(?:\([^)]*\))?)`)
	chIntervalRe               = regexp.MustCompile(`(?i)interval\s+(\d+)\s+(second|minute|hour|day|week|month|quarter|year)`)
	chTtlDeleteRe              = regexp.MustCompile(`(?i)\s+delete\s*$`)
	chDefMatchRe               = regexp.MustCompile(`(?i)^(DEFAULT|MATERIALIZED|ALIAS)\s+`)
	chAfterRe                  = regexp.MustCompile(`(?i)\s+AFTER\s+\S+\s*$`)
	chCommentRe                = regexp.MustCompile(`(?i)\s+COMMENT\s+'(?:[^'\\]|\\.)*'\s*$`)
	chCodecRe                  = regexp.MustCompile(`(?is)\s+CODEC\(.*\)\s*$`)
	chTableClauseRe            = regexp.MustCompile(`(?i)^(INDEX|CONSTRAINT|PROJECTION|PRIMARY\s+KEY)\b`)
)

func parseChIndexClauses(sql string) []parsedIndex {
	cleaned := stripLineComments(sql)
	matches := chIndexClauseRe.FindAllStringSubmatch(cleaned, -1)
	out := make([]parsedIndex, 0, len(matches))
	seen := map[string]struct{}{}
	for _, m := range matches {
		name := m[1]
		if _, ok := seen[name]; ok {
			continue
		}
		seen[name] = struct{}{}
		out = append(out, parsedIndex{
			Name: name, Expression: strings.TrimSpace(m[2]), Type: m[3], Granularity: m[4],
		})
	}
	return out
}

func mergeParsedIndex(table *parsedTable, idx parsedIndex) {
	if table == nil {
		return
	}
	for _, existing := range table.Indexes {
		if existing.Name == idx.Name {
			return
		}
	}
	table.Indexes = append(table.Indexes, idx)
}

func mergeParsedColumn(table *parsedTable, col *parsedColumn) {
	if table == nil || col == nil {
		return
	}
	for i := range table.Columns {
		if table.Columns[i].Name == col.Name {
			table.Columns[i] = *col
			return
		}
	}
	table.Columns = append(table.Columns, *col)
}

func appendParsedColumnIfAbsent(table *parsedTable, col *parsedColumn) {
	if table == nil || col == nil {
		return
	}
	for _, c := range table.Columns {
		if c.Name == col.Name {
			return
		}
	}
	table.Columns = append(table.Columns, *col)
}

// applyChAlterTableStmt folds every top-level ALTER clause: multi ADD COLUMN, MODIFY COLUMN, ADD INDEX, MODIFY ORDER BY.
func applyChAlterTableStmt(stmt string, resolve func(db, table string) *parsedTable) {
	m := chAlterTableHeadRe.FindStringSubmatch(stmt)
	if m == nil {
		return
	}
	existing := resolve(m[1], m[2])
	if existing == nil {
		return
	}
	body := strings.TrimSpace(stmt[len(m[0]):])
	if body == "" {
		return
	}
	for _, raw := range sql_statement.SplitTopLevelComma(body) {
		clause := strings.TrimSpace(raw)
		if clause == "" {
			continue
		}
		if head := chAlterAddColHeadRe.FindStringSubmatch(clause); head != nil {
			appendParsedColumnIfAbsent(existing, parseChColumnDefFull(clause[len(head[0]):]))
			continue
		}
		if head := chAlterModifyColHeadRe.FindStringSubmatch(clause); head != nil {
			if col := parseChColumnDefFull(clause[len(head[0]):]); col != nil {
				mergeParsedColumn(existing, col)
			}
			continue
		}
		if head := chAlterAddIndexHeadRe.FindStringSubmatch(clause); head != nil {
			mergeParsedIndex(existing, parsedIndex{
				Name: head[1], Expression: strings.TrimSpace(head[2]), Type: head[3], Granularity: head[4],
			})
			continue
		}
		if head := chAlterModifyOrderByHeadRe.FindStringSubmatch(clause); head != nil {
			existing.SortingKey = strings.TrimSpace(head[1])
			continue
		}
	}
}

func parseDdlForDatabase(content string, targetDb string) map[string]*parsedTable {
	statements := splitChSqlStatements(content)
	allDefs := make(map[string]*parsedTable)
	clones := make(map[string]string)

	for _, stmt := range statements {
		if regexp.MustCompile(`(?i)^\s*CREATE\s+DATABASE\b`).MatchString(stmt) {
			continue
		}
		if regexp.MustCompile(`(?i)^\s*CREATE\s+MATERIALIZED\s+VIEW\b`).MatchString(stmt) {
			continue
		}
		if m := chCloneRe.FindStringSubmatch(stmt); m != nil {
			clones[m[1]+"."+m[2]] = m[3] + "." + m[4]
			continue
		}
		if m := chCreateTableRe.FindStringSubmatch(stmt); m != nil {
			fullKey := m[1] + "." + m[2]
			columns := parseChColumns(stmt)
			allDefs[fullKey] = &parsedTable{
				Columns:      columns,
				Indexes:      parseChIndexClauses(stmt),
				EngineFull:   extractEngineFullFromDdl(stmt),
				PartitionKey: extractClauseBetween(stmt, "PARTITION BY", []string{"ORDER BY", "PRIMARY KEY", "TTL", "SETTINGS"}),
				SortingKey:   extractClauseBetween(stmt, "ORDER BY", []string{"TTL", "SETTINGS", "SAMPLE BY"}),
				TTL:          extractClauseBetween(stmt, "TTL", []string{"SETTINGS"}),
			}
			continue
		}
		applyChAlterTableStmt(stmt, func(db, table string) *parsedTable {
			return allDefs[db+"."+table]
		})
	}

	// 构建目标库结果
	ddlDatabases := make(map[string]bool)
	for key := range allDefs {
		ddlDatabases[strings.Split(key, ".")[0]] = true
	}
	acceptAll := !ddlDatabases[targetDb]

	result := make(map[string]*parsedTable)
	for fullKey, def := range allDefs {
		parts := strings.SplitN(fullKey, ".", 2)
		if !acceptAll && parts[0] != targetDb {
			continue
		}
		result[parts[1]] = def
	}

	// 克隆表
	for fullKey, sourceKey := range clones {
		parts := strings.SplitN(fullKey, ".", 2)
		if !acceptAll && parts[0] != targetDb {
			continue
		}
		if source, ok := allDefs[sourceKey]; ok {
			cols := make([]parsedColumn, len(source.Columns))
			copy(cols, source.Columns)
			idxs := make([]parsedIndex, len(source.Indexes))
			copy(idxs, source.Indexes)
			result[parts[1]] = &parsedTable{
				Columns: cols, Indexes: idxs, EngineFull: source.EngineFull,
				PartitionKey: source.PartitionKey, SortingKey: source.SortingKey, TTL: source.TTL,
			}
		}
	}

	// 叠加 ALTER 到克隆表(与主路径同一套多子句解析)
	for _, stmt := range statements {
		applyChAlterTableStmt(stmt, func(db, table string) *parsedTable {
			if !acceptAll && db != targetDb {
				return nil
			}
			return result[table]
		})
	}
	return result
}

func parseDdlMaterializedViews(content string, targetDb string) []parsedMaterializedView {
	statements := splitChSqlStatements(content)

	// 收集 MV 中出现的数据库名,做 acceptAll 回退(对齐 parseDdlForDatabase 的逻辑)
	mvDatabases := make(map[string]bool)
	for _, stmt := range statements {
		m := chMvRe.FindStringSubmatch(stmt)
		if m != nil {
			mvDatabases[m[1]] = true
		}
	}
	acceptAll := !mvDatabases[targetDb]

	// name -> def; DROP 删掉, 同名 CREATE 覆盖(006 DROP+CREATE 只留最终定义)
	byName := map[string]parsedMaterializedView{}
	order := make([]string, 0)
	dropRe := regexp.MustCompile(`(?i)^\s*DROP\s+(?:TABLE|VIEW)\s+(?:IF\s+EXISTS\s+)?(\w+)\.(\w+)\s*$`)
	for _, stmt := range statements {
		if m := dropRe.FindStringSubmatch(stmt); m != nil {
			if !acceptAll && m[1] != targetDb {
				continue
			}
			name := m[2]
			if _, ok := byName[name]; ok {
				delete(byName, name)
				for i, n := range order {
					if n == name {
						order = append(order[:i], order[i+1:]...)
						break
					}
				}
			}
			continue
		}
		m := chMvRe.FindStringSubmatch(stmt)
		if m == nil {
			continue
		}
		if !acceptAll && m[1] != targetDb {
			continue
		}
		name := m[2]
		if _, ok := byName[name]; !ok {
			order = append(order, name)
		}
		byName[name] = parsedMaterializedView{Name: name, ToTable: m[3], SelectBody: m[4]}
	}
	result := make([]parsedMaterializedView, 0, len(order))
	for _, name := range order {
		if def, ok := byName[name]; ok {
			result = append(result, def)
		}
	}
	return result
}

func parseChColumns(stmt string) []parsedColumn {
	bodyStart := strings.Index(stmt, "(")
	if bodyStart == -1 {
		return nil
	}
	depth := 1
	i := bodyStart + 1
	for i < len(stmt) && depth > 0 {
		ch := stmt[i]
		if ch == '\'' {
			i++
			for i < len(stmt) {
				if stmt[i] == '\'' {
					if i+1 < len(stmt) && stmt[i+1] == '\'' {
						i += 2
						continue
					}
					i++
					break
				}
				i++
			}
			continue
		}
		if ch == '(' {
			depth++
		}
		if ch == ')' {
			depth--
		}
		i++
	}
	body := stripLineComments(stmt[bodyStart+1 : i-1])

	var result []parsedColumn
	for _, raw := range sql_statement.SplitTopLevelComma(body) {
		col := parseChColumnDefFull(raw)
		if col != nil {
			result = append(result, *col)
		}
	}
	return result
}

func parseChColumnDefFull(line string) *parsedColumn {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" {
		return nil
	}
	// 表级子句不是列定义: 跳数索引/约束/投影(否则 INDEX 行会被当成名为 INDEX 的列); 与 NestJS mon_clickhouse.service.ts parseColumnDef 同步
	if chTableClauseRe.MatchString(trimmed) {
		return nil
	}
	match := chColumnNameRe.FindStringSubmatch(trimmed)
	if match == nil {
		return nil
	}
	name := match[1]
	pos := len(match[0])

	var typeBuf strings.Builder
	depth := 0
	for pos < len(trimmed) {
		ch := trimmed[pos]
		if ch == '(' {
			depth++
		}
		if ch == ')' {
			depth--
		}
		if (ch == ' ' || ch == ',') && depth == 0 {
			break
		}
		typeBuf.WriteByte(ch)
		pos++
	}
	if typeBuf.Len() == 0 {
		return nil
	}

	defaultKind := ""
	defaultExpression := ""
	rest := strings.TrimSpace(trimmed[pos:])
	if dm := chDefMatchRe.FindStringSubmatch(rest); dm != nil {
		defaultKind = strings.ToUpper(dm[1])
		expr := rest[len(dm[0]):]
		// ALTER ADD COLUMN 常见 DEFAULT -> CODEC -> AFTER; CREATE 也可能 COMMENT/CODEC 交错.
		// 后缀必须从行尾反复剥, 先剥 CODEC 会因后面还有 AFTER/COMMENT 失败, 把 CODEC 算进 defaultExpression
		// 造成对 live system.columns(只有 DEFAULT '') 的永久假漂移.
		for {
			before := expr
			expr = chAfterRe.ReplaceAllString(expr, "")
			expr = chCommentRe.ReplaceAllString(expr, "")
			expr = chCodecRe.ReplaceAllString(expr, "")
			if expr == before {
				break
			}
		}
		defaultExpression = strings.TrimSpace(expr)
	}

	return &parsedColumn{Name: name, Type: typeBuf.String(), DefaultKind: defaultKind, DefaultExpression: defaultExpression}
}

func stripLineComments(s string) string {
	lines := strings.Split(s, "\n")
	var result []string
	for _, line := range lines {
		idx := strings.Index(line, "--")
		if idx >= 0 {
			line = line[:idx]
		}
		result = append(result, line)
	}
	return strings.Join(result, "\n")
}

func extractEngineFullFromDdl(sql string) string {
	m := chEngineRe.FindStringSubmatch(sql)
	if m != nil {
		return m[1]
	}
	return ""
}

func extractClauseBetween(sql, startKeyword string, stopKeywords []string) string {
	enginePos := regexp.MustCompile(`(?i)\)\s*ENGINE\b`).FindStringIndex(sql)
	if enginePos == nil {
		return ""
	}
	afterEngine := sql[enginePos[0]:]

	startPattern := regexp.MustCompile(`(?i)\b` + regexp.QuoteMeta(startKeyword) + `\s+`)
	startMatch := startPattern.FindStringIndex(afterEngine)
	if startMatch == nil {
		return ""
	}
	start := startMatch[1]
	end := len(afterEngine)

	for _, stop := range stopKeywords {
		stopPattern := regexp.MustCompile(`(?i)\b` + regexp.QuoteMeta(stop) + `\b`)
		stopMatch := stopPattern.FindStringIndex(afterEngine[start:])
		if stopMatch != nil && start+stopMatch[0] < end {
			end = start + stopMatch[0]
		}
	}
	return strings.TrimSpace(afterEngine[start:end])
}

// ========== Normalize 函数 ==========

// isPlainDefaultChange 两侧仅 DEFAULT 表达式或 (none); 含 MATERIALIZED/ALIAS 则 false
func isPlainDefaultChange(expected, actual string) bool {
	return isPlainDefaultSide(expected) && isPlainDefaultSide(actual)
}

func isPlainDefaultSide(side string) bool {
	s := strings.TrimSpace(side)
	if s == "" || s == "(none)" {
		return true
	}
	upper := strings.ToUpper(s)
	return strings.HasPrefix(upper, "DEFAULT ") || upper == "DEFAULT"
}

// ========== CH schema 归一化(迁移中心期望态比对) ==========

// IsLosslessChTypeWiden 判定 fromType -> toType 是否为已证明的无损扩宽
// 无损: 同族整型/浮点加宽,加 Nullable,同底加 LowCardinality
// DEC_20260905_124612 同底加 LowCardinality 视为无损;去 LC/缩窄/跨族仍 false
// 有损(返回 false): 数值缩窄,有无符号互转,跨族,去 Nullable/LC,String/枚举/Decimal 等互转
func IsLosslessChTypeWiden(fromType, toType string) bool {
	from := NormalizeChType(strings.TrimSpace(fromType))
	to := NormalizeChType(strings.TrimSpace(toType))
	if from == to {
		return true
	}
	if toInner, toLC := stripLowCardinality(to); toLC {
		fromInner, _ := stripLowCardinality(from)
		return IsLosslessChTypeWiden(fromInner, toInner)
	}
	if _, fromLC := stripLowCardinality(from); fromLC {
		return false
	}
	if toInner, toNullable := stripNullableCh(to); toNullable {
		// 加 Nullable(或在 Nullable 内加宽)无损, 递归判内层
		fromInner, _ := stripNullableCh(from)
		return IsLosslessChTypeWiden(fromInner, toInner)
	}
	if _, fromNullable := stripNullableCh(from); fromNullable {
		// 去 Nullable: 原有 NULL 无法容纳, 不安全
		return false
	}
	return sameFamilyWidenCh(from, to)
}

func stripLowCardinality(normalizedType string) (string, bool) {
	if strings.HasPrefix(normalizedType, "LowCardinality(") && strings.HasSuffix(normalizedType, ")") {
		return normalizedType[len("LowCardinality(") : len(normalizedType)-1], true
	}
	return normalizedType, false
}

func stripNullableCh(normalizedType string) (string, bool) {
	if strings.HasPrefix(normalizedType, "Nullable(") && strings.HasSuffix(normalizedType, ")") {
		return normalizedType[len("Nullable(") : len(normalizedType)-1], true
	}
	return normalizedType, false
}

var (
	chIntWidenRank   = map[string]int{"Int8": 1, "Int16": 2, "Int32": 3, "Int64": 4, "Int128": 5, "Int256": 6}
	chUintWidenRank  = map[string]int{"UInt8": 1, "UInt16": 2, "UInt32": 3, "UInt64": 4, "UInt128": 5, "UInt256": 6}
	chFloatWidenRank = map[string]int{"Float32": 1, "Float64": 2}
)

func sameFamilyWidenCh(from, to string) bool {
	for _, ranks := range []map[string]int{chIntWidenRank, chUintWidenRank, chFloatWidenRank} {
		fromRank, fromOk := ranks[from]
		if !fromOk {
			continue
		}
		toRank, toOk := ranks[to]
		return toOk && toRank >= fromRank
	}
	return false
}

// NormalizeChType Decimal128(6) -> Decimal(38, 6) 等, 递归处理 Nullable/LowCardinality/Array 包裹
func NormalizeChType(typeName string) string {
	return sql_statement.NormalizeChType(typeName)
}

// NormalizeChDefault 默认值归一化: 压缩空白 + 小写
func NormalizeChDefault(def string) string {
	return strings.ToLower(strings.Join(strings.Fields(def), " "))
}

// NormalizeChEngine 去全部空白, 只去尾部一个 ()
func NormalizeChEngine(engine string) string {
	return strings.TrimSuffix(strings.Join(strings.Fields(engine), ""), "()")
}

// NormalizeChKey 去外层括号并压缩空白
func NormalizeChKey(key string) string {
	s := strings.TrimSpace(key)
	if strings.HasPrefix(s, "(") && strings.HasSuffix(s, ")") {
		s = s[1 : len(s)-1]
	}
	return strings.Join(strings.Fields(s), " ")
}

// ExtractChEnginePart 从 engine_full 提取引擎名+参数部分(去掉 PARTITION/ORDER/SETTINGS 等子句)
func ExtractChEnginePart(engineFull string) string {
	if m := chEnginePartRe.FindStringSubmatch(engineFull); m != nil {
		return m[1]
	}
	return engineFull
}

// ExtractChTTL 从 create_table_query 提取 TTL 表达式
func ExtractChTTL(sql string) string {
	m := chTtlRe.FindStringSubmatch(sql)
	if m != nil {
		return strings.TrimSpace(m[1])
	}
	return ""
}

// NormalizeChTTL INTERVAL N UNIT -> tointervalunit(N), 去掉默认 DELETE 动作, 压缩空白, 小写
func NormalizeChTTL(ttl string) string {
	s := strings.ToLower(strings.Join(strings.Fields(ttl), " "))
	s = chIntervalRe.ReplaceAllString(s, "tointerval$2($1)")
	return chTtlDeleteRe.ReplaceAllString(s, "")
}
