//go:build windows

package main

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestRemovalScriptQuotesAndEscapesInstallDirectory(t *testing.T) {
	path := `C:\Users\100% User\Programs\MTGA Collection Exporter`
	script := removalScript(path)
	escaped := `C:\Users\100%% User\Programs\MTGA Collection Exporter`
	if strings.Count(script, `"`+escaped+`"`) != 2 {
		t.Fatalf("install path was not safely embedded:\n%s", script)
	}
	if !strings.Contains(script, `del /q "%~f0"`) {
		t.Fatalf("script does not remove itself:\n%s", script)
	}
}

func TestEscapeBatch(t *testing.T) {
	if got := escapeBatch(`C:\100%\App`); got != `C:\100%%\App` {
		t.Fatalf("escapeBatch = %q", got)
	}
}

func TestExpectedInstallDirectory(t *testing.T) {
	root := t.TempDir()
	t.Setenv("LOCALAPPDATA", root)
	want := filepath.Join(root, "Programs", application)
	got, err := expectedInstallDirectory()
	if err != nil {
		t.Fatal(err)
	}
	if !sameDirectory(got, want) {
		t.Fatalf("install directory = %q, want %q", got, want)
	}
	if sameDirectory(got, filepath.Join(root, "Downloads", application)) {
		t.Fatal("portable directory was accepted as the installed location")
	}
}

func TestExpectedInstallDirectoryRequiresLocalAppData(t *testing.T) {
	t.Setenv("LOCALAPPDATA", "")
	if _, err := expectedInstallDirectory(); err == nil {
		t.Fatal("missing LOCALAPPDATA was accepted")
	}
}
