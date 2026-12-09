package catalog

import (
	"context"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"

	ingcontract "terax_server/internal/drivers/ingestors/contract"
)

func TestImportSeedBundlePreservesIndependentSourcesAndFullScenario(t *testing.T) {
	svc, mock, cleanup := newMockCatalogService(t)
	defer cleanup()
	bundle := &ingcontract.CanonicalSeedBundle{}
	for i, source := range []string{"评测甲", "评测乙", "LAB", "lab", ""} {
		bundle.Benchmarks = append(bundle.Benchmarks, ingcontract.SeedBenchmark{ProductSlug: "product", Suite: "suite", Scenario: strings.Repeat("场", 64), Source: source, Score: float64(i + 1), Unit: "pts"})
	}
	mock.ExpectBegin()
	mock.ExpectQuery("SELECT `id`, `slug` FROM `terax_product`").WithArgs("product").WillReturnRows(sqlmock.NewRows([]string{"id", "slug"}).AddRow(11, "product"))
	mock.ExpectExec("INSERT INTO `terax_benchmark` .* ON DUPLICATE KEY UPDATE").WillReturnResult(sqlmock.NewResult(1, 5))
	mock.ExpectCommit()
	counts, err := svc.ImportSeedBundle(context.Background(), bundle)
	if err != nil {
		t.Fatal(err)
	}
	if counts["benchmarks"] != 5 {
		t.Fatalf("different sources collapsed: %+v", counts)
	}
}
