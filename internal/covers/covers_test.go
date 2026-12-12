package covers_test

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Davidjc13/OpenGameHUB/internal/covers"
	"github.com/Davidjc13/OpenGameHUB/internal/domain"
	"github.com/Davidjc13/OpenGameHUB/internal/providers/steam"
	"github.com/Davidjc13/OpenGameHUB/internal/storage"
)

type rtFunc func(*http.Request) (*http.Response, error)

func (f rtFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestCoverHostPolicy(t *testing.T) {
	if !covers.IsCoverURLAllowed("https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/620/library_600x900.jpg") {
		t.Errorf("expected steamstatic.com subdomain allowed")
	}
	if !covers.IsCoverURLAllowed("https://store-images.s-microsoft.com/image/test.jpg") {
		t.Errorf("expected store-images.s-microsoft.com allowed")
	}
	if covers.IsCoverURLAllowed("https://evilsteamstatic.com/a.jpg") {
		t.Errorf("expected prefix spoof host rejected")
	}
	if covers.IsCoverURLAllowed("http://shared.fastly.steamstatic.com/a.jpg") {
		t.Errorf("expected non-HTTPS rejected")
	}
}

func TestMetadataService_EnsureCoverDownloadsAndCaches(t *testing.T) {
	// Generate a tiny valid JPEG in memory
	img := image.NewRGBA(image.Rect(0, 0, 100, 150))
	for y := 0; y < 150; y++ {
		for x := 0; x < 100; x++ {
			img.SetRGBA(x, y, color.RGBA{R: 120, G: 60, B: 200, A: 255})
		}
	}
	var jpgBuf bytes.Buffer
	if err := jpeg.Encode(&jpgBuf, img, &jpeg.Options{Quality: 85}); err != nil {
		t.Fatal(err)
	}
	jpgBytes := jpgBuf.Bytes()

	dir := t.TempDir()
	db, err := storage.OpenGameDatabase(filepath.Join(dir, "library.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	game := domain.UnifiedGame{
		Id:              "steam:620",
		Platform:        domain.PlatformSteam,
		PlatformGameId:  "620",
		Title:           "Portal 2",
		IsInstalled:     true,
		CatalogCoverUrl: "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/620/library_600x900.jpg",
		LaunchSpec:      domain.ProtocolLaunch("steam://rungameid/620"),
	}
	_ = db.UpsertGames([]domain.UnifiedGame{game})

	httpClient := &http.Client{
		Transport: rtFunc(func(r *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(bytes.NewReader(jpgBytes)),
				Header:     make(http.Header),
				Request:    r,
			}, nil
		}),
	}

	meta := covers.NewMetadataService(db, nil)
	meta.HTTP = httpClient
	meta.Downloader = covers.NewSafeDownloader(httpClient)
	meta.CacheDir = filepath.Join(dir, "covers")

	savedPath, err := meta.EnsureCover(context.Background(), &game)
	if err != nil || savedPath == "" {
		t.Fatalf("EnsureCover failed: path=%q err=%v", savedPath, err)
	}
	if !covers.IsValidImageFile(savedPath) {
		t.Fatalf("expected normalized valid JPEG at %q", savedPath)
	}

	// Verify CoverPath persisted in SQLite
	loaded, err := db.GetAllGames()
	if err != nil || len(loaded) != 1 || loaded[0].CoverPath != savedPath {
		t.Fatalf("expected persisted CoverPath=%q, got %+v", savedPath, loaded)
	}

	// Verify LocalCoverScanner detects large local cover
	gameDir := filepath.Join(dir, "game")
	_ = os.MkdirAll(gameDir, 0o755)
	bigJpg := append(append([]byte(nil), jpgBytes...), make([]byte, 25000)...)
	localCoverPath := filepath.Join(gameDir, "cover.jpg")
	_ = os.WriteFile(localCoverPath, bigJpg, 0o600)
	if found := covers.FindLocalCover(gameDir); found != localCoverPath {
		t.Errorf("expected FindLocalCover=%q, got %q", localCoverPath, found)
	}
}

func makeTestJPEG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 100, 150))
	for y := 0; y < 150; y++ {
		for x := 0; x < 100; x++ {
			img.SetRGBA(x, y, color.RGBA{R: 40, G: 140, B: 220, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 85}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestMetadataService_EnsureCover_Level0SteamLocalCache(t *testing.T) {
	jpgBytes := makeTestJPEG(t)
	dir := t.TempDir()
	steamDir := filepath.Join(dir, "Steam")
	localSteamCover := filepath.Join(steamDir, "appcache", "librarycache", "3764200", "a1b2c3d4", "library_600x900.jpg")
	if err := os.MkdirAll(filepath.Dir(localSteamCover), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(localSteamCover, jpgBytes, 0o600); err != nil {
		t.Fatal(err)
	}

	networkCalls := 0
	httpClient := &http.Client{
		Transport: rtFunc(func(r *http.Request) (*http.Response, error) {
			networkCalls++
			return &http.Response{
				StatusCode: http.StatusNotFound,
				Body:       io.NopCloser(strings.NewReader("unexpected network call")),
				Header:     make(http.Header),
				Request:    r,
			}, nil
		}),
	}

	meta := covers.NewMetadataService(nil, nil)
	meta.HTTP = httpClient
	meta.Downloader = covers.NewSafeDownloader(httpClient)
	meta.CacheDir = filepath.Join(dir, "covers")
	meta.FindSteamLocalCover = func(appID string) string {
		return steam.FindLocalCachedCover(steamDir, appID)
	}

	game := domain.UnifiedGame{
		Id:              "steam:3764200",
		Platform:        domain.PlatformSteam,
		PlatformGameId:  "3764200",
		Title:           "Resident Evil Requiem",
		CatalogCoverUrl: "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/3764200/library_600x900.jpg",
	}

	savedPath, err := meta.EnsureCover(context.Background(), &game)
	if err != nil || savedPath == "" {
		t.Fatalf("EnsureCover Level 0 failed: path=%q err=%v", savedPath, err)
	}
	if !covers.IsValidImageFile(savedPath) {
		t.Fatalf("expected valid normalized JPEG at %q", savedPath)
	}
	if networkCalls != 0 {
		t.Fatalf("expected 0 network calls when Steam local cache hits, got %d", networkCalls)
	}
}

func TestMetadataService_EnsureCover_FallbackToSteamAppDetails(t *testing.T) {
	jpgBytes := makeTestJPEG(t)
	dir := t.TempDir()

	const hashHeaderURL = "https://shared.akamai.steamstatic.com/store_item_assets/steam/apps/3764200/99aa88bb/header.jpg"
	var requestedURLs []string

	httpClient := &http.Client{
		Transport: rtFunc(func(r *http.Request) (*http.Response, error) {
			u := r.URL.String()
			requestedURLs = append(requestedURLs, u)

			switch {
			case strings.HasPrefix(u, "https://store.steampowered.com/api/appdetails"):
				body := `{"3764200":{"success":true,"data":{"name":"Resident Evil Requiem","header_image":"` + hashHeaderURL + `?t=1740000000"}}}`
				return &http.Response{
					StatusCode: http.StatusOK,
					Body:       io.NopCloser(strings.NewReader(body)),
					Header:     make(http.Header),
					Request:    r,
				}, nil
			case u == hashHeaderURL:
				return &http.Response{
					StatusCode: http.StatusOK,
					Body:       io.NopCloser(bytes.NewReader(jpgBytes)),
					Header:     make(http.Header),
					Request:    r,
				}, nil
			default:
				return &http.Response{
					StatusCode: http.StatusNotFound,
					Body:       io.NopCloser(strings.NewReader("not found")),
					Header:     make(http.Header),
					Request:    r,
				}, nil
			}
		}),
	}

	meta := covers.NewMetadataService(nil, nil)
	meta.HTTP = httpClient
	meta.Downloader = covers.NewSafeDownloader(httpClient)
	meta.CacheDir = filepath.Join(dir, "covers")
	meta.FindSteamLocalCover = func(string) string { return "" }

	game := domain.UnifiedGame{
		Id:              "steam:3764200",
		Platform:        domain.PlatformSteam,
		PlatformGameId:  "3764200",
		Title:           "Resident Evil Requiem",
		CatalogCoverUrl: "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/3764200/library_600x900.jpg",
	}

	savedPath, err := meta.EnsureCover(context.Background(), &game)
	if err != nil || savedPath == "" {
		t.Fatalf("EnsureCover fallback to appdetails failed: path=%q err=%v", savedPath, err)
	}
	if !covers.IsValidImageFile(savedPath) {
		t.Fatalf("expected valid normalized JPEG at %q", savedPath)
	}

	// Verify lazy behavior: storesearch and wikipedia were NOT called after appdetails succeeded.
	for _, u := range requestedURLs {
		if strings.Contains(u, "storesearch") || strings.Contains(u, "wikipedia.org") {
			t.Errorf("expected lazy fallback to stop after appdetails succeeded, but called %q", u)
		}
	}
}

func TestMetadataService_EnsureCover_FallbackToWikipediaWhenAllSteamFail(t *testing.T) {
	jpgBytes := makeTestJPEG(t)
	dir := t.TempDir()

	const wikiThumbURL = "https://upload.wikimedia.org/wikipedia/en/thumb/1/1666_amsterdam.jpg"
	var sawStoreSearch, sawWikipedia bool

	httpClient := &http.Client{
		Transport: rtFunc(func(r *http.Request) (*http.Response, error) {
			u := r.URL.String()
			switch {
			case strings.HasPrefix(u, "https://store.steampowered.com/api/appdetails"):
				return &http.Response{
					StatusCode: http.StatusOK,
					Body:       io.NopCloser(strings.NewReader(`{"3949550":{"success":false}}`)),
					Header:     make(http.Header),
					Request:    r,
				}, nil
			case strings.HasPrefix(u, "https://store.steampowered.com/api/storesearch/"):
				sawStoreSearch = true
				return &http.Response{
					StatusCode: http.StatusOK,
					Body:       io.NopCloser(strings.NewReader(`{"items":[]}`)),
					Header:     make(http.Header),
					Request:    r,
				}, nil
			case strings.HasPrefix(u, "https://en.wikipedia.org/w/api.php"):
				sawWikipedia = true
				body := `{"query":{"pages":{"1":{"thumbnail":{"source":"` + wikiThumbURL + `"}}}}}`
				return &http.Response{
					StatusCode: http.StatusOK,
					Body:       io.NopCloser(strings.NewReader(body)),
					Header:     make(http.Header),
					Request:    r,
				}, nil
			case u == wikiThumbURL:
				return &http.Response{
					StatusCode: http.StatusOK,
					Body:       io.NopCloser(bytes.NewReader(jpgBytes)),
					Header:     make(http.Header),
					Request:    r,
				}, nil
			default:
				return &http.Response{
					StatusCode: http.StatusNotFound,
					Body:       io.NopCloser(strings.NewReader("not found")),
					Header:     make(http.Header),
					Request:    r,
				}, nil
			}
		}),
	}

	meta := covers.NewMetadataService(nil, nil)
	meta.HTTP = httpClient
	meta.Downloader = covers.NewSafeDownloader(httpClient)
	meta.CacheDir = filepath.Join(dir, "covers")
	meta.FindSteamLocalCover = func(string) string { return "" }

	game := domain.UnifiedGame{
		Id:              "steam:3949550",
		Platform:        domain.PlatformSteam,
		PlatformGameId:  "3949550",
		Title:           "1666: Amsterdam",
		CatalogCoverUrl: "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/3949550/library_600x900.jpg",
	}

	savedPath, err := meta.EnsureCover(context.Background(), &game)
	if err != nil || savedPath == "" {
		t.Fatalf("EnsureCover fallback to Wikipedia failed: path=%q err=%v", savedPath, err)
	}
	if !covers.IsValidImageFile(savedPath) {
		t.Fatalf("expected valid normalized JPEG at %q", savedPath)
	}
	if !sawStoreSearch || !sawWikipedia {
		t.Fatalf("expected Steam Store search (%v) and Wikipedia (%v) fallbacks to be reached", sawStoreSearch, sawWikipedia)
	}
}

func TestMetadataService_EnsureCover_Level1SuccessIsLazy(t *testing.T) {
	jpgBytes := makeTestJPEG(t)
	dir := t.TempDir()

	var requestedURLs []string
	httpClient := &http.Client{
		Transport: rtFunc(func(r *http.Request) (*http.Response, error) {
			u := r.URL.String()
			requestedURLs = append(requestedURLs, u)
			if strings.HasSuffix(u, "/620/library_600x900.jpg") {
				return &http.Response{
					StatusCode: http.StatusOK,
					Body:       io.NopCloser(bytes.NewReader(jpgBytes)),
					Header:     make(http.Header),
					Request:    r,
				}, nil
			}
			return &http.Response{
				StatusCode: http.StatusNotFound,
				Body:       io.NopCloser(strings.NewReader("not found")),
				Header:     make(http.Header),
				Request:    r,
			}, nil
		}),
	}

	meta := covers.NewMetadataService(nil, nil)
	meta.HTTP = httpClient
	meta.Downloader = covers.NewSafeDownloader(httpClient)
	meta.CacheDir = filepath.Join(dir, "covers")
	meta.FindSteamLocalCover = func(string) string { return "" }

	game := domain.UnifiedGame{
		Id:              "steam:620",
		Platform:        domain.PlatformSteam,
		PlatformGameId:  "620",
		Title:           "Portal 2",
		CatalogCoverUrl: "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/620/library_600x900.jpg",
	}

	savedPath, err := meta.EnsureCover(context.Background(), &game)
	if err != nil || savedPath == "" {
		t.Fatalf("EnsureCover Level 1 failed: path=%q err=%v", savedPath, err)
	}
	if len(requestedURLs) != 1 {
		t.Fatalf("expected exactly 1 HTTP request when Level 1 succeeds, got %d: %v", len(requestedURLs), requestedURLs)
	}
}
