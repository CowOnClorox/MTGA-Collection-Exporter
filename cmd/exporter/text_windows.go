//go:build windows

package main

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/CowOnClorox/MTGA-Collection-Exporter/core"
)

// profileSummary describes in plain sentences what an export with p writes.
func profileSummary(p core.Profile, retention int) string {
	var rows string
	switch {
	case p.ChangesOnly:
		rows = "Cards that changed since the last export"
	case p.Aggregate:
		rows = "One row per card name"
	default:
		rows = "One row per printing"
	}
	if p.Rich {
		rows += ", with mana cost, type and legality."
	} else {
		rows += ", using MTG Arena's own card data."
	}
	parts := []string{rows}
	if legality := core.NormalizeLegality(p.Legality); legality != "" && p.Rich {
		parts = append(parts, core.LegalityLabel(legality)+"-legal cards only.")
	}
	if p.Timestamped {
		parts = append(parts, "Each export is saved as a new dated file.")
	}
	if p.Backup {
		parts = append(parts, fmt.Sprintf("Keeps %d backups of earlier files.", retention))
	}
	return strings.Join(parts, " ")
}

// lastExportText says when the last export ran, relative to now.
func lastExportText(at, now time.Time) string {
	at = at.In(now.Location())
	clock := at.Format("15:04")
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	switch {
	case !at.Before(today):
		return "Last exported today at " + clock + "."
	case !at.Before(today.AddDate(0, 0, -1)):
		return "Last exported yesterday at " + clock + "."
	case at.Year() == now.Year():
		return "Last exported " + at.Format("2 January") + " at " + clock + "."
	default:
		return "Last exported " + at.Format("2 January 2006") + " at " + clock + "."
	}
}

// exportResultText is the first line shown after a successful export.
func exportResultText(res core.ExportResult, p core.Profile) string {
	var text string
	switch {
	case p.ChangesOnly && res.Rows == 0:
		text = "No cards changed since the last export."
	case p.ChangesOnly:
		text = "Exported " + countOf(res.Rows, "changed card", "changed cards") + "."
	case p.Aggregate:
		text = "Exported " + countOf(res.Rows, "card", "cards") + ", " + countOf(res.RowCopies, "copy", "copies") + " in total."
	default:
		text = "Exported " + countOf(res.Rows, "printing", "printings") + ", " + countOf(res.RowCopies, "copy", "copies") + " in total."
	}
	if n := len(res.Warnings); n > 0 {
		text += " " + countOf(n, "warning", "warnings") + " in details."
	}
	return text
}

func countOf(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return formatCount(n) + " " + many
}

// formatCount writes n with thousands separators.
func formatCount(n int) string {
	s := strconv.Itoa(n)
	sign := ""
	if strings.HasPrefix(s, "-") {
		sign, s = "-", s[1:]
	}
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return sign + s
}

// progressText turns an export progress report into a short line and, when
// there is a count to show, a detail such as "Batch 12 of 39".
func progressText(p core.Progress) (line, detail string) {
	switch p.Stage {
	case "Starting":
		line = "Connecting to MTG Arena"
	case "Reading MTGA collection":
		line = "Reading your collection"
	case "Checking metadata cache":
		line = "Checking saved card data"
	case "Updating Scryfall metadata":
		line = "Updating card data from Scryfall"
	case "Building export":
		line = "Building the export"
	case "Writing CSV":
		line = "Writing the CSV file"
	case "Saving history":
		line = "Saving collection history"
	case "Complete":
		return "Finishing", ""
	default:
		line = p.Stage
	}
	if strings.IndexFunc(p.Detail, unicode.IsDigit) >= 0 {
		detail = strings.TrimSuffix(p.Detail, ".")
		if rest, ok := strings.CutPrefix(detail, "Looking up card "); ok {
			detail = "Card " + strings.TrimSuffix(rest, " by Arena ID")
		}
	}
	return line, detail
}

// shortError keeps an error message to a length that fits the status area.
// The full message goes to the details log.
func shortError(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if s != "" {
		s = strings.ToUpper(s[:1]) + s[1:]
	}
	const limit = 160
	if r := []rune(s); len(r) > limit {
		return strings.TrimSpace(string(r[:limit-1])) + "…"
	}
	return s
}

// colourShare is one colour's part of the exported copies.
type colourShare struct {
	index   int // into colourNames and palette.colours
	count   int
	percent int
}

// colourShares splits copies by colour, in WUBRG order then multicolour and
// colourless, with percentages that add up to 100.
func colourShares(byColor map[string]int) []colourShare {
	keys := [7]string{"W", "U", "B", "R", "G", "Multicolor", "Colorless"}
	var shares []colourShare
	total := 0
	for i, k := range keys {
		if n := byColor[k]; n > 0 {
			shares = append(shares, colourShare{index: i, count: n})
			total += n
		}
	}
	if total == 0 {
		return nil
	}
	// Largest remainder rounding.
	remainders := make([]int, len(shares))
	assigned := 0
	for i := range shares {
		exact := shares[i].count * 100
		shares[i].percent = exact / total
		remainders[i] = exact % total
		assigned += shares[i].percent
	}
	order := make([]int, len(shares))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool { return remainders[order[a]] > remainders[order[b]] })
	for i := 0; assigned < 100; i++ {
		shares[order[i%len(order)]].percent++
		assigned++
	}
	return shares
}
