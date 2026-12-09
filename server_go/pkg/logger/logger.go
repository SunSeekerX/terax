package logger

import (
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

// bizZone 日志时间戳显示用业务时区(不改服务器 TZ=UTC,数据仍按 UTC 处理,仅日志可读性)
var bizZone = time.FixedZone("UTC+8", 8*3600)

// InitBizTimezone 从配置的时区名初始化日志业务时区(启动时调用一次)
func InitBizTimezone(tzName string) {
	loc, err := time.LoadLocation(tzName)
	if err != nil {
		panic(fmt.Sprintf("logger: invalid biz_timezone %q: %v", tzName, err))
	}
	bizZone = loc
}

// bizTimeEncoder zap 时间编码器:UTC 时间转业务时区输出(含偏移,仍可被 ELK/Loki 解析)
func bizTimeEncoder(t time.Time, enc zapcore.PrimitiveArrayEncoder) {
	enc.AppendString(t.In(bizZone).Format("2006-01-02T15:04:05.000-07:00"))
}

// L 默认 no-op,Init 后换真实 logger
// DEC_20260727_121925 默认非 nil,防 Init 前打日志空指针
var L = zap.NewNop().Sugar()
var currentLevel = zap.NewAtomicLevelAt(zapcore.InfoLevel)

const DebugLevel = zapcore.DebugLevel

func IsDebugEnabled() bool { return currentLevel.Enabled(zapcore.DebugLevel) }

func Init(level string, env string) {
	zapLevel := parseLevel(level)
	currentLevel.SetLevel(zapLevel)
	SetDev(env != "production" && env != "")
	SetBodyLogMode(os.Getenv("TERAX_BODY_LOG"))

	var z *zap.Logger
	if env == "production" || env == "" {
		z = prodLogger(zapLevel)
	} else {
		z = devLogger(zapLevel)
	}
	L = z.Sugar()
	// bump 代次:让所有 LazyLogger 丢弃 Init 之前解析到的 no-op 缓存,下次打日志时重新解析成真实 logger
	loggerGen.Add(1)
}

// DEC_20260727_121925 缓存跟随全局 L 代次失效:Init() bump 代次,resolve 发现变了就重新解析,避免 no-op logger 被永久钉住
type LazyLogger struct {
	name  string
	inner atomic.Pointer[zap.SugaredLogger]
	gen   atomic.Uint64
	// noStack 是 inner 的"不采堆栈"变体,独立缓存(构造一次要走 Desugar+WithOptions+Sugar 三次分配,
	// 不能每条日志现算);代次同样跟随 loggerGen 失效,理由见 gen 字段上方注释
	noStack    atomic.Pointer[zap.SugaredLogger]
	noStackGen atomic.Uint64
}

// loggerGen 全局 logger 代次:Init() 每次 +1,使所有 LazyLogger 的缓存失效并重新解析.
// 从 1 起步(0 留给"尚未解析过"),这样 gen==0 的新 LazyLogger 一定会走解析
var loggerGen atomic.Uint64

func (l *LazyLogger) resolve() *zap.SugaredLogger {
	cur := loggerGen.Load()
	if cached := l.inner.Load(); cached != nil && l.gen.Load() == cur {
		return cached
	}
	// 并发下多个 goroutine 可能各 Named 一次并各自 Store:结果等价(同一个底层 core),无需加锁
	named := L.Named(l.name)
	l.inner.Store(named)
	l.gen.Store(cur)
	return named
}

func (l *LazyLogger) Info(args ...interface{})             { l.resolve().Info(args...) }
func (l *LazyLogger) Infof(t string, args ...interface{})  { l.resolve().Infof(t, args...) }
func (l *LazyLogger) Infow(msg string, kv ...interface{})  { l.resolve().Infow(msg, kv...) }
func (l *LazyLogger) Warn(args ...interface{})             { l.resolve().Warn(args...) }
func (l *LazyLogger) Warnf(t string, args ...interface{})  { l.resolve().Warnf(t, args...) }
func (l *LazyLogger) Warnw(msg string, kv ...interface{})  { l.resolve().Warnw(msg, kv...) }
func (l *LazyLogger) Error(args ...interface{})            { l.resolve().Error(args...) }
func (l *LazyLogger) Errorf(t string, args ...interface{}) { l.resolve().Errorf(t, args...) }
func (l *LazyLogger) Debugf(t string, args ...interface{}) { l.resolve().Debugf(t, args...) }
func (l *LazyLogger) Debug(args ...interface{})            { l.resolve().Debug(args...) }

func Named(name string) *LazyLogger {
	return &LazyLogger{name: name}
}

// ErrorNoStack 打 error 不附堆栈(access 等堆栈无价值场景)
// DEC_20260728_001241 真 bug/panic 仍走 Error() 留栈
func (l *LazyLogger) ErrorNoStack(args ...interface{}) { l.resolveNoStack().Error(args...) }

// resolveNoStack 与 resolve 同一份代次缓存语义,只是额外关掉堆栈采集
func (l *LazyLogger) resolveNoStack() *zap.SugaredLogger {
	cur := loggerGen.Load()
	if cached := l.noStack.Load(); cached != nil && l.noStackGen.Load() == cur {
		return cached
	}
	// FatalLevel+1 = 任何级别都不采栈(zap 无"关闭"选项,抬高阈值是官方惯用法)
	built := l.resolve().Desugar().WithOptions(zap.AddStacktrace(zapcore.FatalLevel + 1)).Sugar()
	l.noStack.Store(built)
	l.noStackGen.Store(cur)
	return built
}

func parseLevel(level string) zapcore.Level {
	switch level {
	case "debug":
		return zapcore.DebugLevel
	case "warn":
		return zapcore.WarnLevel
	case "error":
		return zapcore.ErrorLevel
	default:
		return zapcore.InfoLevel
	}
}

// devLogger: NestJS 风格彩色输出 + stdout/stderr 分流,并按需分级落盘 logs_dev/(对齐 NestJS dev:log)
func devLogger(level zapcore.Level) *zap.Logger {
	enc := newNestEncoder()

	// INFO 及以下 -> stdout
	stdoutCore := zapcore.NewCore(enc, zapcore.AddSync(os.Stdout),
		zap.LevelEnablerFunc(func(l zapcore.Level) bool { return l >= level && l < zapcore.WarnLevel }))

	// WARN 及以上 -> stderr
	stderrCore := zapcore.NewCore(enc, zapcore.AddSync(os.Stderr),
		zap.LevelEnablerFunc(func(l zapcore.Level) bool { return l >= zapcore.WarnLevel }))

	cores := []zapcore.Core{stdoutCore, stderrCore}
	cores = append(cores, devLogFileCores(enc, level)...)

	core := zapcore.NewTee(cores...)
	return zap.New(core, zap.AddStacktrace(zapcore.ErrorLevel))
}

// devLogFileCores 按需分级落盘:DEV_LOG=1 才开,每级别独占一个文件(logs_dev/{debug,info,warn,error}.log)
// cwd 为 server_go(air 运行 ./tmp/server.exe);同一次 air 会话热更新追加,重新 air 才截断,ANSI 剥离后写入
func devLogFileCores(enc zapcore.Encoder, minLevel zapcore.Level) []zapcore.Core {
	if v := os.Getenv("DEV_LOG"); v != "1" && v != "true" {
		return nil
	}
	if err := os.MkdirAll("logs_dev", 0777); err != nil {
		fmt.Fprintf(os.Stderr, "[dev_log] mkdir logs_dev failed: %v\n", err)
		return nil
	}
	stamp := time.Now().In(bizZone).Format("2006-01-02T15:04:05.000-07:00")
	// 同 PPID=同一 air 会话:热更新追加;重新 air / 换父进程才截断,方便对照热更前后日志
	truncate := shouldTruncateDevLogSession()
	openFlags := os.O_CREATE | os.O_WRONLY
	if truncate {
		openFlags |= os.O_TRUNC
	} else {
		openFlags |= os.O_APPEND
	}
	sessionTag := "session_start"
	if !truncate {
		sessionTag = "session_reload"
	}
	// error.log 收 error 及以上(含 fatal/panic),其余级别各自独占
	specs := []struct {
		file  string
		match func(zapcore.Level) bool
	}{
		{"logs_dev/debug.log", func(l zapcore.Level) bool { return l == zapcore.DebugLevel }},
		{"logs_dev/info.log", func(l zapcore.Level) bool { return l == zapcore.InfoLevel }},
		{"logs_dev/warn.log", func(l zapcore.Level) bool { return l == zapcore.WarnLevel }},
		{"logs_dev/error.log", func(l zapcore.Level) bool { return l >= zapcore.ErrorLevel }},
	}
	cores := make([]zapcore.Core, 0, len(specs))
	for _, spec := range specs {
		file, err := os.OpenFile(spec.file, openFlags, 0666)
		if err != nil {
			fmt.Fprintf(os.Stderr, "[dev_log] open %s failed: %v\n", spec.file, err)
			continue
		}
		file.WriteString("[dev_log] " + sessionTag + " " + stamp + "\n")
		match := spec.match
		enabler := zap.LevelEnablerFunc(func(l zapcore.Level) bool { return l >= minLevel && match(l) })
		cores = append(cores, zapcore.NewCore(enc, ansiStripSyncer{zapcore.AddSync(file)}, enabler))
	}
	return cores
}

// shouldTruncateDevLogSession 用父进程 PID 识别 air 会话:同 PPID 热更新追加,换父进程才截断
func shouldTruncateDevLogSession() bool {
	const marker = "logs_dev/.session_ppid"
	ppid := strconv.Itoa(os.Getppid())
	if data, err := os.ReadFile(marker); err == nil && strings.TrimSpace(string(data)) == ppid {
		return false
	}
	_ = os.WriteFile(marker, []byte(ppid+"\n"), 0666)
	return true
}

var ansiRe = regexp.MustCompile(`\x1b\[[0-9;]*m`)

// ansiStripSyncer 写入前剥离 ANSI 颜色码(zap 每条 entry 一次 Write,颜色序列不跨 Write 截断)
type ansiStripSyncer struct{ inner zapcore.WriteSyncer }

func (s ansiStripSyncer) Write(p []byte) (int, error) {
	if _, err := s.inner.Write(ansiRe.ReplaceAll(p, nil)); err != nil {
		return 0, err
	}
	return len(p), nil
}

func (s ansiStripSyncer) Sync() error { return s.inner.Sync() }

// prodLogger: JSON 格式,适配 ELK/Loki/Datadog + stdout/stderr 分流
func prodLogger(level zapcore.Level) *zap.Logger {
	enc := zapcore.EncoderConfig{
		TimeKey:       "ts",
		LevelKey:      "level",
		NameKey:       "logger",
		MessageKey:    "msg",
		StacktraceKey: "stacktrace",
		LineEnding:    zapcore.DefaultLineEnding,
		EncodeLevel:   zapcore.LowercaseLevelEncoder,
		EncodeTime:    bizTimeEncoder,
		EncodeCaller:  zapcore.ShortCallerEncoder,
	}

	jsonEnc := zapcore.NewJSONEncoder(enc)

	stdoutCore := zapcore.NewCore(jsonEnc, zapcore.AddSync(os.Stdout),
		zap.LevelEnablerFunc(func(l zapcore.Level) bool { return l >= level && l < zapcore.WarnLevel }))

	stderrCore := zapcore.NewCore(jsonEnc, zapcore.AddSync(os.Stderr),
		zap.LevelEnablerFunc(func(l zapcore.Level) bool { return l >= zapcore.WarnLevel }))

	core := zapcore.NewTee(stdoutCore, stderrCore)
	return zap.New(core, zap.AddCaller(), zap.AddStacktrace(zapcore.ErrorLevel))
}
