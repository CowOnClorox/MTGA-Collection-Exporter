//go:build windows

package main

import (
	"math"
	"syscall"
	"unsafe"
)

// color is a 0xRRGGBB value. GDI wants COLORREF (0x00BBGGRR); use ref.
type color uint32

func (c color) r() uint8 { return uint8(c >> 16) }
func (c color) g() uint8 { return uint8(c >> 8) }
func (c color) b() uint8 { return uint8(c) }

func (c color) ref() uintptr {
	return uintptr(uint32(c.r()) | uint32(c.g())<<8 | uint32(c.b())<<16)
}

func colorFromRef(ref uintptr) color {
	return color(uint32(ref&0xff)<<16 | uint32((ref>>8)&0xff)<<8 | uint32((ref>>16)&0xff))
}

// mix returns a blended toward b by amount (0 = a, 1 = b).
func mix(a, b color, amount float64) color {
	channel := func(x, y uint8) uint32 {
		return uint32(math.Round(float64(x)*(1-amount) + float64(y)*amount))
	}
	return color(channel(a.r(), b.r())<<16 | channel(a.g(), b.g())<<8 | channel(a.b(), b.b()))
}

func luminance(c color) float64 {
	linear := func(v uint8) float64 {
		s := float64(v) / 255
		if s <= 0.03928 {
			return s / 12.92
		}
		return math.Pow((s+0.055)/1.055, 2.4)
	}
	return 0.2126*linear(c.r()) + 0.7152*linear(c.g()) + 0.0722*linear(c.b())
}

// contrast is the WCAG contrast ratio between two colours.
func contrast(a, b color) float64 {
	la, lb := luminance(a), luminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

// palette holds every colour the windows paint with.
type palette struct {
	dark          bool
	highContrast  bool
	window        color // content surface
	footer        color // footer band
	divider       color
	text          color
	textSecondary color
	textDisabled  color
	critical      color
	control       color // button and dropdown fill
	controlHover  color
	controlPress  color
	controlBorder color
	controlEdge   color // darker bottom edge of buttons and dropdowns
	controlOff    color // disabled fill
	controlOffBdr color
	field         color // text box fill
	fieldEdge     color // text box bottom edge
	accent        color
	accentHover   color
	accentPress   color
	accentText    color
	link          color
	progressTrack color
	checkBorder   color
	colours       [7]color // white, blue, black, red, green, multicolour, colourless
}

// Windows 11 default accent shades, used when the system palette is unavailable.
const (
	defaultAccentLight = color(0x0067C0) // SystemAccentColorDark1
	defaultAccentDark  = color(0x4CC2FF) // SystemAccentColorLight2
)

func newPalette(dark bool, accentLight, accentDark color) palette {
	var p palette
	if dark {
		p = palette{
			dark:          true,
			window:        0x202020,
			footer:        0x1A1A1A,
			divider:       0x2E2E2E,
			text:          0xFFFFFF,
			textSecondary: 0xC5C5C5,
			textDisabled:  0x787878,
			critical:      0xFF99A4,
			control:       0x2D2D2D,
			controlHover:  0x323232,
			controlPress:  0x272727,
			controlBorder: 0x3A3A3A,
			controlEdge:   0x474747,
			controlOff:    0x262626,
			controlOffBdr: 0x303030,
			field:         0x2D2D2D,
			fieldEdge:     0x9A9A9A,
			accent:        accentDark,
			accentText:    0x000000,
			progressTrack: 0x9A9A9A,
			checkBorder:   0x9A9A9A,
			colours:       [7]color{0xF8F6D8, 0xC1D7E9, 0xBAB1AB, 0xE49977, 0xA3C095, 0xE3C668, 0x6F6F6F},
		}
	} else {
		p = palette{
			window:        0xFFFFFF,
			footer:        0xF3F3F3,
			divider:       0xE5E5E5,
			text:          0x1B1B1B,
			textSecondary: 0x616161,
			textDisabled:  0xA0A0A0,
			critical:      0xC42B1C,
			control:       0xFBFBFB,
			controlHover:  0xF6F6F6,
			controlPress:  0xF0F0F0,
			controlBorder: 0xE5E5E5,
			controlEdge:   0xC4C4C4,
			controlOff:    0xF7F7F7,
			controlOffBdr: 0xEBEBEB,
			field:         0xFBFBFB,
			fieldEdge:     0x8A8A8A,
			accent:        accentLight,
			accentText:    0xFFFFFF,
			progressTrack: 0x8A8A8A,
			checkBorder:   0x8A8A8A,
			colours:       [7]color{0xD9CC8C, 0x3F86C8, 0x4A4240, 0xD9573B, 0x3C8F57, 0xC9A23A, 0x9A9A9A},
		}
	}
	// Keep accent text readable whatever accent colour the user picked.
	if contrast(p.accentText, p.accent) < 4.5 {
		if contrast(0x000000, p.accent) >= contrast(0xFFFFFF, p.accent) {
			p.accentText = 0x000000
		} else {
			p.accentText = 0xFFFFFF
		}
	}
	p.accentHover = mix(p.accent, p.window, 0.1)
	p.accentPress = mix(p.accent, p.window, 0.2)
	p.link = p.accent
	if contrast(p.link, p.window) < 4.5 || contrast(p.link, p.footer) < 4.5 {
		p.link = p.text
	}
	return p
}

// highContrastPalette maps every role onto the user's high contrast colours.
func highContrastPalette() palette {
	sys := func(index uintptr) color {
		r, _, _ := procGetSysColor.Call(index)
		return colorFromRef(r)
	}
	const (
		colorWindow        = 5
		colorWindowText    = 8
		colorHighlight     = 13
		colorHighlightText = 14
		colorBtnFace       = 15
		colorGrayText      = 17
		colorBtnText       = 18
		colorHotlight      = 26
	)
	window, text := sys(colorWindow), sys(colorWindowText)
	face, faceText := sys(colorBtnFace), sys(colorBtnText)
	highlight := sys(colorHighlight)
	p := palette{
		highContrast: true,
		dark:         luminance(window) < 0.5,
		window:       window, footer: window, divider: text,
		text: text, textSecondary: text, textDisabled: sys(colorGrayText), critical: text,
		control: face, controlHover: face, controlPress: face, controlBorder: faceText, controlEdge: faceText,
		controlOff: face, controlOffBdr: sys(colorGrayText),
		field: window, fieldEdge: text,
		accent: highlight, accentHover: highlight, accentPress: highlight, accentText: sys(colorHighlightText),
		link: sys(colorHotlight), progressTrack: text, checkBorder: text,
	}
	for i := range p.colours {
		p.colours[i] = text
	}
	return p
}

var (
	advapi32                  = syscall.NewLazyDLL("advapi32.dll")
	dwmapi                    = syscall.NewLazyDLL("dwmapi.dll")
	uxtheme                   = syscall.NewLazyDLL("uxtheme.dll")
	ntdll                     = syscall.NewLazyDLL("ntdll.dll")
	procRegGetValue           = advapi32.NewProc("RegGetValueW")
	procDwmSetWindowAttribute = dwmapi.NewProc("DwmSetWindowAttribute")
	procSetWindowTheme        = uxtheme.NewProc("SetWindowTheme")
	procRtlGetVersion         = ntdll.NewProc("RtlGetVersion")
)

const (
	hkeyCurrentUser = 0x80000001
	rrfRTRegBinary  = 0x00000008
	rrfRTRegDword   = 0x00000010
)

func registryDword(key, value string) (uint32, bool) {
	var data uint32
	size := uint32(unsafe.Sizeof(data))
	r, _, _ := procRegGetValue.Call(hkeyCurrentUser, uintptr(unsafe.Pointer(w(key))), uintptr(unsafe.Pointer(w(value))), rrfRTRegDword, 0, uintptr(unsafe.Pointer(&data)), uintptr(unsafe.Pointer(&size)))
	return data, r == 0
}

func registryBinary(key, value string, data []byte) bool {
	size := uint32(len(data))
	r, _, _ := procRegGetValue.Call(hkeyCurrentUser, uintptr(unsafe.Pointer(w(key))), uintptr(unsafe.Pointer(w(value))), rrfRTRegBinary, 0, uintptr(unsafe.Pointer(&data[0])), uintptr(unsafe.Pointer(&size)))
	return r == 0 && int(size) == len(data)
}

// systemUsesDarkApps reports whether Windows is set to dark mode for apps.
func systemUsesDarkApps() bool {
	light, ok := registryDword(`Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, "AppsUseLightTheme")
	return ok && light == 0
}

// systemAccents returns the accent shades Windows uses for filled controls
// in light and dark mode.
func systemAccents() (light, dark color) {
	var data [32]byte
	if !registryBinary(`Software\Microsoft\Windows\CurrentVersion\Explorer\Accent`, "AccentPalette", data[:]) {
		return defaultAccentLight, defaultAccentDark
	}
	shade := func(i int) color {
		return color(uint32(data[i*4])<<16 | uint32(data[i*4+1])<<8 | uint32(data[i*4+2]))
	}
	return shade(4), shade(1) // AccentDark1, AccentLight2
}

func highContrastOn() bool {
	type highContrast struct {
		CbSize  uint32
		DwFlags uint32
		Scheme  *uint16
	}
	const spiGetHighContrast = 0x0042
	const hcfHighContrastOn = 0x1
	hc := highContrast{CbSize: uint32(unsafe.Sizeof(highContrast{}))}
	r, _, _ := procSystemParametersInfo.Call(spiGetHighContrast, uintptr(hc.CbSize), uintptr(unsafe.Pointer(&hc)), 0)
	return r != 0 && hc.DwFlags&hcfHighContrastOn != 0
}

func windowsBuild() uint32 {
	type osVersionInfo struct {
		Size, Major, Minor, Build, Platform uint32
		CSDVersion                          [128]uint16
	}
	info := osVersionInfo{Size: uint32(unsafe.Sizeof(osVersionInfo{}))}
	if procRtlGetVersion.Find() != nil {
		return 0
	}
	procRtlGetVersion.Call(uintptr(unsafe.Pointer(&info)))
	return info.Build
}

// theme is the palette in use and the GDI brushes WM_CTLCOLOR* hands out.
var theme struct {
	palette
	windowBrush uintptr
	fieldBrush  uintptr
	offBrush    uintptr
	listBrush   uintptr
}

func loadTheme() {
	var p palette
	if highContrastOn() {
		p = highContrastPalette()
	} else {
		light, dark := systemAccents()
		p = newPalette(systemUsesDarkApps(), light, dark)
	}
	for _, b := range []uintptr{theme.windowBrush, theme.fieldBrush, theme.offBrush, theme.listBrush} {
		if b != 0 {
			procDeleteObject.Call(b)
		}
	}
	theme.palette = p
	theme.windowBrush = solidBrush(p.window)
	theme.fieldBrush = solidBrush(p.field)
	theme.offBrush = solidBrush(p.controlOff)
	theme.listBrush = solidBrush(p.control)
	setAppMenuTheme(p.dark && !p.highContrast)
}

func solidBrush(c color) uintptr {
	b, _, _ := procCreateSolidBrush.Call(c.ref())
	return b
}

// setAppMenuTheme switches popup menus between light and dark. Windows has
// no documented switch for this; uxtheme ordinal 135 (SetPreferredAppMode)
// and 136 (FlushMenuThemes) are what Explorer and Notepad use, and exist from
// Windows 10 1809.
func setAppMenuTheme(dark bool) {
	if windowsBuild() < 17763 || uxtheme.Load() != nil {
		return
	}
	setMode, _, _ := procGetProcAddress.Call(uxtheme.Handle(), 135)
	flush, _, _ := procGetProcAddress.Call(uxtheme.Handle(), 136)
	if setMode == 0 || flush == 0 {
		return
	}
	const forceDark, forceLight = 2, 3
	mode := uintptr(forceLight)
	if dark {
		mode = forceDark
	}
	syscall.SyscallN(setMode, mode)
	syscall.SyscallN(flush)
}

// applyWindowFrame gives a top-level window a title bar that matches the theme.
func applyWindowFrame(hwnd uintptr) {
	if procDwmSetWindowAttribute.Find() != nil {
		return
	}
	value := int32(0)
	if theme.dark && !theme.highContrast {
		value = 1
	}
	const useImmersiveDarkMode, useImmersiveDarkModeBefore20H1 = 20, 19
	r, _, _ := procDwmSetWindowAttribute.Call(hwnd, useImmersiveDarkMode, uintptr(unsafe.Pointer(&value)), unsafe.Sizeof(value))
	if r != 0 {
		procDwmSetWindowAttribute.Call(hwnd, useImmersiveDarkModeBefore20H1, uintptr(unsafe.Pointer(&value)), unsafe.Sizeof(value))
	}
}

// applyControlTheme switches the parts of a standard control Windows still
// draws (scroll bars, dropdown lists) to dark or back.
func applyControlTheme(h uintptr, darkClass string) {
	if h == 0 || procSetWindowTheme.Find() != nil {
		return
	}
	if theme.dark && !theme.highContrast {
		procSetWindowTheme.Call(h, uintptr(unsafe.Pointer(w(darkClass))), 0)
	} else {
		procSetWindowTheme.Call(h, 0, 0)
	}
}

// dpiScale converts layout units (pixels at 100% scaling) to device pixels.
type dpiScale int

func (d dpiScale) px(v int) int {
	return int(math.Round(float64(v) * float64(d) / 96))
}

func windowDPI(hwnd uintptr) dpiScale {
	if procGetDpiForWindow.Find() == nil {
		if d, _, _ := procGetDpiForWindow.Call(hwnd); d != 0 {
			return dpiScale(d)
		}
	}
	return 96
}

// windowSizeForClient returns the outer size of a window whose client area
// is width by height device pixels.
func windowSizeForClient(width, height int, style, exStyle uint32, dpi dpiScale) (int, int) {
	r := RECT{Right: int32(width), Bottom: int32(height)}
	if procAdjustWindowRectExForDpi.Find() == nil {
		procAdjustWindowRectExForDpi.Call(uintptr(unsafe.Pointer(&r)), uintptr(style), 0, uintptr(exStyle), uintptr(dpi))
	} else {
		procAdjustWindowRectEx.Call(uintptr(unsafe.Pointer(&r)), uintptr(style), 0, uintptr(exStyle))
	}
	return int(r.Right - r.Left), int(r.Bottom - r.Top)
}

// fontSet holds the fonts of one window at its DPI.
type fontSet struct {
	body, caption, strong, underline, icon, iconSmall uintptr
}

const (
	glyphChevronDown = ""
	glyphMore        = ""
	glyphCheck       = ""
)

var textFace, iconFace string

// pickFace returns the first installed face from candidates.
func pickFace(candidates ...string) string {
	hdc, _, _ := procGetDC.Call(0)
	defer procReleaseDC.Call(0, hdc)
	for _, face := range candidates {
		f := createFont(face, 14, 400, false)
		old, _, _ := procSelectObject.Call(hdc, f)
		var buf [64]uint16
		procGetTextFace.Call(hdc, uintptr(len(buf)), uintptr(unsafe.Pointer(&buf[0])))
		procSelectObject.Call(hdc, old)
		procDeleteObject.Call(f)
		if syscall.UTF16ToString(buf[:]) == face {
			return face
		}
	}
	return candidates[len(candidates)-1]
}

func createFont(face string, pixels int, weight int, underline bool) uintptr {
	f, _, _ := procCreateFont.Call(uintptr(int32(-pixels)), 0, 0, 0, uintptr(weight), 0, boolArg(underline), 0, DEFAULT_CHARSET, 0, 0, CLEARTYPE_QUALITY, 0, uintptr(unsafe.Pointer(w(face))))
	return f
}

func newFontSet(d dpiScale) fontSet {
	if textFace == "" {
		textFace = pickFace("Segoe UI Variable Text", "Segoe UI")
		iconFace = pickFace("Segoe Fluent Icons", "Segoe MDL2 Assets")
	}
	return fontSet{
		body:      createFont(textFace, d.px(14), 400, false),
		caption:   createFont(textFace, d.px(12), 400, false),
		strong:    createFont(textFace, d.px(14), 600, false),
		underline: createFont(textFace, d.px(14), 400, true),
		icon:      createFont(iconFace, d.px(16), 400, false),
		iconSmall: createFont(iconFace, d.px(12), 400, false),
	}
}

func (f fontSet) release() {
	for _, h := range []uintptr{f.body, f.caption, f.strong, f.underline, f.icon, f.iconSmall} {
		if h != 0 {
			procDeleteObject.Call(h)
		}
	}
}
