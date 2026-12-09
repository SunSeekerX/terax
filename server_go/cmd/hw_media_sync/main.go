package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/klauspost/compress/zstd"
	_ "golang.org/x/image/webp"
	"gorm.io/gorm"

	"terax_server/config"
	"terax_server/internal/core/host"
	_ "terax_server/internal/drivers/categories/all"
	ingcontract "terax_server/internal/drivers/ingestors/contract"
	"terax_server/internal/modules/catalog"
	"terax_server/internal/modules/offline_sync"
	"terax_server/internal/shell"
	"terax_server/pkg/logger"
	"terax_server/pkg/ossmedia"
)

type SeriesRule struct {
	Categories  []string `json:"categories,omitempty"`
	Brand       string   `json:"brand,omitempty"`
	BrandRegex  string   `json:"brandRegex,omitempty"`
	SeriesRegex string   `json:"seriesRegex,omitempty"`
	ModelRegex  string   `json:"modelRegex,omitempty"`
	Priority    int      `json:"priority,omitempty"` // 数值越大优先级越高（默认 50，精确系列 80，同品牌品类兜底 10）
}

type MediaEntry struct {
	ImageKey     string       `json:"imageKey"`
	SourceURL    string       `json:"sourceUrl"`
	FallbackURLs []string     `json:"fallbackUrls,omitempty"`
	License      string       `json:"license,omitempty"`
	ExactSlugs   []string     `json:"exactSlugs,omitempty"`
	SeriesRules  []SeriesRule `json:"seriesRules,omitempty"`
}

type MediaManifest struct {
	Shard   string       `json:"shard"`
	Entries []MediaEntry `json:"entries"`
}

type compiledRule struct {
	imageKey    string
	priority    int
	catSet      map[string]bool
	brandLower  string
	brandRe     *regexp.Regexp
	seriesRe    *regexp.Regexp
	modelRe     *regexp.Regexp
	specificity int
}

const botUA = "TeraXHardwareCatalogBot/1.0 (https://github.com/terax-project/terax; educational hardware encyclopedia)"

func main() {
	manifestsDir := flag.String("manifests", "", "directory containing *.json media manifests (required)")
	env := flag.String("env", "development", "config environment")
	workers := flag.Int("workers", 8, "concurrent download/upload workers")
	force := flag.Bool("force", false, "re-download and re-upload even if local webp exists")
	updateSeeds := flag.Bool("update-seeds", true, "backfill imageKey into migrations/seeds/*.json.zst")
	rebuildSnapshot := flag.Bool("rebuild-snapshot", true, "rebuild offline snapshot after DB update")
	flag.Parse()

	if strings.TrimSpace(*manifestsDir) == "" {
		fmt.Fprintln(os.Stderr, "[hw_media_sync] --manifests is required")
		os.Exit(1)
	}

	config.Load(*env)
	logger.InitBizTimezone(config.C.App.BizTimezone)
	logger.Init(config.C.Log.Level, config.C.App.Env)

	store, err := ossmedia.NewStore(ossmedia.Options{
		Driver:            config.C.Media.Driver,
		Endpoint:          config.C.Media.Endpoint,
		PublicBaseURL:     config.C.Media.PublicBaseURL,
		Bucket:            config.C.Media.Bucket,
		Region:            config.C.Media.Region,
		AccessKey:         config.C.Media.AccessKey,
		SecretKey:         config.C.Media.SecretKey,
		UseSSL:            config.C.Media.UseSSL,
		LocalDir:          config.C.Media.LocalDir,
		LocalPublicPrefix: config.C.Media.LocalPublicPrefix,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "[hw_media_sync] init ossmedia store failed: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("[hw_media_sync] media driver=%s publicBase=%s localDir=%s\n", store.Driver(), store.PublicBaseURL(), config.C.Media.LocalDir)

	if err := store.EnsurePublicBucket(context.Background()); err != nil {
		fmt.Fprintf(os.Stderr, "[hw_media_sync] warn: EnsurePublicBucket: %v\n", err)
	}

	entries, err := loadManifests(*manifestsDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "[hw_media_sync] load manifests failed: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("[hw_media_sync] loaded %d deduplicated media entries\n", len(entries))

	// 1. Concurrent download + validate + WebP transcode + RustFS/local upload
	readyKeys := syncMediaObjects(context.Background(), store, entries, *workers, *force)
	fmt.Printf("[hw_media_sync] ready WebP objects: %d / %d\n", len(readyKeys), len(entries))

	// 2. Compile exact map + priority-ordered series rules for ready keys only
	exactMap := make(map[string]string, len(readyKeys)*2)
	var rules []compiledRule

	// Existing local products/*.webp are also always valid
	if existingFiles, err := filepath.Glob(filepath.Join(config.C.Media.LocalDir, "products", "*.webp")); err == nil {
		for _, f := range existingFiles {
			if st, serr := os.Stat(f); serr == nil && st.Size() > 512 {
				readyKeys["products/"+filepath.Base(f)] = true
			}
		}
	}

	for _, e := range entries {
		key := normalizeKey(e.ImageKey)
		if !readyKeys[key] {
			continue
		}
		for _, sl := range e.ExactSlugs {
			sl = strings.TrimSpace(sl)
			if sl != "" {
				exactMap[sl] = key
			}
		}
		for _, r := range e.SeriesRules {
			cr := compiledRule{
				imageKey:   key,
				priority:   r.Priority,
				brandLower: strings.ToLower(strings.TrimSpace(r.Brand)),
			}
			if cr.priority == 0 {
				cr.priority = 50
			}
			if len(r.Categories) > 0 {
				cr.catSet = make(map[string]bool, len(r.Categories))
				for _, c := range r.Categories {
					cr.catSet[strings.TrimSpace(c)] = true
				}
				cr.specificity += 10
			}
			if cr.brandLower != "" {
				cr.specificity += 15
			}
			if strings.TrimSpace(r.BrandRegex) != "" {
				if re, rerr := regexp.Compile("(?i)" + r.BrandRegex); rerr == nil {
					cr.brandRe = re
					cr.specificity += 12
				}
			}
			if strings.TrimSpace(r.SeriesRegex) != "" {
				if re, rerr := regexp.Compile("(?i)" + r.SeriesRegex); rerr == nil {
					cr.seriesRe = re
					cr.specificity += 25
				}
			}
			if strings.TrimSpace(r.ModelRegex) != "" {
				if re, rerr := regexp.Compile("(?i)" + r.ModelRegex); rerr == nil {
					cr.modelRe = re
					cr.specificity += 30
				}
			}
			if cr.brandLower == "" && cr.brandRe == nil && cr.seriesRe == nil && cr.modelRe == nil && len(cr.catSet) == 0 {
				continue
			}
			rules = append(rules, cr)
		}
	}
	sort.SliceStable(rules, func(i, j int) bool {
		if rules[i].priority != rules[j].priority {
			return rules[i].priority > rules[j].priority
		}
		return rules[i].specificity > rules[j].specificity
	})
	fmt.Printf("[hw_media_sync] compiled %d exact slug mappings + %d series/family inheritance rules\n", len(exactMap), len(rules))

	// 3. Apply to live MySQL
	db, err := shell.OpenDB(config.C.DB)
	if err != nil {
		fmt.Fprintf(os.Stderr, "[hw_media_sync] open mysql failed: %v\n", err)
		os.Exit(1)
	}
	if sqlDB, serr := db.DB(); serr == nil {
		defer sqlDB.Close()
	}

	prodFinalKey, varFinalKey, err := applyToMySQL(db, exactMap, rules)
	if err != nil {
		fmt.Fprintf(os.Stderr, "[hw_media_sync] update mysql failed: %v\n", err)
		os.Exit(1)
	}

	// 4. Backfill seeds/*.json.zst
	if *updateSeeds {
		if err := backfillSeeds("migrations/seeds", prodFinalKey, varFinalKey); err != nil {
			fmt.Fprintf(os.Stderr, "[hw_media_sync] backfill seeds failed: %v\n", err)
			os.Exit(1)
		}
	}

	// 5. Rebuild offline snapshot
	if *rebuildSnapshot {
		h := host.New(db, nil, "", nil, nil)
		syncMod := offline_sync.New()
		if err := h.RegisterModules(catalog.New(), syncMod); err != nil {
			fmt.Fprintf(os.Stderr, "[hw_media_sync] wire snapshot modules failed: %v\n", err)
			os.Exit(1)
		}
		res, err := syncMod.BuildSnapshot(context.Background(), "", fmt.Sprintf("media sync (%d ready webp)", len(readyKeys)))
		if err != nil {
			fmt.Fprintf(os.Stderr, "[hw_media_sync] rebuild snapshot failed: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("[hw_media_sync] snapshot rebuilt: version=%s items=%d size=%d bytes\n", res.Version, res.ItemCount, res.SizeBytes)
	}

	printCoverageReport(db)
}

func normalizeKey(k string) string {
	k = strings.TrimSpace(strings.ReplaceAll(k, "\\", "/"))
	k = strings.TrimLeft(k, "/")
	if !strings.HasPrefix(k, "products/") {
		k = "products/" + k
	}
	if !strings.HasSuffix(strings.ToLower(k), ".webp") {
		k += ".webp"
	}
	return k
}

func loadManifests(dir string) ([]MediaEntry, error) {
	files, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	byKey := make(map[string]*MediaEntry)
	var order []string
	for _, f := range files {
		base := filepath.Base(f)
		if strings.HasPrefix(base, "targets_") {
			continue
		}
		raw, err := os.ReadFile(f)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", f, err)
		}
		var m MediaManifest
		if err := json.Unmarshal(raw, &m); err != nil {
			return nil, fmt.Errorf("parse %s: %w", f, err)
		}
		for _, e := range m.Entries {
			key := normalizeKey(e.ImageKey)
			if key == "products/.webp" {
				continue
			}
			e.ImageKey = key
			if existing, ok := byKey[key]; ok {
				if existing.SourceURL == "" && e.SourceURL != "" {
					existing.SourceURL = e.SourceURL
				}
				existing.FallbackURLs = append(existing.FallbackURLs, e.FallbackURLs...)
				existing.ExactSlugs = append(existing.ExactSlugs, e.ExactSlugs...)
				existing.SeriesRules = append(existing.SeriesRules, e.SeriesRules...)
			} else {
				cp := e
				byKey[key] = &cp
				order = append(order, key)
			}
		}
	}
	out := make([]MediaEntry, 0, len(order))
	for _, k := range order {
		out = append(out, *byKey[k])
	}
	return out, nil
}

func syncMediaObjects(ctx context.Context, store *ossmedia.Store, entries []MediaEntry, workers int, force bool) map[string]bool {
	if workers < 1 {
		workers = 4
	}
	if workers > 16 {
		workers = 16
	}
	client := &http.Client{Timeout: 25 * time.Second}
	ready := make(map[string]bool, len(entries))
	var mu sync.Mutex
	var okCnt, skipCnt, failCnt atomic.Int64

	ch := make(chan MediaEntry, len(entries))
	for _, e := range entries {
		ch <- e
	}
	close(ch)

	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for e := range ch {
				key := normalizeKey(e.ImageKey)
				localPath := filepath.Join(config.C.Media.LocalDir, filepath.FromSlash(key))
				if !force {
					if st, err := os.Stat(localPath); err == nil && st.Size() > 512 {
						// Still ensure it exists in RustFS if store is rustfs? PutWebP on existing bytes ensures remote sync too if needed,
						// skip only if no sourceUrl or assume local mirror synced. Better: if local exists and no force, trust existing mirror.
						mu.Lock()
						ready[key] = true
						mu.Unlock()
						skipCnt.Add(1)
						continue
					}
				}
				urls := make([]string, 0, 1+len(e.FallbackURLs))
				if strings.TrimSpace(e.SourceURL) != "" {
					urls = append(urls, strings.TrimSpace(e.SourceURL))
				}
				for _, u := range e.FallbackURLs {
					if strings.TrimSpace(u) != "" {
						urls = append(urls, strings.TrimSpace(u))
					}
				}
				if len(urls) == 0 {
					failCnt.Add(1)
					continue
				}
				var webpBytes []byte
				var lastErr error
				for _, u := range urls {
					raw, err := downloadImage(ctx, client, u)
					if err != nil {
						lastErr = err
						continue
					}
					wb, err := validateAndTranscode(raw)
					if err != nil {
						lastErr = err
						continue
					}
					webpBytes = wb
					break
				}
				if len(webpBytes) == 0 {
					failCnt.Add(1)
					fmt.Fprintf(os.Stderr, "[FAIL] %s: %v\n", key, lastErr)
					continue
				}
				if _, err := store.PutWebP(ctx, key, webpBytes); err != nil {
					failCnt.Add(1)
					fmt.Fprintf(os.Stderr, "[UPLOAD_FAIL] %s: %v\n", key, err)
					continue
				}
				mu.Lock()
				ready[key] = true
				mu.Unlock()
				okCnt.Add(1)
			}
		}()
	}
	wg.Wait()
	fmt.Printf("[hw_media_sync] download/upload summary: uploaded=%d skipped_cached=%d failed=%d\n", okCnt.Load(), skipCnt.Load(), failCnt.Load())
	return ready
}

func downloadImage(ctx context.Context, client *http.Client, rawURL string) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			time.Sleep(time.Duration(attempt) * 800 * time.Millisecond)
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", botUA)
		req.Header.Set("Accept", "image/webp,image/png,image/jpeg,*/*;q=0.8")
		resp, err := client.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
			resp.Body.Close()
			lastErr = fmt.Errorf("HTTP %d", resp.StatusCode)
			continue
		}
		if resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
		}
		ct := strings.ToLower(resp.Header.Get("Content-Type"))
		if strings.Contains(ct, "text/html") || strings.Contains(ct, "image/svg") {
			resp.Body.Close()
			return nil, fmt.Errorf("rejected content-type %q", ct)
		}
		data, err := io.ReadAll(io.LimitReader(resp.Body, 20<<20))
		resp.Body.Close()
		if err != nil {
			lastErr = err
			continue
		}
		if len(data) < 1024 {
			return nil, fmt.Errorf("payload too small (%d bytes)", len(data))
		}
		return data, nil
	}
	return nil, lastErr
}

func validateAndTranscode(raw []byte) ([]byte, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("decode config: %w", err)
	}
	if cfg.Width < 220 || cfg.Height < 140 {
		return nil, fmt.Errorf("too small (%dx%d)", cfg.Width, cfg.Height)
	}
	aspect := float64(cfg.Width) / float64(cfg.Height)
	if aspect < 0.25 || aspect > 4.5 {
		return nil, fmt.Errorf("extreme aspect %.2f (%dx%d)", aspect, cfg.Width, cfg.Height)
	}
	return ossmedia.TranscodeToWebP(raw, 960, 84)
}

func (r compiledRule) matches(cat, brand, series, modelName, slug string) bool {
	if len(r.catSet) > 0 && !r.catSet[cat] {
		return false
	}
	lb := strings.ToLower(strings.TrimSpace(brand))
	if r.brandLower != "" && lb != r.brandLower && !strings.Contains(lb, r.brandLower) {
		return false
	}
	if r.brandRe != nil && !r.brandRe.MatchString(brand) {
		return false
	}
	if r.seriesRe != nil && !r.seriesRe.MatchString(series+" "+modelName) {
		return false
	}
	if r.modelRe != nil && !r.modelRe.MatchString(modelName+" "+slug+" "+series) {
		return false
	}
	return true
}

func applyToMySQL(db *gorm.DB, exactMap map[string]string, rules []compiledRule) (map[string]string, map[string]string, error) {
	type prodRow struct {
		ID        uint64 `gorm:"column:id"`
		Slug      string `gorm:"column:slug"`
		Category  string `gorm:"column:category"`
		Brand     string `gorm:"column:brand"`
		Series    string `gorm:"column:series"`
		ModelName string `gorm:"column:model_name"`
		ImageKey  string `gorm:"column:image_key"`
	}
	var prods []prodRow
	if err := db.Table("terax_product").
		Select("id, slug, category, brand, series, model_name, image_key").
		Find(&prods).Error; err != nil {
		return nil, nil, err
	}

	prodFinal := make(map[string]string, len(prods))
	prodUpdates := make(map[string][]uint64)
	exactHits, ruleHits, keptExisting := 0, 0, 0

	for _, p := range prods {
		if key, ok := exactMap[p.Slug]; ok {
			prodFinal[p.Slug] = key
			if p.ImageKey != key {
				prodUpdates[key] = append(prodUpdates[key], p.ID)
			}
			exactHits++
			continue
		}
		if strings.TrimSpace(p.ImageKey) != "" {
			prodFinal[p.Slug] = p.ImageKey
			keptExisting++
			continue
		}
		for _, r := range rules {
			if r.matches(p.Category, p.Brand, p.Series, p.ModelName, p.Slug) {
				prodFinal[p.Slug] = r.imageKey
				prodUpdates[r.imageKey] = append(prodUpdates[r.imageKey], p.ID)
				ruleHits++
				break
			}
		}
	}

	type varRow struct {
		ID       uint64 `gorm:"column:id"`
		Slug     string `gorm:"column:slug"`
		ImageKey string `gorm:"column:image_key"`
	}
	var vars []varRow
	if err := db.Table("terax_variant").Select("id, slug, image_key").Find(&vars).Error; err != nil {
		return nil, nil, err
	}
	varFinal := make(map[string]string, len(vars))
	varUpdates := make(map[string][]uint64)
	varExactHits := 0
	for _, v := range vars {
		if key, ok := exactMap[v.Slug]; ok {
			varFinal[v.Slug] = key
			if v.ImageKey != key {
				varUpdates[key] = append(varUpdates[key], v.ID)
			}
			varExactHits++
		} else if strings.TrimSpace(v.ImageKey) != "" {
			varFinal[v.Slug] = v.ImageKey
		}
	}

	fmt.Printf("[hw_media_sync] MySQL plan: exact_products=%d kept_existing=%d series_inherited=%d exact_variants=%d\n",
		exactHits, keptExisting, ruleHits, varExactHits)

	err := db.Transaction(func(tx *gorm.DB) error {
		for key, ids := range prodUpdates {
			for start := 0; start < len(ids); start += 500 {
				end := start + 500
				if end > len(ids) {
					end = len(ids)
				}
				if err := tx.Table("terax_product").Where("id IN ?", ids[start:end]).Update("image_key", key).Error; err != nil {
					return err
				}
			}
		}
		for key, ids := range varUpdates {
			for start := 0; start < len(ids); start += 500 {
				end := start + 500
				if end > len(ids) {
					end = len(ids)
				}
				if err := tx.Table("terax_variant").Where("id IN ?", ids[start:end]).Update("image_key", key).Error; err != nil {
					return err
				}
			}
		}
		return nil
	})
	return prodFinal, varFinal, err
}

func backfillSeeds(seedsDir string, prodFinal, varFinal map[string]string) error {
	files, err := filepath.Glob(filepath.Join(seedsDir, "*.json.zst"))
	if err != nil {
		return err
	}
	sort.Strings(files)
	dec, err := zstd.NewReader(nil)
	if err != nil {
		return err
	}
	defer dec.Close()
	enc, err := zstd.NewWriter(nil, zstd.WithEncoderLevel(zstd.SpeedBetterCompression))
	if err != nil {
		return err
	}
	defer enc.Close()

	for _, f := range files {
		rawZst, err := os.ReadFile(f)
		if err != nil {
			return err
		}
		rawJSON, err := dec.DecodeAll(rawZst, nil)
		if err != nil {
			return err
		}
		var bundle ingcontract.CanonicalSeedBundle
		if err := json.Unmarshal(rawJSON, &bundle); err != nil {
			return err
		}
		changed := 0
		for i := range bundle.Products {
			if k := prodFinal[bundle.Products[i].Slug]; k != "" && bundle.Products[i].ImageKey != k {
				bundle.Products[i].ImageKey = k
				changed++
			}
		}
		for i := range bundle.Variants {
			if k := varFinal[bundle.Variants[i].Slug]; k != "" && bundle.Variants[i].ImageKey != k {
				bundle.Variants[i].ImageKey = k
				changed++
			}
		}
		if changed == 0 {
			continue
		}
		if err := catalog.ValidateSeedBundle(&bundle); err != nil {
			return fmt.Errorf("validate %s: %w", f, err)
		}
		outJSON, err := json.Marshal(&bundle)
		if err != nil {
			return err
		}
		if err := os.WriteFile(f, enc.EncodeAll(outJSON, nil), 0o666); err != nil {
			return err
		}
		fmt.Printf("[hw_media_sync] backfilled %s (%d image keys updated)\n", filepath.Base(f), changed)
	}
	return nil
}

func printCoverageReport(db *gorm.DB) {
	type statRow struct {
		Category string `gorm:"column:category"`
		Total    int64  `gorm:"column:total"`
		HasImg   int64  `gorm:"column:has_img"`
		Distinct int64  `gorm:"column:distinct_imgs"`
	}
	var rows []statRow
	_ = db.Table("terax_product").
		Select("category, COUNT(*) AS total, SUM(CASE WHEN image_key <> '' THEN 1 ELSE 0 END) AS has_img, COUNT(DISTINCT NULLIF(image_key, '')) AS distinct_imgs").
		Group("category").
		Order("total DESC").
		Scan(&rows).Error
	var sumTotal, sumHas int64
	fmt.Println("=== IMAGE COVERAGE REPORT (TERAX PRODUCTS) ===")
	for _, r := range rows {
		sumTotal += r.Total
		sumHas += r.HasImg
		pct := 0.0
		if r.Total > 0 {
			pct = float64(r.HasImg) * 100 / float64(r.Total)
		}
		fmt.Printf("  %-18s : %5d / %5d (%5.1f%%) | %d unique webp\n", r.Category, r.HasImg, r.Total, pct, r.Distinct)
	}
	pctAll := 0.0
	if sumTotal > 0 {
		pctAll = float64(sumHas) * 100 / float64(sumTotal)
	}
	fmt.Printf("  %-18s : %5d / %5d (%5.1f%%)\n", "TOTAL", sumHas, sumTotal, pctAll)
}
