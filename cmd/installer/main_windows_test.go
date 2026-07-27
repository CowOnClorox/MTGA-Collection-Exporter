//go:build windows

package main

import (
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
