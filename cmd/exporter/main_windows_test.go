//go:build windows

package main

import (
	"runtime"
	"strings"
	"testing"
	"unsafe"

	"github.com/CowOnClorox/MTGA-Collection-Exporter/core"
)

func TestCalculateControlLayoutAnchorsResizableControls(t *testing.T) {
	for _, size := range []struct {
		width, height int
	}{
		{width: 760, height: 420},
		{width: 1280, height: 900},
	} {
		layout := calculateControlLayout(size.width, size.height, true)
		right := size.width - 20
		for _, id := range []int{idProfileOptions, idBrowse, idProfileSummary, idDetails, idProgress, idStatus, idLog} {
			rect := layout[id]
			if got := rect.x + rect.width; got != right {
				t.Errorf("size %dx%d: control %d right edge = %d, want %d", size.width, size.height, id, got, right)
			}
		}
		if got, want := layout[idLog].height, maxInt(120, size.height-248); got != want {
			t.Errorf("size %dx%d: log height = %d, want %d", size.width, size.height, got, want)
		}
		if got := layout[idProfile].x + layout[idProfile].width; got > layout[idProfileOptions].x {
			t.Errorf("size %dx%d: profile selector overlaps Profile options", size.width, size.height)
		}
	}
}

func TestCalculateControlLayoutClampsToUsableMinimum(t *testing.T) {
	minimum := calculateControlLayout(760, 300, false)
	undersized := calculateControlLayout(640, 200, false)
	for _, id := range []int{idProfile, idProfileOptions, idOutput, idBrowse, idExport, idOpenLast, idDetails, idProgress, idStatus, idLog} {
		if got, want := undersized[id], minimum[id]; got != want {
			t.Errorf("control %d at undersized client = %+v, want %+v", id, got, want)
		}
	}
}

func TestCompactActionsDoNotOverlap(t *testing.T) {
	layout := calculateControlLayout(760, 300, false)
	row := []int{idExport, idCancel, idOpenLast, idDetails}
	for i := 1; i < len(row); i++ {
		previous := layout[row[i-1]]
		current := layout[row[i]]
		if previous.x+previous.width > current.x {
			t.Fatalf("controls %d and %d overlap: %+v and %+v", row[i-1], row[i], previous, current)
		}
	}
}

func TestDetailsLayoutExpandsLog(t *testing.T) {
	compact := calculateControlLayout(900, 700, false)
	expanded := calculateControlLayout(900, 700, true)
	if compact[idLog].height != 120 {
		t.Fatalf("compact log height = %d, want 120", compact[idLog].height)
	}
	if expanded[idLog].height <= compact[idLog].height {
		t.Fatalf("expanded log height = %d, want greater than compact height %d", expanded[idLog].height, compact[idLog].height)
	}
}

func TestProfileSummaryDescribesActiveOptions(t *testing.T) {
	p := core.Profile{Rich: true, Aggregate: true, Legality: "historic", Timestamped: true, Backup: true}
	summary := profileSummary(p, 12)
	for _, want := range []string{"Rich metadata", "Aggregated by card name", "Historic", "Timestamped filename", "Keep 12 backups"} {
		if !strings.Contains(summary, want) {
			t.Errorf("summary %q does not contain %q", summary, want)
		}
	}
}

func TestSetMinimumWindowSizeUpdatesMessageData(t *testing.T) {
	for _, tc := range []struct {
		details bool
		want    POINT
	}{
		{details: false, want: POINT{X: 780, Y: 300}},
		{details: true, want: POINT{X: 780, Y: 430}},
	} {
		var info MINMAXINFO
		setMinimumWindowSize(uintptr(unsafe.Pointer(&info)), tc.details)
		runtime.KeepAlive(&info)
		if info.PtMinTrackSize != tc.want {
			t.Fatalf("details=%v: minimum tracking size = %+v, want %+v", tc.details, info.PtMinTrackSize, tc.want)
		}
	}
}
