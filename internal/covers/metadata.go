package covers

import (
	"context"
	"net/http"
	"os"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Davidjc13/OpenGameHUB/internal/domain"
	"github.com/Davidjc13/OpenGameHUB/internal/providers/battlenet"
	"github.com/Davidjc13/OpenGameHUB/internal/providers/riot"
	"github.com/Davidjc13/OpenGameHUB/internal/providers/rockstar"
	"github.com/Davidjc13/OpenGameHUB/internal/providers/steam"
	"github.com/Davidjc13/OpenGameHUB/internal/storage"
)

// MetadataService mirrors C# MetadataService: reconciles existing disk covers,
// downloads missing covers across all platforms with bounded concurrency (max 2),
// and persists CoverPath updates to SQLite.
type MetadataService struct {
	DB                  *storage.GameDatabase
	Settings            *storage.SettingsService
	HTTP                *http.Client
	Downloader          *SafeDownloader
	IGDB                *IgdbClient
	CacheDir            string
	FindSteamLocalCover func(appID string) string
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

	// Level 0 (0 network): game install dir local cover, Steam appcache/librarycache, local catalog cover.
	if local := FindLocalCover(game.InstallPath); local != "" {
		if err := NormalizeToCacheFile(local, cachePath); err == nil {
			m.commitCover(game, cachePath)
			return cachePath, nil
		}
	}

	if game.Platform == domain.PlatformSteam && isNumericSteamAppID(game.PlatformGameId) {
		if localSteam := m.findSteamLocalCover(game.PlatformGameId); localSteam != "" {
			if err := NormalizeToCacheFile(localSteam, cachePath); err == nil {
				m.commitCover(game, cachePath)
				return cachePath, nil
			}
		}
	}

	deferLocalCatalog := game.Platform == domain.PlatformGamePass &&
		game.CatalogCoverUrl != "" &&
		!strings.HasPrefix(strings.ToLower(game.CatalogCoverUrl), "http")

	if !deferLocalCatalog && m.tryIngestLocalCatalogCover(game.CatalogCoverUrl, cachePath) {
		m.commitCover(game, cachePath)
		return cachePath, nil
	}

	tried := make(map[string]struct{})

	// Level 1 (fast deterministic CDN): CatalogCoverUrl + deterministic platform URLs.
	if m.tryDownloadURLs(ctx, m.deterministicCoverURLs(*game), tried, cachePath) {
		m.commitCover(game, cachePath)
		return cachePath, nil
	}

	// Level 2 (lazy fallbacks — ONLY queried when Level 0 & Level 1 all failed).
	httpClient := m.httpClient()

	// 2.1 Steam Store appdetails API (handles newer hash-based Steam CDN URLs).
	if game.Platform == domain.PlatformSteam && isNumericSteamAppID(game.PlatformGameId) {
		if m.tryDownloadURLs(ctx, steam.FetchStoreCoverURLs(ctx, httpClient, game.PlatformGameId), tried, cachePath) {
			m.commitCover(game, cachePath)
			return cachePath, nil
		}
	}

	// 2.2 Optional user-configured metadata APIs (IGDB, SteamGridDB).
	var curSettings domain.AppSettings
	if m.Settings != nil {
		curSettings = m.Settings.Current()
	}
	if curSettings.IsIgdbConfigured() && m.IGDB != nil {
		if u := m.IGDB.FindCoverURL(ctx, curSettings.IgdbClientId, curSettings.IgdbClientSecret, game.Title); u != "" {
			if m.tryDownloadURLs(ctx, []string{u}, tried, cachePath) {
				m.commitCover(game, cachePath)
				return cachePath, nil
			}
		}
	}
	if curSettings.IsSteamGridDbConfigured() {
		if u := SearchSteamGridDB(ctx, httpClient, curSettings.SteamGridDbApiKey, game.Title); u != "" {
			if m.tryDownloadURLs(ctx, []string{u}, tried, cachePath) {
				m.commitCover(game, cachePath)
				return cachePath, nil
			}
		}
	}

	// 2.3 Free search fallbacks (ALWAYS reachable on failure).
	if m.tryDownloadURLs(ctx, SearchSteamStoreCovers(ctx, httpClient, game.Title), tried, cachePath) {
		m.commitCover(game, cachePath)
		return cachePath, nil
	}
	if wikiURL := SearchWikipediaCover(ctx, httpClient, game.Title); wikiURL != "" {
		if m.tryDownloadURLs(ctx, []string{wikiURL}, tried, cachePath) {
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

func (m *MetadataService) deterministicCoverURLs(game domain.UnifiedGame) []string {
	var urls []string
	seen := make(map[string]struct{})
	add := func(raw string) {
		u := normalizeHTTPSURL(raw)
		if u == "" {
			return
		}
		key := strings.ToLower(u)
		if _, ok := seen[key]; !ok {
			seen[key] = struct{}{}
			urls = append(urls, u)
		}
	}

	// 1. Catalog-provided cover URL (Steam CDN, Ubisoft CDN, Epic keyImages, Xbox Poster)
	add(game.CatalogCoverUrl)

	// 2. Platform-specific deterministic cover URLs
	switch game.Platform {
	case domain.PlatformSteam:
		if id := strings.TrimSpace(game.PlatformGameId); isNumericSteamAppID(id) {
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

	return urls
}

func (m *MetadataService) ResolveCoverURLs(ctx context.Context, game domain.UnifiedGame, settings domain.AppSettings) []string {
	var urls []string
	seen := make(map[string]struct{})
	add := func(raw string) {
		u := normalizeHTTPSURL(raw)
		if u == "" {
			return
		}
		key := strings.ToLower(u)
		if _, ok := seen[key]; !ok {
			seen[key] = struct{}{}
			urls = append(urls, u)
		}
	}

	// 1. Fast deterministic URLs
	for _, u := range m.deterministicCoverURLs(game) {
		add(u)
	}

	httpClient := m.httpClient()

	// 2. Steam Store appdetails API fallback
	if game.Platform == domain.PlatformSteam && isNumericSteamAppID(game.PlatformGameId) {
		for _, u := range steam.FetchStoreCoverURLs(ctx, httpClient, game.PlatformGameId) {
			add(u)
		}
	}

	// 3. Optional user-configured metadata APIs (IGDB, SteamGridDB)
	if settings.IsIgdbConfigured() && m.IGDB != nil {
		add(m.IGDB.FindCoverURL(ctx, settings.IgdbClientId, settings.IgdbClientSecret, game.Title))
	}
	if settings.IsSteamGridDbConfigured() {
		add(SearchSteamGridDB(ctx, httpClient, settings.SteamGridDbApiKey, game.Title))
	}

	// 4. Free fallback sources (Steam Store search + Wikipedia) — always included.
	for _, u := range SearchSteamStoreCovers(ctx, httpClient, game.Title) {
		add(u)
	}
	add(SearchWikipediaCover(ctx, httpClient, game.Title))

	return urls
}

func (m *MetadataService) tryDownloadURLs(ctx context.Context, urls []string, tried map[string]struct{}, cachePath string) bool {
	if m.Downloader == nil {
		return false
	}
	for _, rawURL := range urls {
		if ctx.Err() != nil {
			return false
		}
		u := normalizeHTTPSURL(rawURL)
		if u == "" {
			continue
		}
		key := strings.ToLower(u)
		if _, seen := tried[key]; seen {
			continue
		}
		tried[key] = struct{}{}

		dlCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		err := m.Downloader.DownloadAndNormalize(dlCtx, u, cachePath)
		cancel()
		if err == nil {
			return true
		}
	}
	return false
}

func (m *MetadataService) findSteamLocalCover(appID string) string {
	if m.FindSteamLocalCover != nil {
		return m.FindSteamLocalCover(appID)
	}
	return steam.FindLocalCachedCoverDefault(appID)
}

func (m *MetadataService) httpClient() *http.Client {
	if m.HTTP != nil {
		return m.HTTP
	}
	if m.Downloader != nil && m.Downloader.Client != nil {
		return m.Downloader.Client
	}
	return &http.Client{Timeout: 8 * time.Second}
}

func normalizeHTTPSURL(raw string) string {
	u := strings.TrimSpace(raw)
	if u == "" {
		return ""
	}
	lower := strings.ToLower(u)
	if strings.HasPrefix(lower, "http://") {
		u = "https://" + u[len("http://"):]
	} else if !strings.HasPrefix(lower, "https://") {
		return ""
	}
	return u
}

func isNumericSteamAppID(appID string) bool {
	id := strings.TrimSpace(appID)
	if id == "" {
		return false
	}
	for i := 0; i < len(id); i++ {
		if id[i] < '0' || id[i] > '9' {
			return false
		}
	}
	n, err := strconv.Atoi(id)
	return err == nil && n > 0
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
