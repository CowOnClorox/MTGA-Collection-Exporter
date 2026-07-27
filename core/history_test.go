package core

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSaveBackupHandlesRetentionLargerThanHistory(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "collection.csv")
	if err := os.WriteFile(source, []byte("one"), 0644); err != nil {
		t.Fatal(err)
	}
	paths := Paths{Backups: filepath.Join(dir, "backups")}
	if err := os.MkdirAll(paths.Backups, 0755); err != nil {
		t.Fatal(err)
	}
	backup, err := SaveBackup(paths, source, 20)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(backup); err != nil {
		t.Fatalf("backup was not created: %v", err)
	}
}

func TestSaveBackupPrunesOnlyMatchingExports(t *testing.T) {
	dir := t.TempDir()
	paths := Paths{Backups: filepath.Join(dir, "backups")}
	if err := os.MkdirAll(paths.Backups, 0755); err != nil {
		t.Fatal(err)
	}
	alpha := filepath.Join(dir, "alpha.csv")
	beta := filepath.Join(dir, "alpha_changes.csv")
	if err := os.WriteFile(alpha, []byte("alpha"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(beta, []byte("beta"), 0644); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		if _, err := SaveBackup(paths, beta, 5); err != nil {
			t.Fatal(err)
		}
		time.Sleep(2 * time.Millisecond)
	}
	for i := 0; i < 4; i++ {
		if _, err := SaveBackup(paths, alpha, 2); err != nil {
			t.Fatal(err)
		}
		time.Sleep(2 * time.Millisecond)
	}
	entries, err := os.ReadDir(paths.Backups)
	if err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{}
	for _, entry := range entries {
		switch {
		case isBackupFor(entry.Name(), "alpha_changes", ".csv"):
			counts["beta"]++
		case isBackupFor(entry.Name(), "alpha", ".csv"):
			counts["alpha"]++
		}
	}
	if counts["alpha"] != 2 || counts["beta"] != 3 {
		t.Fatalf("backup counts = %v, want alpha=2 and beta=3", counts)
	}
}

func TestBackupMatcherRequiresAnExactBaseName(t *testing.T) {
	if !isBackupFor("collection_2026-07-27_120000.csv", "collection", ".csv") {
		t.Fatal("valid legacy backup was not matched")
	}
	if !isBackupFor("collection_2026-07-27_120000.123456789.csv", "collection", ".csv") {
		t.Fatal("valid nanosecond backup was not matched")
	}
	if isBackupFor("collection_changes_2026-07-27_120000.csv", "collection", ".csv") {
		t.Fatal("prefixed profile backup was incorrectly matched")
	}
	if isBackupFor("collection_not-a-date.csv", "collection", ".csv") {
		t.Fatal("invalid timestamp was matched")
	}
}

func TestRecentHistoryReturnsDefaultWhenMissing(t *testing.T) {
	got, err := RecentHistory(Paths{History: t.TempDir()}, 20)
	if err != nil {
		t.Fatal(err)
	}
	if got != "No collection history has been recorded yet." {
		t.Fatalf("RecentHistory = %q", got)
	}
}

func TestRecentHistoryReturnsReadErrors(t *testing.T) {
	history := t.TempDir()
	path := filepath.Join(history, "latest_changes.txt")
	if err := os.Mkdir(path, 0755); err != nil {
		t.Fatal(err)
	}
	if _, err := RecentHistory(Paths{History: history}, 20); err == nil {
		t.Fatal("history read error was ignored")
	}
}
