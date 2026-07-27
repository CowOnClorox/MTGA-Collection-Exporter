package core

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDiffSnapshotsIncludesRemovedAndNew(t *testing.T) {
	prev := Snapshot{Printings: map[string]SnapshotCard{"1": {ArenaID: 1, Name: "Old", Owned: 2}, "2": {ArenaID: 2, Name: "Same", Owned: 1}}}
	cur := Snapshot{Printings: map[string]SnapshotCard{"2": {ArenaID: 2, Name: "Same", Owned: 3}, "3": {ArenaID: 3, Name: "New", Owned: 1}}}
	ch := DiffSnapshots(prev, cur)
	seen := map[int]Change{}
	for _, c := range ch {
		seen[c.ArenaID] = c
	}
	if seen[1].Delta != -2 || seen[1].Kind != "removed" {
		t.Fatalf("removed change wrong: %+v", seen[1])
	}
	if seen[2].Delta != 2 || seen[2].Kind != "increased" {
		t.Fatalf("increase wrong: %+v", seen[2])
	}
	if seen[3].Delta != 1 || seen[3].Kind != "new" {
		t.Fatalf("new wrong: %+v", seen[3])
	}
}

func TestAggregateRows(t *testing.T) {
	rows := []enrichedRow{{ArenaID: 10, Quantity: 2, Name: "Card", Set: "a", CollectorNumber: "1", ScryfallID: "x"}, {ArenaID: 11, Quantity: 3, Name: "Card", Set: "b"}}
	out := aggregateRows(rows)
	if len(out) != 1 || out[0].Quantity != 5 || out[0].PrintingCount != 2 || out[0].Set != "a|b" {
		t.Fatalf("aggregate wrong: %+v", out)
	}
	if out[0].CollectorNumber != "" || out[0].ScryfallID != "" || out[0].MetadataMatch != "aggregate" {
		t.Fatalf("printing fields not cleared: %+v", out[0])
	}
}

func TestSuspiciousSnapshotDoesNotReplaceTrusted(t *testing.T) {
	d := t.TempDir()
	p := Paths{History: filepath.Join(d, "history"), Snapshot: filepath.Join(d, "history", "latest_snapshot.json")}
	_ = os.MkdirAll(p.History, 0755)
	trusted := Snapshot{CreatedAt: time.Now(), Printings: map[string]SnapshotCard{"1": {ArenaID: 1, Owned: 4}}, TotalCopies: 4}
	if _, err := SaveSnapshot(p, trusted, nil, Stats{}); err != nil {
		t.Fatal(err)
	}
	susp := Snapshot{CreatedAt: time.Now().Add(time.Second), Printings: map[string]SnapshotCard{}, TotalCopies: 0}
	if _, err := SaveSuspiciousSnapshot(p, susp, nil, Stats{}); err != nil {
		t.Fatal(err)
	}
	got, err := LoadLatestSnapshot(p)
	if err != nil {
		t.Fatal(err)
	}
	if got.TotalCopies != 4 {
		t.Fatalf("trusted snapshot was replaced: %+v", got)
	}
}

func TestRowIsLegalInSupportsEveryExportFormat(t *testing.T) {
	row := enrichedRow{
		Standard: "legal",
		Alchemy:  "not_legal",
		Explorer: "legal",
		Historic: "legal",
		Timeless: "not_legal",
		Brawl:    "legal",
	}
	for _, tc := range []struct {
		format string
		want   bool
	}{
		{format: "", want: true},
		{format: "standard", want: true},
		{format: "alchemy", want: false},
		{format: "explorer", want: true},
		{format: "historic", want: true},
		{format: "timeless", want: false},
		{format: "brawl", want: true},
		{format: "unknown", want: true},
	} {
		if got := rowIsLegalIn(row, tc.format); got != tc.want {
			t.Errorf("rowIsLegalIn(%q) = %v, want %v", tc.format, got, tc.want)
		}
	}
}

func TestExportRejectsLegalityFilterWithoutRichMetadata(t *testing.T) {
	_, err := Export(context.Background(), Paths{}, ExportOptions{
		Profile:   Profile{Legality: "standard"},
		OutputDir: t.TempDir(),
	}, nil, nil)
	if err == nil || !strings.Contains(err.Error(), "requires rich Scryfall metadata") {
		t.Fatalf("Export error = %v, want rich metadata validation error", err)
	}
}

func TestLoadSettingsMigratesStandardOnlyProfiles(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")
	legacy := Settings{
		Schema:            2,
		OutputDir:         dir,
		SelectedProfileID: "legacy-standard",
		BackupRetention:   20,
		Profiles: []Profile{
			{ID: "legacy-standard", Name: "Legacy Standard", StandardOnly: true},
		},
	}
	b, err := json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b, 0644); err != nil {
		t.Fatal(err)
	}
	settings, err := LoadSettings(Paths{Settings: path})
	if err != nil {
		t.Fatal(err)
	}
	if got := settings.Profiles[0].Legality; got != "standard" {
		t.Fatalf("migrated legality = %q, want standard", got)
	}
	if settings.Profiles[0].StandardOnly {
		t.Fatal("legacy StandardOnly flag was not cleared")
	}
}

func TestEmbeddedVersionIsSemantic(t *testing.T) {
	parts := strings.Split(AppVersion, ".")
	if len(parts) != 3 {
		t.Fatalf("AppVersion = %q, want major.minor.patch", AppVersion)
	}
}

func TestResolvePathsSupportsIsolatedTestData(t *testing.T) {
	root := filepath.Join(t.TempDir(), "isolated")
	t.Setenv("MTGA_EXPORTER_DATA_DIR", root)
	paths, err := ResolvePaths()
	if err != nil {
		t.Fatal(err)
	}
	if paths.Root != root {
		t.Fatalf("root = %q, want %q", paths.Root, root)
	}
	for _, path := range []string{paths.Runtime, paths.Logs, paths.History, paths.Backups, paths.Profiles} {
		if info, err := os.Stat(path); err != nil || !info.IsDir() {
			t.Errorf("isolated data directory %q was not created", path)
		}
	}
}
