package catalog

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"

	"terax_server/internal/core/canonical"
	"terax_server/internal/core/contract"
)

const snapshotBaseQuery = "SELECT `id` AS `product_id` FROM `terax_product` WHERE `status` = \\? AND `category` = \\? AND `id` > \\? ORDER BY `id` ASC LIMIT \\?"
const snapshotVariantQuery = "SELECT p.`id` AS `product_id`, v.`id` AS `variant_id` FROM terax_variant v INNER JOIN `terax_product` p ON p.`id` = v.`product_id` WHERE p.`status` = \\? AND p.`category` = \\? AND v.`id` > \\? ORDER BY v.`id` ASC LIMIT \\?"

func snapshotProductRows() *sqlmock.Rows {
	return sqlmock.NewRows([]string{"id", "slug", "category", "brand", "model_name", "status", "tier_score", "tdp_watts", "spec_json", "raw_extras_json"}).
		AddRow(11, "base_cpu", "server_cpu", "Fixture", "CPU", "active", 10, 20, `{"cores":8,"socket":"BGA"}`, `{}`)
}

func expectSnapshotBaseHydration(mock sqlmock.Sqlmock) {
	mock.ExpectQuery("SELECT \\* FROM `terax_product` WHERE `id` IN \\(\\?\\)").WithArgs(uint64(11)).WillReturnRows(snapshotProductRows())
	mock.ExpectQuery("SELECT \\* FROM `terax_benchmark` WHERE `product_id` IN \\(\\?\\) AND `variant_id` = 0").WithArgs(uint64(11)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "product_id", "variant_id", "suite", "scenario", "score", "source"}).AddRow(1, 11, 0, "fixture", "single", 5, "fixture"))
}

func TestCatalogSnapshotScansBasesAndVariantsInOneTransaction(t *testing.T) {
	svc, mock, cleanup := newMockCatalogService(t)
	defer cleanup()
	mock.ExpectBegin()
	mock.ExpectQuery(snapshotBaseQuery).WithArgs("active", "server_cpu", uint64(0), catalogSnapshotBatchSize).
		WillReturnRows(sqlmock.NewRows([]string{"product_id"}).AddRow(11))
	expectSnapshotBaseHydration(mock)
	mock.ExpectQuery(snapshotVariantQuery).WithArgs("active", "server_cpu", uint64(0), catalogSnapshotBatchSize).
		WillReturnRows(sqlmock.NewRows([]string{"product_id", "variant_id"}).AddRow(11, 22))
	mock.ExpectQuery("SELECT \\* FROM `terax_product` WHERE `id` IN \\(\\?\\)").WithArgs(uint64(11)).WillReturnRows(snapshotProductRows())
	mock.ExpectQuery("SELECT \\* FROM `terax_variant` WHERE `id` IN \\(\\?\\)").WithArgs(uint64(22)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "product_id", "slug", "variant_name", "kind", "delta_spec_json"}).AddRow(22, 11, "variant_cpu", "Variant CPU", "variant", `{"cores":16}`))
	mock.ExpectQuery("SELECT \\* FROM `terax_benchmark` WHERE `product_id` IN \\(\\?\\) AND \\(`variant_id` = 0 OR `variant_id` IN \\(\\?\\)\\)").WithArgs(uint64(11), uint64(22)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "product_id", "variant_id", "suite", "scenario", "score", "source"}).
			AddRow(1, 11, 0, "fixture", "single", 5, "fixture").AddRow(2, 11, 22, "variant_fixture", "single", 8, "fixture"))
	mock.ExpectCommit()
	var seen []contract.EffectiveHardwareItem
	total, err := svc.ScanEffective(context.Background(), contract.CatalogFilter{Category: "server_cpu", Page: 99, PageSize: 1, SortBy: "price_desc"}, func(batch []contract.EffectiveHardwareItem) error {
		seen = append(seen, batch...)
		return nil
	})
	if err != nil || total != 2 || len(seen) != 2 {
		t.Fatalf("snapshot did not scan complete membership: total=%d seen=%d err=%v", total, len(seen), err)
	}
	if seen[0].Slug != "base_cpu" || seen[1].Slug != "variant_cpu" || canonical.Int(seen[1].Specs, "cores") != 16 || len(seen[1].Benchmarks) != 2 {
		t.Fatalf("snapshot hydration lost inheritance/benchmarks: %+v", seen)
	}
}

func TestCatalogSnapshotRollsBackReadAndVisitorErrors(t *testing.T) {
	for _, failure := range []string{"query", "visitor"} {
		t.Run(failure, func(t *testing.T) {
			svc, mock, cleanup := newMockCatalogService(t)
			defer cleanup()
			want := errors.New("snapshot fixture failure")
			mock.ExpectBegin()
			query := mock.ExpectQuery(snapshotBaseQuery).WithArgs("active", "server_cpu", uint64(0), catalogSnapshotBatchSize)
			if failure == "query" {
				query.WillReturnError(want)
			} else {
				query.WillReturnRows(sqlmock.NewRows([]string{"product_id"}).AddRow(11))
				expectSnapshotBaseHydration(mock)
			}
			mock.ExpectRollback()
			total, err := svc.ScanEffective(context.Background(), contract.CatalogFilter{Category: "server_cpu", Kind: "base"}, func([]contract.EffectiveHardwareItem) error { return want })
			if total != 0 || !errors.Is(err, want) {
				t.Fatalf("failed snapshot returned partial success: total=%d err=%v", total, err)
			}
		})
	}
}

func TestCatalogSnapshotRejectsUnavailableTransactionsAndCancelledContext(t *testing.T) {
	svc, mock, cleanup := newMockCatalogService(t)
	defer cleanup()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if total, err := svc.ScanEffective(ctx, contract.CatalogFilter{}, func([]contract.EffectiveHardwareItem) error { return nil }); total != 0 || !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled scan reached storage: total=%d err=%v", total, err)
	}
	if _, err := svc.ScanEffective(context.Background(), contract.CatalogFilter{}, nil); err == nil {
		t.Fatal("nil visitor was accepted")
	}
	mock.ExpectBegin().WillReturnError(errors.New("read-only transaction unsupported"))
	if total, err := svc.ScanEffective(context.Background(), contract.CatalogFilter{}, func([]contract.EffectiveHardwareItem) error { return nil }); total != 0 || err == nil || !strings.Contains(err.Error(), "read-only transaction unsupported") {
		t.Fatalf("unavailable snapshot fell back to nontransactional reads: total=%d err=%v", total, err)
	}
}

func TestCatalogSnapshotCommitFailureDoesNotReturnPartialTotal(t *testing.T) {
	svc, mock, cleanup := newMockCatalogService(t)
	defer cleanup()
	mock.ExpectBegin()
	mock.ExpectQuery(snapshotBaseQuery).WithArgs("active", "server_cpu", uint64(0), catalogSnapshotBatchSize).
		WillReturnRows(sqlmock.NewRows([]string{"product_id"}).AddRow(11))
	expectSnapshotBaseHydration(mock)
	want := errors.New("commit fixture failure")
	mock.ExpectCommit().WillReturnError(want)
	total, err := svc.ScanEffective(context.Background(), contract.CatalogFilter{Category: "server_cpu", Kind: "base"}, func([]contract.EffectiveHardwareItem) error { return nil })
	if total != 0 || !errors.Is(err, want) {
		t.Fatalf("commit failure returned partial success: total=%d err=%v", total, err)
	}
}
