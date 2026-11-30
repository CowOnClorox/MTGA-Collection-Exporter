//go:build windows

package main

import (
	"syscall"
	"unsafe"
)

var (
	procIsWindowVisible = user32.NewProc("IsWindowVisible")
	procSetFocus        = user32.NewProc("SetFocus")
)

const EM_SETREADONLY = 0x00CF

// rect is a rectangle in client pixels.
type rect struct{ x, y, w, h int }

func (r rect) right() int  { return r.x + r.w }
func (r rect) bottom() int { return r.y + r.h }
func (r rect) win() RECT {
	return RECT{Left: int32(r.x), Top: int32(r.y), Right: int32(r.right()), Bottom: int32(r.bottom())}
}
func (r rect) inset(dx, dy int) rect { return rect{r.x + dx, r.y + dy, r.w - 2*dx, r.h - 2*dy} }

// controlRole says how a child control is coloured and drawn.
type controlRole int

const (
	roleLabel     controlRole = iota // primary text
	roleSecondary                    // secondary text
	roleCritical                     // error text
	roleButton                       // standard push button
	roleAccent                       // filled accent push button
	roleLink                         // text-only push button
	roleIcon                         // square push button showing a glyph
	roleCheckbox                     // check box
	roleCombo                        // dropdown list
	roleField                        // text box, framed by the parent
)

type fontKind int

const (
	fontBody fontKind = iota
	fontCaption
	fontStrong
)

// uiWindow is a top-level window whose children it colours and draws in the
// current theme. The main window and the profile editor each own one.
type uiWindow struct {
	hwnd      uintptr
	dpi       dpiScale
	fonts     fontSet
	roles     map[uintptr]controlRole
	fontOf    map[uintptr]fontKind
	inFooter  map[uintptr]bool
	dimmed    map[uintptr]bool
	hot       map[uintptr]bool
	frames    map[uintptr]rect // text box → frame painted around it
	footerTop int              // client y of the footer; -1 when there is none
	glyphs    map[uintptr]string
	extra     func(hdc uintptr) // window-specific painting
	layout    func()            // repositions children; called after a DPI change
}

var uiWindows = map[uintptr]*uiWindow{}

func newUIWindow(hwnd uintptr) *uiWindow {
	d := windowDPI(hwnd)
	u := &uiWindow{
		hwnd: hwnd, dpi: d, fonts: newFontSet(d),
		roles: map[uintptr]controlRole{}, fontOf: map[uintptr]fontKind{},
		inFooter: map[uintptr]bool{}, dimmed: map[uintptr]bool{}, hot: map[uintptr]bool{},
		frames: map[uintptr]rect{}, glyphs: map[uintptr]string{}, footerTop: -1,
	}
	uiWindows[hwnd] = u
	return u
}

func (u *uiWindow) release() {
	delete(uiWindows, u.hwnd)
	u.fonts.release()
}

func (u *uiWindow) font(kind fontKind) uintptr {
	switch kind {
	case fontCaption:
		return u.fonts.caption
	case fontStrong:
		return u.fonts.strong
	default:
		return u.fonts.body
	}
}

func (u *uiWindow) add(class, text string, style uint32, id int, role controlRole, kind fontKind) uintptr {
	h := control(u.hwnd, class, text, WS_CHILD|WS_VISIBLE|style, id)
	u.roles[h] = role
	u.fontOf[h] = kind
	procSendMessage.Call(h, WM_SETFONT, u.font(kind), 0)
	return h
}

func (u *uiWindow) label(text string, role controlRole, kind fontKind, id int) uintptr {
	return u.add("STATIC", text, SS_LEFT|SS_NOPREFIX, id, role, kind)
}

func (u *uiWindow) button(text string, id int, role controlRole) uintptr {
	return u.add("BUTTON", text, WS_TABSTOP|BS_PUSHBUTTON, id, role, fontBody)
}

func (u *uiWindow) iconButton(label, glyph string, id int) uintptr {
	h := u.button(label, id, roleIcon)
	u.glyphs[h] = glyph
	return h
}

func (u *uiWindow) checkbox(text string, id int) uintptr {
	return u.add("BUTTON", text, WS_TABSTOP|BS_AUTOCHECKBOX, id, roleCheckbox, fontBody)
}

func (u *uiWindow) combo(id int) uintptr {
	h := u.add("COMBOBOX", "", WS_TABSTOP|WS_VSCROLL|CBS_DROPDOWNLIST|CBS_HASSTRINGS, id, roleCombo, fontBody)
	procSetWindowSubclass.Call(h, comboSubclass, 1, 0)
	applyControlTheme(h, "DarkMode_CFD")
	return h
}

func (u *uiWindow) edit(text string, id int, style uint32) uintptr {
	h := u.add("EDIT", text, WS_TABSTOP|style, id, roleField, fontBody)
	if style&ES_MULTILINE != 0 {
		applyControlTheme(h, "DarkMode_Explorer")
	}
	return h
}

// placeField positions a text box inside a painted frame.
func (u *uiWindow) placeField(h uintptr, frame rect, multiline bool) {
	u.frames[h] = frame
	if multiline {
		move(h, frame.inset(u.dpi.px(8), u.dpi.px(6)))
		return
	}
	lineHeight := u.dpi.px(20)
	move(h, rect{frame.x + u.dpi.px(11), frame.y + (frame.h-lineHeight)/2, frame.w - u.dpi.px(22), lineHeight})
}

// placeCombo positions a dropdown so its closed box fills row.
func (u *uiWindow) placeCombo(h uintptr, row rect) {
	procSendMessage.Call(h, CB_SETITEMHEIGHT, ^uintptr(0), uintptr(row.h-6))
	procSendMessage.Call(h, CB_SETITEMHEIGHT, 0, uintptr(u.dpi.px(28)))
	move(h, rect{row.x, row.y, row.w, row.h + u.dpi.px(280)})
}

func (u *uiWindow) setDimmed(h uintptr, dimmed bool) {
	if u.dimmed[h] == dimmed {
		return
	}
	u.dimmed[h] = dimmed
	if u.roles[h] == roleField {
		procSendMessage.Call(h, EM_SETREADONLY, boolArg(dimmed), 0)
		u.invalidateFrame(h)
	}
	invalidate(h)
}

func (u *uiWindow) invalidateFrame(h uintptr) {
	if f, ok := u.frames[h]; ok {
		r := f.win()
		procInvalidateRect.Call(u.hwnd, uintptr(unsafe.Pointer(&r)), 0)
	}
}

// setDPI recreates fonts for a new DPI and lays the window out again.
func (u *uiWindow) setDPI(d dpiScale) {
	if d == u.dpi {
		return
	}
	old := u.fonts
	u.dpi = d
	u.fonts = newFontSet(d)
	for h, kind := range u.fontOf {
		procSendMessage.Call(h, WM_SETFONT, u.font(kind), 0)
	}
	old.release()
	if u.layout != nil {
		u.layout()
	}
	redrawAll(u.hwnd)
}

// applyTheme repaints the window and its children in the current theme.
func (u *uiWindow) applyTheme() {
	applyWindowFrame(u.hwnd)
	for h, role := range u.roles {
		switch role {
		case roleCombo:
			applyControlTheme(h, "DarkMode_CFD")
		case roleField:
			applyControlTheme(h, "DarkMode_Explorer")
		}
	}
	redrawAll(u.hwnd)
}

func refreshTheme() {
	loadTheme()
	for _, u := range uiWindows {
		u.applyTheme()
	}
}

// handle processes the messages every themed window treats the same way.
func (u *uiWindow) handle(msg uint32, wparam, lparam uintptr) (uintptr, bool) {
	switch msg {
	case WM_ERASEBKGND:
		return 1, true
	case WM_PAINT:
		u.paint()
		return 0, true
	case WM_CTLCOLOREDIT, WM_CTLCOLORSTATIC, WM_CTLCOLORLISTBOX:
		return u.ctlColor(msg, wparam, lparam), true
	case WM_NOTIFY:
		return u.notify(lparam)
	case WM_COMMAND:
		if notify := hiword(wparam); notify == EN_SETFOCUS || notify == EN_KILLFOCUS {
			u.invalidateFrame(lparam)
		} else if notify == CBN_DROPDOWN || notify == CBN_CLOSEUP {
			invalidate(lparam)
		}
	case WM_DPICHANGED:
		var suggested RECT
		readPointer(unsafe.Pointer(&suggested), lparam, unsafe.Sizeof(suggested))
		procSetWindowPos.Call(u.hwnd, 0, uintptr(suggested.Left), uintptr(suggested.Top), uintptr(suggested.Right-suggested.Left), uintptr(suggested.Bottom-suggested.Top), SWP_NOZORDER|SWP_NOACTIVATE)
		u.setDPI(dpiScale(loword(wparam)))
		return 0, true
	case WM_SETTINGCHANGE, WM_SYSCOLORCHANGE, WM_DWMCOLORIZATIONCOLORCHANGED:
		refreshTheme()
	}
	return 0, false
}

func (u *uiWindow) paint() {
	var ps PAINTSTRUCT
	hdc, _, _ := procBeginPaint.Call(u.hwnd, uintptr(unsafe.Pointer(&ps)))
	defer procEndPaint.Call(u.hwnd, uintptr(unsafe.Pointer(&ps)))
	width, height := clientSize(u.hwnd)
	if width <= 0 || height <= 0 {
		return
	}
	mem, _, _ := procCreateCompatibleDC.Call(hdc)
	bmp, _, _ := procCreateCompatibleBmp.Call(hdc, uintptr(width), uintptr(height))
	oldBmp, _, _ := procSelectObject.Call(mem, bmp)

	p := theme.palette
	fillRect(mem, rect{0, 0, width, height}, p.window)
	if u.footerTop >= 0 {
		fillRect(mem, rect{0, u.footerTop, width, height - u.footerTop}, p.footer)
		fillRect(mem, rect{0, u.footerTop, width, 1}, p.divider)
	}
	focus, _, _ := procGetFocus.Call()
	for h, frame := range u.frames {
		if visible, _, _ := procIsWindowVisible.Call(h); visible != 0 {
			u.drawField(mem, frame, h == focus && !u.dimmed[h], u.dimmed[h])
		}
	}
	if u.extra != nil {
		u.extra(mem)
	}

	procBitBlt.Call(hdc, 0, 0, uintptr(width), uintptr(height), mem, 0, 0, SRCCOPY)
	procSelectObject.Call(mem, oldBmp)
	procDeleteObject.Call(bmp)
	procDeleteDC.Call(mem)
}

func (u *uiWindow) drawField(hdc uintptr, r rect, focused, dimmed bool) {
	p := theme.palette
	radius := u.dpi.px(4)
	if dimmed {
		roundRect(hdc, r, radius, p.controlOff, p.controlOffBdr)
		return
	}
	roundRect(hdc, r, radius, p.field, p.controlBorder)
	if focused {
		edge := u.dpi.px(2)
		fillRect(hdc, rect{r.x + radius/2, r.bottom() - edge, r.w - radius, edge}, p.accent)
	} else {
		fillRect(hdc, rect{r.x + radius/2, r.bottom() - 1, r.w - radius, 1}, p.fieldEdge)
	}
}

func (u *uiWindow) ctlColor(msg uint32, hdc, h uintptr) uintptr {
	p := theme.palette
	procSetBkMode.Call(hdc, TRANSPARENT)
	switch {
	case msg == WM_CTLCOLORLISTBOX:
		procSetTextColor.Call(hdc, p.text.ref())
		procSetBkColor.Call(hdc, p.control.ref())
		return theme.listBrush
	case u.roles[h] == roleField:
		if u.dimmed[h] {
			procSetTextColor.Call(hdc, p.textDisabled.ref())
			procSetBkColor.Call(hdc, p.controlOff.ref())
			return theme.offBrush
		}
		procSetTextColor.Call(hdc, p.text.ref())
		procSetBkColor.Call(hdc, p.field.ref())
		return theme.fieldBrush
	}
	text := p.text
	switch u.roles[h] {
	case roleSecondary:
		text = p.textSecondary
	case roleCritical:
		text = p.critical
	}
	if u.dimmed[h] {
		text = p.textDisabled
	}
	procSetTextColor.Call(hdc, text.ref())
	procSetBkColor.Call(hdc, p.window.ref())
	return theme.windowBrush
}

func (u *uiWindow) notify(lparam uintptr) (uintptr, bool) {
	var hdr NMHDR
	readPointer(unsafe.Pointer(&hdr), lparam, unsafe.Sizeof(hdr))
	if hdr.Code != NM_CUSTOMDRAW {
		return 0, false
	}
	switch u.roles[hdr.HwndFrom] {
	case roleButton, roleAccent, roleLink, roleIcon, roleCheckbox:
	default:
		return 0, false
	}
	var cd NMCUSTOMDRAW
	readPointer(unsafe.Pointer(&cd), lparam, unsafe.Sizeof(cd))
	if cd.DrawStage != CDDS_PREPAINT {
		return CDRF_DODEFAULT, true
	}
	r := rect{int(cd.Rc.Left), int(cd.Rc.Top), int(cd.Rc.Right - cd.Rc.Left), int(cd.Rc.Bottom - cd.Rc.Top)}
	u.drawButton(cd.Hdc, hdr.HwndFrom, r, cd.ItemState)
	return CDRF_SKIPDEFAULT, true
}

func focusCuesShown(h uintptr) bool {
	r, _, _ := procSendMessage.Call(h, WM_QUERYUISTATE, 0, 0)
	return r&UISF_HIDEFOCUS == 0
}

func (u *uiWindow) drawButton(hdc, h uintptr, r rect, state uint32) {
	p := theme.palette
	role := u.roles[h]
	background := p.window
	if u.inFooter[h] {
		background = p.footer
	}
	fillRect(hdc, r, background)
	disabled := state&CDIS_DISABLED != 0
	pressed := state&CDIS_SELECTED != 0
	hot := state&CDIS_HOT != 0
	focused := state&CDIS_FOCUS != 0 && focusCuesShown(h)
	radius := u.dpi.px(4)
	text := getText(h)
	center := uint32(DT_CENTER | DT_VCENTER | DT_SINGLELINE)

	switch role {
	case roleAccent:
		fill, ink := p.accent, p.accentText
		switch {
		case disabled:
			fill, ink = p.controlOff, p.textDisabled
		case pressed:
			fill = p.accentPress
		case hot:
			fill = p.accentHover
		}
		border := fill
		if disabled {
			border = p.controlOffBdr
		}
		roundRect(hdc, r, radius, fill, border)
		drawText(hdc, text, r, u.fonts.body, ink, center)
	case roleButton, roleIcon:
		fill, border, ink := p.control, p.controlBorder, p.text
		switch {
		case disabled:
			fill, border, ink = p.controlOff, p.controlOffBdr, p.textDisabled
		case pressed:
			fill, ink = p.controlPress, p.textSecondary
		case hot:
			fill = p.controlHover
		}
		roundRect(hdc, r, radius, fill, border)
		if !disabled && !pressed {
			fillRect(hdc, rect{r.x + radius/2, r.bottom() - 1, r.w - radius, 1}, p.controlEdge)
		}
		if role == roleIcon {
			drawText(hdc, u.glyphs[h], r, u.fonts.icon, ink, center)
		} else {
			drawText(hdc, text, r, u.fonts.body, ink, center)
		}
	case roleLink:
		ink, font := p.link, u.fonts.body
		switch {
		case disabled:
			ink = p.textDisabled
		case pressed:
			ink = p.textSecondary
		case hot:
			font = u.fonts.underline
		}
		drawText(hdc, text, r, font, ink, DT_VCENTER|DT_SINGLELINE)
	case roleCheckbox:
		size := u.dpi.px(18)
		box := rect{r.x + 1, r.y + (r.h-size)/2, size, size}
		checked := isChecked(h)
		ink := p.text
		switch {
		case disabled && checked:
			roundRect(hdc, box, radius, p.controlOffBdr, p.controlOffBdr)
			drawText(hdc, glyphCheck, box, u.fonts.iconSmall, p.textDisabled, center)
		case disabled:
			roundRect(hdc, box, radius, p.controlOff, p.controlOffBdr)
		case checked:
			fill := p.accent
			if pressed {
				fill = p.accentPress
			} else if hot {
				fill = p.accentHover
			}
			roundRect(hdc, box, radius, fill, fill)
			drawText(hdc, glyphCheck, box, u.fonts.iconSmall, p.accentText, center)
		default:
			fill := p.control
			if pressed {
				fill = p.controlPress
			} else if hot {
				fill = p.controlHover
			}
			roundRect(hdc, box, radius, fill, p.checkBorder)
		}
		if disabled {
			ink = p.textDisabled
		}
		gap := u.dpi.px(12)
		label := rect{box.right() + gap, r.y, r.right() - box.right() - gap, r.h}
		drawText(hdc, text, label, u.fonts.body, ink, DT_VCENTER|DT_SINGLELINE|DT_END_ELLIPSIS)
		if focused {
			focusRing(hdc, box.inset(-u.dpi.px(2), -u.dpi.px(2)), radius, p.text, u.dpi)
		}
		return
	}
	if focused {
		focusRing(hdc, r, radius, p.text, u.dpi)
	}
}

// comboSubclass is the subclass procedure that paints dropdowns. It is set
// in init because the procedure refers to it when removing itself.
var comboSubclass uintptr

func init() { comboSubclass = syscall.NewCallback(comboSubclassProc) }

func comboSubclassProc(hwnd, msg, wparam, lparam, id, ref uintptr) uintptr {
	parent, _, _ := procGetParent.Call(hwnd)
	u := uiWindows[parent]
	switch uint32(msg) {
	case WM_PAINT:
		if u != nil {
			u.paintCombo(hwnd)
			return 0
		}
	case WM_ERASEBKGND:
		return 1
	case WM_MOUSEMOVE:
		if u != nil && !u.hot[hwnd] {
			u.hot[hwnd] = true
			tme := TRACKMOUSEEVENT{CbSize: uint32(unsafe.Sizeof(TRACKMOUSEEVENT{})), DwFlags: TME_LEAVE, HwndTrack: hwnd}
			procTrackMouseEvent.Call(uintptr(unsafe.Pointer(&tme)))
			invalidate(hwnd)
		}
	case WM_MOUSELEAVE:
		if u != nil {
			u.hot[hwnd] = false
			invalidate(hwnd)
		}
	case WM_SETFOCUS, WM_KILLFOCUS, WM_ENABLE, CB_SETCURSEL:
		r, _, _ := procDefSubclassProc.Call(hwnd, msg, wparam, lparam)
		invalidate(hwnd)
		return r
	case WM_NCDESTROY:
		procRemoveWindowSubclass.Call(hwnd, comboSubclass, id)
	}
	r, _, _ := procDefSubclassProc.Call(hwnd, msg, wparam, lparam)
	return r
}

func (u *uiWindow) paintCombo(h uintptr) {
	var ps PAINTSTRUCT
	hdc, _, _ := procBeginPaint.Call(h, uintptr(unsafe.Pointer(&ps)))
	defer procEndPaint.Call(h, uintptr(unsafe.Pointer(&ps)))
	width, height := clientSize(h)
	if width <= 0 || height <= 0 {
		return
	}
	mem, _, _ := procCreateCompatibleDC.Call(hdc)
	bmp, _, _ := procCreateCompatibleBmp.Call(hdc, uintptr(width), uintptr(height))
	oldBmp, _, _ := procSelectObject.Call(mem, bmp)

	p := theme.palette
	r := rect{0, 0, width, height}
	fillRect(mem, r, p.window)
	dropped, _, _ := procSendMessage.Call(h, CB_GETDROPPEDSTATE, 0, 0)
	enabled := isEnabled(h)
	fill, border, ink, chevron := p.control, p.controlBorder, p.text, p.textSecondary
	switch {
	case !enabled:
		fill, border, ink, chevron = p.controlOff, p.controlOffBdr, p.textDisabled, p.textDisabled
	case dropped != 0:
		fill = p.controlPress
	case u.hot[h]:
		fill = p.controlHover
	}
	radius := u.dpi.px(4)
	roundRect(mem, r, radius, fill, border)
	if enabled {
		fillRect(mem, rect{radius / 2, height - 1, width - radius, 1}, p.controlEdge)
	}
	pad := u.dpi.px(11)
	glyph := u.dpi.px(12)
	text := comboText(h)
	drawText(mem, text, rect{pad, 0, width - 2*pad - glyph - u.dpi.px(8), height}, u.fonts.body, ink, DT_VCENTER|DT_SINGLELINE|DT_END_ELLIPSIS)
	drawText(mem, glyphChevronDown, rect{width - pad - glyph, 0, glyph, height}, u.fonts.iconSmall, chevron, DT_CENTER|DT_VCENTER|DT_SINGLELINE)
	if focus, _, _ := procGetFocus.Call(); focus == h && dropped == 0 && focusCuesShown(h) {
		focusRing(mem, r, radius, p.text, u.dpi)
	}

	procBitBlt.Call(hdc, 0, 0, uintptr(width), uintptr(height), mem, 0, 0, SRCCOPY)
	procSelectObject.Call(mem, oldBmp)
	procDeleteObject.Call(bmp)
	procDeleteDC.Call(mem)
}

func comboText(h uintptr) string {
	index, _, _ := procSendMessage.Call(h, CB_GETCURSEL, 0, 0)
	if int32(index) < 0 {
		return ""
	}
	n, _, _ := procSendMessage.Call(h, CB_GETLBTEXTLEN, index, 0)
	if int32(n) <= 0 {
		return ""
	}
	buf := make([]uint16, n+1)
	procSendMessage.Call(h, CB_GETLBTEXT, index, uintptr(unsafe.Pointer(&buf[0])))
	return syscall.UTF16ToString(buf)
}

func fillRect(hdc uintptr, r rect, c color) {
	if r.w <= 0 || r.h <= 0 {
		return
	}
	brush := solidBrush(c)
	rc := r.win()
	procFillRect.Call(hdc, uintptr(unsafe.Pointer(&rc)), brush)
	procDeleteObject.Call(brush)
}

func roundRect(hdc uintptr, r rect, radius int, fill, border color) {
	pen, _, _ := procCreatePen.Call(PS_SOLID, 1, border.ref())
	brush := solidBrush(fill)
	oldPen, _, _ := procSelectObject.Call(hdc, pen)
	oldBrush, _, _ := procSelectObject.Call(hdc, brush)
	procRoundRect.Call(hdc, uintptr(r.x), uintptr(r.y), uintptr(r.right()), uintptr(r.bottom()), uintptr(2*radius), uintptr(2*radius))
	procSelectObject.Call(hdc, oldPen)
	procSelectObject.Call(hdc, oldBrush)
	procDeleteObject.Call(pen)
	procDeleteObject.Call(brush)
}

// focusRing outlines r to show keyboard focus.
func focusRing(hdc uintptr, r rect, radius int, c color, d dpiScale) {
	width := d.px(2)
	pen, _, _ := procCreatePen.Call(PS_SOLID, uintptr(width), c.ref())
	hollow, _, _ := procGetStockObject.Call(NULL_BRUSH)
	oldPen, _, _ := procSelectObject.Call(hdc, pen)
	oldBrush, _, _ := procSelectObject.Call(hdc, hollow)
	in := r.inset(width/2, width/2)
	procRoundRect.Call(hdc, uintptr(in.x), uintptr(in.y), uintptr(in.right()+1), uintptr(in.bottom()+1), uintptr(2*radius), uintptr(2*radius))
	procSelectObject.Call(hdc, oldPen)
	procSelectObject.Call(hdc, oldBrush)
	procDeleteObject.Call(pen)
}

func drawText(hdc uintptr, s string, r rect, font uintptr, c color, flags uint32) {
	oldFont, _, _ := procSelectObject.Call(hdc, font)
	procSetTextColor.Call(hdc, c.ref())
	procSetBkMode.Call(hdc, TRANSPARENT)
	rc := r.win()
	procDrawText.Call(hdc, uintptr(unsafe.Pointer(w(s))), ^uintptr(0), uintptr(unsafe.Pointer(&rc)), uintptr(flags|DT_NOPREFIX))
	procSelectObject.Call(hdc, oldFont)
}

// textWidth measures s on one line in font.
func (u *uiWindow) textWidth(font uintptr, s string) int {
	if s == "" {
		return 0
	}
	hdc, _, _ := procGetDC.Call(u.hwnd)
	defer procReleaseDC.Call(u.hwnd, hdc)
	old, _, _ := procSelectObject.Call(hdc, font)
	defer procSelectObject.Call(hdc, old)
	units, _ := syscall.UTF16FromString(s)
	var size SIZE
	procGetTextExtentPoint32.Call(hdc, uintptr(unsafe.Pointer(&units[0])), uintptr(len(units)-1), uintptr(unsafe.Pointer(&size)))
	return int(size.CX)
}

// textHeight measures s wrapped to width in font.
func (u *uiWindow) textHeight(font uintptr, s string, width int) int {
	if s == "" {
		return 0
	}
	hdc, _, _ := procGetDC.Call(u.hwnd)
	defer procReleaseDC.Call(u.hwnd, hdc)
	old, _, _ := procSelectObject.Call(hdc, font)
	defer procSelectObject.Call(hdc, old)
	rc := RECT{Right: int32(width)}
	procDrawText.Call(hdc, uintptr(unsafe.Pointer(w(s))), ^uintptr(0), uintptr(unsafe.Pointer(&rc)), DT_CALCRECT|DT_WORDBREAK|DT_NOPREFIX)
	return int(rc.Bottom - rc.Top)
}

func setFocus(h uintptr) {
	procSetFocus.Call(h)
}
