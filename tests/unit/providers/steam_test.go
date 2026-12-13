package providers_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/Davidjc13/OpenGameHUB/internal/providers/steam"
)

func writeTestFile(t *testing.T, path string, content []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestFindLocalCachedCover_FlatLayout(t *testing.T) {
	steamDir := t.TempDir()
	cacheDir := filepath.Join(steamDir, "appcache", "librarycache")

	flatHeader := filepath.Join(cacheDir, "3764200_header.jpg")
	writeTestFile(t, flatHeader, []byte("header-bytes"))
	if got := steam.FindLocalCachedCover(steamDir, "3764200"); got != flatHeader {
		t.Fatalf("expected flat header %q, got %q", flatHeader, got)
	}

	flat2x := filepath.Join(cacheDir, "3764200_library_600x900_2x.jpg")
	writeTestFile(t, flat2x, []byte("portrait-2x"))
	if got := steam.FindLocalCachedCover(steamDir, "3764200"); got != flat2x {
		t.Fatalf("expected flat 600x900_2x %q, got %q", flat2x, got)
	}

	flat600 := filepath.Join(cacheDir, "3764200_library_600x900.jpg")
	writeTestFile(t, flat600, []byte("portrait-600"))
	if got := steam.FindLocalCachedCover(steamDir, "3764200"); got != flat600 {
		t.Fatalf("expected flat 600x900 %q, got %q", flat600, got)
	}
}

func TestFindLocalCachedCover_NestedHashLayout(t *testing.T) {
	steamDir := t.TempDir()
	cacheDir := filepath.Join(steamDir, "appcache", "librarycache")

	// Nested header only
	nestedHeader := filepath.Join(cacheDir, "3949550", "deadbeef01", "header.jpg")
	writeTestFile(t, nestedHeader, []byte("nested-header"))
	if got := steam.FindLocalCachedCover(steamDir, "3949550"); got != nestedHeader {
		t.Fatalf("expected nested header %q, got %q", nestedHeader, got)
	}

	// Flat header is preferred over nested header, but nested portrait beats flat header
	flatHeader := filepath.Join(cacheDir, "3949550_header.jpg")
	writeTestFile(t, flatHeader, []byte("flat-header"))
	if got := steam.FindLocalCachedCover(steamDir, "3949550"); got != flatHeader {
		t.Fatalf("expected flat header %q over nested header, got %q", flatHeader, got)
	}

	// Nested library_capsule beats flat header
	nestedCapsule := filepath.Join(cacheDir, "3949550", "abcdef1234", "library_capsule.jpg")
	writeTestFile(t, nestedCapsule, []byte("nested-capsule"))
	if got := steam.FindLocalCachedCover(steamDir, "3949550"); got != nestedCapsule {
		t.Fatalf("expected nested library_capsule %q over flat header, got %q", nestedCapsule, got)
	}

	// Nested library_600x900 beats library_capsule
	nestedPortrait := filepath.Join(cacheDir, "3949550", "9876543210", "library_600x900.jpg")
	writeTestFile(t, nestedPortrait, []byte("nested-600x900"))
	if got := steam.FindLocalCachedCover(steamDir, "3949550"); got != nestedPortrait {
		t.Fatalf("expected nested library_600x900 %q, got %q", nestedPortrait, got)
	}

	// Non-numeric / empty / missing / empty-file edge cases
	if got := steam.FindLocalCachedCover(steamDir, "../3949550"); got != "" {
		t.Fatalf("expected empty for non-numeric appID, got %q", got)
	}
	if got := steam.FindLocalCachedCover(steamDir, "0"); got != "" {
		t.Fatalf("expected empty for zero appID, got %q", got)
	}
	emptyFile := filepath.Join(cacheDir, "12345_library_600x900.jpg")
	writeTestFile(t, emptyFile, nil)
	if got := steam.FindLocalCachedCover(steamDir, "12345"); got != "" {
		t.Fatalf("expected empty for 0-byte file, got %q", got)
	}
}

type handlerTransport struct {
	handler http.Handler
}

func (h handlerTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	rec := httptest.NewRecorder()
	h.handler.ServeHTTP(rec, r)
	res := rec.Result()
	res.Request = r
	return res, nil
}

func TestFetchStoreCoverURLs_MockServer(t *testing.T) {
	var sawRequest bool
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sawRequest = true
		if r.URL.Host != "store.steampowered.com" || r.URL.Path != "/api/appdetails" {
			http.Error(w, "unexpected endpoint: "+r.URL.String(), http.StatusNotFound)
			return
		}
		q := r.URL.Query()
		if q.Get("appids") != "3764200" || q.Get("l") != "english" || q.Get("filters") != "basic" {
			http.Error(w, "unexpected query: "+r.URL.RawQuery, http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"3764200": {
				"success": true,
				"data": {
					"name": "Resident Evil Requiem",
					"header_image": "http://shared.akamai.steamstatic.com/store_item_assets/steam/apps/3764200/abc123/header.jpg?t=1740000000",
					"background_raw": "https://shared.akamai.steamstatic.com/store_item_assets/steam/apps/3764200/def456/page_bg_raw.jpg?t=1740000001",
					"capsule_image": "https://shared.akamai.steamstatic.com/store_item_assets/steam/apps/3764200/abc123/header.jpg?t=999999"
				}
			}
		}`))
	})

	client := &http.Client{Transport: handlerTransport{handler: handler}}
	got := steam.FetchStoreCoverURLs(context.Background(), client, "3764200")
	if !sawRequest {
		t.Fatalf("expected HTTP request to appdetails endpoint")
	}
	want := []string{
		"https://shared.akamai.steamstatic.com/store_item_assets/steam/apps/3764200/abc123/header.jpg",
		"https://shared.akamai.steamstatic.com/store_item_assets/steam/apps/3764200/def456/page_bg_raw.jpg",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("FetchStoreCoverURLs = %#v, want %#v", got, want)
	}
}

func TestParseStoreCoverURLs_EdgeCases(t *testing.T) {
	// Steam sometimes returns "data": [] when success is false.
	if got := steam.ParseStoreCoverURLs([]byte(`{"3949550":{"success":false,"data":[]}}`), "3949550"); len(got) != 0 {
		t.Fatalf("expected nil for success=false, got %#v", got)
	}

	// All three distinct fields extracted in order.
	body := []byte(`{
		"3949550": {
			"success": true,
			"data": {
				"header_image": "https://shared.akamai.steamstatic.com/store_item_assets/steam/apps/3949550/h1/header.jpg?t=1",
				"background_raw": "http://shared.akamai.steamstatic.com/store_item_assets/steam/apps/3949550/h2/bg.jpg?t=2",
				"capsule_image": "https://shared.akamai.steamstatic.com/store_item_assets/steam/apps/3949550/h3/capsule.jpg?t=3"
			}
		}
	}`)
	got := steam.ParseStoreCoverURLs(body, "3949550")
	want := []string{
		"https://shared.akamai.steamstatic.com/store_item_assets/steam/apps/3949550/h1/header.jpg",
		"https://shared.akamai.steamstatic.com/store_item_assets/steam/apps/3949550/h2/bg.jpg",
		"https://shared.akamai.steamstatic.com/store_item_assets/steam/apps/3949550/h3/capsule.jpg",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ParseStoreCoverURLs = %#v, want %#v", got, want)
	}

	// Invalid JSON or non-numeric appID
	if got := steam.ParseStoreCoverURLs([]byte(`not json`), "3949550"); len(got) != 0 {
		t.Fatalf("expected empty for invalid JSON, got %#v", got)
	}
	if got := steam.ParseStoreCoverURLs(body, "abc"); len(got) != 0 {
		t.Fatalf("expected empty for non-numeric appID, got %#v", got)
	}
}
