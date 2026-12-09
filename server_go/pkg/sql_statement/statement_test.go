package sql_statement

import (
	"fmt"
	"testing"
)

func TestClickhousePairAcceptsQuotedDatabaseNames(t *testing.T) {
	cases := []struct {
		name, production, development string
		pair                          []string
	}{
		{"bare", "terax_ch", "terax_ch_dev", nil},
		{"quoted", "`terax_ch`", "`terax_ch_dev`", nil},
		{"mixed", "terax_ch", "`terax_ch_dev`", nil},
		{"mixed_reverse", "`terax_ch`", "terax_ch_dev", nil},
		{"case_insensitive", "`RELAY`", "`relay_DEV`", nil},
		{"corpus", "`relay_corpus`", "`relay_corpus_dev`", []string{"relay_corpus", "relay_corpus_dev"}},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			statements := []string{
				fmt.Sprintf("ALTER TABLE %s.`logs` ADD COLUMN IF NOT EXISTS `session_id` String", test.production),
				fmt.Sprintf("ALTER TABLE %s.`logs` ADD COLUMN IF NOT EXISTS `session_id` String", test.development),
			}
			for _, item := range StaticCheckClickhouse(statements, &ChCheckOptions{DatabasePair: test.pair}) {
				if item.Level == "error" {
					t.Fatalf("paired migration rejected: %+v", item)
				}
			}
		})
	}
}

func TestClickhousePairStillRejectsMissingOrDifferentChanges(t *testing.T) {
	cases := []struct {
		name       string
		statements []string
		errors     int
	}{
		{"missing", []string{"ALTER TABLE `terax_ch`.`logs` ADD COLUMN IF NOT EXISTS `session_id` String"}, 1},
		{"different_change", []string{
			"ALTER TABLE `terax_ch`.`logs` ADD COLUMN IF NOT EXISTS `session_id` String",
			"ALTER TABLE `terax_ch_dev`.`logs` ADD COLUMN IF NOT EXISTS `stage` String",
		}, 2},
		{"other_table", []string{
			"ALTER TABLE `terax_ch`.`logs` ADD COLUMN IF NOT EXISTS `session_id` String",
			"ALTER TABLE `terax_ch_dev`.`other_logs` ADD COLUMN IF NOT EXISTS `session_id` String",
		}, 2},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			errors := 0
			for _, item := range StaticCheckClickhouse(test.statements, nil) {
				if item.Level == "error" {
					errors++
				}
			}
			if errors != test.errors {
				t.Fatalf("errors=%d, want %d", errors, test.errors)
			}
		})
	}
}
