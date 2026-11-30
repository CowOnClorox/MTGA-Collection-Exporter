//go:build windows

package main

import (
	"path/filepath"
	"strings"
	"unsafe"

	"github.com/CowOnClorox/MTGA-Collection-Exporter/core"
)

const (
	idMenuOpenOutput = 2001 + iota
	idMenuHistory
	idMenuDashboard
	idMenuRefreshMetadata
	idMenuOpenCache
	idMenuClearCache
	idMenuAutoUpdates
	idMenuCheckUpdates
	idMenuAbout
)

// showMoreMenu opens the More options menu above its button.
func showMoreMenu() {
	menu, _, _ := procCreatePopupMenu.Call()
	if menu == 0 {
		return
	}
	defer procDestroyMenu.Call(menu)
	item := func(id int, text string, flags uintptr) {
		procAppendMenu.Call(menu, MF_STRING|flags, uintptr(id), uintptr(unsafe.Pointer(w(text))))
	}
	separator := func() { procAppendMenu.Call(menu, MF_SEPARATOR, 0, 0) }
	checked := func(on bool) uintptr {
		if on {
			return MF_CHECKED
		}
		return 0
	}
	grayed := func(off bool) uintptr {
		if off {
			return MF_GRAYED
		}
		return 0
	}

	item(idMenuOpenOutput, "Open output folder", 0)
	item(idMenuHistory, "Collection history", 0)
	item(idMenuDashboard, "Collection dashboard", 0)
	separator()
	item(idMenuRefreshMetadata, "Refresh all card data on next export", checked(app.refreshAll)|grayed(app.running))
	item(idMenuOpenCache, "Open cache folder", 0)
	item(idMenuClearCache, "Clear card data cache…", grayed(app.running))
	separator()
	item(idMenuAutoUpdates, "Check for updates automatically", checked(app.settings.AutoCheckUpdates))
	item(idMenuCheckUpdates, "Check for updates now", grayed(app.checkingUpdate || app.downloadingUpdate))
	item(idMenuAbout, "About", 0)

	button := windowRect(app.controls[idMore])
	params := TPMPARAMS{CbSize: uint32(unsafe.Sizeof(TPMPARAMS{})), RcExclude: button}
	id, _, _ := procTrackPopupMenuEx.Call(menu, TPM_RIGHTALIGN|TPM_BOTTOMALIGN|TPM_VERTICAL|TPM_RETURNCMD|TPM_NONOTIFY, uintptr(button.Right), uintptr(button.Top), app.hwnd, uintptr(unsafe.Pointer(&params)))
	if id != 0 {
		handleMenuCommand(int(id))
	}
}

func handleMenuCommand(id int) {
	switch id {
	case idMenuOpenOutput:
		openExistingPath(strings.TrimSpace(getText(app.controls[idOutput])), "The output folder does not exist yet.")
	case idMenuHistory:
		text, err := core.RecentHistory(app.paths, 220)
		if err != nil {
			message(app.hwnd, err.Error(), "Could not read collection history", MB_OK|MB_ICONERROR)
			return
		}
		showDetails(true)
		setText(app.controls[idLog], text)
	case idMenuDashboard:
		openExistingPath(filepath.Join(app.paths.Root, "last_dashboard.html"), "No dashboard has been made yet. Run an export first.")
	case idMenuRefreshMetadata:
		if !app.running {
			app.refreshAll = !app.refreshAll
		}
	case idMenuOpenCache:
		openPath(app.paths.Runtime)
	case idMenuClearCache:
		if app.running {
			return
		}
		if message(app.hwnd, "Clear all saved card data? The next export with card details downloads it again.", core.AppName, MB_YESNO|MB_ICONWARNING) != IDYES {
			return
		}
		if err := core.ClearCache(app.paths); err != nil {
			showStatus(statusView{kind: statusResult, line1: "Couldn't clear the card data cache.", role: roleCritical, line2: shortError(err.Error())})
			return
		}
		appendLog("Card data cache cleared.\r\n")
		showCacheSummary()
		showStatus(statusView{kind: statusResult, line1: "Card data cache cleared.", role: roleSecondary})
	case idMenuAutoUpdates:
		app.settings.AutoCheckUpdates = !app.settings.AutoCheckUpdates
		saveSettings()
	case idMenuCheckUpdates:
		startUpdateCheck(true)
	case idMenuAbout:
		showAbout()
	}
}
