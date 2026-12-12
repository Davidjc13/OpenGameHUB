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
	"testing"

	"github.com/Davidjc13/OpenGameHUB/internal/covers"
	"github.com/Davidjc13/OpenGameHUB/internal/domain"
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
