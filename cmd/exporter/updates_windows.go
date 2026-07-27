//go:build windows

package main

import (
	"context"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/CowOnClorox/MTGA-Collection-Exporter/core"
)

func startAutomaticUpdateCheck() {
	if app == nil || !app.settings.AutoCheckUpdates {
		return
	}
	if !app.settings.LastUpdateCheck.IsZero() && time.Since(app.settings.LastUpdateCheck) < 24*time.Hour {
		return
	}
	startUpdateCheck(false)
}

func startUpdateCheck(manual bool) {
	feedURL := strings.TrimSpace(app.settings.UpdateFeedURL)
	if feedURL == "" {
		if manual {
			message(app.hwnd, "No update feed is configured.", "Updates", MB_OK|MB_ICONINFORMATION)
		}
		return
	}
	app.mu.Lock()
	if app.checkingUpdate {
		app.mu.Unlock()
		if manual {
			message(app.hwnd, "An update check is already running.", "Updates", MB_OK|MB_ICONINFORMATION)
		}
		return
	}
	app.checkingUpdate = true
	app.updateManual = manual
	app.mu.Unlock()
	if manual {
		setText(app.controls[idStatus], "Checking for updates…")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	app.mu.Lock()
	app.updateCheckCancel = cancel
	app.mu.Unlock()
	go func() {
		defer cancel()
		manifest, available, err := core.CheckAppUpdate(ctx, feedURL)
		app.mu.Lock()
		app.updateManifest = manifest
		app.updateAvailable = available
		app.updateCheckErr = err
		app.mu.Unlock()
		procPostMessage.Call(app.hwnd, WM_APP_UPDATE_CHECK, 0, 0)
	}()
}

func finishUpdateCheck() {
	app.mu.Lock()
	manifest := app.updateManifest
	available := app.updateAvailable
	err := app.updateCheckErr
	manual := app.updateManual
	app.checkingUpdate = false
	app.updateCheckCancel = nil
	app.mu.Unlock()

	if finishCloseIfIdle() {
		return
	}
	if err != nil {
		if manual {
			setText(app.controls[idStatus], "Update check failed")
			message(app.hwnd, err.Error(), "Update check failed", MB_OK|MB_ICONERROR)
		}
		return
	}
	app.settings.LastUpdateCheck = time.Now()
	if err := core.SaveSettings(app.paths, app.settings); err != nil {
		appendLog("Could not save update-check time: " + err.Error() + "\r\n")
	}
	if !available {
		if manual {
			setText(app.controls[idStatus], "Ready")
			message(app.hwnd, "You are running the current release.", "Updates", MB_OK|MB_ICONINFORMATION)
		}
		return
	}
	if !manual {
		message(app.hwnd, "Version "+manifest.Version+" is available. Use Help > Check for updates to download it.", "Update available", MB_OK|MB_ICONINFORMATION)
		return
	}
	prompt := "Version " + manifest.Version + " is available.\r\n\r\n" + manifest.Notes + "\r\n\r\nDownload and verify it now?"
	if message(app.hwnd, prompt, "Update available", MB_YESNO|MB_ICONINFORMATION) == IDYES {
		startUpdateDownload(manifest)
	} else {
		setText(app.controls[idStatus], "Ready")
	}
}

func startUpdateDownload(manifest core.UpdateManifest) {
	app.mu.Lock()
	if app.downloadingUpdate {
		app.mu.Unlock()
		message(app.hwnd, "An update download is already running.", "Updates", MB_OK|MB_ICONINFORMATION)
		return
	}
	app.downloadingUpdate = true
	app.mu.Unlock()

	home, err := os.UserHomeDir()
	if err != nil {
		app.mu.Lock()
		app.downloadingUpdate = false
		app.mu.Unlock()
		message(app.hwnd, err.Error(), "Update download failed", MB_OK|MB_ICONERROR)
		return
	}
	parsed, err := url.Parse(manifest.DownloadURL)
	if err != nil {
		app.mu.Lock()
		app.downloadingUpdate = false
		app.mu.Unlock()
		message(app.hwnd, err.Error(), "Update download failed", MB_OK|MB_ICONERROR)
		return
	}
	name := filepath.Base(parsed.Path)
	if name == "." || name == string(filepath.Separator) || name == "" {
		name = "MTGA-Collection-Exporter-Update.exe"
	}
	destination := filepath.Join(home, "Downloads", name)
	setText(app.controls[idStatus], "Downloading update…")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	app.mu.Lock()
	app.updateDownloadCancel = cancel
	app.mu.Unlock()
	go func() {
		defer cancel()
		err := core.DownloadAndVerifyUpdate(ctx, manifest, destination)
		app.mu.Lock()
		app.updatePath = destination
		app.updateErr = err
		app.mu.Unlock()
		procPostMessage.Call(app.hwnd, WM_APP_UPDATE_READY, 0, 0)
	}()
}

func finishUpdateDownload() {
	app.mu.Lock()
	path := app.updatePath
	err := app.updateErr
	app.downloadingUpdate = false
	app.updateDownloadCancel = nil
	app.mu.Unlock()
	if finishCloseIfIdle() {
		return
	}
	if err != nil {
		setText(app.controls[idStatus], "Update download failed")
		message(app.hwnd, err.Error(), "Update download failed", MB_OK|MB_ICONERROR)
		return
	}
	setText(app.controls[idStatus], "Update downloaded")
	message(app.hwnd, "The verified update was downloaded to:\r\n"+path, "Update downloaded", MB_OK|MB_ICONINFORMATION)
	openPath(path)
}
