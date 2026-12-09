package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/klauspost/compress/zstd"

	ingcontract "terax_server/internal/drivers/ingestors/contract"
)

const seedTxJournalName = ".enrich_tx.json"
const seedLockName = ".enrich.lock"

var errSeedStoreBusy = errors.New("seed directory is in use by another hw_enrich operation")

type seedTxEntry struct {
	Name   string `json:"name"`
	Before string `json:"before,omitempty"`
	After  string `json:"after"`
}

type seedTxJournal struct {
	Version       int           `json:"version,omitempty"`
	State         string        `json:"state,omitempty"`
	Entries       []seedTxEntry `json:"entries,omitempty"`
	ExpectedFiles []string      `json:"expectedFiles,omitempty"`
	CreatedAtUTC  string        `json:"createdAtUtc"`
}

// The lock covers loading, enrichment, replacement and DB synchronization.
// Its file stays in place so a waiter cannot acquire a different inode.
type seedStore struct {
	dir    string
	lock   *os.File
	rename func(string, string, bool) error
}

func openSeedStore(dir string) (*seedStore, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	abs, err = filepath.EvalSymlinks(abs)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("seed path is not a directory: %s", abs)
	}
	f, err := os.OpenFile(filepath.Join(abs, seedLockName), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := lockSeedFile(f); err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("lock seed directory %s: %w", abs, err)
	}
	return &seedStore{dir: abs, lock: f, rename: renameSeedFile}, nil
}

func (s *seedStore) Close() error {
	if s.lock == nil {
		return nil
	}
	err := errors.Join(unlockSeedFile(s.lock), s.lock.Close())
	s.lock = nil
	return err
}

func (s *seedStore) requireLock() error {
	if s.lock == nil {
		return errors.New("seed store is closed")
	}
	return nil
}

func seedDigest(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func verifySeedFile(dec *zstd.Decoder, path string) error {
	_, err := readSeedDigest(dec, path)
	return err
}

func readSeedDigest(dec *zstd.Decoder, path string) (string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	data, err := dec.DecodeAll(raw, nil)
	if err != nil {
		return "", fmt.Errorf("decode %s: %w", path, err)
	}
	var bundle ingcontract.CanonicalSeedBundle
	if err := json.Unmarshal(data, &bundle); err != nil {
		return "", fmt.Errorf("parse %s: %w", path, err)
	}
	return seedDigest(raw), nil
}

func seedNameValid(name string) bool {
	return name != "" && filepath.Base(name) == name && !strings.ContainsAny(name, "/\\:") && strings.HasSuffix(name, ".json.zst")
}

func removeSeedArtifact(path string) error {
	err := os.Remove(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func writeSyncedSeedFile(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, writeErr := f.Write(data)
	if writeErr == nil {
		writeErr = f.Sync()
	}
	return errors.Join(writeErr, f.Close())
}

func (s *seedStore) writeJournal(j seedTxJournal) error {
	path := filepath.Join(s.dir, seedTxJournalName)
	tmp := path + ".tmp"
	if err := removeSeedArtifact(tmp); err != nil {
		return err
	}
	raw, err := json.Marshal(j)
	if err != nil {
		return err
	}
	if err := writeSyncedSeedFile(tmp, raw); err != nil {
		return err
	}
	return s.rename(tmp, path, true)
}

func validateSeedJournal(j seedTxJournal) error {
	if j.Version != 2 || (j.State != "prepared" && j.State != "committed") || len(j.Entries) == 0 {
		return fmt.Errorf("unsupported or incomplete seed transaction journal (version=%d state=%q)", j.Version, j.State)
	}
	seen := map[string]bool{}
	for _, e := range j.Entries {
		if !seedNameValid(e.Name) || seen[e.Name] {
			return fmt.Errorf("invalid or duplicate seed journal name %q", e.Name)
		}
		seen[e.Name] = true
		for _, digest := range []string{e.Before, e.After} {
			if digest == "" && digest == e.Before {
				continue
			}
			if len(digest) != 64 {
				return fmt.Errorf("invalid hash for %s", e.Name)
			}
			if _, err := hex.DecodeString(digest); err != nil {
				return fmt.Errorf("invalid hash for %s", e.Name)
			}
		}
		if e.After == "" {
			return fmt.Errorf("missing new hash for %s", e.Name)
		}
	}
	return nil
}

// Prepared transactions always roll back; committed transactions only finish
// cleanup. A failed rollback keeps both the journal and every usable backup.
func (s *seedStore) rollback(j seedTxJournal, dec *zstd.Decoder) error {
	for _, e := range j.Entries {
		path := filepath.Join(s.dir, e.Name)
		current, err := readSeedDigest(dec, path)
		if e.Before == "" {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil || current != e.After {
				return fmt.Errorf("refusing to remove unexpected seed %s", e.Name)
			}
		} else if err == nil && current == e.Before {
			continue
		} else {
			backup, backupErr := readSeedDigest(dec, path+".enrich_bak")
			if backupErr != nil || backup != e.Before {
				return fmt.Errorf("cannot restore %s: original backup missing or does not match journal: %v", e.Name, backupErr)
			}
			if err == nil && current != e.After {
				return fmt.Errorf("refusing to replace unexpected seed %s", e.Name)
			}
		}
	}
	for _, e := range j.Entries {
		path := filepath.Join(s.dir, e.Name)
		current, err := readSeedDigest(dec, path)
		if e.Before == "" {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err := removeSeedArtifact(path); err != nil {
				return fmt.Errorf("rollback remove %s: %w", e.Name, err)
			}
		} else if err != nil || current != e.Before {
			// Replacement must not unlink the current file first: Windows sharing
			// failures must leave the current file and backup intact.
			if err := s.rename(path+".enrich_bak", path, true); err != nil {
				return fmt.Errorf("rollback restore %s: %w", e.Name, err)
			}
		}
	}
	return s.finishTransaction(j, dec, false)
}

func (s *seedStore) finishTransaction(j seedTxJournal, dec *zstd.Decoder, committed bool) error {
	for _, e := range j.Entries {
		want := e.Before
		if committed {
			want = e.After
		}
		got, err := readSeedDigest(dec, filepath.Join(s.dir, e.Name))
		if want == "" && errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil || got != want {
			return fmt.Errorf("transaction state verification failed for %s: %v", e.Name, err)
		}
	}
	for _, e := range j.Entries {
		for _, suffix := range []string{".enrich_tmp", ".enrich_bak"} {
			if err := removeSeedArtifact(filepath.Join(s.dir, e.Name) + suffix); err != nil {
				return fmt.Errorf("transaction cleanup %s%s: %w", e.Name, suffix, err)
			}
		}
	}
	if err := removeSeedArtifact(filepath.Join(s.dir, seedTxJournalName) + ".tmp"); err != nil {
		return err
	}
	if err := syncSeedDirectory(s.dir); err != nil {
		return err
	}
	if err := removeSeedArtifact(filepath.Join(s.dir, seedTxJournalName)); err != nil {
		return err
	}
	return syncSeedDirectory(s.dir)
}

func (s *seedStore) recoverLegacy(j *seedTxJournal, dec *zstd.Decoder) error {
	baks, err := filepath.Glob(filepath.Join(s.dir, "*.json.zst.enrich_bak"))
	if err != nil {
		return err
	}
	temps, err := filepath.Glob(filepath.Join(s.dir, "*.json.zst.enrich_tmp"))
	if err != nil {
		return err
	}
	if j != nil {
		if len(j.ExpectedFiles) == 0 {
			return errors.New("legacy seed journal has no expected files")
		}
		for _, name := range j.ExpectedFiles {
			if !seedNameValid(name) {
				return fmt.Errorf("invalid legacy seed journal name %q", name)
			}
			path := filepath.Join(s.dir, name)
			if verifySeedFile(dec, path) != nil && verifySeedFile(dec, path+".enrich_bak") != nil {
				return fmt.Errorf("expected seed %s is missing or invalid and has no usable backup", name)
			}
		}
	}
	needRollback := len(temps) > 0
	for _, bak := range baks {
		if err := verifySeedFile(dec, bak); err != nil {
			return fmt.Errorf("invalid legacy backup: %w", err)
		}
		if verifySeedFile(dec, strings.TrimSuffix(bak, ".enrich_bak")) != nil {
			needRollback = true
		}
	}
	if len(baks) > 0 && !needRollback {
		return errors.New("legacy seed transaction has ambiguous completion state; preserved originals and backups for recovery")
	}
	for _, bak := range baks {
		if err := s.rename(bak, strings.TrimSuffix(bak, ".enrich_bak"), true); err != nil {
			return err
		}
	}
	for _, tmp := range temps {
		if err := verifySeedFile(dec, strings.TrimSuffix(tmp, ".enrich_tmp")); err != nil {
			return fmt.Errorf("orphan temporary seed has no intact original: %w", err)
		}
		if err := removeSeedArtifact(tmp); err != nil {
			return err
		}
	}
	if j != nil {
		for _, name := range j.ExpectedFiles {
			if err := verifySeedFile(dec, filepath.Join(s.dir, name)); err != nil {
				return err
			}
		}
		if err := removeSeedArtifact(filepath.Join(s.dir, seedTxJournalName)); err != nil {
			return err
		}
	}
	if err := removeSeedArtifact(filepath.Join(s.dir, seedTxJournalName) + ".tmp"); err != nil {
		return err
	}
	return syncSeedDirectory(s.dir)
}

func (s *seedStore) recover() error {
	if err := s.requireLock(); err != nil {
		return err
	}
	dec, err := zstd.NewReader(nil)
	if err != nil {
		return err
	}
	defer dec.Close()
	raw, err := os.ReadFile(filepath.Join(s.dir, seedTxJournalName))
	if errors.Is(err, os.ErrNotExist) {
		return s.recoverLegacy(nil, dec)
	}
	if err != nil {
		return err
	}
	var j seedTxJournal
	if err := json.Unmarshal(raw, &j); err != nil {
		return fmt.Errorf("parse seed transaction journal: %w", err)
	}
	if j.Version == 0 {
		return s.recoverLegacy(&j, dec)
	}
	if err := validateSeedJournal(j); err != nil {
		return err
	}
	if j.State == "committed" {
		return s.finishTransaction(j, dec, true)
	}
	return s.rollback(j, dec)
}

func recoverIncompleteSeedWrites(dir string) error {
	s, err := openSeedStore(dir)
	if err != nil {
		return err
	}
	defer s.Close()
	return s.recover()
}

func (s *seedStore) Load() ([]*loadedSeed, error) {
	if err := s.recover(); err != nil {
		return nil, err
	}
	files, err := filepath.Glob(filepath.Join(s.dir, "*.json.zst"))
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	if len(files) == 0 {
		return nil, fmt.Errorf("no *.json.zst files in %s", s.dir)
	}
	dec, err := zstd.NewReader(nil)
	if err != nil {
		return nil, err
	}
	defer dec.Close()
	seeds := make([]*loadedSeed, 0, len(files))
	for _, path := range files {
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		data, err := dec.DecodeAll(raw, nil)
		if err != nil {
			return nil, fmt.Errorf("decode %s: %w", path, err)
		}
		var b ingcontract.CanonicalSeedBundle
		if err := json.Unmarshal(data, &b); err != nil {
			return nil, err
		}
		seeds = append(seeds, &loadedSeed{path: path, name: filepath.Base(path), bundle: b})
	}
	return seeds, nil
}

func loadAllSeeds(dir string) ([]*loadedSeed, error) {
	s, err := openSeedStore(dir)
	if err != nil {
		return nil, err
	}
	defer s.Close()
	return s.Load()
}

func (s *seedStore) Write(seeds []*loadedSeed, checksums map[string]string) error {
	if err := s.recover(); err != nil {
		return err
	}
	if len(seeds) == 0 {
		return nil
	}
	enc, err := zstd.NewWriter(nil, zstd.WithEncoderLevel(zstd.SpeedBetterCompression))
	if err != nil {
		return err
	}
	defer enc.Close()
	dec, err := zstd.NewReader(nil)
	if err != nil {
		return err
	}
	defer dec.Close()
	j := seedTxJournal{Version: 2, State: "prepared", CreatedAtUTC: time.Now().UTC().Format(time.RFC3339)}
	var staged []string
	stageFailure := func(cause error) error {
		for _, path := range staged {
			cause = errors.Join(cause, removeSeedArtifact(path))
		}
		return cause
	}
	seen := map[string]bool{}
	for _, seed := range seeds {
		if !seedNameValid(seed.name) || seen[seed.name] {
			return stageFailure(fmt.Errorf("invalid or duplicate seed name %q", seed.name))
		}
		seen[seed.name] = true
		path := filepath.Join(s.dir, seed.name)
		abs, err := filepath.Abs(seed.path)
		if err != nil || filepath.Clean(abs) != path {
			return stageFailure(fmt.Errorf("seed %s is outside locked directory", seed.name))
		}
		before, err := readSeedDigest(dec, path)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return stageFailure(err)
		}
		data, err := json.Marshal(&seed.bundle)
		if err != nil {
			return stageFailure(err)
		}
		raw := enc.EncodeAll(data, nil)
		tmp := path + ".enrich_tmp"
		staged = append(staged, tmp)
		if err := writeSyncedSeedFile(tmp, raw); err != nil {
			return stageFailure(err)
		}
		after, err := readSeedDigest(dec, tmp)
		if err != nil || after != seedDigest(raw) {
			return stageFailure(fmt.Errorf("staged verification failed for %s: %v", seed.name, err))
		}
		j.Entries = append(j.Entries, seedTxEntry{Name: seed.name, Before: before, After: after})
	}
	if err := syncSeedDirectory(s.dir); err != nil {
		return stageFailure(err)
	}
	if err := s.writeJournal(j); err != nil {
		return fmt.Errorf("persist prepared seed transaction: %w", err)
	}
	for _, e := range j.Entries {
		path := filepath.Join(s.dir, e.Name)
		if e.Before != "" {
			if err := s.rename(path, path+".enrich_bak", false); err != nil {
				return errors.Join(fmt.Errorf("backup %s: %w", e.Name, err), s.rollback(j, dec))
			}
		}
		if err := s.rename(path+".enrich_tmp", path, false); err != nil {
			return errors.Join(fmt.Errorf("commit %s: %w", e.Name, err), s.rollback(j, dec))
		}
	}
	j.State = "committed"
	if err := s.writeJournal(j); err != nil {
		return fmt.Errorf("persist committed seed transaction: %w", err)
	}
	if err := s.finishTransaction(j, dec, true); err != nil {
		return err
	}
	for _, e := range j.Entries {
		checksums[e.Name] = e.After
		fmt.Printf("[hw_enrich] committed seed bundle %s sha256=%s\n", e.Name, e.After[:12])
	}
	return nil
}

func writeAllSeedsAtomic(seeds []*loadedSeed, checksums map[string]string) error {
	if len(seeds) == 0 {
		return nil
	}
	s, err := openSeedStore(filepath.Dir(seeds[0].path))
	if err != nil {
		return err
	}
	defer s.Close()
	return s.Write(seeds, checksums)
}
