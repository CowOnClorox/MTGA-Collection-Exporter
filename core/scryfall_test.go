package core

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestUpdateScryfallCachePersistsInitialSetNames(t *testing.T) {
	previousClient := httpClient
	httpClient = &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
		body := `{"data":[{"code":"tst","name":"Test Set"}],"has_more":false}`
		return jsonResponse(request, body), nil
	})}
	t.Cleanup(func() { httpClient = previousClient })

	dir := t.TempDir()
	paths := Paths{
		Cache:   filepath.Join(dir, "cache.json"),
		Runtime: filepath.Join(dir, "runtime"),
	}
	cache := CacheFile{Schema: CacheSchema}
	updated, count, err := UpdateScryfallCache(context.Background(), paths, cache, nil, false, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if count != 0 || updated.SetNames["tst"] != "Test Set" {
		t.Fatalf("updated cache = %+v, count = %d", updated, count)
	}
	reloaded, err := LoadCache(paths)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.SetNames["tst"] != "Test Set" {
		t.Fatalf("set name was not persisted: %+v", reloaded.SetNames)
	}
}

func TestUpdateScryfallCacheCountsOnlyNewNames(t *testing.T) {
	previousClient := httpClient
	httpClient = &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
		if request.URL.String() == ScryfallCards {
			body := `{"data":[{"name":"Existing","arena_id":1},{"name":"New Card","arena_id":2}]}`
			return jsonResponse(request, body), nil
		}
		return jsonResponse(request, `{"data":[],"has_more":false}`), nil
	})}
	t.Cleanup(func() { httpClient = previousClient })

	dir := t.TempDir()
	cache := CacheFile{
		Schema:    CacheSchema,
		ByName:    map[string]CardMeta{"existing": {Name: "Existing", ArenaID: 1}},
		ByArenaID: map[string]CardMeta{"1": {Name: "Existing", ArenaID: 1}},
		SetNames:  map[string]string{"tst": "Test Set"},
	}
	updated, count, err := UpdateScryfallCache(
		context.Background(),
		Paths{Cache: filepath.Join(dir, "cache.json")},
		cache,
		[]string{"Existing", "New Card"},
		true,
		nil,
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	if count != 1 || len(updated.ByName) != 2 {
		t.Fatalf("new count = %d, names = %d", count, len(updated.ByName))
	}
}

func TestUpdateScryfallCacheRefetchesStaleNames(t *testing.T) {
	var requested []string
	previousClient := httpClient
	httpClient = &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
		if request.URL.String() == ScryfallCards {
			var body struct {
				Identifiers []map[string]string `json:"identifiers"`
			}
			if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			for _, id := range body.Identifiers {
				requested = append(requested, id["name"])
			}
			return jsonResponse(request, `{"data":[{"name":"Banned Card","arena_id":1,"legalities":{"standard":"banned"}}]}`), nil
		}
		return jsonResponse(request, `{"data":[],"has_more":false}`), nil
	})}
	t.Cleanup(func() { httpClient = previousClient })

	now := time.Now()
	stale := CardMeta{Name: "Banned Card", ArenaID: 1, Legalities: Legality{Standard: "legal"}, CachedAt: now.Add(-MetadataMaxAge - time.Hour)}
	fresh := CardMeta{Name: "Fresh Card", ArenaID: 2, Legalities: Legality{Standard: "legal"}, CachedAt: now}
	cache := CacheFile{
		Schema:    CacheSchema,
		ByName:    map[string]CardMeta{"banned card": stale, "fresh card": fresh},
		ByArenaID: map[string]CardMeta{"1": stale, "2": fresh},
		SetNames:  map[string]string{"tst": "Test Set"},
	}
	updated, count, err := UpdateScryfallCache(
		context.Background(),
		Paths{Cache: filepath.Join(t.TempDir(), "cache.json")},
		cache,
		[]string{"Banned Card", "Fresh Card"},
		false,
		nil,
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(requested) != 1 || requested[0] != "Banned Card" {
		t.Fatalf("requested names = %v, want only the stale card", requested)
	}
	if count != 0 {
		t.Fatalf("refreshed card was counted as new: %d", count)
	}
	if got := updated.ByArenaID["1"].Legalities.Standard; got != "banned" {
		t.Fatalf("stale legality was not refreshed: %q", got)
	}
}

func TestUpdateScryfallCacheRefreshesOtherPrintings(t *testing.T) {
	previousClient := httpClient
	httpClient = &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
		if request.URL.String() == ScryfallCards {
			body := `{"data":[{"name":"Reprinted Land","arena_id":200,"set":"new","rarity":"rare","legalities":{"standard":"legal"}}]}`
			return jsonResponse(request, body), nil
		}
		return jsonResponse(request, `{"data":[],"has_more":false}`), nil
	})}
	t.Cleanup(func() { httpClient = previousClient })

	old := CardMeta{Name: "Reprinted Land", ArenaID: 100, Set: "old", CollectorNumber: "284", Rarity: "rare", Legalities: Legality{Standard: "not_legal"}}
	cache := CacheFile{
		Schema:    CacheSchema,
		ByName:    map[string]CardMeta{"reprinted land": old},
		ByArenaID: map[string]CardMeta{"100": old},
		SetNames:  map[string]string{"tst": "Test Set"},
	}
	updated, _, err := UpdateScryfallCache(
		context.Background(),
		Paths{Cache: filepath.Join(t.TempDir(), "cache.json")},
		cache,
		[]string{"Reprinted Land"},
		false,
		nil,
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	printing := updated.ByArenaID["100"]
	if printing.Legalities.Standard != "legal" {
		t.Fatalf("owned printing kept old legality: %q", printing.Legalities.Standard)
	}
	if printing.Set != "old" || printing.CollectorNumber != "284" {
		t.Fatalf("owned printing lost its own set data: %+v", printing)
	}
	if printing.CachedAt.IsZero() {
		t.Fatal("owned printing was not stamped with the refresh time")
	}
}

func stubScryfallArena(t *testing.T, handler func(id string) (int, string)) *[]string {
	t.Helper()
	var requested []string
	previousClient, previousDelay := httpClient, arenaLookupDelay
	arenaLookupDelay = 0
	httpClient = &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
		url := request.URL.String()
		if !strings.HasPrefix(url, ScryfallArenaCard) {
			t.Fatalf("unexpected request %s", url)
		}
		id := strings.TrimPrefix(url, ScryfallArenaCard)
		requested = append(requested, id)
		status, body := handler(id)
		response := jsonResponse(request, body)
		response.StatusCode = status
		return response, nil
	})}
	t.Cleanup(func() { httpClient, arenaLookupDelay = previousClient, previousDelay })
	return &requested
}

func TestUpdateArenaIDMetadataFillsCardsTheNameLookupMissed(t *testing.T) {
	stubScryfallArena(t, func(id string) (int, string) {
		if id == "70186" {
			return http.StatusOK, `{"name":"Brazen Borrower // Petty Theft","arena_id":70186,"set":"eld","legalities":{"standard":"not_legal","brawl":"legal"}}`
		}
		return http.StatusNotFound, `{"object":"error","status":404}`
	})
	cache := CacheFile{Schema: CacheSchema}
	updated, count, err := UpdateArenaIDMetadata(
		context.Background(),
		Paths{Cache: filepath.Join(t.TempDir(), "cache.json")},
		cache,
		[]int{70186, 99999, 70186},
		nil,
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("new count = %d", count)
	}
	meta, match, ok := CardMetadata(updated, 70186, "Brazen Borrower")
	if !ok || match != "arena_id" || meta.Legalities.Brawl != "legal" {
		t.Fatalf("metadata = %+v, match = %q, ok = %v", meta, match, ok)
	}
	if _, ok := updated.MissingArenaIDs["99999"]; !ok {
		t.Fatal("unknown Arena ID was not recorded as missing")
	}
}

func TestUpdateArenaIDMetadataSkipsFreshAndRecentlyMissingIDs(t *testing.T) {
	requested := stubScryfallArena(t, func(id string) (int, string) {
		return http.StatusOK, `{"name":"Stale Card","arena_id":3,"legalities":{"standard":"banned"}}`
	})
	now := time.Now()
	cache := CacheFile{
		Schema: CacheSchema,
		ByArenaID: map[string]CardMeta{
			"1": {Name: "Fresh Card", ArenaID: 1, CachedAt: now},
			"3": {Name: "Stale Card", ArenaID: 3, CachedAt: now.Add(-MetadataMaxAge - time.Hour)},
		},
		MissingArenaIDs: map[string]time.Time{"2": now},
	}
	updated, _, err := UpdateArenaIDMetadata(
		context.Background(),
		Paths{Cache: filepath.Join(t.TempDir(), "cache.json")},
		cache,
		[]int{1, 2, 3},
		nil,
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(*requested) != 1 || (*requested)[0] != "3" {
		t.Fatalf("requested = %v, want only the stale ID", *requested)
	}
	if got := updated.ByArenaID["3"].Legalities.Standard; got != "banned" {
		t.Fatalf("stale card was not refreshed: %q", got)
	}
}

func TestUpdateArenaIDMetadataStopsOnServerError(t *testing.T) {
	requested := stubScryfallArena(t, func(id string) (int, string) {
		return http.StatusInternalServerError, `{"object":"error","status":500}`
	})
	updated, _, err := UpdateArenaIDMetadata(
		context.Background(),
		Paths{Cache: filepath.Join(t.TempDir(), "cache.json")},
		CacheFile{Schema: CacheSchema},
		[]int{10, 11},
		nil,
		nil,
	)
	if err == nil {
		t.Fatal("server error was not reported")
	}
	if len(*requested) != 1 {
		t.Fatalf("kept requesting after a server error: %v", *requested)
	}
	if len(updated.MissingArenaIDs) != 0 {
		t.Fatalf("server error was recorded as a missing card: %v", updated.MissingArenaIDs)
	}
}

func TestCardsNeedingArenaLookup(t *testing.T) {
	now := time.Now()
	cache := CacheFile{
		Schema:    CacheSchema,
		ByName:    map[string]CardMeta{"named card": {Name: "Named Card", CachedAt: now}},
		ByArenaID: map[string]CardMeta{"2": {Name: "Old Card", ArenaID: 2, CachedAt: now.Add(-MetadataMaxAge - time.Hour)}},
	}
	owned := []OwnedCard{{GrpID: 1, Owned: 1}, {GrpID: 2, Owned: 1}, {GrpID: 3, Owned: 1}}
	local := map[int]LocalCard{
		1: {GrpID: 1, Title: "Named Card"},
		2: {GrpID: 2, Title: "Old Card"},
		3: {GrpID: 3, Title: "Brazen Borrower"},
	}
	got := cardsNeedingArenaLookup(cache, owned, local)
	if len(got) != 2 || got[0] != 2 || got[1] != 3 {
		t.Fatalf("ids = %v, want [2 3]", got)
	}
}

func jsonResponse(request *http.Request, body string) *http.Response {
	return &http.Response{
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(strings.NewReader(body)),
		Header:     make(http.Header),
		Request:    request,
	}
}

func TestTrustedScryfallURL(t *testing.T) {
	if !trustedScryfallURL("https://api.scryfall.com/sets?page=2") {
		t.Fatal("official Scryfall URL was rejected")
	}
	for _, value := range []string{
		"http://api.scryfall.com/sets",
		"https://user@api.scryfall.com/sets",
		"https://example.com/sets",
		"https://api.scryfall.com.example/sets",
	} {
		if trustedScryfallURL(value) {
			t.Errorf("untrusted Scryfall URL was accepted: %s", value)
		}
	}
}
