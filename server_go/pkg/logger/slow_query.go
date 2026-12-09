package logger

import (
	"context"
	"fmt"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	gormlogger "gorm.io/gorm/logger"

	"terax_server/pkg/utils"
)

// ========== SlowQuery 数据结构 ==========

type SlowQuery struct {
	SQL        string        `json:"sql"`
	Params     []interface{} `json:"params"`
	DurationMs int64         `json:"durationMs"`
	Timestamp  int64         `json:"timestamp"`
	IsError    bool          `json:"isError"`
	Error      string        `json:"error,omitempty"`
}

// ========== 环形缓冲区 ==========

type SlowQueryCollector struct {
	mu       sync.Mutex
	buffer   []SlowQuery
	pointer  int
	capacity int
}

func newSlowQueryCollector(capacity int) *SlowQueryCollector {
	return &SlowQueryCollector{capacity: capacity, buffer: make([]SlowQuery, 0, capacity)}
}

func (c *SlowQueryCollector) Add(entry SlowQuery) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.buffer) < c.capacity {
		c.buffer = append(c.buffer, entry)
	} else {
		c.buffer[c.pointer] = entry
	}
	c.pointer = (c.pointer + 1) % c.capacity
}

func (c *SlowQueryCollector) GetAll() []SlowQuery {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.buffer) == 0 {
		return nil
	}
	result := make([]SlowQuery, len(c.buffer))
	if len(c.buffer) < c.capacity {
		copy(result, c.buffer)
	} else {
		n := copy(result, c.buffer[c.pointer:])
		copy(result[n:], c.buffer[:c.pointer])
	}
	// 逆序(最新在前)
	for i, j := 0, len(result)-1; i < j; i, j = i+1, j-1 {
		result[i], result[j] = result[j], result[i]
	}
	return result
}

func (c *SlowQueryCollector) Clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.buffer = c.buffer[:0]
	c.pointer = 0
}

func (c *SlowQueryCollector) Size() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.buffer)
}

// 全局单例
var SlowQueries = newSlowQueryCollector(200)

// ========== GORM Logger ==========

type SlowQueryLogger struct {
	threshold      time.Duration
	enableQueryLog bool
	log            func(string, ...interface{})
	warnLog        func(string, ...interface{})
	errLog         func(string, ...interface{})

	// pendingVars 按"本次查询"隔离地承接 ParamsFilter 截获的绑定参数,供紧随其后的 Trace 取用.
	//
	// 为什么需要中转:GORM 只在 Trace 的 fc() 闭包里交出参数一次(callbacks.go:140-146
	// 先调 ParamsFilter(stmt.Vars),再 Dialector.Explain 把参数拼进 SQL),Trace 签名本身拿不到 vars.
	//
	// DEC_20260726_000000 为什么必须按 goroutine 分槽而不能用单槽
	// SlowQueryLogger 是 gorm.Config 级单例(app.go 全局注册),并发查询的 ParamsFilter 调用会互相覆盖单槽.
	// 曾用"单槽 + SQL 前缀弱校验",前缀相同的并发 SQL(同表不同条件极常见)会让 Trace 取到**别的请求**的
	// 绑定参数并展示在诊断页上--这是错误归因 + 跨请求参数泄露,比拿不到参数严重得多.
	// goroutine id 从 runtime.Stack 解析虽属 hack,但此处是唯一可靠的配对键:
	// ParamsFilter 与 Trace 必然同 goroutine 同步先后执行(fc 由 Trace 亲自调用,中间无调度让出点),
	// 且值只用于"诊断展示"不参与业务判定,解析失败退化成拿不到参数(fail-safe).
	// 对齐 NestJS TypeOrmSlowQueryLogger(server/src/common/typeorm_slow_query_logger.ts:69/81) 的 parameters 形参
	// -- 前端 diagnostics_tab.vue:30 `v-if="row.params?.length"` 靠它渲染参数行.
	pendingVars sync.Map // goroutineID -> []interface{}
}

// ParamsFilter 实现 gorm.ParamsFilter(interfaces.go:29).GORM 在 Explain 拼 SQL 前调用它,
// 这是唯一能拿到未拼入 SQL 的原始绑定参数的时机.此处不改写 sql/params(原样返回),只旁路截获一份.
func (l *SlowQueryLogger) ParamsFilter(_ context.Context, sql string, params ...interface{}) (string, []interface{}) {
	if len(params) > 0 {
		snapshot := make([]interface{}, len(params))
		copy(snapshot, params)
		l.pendingVars.Store(goroutineID(), snapshot)
	}
	return sql, params
}

// takeVars 取出并清除**本 goroutine**暂存的绑定参数.
// 恒返回非 nil 切片:Params 序列化必须是 [] 而非 null(前端按数组消费).
func (l *SlowQueryLogger) takeVars() []interface{} {
	gid := goroutineID()
	if v, ok := l.pendingVars.LoadAndDelete(gid); ok {
		if vars, ok := v.([]interface{}); ok {
			return vars
		}
	}
	return []interface{}{}
}

// clearVars 清除本 goroutine 的暂存槽(Trace 各分支的统一收尾,防未被取用的参数在 map 里堆积)
func (l *SlowQueryLogger) clearVars() {
	l.pendingVars.Delete(goroutineID())
}

// goroutineID 从 runtime.Stack 首行解析当前 goroutine id(格式恒为 "goroutine <id> [status]:").
// 仅用于把 ParamsFilter 与同 goroutine 的 Trace 配对,解析失败返回 0(退化成拿不到参数,不影响正确性).
func goroutineID() uint64 {
	var buf [40]byte
	n := runtime.Stack(buf[:], false)
	fields := strings.Fields(string(buf[:n]))
	if len(fields) < 2 {
		return 0
	}
	id, err := strconv.ParseUint(fields[1], 10, 64)
	if err != nil {
		return 0
	}
	return id
}

func NewSlowQueryLogger(threshold time.Duration, enableQueryLog bool) *SlowQueryLogger {
	named := Named("TypeORM")
	return &SlowQueryLogger{
		threshold:      threshold,
		enableQueryLog: enableQueryLog,
		log:            named.Infof,
		warnLog:        named.Warnf,
		errLog:         named.Errorf,
	}
}

func (l *SlowQueryLogger) LogMode(gormlogger.LogLevel) gormlogger.Interface { return l }

func (l *SlowQueryLogger) Info(_ context.Context, msg string, args ...interface{}) {
	l.log(msg, args...)
}

func (l *SlowQueryLogger) Warn(_ context.Context, msg string, args ...interface{}) {
	l.warnLog(msg, args...)
}

func (l *SlowQueryLogger) Error(_ context.Context, msg string, args ...interface{}) {
	l.errLog(msg, args...)
}

func (l *SlowQueryLogger) Trace(_ context.Context, begin time.Time, fc func() (sql string, rowsAffected int64), err error) {
	elapsed := time.Since(begin)
	elapsedMs := elapsed.Milliseconds()
	// fc() 内部会调 ParamsFilter 把本次绑定参数填进暂存槽;下面多数分支(正常快查询)不取用它,
	// 必须无条件清槽,否则残留参数会被下一次 Trace 取到,与另一条 SQL 错配
	defer l.clearVars()
	sql, _ := fc()

	if err != nil {
		// record not found 不算错误,是正常的查询结果
		if err.Error() == "record not found" {
			return
		}
		errMsg := err.Error()
		// GORM Find 把每行的 Scan error 拼在一起,只保留第一条 + 重复计数
		if idx := strings.Index(errMsg, "; sql: Scan error"); idx > 0 {
			repeatCount := strings.Count(errMsg, "sql: Scan error")
			errMsg = errMsg[:idx]
			if repeatCount > 1 {
				errMsg += fmt.Sprintf(" (repeated %d times)", repeatCount)
			}
		}
		l.errLog("Query error: %s\n%s", errMsg, utils.TruncateRunesEllipsis(sql, 500))
		SlowQueries.Add(SlowQuery{
			SQL:        sql,
			Params:     l.takeVars(),
			DurationMs: elapsedMs,
			Timestamp:  time.Now().UnixMilli(),
			IsError:    true,
			Error:      errMsg,
		})
		return
	}

	if elapsed >= l.threshold {
		l.warnLog("Slow query (%dms): %s", elapsedMs, utils.TruncateRunesEllipsis(sql, 200))
		SlowQueries.Add(SlowQuery{
			SQL:        sql,
			Params:     l.takeVars(),
			DurationMs: elapsedMs,
			Timestamp:  time.Now().UnixMilli(),
			IsError:    false,
		})
		return
	}

	if l.enableQueryLog {
		l.log("Query: %s", utils.TruncateRunesEllipsis(sql, 500))
	}
}
