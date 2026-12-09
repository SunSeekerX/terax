package catalog

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/logger"

	"terax_server/internal/core/canonical"
	"terax_server/internal/core/contract"
	"terax_server/internal/core/host"
	ingcontract "terax_server/internal/drivers/ingestors/contract"
)

// TERAX_CATALOG_TEST_DSN 必须指向专用临时库，表结构由受管验证入口从开发库复制。
func openCatalogMySQLFixture(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := os.Getenv("TERAX_CATALOG_TEST_DSN")
	if dsn == "" {
		t.Skip("dedicated MySQL fixture not configured")
	}
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	sqlDB.SetMaxOpenConns(4)
	var database string
	if err := db.Raw("SELECT DATABASE()").Scan(&database).Error; err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(database, "terax_catalog_validation_") {
		t.Fatalf("refuse non-fixture database %q", database)
	}
	return db
}

func TestCatalogSnapshotMySQLConcurrentMutation(t *testing.T) {
	db := openCatalogMySQLFixture(t)
	svc := NewService(db, host.NewEventBus())
	bundle := ingcontract.CanonicalSeedBundle{
		Chips:      []ingcontract.SeedChip{{Code: "SNAPSHOT_CPU", Category: "server_cpu", Vendor: "Fixture", Architecture: "Fixture", BaseSpecs: map[string]any{"cores": 8, "socket": "BGA"}}},
		Variants:   []ingcontract.SeedVariant{{ProductSlug: "snapshot_0000", Slug: "snapshot_variant", Kind: "variant", Brand: "Fixture", VariantName: "Fixture Variant", DeltaSpecs: map[string]any{"cores": 16}}},
		Benchmarks: []ingcontract.SeedBenchmark{{ProductSlug: "snapshot_1500", Suite: "fixture_score", Scenario: "default", Score: 111, Unit: "pts", Source: "fixture"}},
	}
	for i := 0; i < 2001; i++ {
		bundle.Products = append(bundle.Products, ingcontract.SeedProduct{Slug: fmt.Sprintf("snapshot_%04d", i), ChipCode: "SNAPSHOT_CPU", Category: "server_cpu", Brand: "Fixture", ModelName: fmt.Sprintf("CPU %d", i), TierScore: float64(3000 - i), Specs: map[string]any{"cores": 8, "socket": "BGA"}})
	}
	if _, err := svc.ImportSeedBundle(context.Background(), &bundle); err != nil {
		t.Fatal(err)
	}
	seen := map[string]contract.EffectiveHardwareItem{}
	mutated := false
	total, err := svc.ScanEffective(context.Background(), contract.CatalogFilter{Category: "server_cpu"}, func(batch []contract.EffectiveHardwareItem) error {
		for _, item := range batch {
			if _, dup := seen[item.Slug]; dup {
				return fmt.Errorf("duplicate %s", item.Slug)
			}
			seen[item.Slug] = item
		}
		if mutated {
			return nil
		}
		mutated = true
		// 通过另一条连接在第一页后提交更新；后续页和跑分必须继续读取旧版本。
		return db.Transaction(func(tx *gorm.DB) error {
			if err := tx.Model(&ProductModel{}).Where("slug = ?", "snapshot_1500").Update("spec_json", `{"cores":512,"socket":"BGA"}`).Error; err != nil {
				return err
			}
			if err := tx.Model(&BenchmarkModel{}).Where("suite = ?", "fixture_score").Update("score", 999).Error; err != nil {
				return err
			}
			if err := tx.Where("slug = ?", "snapshot_1600").Delete(&ProductModel{}).Error; err != nil {
				return err
			}
			newProduct := ProductModel{Slug: "snapshot_inserted", Category: "server_cpu", Brand: "Fixture", ModelName: "Inserted", TierScore: 99999, Status: "active", TagsJSON: "[]", RawExtrasJSON: "{}", SpecJSON: `{"cores":1024,"socket":"BGA"}`}
			if err := tx.Create(&newProduct).Error; err != nil {
				return err
			}
			v := VariantModel{ProductID: newProduct.ID, Slug: "snapshot_inserted_variant", Kind: "variant", Brand: "Fixture", VariantName: "Inserted Variant", TagsJSON: "[]", DeltaSpecJSON: `{"cores":2048}`, KnownPitfallsJSON: "[]", ThermalPadsJSON: "[]"}
			return tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&v).Error
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	if total != 2002 || len(seen) != 2002 {
		t.Fatalf("inconsistent count total=%d unique=%d", total, len(seen))
	}
	if _, ok := seen["snapshot_inserted"]; ok {
		t.Fatal("concurrent insert leaked into snapshot")
	}
	if _, ok := seen["snapshot_inserted_variant"]; ok {
		t.Fatal("concurrent variant leaked into snapshot")
	}
	if _, ok := seen["snapshot_1600"]; !ok {
		t.Fatal("concurrent delete removed snapshot row")
	}
	old := seen["snapshot_1500"]
	if canonical.Int(old.Specs, "cores") != 8 || len(old.Benchmarks) != 1 || old.Benchmarks[0].Score != 111 {
		t.Fatalf("new specs or benchmark leaked: %+v", old)
	}
	current, err := svc.GetEffectiveBySlug(context.Background(), "snapshot_1500")
	if err != nil || canonical.Int(current.Specs, "cores") != 512 || current.Benchmarks[0].Score != 999 {
		t.Fatalf("concurrent write was not committed: %+v %v", current, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	n, err := svc.ScanEffective(ctx, contract.CatalogFilter{Category: "server_cpu"}, func([]contract.EffectiveHardwareItem) error { cancel(); return nil })
	if n != 0 || !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation returned partial success: n=%d err=%v", n, err)
	}
	t.Logf("MySQL repeatable-read verified: %d unique old-version items; concurrent insert/update/delete and benchmark changes isolated", total)
}

func TestCatalogDeleteMySQLLocksEventIdentity(t *testing.T) {
	for _, kind := range []string{"product", "variant"} {
		t.Run(kind, func(t *testing.T) {
			db, writer := openCatalogMySQLFixture(t), openCatalogMySQLFixture(t)
			p := ProductModel{Slug: "identity_parent_" + kind, Category: "server_cpu", Brand: "Fixture", ModelName: "Locking Parent", Status: "active", TagsJSON: "[]", SpecJSON: `{"cores":8,"socket":"BGA"}`, RawExtrasJSON: "{}"}
			if err := writer.Create(&p).Error; err != nil {
				t.Fatal(err)
			}
			v := VariantModel{ProductID: p.ID, Slug: "identity_variant_" + kind, Kind: "variant", Brand: "Fixture", VariantName: "Locking Variant", TagsJSON: "[]", DeltaSpecJSON: "{}", KnownPitfallsJSON: "[]", ThermalPadsJSON: "[]"}
			if err := writer.Create(&v).Error; err != nil {
				t.Fatal(err)
			}
			defer func() {
				writer.Where("product_id = ?", p.ID).Delete(&VariantModel{})
				writer.Delete(&ProductModel{}, p.ID)
			}()
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			locked, release := make(chan struct{}), make(chan struct{})
			var releaseOnce sync.Once
			if err := db.Callback().Delete().Before("gorm:delete").Register("fixture_hold_identity", func(tx *gorm.DB) {
				close(locked)
				select {
				case <-release:
				case <-ctx.Done():
					tx.AddError(ctx.Err())
				}
			}); err != nil {
				t.Fatal(err)
			}
			defer db.Callback().Delete().Remove("fixture_hold_identity")
			events := make(chan contract.HardwareCatalogUpdatedEvent, 1)
			svc := NewService(db, host.NewEventBus())
			host.Subscribe(svc.events, func(_ context.Context, e contract.HardwareCatalogUpdatedEvent) { events <- e })
			deleted, changed := make(chan error, 1), make(chan error, 1)
			deleteJoined, changeJoined, changeStarted := false, false, false
			defer func() {
				releaseOnce.Do(func() { close(release) })
				cancel()
				if !deleteJoined {
					select {
					case <-deleted:
					case <-time.After(time.Second):
						t.Error("delete goroutine did not exit")
					}
				}
				if changeStarted && !changeJoined {
					select {
					case <-changed:
					case <-time.After(time.Second):
						t.Error("writer goroutine did not exit")
					}
				}
			}()
			go func() {
				if kind == "product" {
					deleted <- svc.DeleteProduct(ctx, p.ID)
				} else {
					deleted <- svc.DeleteVariant(ctx, v.ID)
				}
			}()
			select {
			case <-locked:
			case <-ctx.Done():
				t.Fatal("delete did not acquire identity locks")
			}
			changeStarted = true
			go func() {
				if kind == "product" {
					changed <- writer.WithContext(ctx).Model(&VariantModel{}).Where("id = ?", v.ID).Update("slug", v.Slug+"_renamed").Error
				} else {
					changed <- writer.WithContext(ctx).Model(&ProductModel{}).Where("id = ?", p.ID).Update("category", "laptop_cpu").Error
				}
			}()
			select {
			case err := <-changed:
				changeJoined = true
				t.Fatalf("identity changed before delete commit: %v", err)
			case <-time.After(120 * time.Millisecond):
			}
			releaseOnce.Do(func() { close(release) })
			select {
			case err := <-deleted:
				deleteJoined = true
				if err != nil {
					t.Fatal(err)
				}
			case <-ctx.Done():
				t.Fatal("delete timed out")
			}
			select {
			case err := <-changed:
				changeJoined = true
				if err != nil {
					t.Fatal(err)
				}
			case <-ctx.Done():
				t.Fatal("writer did not resume after commit")
			}
			select {
			case e := <-events:
				if e.Category != "server_cpu" {
					t.Fatalf("wrong category at commit: %+v", e)
				}
				want := []string{v.Slug}
				if kind == "product" {
					want = []string{p.Slug, v.Slug}
				}
				if strings.Join(e.Slugs, ",") != strings.Join(want, ",") {
					t.Fatalf("wrong slugs at commit: %+v", e)
				}
			case <-ctx.Done():
				t.Fatal("committed event missing")
			}
			t.Log("concurrent identity writer waited until delete commit and then resumed")
		})
	}
}
