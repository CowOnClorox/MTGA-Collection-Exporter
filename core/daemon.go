package core

import (
	"archive/zip"
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

type DaemonSession struct {
	BaseURL string
	Port    int
	Version string
	Started bool
	Cmd     *exec.Cmd
	Warning string
	done    <-chan error
}

type githubRelease struct {
	TagName string        `json:"tag_name"`
	Assets  []githubAsset `json:"assets"`
}
type githubAsset struct {
	Name string `json:"name"`
	URL  string `json:"browser_download_url"`
	Size int64  `json:"size"`
}

const (
	maxArchiveEntries       = 10_000
	maxArchiveExtractedSize = uint64(1 << 30)
	daemonReadAttempts      = 12
)

var (
	errArenaInventoryUnavailable = errors.New("MTG Arena inventory is unavailable")
	daemonReadRetryDelay         = 500 * time.Millisecond
)

func probeDaemon(ctx context.Context, port int) (StatusResponse, error) {
	var st StatusResponse
	ctx2, cancel := context.WithTimeout(ctx, 700*time.Millisecond)
	defer cancel()
	err := doJSON(ctx2, "GET", fmt.Sprintf("http://localhost:%d/status", port), nil, &st)
	if err != nil {
		return st, err
	}
	if st.Error != "" {
		return st, errors.New(st.Error)
	}
	return st, nil
}

func FindDaemon(ctx context.Context) (int, StatusResponse, bool) {
	for p := DefaultPort; p < DefaultPort+12; p++ {
		c, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", p), 120*time.Millisecond)
		if err != nil {
			continue
		}
		_ = c.Close()
		if st, err := probeDaemon(ctx, p); err == nil {
			return p, st, true
		}
	}
	return 0, StatusResponse{}, false
}

func readText(path string) string {
	b, _ := os.ReadFile(path)
	return strings.TrimSpace(string(b))
}

func writeText(path, value string) error {
	return AtomicWrite(path, []byte(value), 0644)
}

func EnsureDaemon(ctx context.Context, p Paths, log *Logger, progress func(Progress)) (string, string, error) {
	exe := filepath.Join(p.Daemon, "mtga-tracker-daemon.exe")
	versionFile := filepath.Join(p.Runtime, "daemon_version.txt")
	checkFile := filepath.Join(p.Runtime, "daemon_update_checked.txt")
	installed := readText(versionFile)
	st, statErr := os.Stat(exe)
	complete := statErr == nil && st.Size() > 100000
	lastCheck, _ := time.Parse(time.RFC3339, readText(checkFile))
	if complete && time.Since(lastCheck) < 7*24*time.Hour {
		log.Logf("Using installed tracker daemon %s.", installed)
		return exe, installed, nil
	}
	reportProgress(progress, Progress{Percent: 4, Stage: "Checking tracker daemon", Detail: "Checking the latest compatible release..."})
	var rel githubRelease
	if err := doJSON(ctx, "GET", GitHubLatest, nil, &rel); err != nil {
		_ = writeText(checkFile, time.Now().Format(time.RFC3339))
		if complete {
			log.Logf("Daemon update check failed; using installed %s: %v", installed, err)
			return exe, installed, nil
		}
		return "", "", fmt.Errorf("could not check or install the tracker daemon: %w", err)
	}
	latest := strings.TrimPrefix(rel.TagName, "v")
	if latest == "" {
		err := errors.New("latest tracker release has no version")
		if complete {
			log.Logf("Daemon update check failed; using installed %s: %v", installed, err)
			return exe, installed, nil
		}
		return "", "", err
	}
	if complete && latest == installed {
		_ = writeText(checkFile, time.Now().Format(time.RFC3339))
		return exe, installed, nil
	}
	asset, checksumAsset := selectAssets(rel.Assets)
	if asset.URL == "" {
		if complete {
			log.Logf("No Windows daemon package found; using installed %s.", installed)
			return exe, installed, nil
		}
		return "", "", errors.New("latest tracker release has no recognised Windows x64 package")
	}
	reportProgress(progress, Progress{Percent: 6, Stage: "Downloading tracker daemon", Detail: asset.Name})
	actual, err := installDaemonUpdate(ctx, p, asset, checksumAsset, log)
	if err != nil {
		if complete {
			_ = writeText(checkFile, time.Now().Format(time.RFC3339))
			log.Logf("Daemon update failed; using installed %s: %v", installed, err)
			return exe, installed, nil
		}
		return "", "", err
	}
	for path, value := range map[string]string{
		versionFile: latest,
		checkFile:   time.Now().Format(time.RFC3339),
		filepath.Join(p.Runtime, "daemon_package.sha256"): actual,
	} {
		if err := writeText(path, value); err != nil {
			log.Logf("Could not write daemon state %s: %v", filepath.Base(path), err)
		}
	}
	log.Logf("Installed tracker daemon %s.", latest)
	return exe, latest, nil
}

func installDaemonUpdate(ctx context.Context, p Paths, asset, checksumAsset githubAsset, log *Logger) (string, error) {
	if !trustedDaemonAssetURL(asset.URL) {
		return "", errors.New("tracker release contains an untrusted asset URL")
	}
	work, err := os.MkdirTemp(p.Runtime, "daemon-update-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(work)

	downloadPath := filepath.Join(work, filepath.Base(asset.Name))
	maxBytes := int64(512 << 20)
	if asset.Size > 0 {
		if asset.Size > maxBytes {
			return "", errors.New("tracker daemon package exceeds the maximum size")
		}
		maxBytes = asset.Size + (1 << 20)
	}
	if err := downloadFile(ctx, asset.URL, downloadPath, maxBytes); err != nil {
		return "", err
	}
	actual, err := sha256File(downloadPath)
	if err != nil {
		return "", err
	}
	if checksumAsset.URL != "" {
		if !trustedDaemonAssetURL(checksumAsset.URL) {
			return "", errors.New("tracker release contains an untrusted checksum URL")
		}
		checkPath := filepath.Join(work, filepath.Base(checksumAsset.Name))
		if err := downloadFile(ctx, checksumAsset.URL, checkPath, 8<<20); err != nil {
			return "", fmt.Errorf("could not download tracker checksum: %w", err)
		}
		expected, ok := checksumForAsset(readText(checkPath), asset.Name)
		if !ok || !strings.EqualFold(expected, actual) {
			return "", errors.New("tracker daemon checksum did not match the publisher checksum")
		}
		log.Logf("Verified tracker daemon package SHA-256 %s.", actual)
	} else {
		log.Logf("Publisher checksum unavailable; recorded tracker daemon SHA-256 %s.", actual)
	}

	staged := filepath.Join(work, "install")
	if err := os.MkdirAll(staged, 0755); err != nil {
		return "", err
	}
	if strings.HasSuffix(strings.ToLower(asset.Name), ".zip") {
		extracted := filepath.Join(work, "extracted")
		if err := unzip(downloadPath, extracted); err != nil {
			return "", err
		}
		root, err := findDaemonRoot(extracted)
		if err != nil {
			return "", err
		}
		if err := copyDir(root, staged); err != nil {
			return "", err
		}
	} else if err := copyFile(downloadPath, filepath.Join(staged, "mtga-tracker-daemon.exe")); err != nil {
		return "", err
	}
	stagedExe := filepath.Join(staged, "mtga-tracker-daemon.exe")
	if info, err := os.Stat(stagedExe); err != nil || info.Size() <= 100000 {
		return "", errors.New("daemon installation is incomplete")
	}
	if err := replaceDirectory(staged, p.Daemon); err != nil {
		return "", fmt.Errorf("could not install tracker daemon: %w", err)
	}
	return actual, nil
}

func trustedDaemonAssetURL(rawURL string) bool {
	u, err := url.Parse(rawURL)
	return err == nil &&
		u.User == nil &&
		u.Scheme == "https" &&
		strings.EqualFold(u.Host, "github.com") &&
		strings.HasPrefix(u.Path, "/frcaton/mtga-tracker-daemon/releases/download/")
}

func checksumForAsset(contents, assetName string) (string, bool) {
	for _, line := range strings.Split(contents, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 || !validSHA256(fields[0]) {
			continue
		}
		name := strings.TrimPrefix(fields[len(fields)-1], "*")
		if strings.EqualFold(filepath.Base(name), filepath.Base(assetName)) {
			return fields[0], true
		}
	}
	return "", false
}

func findDaemonRoot(root string) (string, error) {
	found := ""
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if !info.IsDir() && strings.EqualFold(info.Name(), "mtga-tracker-daemon.exe") {
			found = filepath.Dir(path)
			return filepath.SkipAll
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	if found == "" {
		return "", errors.New("downloaded daemon archive does not contain mtga-tracker-daemon.exe")
	}
	return found, nil
}

func replaceDirectory(staged, destination string) error {
	backup := destination + ".previous"
	if err := os.RemoveAll(backup); err != nil {
		return err
	}
	hadExisting := false
	if _, err := os.Stat(destination); err == nil {
		if err := os.Rename(destination, backup); err != nil {
			return err
		}
		hadExisting = true
	} else if !os.IsNotExist(err) {
		return err
	}
	if err := os.Rename(staged, destination); err != nil {
		if hadExisting {
			_ = os.Rename(backup, destination)
		}
		return err
	}
	if hadExisting {
		return os.RemoveAll(backup)
	}
	return nil
}

func selectAssets(a []githubAsset) (githubAsset, githubAsset) {
	var candidates []githubAsset
	var checksum githubAsset
	for _, x := range a {
		n := strings.ToLower(x.Name)
		if strings.Contains(n, "sha256") || strings.Contains(n, "checksums") {
			checksum = x
		}
		if (strings.HasSuffix(n, ".zip") || strings.HasSuffix(n, ".exe")) && strings.Contains(n, "windows") {
			candidates = append(candidates, x)
		}
	}
	if len(candidates) == 0 {
		for _, x := range a {
			n := strings.ToLower(x.Name)
			if strings.HasSuffix(n, ".zip") && (strings.Contains(n, "win") || strings.Contains(n, "x64")) {
				candidates = append(candidates, x)
			}
		}
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		ni, nj := strings.ToLower(candidates[i].Name), strings.ToLower(candidates[j].Name)
		si, sj := 0, 0
		if strings.Contains(ni, "x64") || strings.Contains(ni, "win64") {
			si += 4
		}
		if strings.HasSuffix(ni, ".zip") {
			si += 2
		}
		if strings.Contains(nj, "x64") || strings.Contains(nj, "win64") {
			sj += 4
		}
		if strings.HasSuffix(nj, ".zip") {
			sj += 2
		}
		return si > sj
	})
	if len(candidates) > 0 {
		return candidates[0], checksum
	}
	return githubAsset{}, checksum
}

func downloadFile(ctx context.Context, url, path string, maxBytes int64) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", AppName+"/"+AppVersion)
	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("download failed: HTTP %d", resp.StatusCode)
	}
	if resp.ContentLength > maxBytes {
		return fmt.Errorf("download exceeds %d bytes", maxBytes)
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, "."+filepath.Base(path)+".download-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	n, err := io.Copy(f, io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		_ = f.Close()
		return err
	}
	if n > maxBytes {
		_ = f.Close()
		return fmt.Errorf("download exceeds %d bytes", maxBytes)
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return atomicReplace(tmp, path)
}
func sha256File(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err = io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
func unzip(src, dst string) error {
	r, err := zip.OpenReader(src)
	if err != nil {
		return err
	}
	defer r.Close()
	if len(r.File) > maxArchiveEntries {
		return fmt.Errorf("archive contains too many entries: %d", len(r.File))
	}
	base, err := filepath.Abs(dst)
	if err != nil {
		return err
	}
	var declaredSize uint64
	var writtenSize uint64
	for _, f := range r.File {
		// Reject parent-directory components before deriving a filesystem path.
		// Keep this check adjacent to the archive entry so both the runtime
		// protection and static analysis see that untrusted names are guarded.
		if strings.Contains(f.Name, "..") {
			return fmt.Errorf("archive contains unsafe path %q", f.Name)
		}
		declaredSize, err = checkedArchiveSize(declaredSize, f.UncompressedSize64)
		if err != nil {
			return err
		}
		clean, err := cleanArchivePath(f.Name)
		if err != nil {
			return err
		}
		if clean == "." {
			continue
		}
		unsupportedMode := f.Mode() & (os.ModeSymlink | os.ModeDevice | os.ModeNamedPipe | os.ModeSocket)
		if unsupportedMode != 0 {
			return fmt.Errorf("archive contains unsafe path %q", f.Name)
		}
		target := filepath.Join(base, clean)
		absPath, err := filepath.Abs(target)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(base, absPath)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
			return fmt.Errorf("archive path escapes destination: %q", f.Name)
		}
		target = absPath
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
			return err
		}
		in, err := f.Open()
		if err != nil {
			return err
		}
		mode := f.Mode().Perm()
		if mode == 0 {
			mode = 0644
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, mode)
		if err != nil {
			_ = in.Close()
			return err
		}
		remaining := maxArchiveExtractedSize - writtenSize
		written, copyErr := io.Copy(out, io.LimitReader(in, int64(remaining)+1))
		nextWrittenSize, sizeErr := checkedArchiveSize(writtenSize, uint64(written))
		closeOutErr := out.Close()
		closeInErr := in.Close()
		if copyErr != nil {
			return copyErr
		}
		if sizeErr != nil {
			return sizeErr
		}
		writtenSize = nextWrittenSize
		if closeOutErr != nil {
			return closeOutErr
		}
		if closeInErr != nil {
			return closeInErr
		}
	}
	return nil
}

func checkedArchiveSize(total, next uint64) (uint64, error) {
	if next > maxArchiveExtractedSize || total > maxArchiveExtractedSize-next {
		return total, fmt.Errorf("archive expands beyond %d bytes", maxArchiveExtractedSize)
	}
	return total + next, nil
}

func cleanArchivePath(name string) (string, error) {
	normalized := strings.ReplaceAll(name, "\\", "/")
	if strings.ContainsRune(normalized, 0) ||
		strings.HasPrefix(normalized, "/") ||
		hasWindowsDrivePrefix(normalized) {
		return "", fmt.Errorf("archive contains unsafe path %q", name)
	}
	clean := path.Clean(normalized)
	if clean == ".." || strings.HasPrefix(clean, "../") {
		return "", fmt.Errorf("archive path escapes destination: %q", name)
	}
	return filepath.FromSlash(clean), nil
}

func hasWindowsDrivePrefix(name string) bool {
	if len(name) < 2 || name[1] != ':' {
		return false
	}
	first := name[0]
	return first >= 'A' && first <= 'Z' || first >= 'a' && first <= 'z'
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
		return err
	}
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	_, e := io.Copy(out, in)
	c := out.Close()
	if e != nil {
		return e
	}
	return c
}
func copyDir(src, dst string) error {
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0755)
		}
		return copyFile(path, target)
	})
}

func StartDaemon(ctx context.Context, p Paths, log *Logger, progress func(Progress)) (*DaemonSession, error) {
	if port, st, ok := FindDaemon(ctx); ok {
		return &DaemonSession{BaseURL: fmt.Sprintf("http://localhost:%d", port), Port: port, Version: st.DaemonVersion}, nil
	}
	exe, ver, err := EnsureDaemon(ctx, p, log, progress)
	if err != nil {
		return nil, err
	}
	port, err := availableDaemonPort()
	if err != nil {
		return nil, err
	}
	stdout := filepath.Join(p.Logs, "daemon_stdout.log")
	stderr := filepath.Join(p.Logs, "daemon_stderr.log")
	out, err := os.OpenFile(stdout, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0644)
	if err != nil {
		return nil, err
	}
	erf, err := os.OpenFile(stderr, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0644)
	if err != nil {
		_ = out.Close()
		return nil, err
	}
	cmd := exec.Command(exe, "-p", fmt.Sprint(port))
	cmd.Dir = filepath.Dir(exe)
	cmd.Stdout = out
	cmd.Stderr = erf
	cmd.SysProcAttr = hiddenSysProcAttr()
	if err := cmd.Start(); err != nil {
		_ = out.Close()
		_ = erf.Close()
		return nil, fmt.Errorf("windows could not start tracker daemon: %w", err)
	}
	_ = out.Close()
	_ = erf.Close()
	done := make(chan error, 1)
	go func() {
		done <- cmd.Wait()
		close(done)
	}()
	s := &DaemonSession{
		BaseURL: fmt.Sprintf("http://localhost:%d", port),
		Port:    port,
		Version: ver,
		Started: true,
		Cmd:     cmd,
		done:    done,
	}
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	timeout := time.NewTimer(10 * time.Second)
	defer timeout.Stop()
	for {
		select {
		case <-ctx.Done():
			s.stopProcess()
			return nil, ctx.Err()
		case err := <-done:
			if err == nil {
				err = errors.New("tracker daemon exited before startup")
			}
			return nil, fmt.Errorf("%w; see %s", err, stderr)
		case <-ticker.C:
			if st, probeErr := probeDaemon(ctx, port); probeErr == nil {
				s.Version = st.DaemonVersion
				s.Warning = scanDaemonWarning(stdout)
				log.Logf("Tracker API started on port %d, version %s.", port, s.Version)
				return s, nil
			}
		case <-timeout.C:
			s.stopProcess()
			return nil, fmt.Errorf("tracker daemon did not answer on localhost:%d; see %s", port, stderr)
		}
	}
}

func availableDaemonPort() (int, error) {
	for port := DefaultPort; port < DefaultPort+12; port++ {
		listener, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
		if err != nil {
			continue
		}
		_ = listener.Close()
		return port, nil
	}
	return 0, errors.New("no local port is available for the tracker daemon")
}

func scanDaemonWarning(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	re := regexp.MustCompile(`(?i)unity version.*not supported`)
	var lines []string
	for sc.Scan() {
		if re.MatchString(sc.Text()) {
			lines = append(lines, sc.Text())
		}
	}
	if len(lines) > 0 {
		return lines[len(lines)-1]
	}
	return ""
}

func (s *DaemonSession) Shutdown(ctx context.Context) {
	if s == nil || !s.Started {
		return
	}
	shutdownCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	_ = doJSON(shutdownCtx, http.MethodPost, s.BaseURL+"/shutdown", map[string]any{}, nil)
	timer := time.NewTimer(3 * time.Second)
	defer timer.Stop()
	select {
	case <-s.done:
	case <-ctx.Done():
		s.stopProcess()
	case <-timer.C:
		s.stopProcess()
	}
}

func (s *DaemonSession) stopProcess() {
	if s == nil || s.Cmd == nil || s.Cmd.Process == nil {
		return
	}
	_ = s.Cmd.Process.Kill()
	if s.done != nil {
		select {
		case <-s.done:
		case <-time.After(time.Second):
		}
	}
}

func (s *DaemonSession) ReadCollection(ctx context.Context) ([]OwnedCard, []LocalCard, error) {
	var cr CardsResponse
	if err := retryDaemonRead(ctx, func() error {
		cr = CardsResponse{}
		if err := doJSON(ctx, http.MethodGet, s.BaseURL+"/cards", nil, &cr); err != nil {
			return err
		}
		if cr.Error != "" {
			return errors.New(cr.Error)
		}
		if len(cr.Cards) == 0 {
			return fmt.Errorf("%w: tracker returned no owned cards", errArenaInventoryUnavailable)
		}
		return nil
	}); err != nil {
		return nil, nil, err
	}
	var ar AllCardsResponse
	if err := retryDaemonRead(ctx, func() error {
		ar = AllCardsResponse{}
		if err := doJSON(ctx, http.MethodGet, s.BaseURL+"/allCards", nil, &ar); err != nil {
			return err
		}
		if ar.Error != "" {
			return errors.New(ar.Error)
		}
		if len(ar.Cards) == 0 {
			return fmt.Errorf("%w: tracker returned no Arena card data", errArenaInventoryUnavailable)
		}
		return nil
	}); err != nil {
		return nil, nil, err
	}
	return cr.Cards, ar.Cards, nil
}

func retryDaemonRead(ctx context.Context, operation func() error) error {
	var lastErr error
	for attempt := 0; attempt < daemonReadAttempts; attempt++ {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		lastErr = operation()
		if lastErr == nil {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if !isRetryableDaemonReadError(lastErr) {
			return lastErr
		}
		if attempt == daemonReadAttempts-1 {
			break
		}
		timer := time.NewTimer(daemonReadRetryDelay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
	if isInventoryReadinessError(lastErr) {
		return fmt.Errorf("%w: %v", errArenaInventoryUnavailable, lastErr)
	}
	return lastErr
}

func isRetryableDaemonReadError(err error) bool {
	if err == nil {
		return false
	}
	if isInventoryReadinessError(err) {
		return true
	}
	var networkErr net.Error
	if errors.As(err, &networkErr) {
		return true
	}
	text := strings.ToLower(err.Error())
	return strings.Contains(text, "http 5") ||
		strings.Contains(text, "connection refused") ||
		strings.Contains(text, "connection reset") ||
		strings.Contains(text, "forcibly closed") ||
		strings.Contains(text, "process is not running")
}

func isInventoryReadinessError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, errArenaInventoryUnavailable) {
		return true
	}
	text := strings.ToLower(err.Error())
	referenceError := strings.Contains(text, "nullreferenceexception") ||
		strings.Contains(text, "object reference not set")
	return referenceError &&
		(strings.Contains(text, "inventoryservicewrapper") ||
			strings.Contains(text, "getinventoryservicewrapper") ||
			strings.Contains(text, "wrappercontroller"))
}
