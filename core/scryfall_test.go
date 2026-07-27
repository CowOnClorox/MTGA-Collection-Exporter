package core

import (
	"context"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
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
