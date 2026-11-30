//go:build windows

package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func TestQuoteCommand(t *testing.T) {
	path := `C:\Users\Test User\App.exe`
	if got := quoteCommand(path); got != `"`+path+`"` {
		t.Fatalf("quoteCommand = %q", got)
	}
}

func TestEscapeVB(t *testing.T) {
	if got := escapeVB(`C:\A "quoted" path`); got != `C:\A ""quoted"" path` {
		t.Fatalf("escapeVB = %q", got)
	}
}

func TestReplaceInstallationReplacesExistingDirectory(t *testing.T) {
	root := t.TempDir()
	destination := filepath.Join(root, "installed")
	staging := filepath.Join(root, "staging")
	if err := os.MkdirAll(destination, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(staging, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(destination, "old.txt"), []byte("old"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(staging, "new.txt"), []byte("new"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := replaceInstallation(staging, destination); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(destination, "new.txt")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(destination, "old.txt")); !os.IsNotExist(err) {
		t.Fatalf("old installation remains: %v", err)
	}
	if _, err := os.Stat(destination + ".previous"); !os.IsNotExist(err) {
		t.Fatalf("backup directory remains: %v", err)
	}
}

func useRenameStub(t *testing.T, stub func(from, to string) error) {
	t.Helper()
	previousRename, previousDelay := renamePath, renameDelay
	renamePath, renameDelay = stub, 0
	t.Cleanup(func() { renamePath, renameDelay = previousRename, previousDelay })
}

func makeInstallDirs(t *testing.T) (staging, destination string) {
	t.Helper()
	root := t.TempDir()
	destination = filepath.Join(root, "installed")
	staging = filepath.Join(root, "staging")
	for dir, file := range map[string]string{destination: "old.txt", staging: "new.txt"} {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, file), []byte(file), 0644); err != nil {
			t.Fatal(err)
		}
	}
	return staging, destination
}

func TestReplaceInstallationRetriesWhileOldFilesAreLocked(t *testing.T) {
	staging, destination := makeInstallDirs(t)
	locked := 3
	useRenameStub(t, func(from, to string) error {
		if from == destination && locked > 0 {
			locked--
			return &os.LinkError{Op: "rename", Old: from, New: to, Err: errors.New("access is denied")}
		}
		return os.Rename(from, to)
	})
	if err := replaceInstallation(staging, destination); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(destination, "new.txt")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(destination, "old.txt")); !os.IsNotExist(err) {
		t.Fatalf("old installation remains: %v", err)
	}
}

func TestReplaceInstallationRestoresOldVersionWhenLockPersists(t *testing.T) {
	staging, destination := makeInstallDirs(t)
	useRenameStub(t, func(from, to string) error {
		if from == staging {
			return &os.LinkError{Op: "rename", Old: from, New: to, Err: errors.New("access is denied")}
		}
		return os.Rename(from, to)
	})
	if err := replaceInstallation(staging, destination); err == nil {
		t.Fatal("persistent lock was reported as success")
	}
	if _, err := os.Stat(filepath.Join(destination, "old.txt")); err != nil {
		t.Fatalf("old installation was not restored: %v", err)
	}
}

func TestRenameWithRetryStopsWhenSourceIsMissing(t *testing.T) {
	calls := 0
	useRenameStub(t, func(from, to string) error {
		calls++
		return &os.LinkError{Op: "rename", Old: from, New: to, Err: fs.ErrNotExist}
	})
	if err := renameWithRetry("missing", "target"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("err = %v", err)
	}
	if calls != 1 {
		t.Fatalf("missing source was retried %d times", calls)
	}
}

func TestValidatePayloadRequiresApplicationAndUninstaller(t *testing.T) {
	directory := t.TempDir()
	if err := validatePayload(directory); err == nil {
		t.Fatal("empty payload was accepted")
	}
	for _, name := range []string{application + ".exe", "Uninstall " + application + ".exe"} {
		if err := os.WriteFile(filepath.Join(directory, name), []byte("binary"), 0755); err != nil {
			t.Fatal(err)
		}
	}
	if err := validatePayload(directory); err != nil {
		t.Fatal(err)
	}
}
