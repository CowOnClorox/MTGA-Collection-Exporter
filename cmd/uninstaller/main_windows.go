//go:build windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/CowOnClorox/MTGA-Collection-Exporter/internal/winui"
)

const (
	application  = "MTGA Collection Exporter"
	uninstallKey = `HKCU\Software\Microsoft\Windows\CurrentVersion\Uninstall\MTGACollectionExporter`
)

func main() {
	prompt := "Remove " + application + " from this Windows account?\r\n\r\n" +
		"Collection history and cached metadata will be kept."
	if winui.MessageBox(0, prompt, "Uninstall "+application, 0x24) != 6 {
		return
	}
	if err := uninstall(); err != nil {
		winui.MessageBox(0, err.Error(), "Uninstall failed", 0x10)
		return
	}
	message := application + " will finish removing its program files.\r\n\r\n" +
		"Cached metadata and history remain in %LOCALAPPDATA%\\" + application + "."
	winui.MessageBox(0, message, "Uninstall scheduled", 0x40)
}

func uninstall() error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	installDir := filepath.Dir(self)
	expectedDir, err := expectedInstallDirectory()
	if err != nil {
		return err
	}
	if !sameDirectory(installDir, expectedDir) {
		return fmt.Errorf("the uninstaller must run from %s", expectedDir)
	}
	appExecutable := filepath.Join(installDir, application+".exe")
	if info, err := os.Stat(appExecutable); err != nil || info.IsDir() {
		return fmt.Errorf("the application executable was not found beside the uninstaller")
	}

	stopApplication()
	removeShortcuts()
	removeRegistration()
	return scheduleRemoval(installDir)
}

func expectedInstallDirectory() (string, error) {
	localAppData := strings.TrimSpace(os.Getenv("LOCALAPPDATA"))
	if localAppData == "" {
		return "", fmt.Errorf("LOCALAPPDATA is unavailable")
	}
	return filepath.Join(localAppData, "Programs", application), nil
}

func sameDirectory(left, right string) bool {
	left, leftErr := filepath.Abs(filepath.Clean(left))
	right, rightErr := filepath.Abs(filepath.Clean(right))
	return leftErr == nil && rightErr == nil && strings.EqualFold(left, right)
}

func stopApplication() {
	command := exec.Command("taskkill.exe", "/IM", application+".exe", "/T", "/F")
	winui.HideWindow(command)
	_ = command.Run()
}

func removeShortcuts() {
	if userProfile := strings.TrimSpace(os.Getenv("USERPROFILE")); userProfile != "" {
		_ = os.Remove(filepath.Join(userProfile, "Desktop", application+".lnk"))
	}
	if appData := strings.TrimSpace(os.Getenv("APPDATA")); appData != "" {
		_ = os.Remove(filepath.Join(appData, "Microsoft", "Windows", "Start Menu", "Programs", application+".lnk"))
	}
}

func removeRegistration() {
	command := exec.Command("reg.exe", "delete", uninstallKey, "/f")
	winui.HideWindow(command)
	_ = command.Run()
}

func scheduleRemoval(installDir string) error {
	scriptFile, err := os.CreateTemp("", "mtga-exporter-remove-*.cmd")
	if err != nil {
		return err
	}
	scriptPath := scriptFile.Name()
	content := removalScript(installDir)
	if _, err := scriptFile.WriteString(content); err != nil {
		scriptFile.Close()
		_ = os.Remove(scriptPath)
		return err
	}
	if err := scriptFile.Close(); err != nil {
		_ = os.Remove(scriptPath)
		return err
	}
	command := exec.Command("cmd.exe", "/d", "/s", "/c", `"`+scriptPath+`"`)
	winui.HideWindow(command)
	if err := command.Start(); err != nil {
		_ = os.Remove(scriptPath)
		return err
	}
	return nil
}

func removalScript(installDir string) string {
	return fmt.Sprintf(
		"@echo off\r\n"+
			"for /l %%%%i in (1,1,10) do (\r\n"+
			"  timeout /t 1 /nobreak >nul\r\n"+
			"  rmdir /s /q \"%s\" 2>nul\r\n"+
			"  if not exist \"%s\" goto done\r\n"+
			")\r\n"+
			":done\r\n"+
			"del /q \"%%~f0\"\r\n",
		escapeBatch(installDir),
		escapeBatch(installDir),
	)
}

func escapeBatch(value string) string {
	return strings.ReplaceAll(value, "%", "%%")
}
