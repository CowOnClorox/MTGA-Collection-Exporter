package core

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestExportPipelineAndSuspiciousSnapshotProtection(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:6842")
	if err != nil {
		t.Skipf("tracker test port is unavailable: %v", err)
	}
	var mu sync.Mutex
	owned := 4
	handler := http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		response.Header().Set("Content-Type", "application/json")
		mu.Lock()
		quantity := owned
		mu.Unlock()
		switch request.URL.Path {
		case "/status":
			_ = json.NewEncoder(response).Encode(StatusResponse{IsRunning: true, DaemonVersion: "test"})
		case "/cards":
			_ = json.NewEncoder(response).Encode(CardsResponse{Cards: []OwnedCard{{GrpID: 101, Owned: quantity}}})
		case "/allCards":
			_ = json.NewEncoder(response).Encode(AllCardsResponse{Cards: []LocalCard{{GrpID: 101, Title: "Test Card", ExpansionCode: "TST"}}})
		default:
			http.NotFound(response, request)
		}
	})
	server := &http.Server{Handler: handler}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })

	root := t.TempDir()
	paths := testPaths(t, root)
	if err := os.WriteFile(paths.Snapshot, []byte("{invalid"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(paths.Cache, []byte("{invalid"), 0644); err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(root, "output")
	options := ExportOptions{
		Profile:         Profile{ID: "basic-printings", Name: "Basic"},
		OutputDir:       output,
		BackupRetention: 20,
	}
	result, err := Export(context.Background(), paths, options, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(result.OutputPath)
	if err != nil {
		t.Fatal(err)
	}
	csv := string(data)
	if !strings.Contains(csv, "arena_id,quantity,name,set") || !strings.Contains(csv, "101,4,Test Card,tst") {
		t.Fatalf("unexpected CSV:\n%s", csv)
	}
	if result.Stats.TotalCopies != 4 || result.Stats.UniqueNames != 1 || result.SnapshotPath == "" {
		t.Fatalf("unexpected export result: %+v", result)
	}
	if result.Rows != 1 || result.RowCopies != 4 || result.RowColors["Colorless"] != 4 {
		t.Fatalf("exported rows = %d, copies = %d, colours = %v; want 1 row of 4 colourless copies", result.Rows, result.RowCopies, result.RowColors)
	}
	if len(result.Warnings) == 0 || !strings.Contains(result.Warnings[0], "unreadable collection snapshot") {
		t.Fatalf("corrupt snapshot warning is missing: %v", result.Warnings)
	}
	preserved, err := filepath.Glob(paths.Snapshot + ".invalid-*")
	if err != nil || len(preserved) != 1 {
		t.Fatalf("corrupt snapshot was not preserved: %v, %v", preserved, err)
	}
	preserved, err = filepath.Glob(paths.Cache + ".invalid-*")
	if err != nil || len(preserved) != 1 {
		t.Fatalf("corrupt cache was not preserved: %v, %v", preserved, err)
	}
	for _, path := range []string{
		paths.Snapshot,
		filepath.Join(paths.Root, "last_stats.json"),
		filepath.Join(paths.Root, "last_dashboard.html"),
	} {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("expected output %q was not created: %v", path, err)
		}
	}

	mu.Lock()
	owned = 1
	mu.Unlock()
	suspicious, err := Export(context.Background(), paths, options, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(suspicious.OutputPath, "_SUSPICIOUS.csv") {
		t.Fatalf("suspicious output path = %q", suspicious.OutputPath)
	}
	trusted, err := LoadLatestSnapshot(paths)
	if err != nil {
		t.Fatal(err)
	}
	if trusted.TotalCopies != 4 {
		t.Fatalf("trusted snapshot was replaced with %d copies", trusted.TotalCopies)
	}
}

func testPaths(t *testing.T, root string) Paths {
	t.Helper()
	paths := Paths{
		Root:     root,
		Runtime:  filepath.Join(root, "runtime"),
		Daemon:   filepath.Join(root, "runtime", "daemon"),
		Logs:     filepath.Join(root, "logs"),
		History:  filepath.Join(root, "history"),
		Backups:  filepath.Join(root, "backups"),
		Profiles: filepath.Join(root, "profiles"),
		Settings: filepath.Join(root, "settings.json"),
		Cache:    filepath.Join(root, "runtime", "cache.json"),
		Snapshot: filepath.Join(root, "history", "latest_snapshot.json"),
		AppLog:   filepath.Join(root, "logs", "test.log"),
	}
	for _, directory := range []string{
		paths.Runtime,
		paths.Daemon,
		paths.Logs,
		paths.History,
		paths.Backups,
		paths.Profiles,
	} {
		if err := os.MkdirAll(directory, 0755); err != nil {
			t.Fatal(err)
		}
	}
	return paths
}
