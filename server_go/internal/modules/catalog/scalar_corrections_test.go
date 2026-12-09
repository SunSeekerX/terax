package catalog

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"

	ingcontract "terax_server/internal/drivers/ingestors/contract"
)

func TestImportSeedBundleKeepsExplicitPriceClearingScoped(t *testing.T) {
	cases := []struct {
		name    string
		msrp    float64
		street  float64
		raw     map[string]any
		columns []string
	}{
		{name: "only_street", raw: map[string]any{"explicit_zero_fields": []any{"ref_street_cny"}}, columns: []string{"ref_street_cny"}},
		{name: "only_msrp", raw: map[string]any{"explicit_zero_fields": []string{"msrp_cny"}}, columns: []string{"msrp_cny"}},
		{name: "legacy_both_prices", raw: map[string]any{"price_cleared": true}, columns: []string{"msrp_cny", "ref_street_cny"}},
		{
			name:    "explicit_street_over_stale_legacy",
			raw:     map[string]any{"price_cleared": true, "explicit_zero_fields": []any{"ref_street_cny"}},
			columns: []string{"ref_street_cny"},
		},
		{
			name:    "explicit_msrp_over_stale_legacy",
			raw:     map[string]any{"price_cleared": true, "explicit_zero_fields": []string{"msrp_cny"}},
			columns: []string{"msrp_cny"},
		},
		{
			name:    "legacy_prices_with_unrelated_zero",
			raw:     map[string]any{"price_cleared": true, "explicit_zero_fields": []any{"tier_score"}},
			columns: []string{"msrp_cny", "ref_street_cny", "tier_score"},
		},
		{
			name: "positive_price_ignores_stale_explicit_marker", street: 1000,
			raw: map[string]any{"price_cleared": true, "explicit_zero_fields": []any{"ref_street_cny"}},
		},
		{
			name: "restored_msrp_retains_other_revocation", msrp: 3000,
			raw:     map[string]any{"explicit_zero_fields": []any{"ref_street_cny"}},
			columns: []string{"ref_street_cny"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc, mock, cleanup := newMockCatalogService(t)
			defer cleanup()
			bundle := &ingcontract.CanonicalSeedBundle{Products: []ingcontract.SeedProduct{{
				Slug: "price_product", Category: "desktop_cpu", Brand: "AMD", ModelName: "Price Test CPU",
				MsrpCNY: tc.msrp, RefStreetCNY: tc.street,
				Specs: map[string]any{"cores": 8, "socket": "AM5"}, RawExtras: tc.raw,
			}}}
			mock.ExpectBegin()
			mock.ExpectExec("INSERT INTO `terax_product`").WillReturnResult(sqlmock.NewResult(1, 1))
			for _, col := range tc.columns {
				mock.ExpectExec("UPDATE `terax_product` SET `"+col+"`=\\? WHERE `slug` IN \\(\\?\\)").
					WithArgs(0, "price_product").WillReturnResult(sqlmock.NewResult(0, 1))
			}
			mock.ExpectCommit()
			if _, err := svc.ImportSeedBundle(context.Background(), bundle); err != nil {
				t.Fatal(err)
			}
		})
	}
}
