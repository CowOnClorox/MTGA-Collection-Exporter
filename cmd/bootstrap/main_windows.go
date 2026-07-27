//go:build windows

package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/CowOnClorox/MTGA-Collection-Exporter/internal/winui"
)

const manifestURL = "https://github.com/CowOnClorox/MTGA-Collection-Exporter/releases/latest/download/update-manifest.json"

type manifest struct {
	Version     string `json:"version"`
	DownloadURL string `json:"download_url"`
	SHA256      string `json:"sha256"`
}

func msg(text, title string, flags uintptr) int {
	return winui.MessageBox(0, text, title, flags)
}

func main() {
	if msg("Download and install the latest MTGA Collection Exporter release from GitHub?", "MTGA Collection Exporter Online Installer", 0x44) != 6 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	m, err := fetchManifest(ctx)
	if err != nil {
		msg(err.Error(), "Download failed", 0x10)
		return
	}
	if !trustedDownloadURL(m.DownloadURL) {
		msg("The release manifest contains an unexpected download location.", "Security check failed", 0x10)
		return
	}
	if !validSHA256(m.SHA256) {
		msg("The release manifest does not contain a valid SHA-256 checksum.", "Security check failed", 0x10)
		return
	}
	temporary, err := os.CreateTemp("", "MTGA-Collection-Exporter-Offline-Setup-x64-"+safeVersion(m.Version)+"-*.exe")
	if err != nil {
		msg(err.Error(), "Download failed", 0x10)
		return
	}
	dst := temporary.Name()
	if err := temporary.Close(); err != nil {
		_ = os.Remove(dst)
		msg(err.Error(), "Download failed", 0x10)
		return
	}
	if err := download(ctx, m.DownloadURL, dst, 100<<20); err != nil {
		_ = os.Remove(dst)
		msg(err.Error(), "Download failed", 0x10)
		return
	}
	actual, err := fileSHA256(dst)
	if err != nil || !strings.EqualFold(actual, strings.TrimSpace(m.SHA256)) {
		_ = os.Remove(dst)
		msg("The downloaded installer failed SHA-256 verification.", "Security check failed", 0x10)
		return
	}
	cmd := exec.Command(dst)
	cmd.Dir = filepath.Dir(dst)
	if err := cmd.Run(); err != nil {
		msg(err.Error(), "Could not launch installer", 0x10)
	}
	_ = os.Remove(dst)
}

func fetchManifest(ctx context.Context) (manifest, error) {
	var m manifest
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, manifestURL, nil)
	if err != nil {
		return m, err
	}
	req.Header.Set("User-Agent", "MTGA-Collection-Exporter-Online-Installer")
	client := newHTTPClient(30 * time.Second)
	resp, err := client.Do(req)
	if err != nil {
		return m, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return m, fmt.Errorf("GitHub returned HTTP %d", resp.StatusCode)
	}
	if err := decodeManifest(resp.Body, &m); err != nil {
		return m, err
	}
	if !validVersion(m.Version) || m.DownloadURL == "" {
		return m, errors.New("the latest release manifest is incomplete")
	}
	return m, nil
}

func decodeManifest(reader io.Reader, manifest *manifest) error {
	const maxManifestBytes = 1 << 20
	data, err := io.ReadAll(io.LimitReader(reader, maxManifestBytes+1))
	if err != nil {
		return err
	}
	if len(data) > maxManifestBytes {
		return errors.New("the release manifest is too large")
	}
	if err := json.Unmarshal(data, manifest); err != nil {
		return err
	}
	return nil
}

func download(ctx context.Context, url, path string, max int64) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "MTGA-Collection-Exporter-Online-Installer")
	client := newHTTPClient(10 * time.Minute)
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("download returned HTTP %d", resp.StatusCode)
	}
	if resp.ContentLength > max {
		return errors.New("the installer exceeds the maximum expected size")
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0700)
	if err != nil {
		return err
	}
	n, err := io.Copy(f, io.LimitReader(resp.Body, max+1))
	if err != nil {
		_ = f.Close()
		_ = os.Remove(path)
		return err
	}
	if n > max {
		_ = f.Close()
		_ = os.Remove(path)
		return errors.New("the installer exceeds the maximum expected size")
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		_ = os.Remove(path)
		return err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(path)
		return err
	}
	return nil
}

func newHTTPClient(timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout: timeout,
		CheckRedirect: func(request *http.Request, previous []*http.Request) error {
			if len(previous) >= 5 {
				return fmt.Errorf("stopped after %d redirects", len(previous))
			}
			if len(previous) > 0 &&
				previous[0].URL.Scheme == "https" &&
				request.URL.Scheme != "https" {
				return fmt.Errorf("refusing redirect from HTTPS to %s", request.URL.Scheme)
			}
			return nil
		},
	}
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func safeVersion(s string) string {
	s = strings.TrimPrefix(strings.TrimSpace(s), "v")
	if !validVersion(s) {
		return "latest"
	}
	return s
}

func trustedDownloadURL(rawURL string) bool {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	return err == nil &&
		u.User == nil &&
		u.Scheme == "https" &&
		strings.EqualFold(u.Host, "github.com") &&
		strings.HasPrefix(u.Path, "/CowOnClorox/MTGA-Collection-Exporter/releases/")
}

func validSHA256(value string) bool {
	value = strings.TrimSpace(value)
	if len(value) != 64 {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

func validVersion(value string) bool {
	parts := strings.Split(strings.TrimPrefix(strings.TrimSpace(value), "v"), ".")
	if len(parts) != 3 {
		return false
	}
	for _, part := range parts {
		if part == "" || (len(part) > 1 && part[0] == '0') {
			return false
		}
		for _, character := range part {
			if character < '0' || character > '9' {
				return false
			}
		}
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 {
			return false
		}
	}
	return true
}
