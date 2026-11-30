//go:build windows

package main

import (
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/CowOnClorox/MTGA-Collection-Exporter/internal/winui"
)

var appVersion = "development"

const (
	publisher    = "CowOnClorox"
	application  = "MTGA Collection Exporter"
	uninstallKey = `HKCU\Software\Microsoft\Windows\CurrentVersion\Uninstall\MTGACollectionExporter`
)

//go:embed payload/*
var payload embed.FS

func main() {
	if winui.MessageBox(0, "Install "+application+" "+appVersion+" for this Windows account?", "Install "+application, 0x44) != 6 {
		return
	}
	executable, err := install()
	if err != nil {
		winui.MessageBox(0, err.Error(), "Installation failed", 0x10)
		return
	}
	if winui.MessageBox(0, "Installation complete. Launch "+application+" now?", "Installation complete", 0x44) == 6 {
		command := exec.Command(executable)
		command.Dir = filepath.Dir(executable)
		if err := command.Start(); err != nil {
			winui.MessageBox(0, err.Error(), "Could not launch application", 0x10)
		}
	}
}

func install() (string, error) {
	localAppData := strings.TrimSpace(os.Getenv("LOCALAPPDATA"))
	if localAppData == "" {
		return "", fmt.Errorf("LOCALAPPDATA is unavailable")
	}
	installDir := filepath.Join(localAppData, "Programs", application)
	if err := os.MkdirAll(filepath.Dir(installDir), 0755); err != nil {
		return "", err
	}
	staging, err := os.MkdirTemp(filepath.Dir(installDir), ".mtga-exporter-install-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(staging)
	if err := installPayload(staging); err != nil {
		return "", err
	}
	if err := validatePayload(staging); err != nil {
		return "", err
	}
	stopInstalledApplication()
	if err := replaceInstallation(staging, installDir); err != nil {
		return "", fmt.Errorf("could not replace the installed application in %s. Close any window or program using that folder, then run Setup again: %w", installDir, err)
	}
	executable := filepath.Join(installDir, application+".exe")
	uninstaller := filepath.Join(installDir, "Uninstall "+application+".exe")
	if err := createShortcuts(executable, installDir); err != nil {
		return "", fmt.Errorf("could not create shortcuts: %w", err)
	}
	if err := registerInstallation(executable, uninstaller, installDir); err != nil {
		return "", fmt.Errorf("could not register installation: %w", err)
	}
	return executable, nil
}

func validatePayload(directory string) error {
	for _, name := range []string{
		application + ".exe",
		"Uninstall " + application + ".exe",
	} {
		info, err := os.Stat(filepath.Join(directory, name))
		if err != nil || info.IsDir() || info.Size() == 0 {
			return fmt.Errorf("installer payload is missing %s", name)
		}
	}
	return nil
}

func stopInstalledApplication() {
	command := exec.Command("taskkill.exe", "/IM", application+".exe", "/T", "/F")
	winui.HideWindow(command)
	_ = command.Run()
}

// Windows can keep a just-stopped executable locked for a moment, and
// antivirus scans freshly written files, so folder moves are retried.
var (
	renamePath    = os.Rename
	renameRetries = 20
	renameDelay   = 500 * time.Millisecond
)

func renameWithRetry(from, to string) error {
	var err error
	for attempt := 1; attempt <= renameRetries; attempt++ {
		if err = renamePath(from, to); err == nil || errors.Is(err, fs.ErrNotExist) {
			return err
		}
		if attempt < renameRetries {
			time.Sleep(renameDelay)
		}
	}
	return err
}

func replaceInstallation(staging, destination string) error {
	backup := destination + ".previous"
	if err := os.RemoveAll(backup); err != nil {
		return err
	}
	hadExisting := false
	if _, err := os.Stat(destination); err == nil {
		if err := renameWithRetry(destination, backup); err != nil {
			return err
		}
		hadExisting = true
	} else if !os.IsNotExist(err) {
		return err
	}
	if err := renameWithRetry(staging, destination); err != nil {
		if hadExisting {
			_ = renameWithRetry(backup, destination)
		}
		return err
	}
	if hadExisting {
		return os.RemoveAll(backup)
	}
	return nil
}

func installPayload(destination string) error {
	if err := os.MkdirAll(destination, 0755); err != nil {
		return err
	}
	return fs.WalkDir(payload, "payload", func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		relative, err := filepath.Rel("payload", filepath.FromSlash(path))
		if err != nil || relative == "." {
			return err
		}
		target := filepath.Join(destination, relative)
		if entry.IsDir() {
			return os.MkdirAll(target, 0755)
		}
		data, err := payload.ReadFile(path)
		if err != nil {
			return err
		}
		mode := os.FileMode(0644)
		if strings.EqualFold(filepath.Ext(entry.Name()), ".exe") {
			mode = 0755
		}
		if err := os.WriteFile(target, data, mode); err != nil {
			return fmt.Errorf("write %s: %w", entry.Name(), err)
		}
		return nil
	})
}

func createShortcuts(executable, installDir string) error {
	appData := strings.TrimSpace(os.Getenv("APPDATA"))
	userProfile := strings.TrimSpace(os.Getenv("USERPROFILE"))
	if appData == "" || userProfile == "" {
		return fmt.Errorf("APPDATA or USERPROFILE is unavailable")
	}
	startMenu := filepath.Join(appData, "Microsoft", "Windows", "Start Menu", "Programs", application+".lnk")
	desktop := filepath.Join(userProfile, "Desktop", application+".lnk")
	if err := os.MkdirAll(filepath.Dir(startMenu), 0755); err != nil {
		return err
	}
	scriptFile, err := os.CreateTemp("", "mtga-exporter-shortcuts-*.vbs")
	if err != nil {
		return err
	}
	scriptPath := scriptFile.Name()
	defer os.Remove(scriptPath)
	script := fmt.Sprintf(
		"Set shell=CreateObject(\"WScript.Shell\")\r\n"+
			"For Each path In Array(\"%s\",\"%s\")\r\n"+
			"Set shortcut=shell.CreateShortcut(path)\r\n"+
			"shortcut.TargetPath=\"%s\"\r\n"+
			"shortcut.WorkingDirectory=\"%s\"\r\n"+
			"shortcut.IconLocation=\"%s,0\"\r\n"+
			"shortcut.Description=\"Export a live MTG Arena collection to CSV\"\r\n"+
			"shortcut.Save\r\n"+
			"Next\r\n",
		escapeVB(startMenu),
		escapeVB(desktop),
		escapeVB(executable),
		escapeVB(installDir),
		escapeVB(executable),
	)
	if _, err := scriptFile.WriteString(script); err != nil {
		scriptFile.Close()
		return err
	}
	if err := scriptFile.Close(); err != nil {
		return err
	}
	command := exec.Command("wscript.exe", scriptPath)
	winui.HideWindow(command)
	return command.Run()
}

func registerInstallation(executable, uninstaller, installDir string) error {
	values := [][3]string{
		{"DisplayName", "REG_SZ", application},
		{"DisplayVersion", "REG_SZ", appVersion},
		{"Publisher", "REG_SZ", publisher},
		{"URLInfoAbout", "REG_SZ", "https://github.com/CowOnClorox/MTGA-Collection-Exporter"},
		{"InstallLocation", "REG_SZ", installDir},
		{"DisplayIcon", "REG_SZ", executable},
		{"UninstallString", "REG_SZ", quoteCommand(uninstaller)},
		{"NoModify", "REG_DWORD", "1"},
		{"NoRepair", "REG_DWORD", "1"},
	}
	for _, value := range values {
		command := exec.Command("reg.exe", "add", uninstallKey, "/f", "/v", value[0], "/t", value[1], "/d", value[2])
		winui.HideWindow(command)
		if output, err := command.CombinedOutput(); err != nil {
			return fmt.Errorf("%s: %w: %s", value[0], err, strings.TrimSpace(string(output)))
		}
	}
	return nil
}

func quoteCommand(path string) string {
	return `"` + path + `"`
}

func escapeVB(value string) string {
	return strings.ReplaceAll(value, `"`, `""`)
}
