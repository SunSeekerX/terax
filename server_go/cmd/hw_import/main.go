package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/klauspost/compress/zstd"

	"terax_server/config"
	"terax_server/internal/core/host"
	_ "terax_server/internal/drivers/categories/all"
	_ "terax_server/internal/drivers/ingestors/all"
	ingcontract "terax_server/internal/drivers/ingestors/contract"
	"terax_server/internal/modules/catalog"
	"terax_server/internal/modules/offline_sync"
	"terax_server/internal/shell"
	"terax_server/pkg/logger"
)

func main() {
	dir := flag.String("dir", "", "seed_json directory or sharded root directory (required)")
	dryRun := flag.Bool("dry-run", false, "validate seed bundle offline without MySQL connection")
	packOut := flag.String("pack-out", "", "validate and pack bundle into an embedded .json.zst seed archive (no MySQL required)")
	env := flag.String("env", "development", "config environment (used when importing to MySQL)")
	rebuildSnapshot := flag.Bool("rebuild-snapshot", false, "rebuild offline snapshot after import")
	snapshotOut := flag.String("snapshot-out", "", "optional snapshot output directory")
	snapshotNotes := flag.String("snapshot-notes", "hw_import rebuild", "snapshot release notes")
	flag.Parse()

	seedDir := strings.TrimSpace(*dir)
	if seedDir == "" {
		fmt.Fprintln(os.Stderr, "[terax hw_import] --dir is required")
		flag.Usage()
		os.Exit(1)
	}

	ing, ok := ingcontract.Get("seed_json")
	if !ok {
		fmt.Fprintln(os.Stderr, "[terax hw_import] seed_json ingestor not registered")
		os.Exit(1)
	}

	loadStart := time.Now()
	loadCtx, loadCancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer loadCancel()
	bundle, err := ing.Load(loadCtx, seedDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "[terax hw_import] load %s failed: %v\n", seedDir, err)
		os.Exit(1)
	}

	printBundleSummary(seedDir, bundle, time.Since(loadStart))

	if *dryRun || strings.TrimSpace(*packOut) != "" {
		valStart := time.Now()
		if err := catalog.ValidateSeedBundle(bundle); err != nil {
			fmt.Fprintf(os.Stderr, "[terax hw_import] validation FAILED: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("[terax hw_import] validation PASSED (%s)\n", time.Since(valStart).Round(time.Millisecond))
		if outPath := strings.TrimSpace(*packOut); outPath != "" {
			if err := packBundleZstd(bundle, outPath); err != nil {
				fmt.Fprintf(os.Stderr, "[terax hw_import] pack %s failed: %v\n", outPath, err)
				os.Exit(1)
			}
		}
		return
	}

	config.Load(*env)
	logger.InitBizTimezone(config.C.App.BizTimezone)
	logger.Init(config.C.Log.Level, config.C.App.Env)

	db, err := shell.OpenDB(config.C.DB)
	if err != nil {
		fmt.Fprintf(os.Stderr, "[terax hw_import] open mysql failed: %v\n", err)
		os.Exit(1)
	}
	if sqlDB, serr := db.DB(); serr == nil {
		defer sqlDB.Close()
	}

	h := host.New(db, nil, "", nil, nil)
	syncMod := offline_sync.New()
	if err := h.RegisterModules(catalog.New(), syncMod); err != nil {
		fmt.Fprintf(os.Stderr, "[terax hw_import] wire modules failed: %v\n", err)
		os.Exit(1)
	}
	catSvc, ok := host.UseService[*catalog.Service](h.Services)
	if !ok {
		fmt.Fprintln(os.Stderr, "[terax hw_import] catalog service missing from host")
		os.Exit(1)
	}

	impStart := time.Now()
	impCtx, impCancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer impCancel()
	counts, err := catSvc.ImportSeedBundle(impCtx, bundle)
	if err != nil {
		fmt.Fprintf(os.Stderr, "[terax hw_import] import failed: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("[terax hw_import] imported OK in %s (chips=%d products=%d variants=%d benchmarks=%d ai_models=%d games=%d sn_rules=%d)\n",
		time.Since(impStart).Round(time.Millisecond),
		counts["chips"], counts["products"], counts["variants"], counts["benchmarks"],
		counts["ai_models"], counts["games"], counts["sn_rules"])

	if *rebuildSnapshot {
		snapStart := time.Now()
		snapCtx, snapCancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer snapCancel()
		snap, err := syncMod.BuildSnapshot(snapCtx, *snapshotOut, *snapshotNotes)
		if err != nil {
			fmt.Fprintf(os.Stderr, "[terax hw_import] rebuild snapshot failed: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("[terax hw_import] snapshot built %s in %s (%d items, %d bytes, sha256=%s)\n",
			snap.Version, time.Since(snapStart).Round(time.Millisecond),
			snap.ItemCount, snap.SizeBytes, snap.SHA256[:12])
	}
}

func printBundleSummary(dir string, b *ingcontract.CanonicalSeedBundle, elapsed time.Duration) {
	byCat := make(map[string]int)
	for _, p := range b.Products {
		byCat[p.Category]++
	}
	cats := make([]string, 0, len(byCat))
	for k := range byCat {
		cats = append(cats, k)
	}
	sort.Strings(cats)

	catParts := make([]string, 0, len(cats))
	for _, k := range cats {
		catParts = append(catParts, fmt.Sprintf("%s=%d", k, byCat[k]))
	}
	fmt.Printf("[terax hw_import] loaded %s in %s: chips=%d products=%d variants=%d benchmarks=%d ai_models=%d games=%d sn_rules=%d\n",
		dir, elapsed.Round(time.Millisecond),
		len(b.Chips), len(b.Products), len(b.Variants), len(b.Benchmarks),
		len(b.AIModels), len(b.Games), len(b.SNRules))
	if len(catParts) > 0 {
		fmt.Printf("[terax hw_import] products by category: %s\n", strings.Join(catParts, ", "))
	}
}

func packBundleZstd(b *ingcontract.CanonicalSeedBundle, outPath string) error {
	start := time.Now()
	raw, err := json.Marshal(b)
	if err != nil {
		return err
	}
	enc, err := zstd.NewWriter(nil, zstd.WithEncoderLevel(zstd.SpeedBestCompression))
	if err != nil {
		return err
	}
	compressed := enc.EncodeAll(raw, make([]byte, 0, len(raw)/6))
	_ = enc.Close()
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(outPath, compressed, 0o644); err != nil {
		return err
	}
	fmt.Printf("[terax hw_import] packed %s in %s (raw=%d bytes -> zstd=%d bytes, ratio=%.1f%%)\n",
		outPath, time.Since(start).Round(time.Millisecond),
		len(raw), len(compressed), float64(len(compressed))*100.0/float64(len(raw)))
	return nil
}
