package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"terax_server/config"
	"terax_server/internal/core/dbmigrate"
	"terax_server/internal/core/host"
	_ "terax_server/internal/drivers/categories/all"
	ingcontract "terax_server/internal/drivers/ingestors/contract"
	"terax_server/internal/modules/catalog"
	"terax_server/internal/modules/offline_sync"
	"terax_server/internal/shell"
	"terax_server/pkg/logger"
)

type loadedSeed struct {
	path   string
	name   string
	bundle ingcontract.CanonicalSeedBundle
}

func main() {
	seedsDir := flag.String("seeds-dir", "migrations/seeds", "directory containing embedded *.json.zst seed bundles")
	baselineSQL := flag.String("baseline-sql", "migrations/mysql/003_terax_seed_init.sql", "path to curated SQL baseline to protect official CNY prices and curated scores")
	patchDir := flag.String("patch-dir", "", "optional directory containing *.json or *.json.zst enrichment patch files")
	strictPatches := flag.Bool("strict-patches", true, "fail loudly if any patch references a nonexistent chip/product/benchmark slug")
	dumpDir := flag.String("dump-json", "", "optional directory to dump decompressed seed bundles as plain JSON for extractors")
	applyHygiene := flag.Bool("apply-hygiene", true, "run deterministic Phase 2 hygiene and internal zero-network backfill")
	updateSeeds := flag.Bool("update-seeds", false, "atomically write cleaned & enriched bundles back to migrations/seeds/*.json.zst")
	applyDB := flag.Bool("apply-db", false, "sync cleaned & enriched bundles into MySQL and update schema_migrations seed checksums")
	rebuildSnapshot := flag.Bool("rebuild-snapshot", false, "rebuild offline snapshot after DB sync")
	snapshotNotes := flag.String("snapshot-notes", "hw_enrich full professional catalog hygiene & enrichment", "offline snapshot release notes")
	env := flag.String("env", "development", "config environment when --apply-db is set")
	flag.Parse()

	start := time.Now()
	store, err := openSeedStore(*seedsDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "[hw_enrich] open seed store failed: %v\n", err)
		os.Exit(1)
	}
	defer store.Close()
	seeds, err := store.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "[hw_enrich] load seeds failed: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("[hw_enrich] loaded %d seed bundles from %s in %s\n", len(seeds), *seedsDir, time.Since(start).Round(time.Millisecond))

	baseline, err := loadSQLBaselineScalars(*baselineSQL)
	if err != nil {
		fmt.Fprintf(os.Stderr, "[hw_enrich] load baseline SQL %s failed: %v\n", *baselineSQL, err)
		os.Exit(1)
	}
	if len(baseline) > 0 {
		fmt.Printf("[hw_enrich] loaded %d curated SQL baseline scalar guards from %s\n", len(baseline), *baselineSQL)
	}

	// 1. 首次清洗（含基线国行定价/精选天梯分保护）
	if *applyHygiene {
		hStats := runHygieneAndBackfill(seeds, baseline)
		hStats.Print()
	}

	// 2. 合并全量富化补丁（默认严格校验目标存在，零静默丢补丁）
	if dir := strings.TrimSpace(*patchDir); dir != "" {
		pStats, perr := applyPatchDirectory(seeds, dir, *strictPatches)
		if perr != nil {
			fmt.Fprintf(os.Stderr, "[hw_enrich] apply patches from %s failed: %v\n", dir, perr)
			os.Exit(1)
		}
		pStats.Print()
	}

	// 3. 补丁后置一致性收口（重算补采后 113 台显示器派生分、新增跑分 CPU/SoC 天梯分、清理空占位符与归档孤儿）
	if *applyHygiene {
		postStats := runHygieneAndBackfill(seeds, baseline)
		postStats.Print()
	}

	// 写前离线全量校验（零跨包唯一键冲突 + 18 品类驱动 ValidateSpec 全通过）
	if err := validateAllSeeds(seeds); err != nil {
		fmt.Fprintf(os.Stderr, "[hw_enrich] validation FAILED: %v\n", err)
		os.Exit(1)
	}
	fmt.Println("[hw_enrich] cross-seed uniqueness & ValidateSeedBundle PASSED")

	if dir := strings.TrimSpace(*dumpDir); dir != "" {
		if err := os.MkdirAll(dir, 0o777); err != nil {
			fmt.Fprintf(os.Stderr, "[hw_enrich] mkdir dump-json failed: %v\n", err)
			os.Exit(1)
		}
		for _, s := range seeds {
			outName := strings.TrimSuffix(s.name, ".zst")
			rawJSON, err := json.Marshal(&s.bundle)
			if err != nil {
				fmt.Fprintf(os.Stderr, "[hw_enrich] marshal dump %s: %v\n", outName, err)
				os.Exit(1)
			}
			if err := os.WriteFile(filepath.Join(dir, outName), rawJSON, 0o666); err != nil {
				fmt.Fprintf(os.Stderr, "[hw_enrich] write dump %s: %v\n", outName, err)
				os.Exit(1)
			}
		}
		fmt.Printf("[hw_enrich] dumped %d plain JSON bundles to %s\n", len(seeds), dir)
	}

	checksums := make(map[string]string, len(seeds))
	if *updateSeeds {
		if err := store.Write(seeds, checksums); err != nil {
			fmt.Fprintf(os.Stderr, "[hw_enrich] atomic write seeds failed: %v\n", err)
			os.Exit(1)
		}
	}

	if *applyDB {
		if err := syncSeedsToDB(*env, seeds, checksums, *rebuildSnapshot, *snapshotNotes); err != nil {
			fmt.Fprintf(os.Stderr, "[hw_enrich] sync to DB failed: %v\n", err)
			os.Exit(1)
		}
	}

	fmt.Printf("[hw_enrich] completed cleanly in %s\n", time.Since(start).Round(time.Millisecond))
}

func validateAllSeeds(seeds []*loadedSeed) error {
	chipOwner := make(map[string]string)
	prodOwner := make(map[string]string)
	varOwner := make(map[string]string)
	for _, s := range seeds {
		if err := catalog.ValidateSeedBundle(&s.bundle); err != nil {
			return fmt.Errorf("%s: %w", s.name, err)
		}
		for _, c := range s.bundle.Chips {
			if prev, dup := chipOwner[c.Code]; dup {
				return fmt.Errorf("duplicate chip.code %q in %s and %s", c.Code, prev, s.name)
			}
			chipOwner[c.Code] = s.name
		}
		for _, p := range s.bundle.Products {
			if prev, dup := prodOwner[p.Slug]; dup {
				return fmt.Errorf("duplicate product.slug %q in %s and %s", p.Slug, prev, s.name)
			}
			prodOwner[p.Slug] = s.name
		}
		for _, v := range s.bundle.Variants {
			if prev, dup := varOwner[v.Slug]; dup {
				return fmt.Errorf("duplicate variant.slug %q in %s and %s", v.Slug, prev, s.name)
			}
			varOwner[v.Slug] = s.name
		}
	}
	for vSlug, vFile := range varOwner {
		if pFile, dup := prodOwner[vSlug]; dup {
			return fmt.Errorf("variant/product slug collision %q in %s and %s", vSlug, vFile, pFile)
		}
	}
	return nil
}

func syncSeedsToDB(env string, seeds []*loadedSeed, checksums map[string]string, rebuildSnapshot bool, snapshotNotes string) error {
	config.Load(env)
	logger.InitBizTimezone(config.C.App.BizTimezone)
	logger.Init(config.C.Log.Level, config.C.App.Env)

	db, err := shell.OpenDB(config.C.DB)
	if err != nil {
		return fmt.Errorf("open mysql: %w", err)
	}
	sqlDB, serr := db.DB()
	if serr != nil {
		return fmt.Errorf("get sql db: %w", serr)
	}
	defer sqlDB.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()

	// 先执行 MySQL 前向迁移与历史迁移 SHA-256 校验，确保与服务端启动守卫 100% 同路径零偏差
	migDB, err := shell.OpenMigrationSQLDB(config.C.DB)
	if err != nil {
		return fmt.Errorf("open mysql migration db: %w", err)
	}
	err = dbmigrate.ApplyMySQL(ctx, migDB)
	_ = migDB.Close()
	if err != nil {
		return fmt.Errorf("apply mysql migrations: %w", err)
	}

	h := host.New(db, nil, "", nil, nil)
	syncMod := offline_sync.New()
	if err := h.RegisterModules(catalog.New(), syncMod); err != nil {
		return fmt.Errorf("register modules: %w", err)
	}
	catSvc, ok := host.UseService[*catalog.Service](h.Services)
	if !ok {
		return fmt.Errorf("catalog service missing")
	}

	for _, s := range seeds {
		t0 := time.Now()
		counts, err := catSvc.ImportSeedBundle(ctx, &s.bundle)
		if err != nil {
			return fmt.Errorf("import %s: %w", s.name, err)
		}
		if sum := checksums[s.name]; sum != "" {
			if err := db.WithContext(ctx).Exec(
				"REPLACE INTO `schema_migrations` (`target`,`version`,`checksum`,`status`,`applied_at`) VALUES ('seed', ?, ?, 'applied', UTC_TIMESTAMP())",
				s.name, sum,
			).Error; err != nil {
				return fmt.Errorf("update schema_migrations %s: %w", s.name, err)
			}
		}
		fmt.Printf("[hw_enrich] synced %s to MySQL in %s (chips=%d products=%d variants=%d benchmarks=%d)\n",
			s.name, time.Since(t0).Round(time.Millisecond),
			counts["chips"], counts["products"], counts["variants"], counts["benchmarks"])
	}

	// 对仅存在于 SQL 基线（不在压缩种子内）的归档名单条目（如 honeywell_ptm7950_pad）一并同步软归档
	if len(archiveProductSlugs) > 0 {
		slugs := make([]string, 0, len(archiveProductSlugs))
		for sl := range archiveProductSlugs {
			slugs = append(slugs, sl)
		}
		if res := db.WithContext(ctx).Table("terax_product").
			Where("`slug` IN ? AND `status` != 'archived'", slugs).
			Update("status", "archived"); res.Error != nil {
			return fmt.Errorf("archive sql-only products: %w", res.Error)
		} else if res.RowsAffected > 0 {
			fmt.Printf("[hw_enrich] archived %d SQL-baseline products matching governance list\n", res.RowsAffected)
		}
	}

	// 清理已归档重复父产品残留的冗余跑分（保留全部真实活跃产品的不良表现跑分，绝不按数值阈值删除实测）
	if res := db.WithContext(ctx).Exec("DELETE b FROM `terax_benchmark` b INNER JOIN `terax_product` p ON b.product_id = p.id WHERE p.status = 'archived'"); res.Error != nil {
		return fmt.Errorf("clean archived product benchmarks: %w", res.Error)
	} else if res.RowsAffected > 0 {
		fmt.Printf("[hw_enrich] deleted %d redundant benchmark rows attached to archived products\n", res.RowsAffected)
	}

	if rebuildSnapshot {
		snapStart := time.Now()
		snap, err := syncMod.BuildSnapshot(ctx, "", snapshotNotes)
		if err != nil {
			return fmt.Errorf("rebuild snapshot: %w", err)
		}
		fmt.Printf("[hw_enrich] snapshot built %s in %s (%d items, %d bytes, sha256=%s)\n",
			snap.Version, time.Since(snapStart).Round(time.Millisecond),
			snap.ItemCount, snap.SizeBytes, snap.SHA256[:12])
	}
	return nil
}
