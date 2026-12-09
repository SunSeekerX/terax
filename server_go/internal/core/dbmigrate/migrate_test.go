package dbmigrate

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"io"
	"io/fs"
	"path"
	"strings"
	"sync"
	"testing"
	"testing/fstest"

	"terax_server/migrations"
)

type stubLedgerState struct {
	mu           sync.Mutex
	ledgerByTgt  map[string][]stubLedgerRow
	queryCount   int
	execNonDDL   int
}

type stubLedgerRow struct {
	version, checksum, status string
}

type stubDriver struct {
	state *stubLedgerState
}

func (d *stubDriver) Open(string) (driver.Conn, error) { return &stubConn{state: d.state}, nil }

type stubConn struct{ state *stubLedgerState }

func (c *stubConn) Prepare(string) (driver.Stmt, error) { return nil, driver.ErrSkip }
func (c *stubConn) Close() error                        { return nil }
func (c *stubConn) Begin() (driver.Tx, error)           { return nil, driver.ErrSkip }

func (c *stubConn) ExecContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Result, error) {
	c.state.mu.Lock()
	defer c.state.mu.Unlock()
	if !strings.Contains(query, "CREATE TABLE IF NOT EXISTS") {
		c.state.execNonDDL++
	}
	return driver.RowsAffected(1), nil
}

func (c *stubConn) QueryContext(_ context.Context, _ string, args []driver.NamedValue) (driver.Rows, error) {
	c.state.mu.Lock()
	defer c.state.mu.Unlock()
	c.state.queryCount++
	target := ""
	if len(args) > 0 {
		target, _ = args[0].Value.(string)
	}
	rows := append([]stubLedgerRow(nil), c.state.ledgerByTgt[target]...)
	return &stubRows{rows: rows}, nil
}

type stubRows struct {
	rows []stubLedgerRow
	idx  int
}

func (r *stubRows) Columns() []string { return []string{"version", "checksum", "status"} }
func (r *stubRows) Close() error      { return nil }
func (r *stubRows) Next(dest []driver.Value) error {
	if r.idx >= len(r.rows) {
		return io.EOF
	}
	row := r.rows[r.idx]
	r.idx++
	dest[0] = row.version
	dest[1] = row.checksum
	dest[2] = row.status
	return nil
}

func openStubDB(t *testing.T, name string, st *stubLedgerState) *sql.DB {
	t.Helper()
	sql.Register(name, &stubDriver{state: st})
	db, err := sql.Open(name, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func TestApplyMySQLPreloadsLedgerOnceAndRejectsChecksumMismatch(t *testing.T) {
	entries, err := listSQLFiles(migrations.FS, "mysql")
	if err != nil || len(entries) == 0 {
		t.Fatalf("listSQLFiles(mysql): entries=%v err=%v", entries, err)
	}
	var applied []stubLedgerRow
	for _, entry := range entries {
		raw, rerr := fs.ReadFile(migrations.FS, entry)
		if rerr != nil {
			t.Fatal(rerr)
		}
		applied = append(applied, stubLedgerRow{version: path.Base(entry), checksum: sha256Hex(raw), status: "applied"})
	}

	st := &stubLedgerState{ledgerByTgt: map[string][]stubLedgerRow{"mysql": applied}}
	db := openStubDB(t, "terax_dbmigrate_stub_mysql", st)

	if err := ApplyMySQL(context.Background(), db); err != nil {
		t.Fatalf("expected all applied mysql migrations to skip cleanly, got: %v", err)
	}
	if st.queryCount != 1 {
		t.Fatalf("expected exactly 1 batch ledger query for %d files, got %d", len(entries), st.queryCount)
	}
	if st.execNonDDL != 0 {
		t.Fatalf("expected 0 migration executions when all applied, got %d", st.execNonDDL)
	}

	// Tamper checksum and verify immutability guard still triggers.
	applied[0].checksum = "tampered"
	st.ledgerByTgt["mysql"] = applied
	err = ApplyMySQL(context.Background(), db)
	if err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
		t.Fatalf("expected checksum mismatch error, got: %v", err)
	}
}

func TestApplyMySQLReconcilesLegacyBaselineChecksumAndAppliesForwardMigrations(t *testing.T) {
	entries, err := listSQLFiles(migrations.FS, "mysql")
	if err != nil || len(entries) < 2 {
		t.Fatalf("listSQLFiles(mysql): entries=%v err=%v", entries, err)
	}
	// Simulate an existing DB created from HEAD 9ee1a56 (001..006 applied, 001 has legacy checksum, 007 pending).
	var legacyApplied []stubLedgerRow
	for _, entry := range entries {
		ver := path.Base(entry)
		if ver == "007_terax_security_hardening.sql" {
			continue
		}
		if ver == "001_sys_baseline.sql" {
			legacyApplied = append(legacyApplied, stubLedgerRow{
				version:  ver,
				checksum: "138e82f9966419e7bf4f7dd737960ac4317fceddbbc4da69f3fcb85c75bb99de",
				status:   "applied",
			})
			continue
		}
		raw, rerr := fs.ReadFile(migrations.FS, entry)
		if rerr != nil {
			t.Fatal(rerr)
		}
		legacyApplied = append(legacyApplied, stubLedgerRow{version: ver, checksum: sha256Hex(raw), status: "applied"})
	}

	st := &stubLedgerState{ledgerByTgt: map[string][]stubLedgerRow{"mysql": legacyApplied}}
	db := openStubDB(t, "terax_dbmigrate_stub_legacy_upgrade", st)

	if err := ApplyMySQL(context.Background(), db); err != nil {
		t.Fatalf("expected legacy 001 checksum to reconcile and apply 007 cleanly, got: %v", err)
	}
	// Expect 1 UPDATE for reconciling 001 + 1 exec for 007 + 1 REPLACE recording 007 = 3 non-DDL execs.
	if st.execNonDDL != 3 {
		t.Fatalf("expected 3 non-DDL statements (reconcile 001 + exec 007 + record 007), got %d", st.execNonDDL)
	}
}

func TestApplyMySQLRejectsLegacyTransitionWhenTargetFileIsUnauthorized(t *testing.T) {
	orig001, err := fs.ReadFile(migrations.FS, "mysql/001_sys_baseline.sql")
	if err != nil {
		t.Fatal(err)
	}
	tamperedFS := fstest.MapFS{
		"mysql/001_sys_baseline.sql": &fstest.MapFile{
			Data: append(append([]byte(nil), orig001...), []byte("\n-- unauthorized appended SQL\nCREATE TABLE evil_table (id INT);\n")...),
		},
	}
	st := &stubLedgerState{
		ledgerByTgt: map[string][]stubLedgerRow{
			"mysql": {
				{
					version:  "001_sys_baseline.sql",
					checksum: "138e82f9966419e7bf4f7dd737960ac4317fceddbbc4da69f3fcb85c75bb99de",
					status:   "applied",
				},
			},
		},
	}
	db := openStubDB(t, "terax_dbmigrate_stub_legacy_tampered_target", st)

	err = applyMySQLFromFS(context.Background(), db, tamperedFS)
	if err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
		t.Fatalf("expected checksum mismatch when 001 target hash differs from pinned clean hash, got: %v", err)
	}
	if st.execNonDDL != 0 {
		t.Fatalf("expected 0 non-DDL statements when target checksum is unauthorized, got %d", st.execNonDDL)
	}
}

func TestApplyEmbeddedSeedsPreloadsLedgerOnceAndSkipsDecompress(t *testing.T) {
	entries, err := listSeedFiles(migrations.FS, "seeds")
	if err != nil || len(entries) == 0 {
		t.Fatalf("listSeedFiles(seeds): entries=%v err=%v", entries, err)
	}
	var applied []stubLedgerRow
	for _, entry := range entries {
		raw, rerr := fs.ReadFile(migrations.FS, entry)
		if rerr != nil {
			t.Fatal(rerr)
		}
		applied = append(applied, stubLedgerRow{version: path.Base(entry), checksum: sha256Hex(raw), status: "applied"})
	}

	st := &stubLedgerState{ledgerByTgt: map[string][]stubLedgerRow{"seed": applied}}
	db := openStubDB(t, "terax_dbmigrate_stub_seeds", st)

	called := 0
	if err := ApplyEmbeddedSeeds(context.Background(), db, func(context.Context, string, []byte) error {
		called++
		return nil
	}); err != nil {
		t.Fatalf("expected all applied seeds to skip cleanly, got: %v", err)
	}
	if st.queryCount != 1 {
		t.Fatalf("expected exactly 1 batch ledger query for %d seeds, got %d", len(entries), st.queryCount)
	}
	if called != 0 {
		t.Fatalf("expected applyFn not called for applied seeds, got %d", called)
	}
}
