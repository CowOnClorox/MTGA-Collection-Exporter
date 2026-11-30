//go:build windows

package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/CowOnClorox/MTGA-Collection-Exporter/core"
)

const (
	className            = "MTGACollectionExporter"
	WM_CREATE            = 0x0001
	WM_DESTROY           = 0x0002
	WM_SIZE              = 0x0005
	WM_CLOSE             = 0x0010
	WM_GETMINMAXINFO     = 0x0024
	WM_COMMAND           = 0x0111
	WM_SETICON           = 0x0080
	WM_APP               = 0x8000
	WM_APP_PROGRESS      = WM_APP + 1
	WM_APP_DONE          = WM_APP + 2
	WM_APP_UPDATE_CHECK  = WM_APP + 3
	WM_APP_UPDATE_READY  = WM_APP + 4
	ICON_SMALL           = 0
	ICON_BIG             = 1
	SW_HIDE              = 0
	SW_SHOW              = 5
	SW_SHOWNORMAL        = 1
	SIZE_MINIMIZED       = 1
	CW_USEDEFAULT        = 0x80000000
	WS_OVERLAPPEDWINDOW  = 0x00CF0000
	WS_VISIBLE           = 0x10000000
	WS_CHILD             = 0x40000000
	WS_TABSTOP           = 0x00010000
	WS_BORDER            = 0x00800000
	WS_VSCROLL           = 0x00200000
	ES_AUTOHSCROLL       = 0x0080
	ES_AUTOVSCROLL       = 0x0040
	ES_MULTILINE         = 0x0004
	ES_READONLY          = 0x0800
	BS_PUSHBUTTON        = 0x00000000
	BS_AUTOCHECKBOX      = 0x00000003
	BS_GROUPBOX          = 0x00000007
	CBS_DROPDOWNLIST     = 0x0003
	CBS_HASSTRINGS       = 0x0200
	SS_LEFT              = 0x00000000
	PBM_SETRANGE32       = WM_APP + 6
	PBM_SETPOS           = WM_APP + 2
	BM_GETCHECK          = 0x00F0
	BM_SETCHECK          = 0x00F1
	BST_CHECKED          = 1
	BST_UNCHECKED        = 0
	CB_ADDSTRING         = 0x0143
	CB_RESETCONTENT      = 0x014B
	CB_GETCURSEL         = 0x0147
	CB_SETCURSEL         = 0x014E
	CBN_SELCHANGE        = 1
	EM_SETSEL            = 0x00B1
	EM_REPLACESEL        = 0x00C2
	WM_SETFONT           = 0x0030
	MB_OK                = 0x00000000
	MB_ICONINFORMATION   = 0x00000040
	MB_ICONWARNING       = 0x00000030
	MB_ICONERROR         = 0x00000010
	MB_YESNO             = 0x00000004
	IDYES                = 6
	ERROR_ALREADY_EXISTS = 183
	IMAGE_ICON           = 1
	LR_LOADFROMFILE      = 0x0010
	LR_DEFAULTSIZE       = 0x0040
	BIF_RETURNONLYFSDIRS = 0x0001
	BIF_NEWDIALOGSTYLE   = 0x0040
	RDW_INVALIDATE       = 0x0001
	RDW_ERASE            = 0x0004
	RDW_ALLCHILDREN      = 0x0080
	RDW_UPDATENOW        = 0x0100
	SWP_NOMOVE           = 0x0002
	SWP_NOZORDER         = 0x0004
	SWP_NOACTIVATE       = 0x0010
)

const (
	idProfile = 1001 + iota
	idOutput
	idBrowse
	idExport
	idCancel
	idHistory
	idDashboard
	idOpenCache
	idClearCache
	idCheckUpdates
	idAbout
	idProgress
	idStatus
	idLog
	idProfileOptions
	idProfileSummary
	idOpenLast
	idDetails
)

type POINT struct{ X, Y int32 }
type RECT struct{ Left, Top, Right, Bottom int32 }
type MINMAXINFO struct {
	PtReserved     POINT
	PtMaxSize      POINT
	PtMaxPosition  POINT
	PtMinTrackSize POINT
	PtMaxTrackSize POINT
}
type MSG struct {
	Hwnd           uintptr
	Message        uint32
	WParam, LParam uintptr
	Time           uint32
	Pt             POINT
	LPrivate       uint32
}
type WNDCLASSEX struct {
	CbSize                                   uint32
	Style                                    uint32
	LpfnWndProc                              uintptr
	CbClsExtra, CbWndExtra                   int32
	HInstance, HIcon, HCursor, HbrBackground uintptr
	LpszMenuName, LpszClassName              *uint16
	HIconSm                                  uintptr
}
type BROWSEINFO struct {
	HwndOwner, PidlRoot uintptr
	PszDisplayName      *uint16
	LpszTitle           *uint16
	UlFlags             uint32
	Lpfn                uintptr
	LParam              uintptr
	IImage              int32
}

var (
	user32                  = syscall.NewLazyDLL("user32.dll")
	kernel32                = syscall.NewLazyDLL("kernel32.dll")
	shell32                 = syscall.NewLazyDLL("shell32.dll")
	comctl32                = syscall.NewLazyDLL("comctl32.dll")
	gdi32                   = syscall.NewLazyDLL("gdi32.dll")
	procRegisterClassEx     = user32.NewProc("RegisterClassExW")
	procCreateWindowEx      = user32.NewProc("CreateWindowExW")
	procDefWindowProc       = user32.NewProc("DefWindowProcW")
	procShowWindow          = user32.NewProc("ShowWindow")
	procUpdateWindow        = user32.NewProc("UpdateWindow")
	procGetMessage          = user32.NewProc("GetMessageW")
	procTranslateMessage    = user32.NewProc("TranslateMessage")
	procDispatchMessage     = user32.NewProc("DispatchMessageW")
	procPostQuitMessage     = user32.NewProc("PostQuitMessage")
	procSendMessage         = user32.NewProc("SendMessageW")
	procPostMessage         = user32.NewProc("PostMessageW")
	procSetWindowText       = user32.NewProc("SetWindowTextW")
	procGetWindowText       = user32.NewProc("GetWindowTextW")
	procGetWindowTextLength = user32.NewProc("GetWindowTextLengthW")
	procGetClientRect       = user32.NewProc("GetClientRect")
	procGetWindowRect       = user32.NewProc("GetWindowRect")
	procMoveWindow          = user32.NewProc("MoveWindow")
	procSetWindowPos        = user32.NewProc("SetWindowPos")
	procRedrawWindow        = user32.NewProc("RedrawWindow")
	procEnableWindow        = user32.NewProc("EnableWindow")
	procDestroyWindow       = user32.NewProc("DestroyWindow")
	procMessageBox          = user32.NewProc("MessageBoxW")
	procLoadCursor          = user32.NewProc("LoadCursorW")
	procLoadImage           = user32.NewProc("LoadImageW")
	procSetForegroundWindow = user32.NewProc("SetForegroundWindow")
	procCreateMutex         = kernel32.NewProc("CreateMutexW")
	procGetLastError        = kernel32.NewProc("GetLastError")
	procGetModuleHandle     = kernel32.NewProc("GetModuleHandleW")
	procMoveMemory          = kernel32.NewProc("RtlMoveMemory")
	procShellExecute        = shell32.NewProc("ShellExecuteW")
	procBrowseForFolder     = shell32.NewProc("SHBrowseForFolderW")
	procGetPathFromIDList   = shell32.NewProc("SHGetPathFromIDListW")
	procCoTaskMemFree       = ole32Proc("CoTaskMemFree")
	procInitCommonControls  = comctl32.NewProc("InitCommonControls")
	procCreateFont          = gdi32.NewProc("CreateFontW")
)

func ole32Proc(name string) *syscall.LazyProc { return syscall.NewLazyDLL("ole32.dll").NewProc(name) }
func w(s string) *uint16                      { p, _ := syscall.UTF16PtrFromString(s); return p }
func loword(v uintptr) uint16                 { return uint16(v & 0xffff) }
func hiword(v uintptr) uint16                 { return uint16((v >> 16) & 0xffff) }

var app *application
var uiFont uintptr

type application struct {
	hwnd                 uintptr
	controls             map[int]uintptr
	paths                core.Paths
	settings             core.Settings
	logger               *core.Logger
	profiles             []core.Profile
	mu                   sync.Mutex
	progress             core.Progress
	result               core.ExportResult
	err                  error
	cancel               context.CancelFunc
	running              bool
	detailsVisible       bool
	refreshAll           bool
	menu                 uintptr
	updateManifest       core.UpdateManifest
	updateAvailable      bool
	updateCheckErr       error
	updateManual         bool
	checkingUpdate       bool
	updateCheckCancel    context.CancelFunc
	downloadingUpdate    bool
	updateDownloadCancel context.CancelFunc
	updatePath           string
	updateErr            error
	closing              bool
}

func main() {
	runtime.LockOSThread()
	mutexName := w("Local\\MTGACollectionExporter")
	_, _, _ = procCreateMutex.Call(0, 1, uintptr(unsafe.Pointer(mutexName)))
	last, _, _ := procGetLastError.Call()
	if last == ERROR_ALREADY_EXISTS {
		message(0, "MTGA Collection Exporter is already running.", core.AppName, MB_OK|MB_ICONINFORMATION)
		return
	}
	paths, err := core.ResolvePaths()
	if err != nil {
		message(0, err.Error(), core.AppName, MB_OK|MB_ICONERROR)
		return
	}
	settings := loadApplicationSettings(paths)
	app = &application{paths: paths, settings: settings, logger: core.NewLogger(paths.AppLog), profiles: settings.Profiles, controls: map[int]uintptr{}}
	procInitCommonControls.Call()
	instance, _, _ := procGetModuleHandle.Call(0)
	cls := w(className)
	cursor, _, _ := procLoadCursor.Call(0, 32512)
	wc := WNDCLASSEX{CbSize: uint32(unsafe.Sizeof(WNDCLASSEX{})), LpfnWndProc: syscall.NewCallback(wndProc), HInstance: instance, HCursor: cursor, HbrBackground: 6, LpszClassName: cls}
	procRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc)))
	hwnd, _, _ := procCreateWindowEx.Call(0, uintptr(unsafe.Pointer(cls)), uintptr(unsafe.Pointer(w(core.AppName+" "+core.AppVersion))), WS_OVERLAPPEDWINDOW|WS_VISIBLE, 100, 70, 900, 320, 0, 0, instance, 0)
	if hwnd == 0 {
		message(0, "Could not create the application window.", core.AppName, MB_OK|MB_ICONERROR)
		return
	}
	app.hwnd = hwnd
	loadAppIcon(hwnd)
	procShowWindow.Call(hwnd, SW_SHOW)
	procUpdateWindow.Call(hwnd)
	procSetForegroundWindow.Call(hwnd)
	var msg MSG
	for {
		r, _, _ := procGetMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		procDispatchMessage.Call(uintptr(unsafe.Pointer(&msg)))
	}
}

func loadApplicationSettings(paths core.Paths) core.Settings {
	settings, err := core.LoadSettings(paths)
	if err == nil {
		return settings
	}
	text := "Settings could not be read and defaults will be used.\r\n\r\n" + err.Error()
	if backup, backupErr := core.PreserveInvalidFile(paths.Settings); backupErr == nil {
		text += "\r\n\r\nThe original file was preserved at:\r\n" + backup
	} else {
		text += "\r\n\r\nThe original file could not be moved:\r\n" + backupErr.Error()
	}
	message(0, text, core.AppName, MB_OK|MB_ICONWARNING)
	return core.DefaultSettings()
}

func wndProc(hwnd uintptr, msg uint32, wparam, lparam uintptr) uintptr {
	switch msg {
	case WM_CREATE:
		app.hwnd = hwnd
		createControls(hwnd)
		createApplicationMenu(hwnd)
		startAutomaticUpdateCheck()
		return 0
	case WM_SIZE:
		if wparam != SIZE_MINIMIZED {
			resizeControls(hwnd, int(loword(lparam)), int(hiword(lparam)))
		}
		return 0
	case WM_GETMINMAXINFO:
		setMinimumWindowSize(lparam, app != nil && app.detailsVisible)
		return 0
	case WM_COMMAND:
		handleCommand(int(loword(wparam)), int(hiword(wparam)))
		return 0
	case WM_APP_PROGRESS:
		app.mu.Lock()
		p := app.progress
		app.mu.Unlock()
		setText(app.controls[idStatus], p.Stage+" — "+p.Detail)
		procSendMessage.Call(app.controls[idProgress], PBM_SETPOS, uintptr(p.Percent), 0)
		return 0
	case WM_APP_DONE:
		finishExport()
		return 0
	case WM_APP_UPDATE_CHECK:
		finishUpdateCheck()
		return 0
	case WM_APP_UPDATE_READY:
		finishUpdateDownload()
		return 0
	case WM_CLOSE:
		requestClose(hwnd)
		return 0
	case WM_DESTROY:
		procPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := procDefWindowProc.Call(hwnd, uintptr(msg), wparam, lparam)
	return r
}

func createControls(hwnd uintptr) {
	uiFont, _, _ = procCreateFont.Call(uintptr(uint32(0xfffffff0)), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(w("Segoe UI"))))
	label(hwnd, "Export profile", 20, 18, 120, 22)
	combo := control(hwnd, "COMBOBOX", "", WS_CHILD|WS_VISIBLE|WS_TABSTOP|CBS_DROPDOWNLIST|CBS_HASSTRINGS, 145, 15, 560, 300, idProfile)
	app.controls[idProfile] = combo
	button(hwnd, "Profile options…", 715, 14, 145, 28, idProfileOptions)
	label(hwnd, "Output folder", 20, 55, 120, 22)
	app.controls[idOutput] = control(hwnd, "EDIT", app.settings.OutputDir, WS_CHILD|WS_VISIBLE|WS_TABSTOP|WS_BORDER|ES_AUTOHSCROLL, 145, 52, 615, 24, idOutput)
	button(hwnd, "Browse…", 770, 51, 90, 27, idBrowse)
	app.controls[idProfileSummary] = label(hwnd, "", 20, 88, 840, 24)
	app.controls[idExport] = button(hwnd, "Export collection", 20, 118, 165, 36, idExport)
	app.controls[idCancel] = button(hwnd, "Cancel", 195, 118, 90, 36, idCancel)
	procEnableWindow.Call(app.controls[idCancel], 0)
	button(hwnd, "Open last export", 295, 118, 135, 36, idOpenLast)
	button(hwnd, "Show details", 750, 118, 110, 36, idDetails)
	app.controls[idProgress] = control(hwnd, "msctls_progress32", "", WS_CHILD|WS_VISIBLE, 20, 166, 840, 22, idProgress)
	procSendMessage.Call(app.controls[idProgress], PBM_SETRANGE32, 0, 100)
	app.controls[idStatus] = label(hwnd, "Ready", 20, 196, 840, 23)
	app.controls[idLog] = control(hwnd, "EDIT", "", WS_CHILD|WS_VISIBLE|WS_BORDER|WS_VSCROLL|ES_MULTILINE|ES_AUTOVSCROLL|ES_READONLY, 20, 228, 840, 120, idLog)
	procShowWindow.Call(app.controls[idLog], SW_HIDE)
	resizeControlsToClient(hwnd)
	populateProfiles()
	appendLog("Ready. Basic exports use Arena-local data; Rich exports download card names that are uncached or more than 7 days old.\r\n")
	showCacheSummary()
}

type controlRect struct {
	x, y, width, height int
}

func calculateControlLayout(clientWidth, clientHeight int, detailsVisible bool) map[int]controlRect {
	const (
		margin           = 20
		minimumWidth     = 760
		minimumHeight    = 300
		minimumLogHeight = 120
	)
	if clientWidth < minimumWidth {
		clientWidth = minimumWidth
	}
	if clientHeight < minimumHeight {
		clientHeight = minimumHeight
	}

	right := clientWidth - margin
	profileOptionsX := right - 145
	browseX := right - 90

	layout := map[int]controlRect{
		idProfile:        {x: 145, y: 15, width: profileOptionsX - 155, height: 300},
		idProfileOptions: {x: profileOptionsX, y: 14, width: 145, height: 28},
		idOutput:         {x: 145, y: 52, width: browseX - 155, height: 24},
		idBrowse:         {x: browseX, y: 51, width: 90, height: 27},
		idProfileSummary: {x: margin, y: 88, width: clientWidth - 2*margin, height: 24},
		idExport:         {x: margin, y: 118, width: 165, height: 36},
		idCancel:         {x: 195, y: 118, width: 90, height: 36},
		idOpenLast:       {x: 295, y: 118, width: 135, height: 36},
		idDetails:        {x: right - 110, y: 118, width: 110, height: 36},
		idProgress:       {x: margin, y: 166, width: clientWidth - 2*margin, height: 22},
		idStatus:         {x: margin, y: 196, width: clientWidth - 2*margin, height: 23},
		idLog:            {x: margin, y: 228, width: clientWidth - 2*margin, height: maxInt(minimumLogHeight, clientHeight-248)},
	}
	if !detailsVisible {
		layout[idLog] = controlRect{x: margin, y: 228, width: clientWidth - 2*margin, height: minimumLogHeight}
	}
	return layout
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func resizeControlsToClient(hwnd uintptr) {
	var rect RECT
	ok, _, _ := procGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&rect)))
	if ok != 0 {
		resizeControls(hwnd, int(rect.Right-rect.Left), int(rect.Bottom-rect.Top))
	}
}

func resizeControls(hwnd uintptr, clientWidth, clientHeight int) {
	if app == nil {
		return
	}
	for id, rect := range calculateControlLayout(clientWidth, clientHeight, app.detailsVisible) {
		h := app.controls[id]
		if h != 0 {
			procMoveWindow.Call(h, uintptr(rect.x), uintptr(rect.y), uintptr(rect.width), uintptr(rect.height), 0)
		}
	}
	procRedrawWindow.Call(hwnd, 0, 0, RDW_INVALIDATE|RDW_ERASE|RDW_ALLCHILDREN|RDW_UPDATENOW)
}

func setMinimumWindowSize(lparam uintptr, detailsVisible bool) {
	var info MINMAXINFO
	procMoveMemory.Call(uintptr(unsafe.Pointer(&info)), lparam, unsafe.Sizeof(info))
	minHeight := int32(300)
	if detailsVisible {
		minHeight = 430
	}
	info.PtMinTrackSize = POINT{X: 780, Y: minHeight}
	procMoveMemory.Call(lparam, uintptr(unsafe.Pointer(&info)), unsafe.Sizeof(info))
}

func control(parent uintptr, class, text string, style uint32, x, y, cx, cy, id int) uintptr {
	h, _, _ := procCreateWindowEx.Call(0, uintptr(unsafe.Pointer(w(class))), uintptr(unsafe.Pointer(w(text))), uintptr(style), uintptr(x), uintptr(y), uintptr(cx), uintptr(cy), parent, uintptr(id), 0, 0)
	if h != 0 && uiFont != 0 {
		procSendMessage.Call(h, WM_SETFONT, uiFont, 1)
	}
	return h
}
func label(parent uintptr, text string, x, y, cx, cy int) uintptr {
	return control(parent, "STATIC", text, WS_CHILD|WS_VISIBLE|SS_LEFT, x, y, cx, cy, 0)
}
func button(parent uintptr, text string, x, y, cx, cy, id int) uintptr {
	h := control(parent, "BUTTON", text, WS_CHILD|WS_VISIBLE|WS_TABSTOP|BS_PUSHBUTTON, x, y, cx, cy, id)
	app.controls[id] = h
	return h
}
func checkbox(parent uintptr, text string, x, y, cx, id int) uintptr {
	return control(parent, "BUTTON", text, WS_CHILD|WS_VISIBLE|WS_TABSTOP|BS_AUTOCHECKBOX, x, y, cx, 24, id)
}
func setText(h uintptr, s string) {
	if h != 0 {
		procSetWindowText.Call(h, uintptr(unsafe.Pointer(w(s))))
	}
}
func getText(h uintptr) string {
	n, _, _ := procGetWindowTextLength.Call(h)
	buf := make([]uint16, n+1)
	procGetWindowText.Call(h, uintptr(unsafe.Pointer(&buf[0])), n+1)
	return syscall.UTF16ToString(buf)
}
func appendLog(s string) {
	h := app.controls[idLog]
	if h == 0 {
		return
	}
	procSendMessage.Call(h, EM_SETSEL, 0x7fffffff, 0x7fffffff)
	procSendMessage.Call(h, EM_REPLACESEL, 0, uintptr(unsafe.Pointer(w(s))))
}
func message(hwnd uintptr, text, title string, flags uintptr) int {
	r, _, _ := procMessageBox.Call(hwnd, uintptr(unsafe.Pointer(w(text))), uintptr(unsafe.Pointer(w(title))), flags)
	return int(r)
}

func populateProfiles() {
	procSendMessage.Call(app.controls[idProfile], CB_RESETCONTENT, 0, 0)
	selected := 0
	for i, p := range app.profiles {
		procSendMessage.Call(app.controls[idProfile], CB_ADDSTRING, 0, uintptr(unsafe.Pointer(w(p.Name))))
		if p.ID == app.settings.SelectedProfileID {
			selected = i
		}
	}
	procSendMessage.Call(app.controls[idProfile], CB_SETCURSEL, uintptr(selected), 0)
	applyProfile(app.profiles[selected])
}
func currentProfileIndex() int {
	r, _, _ := procSendMessage.Call(app.controls[idProfile], CB_GETCURSEL, 0, 0)
	return int(r)
}
func applyProfile(p core.Profile) {
	setText(app.controls[idProfileSummary], profileSummary(p, app.settings.BackupRetention))
}

func profileSummary(p core.Profile, retention int) string {
	parts := []string{"Arena data", "Printing rows", core.LegalityLabel(p.Legality)}
	if p.Rich {
		parts[0] = "Rich metadata"
	}
	if p.Aggregate {
		parts[1] = "Aggregated by card name"
	}
	if p.ChangesOnly {
		parts[1] = "Changes only"
	}
	if p.Timestamped {
		parts = append(parts, "Timestamped filename")
	}
	if p.Backup {
		parts = append(parts, fmt.Sprintf("Keep %d backups", retention))
	}
	return strings.Join(parts, "  •  ")
}

func handleCommand(id, notify int) {
	switch id {
	case idProfile:
		if notify == CBN_SELCHANGE {
			idx := currentProfileIndex()
			if idx >= 0 && idx < len(app.profiles) {
				applyProfile(app.profiles[idx])
				app.settings.SelectedProfileID = app.profiles[idx].ID
				saveSettings()
			}
		}
	case idProfileOptions:
		showProfileEditor()
	case idBrowse:
		if path := browseFolder(app.hwnd); path != "" {
			setText(app.controls[idOutput], path)
		}
	case idExport:
		startExport()
	case idCancel:
		if app.cancel != nil {
			app.cancel()
			appendLog("Cancellation requested…\r\n")
		}
	case idHistory:
		text, err := core.RecentHistory(app.paths, 220)
		if err != nil {
			message(app.hwnd, err.Error(), "Could not read collection history", MB_OK|MB_ICONERROR)
			return
		}
		showDetails(true)
		setText(app.controls[idLog], text)
	case idDashboard:
		openExistingPath(filepath.Join(app.paths.Root, "last_dashboard.html"), "No dashboard has been generated yet. Run an export first.")
	case idOpenCache:
		openPath(app.paths.Runtime)
	case idClearCache:
		if app.running {
			message(app.hwnd, "Wait for the current export to finish before clearing the cache.", core.AppName, MB_OK|MB_ICONINFORMATION)
			return
		}
		if message(app.hwnd, "Clear all cached Scryfall metadata? The next Rich export will rebuild it.", core.AppName, MB_YESNO|MB_ICONWARNING) == IDYES {
			if err := core.ClearCache(app.paths); err != nil {
				message(app.hwnd, err.Error(), core.AppName, MB_OK|MB_ICONERROR)
			} else {
				appendLog("Scryfall cache cleared.\r\n")
				showCacheSummary()
			}
		}
	case idCheckUpdates:
		startUpdateCheck(true)
	case idAbout:
		showAbout()
	case idOpenLast:
		openLastExport()
	case idDetails:
		showDetails(!app.detailsVisible)
	case idMenuOpenOutput:
		openExistingPath(strings.TrimSpace(getText(app.controls[idOutput])), "The selected output folder does not exist yet.")
	case idMenuExit:
		procPostMessage.Call(app.hwnd, WM_CLOSE, 0, 0)
	case idMenuRefreshMetadata:
		if app.running {
			return
		}
		app.refreshAll = !app.refreshAll
		updateMenuChecks()
	case idMenuAutoUpdates:
		app.settings.AutoCheckUpdates = !app.settings.AutoCheckUpdates
		saveSettings()
		updateMenuChecks()
	}
}

func startExport() {
	if app.running {
		return
	}
	idx := currentProfileIndex()
	if idx < 0 || idx >= len(app.profiles) {
		return
	}
	profile := app.profiles[idx]
	out := strings.TrimSpace(getText(app.controls[idOutput]))
	ret := app.settings.BackupRetention
	if ret < 1 {
		ret = 20
	}
	app.settings.OutputDir = out
	app.settings.BackupRetention = ret
	app.settings.SelectedProfileID = profile.ID
	saveSettings()
	ctx, cancel := context.WithCancel(context.Background())
	app.cancel = cancel
	app.running = true
	enableRunning(true)
	setText(app.controls[idLog], "")
	appendLog("Starting " + profile.Name + " export…\r\n")
	refreshAll := app.refreshAll
	go func() {
		res, err := core.Export(ctx, app.paths, core.ExportOptions{Profile: profile, OutputDir: out, RefreshAll: refreshAll, BackupRetention: ret}, app.logger, func(p core.Progress) {
			app.mu.Lock()
			app.progress = p
			app.mu.Unlock()
			procPostMessage.Call(app.hwnd, WM_APP_PROGRESS, 0, 0)
		})
		app.mu.Lock()
		app.result = res
		app.err = err
		app.mu.Unlock()
		procPostMessage.Call(app.hwnd, WM_APP_DONE, 0, 0)
	}()
}
func enableRunning(v bool) {
	procEnableWindow.Call(app.controls[idExport], boolPtr(!v))
	procEnableWindow.Call(app.controls[idCancel], boolPtr(v))
	for _, id := range []int{idProfile, idProfileOptions, idBrowse, idOpenLast} {
		procEnableWindow.Call(app.controls[id], boolPtr(!v))
	}
}
func boolPtr(v bool) uintptr {
	if v {
		return 1
	}
	return 0
}
func finishExport() {
	app.mu.Lock()
	res, err := app.result, app.err
	app.mu.Unlock()
	app.running = false
	app.cancel = nil
	enableRunning(false)
	app.refreshAll = false
	updateMenuChecks()
	if finishCloseIfIdle() {
		return
	}
	if err != nil {
		if errors.Is(err, context.Canceled) {
			setText(app.controls[idStatus], "Cancelled")
			appendLog("Export cancelled.\r\n")
			return
		}
		setText(app.controls[idStatus], "Export failed")
		appendLog("ERROR: " + err.Error() + "\r\n")
		message(app.hwnd, err.Error(), "Export failed", MB_OK|MB_ICONERROR)
		return
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Export complete in %s\r\nOutput: %s\r\nUnique printings: %d\r\nUnique names: %d\r\nOwned copies: %d\r\nComplete playsets: %d\r\nStandard-legal printings: %d\r\nNew printings since previous export: %d\r\nNew Scryfall metadata records: %d\r\nCached names: %d\r\n", res.Duration.Round(time.Millisecond), res.OutputPath, res.Stats.UniquePrintings, res.Stats.UniqueNames, res.Stats.TotalCopies, res.Stats.CompletePlaysets, res.Stats.StandardLegal, res.NewPrintings, res.NewMetadata, res.CacheNames)
	if res.BackupPath != "" {
		fmt.Fprintf(&b, "Backup: %s\r\n", res.BackupPath)
	}
	if len(res.Warnings) > 0 {
		b.WriteString("\r\nWarnings:\r\n")
		for _, x := range res.Warnings {
			b.WriteString("• " + x + "\r\n")
		}
	}
	setText(app.controls[idLog], b.String())
	app.settings.LastOutputPath = res.OutputPath
	saveSettings()
	message(app.hwnd, "Collection export completed successfully.", core.AppName, MB_OK|MB_ICONINFORMATION)
	showCacheSummary()
}

func requestClose(hwnd uintptr) {
	if app == nil || app.closing {
		return
	}
	if app.running || app.downloadingUpdate {
		if message(hwnd, "Background work is still running. Cancel it and close?", core.AppName, MB_YESNO|MB_ICONWARNING) != IDYES {
			return
		}
	}
	app.closing = true
	if app.cancel != nil {
		app.cancel()
	}
	if app.updateCheckCancel != nil {
		app.updateCheckCancel()
	}
	if app.updateDownloadCancel != nil {
		app.updateDownloadCancel()
	}
	if app.running || app.checkingUpdate || app.downloadingUpdate {
		setText(app.controls[idStatus], "Closing…")
		procEnableWindow.Call(hwnd, 0)
		return
	}
	finishCloseIfIdle()
}

func finishCloseIfIdle() bool {
	if app == nil || !app.closing {
		return false
	}
	if app.running || app.checkingUpdate || app.downloadingUpdate {
		return true
	}
	saveSettings()
	procDestroyWindow.Call(app.hwnd)
	return true
}

func showDetails(visible bool) {
	if app == nil || app.detailsVisible == visible {
		return
	}
	app.detailsVisible = visible
	if visible {
		setText(app.controls[idDetails], "Hide details")
		procShowWindow.Call(app.controls[idLog], SW_SHOW)
	} else {
		setText(app.controls[idDetails], "Show details")
		procShowWindow.Call(app.controls[idLog], SW_HIDE)
	}
	var rect RECT
	if ok, _, _ := procGetWindowRect.Call(app.hwnd, uintptr(unsafe.Pointer(&rect))); ok != 0 {
		height := 320
		if visible {
			height = 720
		}
		procSetWindowPos.Call(app.hwnd, 0, 0, 0, uintptr(rect.Right-rect.Left), uintptr(height), SWP_NOMOVE|SWP_NOZORDER|SWP_NOACTIVATE)
	}
	resizeControlsToClient(app.hwnd)
}

func openLastExport() {
	path := strings.TrimSpace(app.settings.LastOutputPath)
	if path == "" {
		if snapshot, err := core.LoadLatestSnapshot(app.paths); err == nil {
			path = strings.TrimSpace(snapshot.OutputFile)
		}
	}
	openExistingPath(path, "No previous export is available. Run an export first.")
}

func openExistingPath(path, missingMessage string) {
	if strings.TrimSpace(path) == "" {
		message(app.hwnd, missingMessage, core.AppName, MB_OK|MB_ICONINFORMATION)
		return
	}
	if _, err := os.Stat(path); err != nil {
		message(app.hwnd, missingMessage+"\r\n\r\nExpected path:\r\n"+path, core.AppName, MB_OK|MB_ICONINFORMATION)
		return
	}
	openPath(path)
}

func showCacheSummary() {
	c, err := core.LoadCache(app.paths)
	if err != nil {
		appendLog("Cache status: unreadable (" + err.Error() + ")\r\n")
		return
	}
	appendLog(fmt.Sprintf("Cache status: %d card names, %d exact Arena IDs, %d set names.\r\n", len(c.ByName), len(c.ByArenaID), len(c.SetNames)))
}
func showAbout() {
	text := fmt.Sprintf("%s %s\r\nPublished by %s\r\n\r\nLicensed under GPL-3.0-or-later.\r\nSource: %s\r\n\r\nCache schema: %d\r\nData folder: %s\r\n\r\nCollection data stays on this computer. Rich exports send card names, or Arena card IDs for cards Scryfall can't match by name, to Scryfall only when metadata is missing, more than 7 days old, or a full refresh is requested.\r\n\r\nThis unofficial fan application is not affiliated with Wizards of the Coast or Scryfall. It is provided without warranty; see LICENSE for details.", core.AppName, core.AppVersion, core.Publisher, core.ProjectURL, core.CacheSchema, app.paths.Root)
	message(app.hwnd, text, "About", MB_OK|MB_ICONINFORMATION)
}
func browseFolder(owner uintptr) string {
	display := make([]uint16, 260)
	bi := BROWSEINFO{HwndOwner: owner, PszDisplayName: &display[0], LpszTitle: w("Choose the CSV output folder"), UlFlags: BIF_RETURNONLYFSDIRS | BIF_NEWDIALOGSTYLE}
	pidl, _, _ := procBrowseForFolder.Call(uintptr(unsafe.Pointer(&bi)))
	if pidl == 0 {
		return ""
	}
	defer procCoTaskMemFree.Call(pidl)
	path := make([]uint16, 32768)
	ok, _, _ := procGetPathFromIDList.Call(pidl, uintptr(unsafe.Pointer(&path[0])))
	if ok == 0 {
		return ""
	}
	return syscall.UTF16ToString(path)
}

func saveSettings() {
	if err := core.SaveSettings(app.paths, app.settings); err != nil {
		appendLog("Could not save settings: " + err.Error() + "\r\n")
	}
}
func openPath(path string) {
	verb := w("open")
	p := w(path)
	result, _, _ := procShellExecute.Call(0, uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(p)), 0, 0, SW_SHOWNORMAL)
	if result <= 32 {
		message(app.hwnd, fmt.Sprintf("Windows could not open:\r\n%s\r\n\r\nShell error: %d", path, result), core.AppName, MB_OK|MB_ICONERROR)
	}
}
func loadAppIcon(hwnd uintptr) {
	exe, _ := os.Executable()
	iconPath := filepath.Join(filepath.Dir(exe), "MTGA Collection Exporter.ico")
	h, _, _ := procLoadImage.Call(0, uintptr(unsafe.Pointer(w(iconPath))), IMAGE_ICON, 0, 0, LR_LOADFROMFILE|LR_DEFAULTSIZE)
	if h != 0 {
		procSendMessage.Call(hwnd, WM_SETICON, ICON_BIG, h)
		procSendMessage.Call(hwnd, WM_SETICON, ICON_SMALL, h)
	}
}
