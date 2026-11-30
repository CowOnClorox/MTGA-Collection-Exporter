//go:build windows

package main

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/CowOnClorox/MTGA-Collection-Exporter/core"
)

func testMetrics(width, height int, dpi dpiScale, details bool) mainMetrics {
	return mainMetrics{
		width: width, height: height, dpi: dpi,
		summaryHeight: dpi.px(32), detailsWidth: dpi.px(80), exportWidth: dpi.px(140),
		details: details,
	}
}

func TestLayoutMainAnchorsRightColumnAndFooter(t *testing.T) {
	for _, dpi := range []dpiScale{96, 144, 192} {
		for _, width := range []int{dpi.px(mainMinWidth), dpi.px(mainWidth), dpi.px(1100)} {
			l := layoutMain(testMetrics(width, 0, dpi, false))
			right := width - dpi.px(pageMargin)
			for name, r := range map[string]rect{"Edit": l.profileOptions, "Change": l.browse, "Export": l.export, "status": l.status, "summary": l.summary} {
				if r.right() != right {
					t.Errorf("dpi %d width %d: %s right edge = %d, want %d", dpi, width, name, r.right(), right)
				}
			}
			if l.profile.right() >= l.profileOptions.x || l.outputFrame.right() >= l.browse.x {
				t.Errorf("dpi %d width %d: fields overlap their buttons: %+v", dpi, width, l)
			}
			if l.more.right() >= l.export.x || l.details.right() >= l.more.x {
				t.Errorf("dpi %d width %d: footer buttons overlap: %+v %+v %+v", dpi, width, l.details, l.more, l.export)
			}
			if got, want := l.footerTop+dpi.px(footerHeight), l.compactHeight; got != want {
				t.Errorf("dpi %d width %d: footer ends at %d, want %d", dpi, width, got, want)
			}
			if l.status.bottom()+dpi.px(sectionGap) != l.footerTop {
				t.Errorf("dpi %d width %d: status ends at %d, footer starts at %d", dpi, width, l.status.bottom(), l.footerTop)
			}
		}
	}
}

func TestLayoutMainStacksRowsInOrder(t *testing.T) {
	l := layoutMain(testMetrics(640, 0, 96, false))
	order := []rect{l.profileLabel, l.profile, l.summary, l.outputLabel, l.outputFrame, l.status}
	for i := 1; i < len(order); i++ {
		if order[i].y < order[i-1].bottom() {
			t.Fatalf("row %d starts at %d, above the end of row %d at %d", i, order[i].y, i-1, order[i-1].bottom())
		}
	}
	if l.compactHeight != 404 {
		t.Errorf("compact height = %d, want 404 at 100%% scaling with a two-line summary", l.compactHeight)
	}
}

func TestLayoutMainClampsToMinimumWidth(t *testing.T) {
	minimum := layoutMain(testMetrics(520, 0, 96, false))
	narrow := layoutMain(testMetrics(300, 0, 96, false))
	if narrow != minimum {
		t.Fatalf("layout below the minimum width = %+v, want %+v", narrow, minimum)
	}
}

func TestLayoutMainGivesLogTheSpareHeight(t *testing.T) {
	compact := layoutMain(testMetrics(640, 0, 96, true))
	if compact.logFrame.h != logMinHeight {
		t.Fatalf("log height at the minimum = %d, want %d", compact.logFrame.h, logMinHeight)
	}
	tall := layoutMain(testMetrics(640, 900, 96, true))
	if tall.logFrame.y <= tall.status.bottom() || tall.logFrame.bottom()+sectionGap != tall.footerTop {
		t.Fatalf("log %+v does not fill the space between status %+v and footer %d", tall.logFrame, tall.status, tall.footerTop)
	}
	hidden := layoutMain(testMetrics(640, 900, 96, false))
	if hidden.logFrame != (rect{}) {
		t.Fatalf("log frame = %+v with details hidden, want none", hidden.logFrame)
	}
}

func TestLayoutEditorFitsButtonsAndFooter(t *testing.T) {
	for _, builtin := range []bool{false, true} {
		m := editorMetrics{dpi: 96, richNote: 16, aggregateNote: 16, legalityNote: 16, savesAs: 16, keepWidth: 56, suffixWidth: 130, saveWidth: 96, cancelWidth: 96}
		if builtin {
			m.noteHeight, m.saveWidth = 32, 150
		} else {
			m.deleteWidth = 120
		}
		l := layoutEditor(m)
		if l.save.right() >= l.cancel.x || (!builtin && l.delete.right() >= l.save.x) {
			t.Errorf("builtin=%v: footer buttons overlap: %+v %+v %+v", builtin, l.delete, l.save, l.cancel)
		}
		if l.cancel.right() != editorWidth-pageMargin {
			t.Errorf("builtin=%v: Cancel ends at %d", builtin, l.cancel.right())
		}
		if l.savesAs.bottom() > l.footerTop || l.height != l.footerTop+footerHeight {
			t.Errorf("builtin=%v: content ends at %d, footer %d, height %d", builtin, l.savesAs.bottom(), l.footerTop, l.height)
		}
		if l.keepSuffix.x <= l.retentionFrame.right() {
			t.Errorf("builtin=%v: retention row overlaps: %+v %+v", builtin, l.retentionFrame, l.keepSuffix)
		}
	}
}

func TestProfileSummaryDescribesEachProfile(t *testing.T) {
	for _, tc := range []struct {
		profile core.Profile
		want    string
	}{
		{core.Profile{}, "One row per printing, using MTG Arena's own card data."},
		{core.Profile{Rich: true, Backup: true}, "One row per printing, with mana cost, type and legality. Keeps 20 backups of earlier files."},
		{core.Profile{Rich: true, Aggregate: true, Legality: "standard", Backup: true}, "One row per card name, with mana cost, type and legality. Standard-legal cards only. Keeps 20 backups of earlier files."},
		{core.Profile{Rich: true, ChangesOnly: true, Timestamped: true}, "Cards that changed since the last export, with mana cost, type and legality. Each export is saved as a new dated file."},
	} {
		if got := profileSummary(tc.profile, 20); got != tc.want {
			t.Errorf("profileSummary(%+v) = %q, want %q", tc.profile, got, tc.want)
		}
	}
}

func TestLastExportTextIsRelativeToNow(t *testing.T) {
	now := time.Date(2026, 11, 30, 23, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		at   time.Time
		want string
	}{
		{time.Date(2026, 11, 30, 9, 5, 0, 0, time.UTC), "Last exported today at 09:05."},
		{time.Date(2026, 11, 29, 21, 14, 0, 0, time.UTC), "Last exported yesterday at 21:14."},
		{time.Date(2026, 11, 28, 21, 14, 0, 0, time.UTC), "Last exported 28 November at 21:14."},
		{time.Date(2025, 12, 31, 8, 0, 0, 0, time.UTC), "Last exported 31 December 2025 at 08:00."},
	} {
		if got := lastExportText(tc.at, now); got != tc.want {
			t.Errorf("lastExportText(%v) = %q, want %q", tc.at, got, tc.want)
		}
	}
}

func TestExportResultTextCountsWhatWasWritten(t *testing.T) {
	for _, tc := range []struct {
		res     core.ExportResult
		profile core.Profile
		want    string
	}{
		{core.ExportResult{Rows: 2877, RowCopies: 6565}, core.Profile{Aggregate: true}, "Exported 2,877 cards, 6,565 copies in total."},
		{core.ExportResult{Rows: 1, RowCopies: 1}, core.Profile{}, "Exported 1 printing, 1 copy in total."},
		{core.ExportResult{Rows: 12, Warnings: []string{"a", "b"}}, core.Profile{ChangesOnly: true}, "Exported 12 changed cards. 2 warnings in details."},
		{core.ExportResult{}, core.Profile{ChangesOnly: true}, "No cards changed since the last export."},
	} {
		if got := exportResultText(tc.res, tc.profile); got != tc.want {
			t.Errorf("exportResultText(%+v) = %q, want %q", tc.res, got, tc.want)
		}
	}
}

func TestFormatCount(t *testing.T) {
	for n, want := range map[int]string{0: "0", 999: "999", 1000: "1,000", 11322: "11,322", 1234567: "1,234,567", -4500: "-4,500"} {
		if got := formatCount(n); got != want {
			t.Errorf("formatCount(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestProgressTextUsesPlainWords(t *testing.T) {
	for _, tc := range []struct {
		progress     core.Progress
		line, detail string
	}{
		{core.Progress{Stage: "Updating Scryfall metadata", Detail: "Batch 12 of 39"}, "Updating card data from Scryfall", "Batch 12 of 39"},
		{core.Progress{Stage: "Updating Scryfall metadata", Detail: "Looking up card 3 of 12 by Arena ID"}, "Updating card data from Scryfall", "Card 3 of 12"},
		{core.Progress{Stage: "Reading MTGA collection", Detail: "Reading owned cards and Arena's card database..."}, "Reading your collection", ""},
		{core.Progress{Stage: "Complete", Detail: "Exported 12 rows."}, "Finishing", ""},
		{core.Progress{Stage: "Something new", Detail: "Step 1 of 2."}, "Something new", "Step 1 of 2"},
	} {
		line, detail := progressText(tc.progress)
		if line != tc.line || detail != tc.detail {
			t.Errorf("progressText(%+v) = %q, %q; want %q, %q", tc.progress, line, detail, tc.line, tc.detail)
		}
	}
}

func TestShortErrorTrimsLongMessages(t *testing.T) {
	if got := shortError("windows security may have\n blocked the tracker"); got != "Windows security may have blocked the tracker" {
		t.Errorf("shortError tidied to %q", got)
	}
	long := shortError(strings.Repeat("word ", 80))
	if r := []rune(long); len(r) > 160 || !strings.HasSuffix(long, "…") {
		t.Errorf("shortError kept %d runes: %q", len(r), long)
	}
	if got := shortError(errors.New("").Error()); got != "" {
		t.Errorf("shortError(\"\") = %q", got)
	}
}

func TestColourSharesAddUpToOneHundred(t *testing.T) {
	shares := colourShares(map[string]int{"W": 879, "U": 866, "B": 952, "R": 906, "G": 912, "Multicolor": 591, "Colorless": 1451})
	total := 0
	want := []int{13, 13, 15, 14, 14, 9, 22}
	for i, s := range shares {
		total += s.percent
		if s.index != i || s.percent != want[i] {
			t.Errorf("share %d = %+v, want index %d at %d%%", i, s, i, want[i])
		}
	}
	if total != 100 {
		t.Fatalf("shares add up to %d%%", total)
	}
	if got := colourShares(map[string]int{"Colorless": 3}); len(got) != 1 || got[0].percent != 100 || got[0].index != 6 {
		t.Fatalf("single colour shares = %+v", got)
	}
	if got := colourShares(nil); got != nil {
		t.Fatalf("empty shares = %+v", got)
	}
}

func TestPaletteKeepsTextReadable(t *testing.T) {
	for _, dark := range []bool{false, true} {
		for _, accent := range []color{defaultAccentLight, defaultAccentDark, 0xFFD700, 0x101010, 0xE81123} {
			p := newPalette(dark, accent, accent)
			for name, pair := range map[string][2]color{
				"text":           {p.text, p.window},
				"secondary":      {p.textSecondary, p.window},
				"footer text":    {p.text, p.footer},
				"accent button":  {p.accentText, p.accent},
				"link":           {p.link, p.window},
				"link on footer": {p.link, p.footer},
				"field text":     {p.text, p.field},
			} {
				if c := contrast(pair[0], pair[1]); c < 4.5 {
					t.Errorf("dark=%v accent=%06X: %s contrast %.2f, want at least 4.5", dark, uint32(accent), name, c)
				}
			}
		}
	}
}

func TestColorRefSwapsChannels(t *testing.T) {
	c := color(0x123456)
	if got := c.ref(); got != 0x563412 {
		t.Fatalf("ref() = %06X, want 563412", got)
	}
	if got := colorFromRef(c.ref()); got != c {
		t.Fatalf("colorFromRef round trip = %06X", uint32(got))
	}
	if got := mix(0x000000, 0xFFFFFF, 0.5); got != 0x808080 {
		t.Fatalf("mix = %06X, want 808080", uint32(got))
	}
}
