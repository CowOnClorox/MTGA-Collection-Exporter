package core

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAggregateRowsKeepsUnnamedPrintingsSeparate(t *testing.T) {
	rows := []enrichedRow{
		{ArenaID: 1, Quantity: 2, Set: "one"},
		{ArenaID: 2, Quantity: 3, Set: "two"},
	}
	got := aggregateRows(rows)
	if len(got) != 2 {
		t.Fatalf("aggregated rows = %d, want 2", len(got))
	}
}

func TestAggregateRowsCollectsSetNames(t *testing.T) {
	rows := []enrichedRow{
		{ArenaID: 1, Quantity: 2, Name: "Card", Set: "one", SetName: "Set One"},
		{ArenaID: 2, Quantity: 3, Name: "card", Set: "two", SetName: "Set Two"},
	}
	got := aggregateRows(rows)
	if len(got) != 1 || got[0].Set != "one|two" || got[0].SetName != "Set One|Set Two" {
		t.Fatalf("aggregate = %+v", got)
	}
}

func TestDeduplicateOwnedCardsUsesLatestValue(t *testing.T) {
	got, duplicates := deduplicateOwnedCards([]OwnedCard{
		{GrpID: 10, Owned: 1},
		{GrpID: 20, Owned: 2},
		{GrpID: 10, Owned: 4},
	})
	if duplicates != 1 || len(got) != 2 || got[0].Owned != 4 {
		t.Fatalf("cards = %+v, duplicates = %d", got, duplicates)
	}
}

func TestRowLegalityDistinguishesMissingMetadata(t *testing.T) {
	if legal, known := rowLegality(enrichedRow{}, "standard"); legal || known {
		t.Fatalf("empty legality = (%v, %v), want false, false", legal, known)
	}
	if legal, known := rowLegality(enrichedRow{Standard: "not_legal"}, "standard"); legal || !known {
		t.Fatalf("known illegal row = (%v, %v), want false, true", legal, known)
	}
}

func TestDashboardEscapesCardAndWarningText(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dashboard.html")
	unsafe := `<script>alert("x")</script>`
	if err := writeStatsHTML(path, Stats{}, []Change{{Name: unsafe}}, []string{unsafe}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	html := string(data)
	if strings.Contains(html, unsafe) {
		t.Fatal("dashboard contains unescaped script markup")
	}
	if !strings.Contains(html, "&lt;script&gt;") {
		t.Fatalf("escaped text not found in dashboard: %s", html)
	}
}

func TestClassifyCollectionErrorHidesTrackerStackTrace(t *testing.T) {
	raw := errors.New("System.NullReferenceException: Object reference not set\n   at GetInventoryServiceWrapper")
	got := classifyCollectionError(raw, "Unity version 2022.3.62 is not supported.")
	if strings.Contains(got.Error(), "NullReferenceException") || strings.Contains(got.Error(), "GetInventoryServiceWrapper") {
		t.Fatalf("raw tracker stack was exposed: %v", got)
	}
	for _, expected := range []string{"Open Decks or Collection", "compatibility warning"} {
		if !strings.Contains(strings.ToLower(got.Error()), strings.ToLower(expected)) {
			t.Fatalf("error %q does not contain %q", got, expected)
		}
	}
}

func TestOutputFilenameFollowsProfile(t *testing.T) {
	at := time.Date(2026, 11, 30, 21, 45, 12, 0, time.Local)
	for _, tc := range []struct {
		profile Profile
		want    string
	}{
		{Profile{}, "mtga_collection.csv"},
		{Profile{Rich: true, Legality: "brawl"}, "mtga_brawl_collection.csv"},
		{Profile{Rich: true, Aggregate: true}, "mtga_deckbuilding_collection.csv"},
		{Profile{Rich: true, Aggregate: true, Legality: "standard"}, "mtga_standard_deckbuilding.csv"},
		{Profile{Rich: true, ChangesOnly: true, Timestamped: true}, "mtga_collection_changes_2026-11-30_214512.csv"},
	} {
		if got := OutputFilename(tc.profile, at); got != tc.want {
			t.Errorf("OutputFilename(%+v) = %q, want %q", tc.profile, got, tc.want)
		}
	}
}
