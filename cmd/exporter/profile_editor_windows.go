//go:build windows

package main

import (
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/CowOnClorox/MTGA-Collection-Exporter/core"
)

const (
	profileEditorClass  = "MTGACollectionExporterProfileEditor"
	WS_CAPTION          = 0x00C00000
	WS_SYSMENU          = 0x00080000
	WS_POPUP            = 0x80000000
	WS_EX_DLGMODALFRAME = 0x00000001
)

const (
	idPEName = 3001 + iota
	idPERich
	idPEAggregate
	idPEChanges
	idPELegality
	idPETimestamped
	idPEBackup
	idPERetention
	idPESave
	idPEDelete
	idPECancel
)

type profileEditorState struct {
	hwnd        uintptr
	sourceIndex int
	source      core.Profile
	controls    map[int]uintptr
}

var profileEditor *profileEditorState
var profileEditorClassRegistered bool

func showProfileEditor() {
	if profileEditor != nil && profileEditor.hwnd != 0 {
		procSetForegroundWindow.Call(profileEditor.hwnd)
		return
	}
	idx := currentProfileIndex()
	if idx < 0 || idx >= len(app.profiles) {
		return
	}
	if !profileEditorClassRegistered {
		registerProfileEditorClass()
	}
	profileEditor = &profileEditorState{sourceIndex: idx, source: app.profiles[idx], controls: map[int]uintptr{}}

	var owner RECT
	procGetWindowRect.Call(app.hwnd, uintptr(unsafe.Pointer(&owner)))
	x := maxInt(20, int(owner.Left)+(int(owner.Right-owner.Left)-560)/2)
	y := maxInt(20, int(owner.Top)+(int(owner.Bottom-owner.Top)-420)/2)
	instance, _, _ := procGetModuleHandle.Call(0)
	style := uintptr(WS_POPUP | WS_CAPTION | WS_SYSMENU)
	hwnd, _, _ := procCreateWindowEx.Call(
		WS_EX_DLGMODALFRAME,
		uintptr(unsafe.Pointer(w(profileEditorClass))),
		uintptr(unsafe.Pointer(w("Profile options"))),
		style,
		uintptr(x), uintptr(y), 560, 420,
		app.hwnd, 0, instance, 0,
	)
	if hwnd == 0 {
		profileEditor = nil
		message(app.hwnd, "Could not open the profile editor.", core.AppName, MB_OK|MB_ICONERROR)
		return
	}
	profileEditor.hwnd = hwnd
	procEnableWindow.Call(app.hwnd, 0)
	loadAppIcon(hwnd)
	procShowWindow.Call(hwnd, SW_SHOW)
	procUpdateWindow.Call(hwnd)
	procSetForegroundWindow.Call(hwnd)
}

func registerProfileEditorClass() {
	instance, _, _ := procGetModuleHandle.Call(0)
	cursor, _, _ := procLoadCursor.Call(0, 32512)
	wc := WNDCLASSEX{
		CbSize:        uint32(unsafe.Sizeof(WNDCLASSEX{})),
		LpfnWndProc:   syscall.NewCallback(profileEditorWndProc),
		HInstance:     instance,
		HCursor:       cursor,
		HbrBackground: 6,
		LpszClassName: w(profileEditorClass),
	}
	procRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc)))
	profileEditorClassRegistered = true
}

func profileEditorWndProc(hwnd uintptr, msg uint32, wparam, lparam uintptr) uintptr {
	switch msg {
	case WM_CREATE:
		createProfileEditorControls(hwnd)
		return 0
	case WM_COMMAND:
		handleProfileEditorCommand(int(loword(wparam)))
		return 0
	case WM_CLOSE:
		procDestroyWindow.Call(hwnd)
		return 0
	case WM_DESTROY:
		profileEditor = nil
		procEnableWindow.Call(app.hwnd, 1)
		procSetForegroundWindow.Call(app.hwnd)
		return 0
	}
	r, _, _ := procDefWindowProc.Call(hwnd, uintptr(msg), wparam, lparam)
	return r
}

func createProfileEditorControls(hwnd uintptr) {
	if profileEditor == nil {
		return
	}
	p := profileEditor.source
	name := p.Name
	if p.Builtin {
		name += " (custom)"
	}
	label(hwnd, "Profile name", 20, 20, 110, 22)
	profileEditor.controls[idPEName] = control(hwnd, "EDIT", name, WS_CHILD|WS_VISIBLE|WS_TABSTOP|WS_BORDER|ES_AUTOHSCROLL, 135, 17, 385, 25, idPEName)

	control(hwnd, "BUTTON", "Export contents", WS_CHILD|WS_VISIBLE|BS_GROUPBOX, 20, 55, 500, 145, 0)
	profileEditor.controls[idPERich] = checkbox(hwnd, "Include rich Scryfall metadata", 35, 76, 460, idPERich)
	profileEditor.controls[idPEAggregate] = checkbox(hwnd, "Aggregate printings by card name", 35, 102, 460, idPEAggregate)
	profileEditor.controls[idPEChanges] = checkbox(hwnd, "Only cards changed since the previous export", 35, 128, 460, idPEChanges)
	label(hwnd, "Format legality", 35, 160, 110, 22)
	legality := control(hwnd, "COMBOBOX", "", WS_CHILD|WS_VISIBLE|WS_TABSTOP|CBS_DROPDOWNLIST|CBS_HASSTRINGS, 150, 156, 220, 220, idPELegality)
	profileEditor.controls[idPELegality] = legality
	procSendMessage.Call(legality, CB_ADDSTRING, 0, uintptr(unsafe.Pointer(w("All formats"))))
	selectedLegality := 0
	for i, value := range core.SupportedLegalities() {
		procSendMessage.Call(legality, CB_ADDSTRING, 0, uintptr(unsafe.Pointer(w(core.LegalityLabel(value)))))
		if value == core.NormalizeLegality(p.Legality) {
			selectedLegality = i + 1
		}
	}
	procSendMessage.Call(legality, CB_SETCURSEL, uintptr(selectedLegality), 0)

	control(hwnd, "BUTTON", "Output and backups", WS_CHILD|WS_VISIBLE|BS_GROUPBOX, 20, 210, 500, 110, 0)
	profileEditor.controls[idPETimestamped] = checkbox(hwnd, "Add a timestamp to the output filename", 35, 230, 460, idPETimestamped)
	profileEditor.controls[idPEBackup] = checkbox(hwnd, "Save retained backups", 35, 256, 220, idPEBackup)
	label(hwnd, "Backups to retain", 275, 259, 125, 22)
	profileEditor.controls[idPERetention] = control(hwnd, "EDIT", strconv.Itoa(app.settings.BackupRetention), WS_CHILD|WS_VISIBLE|WS_TABSTOP|WS_BORDER|ES_AUTOHSCROLL, 405, 255, 70, 25, idPERetention)

	saveText := "Save profile"
	if p.Builtin {
		saveText = "Save as custom"
	}
	profileEditor.controls[idPESave] = profileEditorButton(hwnd, saveText, 20, 340, 140, 34, idPESave)
	profileEditor.controls[idPEDelete] = profileEditorButton(hwnd, "Delete profile", 170, 340, 130, 34, idPEDelete)
	profileEditor.controls[idPECancel] = profileEditorButton(hwnd, "Cancel", 400, 340, 120, 34, idPECancel)
	procEnableWindow.Call(profileEditor.controls[idPEDelete], boolPtr(!p.Builtin))

	setEditorChecked(idPERich, p.Rich)
	setEditorChecked(idPEAggregate, p.Aggregate)
	setEditorChecked(idPEChanges, p.ChangesOnly)
	setEditorChecked(idPETimestamped, p.Timestamped)
	setEditorChecked(idPEBackup, p.Backup)
}

func handleProfileEditorCommand(id int) {
	if profileEditor == nil {
		return
	}
	switch id {
	case idPESave:
		saveProfileEditor()
	case idPEDelete:
		deleteProfileEditor()
	case idPECancel:
		procDestroyWindow.Call(profileEditor.hwnd)
	}
}

func saveProfileEditor() {
	name := strings.TrimSpace(windowText(profileEditor.controls[idPEName]))
	if name == "" {
		message(profileEditor.hwnd, "Enter a profile name.", core.AppName, MB_OK|MB_ICONWARNING)
		return
	}
	retention, err := strconv.Atoi(strings.TrimSpace(windowText(profileEditor.controls[idPERetention])))
	if err != nil || retention < 1 || retention > 999 {
		message(profileEditor.hwnd, "Backups to retain must be a number from 1 to 999.", core.AppName, MB_OK|MB_ICONWARNING)
		return
	}
	p := profileEditor.source
	p.Name = name
	p.Rich = editorChecked(idPERich)
	p.Aggregate = editorChecked(idPEAggregate)
	p.ChangesOnly = editorChecked(idPEChanges)
	p.Timestamped = editorChecked(idPETimestamped)
	p.Backup = editorChecked(idPEBackup)
	p.Legality = selectedEditorLegality()
	if p.Legality != "" && !p.Rich {
		message(profileEditor.hwnd, "Format legality filtering requires rich Scryfall metadata.", core.AppName, MB_OK|MB_ICONWARNING)
		return
	}
	p.StandardOnly = false
	p.Builtin = false

	profiles := append([]core.Profile(nil), app.profiles...)
	if profileEditor.source.Builtin {
		p.ID = "custom-" + strconv.FormatInt(time.Now().UnixNano(), 36)
		profiles = append(profiles, p)
	} else {
		profiles[profileEditor.sourceIndex] = p
	}
	settings := app.settings
	settings.BackupRetention = retention
	settings.Profiles = profiles
	settings.SelectedProfileID = p.ID
	if err := core.SaveSettings(app.paths, settings); err != nil {
		message(profileEditor.hwnd, err.Error(), "Could not save profile", MB_OK|MB_ICONERROR)
		return
	}
	app.profiles = profiles
	app.settings = settings
	populateProfiles()
	appendLog("Saved profile: " + p.Name + "\r\n")
	procDestroyWindow.Call(profileEditor.hwnd)
}

func deleteProfileEditor() {
	if profileEditor == nil || profileEditor.source.Builtin {
		return
	}
	if message(profileEditor.hwnd, "Delete the custom profile ‘"+profileEditor.source.Name+"’?", core.AppName, MB_YESNO|MB_ICONWARNING) != IDYES {
		return
	}
	idx := profileEditor.sourceIndex
	profiles := append([]core.Profile(nil), app.profiles[:idx]...)
	profiles = append(profiles, app.profiles[idx+1:]...)
	settings := app.settings
	settings.Profiles = profiles
	settings.SelectedProfileID = "basic-printings"
	if err := core.SaveSettings(app.paths, settings); err != nil {
		message(profileEditor.hwnd, err.Error(), "Could not delete profile", MB_OK|MB_ICONERROR)
		return
	}
	app.profiles = profiles
	app.settings = settings
	populateProfiles()
	procDestroyWindow.Call(profileEditor.hwnd)
}

func profileEditorButton(parent uintptr, text string, x, y, width, height, id int) uintptr {
	return control(parent, "BUTTON", text, WS_CHILD|WS_VISIBLE|WS_TABSTOP|BS_PUSHBUTTON, x, y, width, height, id)
}

func selectedEditorLegality() string {
	index, _, _ := procSendMessage.Call(profileEditor.controls[idPELegality], CB_GETCURSEL, 0, 0)
	if int(index) <= 0 {
		return ""
	}
	legalities := core.SupportedLegalities()
	if int(index)-1 >= len(legalities) {
		return ""
	}
	return legalities[int(index)-1]
}

func editorChecked(id int) bool {
	r, _, _ := procSendMessage.Call(profileEditor.controls[id], BM_GETCHECK, 0, 0)
	return r == BST_CHECKED
}

func setEditorChecked(id int, value bool) {
	state := uintptr(BST_UNCHECKED)
	if value {
		state = BST_CHECKED
	}
	procSendMessage.Call(profileEditor.controls[id], BM_SETCHECK, state, 0)
}

func windowText(hwnd uintptr) string {
	n, _, _ := procGetWindowTextLength.Call(hwnd)
	buf := make([]uint16, n+1)
	procGetWindowText.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), n+1)
	return syscall.UTF16ToString(buf)
}
