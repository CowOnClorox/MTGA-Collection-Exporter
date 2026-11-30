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
			showStatus(statusView{kind: statusResult, line1: "No update feed is set up.", role: roleSecondary})
		}
		return
	}
	app.mu.Lock()
	if app.checkingUpdate {
		app.mu.Unlock()
		return
	}
	app.checkingUpdate = true
	app.updateManual = manual
	app.mu.Unlock()
	if manual {
		showStatus(statusView{kind: statusResult, line1: "Checking for updates…", role: roleSecondary})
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
		app.updateAvailable = false
		if manual {
			showStatus(statusView{kind: statusResult, line1: "Couldn't check for updates.", role: roleCritical, line2: shortError(err.Error())})
		}
		appendLog("Update check failed: " + err.Error() + "\r\n")
		return
	}
	app.settings.LastUpdateCheck = time.Now()
	if err := core.SaveSettings(app.paths, app.settings); err != nil {
		appendLog("Could not save update-check time: " + err.Error() + "\r\n")
	}
	switch {
	case available:
		showStatus(idleStatus())
	case manual:
		showStatus(statusView{kind: statusResult, line1: "You're on the latest version.", role: roleSecondary})
	}
}

func startUpdateDownload(manifest core.UpdateManifest) {
	app.mu.Lock()
	if app.downloadingUpdate {
		app.mu.Unlock()
		return
	}
	app.downloadingUpdate = true
	app.mu.Unlock()

	fail := func(err error) {
		app.mu.Lock()
		app.downloadingUpdate = false
		app.mu.Unlock()
		showStatus(statusView{kind: statusResult, line1: "Couldn't download the update.", role: roleCritical, line2: shortError(err.Error())})
	}
	home, err := os.UserHomeDir()
	if err != nil {
		fail(err)
		return
	}
	parsed, err := url.Parse(manifest.DownloadURL)
	if err != nil {
		fail(err)
		return
	}
	name := filepath.Base(parsed.Path)
	if name == "." || name == string(filepath.Separator) || name == "" {
		name = "MTGA-Collection-Exporter-Update.exe"
	}
	destination := filepath.Join(home, "Downloads", name)
	showStatus(statusView{kind: statusResult, line1: "Downloading version " + manifest.Version + "…", role: roleSecondary})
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
		appendLog("Update download failed: " + err.Error() + "\r\n")
		showStatus(statusView{kind: statusResult, line1: "Couldn't download the update.", role: roleCritical, line2: shortError(err.Error())})
		return
	}
	appendLog("Downloaded and verified the update: " + path + "\r\n")
	showStatus(statusView{kind: statusResult, line1: "Update downloaded and verified.", role: roleLabel, links: []statusLink{
		{"Run installer", func() { openExistingPath(path, "The downloaded installer is no longer there.") }},
		{"Show in folder", func() { showInFolder(path) }},
	}})
}
