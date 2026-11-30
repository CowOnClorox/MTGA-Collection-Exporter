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

const className = "MTGACollectionExporter"

const (
	idProfile = 1001 + iota
	idProfileLabel
	idProfileOptions
	idProfileSummary
	idOutputLabel
	idOutput
	idBrowse
	idStatus
	idStatusLine2
	idStatusDetail
	idLinkA
	idLinkB
	idLog
	idDetails
	idMore
	idExport
)

const mainStyle = WS_OVERLAPPEDWINDOW | WS_CLIPCHILDREN

var app *application

type application struct {
	hwnd     uintptr
	ui       *uiWindow
	controls map[int]uintptr
	layout   mainLayout
	paths    core.Paths
	settings core.Settings
	logger   *core.Logger
	profiles []core.Profile

	status       statusView
	progressArea rect
	stripArea    rect

	mu                   sync.Mutex
	progress             core.Progress
	result               core.ExportResult
	err                  error
	cancel               context.CancelFunc
	running              bool
	cancelling           bool
	exportProfile        core.Profile
	detailsVisible       bool
	refreshAll           bool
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
	loadTheme()
	instance, _, _ := procGetModuleHandle.Call(0)
	cls := w(className)
	cursor, _, _ := procLoadCursor.Call(0, 32512)
	wc := WNDCLASSEX{CbSize: uint32(unsafe.Sizeof(WNDCLASSEX{})), LpfnWndProc: syscall.NewCallback(wndProc), HInstance: instance, HCursor: cursor, LpszClassName: cls}
	procRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc)))
	const useDefault = 0x80000000
	hwnd, _, _ := procCreateWindowEx.Call(0, uintptr(unsafe.Pointer(cls)), uintptr(unsafe.Pointer(w(core.AppName))), mainStyle, useDefault, useDefault, useDefault, useDefault, 0, 0, instance, 0)
	if hwnd == 0 {
		message(0, "Could not create the application window.", core.AppName, MB_OK|MB_ICONERROR)
		return
	}
	loadAppIcon(hwnd)
	sizeMainWindow(app.ui.dpi.px(mainWidth), false)
	procShowWindow.Call(hwnd, SW_SHOW)
	procUpdateWindow.Call(hwnd)
	procSetForegroundWindow.Call(hwnd)
	var msg MSG
	for {
		r, _, _ := procGetMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		if profileEditor != nil && profileEditor.hwnd != 0 {
			if handled, _, _ := procIsDialogMessage.Call(profileEditor.hwnd, uintptr(unsafe.Pointer(&msg))); handled != 0 {
				continue
			}
		}
		if handled, _, _ := procIsDialogMessage.Call(app.hwnd, uintptr(unsafe.Pointer(&msg))); handled != 0 {
			continue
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
	if app != nil && app.ui != nil && app.ui.hwnd == hwnd {
		if r, handled := app.ui.handle(msg, wparam, lparam); handled {
			return r
		}
	}
	switch msg {
	case WM_CREATE:
		app.hwnd = hwnd
		app.ui = newUIWindow(hwnd)
		app.ui.extra = paintStatusExtras
		app.ui.layout = layoutMainWindow
		applyWindowFrame(hwnd)
		createControls()
		startAutomaticUpdateCheck()
		return 0
	case WM_SIZE:
		if wparam != SIZE_MINIMIZED {
			layoutMainWindow()
		}
		return 0
	case WM_GETMINMAXINFO:
		if app != nil && app.ui != nil {
			setMinimumWindowSize(lparam)
		}
		return 0
	case DM_GETDEFID:
		if app.running {
			return 0
		}
		return DC_HASDEFID<<16 | idExport
	case WM_COMMAND:
		handleCommand(int(loword(wparam)), int(hiword(wparam)))
		return 0
	case WM_APP_PROGRESS:
		app.mu.Lock()
		p := app.progress
		app.mu.Unlock()
		if app.running && !app.cancelling {
			line, detail := progressText(p)
			showStatus(statusView{kind: statusRunning, line1: line, detail: detail, percent: p.Percent})
		}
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
	case WM_NCDESTROY:
		if app.ui != nil {
			app.ui.release()
			app.ui = nil
		}
	}
	r, _, _ := procDefWindowProc.Call(hwnd, uintptr(msg), wparam, lparam)
	return r
}

func createControls() {
	u := app.ui
	c := app.controls
	c[idProfileLabel] = u.label("Profile", roleLabel, fontBody, idProfileLabel)
	c[idProfile] = u.combo(idProfile)
	c[idProfileOptions] = u.button("Edit…", idProfileOptions, roleButton)
	c[idProfileSummary] = u.label("", roleSecondary, fontCaption, idProfileSummary)
	c[idOutputLabel] = u.label("Save to", roleLabel, fontBody, idOutputLabel)
	c[idOutput] = u.edit(app.settings.OutputDir, idOutput, ES_AUTOHSCROLL)
	c[idBrowse] = u.button("Change…", idBrowse, roleButton)

	c[idStatus] = u.add("STATIC", "", SS_LEFT|SS_NOPREFIX|SS_ENDELLIPSIS, idStatus, roleLabel, fontBody)
	c[idStatusLine2] = u.label("", roleSecondary, fontBody, idStatusLine2)
	c[idStatusDetail] = u.add("STATIC", "", SS_RIGHT|SS_NOPREFIX, idStatusDetail, roleSecondary, fontBody)
	c[idLinkA] = u.button("", idLinkA, roleLink)
	c[idLinkB] = u.button("", idLinkB, roleLink)
	c[idLog] = u.edit("", idLog, WS_VSCROLL|ES_MULTILINE|ES_AUTOVSCROLL|ES_READONLY)
	procSendMessage.Call(c[idLog], WM_SETFONT, u.fonts.caption, 0)
	u.fontOf[c[idLog]] = fontCaption
	setVisible(c[idLog], false)

	c[idDetails] = u.button("Show details", idDetails, roleLink)
	c[idMore] = u.iconButton("More options", glyphMore, idMore)
	c[idExport] = u.button("Export collection", idExport, roleAccent)
	for _, id := range []int{idDetails, idMore, idExport} {
		u.inFooter[c[id]] = true
	}

	populateProfiles()
	appendLog("Ready. Exports with card details download card data that is missing or more than 7 days old.\r\n")
	showCacheSummary()
	showStatus(idleStatus())
}

// mainLayout is where every main-window control sits, in client pixels.
type mainLayout struct {
	profileLabel, profile, profileOptions, summary rect
	outputLabel, outputFrame, browse               rect
	status, logFrame                               rect
	details, more, export                          rect
	footerTop, compactHeight                       int
}

// mainMetrics are the measurements layoutMain needs from the window.
type mainMetrics struct {
	width, height             int
	dpi                       dpiScale
	summaryHeight             int
	detailsWidth, exportWidth int
	details                   bool
}

// Main window measurements in pixels at 100% scaling.
const (
	mainWidth      = 640
	mainMinWidth   = 520
	pageMargin     = 24
	topPadding     = 20
	labelHeight    = 20
	labelGap       = 8
	rowHeight      = 32
	sideButton     = 96
	controlGap     = 8
	sectionGap     = 24
	statusHeight   = 88
	footerHeight   = 64
	logGap         = 16
	logMinHeight   = 160
	logOpenHeight  = 220
	exportMinWidth = 140
)

func layoutMain(m mainMetrics) mainLayout {
	d := m.dpi
	width := max(m.width, d.px(mainMinWidth))
	left, right := d.px(pageMargin), width-d.px(pageMargin)
	side, row := d.px(sideButton), d.px(rowHeight)
	fieldWidth := right - left - side - d.px(controlGap)

	var l mainLayout
	y := d.px(topPadding)
	l.profileLabel = rect{left, y, right - left, d.px(labelHeight)}
	y += d.px(labelHeight + labelGap)
	l.profile = rect{left, y, fieldWidth, row}
	l.profileOptions = rect{right - side, y, side, row}
	y += row + d.px(labelGap)
	l.summary = rect{left, y, right - left, m.summaryHeight}
	y += m.summaryHeight + d.px(sectionGap)
	l.outputLabel = rect{left, y, right - left, d.px(labelHeight)}
	y += d.px(labelHeight + labelGap)
	l.outputFrame = rect{left, y, fieldWidth, row}
	l.browse = rect{right - side, y, side, row}
	y += row + d.px(sectionGap)
	l.status = rect{left, y, right - left, d.px(statusHeight)}
	y += d.px(statusHeight)

	footer := d.px(footerHeight)
	l.compactHeight = y + d.px(sectionGap) + footer
	height := max(m.height, l.compactHeight)
	if m.details {
		height = max(height, l.compactHeight+d.px(logGap+logMinHeight))
		top := y + d.px(logGap)
		l.logFrame = rect{left, top, right - left, height - footer - d.px(sectionGap) - top}
	}
	l.footerTop = height - footer
	buttonY := l.footerTop + (footer-row)/2
	l.details = rect{left, buttonY, m.detailsWidth, row}
	l.export = rect{right - m.exportWidth, buttonY, m.exportWidth, row}
	l.more = rect{l.export.x - d.px(controlGap) - row, buttonY, row, row}
	return l
}

func currentMetrics(width, height int) mainMetrics {
	u := app.ui
	d := u.dpi
	contentWidth := max(width, d.px(mainMinWidth)) - 2*d.px(pageMargin)
	summary := max(u.textHeight(u.fonts.caption, getText(app.controls[idProfileSummary]), contentWidth), d.px(16))
	detailsWidth := max(u.textWidth(u.fonts.body, "Show details"), u.textWidth(u.fonts.body, "Hide details")) + d.px(4)
	exportWidth := max(d.px(exportMinWidth), u.textWidth(u.fonts.body, "Export collection")+d.px(32))
	return mainMetrics{width: width, height: height, dpi: d, summaryHeight: summary, detailsWidth: detailsWidth, exportWidth: exportWidth, details: app.detailsVisible}
}

func layoutMainWindow() {
	if app == nil || app.ui == nil || len(app.controls) == 0 {
		return
	}
	width, height := clientSize(app.hwnd)
	l := layoutMain(currentMetrics(width, height))
	app.layout = l
	u := app.ui
	c := app.controls
	u.footerTop = l.footerTop
	move(c[idProfileLabel], l.profileLabel)
	u.placeCombo(c[idProfile], l.profile)
	move(c[idProfileOptions], l.profileOptions)
	move(c[idProfileSummary], l.summary)
	move(c[idOutputLabel], l.outputLabel)
	u.placeField(c[idOutput], l.outputFrame, false)
	move(c[idBrowse], l.browse)
	if app.detailsVisible {
		u.placeField(c[idLog], l.logFrame, true)
	}
	move(c[idDetails], l.details)
	move(c[idMore], l.more)
	move(c[idExport], l.export)
	layoutStatus()
	redrawAll(app.hwnd)
}

// resizeMainWindow keeps the window's width and sets its height to fit the
// content, with room for the log when details is true.
func resizeMainWindow(details bool) {
	width, _ := clientSize(app.hwnd)
	sizeMainWindow(width, details)
}

func sizeMainWindow(width int, details bool) {
	if app == nil || app.ui == nil {
		return
	}
	d := app.ui.dpi
	width = max(width, d.px(mainMinWidth))
	l := layoutMain(currentMetrics(width, 0))
	height := l.compactHeight
	if details {
		height += d.px(logGap + logOpenHeight)
	}
	outerWidth, outerHeight := windowSizeForClient(width, height, mainStyle, 0, d)
	procSetWindowPos.Call(app.hwnd, 0, 0, 0, uintptr(outerWidth), uintptr(outerHeight), SWP_NOMOVE|SWP_NOZORDER|SWP_NOACTIVATE)
	layoutMainWindow()
}

func setMinimumWindowSize(lparam uintptr) {
	d := app.ui.dpi
	l := app.layout
	height := l.compactHeight
	if height == 0 {
		return
	}
	if app.detailsVisible {
		height += d.px(logGap + logMinHeight)
	}
	width, outerHeight := windowSizeForClient(d.px(mainMinWidth), height, mainStyle, 0, d)
	var info MINMAXINFO
	readPointer(unsafe.Pointer(&info), lparam, unsafe.Sizeof(info))
	info.PtMinTrackSize = POINT{X: int32(width), Y: int32(outerHeight)}
	writePointer(lparam, unsafe.Pointer(&info), unsafe.Sizeof(info))
}

// statusKind says how the status area under the form is arranged.
type statusKind int

const (
	statusIdle    statusKind = iota // a line of text, with links after it
	statusRunning                   // what the export is doing and a progress line
	statusResult                    // the outcome of an action
)

type statusLink struct {
	text   string
	action func()
}

type statusView struct {
	kind    statusKind
	line1   string
	role    controlRole // colour of line1
	line2   string      // secondary text under line1
	detail  string      // right-aligned beside line1 while running
	links   []statusLink
	percent int
	shares  []colourShare
}

func showStatus(s statusView) {
	if app.running && s.kind != statusRunning {
		return
	}
	app.status = s
	c := app.controls
	setText(c[idStatus], s.line1)
	app.ui.roles[c[idStatus]] = s.role
	setText(c[idStatusLine2], s.line2)
	setText(c[idStatusDetail], s.detail)
	for i, id := range []int{idLinkA, idLinkB} {
		if i < len(s.links) {
			setText(c[id], s.links[i].text)
		}
	}
	layoutStatus()
	invalidate(c[idStatus])
	invalidate(c[idStatusLine2])
	invalidate(c[idStatusDetail])
	r := app.layout.status.win()
	r.Top -= int32(app.ui.dpi.px(sectionGap))
	procInvalidateRect.Call(app.hwnd, uintptr(unsafe.Pointer(&r)), 0)
}

// layoutStatus arranges the status area for app.status. The block is
// anchored to the bottom of the area so it sits just above the footer.
func layoutStatus() {
	u, c, s, area := app.ui, app.controls, app.status, app.layout.status
	if area.w <= 0 {
		return
	}
	d := u.dpi
	line := d.px(20)
	linkGap := d.px(12)
	links := []uintptr{c[idLinkA], c[idLinkB]}
	for i, h := range links {
		setVisible(h, i < len(s.links))
	}
	app.progressArea, app.stripArea = rect{}, rect{}

	if s.kind == statusRunning {
		bar := d.px(3)
		y := area.bottom() - bar - d.px(10) - line
		detailWidth := min(u.textWidth(u.fonts.body, s.detail)+d.px(2), area.w/2)
		move(c[idStatus], rect{area.x, y, area.w - detailWidth - linkGap, line})
		move(c[idStatusDetail], rect{area.right() - detailWidth, y, detailWidth, line})
		setVisible(c[idStatus], true)
		setVisible(c[idStatusDetail], s.detail != "")
		setVisible(c[idStatusLine2], false)
		app.progressArea = rect{area.x, area.bottom() - bar, area.w, bar}
		return
	}
	setVisible(c[idStatusDetail], false)

	widths := make([]int, len(s.links))
	linksWidth := 0
	for i, l := range s.links {
		widths[i] = u.textWidth(u.fonts.body, l.text) + d.px(4)
		linksWidth += widths[i]
		if i > 0 {
			linksWidth += linkGap
		}
	}
	// Positions are worked out from the top of the block, then shifted down.
	type placement struct {
		h uintptr
		r rect
	}
	var placed []placement
	linksAt := func(x, y int) {
		for i, h := range links[:len(s.links)] {
			placed = append(placed, placement{h, rect{x, y, widths[i], line}})
			x += widths[i] + linkGap
		}
	}
	textWidth1 := u.textWidth(u.fonts.body, s.line1)
	cursor := line
	line1 := rect{area.x, 0, area.w, line}
	if s.line2 == "" {
		if len(s.links) > 0 {
			if x := area.x + textWidth1 + linkGap; x+linksWidth <= area.right() {
				line1.w = textWidth1 + d.px(2)
				linksAt(x, 0)
			} else {
				linksAt(area.x, cursor+d.px(2))
				cursor += d.px(2) + line
			}
		}
	} else {
		height2 := min(u.textHeight(u.fonts.body, s.line2, area.w), 2*line)
		top2 := cursor + d.px(2)
		line2 := rect{area.x, top2, area.w, height2}
		cursor = top2 + height2
		if len(s.links) > 0 {
			textWidth2 := u.textWidth(u.fonts.body, s.line2)
			if x := area.x + textWidth2 + linkGap; height2 <= line && x+linksWidth <= area.right() {
				line2.w = textWidth2 + d.px(2)
				linksAt(x, top2)
			} else {
				linksAt(area.x, cursor+d.px(2))
				cursor += d.px(2) + line
			}
		}
		placed = append(placed, placement{c[idStatusLine2], line2})
	}
	placed = append(placed, placement{c[idStatus], line1})
	stripTop := 0
	if len(s.shares) > 0 {
		stripTop = cursor + d.px(12)
		cursor = stripTop + d.px(6+8) + legendHeight(s.shares, area.w)
	}
	top := area.bottom() - cursor
	for _, p := range placed {
		p.r.y += top
		move(p.h, p.r)
	}
	setVisible(c[idStatus], s.line1 != "")
	setVisible(c[idStatusLine2], s.line2 != "")
	if len(s.shares) > 0 {
		app.stripArea = rect{area.x, top + stripTop, area.w, d.px(6)}
	}
}

var colourNames = [7]string{"White", "Blue", "Black", "Red", "Green", "Multicolour", "Colourless"}

// legendItems lays the colour legend out in rows inside width.
func legendItems(shares []colourShare, width int) (items []rect, height int) {
	u := app.ui
	d := u.dpi
	swatch, gap, row := d.px(8), d.px(16), d.px(16)
	x, y := 0, 0
	for _, s := range shares {
		w := swatch + d.px(6) + u.textWidth(u.fonts.caption, legendLabel(s))
		if x > 0 && x+w > width {
			x, y = 0, y+row+d.px(4)
		}
		items = append(items, rect{x, y, w, row})
		x += w + gap
	}
	if len(items) == 0 {
		return nil, 0
	}
	return items, y + row
}

func legendHeight(shares []colourShare, width int) int {
	_, h := legendItems(shares, width)
	return h
}

func legendLabel(s colourShare) string {
	return fmt.Sprintf("%s %d%%", colourNames[s.index], s.percent)
}

// paintStatusExtras draws the progress line and the colour breakdown.
func paintStatusExtras(hdc uintptr) {
	p := theme.palette
	d := app.ui.dpi
	if r := app.progressArea; r.w > 0 {
		fillRect(hdc, rect{r.x, r.y + r.h/2, r.w, 1}, p.progressTrack)
		filled := r.w * max(0, min(app.status.percent, 100)) / 100
		if filled > 0 {
			roundRect(hdc, rect{r.x, r.y, filled, r.h}, r.h/2, p.accent, p.accent)
		}
	}
	shares := app.status.shares
	r := app.stripArea
	if r.w <= 0 || len(shares) == 0 {
		return
	}
	gap := d.px(2)
	total := 0
	for _, s := range shares {
		total += s.count
	}
	available := r.w - gap*(len(shares)-1)
	x := r.x
	for i, s := range shares {
		w := available * s.count / total
		if i == len(shares)-1 {
			w = r.right() - x
		}
		fillRect(hdc, rect{x, r.y, w, r.h}, p.colours[s.index])
		x += w + gap
	}
	items, _ := legendItems(shares, r.w)
	top := r.bottom() + d.px(8)
	swatch := d.px(8)
	for i, s := range shares {
		item := items[i]
		item.x += r.x
		item.y += top
		roundRect(hdc, rect{item.x, item.y + (item.h-swatch)/2, swatch, swatch}, d.px(2), p.colours[s.index], p.colours[s.index])
		text := rect{item.x + swatch + d.px(6), item.y, item.w - swatch - d.px(6), item.h}
		drawText(hdc, legendLabel(s), text, app.ui.fonts.caption, p.textSecondary, DT_VCENTER|DT_SINGLELINE)
	}
}

func appendLog(s string) {
	h := app.controls[idLog]
	if h == 0 {
		return
	}
	procSendMessage.Call(h, EM_SETSEL, 0x7fffffff, 0x7fffffff)
	procSendMessage.Call(h, EM_REPLACESEL, 0, uintptr(unsafe.Pointer(w(s))))
}

func populateProfiles() {
	combo := app.controls[idProfile]
	procSendMessage.Call(combo, CB_RESETCONTENT, 0, 0)
	selected := 0
	for i, p := range app.profiles {
		procSendMessage.Call(combo, CB_ADDSTRING, 0, uintptr(unsafe.Pointer(w(p.Name))))
		if p.ID == app.settings.SelectedProfileID {
			selected = i
		}
	}
	procSendMessage.Call(combo, CB_SETCURSEL, uintptr(selected), 0)
	applyProfile(app.profiles[selected])
}

func currentProfileIndex() int {
	r, _, _ := procSendMessage.Call(app.controls[idProfile], CB_GETCURSEL, 0, 0)
	return int(int32(r))
}

func applyProfile(p core.Profile) {
	setText(app.controls[idProfileSummary], profileSummary(p, app.settings.BackupRetention))
	layoutMainWindow()
}

func handleCommand(id, notify int) {
	switch id {
	case idProfile:
		if notify == CBN_SELCHANGE {
			idx := currentProfileIndex()
			if idx >= 0 && idx < len(app.profiles) {
				app.settings.SelectedProfileID = app.profiles[idx].ID
				saveSettings()
				applyProfile(app.profiles[idx])
			}
		}
		return
	case idOutput:
		return
	}
	if notify != BN_CLICKED {
		return
	}
	switch id {
	case idProfileOptions:
		showProfileEditor()
	case idBrowse:
		if path := browseFolder(app.hwnd); path != "" {
			setText(app.controls[idOutput], path)
			app.settings.OutputDir = path
			saveSettings()
		}
	case idExport:
		if app.running {
			cancelExport()
		} else {
			startExport()
		}
	case idLinkA, idLinkB:
		i := 0
		if id == idLinkB {
			i = 1
		}
		if i < len(app.status.links) && app.status.links[i].action != nil {
			app.status.links[i].action()
		}
	case idDetails:
		showDetails(!app.detailsVisible)
	case idMore:
		showMoreMenu()
	default:
		handleMenuCommand(id)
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
	app.cancelling = false
	app.exportProfile = profile
	setRunning(true)
	showStatus(statusView{kind: statusRunning, line1: "Starting export"})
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

func cancelExport() {
	if app.cancel == nil || app.cancelling {
		return
	}
	app.cancelling = true
	app.cancel()
	setText(app.controls[idExport], "Cancelling…")
	setEnabled(app.controls[idExport], false)
	app.status.line1 = "Cancelling export"
	setText(app.controls[idStatus], app.status.line1)
	appendLog("Cancellation requested…\r\n")
}

// setRunning switches the form between editing and exporting.
func setRunning(running bool) {
	u, c := app.ui, app.controls
	for _, id := range []int{idProfile, idProfileOptions, idBrowse} {
		setEnabled(c[id], !running)
	}
	for _, id := range []int{idProfileLabel, idProfileSummary, idOutputLabel, idOutput} {
		u.setDimmed(c[id], running)
	}
	export := c[idExport]
	if running {
		setText(export, "Cancel")
		u.roles[export] = roleButton
	} else {
		setText(export, "Export collection")
		u.roles[export] = roleAccent
	}
	setEnabled(export, true)
	invalidate(export)
}

func finishExport() {
	app.mu.Lock()
	res, err := app.result, app.err
	app.mu.Unlock()
	app.running = false
	app.cancelling = false
	app.cancel = nil
	setRunning(false)
	app.refreshAll = false
	if finishCloseIfIdle() {
		return
	}
	if err != nil {
		if errors.Is(err, context.Canceled) {
			showStatus(statusView{kind: statusResult, line1: "Export cancelled.", role: roleSecondary})
			appendLog("Export cancelled.\r\n")
			return
		}
		showStatus(statusView{kind: statusResult, line1: "Export failed.", role: roleCritical, line2: shortError(err.Error()), links: []statusLink{{"Show details", func() { showDetails(true) }}}})
		appendLog("ERROR: " + err.Error() + "\r\n")
		return
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Export complete in %s\r\nOutput: %s\r\nRows written: %d\r\nUnique printings: %d\r\nUnique names: %d\r\nOwned copies: %d\r\nComplete playsets: %d\r\nStandard-legal printings: %d\r\nNew printings since previous export: %d\r\nNew card data records: %d\r\nCached names: %d\r\n", res.Duration.Round(time.Millisecond), res.OutputPath, res.Rows, res.Stats.UniquePrintings, res.Stats.UniqueNames, res.Stats.TotalCopies, res.Stats.CompletePlaysets, res.Stats.StandardLegal, res.NewPrintings, res.NewMetadata, res.CacheNames)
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
	path := res.OutputPath
	view := statusView{
		kind:  statusResult,
		line1: exportResultText(res, app.exportProfile),
		role:  roleLabel,
		line2: filepath.Base(path),
		links: []statusLink{
			{"Open file", func() { openExistingPath(path, "The exported file is no longer there.") }},
			{"Show in folder", func() { showInFolder(path) }},
		},
	}
	if app.exportProfile.Rich && !app.exportProfile.ChangesOnly {
		view.shares = colourShares(res.RowColors)
	}
	showStatus(view)
	showCacheSummary()
}

// idleStatus describes what to show when nothing is happening: an available
// update, else when the last export ran.
func idleStatus() statusView {
	if app.updateAvailable {
		manifest := app.updateManifest
		return statusView{kind: statusIdle, line1: "Version " + manifest.Version + " is available.", role: roleLabel, links: []statusLink{
			{"Download update", func() { startUpdateDownload(manifest) }},
			{"What's new", func() {
				showDetails(true)
				setText(app.controls[idLog], "Version "+manifest.Version+"\r\n\r\n"+strings.ReplaceAll(manifest.Notes, "\n", "\r\n"))
			}},
		}}
	}
	snapshot, err := core.LoadLatestSnapshot(app.paths)
	if err != nil || snapshot.CreatedAt.IsZero() {
		return statusView{kind: statusIdle}
	}
	view := statusView{kind: statusIdle, line1: lastExportText(snapshot.CreatedAt, time.Now()), role: roleSecondary}
	path := strings.TrimSpace(app.settings.LastOutputPath)
	if path == "" {
		path = strings.TrimSpace(snapshot.OutputFile)
	}
	if _, err := os.Stat(path); path != "" && err == nil {
		view.links = []statusLink{{"Open last export", func() { openExistingPath(path, "The last export is no longer there.") }}}
	}
	return view
}

func requestClose(hwnd uintptr) {
	if app == nil || app.closing {
		return
	}
	if app.running || app.downloadingUpdate {
		if message(hwnd, "An export or download is still running. Stop it and close?", core.AppName, MB_YESNO|MB_ICONWARNING) != IDYES {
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
	} else {
		setText(app.controls[idDetails], "Show details")
		delete(app.ui.frames, app.controls[idLog])
	}
	setVisible(app.controls[idLog], visible)
	resizeMainWindow(visible)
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

func showInFolder(path string) {
	if _, err := os.Stat(path); err != nil {
		openExistingPath(filepath.Dir(path), "The folder is no longer there.")
		return
	}
	args := w(`/select,"` + path + `"`)
	procShellExecute.Call(0, uintptr(unsafe.Pointer(w("open"))), uintptr(unsafe.Pointer(w("explorer.exe"))), uintptr(unsafe.Pointer(args)), 0, SW_SHOWNORMAL)
}

func showCacheSummary() {
	c, err := core.LoadCache(app.paths)
	if err != nil {
		appendLog("Card data cache: unreadable (" + err.Error() + ")\r\n")
		return
	}
	appendLog(fmt.Sprintf("Card data cache: %d card names, %d exact Arena IDs, %d set names.\r\n", len(c.ByName), len(c.ByArenaID), len(c.SetNames)))
}

func showAbout() {
	text := fmt.Sprintf("%s %s\r\nPublished by %s\r\n\r\nLicensed under GPL-3.0-or-later.\r\nSource: %s\r\n\r\nCache schema: %d\r\nData folder: %s\r\n\r\nCollection data stays on this computer. Exports with card details send card names, or Arena card IDs for cards Scryfall can't match by name, to Scryfall only when card data is missing, more than 7 days old, or a full refresh is requested.\r\n\r\nThis unofficial fan application is not affiliated with Wizards of the Coast or Scryfall. It is provided without warranty; see LICENSE for details.", core.AppName, core.AppVersion, core.Publisher, core.ProjectURL, core.CacheSchema, app.paths.Root)
	message(app.hwnd, text, "About", MB_OK|MB_ICONINFORMATION)
}

func browseFolder(owner uintptr) string {
	display := make([]uint16, 260)
	bi := BROWSEINFO{HwndOwner: owner, PszDisplayName: &display[0], LpszTitle: w("Choose where to save exports"), UlFlags: BIF_RETURNONLYFSDIRS | BIF_NEWDIALOGSTYLE}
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
