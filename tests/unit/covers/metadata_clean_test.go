package covers_test

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/Davidjc13/OpenGameHUB/internal/application"
	"github.com/Davidjc13/OpenGameHUB/internal/covers"
	"github.com/Davidjc13/OpenGameHUB/internal/domain"
)

type fakeCoverStore struct {
	updated map[string]string
	custom  map[string]string
	reset   []string
}

func newFakeCoverStore() *fakeCoverStore {
	return &fakeCoverStore{
		updated: make(map[string]string),
		custom:  make(map[string]string),
	}
}

func (f *fakeCoverStore) UpdateCoverPath(gameID, coverPath string) error {
	f.updated[gameID] = coverPath
	return nil
}

func (f *fakeCoverStore) SetCustomCover(gameID, coverPath string) error {
	f.custom[gameID] = coverPath
	return nil
}

func (f *fakeCoverStore) ResetCustomCover(gameID string) error {
	f.reset = append(f.reset, gameID)
	delete(f.custom, gameID)
	f.updated[gameID] = ""
	return nil
}

type fakeSettingsReader struct {
	cur domain.AppSettings
}

func (f fakeSettingsReader) Current() domain.AppSettings { return f.cur }

type staticCoverSource struct {
	name   string
	result string
}

func (s staticCoverSource) Name() string { return s.name }

func (s staticCoverSource) Resolve(_ context.Context, _ domain.UnifiedGame, _ domain.AppSettings) (string, error) {
	return s.result, nil
}

var (
	_ application.CoverPathStore = (*fakeCoverStore)(nil)
	_ application.SettingsReader = fakeSettingsReader{}
	_ application.CoverSource    = staticCoverSource{}
)

func TestMetadataService_CleanPorts_CustomSourceAndClearCache(t *testing.T) {
	jpgBytes := makeTestJPEG(t)
	dir := t.TempDir()
	cacheDir := filepath.Join(dir, "covers")
	store := newFakeCoverStore()
	settings := fakeSettingsReader{cur: domain.DefaultAppSettings()}

	const customURL = "https://images.igdb.com/igdb/image/upload/t_cover_big/custom123.jpg"
	httpClient := &http.Client{
		Transport: rtFunc(func(r *http.Request) (*http.Response, error) {
			if r.URL.String() == customURL {
				return &http.Response{
					StatusCode: http.StatusOK,
					Body:       io.NopCloser(bytes.NewReader(jpgBytes)),
					Header:     make(http.Header),
					Request:    r,
				}, nil
			}
			return &http.Response{
				StatusCode: http.StatusNotFound,
				Body:       io.NopCloser(bytes.NewReader(nil)),
				Header:     make(http.Header),
				Request:    r,
			}, nil
		}),
	}

	meta := covers.NewMetadataServiceWithSources(
		store,
		settings,
		cacheDir,
		staticCoverSource{name: "injected-source", result: customURL},
	)
	meta.HTTP = httpClient
	meta.Downloader = covers.NewSafeDownloader(httpClient)

	game := domain.UnifiedGame{
		Id:       "custom:mygame",
		Platform: domain.PlatformCustom,
		Title:    "My Custom Game",
	}

	saved, err := meta.EnsureCover(context.Background(), &game)
	if err != nil || saved == "" {
		t.Fatalf("EnsureCover via injected CoverSource failed: saved=%q err=%v", saved, err)
	}
	if store.updated[game.Id] != saved {
		t.Fatalf("expected store.UpdateCoverPath(%q)=%q, got %q", game.Id, saved, store.updated[game.Id])
	}

	// Test SetCustomCover + ResetCustomCover through application.CoverPathStore
	srcImg := filepath.Join(dir, "user-pick.jpg")
	if err := os.WriteFile(srcImg, jpgBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := meta.SetCustomCover(&game, srcImg); err != nil {
		t.Fatalf("SetCustomCover failed: %v", err)
	}
	if !game.HasCustomCover || store.custom[game.Id] == "" {
		t.Fatalf("expected custom cover recorded in store, got hasCustom=%v store=%+v", game.HasCustomCover, store.custom)
	}

	resetPath, err := meta.ResetCustomCover(context.Background(), &game)
	if err != nil || resetPath == "" {
		t.Fatalf("ResetCustomCover failed: path=%q err=%v", resetPath, err)
	}
	if game.HasCustomCover || len(store.reset) != 1 || store.reset[0] != game.Id {
		t.Fatalf("expected ResetCustomCover to clear custom flag and call store.ResetCustomCover")
	}

	// Test ClearCache removes files in cacheDir
	if err := meta.ClearCache(); err != nil {
		t.Fatalf("ClearCache failed: %v", err)
	}
	entries, err := os.ReadDir(cacheDir)
	if err != nil {
		t.Fatalf("ReadDir(cacheDir) failed: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("expected 0 cached files after ClearCache, got %d", len(entries))
	}

	// ClearCache on non-existent directory must be a no-op
	metaMissing := covers.NewMetadataServiceWithSources(store, settings, filepath.Join(dir, "does-not-exist"))
	if err := metaMissing.ClearCache(); err != nil {
		t.Fatalf("ClearCache on missing dir should return nil, got %v", err)
	}

	meta.CloseIdleConnections()
}
