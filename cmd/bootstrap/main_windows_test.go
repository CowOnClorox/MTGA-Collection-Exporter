//go:build windows

package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestVersionValidation(t *testing.T) {
	for _, value := range []string{"1.0.0", "v1.0.1", "10.20.30"} {
		if !validVersion(value) {
			t.Errorf("valid version rejected: %q", value)
		}
	}
	for _, value := range []string{"", "1", "1.2", "1.2.3.4", "1.x.3", "1.-1.3", "1.+1.3", "01.2.3"} {
		if validVersion(value) {
			t.Errorf("invalid version accepted: %q", value)
		}
	}
	if safeVersion("../../bad") != "latest" || safeVersion("v1.0.0") != "1.0.0" {
		t.Fatal("safeVersion did not sanitize input")
	}
}

func TestDecodeManifestRejectsOversizedInput(t *testing.T) {
	var manifest manifest
	if err := decodeManifest(strings.NewReader(`{"version":"1.0.0"}`), &manifest); err != nil {
		t.Fatal(err)
	}
	oversized := strings.NewReader(strings.Repeat(" ", (1<<20)+1))
	if err := decodeManifest(oversized, &manifest); err == nil {
		t.Fatal("oversized manifest was accepted")
	}
}

func TestTrustedDownloadURL(t *testing.T) {
	valid := "https://github.com/CowOnClorox/MTGA-Collection-Exporter/releases/download/v1.0.0/setup.exe"
	if !trustedDownloadURL(valid) {
		t.Fatal("official release URL was rejected")
	}
	for _, value := range []string{
		"http://github.com/CowOnClorox/MTGA-Collection-Exporter/releases/download/v1/setup.exe",
		"https://user@github.com/CowOnClorox/MTGA-Collection-Exporter/releases/download/v1/setup.exe",
		"https://github.com/other/repository/releases/download/v1/setup.exe",
		"https://github.example/CowOnClorox/MTGA-Collection-Exporter/releases/download/v1/setup.exe",
	} {
		if trustedDownloadURL(value) {
			t.Errorf("untrusted URL was accepted: %s", value)
		}
	}
}

func TestDownloadRejectsOversizedFileAndRemovesPartialOutput(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		_, _ = io.WriteString(response, "123456789")
	}))
	defer server.Close()

	path := filepath.Join(t.TempDir(), "setup.exe")
	if err := download(context.Background(), server.URL, path, 8); err == nil {
		t.Fatal("oversized installer was accepted")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("partial installer remains: %v", err)
	}
	if err := download(context.Background(), server.URL, path, 9); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "123456789" {
		t.Fatalf("downloaded data = %q, error = %v", data, err)
	}
}

func TestValidSHA256(t *testing.T) {
	if !validSHA256(strings.Repeat("a", 64)) {
		t.Fatal("valid checksum was rejected")
	}
	for _, value := range []string{"", strings.Repeat("a", 63), strings.Repeat("z", 64)} {
		if validSHA256(value) {
			t.Errorf("invalid checksum was accepted: %q", value)
		}
	}
}

func TestHTTPClientRejectsRedirectDowngrade(t *testing.T) {
	client := newHTTPClient(time.Second)
	secure := &http.Request{URL: &url.URL{Scheme: "https", Host: "example.com"}}
	downgrade := &http.Request{URL: &url.URL{Scheme: "http", Host: "example.com"}}
	if err := client.CheckRedirect(downgrade, []*http.Request{secure}); err == nil {
		t.Fatal("HTTPS downgrade was accepted")
	}
}
