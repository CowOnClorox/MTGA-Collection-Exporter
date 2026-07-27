package core

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (fn roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return fn(request)
}

func TestParseVersion(t *testing.T) {
	for _, test := range []struct {
		value string
		want  [3]int
		valid bool
	}{
		{value: "1.2.3", want: [3]int{1, 2, 3}, valid: true},
		{value: "v10.0.12", want: [3]int{10, 0, 12}, valid: true},
		{value: "1.2", valid: false},
		{value: "1.2.3.4", valid: false},
		{value: "1.-2.3", valid: false},
		{value: "1.+2.3", valid: false},
		{value: "01.2.3", valid: false},
		{value: "1.x.3", valid: false},
		{value: "", valid: false},
	} {
		got, err := parseVersion(test.value)
		if (err == nil) != test.valid {
			t.Errorf("parseVersion(%q) error = %v", test.value, err)
			continue
		}
		if test.valid && got != test.want {
			t.Errorf("parseVersion(%q) = %v, want %v", test.value, got, test.want)
		}
	}
}

func TestVersionGreater(t *testing.T) {
	for _, test := range []struct {
		candidate string
		current   string
		want      bool
	}{
		{candidate: "1.0.1", current: "1.0.0", want: true},
		{candidate: "1.0.0", current: "1.0.0", want: false},
		{candidate: "0.9.9", current: "1.0.0", want: false},
		{candidate: "10.0.0", current: "9.99.99", want: true},
	} {
		got, err := versionGreater(test.candidate, test.current)
		if err != nil {
			t.Fatal(err)
		}
		if got != test.want {
			t.Errorf("versionGreater(%q, %q) = %v, want %v", test.candidate, test.current, got, test.want)
		}
	}
	if _, err := versionGreater("latest", "1.0.0"); err == nil {
		t.Fatal("invalid candidate version was accepted")
	}
}

func TestUpdateManifestValidation(t *testing.T) {
	valid := UpdateManifest{
		Version:     "1.0.1",
		DownloadURL: "https://github.com/CowOnClorox/MTGA-Collection-Exporter/releases/download/v1.0.1/setup.exe",
		SHA256:      strings.Repeat("a", 64),
	}
	if err := valid.validate(); err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func(*UpdateManifest){
		"version": func(manifest *UpdateManifest) { manifest.Version = "2.2" },
		"scheme":  func(manifest *UpdateManifest) { manifest.DownloadURL = "http://example.com/setup.exe" },
		"host":    func(manifest *UpdateManifest) { manifest.DownloadURL = "https:///setup.exe" },
		"userinfo": func(manifest *UpdateManifest) {
			manifest.DownloadURL = "https://user@github.com/CowOnClorox/MTGA-Collection-Exporter/releases/download/v1.0.1/setup.exe"
		},
		"repository": func(manifest *UpdateManifest) {
			manifest.DownloadURL = "https://github.com/other/repository/releases/download/v1.0.1/setup.exe"
		},
		"checksum": func(manifest *UpdateManifest) { manifest.SHA256 = "not-a-checksum" },
	} {
		t.Run(name, func(t *testing.T) {
			manifest := valid
			mutate(&manifest)
			if err := manifest.validate(); err == nil {
				t.Fatal("invalid manifest was accepted")
			}
		})
	}
}

func TestDownloadFileLimitsSizeAndPreservesDestination(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		_, _ = io.WriteString(response, "123456789")
	}))
	defer server.Close()

	path := filepath.Join(t.TempDir(), "download.bin")
	if err := os.WriteFile(path, []byte("existing"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := downloadFile(context.Background(), server.URL, path, 8); err == nil {
		t.Fatal("oversized response was accepted")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "existing" {
		t.Fatalf("failed download replaced destination with %q", data)
	}
	if err := downloadFile(context.Background(), server.URL, path, 9); err != nil {
		t.Fatal(err)
	}
}

func TestDownloadAndVerifyUpdate(t *testing.T) {
	payload := []byte("verified installer")
	checksum := fmt.Sprintf("%x", sha256.Sum256(payload))
	previousClient := httpClient
	httpClient = &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode:    http.StatusOK,
			ContentLength: int64(len(payload)),
			Body:          io.NopCloser(strings.NewReader(string(payload))),
			Header:        make(http.Header),
			Request:       request,
		}, nil
	})}
	t.Cleanup(func() { httpClient = previousClient })

	path := filepath.Join(t.TempDir(), "setup.exe")
	manifest := UpdateManifest{
		Version:     "1.0.1",
		DownloadURL: "https://github.com/CowOnClorox/MTGA-Collection-Exporter/releases/download/v1.0.1/setup.exe",
		SHA256:      checksum,
	}
	if err := DownloadAndVerifyUpdate(context.Background(), manifest, path); err != nil {
		t.Fatal(err)
	}
	manifest.SHA256 = strings.Repeat("0", 64)
	if err := DownloadAndVerifyUpdate(context.Background(), manifest, path); err == nil {
		t.Fatal("checksum mismatch was accepted")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("failed update was not removed: %v", err)
	}
}
