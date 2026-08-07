package core

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSelectAssetsPrefersWindowsX64Zip(t *testing.T) {
	asset, checksum := selectAssets([]githubAsset{
		{Name: "daemon-windows-x86.exe", URL: "x86"},
		{Name: "daemon-windows-x64.zip", URL: "x64"},
		{Name: "SHA256SUMS.txt", URL: "sums"},
	})
	if asset.URL != "x64" || checksum.URL != "sums" {
		t.Fatalf("selected asset=%+v checksum=%+v", asset, checksum)
	}
}

func TestTrustedDaemonAssetURL(t *testing.T) {
	valid := "https://github.com/frcaton/mtga-tracker-daemon/releases/download/v1.0/daemon-windows.zip"
	if !trustedDaemonAssetURL(valid) {
		t.Fatal("official release URL was rejected")
	}
	for _, value := range []string{
		"http://github.com/frcaton/mtga-tracker-daemon/releases/download/v1.0/file.zip",
		"https://user@github.com/frcaton/mtga-tracker-daemon/releases/download/v1.0/file.zip",
		"https://github.com/other/repository/releases/download/v1.0/file.zip",
		"https://github.example/frcaton/mtga-tracker-daemon/releases/download/v1.0/file.zip",
	} {
		if trustedDaemonAssetURL(value) {
			t.Errorf("untrusted URL was accepted: %s", value)
		}
	}
}

func TestChecksumForAsset(t *testing.T) {
	checksum := strings.Repeat("a", 64)
	contents := checksum + "  *daemon-windows.zip\n" + strings.Repeat("b", 64) + "  other.zip\n"
	got, ok := checksumForAsset(contents, "daemon-windows.zip")
	if !ok || got != checksum {
		t.Fatalf("checksum = %q, %v", got, ok)
	}
	if _, ok := checksumForAsset(contents, "missing.zip"); ok {
		t.Fatal("missing checksum was reported as present")
	}
}

func TestUnzipRejectsUnsafePaths(t *testing.T) {
	for name, entry := range map[string]string{
		"parent":         "../escape.txt",
		"nested parent":  "safe/../escape.txt",
		"windows parent": `..\escape.txt`,
		"unix absolute":  "/escape.txt",
		"drive absolute": `C:\escape.txt`,
		"drive relative": `C:escape.txt`,
		"UNC":            `\\server\share\escape.txt`,
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			archive := filepath.Join(dir, "payload.zip")
			createTestZip(t, archive, map[string]string{entry: "bad"})
			if err := unzip(archive, filepath.Join(dir, "output")); err == nil {
				t.Fatal("unsafe ZIP path was accepted")
			}
		})
	}
}

func TestCleanArchivePathNormalizesSeparators(t *testing.T) {
	got, err := cleanArchivePath(`directory\nested\file.txt`)
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join("directory", "nested", "file.txt")
	if got != want {
		t.Fatalf("cleanArchivePath = %q, want %q", got, want)
	}
}

func TestCheckedArchiveSizeEnforcesExtractionLimit(t *testing.T) {
	total, err := checkedArchiveSize(maxArchiveExtractedSize-1, 1)
	if err != nil || total != maxArchiveExtractedSize {
		t.Fatalf("boundary size = %d, %v", total, err)
	}
	if _, err := checkedArchiveSize(maxArchiveExtractedSize, 1); err == nil {
		t.Fatal("oversized archive was accepted")
	}
	if _, err := checkedArchiveSize(1, ^uint64(0)); err == nil {
		t.Fatal("overflowing archive size was accepted")
	}
}

func TestReadCollectionRetriesUntilArenaInventoryIsReady(t *testing.T) {
	previousDelay := daemonReadRetryDelay
	daemonReadRetryDelay = time.Millisecond
	t.Cleanup(func() { daemonReadRetryDelay = previousDelay })

	cardCalls := 0
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		response.Header().Set("Content-Type", "application/json")
		switch request.URL.Path {
		case "/cards":
			cardCalls++
			if cardCalls == 1 {
				_ = json.NewEncoder(response).Encode(CardsResponse{
					Error: "System.NullReferenceException: Object reference not set at GetInventoryServiceWrapper",
				})
				return
			}
			_ = json.NewEncoder(response).Encode(CardsResponse{Cards: []OwnedCard{{GrpID: 10, Owned: 4}}})
		case "/allCards":
			_ = json.NewEncoder(response).Encode(AllCardsResponse{Cards: []LocalCard{{GrpID: 10, Title: "Test Card"}}})
		default:
			http.NotFound(response, request)
		}
	}))
	defer server.Close()

	session := DaemonSession{BaseURL: server.URL}
	owned, cards, err := session.ReadCollection(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if cardCalls != 2 || len(owned) != 1 || len(cards) != 1 {
		t.Fatalf("calls = %d, owned = %+v, cards = %+v", cardCalls, owned, cards)
	}
}

func TestRetryDaemonReadClassifiesPersistentInventoryFailure(t *testing.T) {
	previousDelay := daemonReadRetryDelay
	daemonReadRetryDelay = 0
	t.Cleanup(func() { daemonReadRetryDelay = previousDelay })

	attempts := 0
	err := retryDaemonRead(context.Background(), func() error {
		attempts++
		return errors.New("System.NullReferenceException: Object reference not set at GetInventoryServiceWrapper")
	})
	if !errors.Is(err, errArenaInventoryUnavailable) {
		t.Fatalf("error = %v", err)
	}
	if attempts != daemonReadAttempts {
		t.Fatalf("attempts = %d, want %d", attempts, daemonReadAttempts)
	}
}

func TestRetryDaemonReadStopsOnCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	called := false
	err := retryDaemonRead(ctx, func() error {
		called = true
		return nil
	})
	if !errors.Is(err, context.Canceled) || called {
		t.Fatalf("error = %v, called = %v", err, called)
	}
}

func TestUnzipExtractsRegularFiles(t *testing.T) {
	dir := t.TempDir()
	archive := filepath.Join(dir, "payload.zip")
	createTestZip(t, archive, map[string]string{
		"daemon/mtga-tracker-daemon.exe": "binary",
		"daemon/config.json":             "{}",
	})
	destination := filepath.Join(dir, "output")
	if err := unzip(archive, destination); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(destination, "daemon", "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "{}" {
		t.Fatalf("extracted content = %q", data)
	}
}

func createTestZip(t *testing.T, path string, files map[string]string) {
	t.Helper()
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	writer := zip.NewWriter(file)
	for name, contents := range files {
		entry, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write([]byte(contents)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
}
