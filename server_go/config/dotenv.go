package config

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
)

var (
	dotEnvMu          sync.Mutex
	appliedDotEnvKeys = make(map[string]struct{})
)

// parseDotEnv 解析标准 .env 文件（忽略注释和空行，支持 export 前缀与单/双引号包裹）。
func parseDotEnv(content string) map[string]string {
	out := make(map[string]string)
	for _, rawLine := range strings.Split(content, "\n") {
		line := strings.TrimSpace(strings.TrimSuffix(rawLine, "\r"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "export ") {
			line = strings.TrimSpace(strings.TrimPrefix(line, "export "))
		}
		eq := strings.IndexByte(line, '=')
		if eq <= 0 {
			continue
		}
		key := strings.TrimSpace(line[:eq])
		val := strings.TrimSpace(line[eq+1:])
		if len(val) >= 2 && ((val[0] == '"' && val[len(val)-1] == '"') || (val[0] == '\'' && val[len(val)-1] == '\'')) {
			quote := val[0]
			val = val[1 : len(val)-1]
			if quote == '"' {
				val = strings.NewReplacer(`\n`, "\n", `\r`, "\r", `\t`, "\t", `\"`, `"`, `\\`, `\`).Replace(val)
			}
		} else if hashIdx := strings.Index(val, " #"); hashIdx >= 0 {
			val = strings.TrimSpace(val[:hashIdx])
		}
		if key != "" {
			out[key] = val
		}
	}
	return out
}

// loadDotEnvFiles 按优先级从低到高加载本地私有 .env 文件，绝不覆盖进程既有系统环境变量。
// 搜索目录从远到近（仓库根 ../../ -> 上级 .. -> 当前目录 .），同类文件越近优先级越高；
// 同目录下 `.env.<env>.local` 覆盖 `.env.local`。
// 仅加载已 gitignore 的 `.env.local` 与 `.env.<env>.local`，永不加载 `.env.example`。
func loadDotEnvFiles(env string) {
	dotEnvMu.Lock()
	defer dotEnvMu.Unlock()

	// 先清理上一次 Load() 注入的键，避免重复 Load()（如单测切换目录）残留旧值
	for k := range appliedDotEnvKeys {
		_ = os.Unsetenv(k)
	}
	appliedDotEnvKeys = make(map[string]struct{})

	searchDirs := []string{"../..", "..", "."}
	merged := make(map[string]string)
	seenPaths := make(map[string]struct{})

	applyFile := func(path string) {
		abs, err := filepath.Abs(path)
		if err != nil {
			abs = path
		}
		if _, dup := seenPaths[abs]; dup {
			return
		}
		seenPaths[abs] = struct{}{}
		raw, err := os.ReadFile(abs)
		if err != nil {
			return
		}
		for k, v := range parseDotEnv(string(raw)) {
			merged[k] = v
		}
	}

	// 1. 先加载通用 .env.local（远 -> 近）
	for _, dir := range searchDirs {
		applyFile(filepath.Join(dir, ".env.local"))
	}
	// 2. 再加载环境专属 .env.<env>.local（远 -> 近），优先级高于 .env.local
	if cleanEnv := strings.TrimSpace(env); cleanEnv != "" {
		for _, dir := range searchDirs {
			applyFile(filepath.Join(dir, ".env."+cleanEnv+".local"))
		}
	}

	for k, v := range merged {
		if v == "" {
			continue
		}
		if _, exists := os.LookupEnv(k); exists {
			// 真实系统环境变量优先级最高，绝不覆盖
			continue
		}
		if err := os.Setenv(k, v); err == nil {
			appliedDotEnvKeys[k] = struct{}{}
		}
	}
}
