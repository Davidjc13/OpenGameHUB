package covers

import (
	"context"
	"net/http"
	"os"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"github.com/Davidjc13/OpenGameHUB/internal/domain"
	"github.com/Davidjc13/OpenGameHUB/internal/providers/battlenet"
	"github.com/Davidjc13/OpenGameHUB/internal/providers/riot"
	"github.com/Davidjc13/OpenGameHUB/internal/providers/rockstar"
	"github.com/Davidjc13/OpenGameHUB/internal/storage"
)

// MetadataService mirrors C# MetadataService: reconciles existing disk covers,
// downloads missing covers across all platforms with bounded concurrency (max 2),
// and persists CoverPath updates to SQLite.
type MetadataService struct {
	DB         *storage.GameDatabase
	Settings   *storage.SettingsService
	HTTP       *http.Client
	Downloader *SafeDownloader
	IGDB       *IgdbClient
	CacheDir   string
}

func NewMetadataService(db *storage.GameDatabase, settings *storage.SettingsService) *MetadataService {
	client := &http.Client{Timeout: 8 * time.Second}
	return &MetadataService{
		DB:         db,
		Settings:   settings,
		HTTP:       client,
		Downloader: NewSafeDownloader(client),
		IGDB:       &IgdbClient{HTTP: client},
		CacheDir:   storage.CoversDir(),
	}
}

func (m *MetadataService) CachePathFor(gameID string) string {
	if m.CacheDir == "" {
		return storage.CoverCachePath(gameID)
	}
	return m.CacheDir + string(os.PathSeparator) + storage.SanitizeFileName(gameID) + ".jpg"
}

// ReconcileCachedCovers resolves already-cached cover files on disk for every game.
func (m *MetadataService) ReconcileCachedCovers(games []domain.UnifiedGame) int {
	resolved := 0
	for i := range games {
		if m.tryRegisterExisting(&games[i]) {
			resolved++
		}
	}
	return resolved
}

func (m *MetadataService) tryRegisterExisting(game *domain.UnifiedGame) bool {
	if strings.TrimSpace(game.CoverPath) != "" && IsValidImageFile(game.CoverPath) {
		return true
	}
	cachePath := m.CachePathFor(game.Id)
	if IsValidImageFile(cachePath) {
		game.CoverPath = cachePath
		if m.DB != nil {
			_ = m.DB.UpdateCoverPath(game.Id, cachePath)
		}
		return true
	}
	return false
}

// EnsureCover resolves or downloads a cover for a single game (respecting HasCustomCover).
func (m *MetadataService) EnsureCover(ctx context.Context, game *domain.UnifiedGame) (string, error) {
	if m.tryRegisterExisting(game) {
		return game.CoverPath, nil
	}
	if game.HasCustomCover {
		return "", nil
	}

	cachePath := m.CachePathFor(game.Id)
	if local := FindLocalCover(game.InstallPath); local != "" {
		if err := NormalizeToCacheFile(local, cachePath); err == nil {
			m.commitCover(game, cachePath)
			return cachePath, nil
		}
	}

	deferLocalCatalog := game.Platform == domain.PlatformGamePass &&
		game.CatalogCoverUrl != "" &&
		!strings.HasPrefix(strings.ToLower(game.CatalogCoverUrl), "http")

	if !deferLocalCatalog && m.tryIngestLocalCatalogCover(game.CatalogCoverUrl, cachePath) {
		m.commitCover(game, cachePath)
		return cachePath, nil
	}

	var curSettings domain.AppSettings
	if m.Settings != nil {
		curSettings = m.Settings.Current()
	}

	for _, rawURL := range m.ResolveCoverURLs(ctx, *game, curSettings) {
		dlCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		err := m.Downloader.DownloadAndNormalize(dlCtx, rawURL, cachePath)
		cancel()
		if err == nil {
			m.commitCover(game, cachePath)
			return cachePath, nil
		}
	}

	if deferLocalCatalog && m.tryIngestLocalCatalogCover(game.CatalogCoverUrl, cachePath) {
		m.commitCover(game, cachePath)
		return cachePath, nil
	}

	return "", nil
}

// EnrichCovers downloads missing covers with strict bounded concurrency (max 2 workers)
// and releases transient image buffers back to the OS afterwards.
func (m *MetadataService) EnrichCovers(
	ctx context.Context,
	games []domain.UnifiedGame,
	maxCovers int,
	onProgress func(done, total int),
) int {
	if m.Settings != nil && m.Settings.Current().CoverQualityMode == domain.CoverQualityNone {
		return 0
	}

	m.ReconcileCachedCovers(games)

	var idxs []int
	for i := range games {
		if games[i].HasCustomCover || games[i].CoverPath != "" {
			continue
		}
		idxs = append(idxs, i)
		if maxCovers > 0 && len(idxs) >= maxCovers {
			break
		}
	}
	if len(idxs) == 0 {
		return 0
	}

	sem := make(chan struct{}, 2)
	var (
		wg         sync.WaitGroup
		mu         sync.Mutex
		completed  int
		downloaded int
	)

	for _, idx := range idxs {
		if ctx.Err() != nil {
			break
		}
		wg.Add(1)
		sem <- struct{}{}
		go func(gameIdx int) {
			defer wg.Done()
			defer func() { <-sem }()

			path, _ := m.EnsureCover(ctx, &games[gameIdx])

			mu.Lock()
			completed++
			if path != "" {
				downloaded++
			}
			curDone := completed
			mu.Unlock()

			if onProgress != nil {
				onProgress(curDone, len(idxs))
			}
		}(idx)
	}

	wg.Wait()
	debug.FreeOSMemory()
	return downloaded
}

func (m *MetadataService) ResolveCoverURLs(ctx context.Context, game domain.UnifiedGame, settings domain.AppSettings) []string {
	var urls []string
	seen := make(map[string]struct{})
	add := func(u string) {
		u = strings.TrimSpace(u)
		if u == "" || !strings.HasPrefix(strings.ToLower(u), "https://") {
			return
		}
		if _, ok := seen[u]; !ok {
			seen[u] = struct{}{}
			urls = append(urls, u)
		}
	}

	// 1. Catalog-provided cover URL (Steam CDN, Ubisoft CDN, Epic keyImages, Xbox Poster)
	add(game.CatalogCoverUrl)

	// 2. Platform-specific deterministic cover URLs
	switch game.Platform {
	case domain.PlatformSteam:
		if id := strings.TrimSpace(game.PlatformGameId); id != "" {
			add("https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/" + id + "/library_600x900.jpg")
			add("https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/" + id + "/library_600x900_2x.jpg")
			add("https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/" + id + "/header.jpg")
		}
	case domain.PlatformRiot:
		for _, u := range riot.GetCoverURLs(game.PlatformGameId, game.Title, game.LaunchSpec.Value) {
			add(u)
		}
	case domain.PlatformRockstar:
		for _, u := range rockstar.GetCoverURLs(game.PlatformGameId, game.Title) {
			add(u)
		}
	case domain.PlatformBattleNet:
		for _, u := range battlenet.GetCoverURLs(game.PlatformGameId, game.Title) {
			add(u)
		}
	}

	// 3. Optional user-configured metadata APIs (IGDB, SteamGridDB)
	if settings.IsIgdbConfigured() && m.IGDB != nil {
		add(m.IGDB.FindCoverURL(ctx, settings.IgdbClientId, settings.IgdbClientSecret, game.Title))
	}
	if settings.IsSteamGridDbConfigured() {
		add(SearchSteamGridDB(ctx, m.HTTP, settings.SteamGridDbApiKey, game.Title))
	}

	// 4. Free fallback sources (Steam Store search + Wikipedia) for non-Steam or missing covers
	if len(urls) == 0 {
		for _, u := range SearchSteamStoreCovers(ctx, m.HTTP, game.Title) {
			add(u)
		}
		add(SearchWikipediaCover(ctx, m.HTTP, game.Title))
	}

	return urls
}

func (m *MetadataService) tryIngestLocalCatalogCover(path, cachePath string) bool {
	if strings.TrimSpace(path) == "" || strings.HasPrefix(strings.ToLower(path), "http") {
		return false
	}
	if !IsValidImageFile(path) {
		return false
	}
	return NormalizeToCacheFile(path, cachePath) == nil
}

func (m *MetadataService) commitCover(game *domain.UnifiedGame, cachePath string) {
	game.CoverPath = cachePath
	if m.DB != nil {
		_ = m.DB.UpdateCoverPath(game.Id, cachePath)
	}
}

func (m *MetadataService) SetCustomCover(game *domain.UnifiedGame, sourceImagePath string) error {
	cachePath := m.CachePathFor(game.Id)
	if err := NormalizeToCacheFile(sourceImagePath, cachePath); err != nil {
		return err
	}
	game.CoverPath = cachePath
	game.HasCustomCover = true
	if m.DB != nil {
		_ = m.DB.UpdateCoverPath(game.Id, cachePath)
		_ = m.DB.SetCustomCover(game.Id, true)
	}
	return nil
}

func (m *MetadataService) ResetCustomCover(ctx context.Context, game *domain.UnifiedGame) (string, error) {
	game.HasCustomCover = false
	game.CoverPath = ""
	if m.DB != nil {
		_ = m.DB.SetCustomCover(game.Id, false)
		_ = m.DB.UpdateCoverPath(game.Id, "")
	}
	_ = os.Remove(m.CachePathFor(game.Id))
	return m.EnsureCover(ctx, game)
}
