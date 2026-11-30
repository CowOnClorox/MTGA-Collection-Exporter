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
	profileEditorClass = "MTGACollectionExporterProfileEditor"
	editorStyle        = WS_POPUP | WS_CAPTION | WS_SYSMENU | WS_CLIPCHILDREN
	editorExStyle      = WS_EX_DLGMODALFRAME
	editorWidth        = 480
	checkIndent        = 30 // check box plus the gap before its text
)

const (
	idPEName = 3001 + iota
	idPENameLabel
	idPENote
	idPEContents
	idPERich
	idPERichNote
	idPEAggregate
	idPEAggregateNote
	idPEChanges
	idPELegalityLabel
	idPELegality
	idPELegalityNote
	idPEFiles
	idPETimestamped
	idPEBackup
	idPEKeepLabel
	idPERetention
	idPEKeepSuffix
	idPESavesAs
	idPESave
	idPEDelete
	idPECancel
)

type profileEditorState struct {
	hwnd        uintptr
	ui          *uiWindow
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
	instance, _, _ := procGetModuleHandle.Call(0)
	hwnd, _, _ := procCreateWindowEx.Call(
		editorExStyle,
		uintptr(unsafe.Pointer(w(profileEditorClass))),
		uintptr(unsafe.Pointer(w("Edit profile"))),
		editorStyle,
		0, 0, 100, 100,
		app.hwnd, 0, instance, 0,
	)
	if hwnd == 0 {
		profileEditor = nil
		message(app.hwnd, "Could not open the profile editor.", core.AppName, MB_OK|MB_ICONERROR)
		return
	}
	layoutProfileEditor(true)
	procEnableWindow.Call(app.hwnd, 0)
	loadAppIcon(hwnd)
	procShowWindow.Call(hwnd, SW_SHOW)
	procUpdateWindow.Call(hwnd)
	procSetForegroundWindow.Call(hwnd)
	setFocus(profileEditor.controls[idPEName])
}

func registerProfileEditorClass() {
	instance, _, _ := procGetModuleHandle.Call(0)
	cursor, _, _ := procLoadCursor.Call(0, 32512)
	wc := WNDCLASSEX{
		CbSize:        uint32(unsafe.Sizeof(WNDCLASSEX{})),
		LpfnWndProc:   syscall.NewCallback(profileEditorWndProc),
		HInstance:     instance,
		HCursor:       cursor,
		LpszClassName: w(profileEditorClass),
	}
	procRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc)))
	profileEditorClassRegistered = true
}

func profileEditorWndProc(hwnd uintptr, msg uint32, wparam, lparam uintptr) uintptr {
	if profileEditor != nil && profileEditor.ui != nil && profileEditor.ui.hwnd == hwnd {
		if r, handled := profileEditor.ui.handle(msg, wparam, lparam); handled {
			return r
		}
	}
	switch msg {
	case WM_CREATE:
		profileEditor.hwnd = hwnd
		profileEditor.ui = newUIWindow(hwnd)
		profileEditor.ui.layout = func() { layoutProfileEditor(false) }
		applyWindowFrame(hwnd)
		createProfileEditorControls()
		return 0
	case DM_GETDEFID:
		return DC_HASDEFID<<16 | idPESave
	case WM_COMMAND:
		handleProfileEditorCommand(int(loword(wparam)), int(hiword(wparam)))
		return 0
	case WM_CLOSE:
		closeProfileEditor()
		return 0
	case WM_NCDESTROY:
		if profileEditor != nil && profileEditor.hwnd == hwnd {
			if profileEditor.ui != nil {
				profileEditor.ui.release()
			}
			profileEditor = nil
		}
	}
	r, _, _ := procDefWindowProc.Call(hwnd, uintptr(msg), wparam, lparam)
	return r
}

func createProfileEditorControls() {
	e := profileEditor
	u, c := e.ui, e.controls
	p := e.source

	c[idPENameLabel] = u.label("Name", roleLabel, fontBody, idPENameLabel)
	name := p.Name
	if p.Builtin {
		name += " (copy)"
	}
	c[idPEName] = u.edit(name, idPEName, ES_AUTOHSCROLL)
	if p.Builtin {
		c[idPENote] = u.label("Built-in profiles can't be changed. Saving creates a new profile with your changes.", roleSecondary, fontCaption, idPENote)
	}

	c[idPEContents] = u.label("Contents", roleLabel, fontStrong, idPEContents)
	c[idPERich] = u.checkbox("Include card details", idPERich)
	c[idPERichNote] = u.label("Mana cost, colours, type, rules text and legality, downloaded from Scryfall.", roleSecondary, fontCaption, idPERichNote)
	c[idPEAggregate] = u.checkbox("One row per card name", idPEAggregate)
	c[idPEAggregateNote] = u.label("Adds up your copies across every printing.", roleSecondary, fontCaption, idPEAggregateNote)
	c[idPEChanges] = u.checkbox("Only cards that changed since the last export", idPEChanges)
	c[idPELegalityLabel] = u.label("Format", roleLabel, fontBody, idPELegalityLabel)
	legality := u.combo(idPELegality)
	c[idPELegality] = legality
	procSendMessage.Call(legality, CB_ADDSTRING, 0, uintptr(unsafe.Pointer(w("All formats"))))
	selected := 0
	for i, value := range core.SupportedLegalities() {
		procSendMessage.Call(legality, CB_ADDSTRING, 0, uintptr(unsafe.Pointer(w(core.LegalityLabel(value)))))
		if value == core.NormalizeLegality(p.Legality) {
			selected = i + 1
		}
	}
	procSendMessage.Call(legality, CB_SETCURSEL, uintptr(selected), 0)
	c[idPELegalityNote] = u.label("Leaves out cards that aren't legal in this format. Needs card details.", roleSecondary, fontCaption, idPELegalityNote)

	c[idPEFiles] = u.label("Files", roleLabel, fontStrong, idPEFiles)
	c[idPETimestamped] = u.checkbox("Add the date and time to the file name", idPETimestamped)
	c[idPEBackup] = u.checkbox("Back up the previous file before replacing it", idPEBackup)
	c[idPEKeepLabel] = u.label("Keep the", roleLabel, fontBody, idPEKeepLabel)
	c[idPERetention] = u.edit(strconv.Itoa(app.settings.BackupRetention), idPERetention, ES_NUMBER)
	procSendMessage.Call(c[idPERetention], EM_LIMITTEXT, 3, 0)
	c[idPEKeepSuffix] = u.label("most recent backups", roleLabel, fontBody, idPEKeepSuffix)
	c[idPESavesAs] = u.label("", roleSecondary, fontCaption, idPESavesAs)

	saveText := "Save"
	if p.Builtin {
		saveText = "Save as new profile"
	}
	c[idPESave] = u.button(saveText, idPESave, roleAccent)
	c[idPECancel] = u.button("Cancel", idPECancel, roleButton)
	footer := []int{idPESave, idPECancel}
	if !p.Builtin {
		c[idPEDelete] = u.button("Delete profile", idPEDelete, roleButton)
		footer = append(footer, idPEDelete)
	}
	for _, id := range footer {
		u.inFooter[c[id]] = true
	}

	setChecked(c[idPERich], p.Rich)
	setChecked(c[idPEAggregate], p.Aggregate)
	setChecked(c[idPEChanges], p.ChangesOnly)
	setChecked(c[idPETimestamped], p.Timestamped)
	setChecked(c[idPEBackup], p.Backup)
	refreshProfileEditor()
}

// editorLayout is where every profile editor control sits, in client pixels.
type editorLayout struct {
	nameLabel, nameFrame, note                     rect
	contents, rich, richNote, aggregate, aggNote   rect
	changes, legalityLabel, legality, legalityNote rect
	files, timestamped, backup                     rect
	keepLabel, retentionFrame, keepSuffix, savesAs rect
	delete, save, cancel                           rect
	footerTop, height                              int
}

// editorMetrics are the text measurements layoutEditor needs.
type editorMetrics struct {
	dpi                                 dpiScale
	noteHeight, richNote, aggregateNote int
	legalityNote, savesAs               int
	keepWidth, suffixWidth              int
	saveWidth, cancelWidth, deleteWidth int
}

func layoutEditor(m editorMetrics) editorLayout {
	d := m.dpi
	width := d.px(editorWidth)
	left, right := d.px(pageMargin), width-d.px(pageMargin)
	full := right - left
	line, row, check := d.px(labelHeight), d.px(rowHeight), d.px(20)
	indent := d.px(checkIndent)
	var l editorLayout
	y := d.px(topPadding)
	l.nameLabel = rect{left, y, full, line}
	y += line + d.px(labelGap)
	l.nameFrame = rect{left, y, full, row}
	y += row
	if m.noteHeight > 0 {
		y += d.px(labelGap)
		l.note = rect{left, y, full, m.noteHeight}
		y += m.noteHeight
	}
	y += d.px(sectionGap)
	l.contents = rect{left, y, full, line}
	y += line + d.px(12)
	l.rich = rect{left, y, full, check}
	l.richNote = rect{left + indent, y + check + d.px(2), full - indent, m.richNote}
	y = l.richNote.bottom() + d.px(12)
	l.aggregate = rect{left, y, full, check}
	l.aggNote = rect{left + indent, y + check + d.px(2), full - indent, m.aggregateNote}
	y = l.aggNote.bottom() + d.px(12)
	l.changes = rect{left, y, full, check}
	y += check + d.px(16)
	l.legalityLabel = rect{left, y, full, line}
	y += line + d.px(labelGap)
	l.legality = rect{left, y, min(d.px(240), full), row}
	y += row + d.px(labelGap)
	l.legalityNote = rect{left, y, full, m.legalityNote}
	y += m.legalityNote + d.px(sectionGap)
	l.files = rect{left, y, full, line}
	y += line + d.px(12)
	l.timestamped = rect{left, y, full, check}
	y += check + d.px(12)
	l.backup = rect{left, y, full, check}
	y += check + d.px(12)
	x := left + indent
	l.keepLabel = rect{x, y + (row-line)/2, m.keepWidth, line}
	x += m.keepWidth + d.px(controlGap)
	l.retentionFrame = rect{x, y, d.px(64), row}
	x += d.px(64) + d.px(controlGap)
	l.keepSuffix = rect{x, y + (row-line)/2, min(m.suffixWidth, right-x), line}
	y += row + d.px(12)
	l.savesAs = rect{left, y, full, m.savesAs}
	y += m.savesAs + d.px(sectionGap)

	footer := d.px(footerHeight)
	l.footerTop = y
	l.height = y + footer
	buttonY := y + (footer-row)/2
	l.cancel = rect{right - m.cancelWidth, buttonY, m.cancelWidth, row}
	l.save = rect{l.cancel.x - d.px(controlGap) - m.saveWidth, buttonY, m.saveWidth, row}
	l.delete = rect{left, buttonY, m.deleteWidth, row}
	return l
}

// layoutProfileEditor positions the editor's controls and sizes the window
// to fit them, centring it over the main window when centre is true.
func layoutProfileEditor(centre bool) {
	e := profileEditor
	if e == nil || e.ui == nil {
		return
	}
	u, c := e.ui, e.controls
	d := u.dpi
	full := d.px(editorWidth - 2*pageMargin)
	indented := full - d.px(checkIndent)
	button := func(id int) int {
		if c[id] == 0 {
			return 0
		}
		return max(d.px(sideButton), u.textWidth(u.fonts.body, getText(c[id]))+d.px(32))
	}
	m := editorMetrics{
		dpi:           d,
		richNote:      u.textHeight(u.fonts.caption, getText(c[idPERichNote]), indented),
		aggregateNote: u.textHeight(u.fonts.caption, getText(c[idPEAggregateNote]), indented),
		legalityNote:  u.textHeight(u.fonts.caption, getText(c[idPELegalityNote]), full),
		savesAs:       max(u.textHeight(u.fonts.caption, getText(c[idPESavesAs]), full), d.px(16)),
		keepWidth:     u.textWidth(u.fonts.body, getText(c[idPEKeepLabel])) + d.px(2),
		suffixWidth:   u.textWidth(u.fonts.body, getText(c[idPEKeepSuffix])) + d.px(2),
		saveWidth:     button(idPESave),
		cancelWidth:   button(idPECancel),
		deleteWidth:   button(idPEDelete),
	}
	if c[idPENote] != 0 {
		m.noteHeight = u.textHeight(u.fonts.caption, getText(c[idPENote]), full)
	}
	l := layoutEditor(m)
	u.footerTop = l.footerTop
	move(c[idPENameLabel], l.nameLabel)
	u.placeField(c[idPEName], l.nameFrame, false)
	move(c[idPENote], l.note)
	move(c[idPEContents], l.contents)
	move(c[idPERich], l.rich)
	move(c[idPERichNote], l.richNote)
	move(c[idPEAggregate], l.aggregate)
	move(c[idPEAggregateNote], l.aggNote)
	move(c[idPEChanges], l.changes)
	move(c[idPELegalityLabel], l.legalityLabel)
	u.placeCombo(c[idPELegality], l.legality)
	move(c[idPELegalityNote], l.legalityNote)
	move(c[idPEFiles], l.files)
	move(c[idPETimestamped], l.timestamped)
	move(c[idPEBackup], l.backup)
	move(c[idPEKeepLabel], l.keepLabel)
	u.placeField(c[idPERetention], l.retentionFrame, false)
	move(c[idPEKeepSuffix], l.keepSuffix)
	move(c[idPESavesAs], l.savesAs)
	move(c[idPESave], l.save)
	move(c[idPECancel], l.cancel)
	move(c[idPEDelete], l.delete)

	outerWidth, outerHeight := windowSizeForClient(d.px(editorWidth), l.height, editorStyle, editorExStyle, d)
	if centre {
		owner := windowRect(app.hwnd)
		x := max(20, int(owner.Left)+(int(owner.Right-owner.Left)-outerWidth)/2)
		y := max(20, int(owner.Top)+(int(owner.Bottom-owner.Top)-outerHeight)/2)
		procSetWindowPos.Call(e.hwnd, 0, uintptr(x), uintptr(y), uintptr(outerWidth), uintptr(outerHeight), SWP_NOZORDER|SWP_NOACTIVATE)
	} else {
		procSetWindowPos.Call(e.hwnd, 0, 0, 0, uintptr(outerWidth), uintptr(outerHeight), SWP_NOMOVE|SWP_NOZORDER|SWP_NOACTIVATE)
	}
	redrawAll(e.hwnd)
}

func handleProfileEditorCommand(id, notify int) {
	e := profileEditor
	if e == nil {
		return
	}
	switch id {
	case idPELegality:
		if notify == CBN_SELCHANGE {
			refreshProfileEditor()
		}
		return
	case IDCANCEL:
		closeProfileEditor()
		return
	}
	if notify != BN_CLICKED {
		return
	}
	switch id {
	case idPERich, idPEAggregate, idPEChanges, idPETimestamped, idPEBackup:
		refreshProfileEditor()
	case idPESave:
		saveProfileEditor()
	case idPEDelete:
		deleteProfileEditor()
	case idPECancel:
		closeProfileEditor()
	}
}

// closeProfileEditor re-enables the main window before destroying the
// editor, so Windows hands activation back to it rather than another app.
func closeProfileEditor() {
	e := profileEditor
	if e == nil || e.hwnd == 0 {
		return
	}
	procEnableWindow.Call(app.hwnd, 1)
	procSetForegroundWindow.Call(app.hwnd)
	procDestroyWindow.Call(e.hwnd)
}

// editorProfile reads the profile the editor currently describes.
func editorProfile() core.Profile {
	c := profileEditor.controls
	p := profileEditor.source
	p.Name = strings.TrimSpace(getText(c[idPEName]))
	p.Rich = isChecked(c[idPERich])
	p.Aggregate = isChecked(c[idPEAggregate])
	p.ChangesOnly = isChecked(c[idPEChanges])
	p.Timestamped = isChecked(c[idPETimestamped])
	p.Backup = isChecked(c[idPEBackup])
	p.Legality = ""
	if p.Rich {
		p.Legality = selectedEditorLegality()
	}
	p.StandardOnly = false
	return p
}

// refreshProfileEditor enables the options that apply and updates the
// file name preview.
func refreshProfileEditor() {
	e := profileEditor
	u, c := e.ui, e.controls
	p := editorProfile()
	setEnabled(c[idPELegality], p.Rich)
	u.setDimmed(c[idPELegalityLabel], !p.Rich)
	for _, id := range []int{idPEKeepLabel, idPERetention, idPEKeepSuffix} {
		u.setDimmed(c[id], !p.Backup)
	}
	setText(c[idPESavesAs], "Saves as "+core.OutputFilename(p, time.Now()))
}

func saveProfileEditor() {
	e := profileEditor
	c := e.controls
	p := editorProfile()
	if p.Name == "" {
		message(e.hwnd, "Enter a name for the profile.", core.AppName, MB_OK|MB_ICONWARNING)
		setFocus(c[idPEName])
		return
	}
	for i, other := range app.profiles {
		if strings.EqualFold(other.Name, p.Name) && (e.source.Builtin || i != e.sourceIndex) {
			message(e.hwnd, "A profile called ‘"+other.Name+"’ already exists. Choose another name.", core.AppName, MB_OK|MB_ICONWARNING)
			setFocus(c[idPEName])
			return
		}
	}
	retention, err := strconv.Atoi(strings.TrimSpace(getText(c[idPERetention])))
	if err != nil || retention < 1 || retention > 999 {
		message(e.hwnd, "Enter a number of backups from 1 to 999.", core.AppName, MB_OK|MB_ICONWARNING)
		setFocus(c[idPERetention])
		return
	}
	p.Builtin = false

	profiles := append([]core.Profile(nil), app.profiles...)
	if e.source.Builtin {
		p.ID = "custom-" + strconv.FormatInt(time.Now().UnixNano(), 36)
		profiles = append(profiles, p)
	} else {
		profiles[e.sourceIndex] = p
	}
	settings := app.settings
	settings.BackupRetention = retention
	settings.Profiles = profiles
	settings.SelectedProfileID = p.ID
	if err := core.SaveSettings(app.paths, settings); err != nil {
		message(e.hwnd, err.Error(), "Could not save the profile", MB_OK|MB_ICONERROR)
		return
	}
	app.profiles = profiles
	app.settings = settings
	populateProfiles()
	appendLog("Saved profile: " + p.Name + "\r\n")
	closeProfileEditor()
}

func deleteProfileEditor() {
	e := profileEditor
	if e == nil || e.source.Builtin {
		return
	}
	if message(e.hwnd, "Delete the profile ‘"+e.source.Name+"’?", core.AppName, MB_YESNO|MB_ICONWARNING) != IDYES {
		return
	}
	idx := e.sourceIndex
	profiles := append([]core.Profile(nil), app.profiles[:idx]...)
	profiles = append(profiles, app.profiles[idx+1:]...)
	settings := app.settings
	settings.Profiles = profiles
	settings.SelectedProfileID = "basic-printings"
	if err := core.SaveSettings(app.paths, settings); err != nil {
		message(e.hwnd, err.Error(), "Could not delete the profile", MB_OK|MB_ICONERROR)
		return
	}
	app.profiles = profiles
	app.settings = settings
	populateProfiles()
	closeProfileEditor()
}

func selectedEditorLegality() string {
	index, _, _ := procSendMessage.Call(profileEditor.controls[idPELegality], CB_GETCURSEL, 0, 0)
	if int(int32(index)) <= 0 {
		return ""
	}
	legalities := core.SupportedLegalities()
	if int(index)-1 >= len(legalities) {
		return ""
	}
	return legalities[int(index)-1]
}
