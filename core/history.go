package core

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

func LoadLatestSnapshot(p Paths) (Snapshot, error) {
	var s Snapshot
	b, err := os.ReadFile(p.Snapshot)
	if err != nil {
		return s, err
	}
	err = json.Unmarshal(b, &s)
	if s.Printings == nil {
		s.Printings = map[string]SnapshotCard{}
	}
	return s, err
}

func DiffSnapshots(prev, current Snapshot) []Change {
	keys := map[string]bool{}
	for k := range prev.Printings {
		keys[k] = true
	}
	for k := range current.Printings {
		keys[k] = true
	}
	out := make([]Change, 0)
	for k := range keys {
		a := prev.Printings[k]
		b := current.Printings[k]
		if a.Owned == b.Owned {
			continue
		}
		c := Change{ArenaID: b.ArenaID, Name: b.Name, Set: b.Set, Previous: a.Owned, Current: b.Owned, Delta: b.Owned - a.Owned}
		if c.ArenaID == 0 {
			c.ArenaID = a.ArenaID
		}
		if c.Name == "" {
			c.Name = a.Name
		}
		if c.Set == "" {
			c.Set = a.Set
		}
		switch {
		case a.Owned == 0 && b.Owned > 0:
			c.Kind = "new"
		case b.Owned == 0:
			c.Kind = "removed"
		case c.Delta > 0:
			c.Kind = "increased"
		default:
			c.Kind = "decreased"
		}
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Delta == out[j].Delta {
			return out[i].Name < out[j].Name
		}
		return out[i].Delta > out[j].Delta
	})
	return out
}

func SaveSnapshot(p Paths, s Snapshot, changes []Change, stats Stats) (string, error) {
	stamp := s.CreatedAt.Format("2006-01-02_150405.000")
	path := filepath.Join(p.History, "collection_"+stamp+".json")
	bundle := struct {
		Snapshot Snapshot `json:"snapshot"`
		Changes  []Change `json:"changes"`
		Stats    Stats    `json:"stats"`
	}{s, changes, stats}
	if err := AtomicJSON(path, bundle); err != nil {
		return "", err
	}
	if err := AtomicJSON(p.Snapshot, s); err != nil {
		return "", err
	}
	if err := writeHistorySummary(p, changes, s); err != nil {
		return path, err
	}
	return path, nil
}

func writeHistorySummary(p Paths, changes []Change, s Snapshot) error {
	var b strings.Builder
	fmt.Fprintf(&b, "MTGA collection history\r\nLast export: %s\r\nOwned copies: %d\r\nUnique card names: %d\r\nChanges: %d\r\n\r\n", s.CreatedAt.Format(time.RFC1123), s.TotalCopies, s.UniqueNames, len(changes))
	limit := len(changes)
	if limit > 200 {
		limit = 200
	}
	for _, c := range changes[:limit] {
		fmt.Fprintf(&b, "%+d  %s [%s]  %d -> %d\r\n", c.Delta, c.Name, c.Set, c.Previous, c.Current)
	}
	return AtomicWrite(filepath.Join(p.History, "latest_changes.txt"), []byte(b.String()), 0644)
}

func SaveBackup(p Paths, source string, retention int) (string, error) {
	if retention < 1 {
		retention = 20
	}
	ext := filepath.Ext(source)
	base := strings.TrimSuffix(filepath.Base(source), ext)
	dst := filepath.Join(p.Backups, fmt.Sprintf("%s_%s%s", base, time.Now().Format("2006-01-02_150405.000000000"), ext))
	if err := copyFile(source, dst); err != nil {
		return "", err
	}
	entries, err := os.ReadDir(p.Backups)
	if err != nil {
		return dst, err
	}
	type item struct {
		path string
		t    time.Time
	}
	items := []item{}
	for _, e := range entries {
		if e.IsDir() || !isBackupFor(e.Name(), base, ext) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			return dst, err
		}
		items = append(items, item{filepath.Join(p.Backups, e.Name()), info.ModTime()})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].t.After(items[j].t) })
	if len(items) > retention {
		for _, it := range items[retention:] {
			if err := os.Remove(it.path); err != nil {
				return dst, err
			}
		}
	}
	return dst, nil
}

func isBackupFor(name, base, extension string) bool {
	if !strings.EqualFold(filepath.Ext(name), extension) {
		return false
	}
	stem := strings.TrimSuffix(name, filepath.Ext(name))
	stamp, ok := strings.CutPrefix(stem, base+"_")
	if !ok {
		return false
	}
	for _, layout := range []string{
		"2006-01-02_150405",
		"2006-01-02_150405.000",
		"2006-01-02_150405.000000000",
	} {
		if _, err := time.Parse(layout, stamp); err == nil {
			return true
		}
	}
	return false
}

func RecentHistory(p Paths, limit int) (string, error) {
	b, err := os.ReadFile(filepath.Join(p.History, "latest_changes.txt"))
	if os.IsNotExist(err) {
		return "No collection history has been recorded yet.", nil
	}
	if err != nil {
		return "", err
	}
	text := string(b)
	if limit > 0 {
		lines := strings.Split(text, "\n")
		if len(lines) > limit {
			lines = lines[:limit]
		}
		text = strings.Join(lines, "\n")
	}
	return text, nil
}

func SaveSuspiciousSnapshot(p Paths, s Snapshot, changes []Change, stats Stats) (string, error) {
	stamp := s.CreatedAt.Format("2006-01-02_150405.000")
	path := filepath.Join(p.History, "suspicious_collection_"+stamp+".json")
	bundle := struct {
		Snapshot Snapshot `json:"snapshot"`
		Changes  []Change `json:"changes"`
		Stats    Stats    `json:"stats"`
		Trusted  bool     `json:"trusted"`
	}{s, changes, stats, false}
	if err := AtomicJSON(path, bundle); err != nil {
		return "", err
	}
	return path, nil
}
