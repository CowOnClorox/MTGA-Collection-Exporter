package core

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"html/template"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

type ExportOptions struct {
	Profile         Profile
	OutputDir       string
	RefreshAll      bool
	ForceSuspicious bool
	BackupRetention int
}

type enrichedRow struct {
	ArenaID         int
	Quantity        int
	PrintingCount   int
	Name            string
	Set             string
	SetName         string
	CollectorNumber string
	Rarity          string
	ManaCost        string
	Colors          string
	ColorIdentity   string
	TypeLine        string
	OracleText      string
	CMC             float64
	Standard        string
	Alchemy         string
	Explorer        string
	Historic        string
	Timeless        string
	Brawl           string
	ScryfallID      string
	MetadataMatch   string
}

func Export(ctx context.Context, p Paths, opt ExportOptions, log *Logger, progress func(Progress)) (ExportResult, error) {
	started := time.Now()
	res := ExportResult{}
	if opt.Profile.Legality == "" && opt.Profile.StandardOnly {
		opt.Profile.Legality = "standard"
	}
	legality := NormalizeLegality(opt.Profile.Legality)
	if strings.TrimSpace(opt.Profile.Legality) != "" && legality == "" {
		return res, fmt.Errorf("unsupported format legality %q", opt.Profile.Legality)
	}
	opt.Profile.Legality = legality
	if legality != "" && !opt.Profile.Rich {
		return res, errors.New("format legality filtering requires rich Scryfall metadata")
	}
	if strings.TrimSpace(opt.OutputDir) == "" {
		return res, errors.New("select an output folder")
	}
	if err := os.MkdirAll(opt.OutputDir, 0755); err != nil {
		return res, fmt.Errorf("output folder is not writable: %w", err)
	}
	reportProgress(progress, Progress{Percent: 2, Stage: "Starting", Detail: "Checking MTGA and the local tracker..."})
	sess, err := StartDaemon(ctx, p, log, progress)
	if err != nil {
		return res, classifyDaemonError(err)
	}
	defer sess.Shutdown(context.Background())
	res.DaemonVersion = sess.Version
	reportProgress(progress, Progress{Percent: 10, Stage: "Reading MTGA collection", Detail: "Reading owned cards and Arena's card database..."})
	owned, local, err := sess.ReadCollection(ctx)
	if err != nil {
		return res, classifyCollectionError(err, sess.Warning)
	}
	owned, duplicates := deduplicateOwnedCards(owned)
	localMap := map[int]LocalCard{}
	for _, c := range local {
		localMap[c.GrpID] = c
	}
	warnings := []string{}
	if sess.Warning != "" {
		warnings = append(warnings, "Tracker compatibility warning: "+sess.Warning)
	}
	if len(owned) == 0 {
		return res, errors.New("MTGA returned an empty collection. Open Arena, log in, and open Decks or Collection before retrying")
	}
	missingNames := 0
	names := make([]string, 0, len(owned))
	totalCopies := 0
	for _, o := range owned {
		lc := localMap[o.GrpID]
		if strings.TrimSpace(lc.Title) == "" {
			missingNames++
		} else {
			names = append(names, lc.Title)
		}
		totalCopies += o.Owned
	}
	if duplicates > 0 {
		warnings = append(warnings, fmt.Sprintf("Arena returned %d duplicate printing IDs.", duplicates))
	}
	if float64(missingNames)/float64(len(owned)) > .05 {
		warnings = append(warnings, fmt.Sprintf("%d of %d owned printings have no local card name.", missingNames, len(owned)))
	}
	prev, snapshotErr := LoadLatestSnapshot(p)
	if snapshotErr != nil && !os.IsNotExist(snapshotErr) {
		backup, backupErr := PreserveInvalidFile(p.Snapshot)
		if backupErr != nil {
			return res, fmt.Errorf("collection history is unreadable and could not be preserved: %w", snapshotErr)
		}
		warnings = append(warnings, "The unreadable collection snapshot was preserved at "+backup+".")
		prev = Snapshot{Printings: map[string]SnapshotCard{}}
	}
	suspicious := prev.TotalCopies > 0 && totalCopies < prev.TotalCopies*7/10 && !opt.ForceSuspicious
	if suspicious {
		warnings = append(warnings, fmt.Sprintf("Collection total dropped from %d to %d copies; the export was marked suspicious and did not replace the last trusted snapshot.", prev.TotalCopies, totalCopies))
	}
	cache, cacheErr := LoadCache(p)
	if cacheErr != nil {
		warnings = append(warnings, "The Scryfall cache was unreadable: "+cacheErr.Error())
		if backup, backupErr := PreserveInvalidFile(p.Cache); backupErr == nil {
			warnings = append(warnings, "The unreadable Scryfall cache was preserved at "+backup+".")
		} else {
			warnings = append(warnings, "The unreadable Scryfall cache could not be moved: "+backupErr.Error())
		}
		cache = CacheFile{Schema: CacheSchema, ByName: map[string]CardMeta{}, ByArenaID: map[string]CardMeta{}, SetNames: map[string]string{}, MissingNames: map[string]time.Time{}}
	}
	if opt.Profile.Rich {
		reportProgress(progress, Progress{Percent: 17, Stage: "Checking metadata cache", Detail: "Finding newly encountered card names..."})
		var newMeta int
		cache, newMeta, err = UpdateScryfallCache(ctx, p, cache, names, opt.RefreshAll, log, progress)
		if err != nil {
			warnings = append(warnings, "Scryfall enrichment failed; continuing with available cached and Arena-local data: "+err.Error())
		} else {
			res.NewMetadata = newMeta
			var newByID int
			cache, newByID, err = UpdateArenaIDMetadata(ctx, p, cache, cardsNeedingArenaLookup(cache, owned, localMap), log, progress)
			if err != nil {
				warnings = append(warnings, "Some cards could not be looked up by Arena ID; continuing with available data: "+err.Error())
			}
			res.NewMetadata += newByID
		}
	}
	reportProgress(progress, Progress{Percent: 58, Stage: "Building export", Detail: "Preparing collection rows..."})
	allRows := make([]enrichedRow, 0, len(owned))
	stats := Stats{ByRarity: map[string]int{}, ByColor: map[string]int{}, BySet: map[string]int{}}
	current := Snapshot{Schema: 2, CreatedAt: time.Now(), Printings: map[string]SnapshotCard{}, ProfileID: opt.Profile.ID, TotalCopies: totalCopies}
	allNameSet := map[string]bool{}
	playsets := map[string]int{}
	for i, o := range owned {
		if i%500 == 0 {
			reportProgress(progress, Progress{Percent: 58 + int(float64(i)/float64(len(owned))*18), Stage: "Building export", Detail: fmt.Sprintf("%d of %d printings", i, len(owned))})
		}
		lc := localMap[o.GrpID]
		current.Printings[fmt.Sprint(o.GrpID)] = SnapshotCard{ArenaID: o.GrpID, Name: lc.Title, Set: lc.ExpansionCode, Owned: o.Owned}
		if name := normName(lc.Title); name != "" {
			allNameSet[name] = true
			playsets[name] += o.Owned
		}
		r := enrichedRow{ArenaID: o.GrpID, Quantity: o.Owned, Name: lc.Title, Set: strings.ToLower(lc.ExpansionCode), MetadataMatch: "none"}
		if opt.Profile.Rich {
			if enrichRow(&r, cache) {
				match := r.MetadataMatch
				if match == "arena_id" {
					stats.MetadataExact++
				} else {
					stats.MetadataName++
				}
			} else {
				stats.MetadataMissing++
			}
		}
		allRows = append(allRows, r)
		stats.ByRarity[valueOr(r.Rarity, "unknown")] += o.Owned
		stats.ByColor[colorBucket(r.Colors)] += o.Owned
		stats.BySet[valueOr(r.Set, "unknown")] += o.Owned
		if r.Standard == "legal" {
			stats.StandardLegal++
		}
	}
	current.UniqueNames = len(allNameSet)
	changes := DiffSnapshots(prev, current)
	res.Changes = changes
	res.NewPrintings = countNewPrintings(changes)
	stats.UniquePrintings = len(owned)
	stats.UniqueNames = len(allNameSet)
	stats.TotalCopies = totalCopies
	for _, q := range playsets {
		if q >= 4 {
			stats.CompletePlaysets++
		}
	}

	rows := allRows
	if opt.Profile.ChangesOnly {
		rows = rowsForChanges(allRows, changes, cache, opt.Profile.Rich)
	}
	if legality != "" {
		filtered := make([]enrichedRow, 0, len(rows))
		unknown := 0
		for _, row := range rows {
			legal, known := rowLegality(row, legality)
			if !known {
				unknown++
				continue
			}
			if legal {
				filtered = append(filtered, row)
			}
		}
		if unknown > 0 {
			return res, fmt.Errorf("%s legality is unavailable for %d cards; refresh Scryfall metadata and retry", LegalityLabel(legality), unknown)
		}
		rows = filtered
	}
	if opt.Profile.Aggregate {
		rows = aggregateRows(rows)
	}
	res.Stats = stats
	res.Rows = len(rows)
	res.RowColors = map[string]int{}
	for _, row := range rows {
		res.RowCopies += row.Quantity
		res.RowColors[colorBucket(row.Colors)] += row.Quantity
	}
	res.CacheNames = len(cache.ByName)
	res.Warnings = warnings
	reportProgress(progress, Progress{Percent: 80, Stage: "Writing CSV", Detail: "Sorting and writing atomically..."})
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Name == rows[j].Name {
			return rows[i].Set < rows[j].Set
		}
		return rows[i].Name < rows[j].Name
	})
	outPath := filepath.Join(opt.OutputDir, OutputFilename(opt.Profile, time.Now()))
	csvBytes, err := encodeCSV(rows, opt.Profile.Rich, opt.Profile.Aggregate)
	if err != nil {
		return res, err
	}
	if suspicious {
		outPath = strings.TrimSuffix(outPath, ".csv") + "_SUSPICIOUS.csv"
	}
	if err := AtomicWrite(outPath, csvBytes, 0644); err != nil {
		return res, fmt.Errorf("could not write CSV (is it open in Excel?): %w", err)
	}
	res.OutputPath = outPath
	current.OutputFile = outPath
	reportProgress(progress, Progress{Percent: 90, Stage: "Saving history", Detail: "Recording snapshot, differences, and statistics..."})
	var snapPath string
	if suspicious {
		snapPath, err = SaveSuspiciousSnapshot(p, current, changes, stats)
	} else {
		snapPath, err = SaveSnapshot(p, current, changes, stats)
	}
	if err != nil {
		warnings = append(warnings, "Could not save collection history: "+err.Error())
	} else {
		res.SnapshotPath = snapPath
	}
	if opt.Profile.Backup {
		bp, err := SaveBackup(p, outPath, opt.BackupRetention)
		if err != nil {
			warnings = append(warnings, "Could not save backup: "+err.Error())
		} else {
			res.BackupPath = bp
		}
	}
	if err := AtomicJSON(filepath.Join(p.Root, "last_stats.json"), stats); err != nil {
		warnings = append(warnings, "Could not save export statistics: "+err.Error())
	}
	if err := writeStatsHTML(filepath.Join(p.Root, "last_dashboard.html"), stats, changes, warnings); err != nil {
		warnings = append(warnings, "Could not save collection dashboard: "+err.Error())
	}
	res.Warnings = warnings
	res.Duration = time.Since(started)
	reportProgress(progress, Progress{Percent: 100, Stage: "Complete", Detail: fmt.Sprintf("Exported %d rows.", len(rows))})
	log.Logf("Exported %d rows and %d copies to %s in %s.", len(rows), stats.TotalCopies, outPath, res.Duration.Round(time.Millisecond))
	return res, nil
}

func classifyDaemonError(err error) error {
	s := strings.ToLower(err.Error())
	switch {
	case strings.Contains(s, "security"):
		return fmt.Errorf("windows security may have blocked the tracker daemon: %w", err)
	case strings.Contains(s, "internet"):
		return fmt.Errorf("the tracker daemon is not installed and could not be downloaded: %w", err)
	default:
		return err
	}
}
func classifyCollectionError(err error, trackerWarning string) error {
	s := strings.ToLower(err.Error())
	if errors.Is(err, errArenaInventoryUnavailable) || isInventoryReadinessError(err) {
		message := "MTG Arena's collection is not ready. Open Decks or Collection, wait for it to finish loading, and retry the export."
		if trackerWarning != "" {
			message += "\r\n\r\nTracker compatibility warning: " + trackerWarning
		}
		return errors.New(message)
	}
	if strings.Contains(s, "process") || strings.Contains(s, "running") {
		return errors.New("MTG Arena is not ready. Open Arena, log in, and open Decks or Collection before exporting")
	}
	if strings.Contains(s, "system.") || strings.Contains(s, "\n   at ") {
		return errors.New("MTG Arena could not be read by the local tracker. Open Decks or Collection, wait for it to finish loading, and retry the export")
	}
	return err
}
func valueOr(s, d string) string {
	if strings.TrimSpace(s) == "" {
		return d
	}
	return s
}
func colorBucket(s string) string {
	if s == "" {
		return "Colorless"
	}
	if len(s) > 1 {
		return "Multicolor"
	}
	return s
}

// OutputFilename is the name of the CSV file an export with profile p writes
// at time at.
func OutputFilename(p Profile, at time.Time) string {
	name := profileFilename(p)
	if p.Timestamped {
		name = strings.TrimSuffix(name, ".csv") + "_" + at.Format("2006-01-02_150405") + ".csv"
	}
	return name
}

func profileFilename(p Profile) string {
	switch {
	case p.ChangesOnly:
		return "mtga_collection_changes.csv"
	case p.Aggregate && NormalizeLegality(p.Legality) != "":
		return "mtga_" + NormalizeLegality(p.Legality) + "_deckbuilding.csv"
	case p.Aggregate:
		return "mtga_deckbuilding_collection.csv"
	case NormalizeLegality(p.Legality) != "":
		return "mtga_" + NormalizeLegality(p.Legality) + "_collection.csv"
	default:
		return "mtga_collection.csv"
	}
}

func rowIsLegalIn(r enrichedRow, format string) bool {
	legal, _ := rowLegality(r, format)
	return legal
}

func rowLegality(r enrichedRow, format string) (legal, known bool) {
	status := ""
	switch NormalizeLegality(format) {
	case "standard":
		status = r.Standard
	case "alchemy":
		status = r.Alchemy
	case "explorer":
		status = r.Explorer
	case "historic":
		status = r.Historic
	case "timeless":
		status = r.Timeless
	case "brawl":
		status = r.Brawl
	default:
		return true, true
	}
	return status == "legal", status != ""
}

func encodeCSV(rows []enrichedRow, rich, aggregate bool) ([]byte, error) {
	var b bytes.Buffer
	w := csv.NewWriter(&b)
	header := []string{"arena_id", "quantity", "name", "set"}
	if aggregate {
		header = []string{"quantity", "name", "printings", "sets"}
	}
	if rich {
		header = append(header, "set_name", "collector_number", "rarity", "mana_cost", "cmc", "colors", "color_identity", "type_line", "oracle_text", "standard", "alchemy", "explorer", "historic", "timeless", "brawl", "scryfall_id", "metadata_match")
	}
	if err := w.Write(header); err != nil {
		return nil, err
	}
	for _, r := range rows {
		var rec []string
		if aggregate {
			rec = []string{strconv.Itoa(r.Quantity), r.Name, strconv.Itoa(r.PrintingCount), r.Set}
		} else {
			rec = []string{strconv.Itoa(r.ArenaID), strconv.Itoa(r.Quantity), r.Name, r.Set}
		}
		if rich {
			rec = append(rec, r.SetName, r.CollectorNumber, r.Rarity, r.ManaCost, formatFloat(r.CMC), r.Colors, r.ColorIdentity, r.TypeLine, r.OracleText, r.Standard, r.Alchemy, r.Explorer, r.Historic, r.Timeless, r.Brawl, r.ScryfallID, r.MetadataMatch)
		}
		if err := w.Write(rec); err != nil {
			return nil, err
		}
	}
	w.Flush()
	return b.Bytes(), w.Error()
}
func formatFloat(f float64) string {
	if f == 0 {
		return "0"
	}
	return strconv.FormatFloat(f, 'f', -1, 64)
}

func aggregateRows(rows []enrichedRow) []enrichedRow {
	type agg struct {
		row           enrichedRow
		printingCount int
		sets          map[string]bool
		setNames      map[string]bool
	}
	m := map[string]*agg{}
	for _, r := range rows {
		k := normName(r.Name)
		if k == "" {
			k = fmt.Sprintf("#%d", r.ArenaID)
		}
		a := m[k]
		if a == nil {
			copy := r
			copy.ArenaID = 0
			copy.Quantity = 0
			a = &agg{row: copy, sets: map[string]bool{}, setNames: map[string]bool{}}
			m[k] = a
		}
		a.row.Quantity += r.Quantity
		a.printingCount++
		if r.Set != "" {
			a.sets[r.Set] = true
		}
		if r.SetName != "" {
			a.setNames[r.SetName] = true
		}
	}
	out := make([]enrichedRow, 0, len(m))
	for _, a := range m {
		a.row.PrintingCount = a.printingCount
		a.row.CollectorNumber = ""
		a.row.ScryfallID = ""
		a.row.MetadataMatch = "aggregate"
		ss := make([]string, 0, len(a.sets))
		for s := range a.sets {
			ss = append(ss, s)
		}
		sort.Strings(ss)
		a.row.Set = strings.Join(ss, "|")
		setNames := make([]string, 0, len(a.setNames))
		for name := range a.setNames {
			setNames = append(setNames, name)
		}
		sort.Strings(setNames)
		a.row.SetName = strings.Join(setNames, "|")
		out = append(out, a.row)
	}
	return out
}
func rowsForChanges(rows []enrichedRow, changes []Change, cache CacheFile, rich bool) []enrichedRow {
	byID := map[int]enrichedRow{}
	for _, r := range rows {
		byID[r.ArenaID] = r
	}
	out := make([]enrichedRow, 0, len(changes))
	for _, c := range changes {
		if r, ok := byID[c.ArenaID]; ok {
			out = append(out, r)
			continue
		}
		r := enrichedRow{ArenaID: c.ArenaID, Quantity: 0, Name: c.Name, Set: strings.ToLower(c.Set), MetadataMatch: "none"}
		if rich {
			enrichRow(&r, cache)
		}
		out = append(out, r)
	}
	return out
}

func enrichRow(row *enrichedRow, cache CacheFile) bool {
	meta, match, ok := CardMetadata(cache, row.ArenaID, row.Name)
	if !ok {
		return false
	}
	row.MetadataMatch = match
	row.SetName = meta.SetName
	row.CollectorNumber = meta.CollectorNumber
	row.Rarity = meta.Rarity
	row.ManaCost = meta.ManaCost
	row.CMC = meta.CMC
	row.Colors = strings.Join(meta.Colors, "")
	row.ColorIdentity = strings.Join(meta.ColorIdentity, "")
	row.TypeLine = meta.TypeLine
	row.OracleText = meta.OracleText
	row.Standard = meta.Legalities.Standard
	row.Alchemy = meta.Legalities.Alchemy
	row.Explorer = meta.Legalities.Explorer
	row.Historic = meta.Legalities.Historic
	row.Timeless = meta.Legalities.Timeless
	row.Brawl = meta.Legalities.Brawl
	row.ScryfallID = meta.ID
	if row.SetName == "" {
		row.SetName = cache.SetNames[row.Set]
	}
	return true
}
func countNewPrintings(c []Change) int {
	n := 0
	for _, x := range c {
		if x.Previous == 0 && x.Current > 0 {
			n++
		}
	}
	return n
}

func deduplicateOwnedCards(cards []OwnedCard) ([]OwnedCard, int) {
	indexes := make(map[int]int, len(cards))
	unique := make([]OwnedCard, 0, len(cards))
	duplicates := 0
	for _, card := range cards {
		if index, ok := indexes[card.GrpID]; ok {
			unique[index] = card
			duplicates++
			continue
		}
		indexes[card.GrpID] = len(unique)
		unique = append(unique, card)
	}
	return unique, duplicates
}

func writeStatsHTML(path string, s Stats, changes []Change, warnings []string) error {
	if len(changes) > 100 {
		changes = changes[:100]
	}
	data := struct {
		Stats     Stats
		Changes   []Change
		Warnings  []string
		Generated string
	}{
		Stats:     s,
		Changes:   changes,
		Warnings:  warnings,
		Generated: time.Now().Format(time.RFC1123),
	}
	tmpl, err := template.New("dashboard").Parse(dashboardHTML)
	if err != nil {
		return err
	}
	var output bytes.Buffer
	if err := tmpl.Execute(&output, data); err != nil {
		return err
	}
	return AtomicWrite(path, output.Bytes(), 0644)
}

const dashboardHTML = `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>MTGA Collection Dashboard</title>
<style>
body { font-family: "Segoe UI", Arial, sans-serif; margin: 32px; max-width: 1100px; }
h1 { margin-bottom: 4px; }
.grid { display: grid; grid-template-columns: repeat(4, 1fr); gap: 12px; }
.card { border: 1px solid #ddd; border-radius: 10px; padding: 16px; }
.number { font-size: 28px; font-weight: 700; }
table { border-collapse: collapse; width: 100%; margin-top: 16px; }
td, th { padding: 7px; border-bottom: 1px solid #ddd; text-align: left; }
.warning { background: #fff3cd; padding: 10px; border-radius: 6px; margin-bottom: 8px; }
</style>
</head>
<body>
<h1>MTGA Collection Dashboard</h1>
<p>Generated {{.Generated}}</p>
<div class="grid">
  <div class="card"><div class="number">{{.Stats.UniquePrintings}}</div>Unique printings</div>
  <div class="card"><div class="number">{{.Stats.UniqueNames}}</div>Unique names</div>
  <div class="card"><div class="number">{{.Stats.TotalCopies}}</div>Owned copies</div>
  <div class="card"><div class="number">{{.Stats.CompletePlaysets}}</div>Complete playsets</div>
  <div class="card"><div class="number">{{.Stats.StandardLegal}}</div>Standard legal</div>
  <div class="card"><div class="number">{{.Stats.MetadataExact}}</div>Exact metadata</div>
  <div class="card"><div class="number">{{.Stats.MetadataName}}</div>Name metadata</div>
  <div class="card"><div class="number">{{.Stats.MetadataMissing}}</div>Missing metadata</div>
</div>
<h2>Recent changes</h2>
<table>
  <thead><tr><th>Card</th><th>Set</th><th>Previous</th><th>Current</th><th>Delta</th></tr></thead>
  <tbody>
  {{range .Changes}}<tr><td>{{.Name}}</td><td>{{.Set}}</td><td>{{.Previous}}</td><td>{{.Current}}</td><td>{{.Delta}}</td></tr>{{end}}
  </tbody>
</table>
<h2>Warnings</h2>
{{if .Warnings}}
  {{range .Warnings}}<div class="warning">{{.}}</div>{{end}}
{{else}}
  <p>None</p>
{{end}}
</body>
</html>
`
