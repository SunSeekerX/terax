package catalog

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"

	ingcontract "terax_server/internal/drivers/ingestors/contract"
)

func TestImportSeedBundleDeletesSelectedVariantBeforeReplacement(t *testing.T) {
	svc, mock, cleanup := newMockCatalogService(t)
	defer cleanup()
	bundle := &ingcontract.CanonicalSeedBundle{
		DeleteBenchmarks: []ingcontract.SeedBenchmarkDelete{{
			ProductSlug: "product", VariantSlug: "selected_variant", Suite: "suite", Scenario: " DEFAULT ", Source: " lab ",
		}},
		Benchmarks: []ingcontract.SeedBenchmark{{
			ProductSlug: "product", VariantSlug: "selected_variant", Suite: "suite", Scenario: "default", Source: "lab", Score: 123, Unit: "pts",
		}},
	}
	// 同一声明可重复导入；每次均只撤销选中的变体，然后写入修正记录。
	for i := 0; i < 2; i++ {
		mock.ExpectBegin()
		mock.ExpectQuery(regexp.QuoteMeta("SELECT `id`, `slug` FROM `terax_product` WHERE `slug` IN (?)")).
			WithArgs("product").WillReturnRows(sqlmock.NewRows([]string{"id", "slug"}).AddRow(11, "product"))
		mock.ExpectQuery(regexp.QuoteMeta("SELECT `id`, `product_id`, `slug` FROM `terax_variant` WHERE `slug` IN (?)")).
			WithArgs("selected_variant").WillReturnRows(sqlmock.NewRows([]string{"id", "product_id", "slug"}).AddRow(22, 11, "selected_variant"))
		mock.ExpectExec(regexp.QuoteMeta("DELETE FROM `terax_benchmark` WHERE (`product_id` = ? AND `suite` = ?) AND `variant_id` = ? AND LOWER(TRIM(`scenario`)) = ? AND BINARY TRIM(`source`) = ?")).
			WithArgs(11, "suite", 22, "default", "lab").WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectQuery(regexp.QuoteMeta("SELECT `id`, `slug` FROM `terax_variant` WHERE `slug` IN (?)")).
			WithArgs("selected_variant").WillReturnRows(sqlmock.NewRows([]string{"id", "slug"}).AddRow(22, "selected_variant"))
		mock.ExpectExec("INSERT INTO `terax_benchmark` .* ON DUPLICATE KEY UPDATE").WillReturnResult(sqlmock.NewResult(1, 1))
		mock.ExpectCommit()
		counts, err := svc.ImportSeedBundle(context.Background(), bundle)
		if err != nil {
			t.Fatal(err)
		}
		if counts["benchmarks_deleted"] != 1 || counts["benchmarks"] != 1 {
			t.Fatalf("unexpected replacement counts: %+v", counts)
		}
	}
}

func TestImportSeedBundleBenchmarkDeletionWildcardsAndRollback(t *testing.T) {
	for _, failDelete := range []bool{false, true} {
		t.Run(map[bool]string{false: "all_variants", true: "delete_failure"}[failDelete], func(t *testing.T) {
			svc, mock, cleanup := newMockCatalogService(t)
			defer cleanup()
			bundle := &ingcontract.CanonicalSeedBundle{DeleteBenchmarks: []ingcontract.SeedBenchmarkDelete{{ProductSlug: "product", Suite: "suite"}}}
			if failDelete {
				bundle.Benchmarks = []ingcontract.SeedBenchmark{{ProductSlug: "product", Suite: "suite", Score: 123, Unit: "pts"}}
			}
			mock.ExpectBegin()
			mock.ExpectQuery(regexp.QuoteMeta("SELECT `id`, `slug` FROM `terax_product` WHERE `slug` IN (?)")).
				WithArgs("product").WillReturnRows(sqlmock.NewRows([]string{"id", "slug"}).AddRow(11, "product"))
			deletion := mock.ExpectExec("^"+regexp.QuoteMeta("DELETE FROM `terax_benchmark` WHERE `product_id` = ? AND `suite` = ?")+"$").WithArgs(11, "suite")
			if failDelete {
				deletion.WillReturnError(errors.New("delete failed"))
				mock.ExpectRollback()
			} else {
				deletion.WillReturnResult(sqlmock.NewResult(0, 3))
				mock.ExpectCommit()
			}
			_, err := svc.ImportSeedBundle(context.Background(), bundle)
			if (err != nil) != failDelete {
				t.Fatalf("failDelete=%v: unexpected error %v", failDelete, err)
			}
		})
	}
}

func TestImportSeedBundleBenchmarkDeletionRejectsOtherProductVariant(t *testing.T) {
	svc, mock, cleanup := newMockCatalogService(t)
	defer cleanup()
	bundle := &ingcontract.CanonicalSeedBundle{DeleteBenchmarks: []ingcontract.SeedBenchmarkDelete{{ProductSlug: "product", VariantSlug: "other_variant", Suite: "suite"}}}
	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta("SELECT `id`, `slug` FROM `terax_product` WHERE `slug` IN (?)")).
		WithArgs("product").WillReturnRows(sqlmock.NewRows([]string{"id", "slug"}).AddRow(11, "product"))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT `id`, `product_id`, `slug` FROM `terax_variant` WHERE `slug` IN (?)")).
		WithArgs("other_variant").WillReturnRows(sqlmock.NewRows([]string{"id", "product_id", "slug"}).AddRow(22, 99, "other_variant"))
	mock.ExpectRollback()
	if _, err := svc.ImportSeedBundle(context.Background(), bundle); err == nil || !strings.Contains(err.Error(), "does not belong") {
		t.Fatalf("expected variant parent rejection before DELETE, got %v", err)
	}
}

func TestValidateSeedBundleBenchmarkDeletionReferencesAndLimits(t *testing.T) {
	cases := []struct {
		name string
		edit func(*ingcontract.SeedBenchmarkDelete)
	}{
		{"unknown_product", func(d *ingcontract.SeedBenchmarkDelete) { d.ProductSlug = "missing" }},
		{"unknown_variant", func(d *ingcontract.SeedBenchmarkDelete) { d.VariantSlug = "missing" }},
		{"wrong_parent", func(d *ingcontract.SeedBenchmarkDelete) { d.ProductSlug = "other" }},
		{"product_length", func(d *ingcontract.SeedBenchmarkDelete) { d.ProductSlug = strings.Repeat("p", 129) }},
		{"variant_length", func(d *ingcontract.SeedBenchmarkDelete) { d.VariantSlug = strings.Repeat("v", 129) }},
		{"empty_suite", func(d *ingcontract.SeedBenchmarkDelete) { d.Suite = "" }},
		{"suite_length", func(d *ingcontract.SeedBenchmarkDelete) { d.Suite = strings.Repeat("s", 65) }},
		{"scenario_length", func(d *ingcontract.SeedBenchmarkDelete) { d.Scenario = strings.Repeat("s", 65) }},
		{"source_length", func(d *ingcontract.SeedBenchmarkDelete) { d.Source = strings.Repeat("s", 65) }},
		{"blank_source", func(d *ingcontract.SeedBenchmarkDelete) { d.Source = " " }},
		{"blank_scenario", func(d *ingcontract.SeedBenchmarkDelete) { d.Scenario = " " }},
		{"reason_length", func(d *ingcontract.SeedBenchmarkDelete) { d.Reason = strings.Repeat("r", 513) }},
	}
	newBundle := func() *ingcontract.CanonicalSeedBundle {
		return &ingcontract.CanonicalSeedBundle{
			Products: []ingcontract.SeedProduct{
				{Slug: "product", Category: "desktop_cpu", Brand: "AMD", ModelName: "CPU", Specs: map[string]any{"cores": 8, "socket": "AM5"}},
				{Slug: "other", Category: "desktop_cpu", Brand: "AMD", ModelName: "Other CPU", Specs: map[string]any{"cores": 8, "socket": "AM5"}},
			},
			Variants:         []ingcontract.SeedVariant{{Slug: "variant", ProductSlug: "product", VariantName: "Variant"}},
			DeleteBenchmarks: []ingcontract.SeedBenchmarkDelete{{ProductSlug: "product", VariantSlug: "variant", Suite: "suite"}},
		}
	}
	if err := ValidateSeedBundle(newBundle()); err != nil {
		t.Fatalf("valid declaration rejected: %v", err)
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			bundle := newBundle()
			tc.edit(&bundle.DeleteBenchmarks[0])
			if err := ValidateSeedBundle(bundle); err == nil {
				t.Fatal("invalid deletion declaration accepted")
			}
		})
	}
}
