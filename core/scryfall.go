package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type scryCollectionResponse struct {
	Data     []CardMeta `json:"data"`
	NotFound []struct {
		Name string `json:"name"`
	} `json:"not_found"`
}
type scrySet struct {
	Code string `json:"code"`
	Name string `json:"name"`
}
type scrySetResponse struct {
	Data     []scrySet `json:"data"`
	HasMore  bool      `json:"has_more"`
	NextPage string    `json:"next_page"`
}

// MetadataMaxAge is how long cached Scryfall data for a card is trusted.
// Legalities change with bans, unbans, reprints and rotation, so a cached
// card is fetched again once its data is older than this.
const MetadataMaxAge = 7 * 24 * time.Hour

func normName(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

func metadataStale(m CardMeta, now time.Time) bool {
	return m.CachedAt.IsZero() || now.Sub(m.CachedAt) >= MetadataMaxAge
}

// withCardFields copies card-level (oracle) data from fresh onto a cached
// printing, keeping the printing's own set, number and rarity.
func withCardFields(printing, fresh CardMeta) CardMeta {
	printing.ManaCost = fresh.ManaCost
	printing.CMC = fresh.CMC
	printing.Colors = fresh.Colors
	printing.ColorIdentity = fresh.ColorIdentity
	printing.TypeLine = fresh.TypeLine
	printing.OracleText = fresh.OracleText
	printing.Legalities = fresh.Legalities
	printing.CachedAt = fresh.CachedAt
	return printing
}

func LoadCache(p Paths) (CacheFile, error) {
	c := CacheFile{Schema: CacheSchema, ByName: map[string]CardMeta{}, ByArenaID: map[string]CardMeta{}, SetNames: map[string]string{}, MissingNames: map[string]time.Time{}}
	b, err := os.ReadFile(p.Cache)
	if os.IsNotExist(err) {
		if migrated, ok := loadLegacyCache(p); ok {
			_ = SaveCache(p, migrated)
			return migrated, nil
		}
		return c, nil
	}
	if err != nil {
		return c, err
	}
	if err = json.Unmarshal(b, &c); err != nil {
		return CacheFile{}, err
	}
	if c.Schema != CacheSchema {
		return CacheFile{}, fmt.Errorf("unsupported cache schema %d", c.Schema)
	}
	initializeCache(&c)
	return c, nil
}

func SaveCache(p Paths, c CacheFile) error {
	c.Schema = CacheSchema
	c.UpdatedAt = time.Now()
	return AtomicJSON(p.Cache, c)
}

func UpdateScryfallCache(ctx context.Context, p Paths, cache CacheFile, names []string, refresh bool, log *Logger, progress func(Progress)) (CacheFile, int, error) {
	initializeCache(&cache)
	unique := map[string]string{}
	for _, n := range names {
		if k := normName(n); k != "" {
			unique[k] = n
		}
	}
	pending := make([]string, 0)
	checkedAt := time.Now()
	for k, n := range unique {
		if refresh {
			pending = append(pending, n)
			continue
		}
		if m, ok := cache.ByName[k]; ok && !metadataStale(m, checkedAt) {
			continue
		}
		if t, ok := cache.MissingNames[k]; ok && time.Since(t) < 30*24*time.Hour {
			continue
		}
		pending = append(pending, n)
	}
	sort.Strings(pending)
	// Scryfall returns one printing per name, so other printings cached by
	// Arena ID would otherwise keep their old legalities forever.
	printingsByName := map[string][]string{}
	if len(pending) > 0 {
		for id, m := range cache.ByArenaID {
			if k := normName(m.Name); k != "" {
				printingsByName[k] = append(printingsByName[k], id)
			}
		}
	}
	newCount := 0
	for start := 0; start < len(pending); start += 75 {
		end := start + 75
		if end > len(pending) {
			end = len(pending)
		}
		batch := pending[start:end]
		ids := make([]map[string]string, 0, len(batch))
		for _, n := range batch {
			ids = append(ids, map[string]string{"name": n})
		}
		body := map[string]any{"identifiers": ids}
		var resp scryCollectionResponse
		batchNo := start/75 + 1
		batchCount := (len(pending) + 74) / 75
		reportProgress(progress, Progress{Percent: 20 + int(float64(batchNo-1)/float64(max(1, batchCount))*35), Stage: "Updating Scryfall metadata", Detail: fmt.Sprintf("Batch %d of %d", batchNo, batchCount)})
		var err error
		for attempt := 1; attempt <= 3; attempt++ {
			err = doJSON(ctx, "POST", ScryfallCards, body, &resp)
			if err == nil {
				break
			}
			if attempt < 3 {
				select {
				case <-ctx.Done():
					return cache, newCount, ctx.Err()
				case <-time.After(time.Duration(attempt) * time.Second):
				}
			}
		}
		if err != nil {
			return cache, newCount, fmt.Errorf("scryfall batch %d failed: %w", batchNo, err)
		}
		now := time.Now()
		for _, m := range resp.Data {
			m.CachedAt = now
			k := normName(m.Name)
			if k == "" {
				continue
			}
			_, existed := cache.ByName[k]
			cache.ByName[k] = m
			delete(cache.MissingNames, k)
			for _, id := range printingsByName[k] {
				if id != fmt.Sprint(m.ArenaID) {
					cache.ByArenaID[id] = withCardFields(cache.ByArenaID[id], m)
				}
			}
			if m.ArenaID > 0 {
				cache.ByArenaID[fmt.Sprint(m.ArenaID)] = m
			}
			if !existed {
				newCount++
			}
		}
		for _, nf := range resp.NotFound {
			if k := normName(nf.Name); k != "" {
				cache.MissingNames[k] = now
			}
		}
		log.Logf("Scryfall batch %d/%d complete; cache contains %d names.", batchNo, batchCount, len(cache.ByName))
	}
	refreshSets := refresh || len(cache.SetNames) == 0
	if refreshSets {
		pageURL := ScryfallSets
		for page := 0; pageURL != "" && page < 10; page++ {
			if !trustedScryfallURL(pageURL) {
				log.Logf("Set-name refresh stopped at an untrusted page URL.")
				break
			}
			var sr scrySetResponse
			if err := doJSON(ctx, "GET", pageURL, nil, &sr); err != nil {
				log.Logf("Set-name refresh failed: %v", err)
				break
			}
			for _, s := range sr.Data {
				cache.SetNames[strings.ToLower(s.Code)] = s.Name
			}
			if sr.HasMore {
				pageURL = sr.NextPage
			} else {
				pageURL = ""
			}
		}
	}
	if len(pending) > 0 || refreshSets {
		if err := SaveCache(p, cache); err != nil {
			return cache, newCount, err
		}
	}
	return cache, newCount, nil
}

// maxArenaLookups caps the one-card-at-a-time fallback in a single export;
// any remainder is looked up on the next export.
const maxArenaLookups = 300

// arenaLookupDelay follows Scryfall's request for 50-100 ms between calls.
var arenaLookupDelay = 100 * time.Millisecond

// UpdateArenaIDMetadata looks up owned printings by Arena ID when the name
// lookup left them without fresh metadata. Scryfall's name lookup misses
// many multi-part cards (adventures, Rooms, split and transforming cards)
// and Alchemy rebalanced cards, which otherwise export with blank legality.
func UpdateArenaIDMetadata(ctx context.Context, p Paths, cache CacheFile, ids []int, log *Logger, progress func(Progress)) (CacheFile, int, error) {
	initializeCache(&cache)
	checkedAt := time.Now()
	seen := map[int]bool{}
	pending := make([]int, 0)
	for _, id := range ids {
		if id <= 0 || seen[id] {
			continue
		}
		seen[id] = true
		key := fmt.Sprint(id)
		if m, ok := cache.ByArenaID[key]; ok && !metadataStale(m, checkedAt) {
			continue
		}
		if t, ok := cache.MissingArenaIDs[key]; ok && checkedAt.Sub(t) < 30*24*time.Hour {
			continue
		}
		pending = append(pending, id)
	}
	sort.Ints(pending)
	if len(pending) > maxArenaLookups {
		pending = pending[:maxArenaLookups]
	}
	found, newCount := 0, 0
	var lookupErr error
	for i, id := range pending {
		if i > 0 {
			select {
			case <-ctx.Done():
				lookupErr = ctx.Err()
			case <-time.After(arenaLookupDelay):
			}
			if lookupErr != nil {
				break
			}
		}
		reportProgress(progress, Progress{Percent: 55, Stage: "Updating Scryfall metadata", Detail: fmt.Sprintf("Looking up card %d of %d by Arena ID", i+1, len(pending))})
		key := fmt.Sprint(id)
		var m CardMeta
		err := doJSON(ctx, "GET", ScryfallArenaCard+key, nil, &m)
		var status *httpStatusError
		if errors.As(err, &status) && status.Code == http.StatusNotFound {
			cache.MissingArenaIDs[key] = time.Now()
			continue
		}
		if err == nil && strings.TrimSpace(m.Name) == "" {
			err = errors.New("response did not contain a card")
		}
		if err != nil {
			lookupErr = fmt.Errorf("scryfall Arena ID lookup failed: %w", err)
			break
		}
		m.CachedAt = time.Now()
		if m.ArenaID == 0 {
			m.ArenaID = id
		}
		if _, existed := cache.ByArenaID[key]; !existed {
			newCount++
		}
		cache.ByArenaID[key] = m
		delete(cache.MissingArenaIDs, key)
		found++
	}
	if len(pending) > 0 {
		if err := SaveCache(p, cache); err != nil && lookupErr == nil {
			lookupErr = err
		}
		log.Logf("Scryfall Arena ID lookups: %d requested, %d found.", len(pending), found)
	}
	return cache, newCount, lookupErr
}

// cardsNeedingArenaLookup returns owned printings that still have no
// metadata, or only stale metadata, after the name lookup.
func cardsNeedingArenaLookup(cache CacheFile, owned []OwnedCard, local map[int]LocalCard) []int {
	now := time.Now()
	ids := make([]int, 0)
	for _, o := range owned {
		m, _, ok := CardMetadata(cache, o.GrpID, local[o.GrpID].Title)
		if !ok || metadataStale(m, now) {
			ids = append(ids, o.GrpID)
		}
	}
	return ids
}

func trustedScryfallURL(rawURL string) bool {
	parsed, err := url.Parse(rawURL)
	return err == nil &&
		parsed.User == nil &&
		parsed.Scheme == "https" &&
		strings.EqualFold(parsed.Host, "api.scryfall.com")
}

func initializeCache(cache *CacheFile) {
	if cache.ByName == nil {
		cache.ByName = map[string]CardMeta{}
	}
	if cache.ByArenaID == nil {
		cache.ByArenaID = map[string]CardMeta{}
	}
	if cache.SetNames == nil {
		cache.SetNames = map[string]string{}
	}
	if cache.MissingNames == nil {
		cache.MissingNames = map[string]time.Time{}
	}
	if cache.MissingArenaIDs == nil {
		cache.MissingArenaIDs = map[string]time.Time{}
	}
}

func ClearCache(p Paths) error {
	if err := os.Remove(p.Cache); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func CacheCoverage(cache CacheFile, names []string) (covered, missing int) {
	seen := map[string]bool{}
	for _, n := range names {
		k := normName(n)
		if k == "" || seen[k] {
			continue
		}
		seen[k] = true
		if _, ok := cache.ByName[k]; ok {
			covered++
		} else {
			missing++
		}
	}
	return
}

func CardMetadata(cache CacheFile, id int, name string) (CardMeta, string, bool) {
	if m, ok := cache.ByArenaID[fmt.Sprint(id)]; ok {
		return m, "arena_id", true
	}
	if m, ok := cache.ByName[normName(name)]; ok {
		return m, "name", true
	}
	return CardMeta{}, "none", false
}

func ValidateCache(c CacheFile) error {
	if c.Schema != CacheSchema {
		return fmt.Errorf("unsupported cache schema %d", c.Schema)
	}
	if c.ByName == nil {
		return errors.New("cache name index is missing")
	}
	return nil
}

type legacyCacheFile struct {
	Cards      []CardMeta `json:"cards"`
	ArenaCards []CardMeta `json:"arena_cards"`
	Sets       []struct {
		Code string `json:"code"`
		Name string `json:"name"`
	} `json:"sets"`
	NotFoundNames []string `json:"not_found_names"`
}

func loadLegacyCache(p Paths) (CacheFile, bool) {
	c := CacheFile{Schema: CacheSchema, ByName: map[string]CardMeta{}, ByArenaID: map[string]CardMeta{}, SetNames: map[string]string{}, MissingNames: map[string]time.Time{}}
	paths := []string{
		filepath.Join(p.Runtime, "scryfall_name_metadata.json"),
		filepath.Join(p.Runtime, "scryfall_arena_cards.json"),
		filepath.Join(p.Runtime, "scryfall_owned_cards.json"),
	}
	found := false
	for _, path := range paths {
		b, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		var old legacyCacheFile
		if json.Unmarshal(b, &old) != nil {
			continue
		}
		found = true
		for _, m := range append(old.Cards, old.ArenaCards...) {
			if m.CachedAt.IsZero() {
				m.CachedAt = time.Now()
			}
			if k := normName(m.Name); k != "" {
				c.ByName[k] = m
			}
			if m.ArenaID > 0 {
				c.ByArenaID[fmt.Sprint(m.ArenaID)] = m
			}
		}
		for _, st := range old.Sets {
			if st.Code != "" {
				c.SetNames[strings.ToLower(st.Code)] = st.Name
			}
		}
		for _, n := range old.NotFoundNames {
			if k := normName(n); k != "" {
				c.MissingNames[k] = time.Now()
			}
		}
	}
	return c, found && len(c.ByName) > 0
}
