package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/klauspost/compress/zstd"

	ingcontract "terax_server/internal/drivers/ingestors/contract"
)

func seedFixtureBytes(t *testing.T, slug string) []byte {
	t.Helper()
	enc, err := zstd.NewWriter(nil)
	if err != nil {
		t.Fatal(err)
	}
	defer enc.Close()
	raw, err := json.Marshal(ingcontract.CanonicalSeedBundle{Products: []ingcontract.SeedProduct{{Slug: slug, Category: "cooler", Brand: "Test", ModelName: slug}}})
	if err != nil {
		t.Fatal(err)
	}
	return enc.EncodeAll(raw, nil)
}

func writeSeedFixture(t *testing.T, path, slug string) []byte {
	t.Helper()
	raw := seedFixtureBytes(t, slug)
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	return raw
}

func seedFixturePair(t *testing.T) (string, []*loadedSeed) {
	t.Helper()
	dir := t.TempDir()
	seeds := []*loadedSeed{}
	for _, name := range []string{"001_a.json.zst", "002_b.json.zst"} {
		path := filepath.Join(dir, name)
		writeSeedFixture(t, path, "old_"+name[:3])
		seeds = append(seeds, &loadedSeed{path: path, name: name, bundle: ingcontract.CanonicalSeedBundle{Products: []ingcontract.SeedProduct{{Slug: "new_" + name[:3]}}}})
	}
	return dir, seeds
}

func assertSeedGeneration(t *testing.T, dir, prefix string) {
	t.Helper()
	seeds, err := loadAllSeeds(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(seeds) != 2 {
		t.Fatalf("lost package: got %d", len(seeds))
	}
	for _, seed := range seeds {
		if got := seed.bundle.Products[0].Slug; got != prefix+seed.name[:3] {
			t.Fatalf("mixed generation: %s has %s", seed.name, got)
		}
	}
}

func assertNoSeedTransactionArtifacts(t *testing.T, dir string) {
	t.Helper()
	files, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if f.Name() != seedLockName && strings.Contains(f.Name(), "enrich") {
			t.Errorf("transaction artifact left: %s", f.Name())
		}
	}
}

func TestSeedStoreLockChild(t *testing.T) {
	dir := os.Getenv("TERAX_SEED_LOCK_CHILD")
	if dir == "" {
		return
	}
	s, err := openSeedStore(dir)
	if os.Getenv("TERAX_SEED_LOCK_CRASH") == "1" {
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		_ = s
		os.Exit(23)
	}
	if !errors.Is(err, errSeedStoreBusy) {
		if s != nil {
			_ = s.Close()
		}
		fmt.Fprintf(os.Stderr, "expected live lock rejection, got %v\n", err)
		os.Exit(2)
	}
}

func TestSeedStoreRejectsOverlappingReadersAndWriters(t *testing.T) {
	dir, seeds := seedFixturePair(t)
	s, err := openSeedStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := loadAllSeeds(dir); !errors.Is(err, errSeedStoreBusy) {
		t.Fatalf("overlapping load not rejected: %v", err)
	}
	if err := writeAllSeedsAtomic(seeds, map[string]string{}); !errors.Is(err, errSeedStoreBusy) {
		t.Fatalf("overlapping write not rejected: %v", err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "-test.run=^TestSeedStoreLockChild$")
	cmd.Env = append(os.Environ(), "TERAX_SEED_LOCK_CHILD="+dir)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("cross-process lock check: %v\n%s", err, out)
	}
	if err := s.Write(seeds, map[string]string{}); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	assertSeedGeneration(t, dir, "new_")
	assertNoSeedTransactionArtifacts(t, dir)
}

func TestSeedStoreLockReleasedOnProcessExit(t *testing.T) {
	dir, _ := seedFixturePair(t)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "-test.run=^TestSeedStoreLockChild$")
	cmd.Env = append(os.Environ(), "TERAX_SEED_LOCK_CHILD="+dir, "TERAX_SEED_LOCK_CRASH=1")
	out, err := cmd.CombinedOutput()
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitCode() != 23 {
		t.Fatalf("child did not reach locked exit: %v %s", err, out)
	}
	assertSeedGeneration(t, dir, "old_")
}

func TestSeedStorePartialCommitRejectsConcurrentRecoveryAndRollsBack(t *testing.T) {
	dir, seeds := seedFixturePair(t)
	s, err := openSeedStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	realRename := s.rename
	blocked := false
	s.rename = func(from, to string, replace bool) error {
		if strings.HasSuffix(from, "002_b.json.zst.enrich_tmp") {
			return errors.New("injected second commit failure")
		}
		err := realRename(from, to, replace)
		if err == nil && strings.HasSuffix(from, "001_a.json.zst.enrich_tmp") {
			_, readerErr := loadAllSeeds(dir)
			blocked = errors.Is(readerErr, errSeedStoreBusy)
		}
		return err
	}
	if err := s.Write(seeds, map[string]string{}); err == nil {
		t.Fatal("expected injected commit error")
	}
	if !blocked {
		t.Fatal("recovery entered an active transaction")
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	assertSeedGeneration(t, dir, "old_")
	assertNoSeedTransactionArtifacts(t, dir)
}

func TestSeedStoreFailedRollbackKeepsRecoveryJournal(t *testing.T) {
	dir, seeds := seedFixturePair(t)
	s, err := openSeedStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	realRename := s.rename
	s.rename = func(from, to string, replace bool) error {
		if strings.HasSuffix(from, "002_b.json.zst") || strings.HasSuffix(from, "001_a.json.zst.enrich_bak") {
			return errors.New("injected sharing violation")
		}
		return realRename(from, to, replace)
	}
	if err := s.Write(seeds, map[string]string{}); err == nil {
		t.Fatal("expected rollback failure")
	}
	for _, name := range []string{seedTxJournalName, "001_a.json.zst.enrich_bak", "001_a.json.zst"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatalf("lost recovery evidence %s: %v", name, err)
		}
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	assertSeedGeneration(t, dir, "old_")
	assertNoSeedTransactionArtifacts(t, dir)
}

func TestSeedStoreWindowsSharingViolationRecovery(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows file-sharing semantics")
	}
	dir, seeds := seedFixturePair(t)
	s, err := openSeedStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	b, err := os.Open(seeds[1].path)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	var a *os.File
	defer func() {
		if a != nil {
			_ = a.Close()
		}
	}()
	realRename := s.rename
	s.rename = func(from, to string, replace bool) error {
		err := realRename(from, to, replace)
		if err == nil && strings.HasSuffix(from, "001_a.json.zst.enrich_tmp") {
			a, err = os.Open(to)
		}
		return err
	}
	if err := s.Write(seeds, map[string]string{}); err == nil {
		t.Fatal("sharing violation did not stop commit")
	}
	if _, err := os.Stat(filepath.Join(dir, seedTxJournalName)); err != nil {
		t.Fatal("failed rollback discarded journal")
	}
	if a != nil {
		_ = a.Close()
	}
	_ = b.Close()
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	assertSeedGeneration(t, dir, "old_")
}

func TestSeedStoreRecoveryUsesTransactionStateAndHashes(t *testing.T) {
	for _, state := range []string{"prepared", "committed"} {
		t.Run(state, func(t *testing.T) {
			dir, seeds := seedFixturePair(t)
			j := seedTxJournal{Version: 2, State: state}
			for _, seed := range seeds {
				before, err := os.ReadFile(seed.path)
				if err != nil {
					t.Fatal(err)
				}
				after := seedFixtureBytes(t, seed.bundle.Products[0].Slug)
				if err := os.WriteFile(seed.path+".enrich_bak", before, 0o600); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(seed.path, after, 0o600); err != nil {
					t.Fatal(err)
				}
				j.Entries = append(j.Entries, seedTxEntry{Name: seed.name, Before: seedDigest(before), After: seedDigest(after)})
			}
			raw, _ := json.Marshal(j)
			if err := os.WriteFile(filepath.Join(dir, seedTxJournalName), raw, 0o600); err != nil {
				t.Fatal(err)
			}
			prefix := "old_"
			if state == "committed" {
				prefix = "new_"
			}
			assertSeedGeneration(t, dir, prefix)
			assertNoSeedTransactionArtifacts(t, dir)
		})
	}
}

func TestSeedStoreRecoveryPreservesUnexpectedContentAndCorruptJournal(t *testing.T) {
	for _, corruptJournal := range []bool{false, true} {
		t.Run(fmt.Sprint(corruptJournal), func(t *testing.T) {
			dir, seeds := seedFixturePair(t)
			before, _ := os.ReadFile(seeds[0].path)
			if err := os.WriteFile(seeds[0].path+".enrich_bak", before, 0o600); err != nil {
				t.Fatal(err)
			}
			writeSeedFixture(t, seeds[0].path, "unexpected")
			j := seedTxJournal{Version: 2, State: "prepared", Entries: []seedTxEntry{{Name: seeds[0].name, Before: seedDigest(before), After: seedDigest(seedFixtureBytes(t, "new_001"))}}}
			raw, _ := json.Marshal(j)
			if corruptJournal {
				raw = []byte("{")
			}
			if err := os.WriteFile(filepath.Join(dir, seedTxJournalName), raw, 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := loadAllSeeds(dir); err == nil {
				t.Fatal("ambiguous recovery accepted")
			}
			for _, name := range []string{seedTxJournalName, seeds[0].name, seeds[0].name + ".enrich_bak"} {
				if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
					t.Fatalf("recovery evidence removed %s", name)
				}
			}
		})
	}
}
