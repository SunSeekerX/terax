package terax_server

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const modulePrefix = "terax_server/"

var temporalFilePattern = regexp.MustCompile(`^(p\d+_|fix\d*_|audit\d*_|recheck\d*_|temp_)`)

// TestArchGuardFourLayerDAGAndZeroHorizontalModules 通过 Go AST 强制守卫四层同心圆单向依赖与零同层模块互引。
func TestArchGuardFourLayerDAGAndZeroHorizontalModules(t *testing.T) {
	fset := token.NewFileSet()
	err := filepath.Walk(".", func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			base := info.Name()
			if base == ".git" || base == "vendor" || base == "tmp" || base == "bin" || base == "logs_dev" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(info.Name(), ".go") || strings.HasSuffix(info.Name(), "_test.go") {
			return nil
		}
		rel := filepath.ToSlash(path)
		srcLayer, srcDomain := classifyLayer(rel)
		if srcLayer == "" {
			return nil
		}

		file, perr := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if perr != nil {
			t.Errorf("parse %s: %v", rel, perr)
			return nil
		}
		for _, imp := range file.Imports {
			impPath := strings.Trim(imp.Path.Value, `"`)
			if !strings.HasPrefix(impPath, modulePrefix) {
				continue
			}
			targetRel := strings.TrimPrefix(impPath, modulePrefix)
			dstLayer, dstDomain := classifyLayer(targetRel + "/dummy.go")

			// 1. 严禁 pkg/* 反向依赖 internal/*
			if srcLayer == "L0_pkg" && strings.HasPrefix(targetRel, "internal/") {
				t.Errorf("[L0->internal violation] %s imports %s", rel, impPath)
			}
			// 2. 严禁 L0 kit 依赖 L1/L2/L3/L4
			if srcLayer == "L0_kit" && (dstLayer == "L1" || dstLayer == "L2" || dstLayer == "L3" || dstLayer == "L4") {
				t.Errorf("[L0->upper violation] %s imports %s", rel, impPath)
			}
			// 3. 严禁 L1 core/base 依赖 L2/L3/L4
			if srcLayer == "L1" && (dstLayer == "L2" || dstLayer == "L3" || dstLayer == "L4") {
				t.Errorf("[L1->upper violation] %s imports %s", rel, impPath)
			}
			// 4. 严禁 L2 drivers 依赖 L3/L4
			if srcLayer == "L2" && (dstLayer == "L3" || dstLayer == "L4") {
				t.Errorf("[L2->upper violation] %s imports %s", rel, impPath)
			}
			// 5. 严禁 L3 modules/<A> 横向 import L3 modules/<B>
			if srcLayer == "L3" && dstLayer == "L3" && srcDomain != dstDomain {
				t.Errorf("[horizontal module violation] modules/%s (%s) imports modules/%s (%s)", srcDomain, rel, dstDomain, impPath)
			}
			// 6. 严禁 L3 modules 反向依赖 L4 shell
			if srcLayer == "L3" && dstLayer == "L4" {
				t.Errorf("[L3->L4 violation] %s imports %s", rel, impPath)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk failed: %v", err)
	}
}

// TestArchGuardPureCalculatorsZeroDBAndHTTP 守卫 L2 calculators 保持 100% 纯函数（零 gorm / gin / redis 依赖）。
func TestArchGuardPureCalculatorsZeroDBAndHTTP(t *testing.T) {
	fset := token.NewFileSet()
	calcRoot := filepath.Join("internal", "drivers", "calculators")
	_ = filepath.Walk(calcRoot, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || !strings.HasSuffix(info.Name(), ".go") || strings.HasSuffix(info.Name(), "_test.go") {
			return nil
		}
		file, perr := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if perr != nil {
			t.Errorf("parse %s: %v", path, perr)
			return nil
		}
		for _, imp := range file.Imports {
			p := strings.Trim(imp.Path.Value, `"`)
			if strings.Contains(p, "gin-gonic") || strings.Contains(p, "gorm.io") || strings.Contains(p, "go-redis") {
				t.Errorf("[pure calculator violation] %s must not import %s", path, p)
			}
		}
		return nil
	})
}

// TestArchGuardZeroTemporalPatchNames 严禁按迭代补丁轮次命名文件（p0_*/fix*/audit*/recheck*）。
func TestArchGuardZeroTemporalPatchNames(t *testing.T) {
	_ = filepath.Walk(".", func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || !strings.HasSuffix(info.Name(), ".go") {
			return nil
		}
		if temporalFilePattern.MatchString(strings.ToLower(info.Name())) {
			t.Errorf("[temporal patch name violation] forbidden filename: %s", path)
		}
		return nil
	})
}

// TestArchGuardThinShell 守卫 L4 internal/shell 保持极薄（< 1,500 原始行）。
func TestArchGuardThinShell(t *testing.T) {
	shellRoot := filepath.Join("internal", "shell")
	totalLines := 0
	_ = filepath.Walk(shellRoot, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || !strings.HasSuffix(info.Name(), ".go") || strings.HasSuffix(info.Name(), "_test.go") {
			return nil
		}
		b, rerr := os.ReadFile(path)
		if rerr != nil {
			return rerr
		}
		totalLines += len(strings.Split(string(b), "\n"))
		return nil
	})
	if totalLines > 1500 {
		t.Errorf("[thin shell violation] internal/shell has %d lines (limit 1500)", totalLines)
	}
}

func classifyLayer(rel string) (layer, domain string) {
	switch {
	case strings.HasPrefix(rel, "pkg/"):
		return "L0_pkg", ""
	case strings.HasPrefix(rel, "internal/kit/"):
		return "L0_kit", ""
	case strings.HasPrefix(rel, "internal/core/"), strings.HasPrefix(rel, "internal/base/"):
		return "L1", ""
	case strings.HasPrefix(rel, "internal/drivers/"):
		return "L2", ""
	case strings.HasPrefix(rel, "internal/modules/"):
		parts := strings.Split(rel, "/")
		if len(parts) >= 3 {
			return "L3", parts[2]
		}
		return "L3", ""
	case strings.HasPrefix(rel, "internal/shell/"):
		return "L4", ""
	default:
		return "", ""
	}
}
