//go:build windows

package main

import "unsafe"

const (
	idMenuOpenOutput = 2001 + iota
	idMenuExit
	idMenuRefreshMetadata
	idMenuAutoUpdates
)

const (
	MF_STRING    = 0x0000
	MF_CHECKED   = 0x0008
	MF_POPUP     = 0x0010
	MF_SEPARATOR = 0x0800
	MF_BYCOMMAND = 0x0000
	MF_UNCHECKED = 0x0000
)

var (
	procCreateMenu      = user32.NewProc("CreateMenu")
	procCreatePopupMenu = user32.NewProc("CreatePopupMenu")
	procAppendMenu      = user32.NewProc("AppendMenuW")
	procSetMenu         = user32.NewProc("SetMenu")
	procDrawMenuBar     = user32.NewProc("DrawMenuBar")
	procCheckMenuItem   = user32.NewProc("CheckMenuItem")
)

func createApplicationMenu(hwnd uintptr) {
	menu, _, _ := procCreateMenu.Call()
	fileMenu, _, _ := procCreatePopupMenu.Call()
	toolsMenu, _, _ := procCreatePopupMenu.Call()
	helpMenu, _, _ := procCreatePopupMenu.Call()

	appendMenuItem(fileMenu, idOpenLast, "Open last export")
	appendMenuItem(fileMenu, idMenuOpenOutput, "Open output folder")
	appendMenuSeparator(fileMenu)
	appendMenuItem(fileMenu, idMenuExit, "Exit")

	appendMenuItem(toolsMenu, idHistory, "Collection history")
	appendMenuItem(toolsMenu, idDashboard, "Collection dashboard")
	appendMenuItem(toolsMenu, idOpenCache, "Open cache folder")
	appendMenuItem(toolsMenu, idClearCache, "Clear metadata cache…")
	appendMenuSeparator(toolsMenu)
	appendMenuItem(toolsMenu, idMenuRefreshMetadata, "Refresh all Scryfall metadata on next export")

	appendMenuItem(helpMenu, idMenuAutoUpdates, "Automatically check for updates")
	appendMenuItem(helpMenu, idCheckUpdates, "Check for updates…")
	appendMenuSeparator(helpMenu)
	appendMenuItem(helpMenu, idAbout, "About")

	appendPopup(menu, fileMenu, "File")
	appendPopup(menu, toolsMenu, "Tools")
	appendPopup(menu, helpMenu, "Help")
	app.menu = menu
	procSetMenu.Call(hwnd, menu)
	procDrawMenuBar.Call(hwnd)
	updateMenuChecks()
}

func appendMenuItem(menu uintptr, id int, text string) {
	procAppendMenu.Call(menu, MF_STRING, uintptr(id), uintptr(unsafe.Pointer(w(text))))
}

func appendMenuSeparator(menu uintptr) {
	procAppendMenu.Call(menu, MF_SEPARATOR, 0, 0)
}

func appendPopup(menu, popup uintptr, text string) {
	procAppendMenu.Call(menu, MF_POPUP, popup, uintptr(unsafe.Pointer(w(text))))
}

func updateMenuChecks() {
	if app == nil || app.menu == 0 {
		return
	}
	refreshState := uintptr(MF_UNCHECKED)
	if app.refreshAll {
		refreshState = MF_CHECKED
	}
	updateState := uintptr(MF_UNCHECKED)
	if app.settings.AutoCheckUpdates {
		updateState = MF_CHECKED
	}
	procCheckMenuItem.Call(app.menu, idMenuRefreshMetadata, MF_BYCOMMAND|refreshState)
	procCheckMenuItem.Call(app.menu, idMenuAutoUpdates, MF_BYCOMMAND|updateState)
}
