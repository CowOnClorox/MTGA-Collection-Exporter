//go:build windows

package main

import (
	"syscall"
	"unsafe"
)

const (
	WM_CREATE                      = 0x0001
	WM_DESTROY                     = 0x0002
	WM_SIZE                        = 0x0005
	WM_SETFOCUS                    = 0x0007
	WM_KILLFOCUS                   = 0x0008
	WM_ENABLE                      = 0x000A
	WM_PAINT                       = 0x000F
	WM_CLOSE                       = 0x0010
	WM_ERASEBKGND                  = 0x0014
	WM_SYSCOLORCHANGE              = 0x0015
	WM_SETTINGCHANGE               = 0x001A
	WM_GETMINMAXINFO               = 0x0024
	WM_SETFONT                     = 0x0030
	WM_NOTIFY                      = 0x004E
	WM_SETICON                     = 0x0080
	WM_NCDESTROY                   = 0x0082
	WM_COMMAND                     = 0x0111
	WM_QUERYUISTATE                = 0x0129
	WM_CTLCOLOREDIT                = 0x0133
	WM_CTLCOLORLISTBOX             = 0x0134
	WM_CTLCOLORSTATIC              = 0x0138
	WM_MOUSEMOVE                   = 0x0200
	WM_MOUSELEAVE                  = 0x02A3
	WM_DPICHANGED                  = 0x02E0
	WM_DWMCOLORIZATIONCOLORCHANGED = 0x0320
	WM_USER                        = 0x0400
	DM_GETDEFID                    = WM_USER
	DC_HASDEFID                    = 0x534B
	WM_APP                         = 0x8000
	WM_APP_PROGRESS                = WM_APP + 1
	WM_APP_DONE                    = WM_APP + 2
	WM_APP_UPDATE_CHECK            = WM_APP + 3
	WM_APP_UPDATE_READY            = WM_APP + 4

	IDCANCEL = 2

	ICON_SMALL     = 0
	ICON_BIG       = 1
	SW_HIDE        = 0
	SW_SHOWNORMAL  = 1
	SW_SHOW        = 5
	SIZE_MINIMIZED = 1

	WS_OVERLAPPEDWINDOW  = 0x00CF0000
	WS_CAPTION           = 0x00C00000
	WS_SYSMENU           = 0x00080000
	WS_POPUP             = 0x80000000
	WS_CHILD             = 0x40000000
	WS_VISIBLE           = 0x10000000
	WS_CLIPCHILDREN      = 0x02000000
	WS_VSCROLL           = 0x00200000
	WS_TABSTOP           = 0x00010000
	WS_EX_DLGMODALFRAME  = 0x00000001
	ES_MULTILINE         = 0x0004
	ES_AUTOVSCROLL       = 0x0040
	ES_AUTOHSCROLL       = 0x0080
	ES_READONLY          = 0x0800
	ES_NUMBER            = 0x2000
	BS_PUSHBUTTON        = 0x00000000
	BS_AUTOCHECKBOX      = 0x00000003
	CBS_DROPDOWNLIST     = 0x0003
	CBS_HASSTRINGS       = 0x0200
	SS_LEFT              = 0x00000000
	SS_RIGHT             = 0x00000002
	SS_NOPREFIX          = 0x00000080
	SS_ENDELLIPSIS       = 0x00004000
	BM_GETCHECK          = 0x00F0
	BM_SETCHECK          = 0x00F1
	BST_UNCHECKED        = 0
	BST_CHECKED          = 1
	BN_CLICKED           = 0
	CB_ADDSTRING         = 0x0143
	CB_GETCURSEL         = 0x0147
	CB_GETLBTEXT         = 0x0148
	CB_GETLBTEXTLEN      = 0x0149
	CB_RESETCONTENT      = 0x014B
	CB_SETCURSEL         = 0x014E
	CB_SETITEMHEIGHT     = 0x0153
	CB_GETDROPPEDSTATE   = 0x0157
	CBN_SELCHANGE        = 1
	CBN_DROPDOWN         = 7
	CBN_CLOSEUP          = 8
	EM_SETSEL            = 0x00B1
	EM_LIMITTEXT         = 0x00C5
	EM_REPLACESEL        = 0x00C2
	EN_SETFOCUS          = 0x0100
	EN_KILLFOCUS         = 0x0200
	MB_OK                = 0x00000000
	MB_YESNO             = 0x00000004
	MB_ICONERROR         = 0x00000010
	MB_ICONWARNING       = 0x00000030
	MB_ICONINFORMATION   = 0x00000040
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
	UISF_HIDEFOCUS       = 0x1
	TME_LEAVE            = 0x00000002

	NM_CUSTOMDRAW    = 0xFFFFFFF4 // -12 as a UINT
	CDDS_PREPAINT    = 0x00000001
	CDRF_DODEFAULT   = 0x00000000
	CDRF_SKIPDEFAULT = 0x00000004
	CDIS_SELECTED    = 0x0001
	CDIS_DISABLED    = 0x0004
	CDIS_FOCUS       = 0x0010
	CDIS_HOT         = 0x0040

	MF_STRING       = 0x0000
	MF_GRAYED       = 0x0001
	MF_CHECKED      = 0x0008
	MF_SEPARATOR    = 0x0800
	TPM_RIGHTALIGN  = 0x0008
	TPM_BOTTOMALIGN = 0x0020
	TPM_VERTICAL    = 0x0040
	TPM_NONOTIFY    = 0x0080
	TPM_RETURNCMD   = 0x0100

	PS_SOLID          = 0
	NULL_BRUSH        = 5
	TRANSPARENT       = 1
	SRCCOPY           = 0x00CC0020
	DEFAULT_CHARSET   = 1
	CLEARTYPE_QUALITY = 5
	DT_CENTER         = 0x00000001
	DT_VCENTER        = 0x00000004
	DT_WORDBREAK      = 0x00000010
	DT_SINGLELINE     = 0x00000020
	DT_CALCRECT       = 0x00000400
	DT_NOPREFIX       = 0x00000800
	DT_END_ELLIPSIS   = 0x00008000
)

type POINT struct{ X, Y int32 }
type RECT struct{ Left, Top, Right, Bottom int32 }
type SIZE struct{ CX, CY int32 }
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
type PAINTSTRUCT struct {
	Hdc         uintptr
	FErase      int32
	RcPaint     RECT
	FRestore    int32
	FIncUpdate  int32
	RgbReserved [32]byte
}
type NMHDR struct {
	HwndFrom uintptr
	IDFrom   uintptr
	Code     uint32
}
type NMCUSTOMDRAW struct {
	Hdr        NMHDR
	DrawStage  uint32
	Hdc        uintptr
	Rc         RECT
	ItemSpec   uintptr
	ItemState  uint32
	ItemlParam uintptr
}
type TRACKMOUSEEVENT struct {
	CbSize      uint32
	DwFlags     uint32
	HwndTrack   uintptr
	DwHoverTime uint32
}
type TPMPARAMS struct {
	CbSize    uint32
	RcExclude RECT
}

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	comctl32 = syscall.NewLazyDLL("comctl32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	ole32    = syscall.NewLazyDLL("ole32.dll")

	procRegisterClassEx          = user32.NewProc("RegisterClassExW")
	procCreateWindowEx           = user32.NewProc("CreateWindowExW")
	procDefWindowProc            = user32.NewProc("DefWindowProcW")
	procShowWindow               = user32.NewProc("ShowWindow")
	procUpdateWindow             = user32.NewProc("UpdateWindow")
	procGetMessage               = user32.NewProc("GetMessageW")
	procIsDialogMessage          = user32.NewProc("IsDialogMessageW")
	procTranslateMessage         = user32.NewProc("TranslateMessage")
	procDispatchMessage          = user32.NewProc("DispatchMessageW")
	procPostQuitMessage          = user32.NewProc("PostQuitMessage")
	procSendMessage              = user32.NewProc("SendMessageW")
	procPostMessage              = user32.NewProc("PostMessageW")
	procSetWindowText            = user32.NewProc("SetWindowTextW")
	procGetWindowText            = user32.NewProc("GetWindowTextW")
	procGetWindowTextLength      = user32.NewProc("GetWindowTextLengthW")
	procGetClientRect            = user32.NewProc("GetClientRect")
	procGetWindowRect            = user32.NewProc("GetWindowRect")
	procMoveWindow               = user32.NewProc("MoveWindow")
	procSetWindowPos             = user32.NewProc("SetWindowPos")
	procRedrawWindow             = user32.NewProc("RedrawWindow")
	procInvalidateRect           = user32.NewProc("InvalidateRect")
	procEnableWindow             = user32.NewProc("EnableWindow")
	procIsWindowEnabled          = user32.NewProc("IsWindowEnabled")
	procDestroyWindow            = user32.NewProc("DestroyWindow")
	procMessageBox               = user32.NewProc("MessageBoxW")
	procLoadCursor               = user32.NewProc("LoadCursorW")
	procLoadImage                = user32.NewProc("LoadImageW")
	procSetForegroundWindow      = user32.NewProc("SetForegroundWindow")
	procGetDpiForWindow          = user32.NewProc("GetDpiForWindow")
	procAdjustWindowRectEx       = user32.NewProc("AdjustWindowRectEx")
	procAdjustWindowRectExForDpi = user32.NewProc("AdjustWindowRectExForDpi")
	procBeginPaint               = user32.NewProc("BeginPaint")
	procEndPaint                 = user32.NewProc("EndPaint")
	procGetDC                    = user32.NewProc("GetDC")
	procReleaseDC                = user32.NewProc("ReleaseDC")
	procFillRect                 = user32.NewProc("FillRect")
	procDrawText                 = user32.NewProc("DrawTextW")
	procTrackMouseEvent          = user32.NewProc("TrackMouseEvent")
	procGetFocus                 = user32.NewProc("GetFocus")
	procGetParent                = user32.NewProc("GetParent")
	procCreatePopupMenu          = user32.NewProc("CreatePopupMenu")
	procAppendMenu               = user32.NewProc("AppendMenuW")
	procTrackPopupMenuEx         = user32.NewProc("TrackPopupMenuEx")
	procDestroyMenu              = user32.NewProc("DestroyMenu")
	procSystemParametersInfo     = user32.NewProc("SystemParametersInfoW")
	procGetSysColor              = user32.NewProc("GetSysColor")

	procCreateMutex     = kernel32.NewProc("CreateMutexW")
	procGetLastError    = kernel32.NewProc("GetLastError")
	procGetModuleHandle = kernel32.NewProc("GetModuleHandleW")
	procGetProcAddress  = kernel32.NewProc("GetProcAddress")
	procMoveMemory      = kernel32.NewProc("RtlMoveMemory")

	procShellExecute      = shell32.NewProc("ShellExecuteW")
	procBrowseForFolder   = shell32.NewProc("SHBrowseForFolderW")
	procGetPathFromIDList = shell32.NewProc("SHGetPathFromIDListW")
	procCoTaskMemFree     = ole32.NewProc("CoTaskMemFree")

	procInitCommonControls   = comctl32.NewProc("InitCommonControls")
	procSetWindowSubclass    = comctl32.NewProc("SetWindowSubclass")
	procDefSubclassProc      = comctl32.NewProc("DefSubclassProc")
	procRemoveWindowSubclass = comctl32.NewProc("RemoveWindowSubclass")

	procCreateFont           = gdi32.NewProc("CreateFontW")
	procCreateSolidBrush     = gdi32.NewProc("CreateSolidBrush")
	procCreatePen            = gdi32.NewProc("CreatePen")
	procSelectObject         = gdi32.NewProc("SelectObject")
	procDeleteObject         = gdi32.NewProc("DeleteObject")
	procGetStockObject       = gdi32.NewProc("GetStockObject")
	procRoundRect            = gdi32.NewProc("RoundRect")
	procSetTextColor         = gdi32.NewProc("SetTextColor")
	procSetBkColor           = gdi32.NewProc("SetBkColor")
	procSetBkMode            = gdi32.NewProc("SetBkMode")
	procCreateCompatibleDC   = gdi32.NewProc("CreateCompatibleDC")
	procCreateCompatibleBmp  = gdi32.NewProc("CreateCompatibleBitmap")
	procBitBlt               = gdi32.NewProc("BitBlt")
	procDeleteDC             = gdi32.NewProc("DeleteDC")
	procGetTextExtentPoint32 = gdi32.NewProc("GetTextExtentPoint32W")
	procGetTextFace          = gdi32.NewProc("GetTextFaceW")
)

func w(s string) *uint16      { p, _ := syscall.UTF16PtrFromString(s); return p }
func loword(v uintptr) uint16 { return uint16(v & 0xffff) }
func hiword(v uintptr) uint16 { return uint16((v >> 16) & 0xffff) }
func boolArg(v bool) uintptr {
	if v {
		return 1
	}
	return 0
}

func control(parent uintptr, class, text string, style uint32, id int) uintptr {
	h, _, _ := procCreateWindowEx.Call(0, uintptr(unsafe.Pointer(w(class))), uintptr(unsafe.Pointer(w(text))), uintptr(style), 0, 0, 0, 0, parent, uintptr(id), 0, 0)
	return h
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

func setEnabled(h uintptr, enabled bool) {
	if h != 0 {
		procEnableWindow.Call(h, boolArg(enabled))
	}
}

func isEnabled(h uintptr) bool {
	r, _, _ := procIsWindowEnabled.Call(h)
	return r != 0
}

func setVisible(h uintptr, visible bool) {
	if h == 0 {
		return
	}
	cmd := uintptr(SW_HIDE)
	if visible {
		cmd = SW_SHOW
	}
	procShowWindow.Call(h, cmd)
}

func isChecked(h uintptr) bool {
	r, _, _ := procSendMessage.Call(h, BM_GETCHECK, 0, 0)
	return r == BST_CHECKED
}

func setChecked(h uintptr, value bool) {
	state := uintptr(BST_UNCHECKED)
	if value {
		state = BST_CHECKED
	}
	procSendMessage.Call(h, BM_SETCHECK, state, 0)
}

func move(h uintptr, r rect) {
	if h != 0 {
		procMoveWindow.Call(h, uintptr(r.x), uintptr(r.y), uintptr(r.w), uintptr(r.h), 1)
	}
}

func invalidate(h uintptr) {
	if h != 0 {
		procInvalidateRect.Call(h, 0, 1)
	}
}

func redrawAll(h uintptr) {
	procRedrawWindow.Call(h, 0, 0, RDW_INVALIDATE|RDW_ERASE|RDW_ALLCHILDREN|RDW_UPDATENOW)
}

func clientSize(h uintptr) (int, int) {
	var r RECT
	procGetClientRect.Call(h, uintptr(unsafe.Pointer(&r)))
	return int(r.Right - r.Left), int(r.Bottom - r.Top)
}

func windowRect(h uintptr) RECT {
	var r RECT
	procGetWindowRect.Call(h, uintptr(unsafe.Pointer(&r)))
	return r
}

func message(hwnd uintptr, text, title string, flags uintptr) int {
	r, _, _ := procMessageBox.Call(hwnd, uintptr(unsafe.Pointer(w(text))), uintptr(unsafe.Pointer(w(title))), flags)
	return int(r)
}

// readPointer copies size bytes at the address carried in a message
// parameter into dst. Messages such as WM_NOTIFY pass structures this way.
func readPointer(dst unsafe.Pointer, src uintptr, size uintptr) {
	procMoveMemory.Call(uintptr(dst), src, size)
}

// writePointer copies size bytes from src to the address carried in a
// message parameter.
func writePointer(dst uintptr, src unsafe.Pointer, size uintptr) {
	procMoveMemory.Call(dst, uintptr(src), size)
}
