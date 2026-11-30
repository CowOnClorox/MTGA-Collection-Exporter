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
