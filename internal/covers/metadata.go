package covers

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Davidjc13/OpenGameHUB/internal/application"
	"github.com/Davidjc13/OpenGameHUB/internal/domain"
)

// MultiURLCoverSource is an optional extension of application.CoverSource for sources
// that provide multiple ordered fallback URLs or local file paths.
type MultiURLCoverSource interface {
	application.CoverSource
	ResolveAll(ctx context.Context, game domain.UnifiedGame, settings domain.AppSettings) ([]string, error)
}

// CoverPathUpdater is the minimal persistence interface accepted by NewMetadataService
// so both application.CoverPathStore implementations and legacy database callers compile cleanly.
type CoverPathUpdater interface {
	UpdateCoverPath(gameID, coverPath string) error
}

type legacyCustomCoverStore interface {
	CoverPathUpdater
	SetCustomCover(gameID string, hasCustom bool) error
}

type legacyCoverStoreAdapter struct {
	db legacyCustomCoverStore
}

func (a legacyCoverStoreAdapter) UpdateCoverPath(gameID, coverPath string) error {
	return a.db.UpdateCoverPath(gameID, coverPath)
}

func (a legacyCoverStoreAdapter) SetCustomCover(gameID, coverPath string) error {
	if err := a.db.UpdateCoverPath(gameID, coverPath); err != nil {
		return err
	}
	return a.db.SetCustomCover(gameID, true)
}

func (a legacyCoverStoreAdapter) ResetCustomCover(gameID string) error {
	if err := a.db.SetCustomCover(gameID, false); err != nil {
		return err
	}
	return a.db.UpdateCoverPath(gameID, "")
}

type updateOnlyCoverStoreAdapter struct {
	db CoverPathUpdater
}

func (a updateOnlyCoverStoreAdapter) UpdateCoverPath(gameID, coverPath string) error {
	return a.db.UpdateCoverPath(gameID, coverPath)
}

func (a updateOnlyCoverStoreAdapter) SetCustomCover(gameID, coverPath string) error {
	return a.db.UpdateCoverPath(gameID, coverPath)
}

func (a updateOnlyCoverStoreAdapter) ResetCustomCover(gameID string) error {
	return a.db.UpdateCoverPath(gameID, "")
}

func adaptCoverPathStore(store CoverPathUpdater) application.CoverPathStore {
	if store == nil {
		return nil
	}
	if cps, ok := store.(application.CoverPathStore); ok {
		return cps
	}
	if leg, ok := store.(legacyCustomCoverStore); ok {
		return legacyCoverStoreAdapter{db: leg}
	}
	return updateOnlyCoverStoreAdapter{db: store}
}

// MetadataService reconciles existing disk covers, resolves and downloads missing covers
// via injected application.CoverSource adapters with bounded concurrency (max 2),
// and persists CoverPath updates through application.CoverPathStore.
type MetadataService struct {
	Store               application.CoverPathStore
	Settings            application.SettingsReader
	Sources             []application.CoverSource
	HTTP                *http.Client
	Downloader          *SafeDownloader
	IGDB                *IgdbClient
	CacheDir            string
	FindSteamLocalCover func(appID string) string
}

// NewMetadataService constructs a MetadataService with default cover cache directory
// and no pre-wired platform sources (callers may attach Sources or use NewMetadataServiceWithSources).
func NewMetadataService(store CoverPathUpdater, settings application.SettingsReader) *MetadataService {
	return NewMetadataServiceWithSources(adaptCoverPathStore(store), settings, defaultCoversDir())
}

// NewMetadataServiceWithSources constructs a MetadataService for the Composition Root with
// explicit CoverPathStore, SettingsReader, cache directory, and platform CoverSource adapters.
func NewMetadataServiceWithSources(
	store application.CoverPathStore,
	settings application.SettingsReader,
	cacheDir string,
	sources ...application.CoverSource,
) *MetadataService {
	if strings.TrimSpace(cacheDir) == "" {
		cacheDir = defaultCoversDir()
	}
	client := &http.Client{Timeout: 8 * time.Second}
	return &MetadataService{
		Store:      store,
		Settings:   settings,
		Sources:    append([]application.CoverSource(nil), sources...),
		HTTP:       client,
		Downloader: NewSafeDownloader(client),
		IGDB:       &IgdbClient{HTTP: client},
		CacheDir:   cacheDir,
	}
}

func (m *MetadataService) cacheDir() string {
	if strings.TrimSpace(m.CacheDir) != "" {
		return m.CacheDir
	}
	return defaultCoversDir()
}

func (m *MetadataService) CachePathFor(gameID string) string {
	return filepath.Join(m.cacheDir(), sanitizeFileName(gameID)+".jpg")
}

// ClearCache removes all cached cover artwork files from the cover cache directory.
func (m *MetadataService) ClearCache() error {
	dir := m.cacheDir()
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	var firstErr error
	for _, entry := range entries {
		if rmErr := os.RemoveAll(filepath.Join(dir, entry.Name())); rmErr != nil && !errors.Is(rmErr, os.ErrNotExist) && firstErr == nil {
			firstErr = rmErr
		}
	}
	return firstErr
}

// CloseIdleConnections releases idle HTTP/TLS connections owned by MetadataService.
func (m *MetadataService) CloseIdleConnections() {
	if m == nil {
		return
	}
	if m.HTTP != nil {
		m.HTTP.CloseIdleConnections()
	}
	if m.Downloader != nil && m.Downloader.Client != nil && m.Downloader.Client != m.HTTP {
		m.Downloader.Client.CloseIdleConnections()
	}
	if m.IGDB != nil && m.IGDB.HTTP != nil && m.IGDB.HTTP != m.HTTP {
		m.IGDB.HTTP.CloseIdleConnections()
	}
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
	if game == nil {
		return false
	}
	if strings.TrimSpace(game.CoverPath) != "" && IsValidImageFile(game.CoverPath) {
		return true
	}
	cachePath := m.CachePathFor(game.Id)
	if IsValidImageFile(cachePath) {
		game.CoverPath = cachePath
		if m.Store != nil {
			_ = m.Store.UpdateCoverPath(game.Id, cachePath)
		}
		return true
	}
	return false
}

// EnsureCover resolves or downloads a cover for a single game (respecting HasCustomCover).
func (m *MetadataService) EnsureCover(ctx context.Context, game *domain.UnifiedGame) (string, error) {
	if game == nil {
		return "", nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if m.tryRegisterExisting(game) {
		return game.CoverPath, nil
	}
	if game.HasCustomCover {
		return "", nil
	}

	cachePath := m.CachePathFor(game.Id)

	// Level 0 (0 network): game install dir local cover, optional Steam local cover hook, local catalog cover.
	if local := FindLocalCover(game.InstallPath); local != "" {
		if err := NormalizeToCacheFile(local, cachePath); err == nil {
			m.commitCover(game, cachePath)
			return cachePath, nil
		}
	}

	if m.FindSteamLocalCover != nil && game.Platform == domain.PlatformSteam && isNumericSteamAppID(game.PlatformGameId) {
		if localSteam := m.FindSteamLocalCover(game.PlatformGameId); localSteam != "" {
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

	var curSettings domain.AppSettings
	if m.Settings != nil {
		curSettings = m.Settings.Current()
	}

	tried := make(map[string]struct{})

	// Level 1 (extensible OCP sources supplied by Composition Root): local caches, catalog URLs, platform CDNs/APIs.
	for _, src := range m.Sources {
		if src == nil || ctx.Err() != nil {
			continue
		}
		candidates := resolveSourceCandidates(ctx, src, *game, curSettings)
		for _, cand := range candidates {
			if ctx.Err() != nil {
				return "", nil
			}
			cand = strings.TrimSpace(cand)
			if cand == "" {
				continue
			}
			if isHTTPURL(cand) {
				if m.tryDownloadURLs(ctx, []string{cand}, tried, cachePath) {
					m.commitCover(game, cachePath)
					return cachePath, nil
				}
			} else if m.tryIngestLocalCatalogCover(cand, cachePath) {
				m.commitCover(game, cachePath)
				return cachePath, nil
			}
		}
	}

	// Fallback to CatalogCoverUrl if not already attempted by an injected source.
	if isHTTPURL(game.CatalogCoverUrl) {
		if m.tryDownloadURLs(ctx, []string{game.CatalogCoverUrl}, tried, cachePath) {
			m.commitCover(game, cachePath)
			return cachePath, nil
		}
	}

	httpClient := m.httpClient()

	// Legacy Steam CDN + Store appdetails fallback when no platform CoverSources were injected.
	if len(m.Sources) == 0 && game.Platform == domain.PlatformSteam && isNumericSteamAppID(game.PlatformGameId) {
		if m.tryDownloadURLs(ctx, steamDeterministicURLs(game.PlatformGameId), tried, cachePath) {
			m.commitCover(game, cachePath)
			return cachePath, nil
		}
		if m.tryDownloadURLs(ctx, fetchSteamStoreAppDetailsCoverURLs(ctx, httpClient, game.PlatformGameId), tried, cachePath) {
			m.commitCover(game, cachePath)
			return cachePath, nil
		}
	}

	// Level 2: optional user-configured metadata APIs (IGDB, SteamGridDB).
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

	// Level 3: free search fallbacks (Steam Store search + Wikipedia).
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

// ResolveCoverURLs collects candidate HTTPS cover URLs across injected Sources, CatalogCoverUrl,
// user-configured APIs (IGDB, SteamGridDB), and free search fallbacks.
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

	add(game.CatalogCoverUrl)

	for _, src := range m.Sources {
		if src == nil {
			continue
		}
		for _, cand := range resolveSourceCandidates(ctx, src, game, settings) {
			add(cand)
		}
	}

	httpClient := m.httpClient()

	if len(m.Sources) == 0 && game.Platform == domain.PlatformSteam && isNumericSteamAppID(game.PlatformGameId) {
		for _, u := range steamDeterministicURLs(game.PlatformGameId) {
			add(u)
		}
		for _, u := range fetchSteamStoreAppDetailsCoverURLs(ctx, httpClient, game.PlatformGameId) {
			add(u)
		}
	}

	if settings.IsIgdbConfigured() && m.IGDB != nil {
		add(m.IGDB.FindCoverURL(ctx, settings.IgdbClientId, settings.IgdbClientSecret, game.Title))
	}
	if settings.IsSteamGridDbConfigured() {
		add(SearchSteamGridDB(ctx, httpClient, settings.SteamGridDbApiKey, game.Title))
	}

	for _, u := range SearchSteamStoreCovers(ctx, httpClient, game.Title) {
		add(u)
	}
	add(SearchWikipediaCover(ctx, httpClient, game.Title))

	return urls
}

func resolveSourceCandidates(ctx context.Context, src application.CoverSource, game domain.UnifiedGame, settings domain.AppSettings) []string {
	if multi, ok := src.(MultiURLCoverSource); ok {
		cands, err := multi.ResolveAll(ctx, game, settings)
		if err != nil {
			return nil
		}
		return cands
	}
	cand, err := src.Resolve(ctx, game, settings)
	if err != nil || strings.TrimSpace(cand) == "" {
		return nil
	}
	return []string{cand}
}

func steamDeterministicURLs(appID string) []string {
	id := strings.TrimSpace(appID)
	if !isNumericSteamAppID(id) {
		return nil
	}
	return []string{
		"https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/" + id + "/library_600x900.jpg",
		"https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/" + id + "/library_600x900_2x.jpg",
		"https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/" + id + "/header.jpg",
	}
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

func (m *MetadataService) httpClient() *http.Client {
	if m.HTTP != nil {
		return m.HTTP
	}
	if m.Downloader != nil && m.Downloader.Client != nil {
		return m.Downloader.Client
	}
	return &http.Client{Timeout: 8 * time.Second}
}

func isHTTPURL(raw string) bool {
	lower := strings.ToLower(strings.TrimSpace(raw))
	return strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://")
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
	if strings.TrimSpace(path) == "" || isHTTPURL(path) {
		return false
	}
	if !IsValidImageFile(path) {
		return false
	}
	return NormalizeToCacheFile(path, cachePath) == nil
}

func (m *MetadataService) commitCover(game *domain.UnifiedGame, cachePath string) {
	game.CoverPath = cachePath
	if m.Store != nil {
		_ = m.Store.UpdateCoverPath(game.Id, cachePath)
	}
}

func (m *MetadataService) SetCustomCover(game *domain.UnifiedGame, sourceImagePath string) error {
	if game == nil {
		return application.ErrInvalidInput
	}
	cachePath := m.CachePathFor(game.Id)
	if err := NormalizeToCacheFile(sourceImagePath, cachePath); err != nil {
		return err
	}
	game.CoverPath = cachePath
	game.HasCustomCover = true
	if m.Store != nil {
		_ = m.Store.SetCustomCover(game.Id, cachePath)
	}
	return nil
}

func (m *MetadataService) ResetCustomCover(ctx context.Context, game *domain.UnifiedGame) (string, error) {
	if game == nil {
		return "", application.ErrInvalidInput
	}
	game.HasCustomCover = false
	game.CoverPath = ""
	if m.Store != nil {
		_ = m.Store.ResetCustomCover(game.Id)
	}
	_ = os.Remove(m.CachePathFor(game.Id))
	return m.EnsureCover(ctx, game)
}

func defaultCoversDir() string {
	base := os.Getenv("LOCALAPPDATA")
	if strings.TrimSpace(base) == "" {
		home, _ := os.UserHomeDir()
		base = filepath.Join(home, "AppData", "Local")
	}
	return filepath.Join(base, "OpenGameHUB", "covers")
}

func sanitizeFileName(value string) string {
	var b strings.Builder
	b.Grow(len(value))
	for _, r := range value {
		if r < 32 || strings.ContainsRune(`<>:"/\|?*`, r) {
			b.WriteByte('_')
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

var (
	_ application.CoverService         = (*MetadataService)(nil)
	_ application.IdleConnectionCloser = (*MetadataService)(nil)
)
