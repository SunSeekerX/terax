package dbmigrate

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"path"
	"sort"
	"strings"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2"
	"github.com/klauspost/compress/zstd"
	"terax_server/migrations"
	"terax_server/pkg/logger"
)

const createLedgerSQL = `
CREATE TABLE IF NOT EXISTS ` + "`schema_migrations`" + ` (
  ` + "`target`" + ` VARCHAR(32) NOT NULL,
  ` + "`version`" + ` VARCHAR(128) NOT NULL,
  ` + "`checksum`" + ` CHAR(64) NOT NULL,
  ` + "`status`" + ` VARCHAR(16) NOT NULL DEFAULT 'applied',
  ` + "`applied_at`" + ` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (` + "`target`" + `, ` + "`version`" + `)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
`

type ledgerEntry struct {
	checksum string
	status   string
}

// loadTargetLedger 单次批量预加载目标全部迁移账本，避免循环内按文件 N+1 查询。
func loadTargetLedger(ctx context.Context, db *sql.DB, target string) (map[string]ledgerEntry, error) {
	rows, err := db.QueryContext(ctx, "SELECT `version`, `checksum`, `status` FROM `schema_migrations` WHERE `target`=?", target)
	if err != nil {
		return nil, fmt.Errorf("dbmigrate(%s): load ledger: %w", target, err)
	}
	defer rows.Close()
	out := make(map[string]ledgerEntry)
	for rows.Next() {
		var version, sum, status string
		if err := rows.Scan(&version, &sum, &status); err != nil {
			return nil, fmt.Errorf("dbmigrate(%s): scan ledger: %w", target, err)
		}
		out[version] = ledgerEntry{checksum: sum, status: status}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("dbmigrate(%s): iterate ledger: %w", target, err)
	}
	return out, nil
}

type legacyChecksumTransition struct {
	from string
	to   string
}

// legacyMySQLChecksumTransitions 记录开源前历史已发布基线迁移到经审计开源清洗版基线的双端精确 SHA-256 映射。
// 仅当数据库账本哈希精确匹配历史已发布基线 (from) 且当前内嵌迁移文件哈希精确匹配已审定目标基线 (to) 时，
// 才允许对接账本并由后续前向迁移（007_terax_security_hardening.sql 等）补齐安全变更；
// 任何对历史迁移文件的未授权修改都会使文件哈希偏离 to，立即触发 checksum mismatch 阻断启动。
var legacyMySQLChecksumTransitions = map[string][]legacyChecksumTransition{
	"001_sys_baseline.sql": {
		{
			from: "138e82f9966419e7bf4f7dd737960ac4317fceddbbc4da69f3fcb85c75bb99de",
			to:   "3b472761cdd76dd0318516a2bf841dca1d90d2e6fd5cbdd35d86f4b2ce363b38",
		},
	},
}

func isAllowedLegacyMySQLTransition(version, dbChecksum, fileChecksum string) bool {
	for _, tr := range legacyMySQLChecksumTransitions[version] {
		if tr.from == dbChecksum && tr.to == fileChecksum {
			return true
		}
	}
	return false
}

// ApplyMySQL 按文件名顺序幂等执行 embedded MySQL 迁移，并强校验已落账文件的 SHA-256 checksum。
func ApplyMySQL(ctx context.Context, db *sql.DB) error {
	return applyMySQLFromFS(ctx, db, migrations.FS)
}

func applyMySQLFromFS(ctx context.Context, db *sql.DB, fsys fs.FS) error {
	if _, err := db.ExecContext(ctx, createLedgerSQL); err != nil {
		return fmt.Errorf("dbmigrate(mysql): ensure schema_migrations: %w", err)
	}
	entries, err := listSQLFiles(fsys, "mysql")
	if err != nil {
		return err
	}
	ledger, err := loadTargetLedger(ctx, db, "mysql")
	if err != nil {
		return err
	}
	for _, entry := range entries {
		raw, err := fs.ReadFile(fsys, entry)
		if err != nil {
			return err
		}
		sum := sha256Hex(raw)
		version := path.Base(entry)

		if rec, ok := ledger[version]; ok && rec.status == "applied" {
			if rec.checksum != sum {
				if isAllowedLegacyMySQLTransition(version, rec.checksum, sum) {
					logger.L.Warnf("[dbmigrate] reconciling pinned legacy checksum for %s (%s -> %s)", version, rec.checksum[:12], sum[:12])
					if _, uerr := db.ExecContext(ctx, "UPDATE `schema_migrations` SET `checksum`=? WHERE `target`='mysql' AND `version`=? AND `checksum`=?", sum, version, rec.checksum); uerr != nil {
						return fmt.Errorf("dbmigrate(mysql): reconcile legacy checksum %s: %w", version, uerr)
					}
					continue
				}
				return fmt.Errorf("dbmigrate(mysql): checksum mismatch for %s (db=%s file=%s)", version, rec.checksum, sum)
			}
			continue
		}

		logger.L.Infof("[dbmigrate] applying mysql migration %s", version)
		if _, err := db.ExecContext(ctx, string(raw)); err != nil {
			_, _ = db.ExecContext(ctx, "REPLACE INTO `schema_migrations` (`target`,`version`,`checksum`,`status`,`applied_at`) VALUES ('mysql', ?, ?, 'failed', UTC_TIMESTAMP())", version, sum)
			return fmt.Errorf("dbmigrate(mysql): exec %s: %w", version, err)
		}
		if _, err := db.ExecContext(ctx, "REPLACE INTO `schema_migrations` (`target`,`version`,`checksum`,`status`,`applied_at`) VALUES ('mysql', ?, ?, 'applied', UTC_TIMESTAMP())", version, sum); err != nil {
			return fmt.Errorf("dbmigrate(mysql): record %s: %w", version, err)
		}
	}
	return nil
}

// ApplyEmbeddedSeeds 按文件名顺序幂等导入内嵌 zstd 压缩的 CanonicalSeedBundle（migrations/seeds/*.json.zst），
// 并在 schema_migrations (target='seed') 记录 SHA-256 校验和；同校验和自动跳过，种子更新后自动幂等重导。
func ApplyEmbeddedSeeds(ctx context.Context, db *sql.DB, applyFn func(ctx context.Context, name string, rawJSON []byte) error) error {
	if applyFn == nil {
		return fmt.Errorf("dbmigrate(seed): applyFn is nil")
	}
	if _, err := db.ExecContext(ctx, createLedgerSQL); err != nil {
		return fmt.Errorf("dbmigrate(seed): ensure schema_migrations: %w", err)
	}
	entries, err := listSeedFiles(migrations.FS, "seeds")
	if err != nil {
		return err
	}
	if len(entries) == 0 {
		return nil
	}
	ledger, err := loadTargetLedger(ctx, db, "seed")
	if err != nil {
		return err
	}
	var dec *zstd.Decoder
	defer func() {
		if dec != nil {
			dec.Close()
		}
	}()

	for _, entry := range entries {
		compressed, err := fs.ReadFile(migrations.FS, entry)
		if err != nil {
			return err
		}
		sum := sha256Hex(compressed)
		version := path.Base(entry)

		if rec, ok := ledger[version]; ok && rec.status == "applied" && rec.checksum == sum {
			continue
		}

		if dec == nil {
			dec, err = zstd.NewReader(nil)
			if err != nil {
				return fmt.Errorf("dbmigrate(seed): init zstd reader: %w", err)
			}
		}
		rawJSON, err := dec.DecodeAll(compressed, nil)
		if err != nil {
			return fmt.Errorf("dbmigrate(seed): decompress %s: %w", version, err)
		}
		logger.L.Infof("[dbmigrate] applying embedded seed bundle %s (%d bytes zstd -> %d bytes json)", version, len(compressed), len(rawJSON))
		if err := applyFn(ctx, version, rawJSON); err != nil {
			_, _ = db.ExecContext(ctx, "REPLACE INTO `schema_migrations` (`target`,`version`,`checksum`,`status`,`applied_at`) VALUES ('seed', ?, ?, 'failed', UTC_TIMESTAMP())", version, sum)
			return fmt.Errorf("dbmigrate(seed): apply %s: %w", version, err)
		}
		if _, err := db.ExecContext(ctx, "REPLACE INTO `schema_migrations` (`target`,`version`,`checksum`,`status`,`applied_at`) VALUES ('seed', ?, ?, 'applied', UTC_TIMESTAMP())", version, sum); err != nil {
			return fmt.Errorf("dbmigrate(seed): record %s: %w", version, err)
		}
	}
	return nil
}

// ApplyClickHouse 按文件名顺序执行 embedded ClickHouse 迁移，并将账本记录在同一 MySQL schema_migrations 中。
func ApplyClickHouse(ctx context.Context, mysqlDB *sql.DB, chDSN string) error {
	if strings.TrimSpace(chDSN) == "" {
		return nil
	}
	if _, err := mysqlDB.ExecContext(ctx, createLedgerSQL); err != nil {
		return fmt.Errorf("dbmigrate(ch): ensure ledger: %w", err)
	}
	opts, err := clickhouse.ParseDSN(chDSN)
	if err != nil {
		return fmt.Errorf("dbmigrate(ch): parse dsn: %w", err)
	}
	dbName := strings.TrimSpace(opts.Auth.Database)
	if dbName == "" {
		if u, uerr := url.Parse(chDSN); uerr == nil {
			dbName = strings.TrimPrefix(u.Path, "/")
		}
	}
	if dbName == "" {
		dbName = "terax_ch_dev"
	}
	opts.DialTimeout = 10 * time.Second
	conn, err := clickhouse.Open(opts)
	if err != nil {
		return fmt.Errorf("dbmigrate(ch): open: %w", err)
	}
	defer conn.Close()
	if err := conn.Ping(ctx); err != nil {
		return fmt.Errorf("dbmigrate(ch): ping: %w", err)
	}

	entries, err := listSQLFiles(migrations.FS, "clickhouse")
	if err != nil {
		return err
	}
	ledger, err := loadTargetLedger(ctx, mysqlDB, "clickhouse")
	if err != nil {
		return err
	}
	for _, entry := range entries {
		raw, err := fs.ReadFile(migrations.FS, entry)
		if err != nil {
			return err
		}
		sum := sha256Hex(raw)
		version := path.Base(entry)

		if rec, ok := ledger[version]; ok && rec.status == "applied" {
			if rec.checksum != sum {
				return fmt.Errorf("dbmigrate(ch): checksum mismatch for %s", version)
			}
			continue
		}

		logger.L.Infof("[dbmigrate] applying clickhouse migration %s (db=%s)", version, dbName)
		rendered := strings.ReplaceAll(string(raw), "__CH_DB__", dbName)
		for _, stmt := range splitSQLStatements(rendered) {
			if err := conn.Exec(ctx, stmt); err != nil {
				_, _ = mysqlDB.ExecContext(ctx, "REPLACE INTO `schema_migrations` (`target`,`version`,`checksum`,`status`,`applied_at`) VALUES ('clickhouse', ?, ?, 'failed', UTC_TIMESTAMP())", version, sum)
				return fmt.Errorf("dbmigrate(ch): exec %s: %w", version, err)
			}
		}
		if _, err := mysqlDB.ExecContext(ctx, "REPLACE INTO `schema_migrations` (`target`,`version`,`checksum`,`status`,`applied_at`) VALUES ('clickhouse', ?, ?, 'applied', UTC_TIMESTAMP())", version, sum); err != nil {
			return fmt.Errorf("dbmigrate(ch): record %s: %w", version, err)
		}
	}
	return nil
}

func listSQLFiles(fsys fs.FS, dir string) ([]string, error) {
	items, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, it := range items {
		if !it.IsDir() && strings.HasSuffix(it.Name(), ".sql") {
			out = append(out, path.Join(dir, it.Name()))
		}
	}
	sort.Strings(out)
	return out, nil
}

func listSeedFiles(fsys fs.FS, dir string) ([]string, error) {
	items, err := fs.ReadDir(fsys, dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var out []string
	for _, it := range items {
		if !it.IsDir() && strings.HasSuffix(it.Name(), ".json.zst") {
			out = append(out, path.Join(dir, it.Name()))
		}
	}
	sort.Strings(out)
	return out, nil
}

func splitSQLStatements(sqlText string) []string {
	rawParts := strings.Split(sqlText, ";")
	out := make([]string, 0, len(rawParts))
	for _, p := range rawParts {
		cleaned := stripLeadingComments(strings.TrimSpace(p))
		if cleaned != "" {
			out = append(out, cleaned)
		}
	}
	return out
}

func stripLeadingComments(s string) string {
	lines := strings.Split(s, "\n")
	var kept []string
	for _, ln := range lines {
		t := strings.TrimSpace(ln)
		if t == "" || strings.HasPrefix(t, "--") {
			continue
		}
		kept = append(kept, ln)
	}
	return strings.TrimSpace(strings.Join(kept, "\n"))
}

func sha256Hex(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}
