package core

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
)

type UpdateManifest struct {
	Version     string `json:"version"`
	DownloadURL string `json:"download_url"`
	SHA256      string `json:"sha256"`
	Notes       string `json:"notes"`
}

func CheckAppUpdate(ctx context.Context, url string) (UpdateManifest, bool, error) {
	var m UpdateManifest
	if strings.TrimSpace(url) == "" {
		return m, false, errors.New("no application update feed is configured")
	}
	if err := doJSON(ctx, http.MethodGet, url, nil, &m); err != nil {
		return m, false, err
	}
	if err := m.validate(); err != nil {
		return m, false, err
	}
	newer, err := versionGreater(m.Version, AppVersion)
	return m, newer, err
}

func versionGreater(a, b string) (bool, error) {
	candidate, err := parseVersion(a)
	if err != nil {
		return false, fmt.Errorf("invalid version %q: %w", a, err)
	}
	current, err := parseVersion(b)
	if err != nil {
		return false, fmt.Errorf("invalid version %q: %w", b, err)
	}
	for i := range candidate {
		if candidate[i] != current[i] {
			return candidate[i] > current[i], nil
		}
	}
	return false, nil
}

func parseVersion(value string) ([3]int, error) {
	var version [3]int
	parts := strings.Split(strings.TrimPrefix(strings.TrimSpace(value), "v"), ".")
	if len(parts) != len(version) {
		return version, errors.New("expected major.minor.patch")
	}
	for i, part := range parts {
		if part == "" {
			return version, errors.New("version component is empty")
		}
		if len(part) > 1 && part[0] == '0' {
			return version, errors.New("version components cannot have leading zeroes")
		}
		for _, character := range part {
			if character < '0' || character > '9' {
				return version, errors.New("version components must contain only digits")
			}
		}
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 {
			return version, errors.New("version components must be non-negative integers")
		}
		version[i] = n
	}
	return version, nil
}

func (m UpdateManifest) validate() error {
	if _, err := parseVersion(m.Version); err != nil {
		return fmt.Errorf("update manifest has an invalid version: %w", err)
	}
	u, err := url.Parse(strings.TrimSpace(m.DownloadURL))
	if err != nil ||
		u.User != nil ||
		u.Scheme != "https" ||
		!strings.EqualFold(u.Host, "github.com") ||
		!strings.HasPrefix(u.Path, "/CowOnClorox/MTGA-Collection-Exporter/releases/") {
		return errors.New("update manifest has an untrusted download URL")
	}
	if !validSHA256(m.SHA256) {
		return errors.New("update manifest has an invalid SHA-256 checksum")
	}
	return nil
}

func validSHA256(value string) bool {
	value = strings.TrimSpace(value)
	if len(value) != 64 {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

func DownloadAndVerifyUpdate(ctx context.Context, m UpdateManifest, destination string) error {
	if err := m.validate(); err != nil {
		return err
	}
	if err := downloadFile(ctx, m.DownloadURL, destination, 200<<20); err != nil {
		return err
	}
	actual, err := sha256File(destination)
	if err != nil {
		return err
	}
	if !strings.EqualFold(actual, strings.TrimSpace(m.SHA256)) {
		_ = os.Remove(destination)
		return errors.New("downloaded application update failed SHA-256 verification")
	}
	return nil
}
