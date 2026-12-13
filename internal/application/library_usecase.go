package application

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"github.com/Davidjc13/OpenGameHUB/internal/domain"
)

// LibraryDeps holds the segregated port dependencies required by LibraryUseCase.
type LibraryDeps struct {
	Games           GameRepository
	Settings        SettingsReader
	Covers          CoverService
	Scanners        []InstalledScanner
	CloudProviders  []CloudLibraryProvider
	Enrichers       []PostScanEnricher
	LaunchResolvers []LaunchTargetResolver
	Launcher        GameLauncher
	ProcessMonitor  ProcessMonitor
	Presence        PresenceClient
	Memory          MemoryMonitor
	IdleClosers     []IdleConnectionCloser
	Logger          Logger
	Now             func() time.Time
}

// LibraryUseCase orchestrates cached library reads, multi-platform scanning,
// deduplication, enrichment, persistence, covers, launching, session tracking,
// and post-sync memory release — depending solely on domain types and ports.
type LibraryUseCase struct {
	deps LibraryDeps
}

func NewLibraryUseCase(deps LibraryDeps) *LibraryUseCase {
	if deps.Now == nil {
		deps.Now = func() time.Time { return time.Now().UTC() }
	}
	return &LibraryUseCase{deps: deps}
}

func (u *LibraryUseCase) now() time.Time {
	if u.deps.Now != nil {
		return u.deps.Now().UTC()
	}
	return time.Now().UTC()
}

// LoadCachedGames loads persisted games, reconciles cached cover paths, and collapses
// any legacy same-platform duplicates.
func (u *LibraryUseCase) LoadCachedGames() ([]domain.UnifiedGame, error) {
	if u.deps.Games == nil {
		return nil, ErrNotConfigured
	}
	games, err := u.deps.Games.GetAllGames()
	if err != nil {
		return nil, err
	}
	if u.deps.Covers != nil {
		u.deps.Covers.ReconcileCachedCovers(games)
	}
	return domain.ConsolidatePlatformDuplicates(games), nil
}

// RefreshLibrary runs every registered InstalledScanner, CloudLibraryProvider, and PostScanEnricher,
// deduplicates and persists the merged library, and releases transient memory.
func (u *LibraryUseCase) RefreshLibrary(ctx context.Context) ([]domain.UnifiedGame, RefreshStats, error) {
	if u.deps.Games == nil {
		return nil, RefreshStats{}, ErrNotConfigured
	}
	if ctx == nil {
		ctx = context.Background()
	}

	started := time.Now()
	stats := RefreshStats{}

	existing, _ := u.deps.Games.GetAllGames()
	var scanned []domain.UnifiedGame
	failedCloud := make(map[domain.Platform]bool)

	// 0. Preserve user-added Custom games across scans
	for _, g := range existing {
		if g.Platform == domain.PlatformCustom {
			scanned = append(scanned, g)
		}
	}

	// 1. Run all installed scanners (each isolated so one failure never aborts sync)
	for _, scanner := range u.deps.Scanners {
		if scanner == nil {
			continue
		}
		found, err := scanner.ScanInstalled(ctx)
		if err != nil {
			stats.PlatformFailures = append(stats.PlatformFailures, fmt.Sprintf("%s-installed: %v", scanner.Platform().Slug(), err))
			u.logWarn("installed scanner %s failed: %v", scanner.Platform().Slug(), err)
			continue
		}
		scanned = append(scanned, found...)
	}

	// 2. Run all available cloud library providers
	curSettings := domain.DefaultAppSettings()
	if u.deps.Settings != nil {
		curSettings = u.deps.Settings.Current()
	}

	for _, provider := range u.deps.CloudProviders {
		if provider == nil || !provider.IsAvailable(curSettings) {
			continue
		}
		cloudGames, err := provider.FetchCloudGames(ctx, curSettings, scanned)
		if err != nil {
			failedCloud[provider.Platform()] = true
			stats.PlatformFailures = append(stats.PlatformFailures, fmt.Sprintf("%s-cloud: %v", provider.Platform().Slug(), err))
			u.logWarn("cloud provider %s failed: %v", provider.Platform().Slug(), err)
			continue
		}
		scanned = append(scanned, cloudGames...)
	}

	// 3. Preserve cached catalog entries for providers that failed during this refresh
	scanned = domain.PreserveCatalogEntriesForFailedProviders(scanned, existing, failedCloud)

	// 4. Filter Epic wrappers around native launchers and deduplicate
	scanned = domain.FilterEpicWrappers(scanned)
	merged := domain.Deduplicate(scanned)

	// 5. Run post-scan enrichers (e.g. Steam playtime merge, catalog cover URLs)
	for _, enricher := range u.deps.Enrichers {
		if enricher == nil {
			continue
		}
		merged = enricher.Enrich(ctx, curSettings, merged)
	}

	// 6. Persist merged library
	if len(merged) > 0 {
		if err := u.deps.Games.SyncScannedGames(merged); err != nil {
			return nil, stats, err
		}
	}

	// Preserve transient CatalogCoverUrl ONLY for games still missing a cached cover on disk
	coverURLByID := make(map[string]string)
	for _, g := range merged {
		if g.CoverPath == "" && g.CatalogCoverUrl != "" {
			coverURLByID[g.Id] = g.CatalogCoverUrl
		}
	}
	merged = nil
	scanned = nil
	existing = nil

	finalGames, err := u.deps.Games.GetAllGames()
	if err != nil {
		return nil, stats, err
	}
	for i := range finalGames {
		if finalGames[i].CoverPath == "" {
			if urlStr, ok := coverURLByID[finalGames[i].Id]; ok {
				finalGames[i].CatalogCoverUrl = urlStr
			}
		}
	}
	coverURLByID = nil

	u.ReleasePostSyncMemory()

	stats.TotalGames = len(finalGames)
	for _, g := range finalGames {
		if g.IsInstalled {
			stats.InstalledGames++
		} else {
			stats.CloudGames++
		}
	}
	stats.Duration = time.Since(started)
	return finalGames, stats, nil
}

// ReleasePostSyncMemory closes idle connection pools, shrinks repository page caches,
// returns unused heap pages to the OS, and trims the process working set.
func (u *LibraryUseCase) ReleasePostSyncMemory() {
	for _, closer := range u.deps.IdleClosers {
		if closer != nil {
			closer.CloseIdleConnections()
		}
	}
	if u.deps.Games != nil {
		u.deps.Games.ReleaseUnusedMemory()
	}
	if os.Getenv("OPENGAMEHUB_NO_POST_SYNC_IDLE") == "1" {
		return
	}
	runtime.GC()
	debug.FreeOSMemory()
	if os.Getenv("OPENGAMEHUB_NO_POST_SYNC_TRIM") != "1" && u.deps.Memory != nil {
		u.deps.Memory.TrimWorkingSet()
	}
}

func (u *LibraryUseCase) ToggleFavorite(gameID string, isFavorite bool) error {
	if u.deps.Games == nil {
		return ErrNotConfigured
	}
	if strings.TrimSpace(gameID) == "" {
		return ErrInvalidInput
	}
	return u.deps.Games.SetFavorite(gameID, isFavorite)
}

func (u *LibraryUseCase) EnsureCover(ctx context.Context, game *domain.UnifiedGame) (string, error) {
	if u.deps.Covers == nil || game == nil {
		return "", nil
	}
	return u.deps.Covers.EnsureCover(ctx, game)
}

func (u *LibraryUseCase) EnrichCovers(ctx context.Context, games []domain.UnifiedGame, maxCovers int, onProgress func(done, total int)) int {
	if u.deps.Covers == nil {
		return 0
	}
	return u.deps.Covers.EnrichCovers(ctx, games, maxCovers, onProgress)
}

func (u *LibraryUseCase) SetCustomCover(game *domain.UnifiedGame, sourceImagePath string) error {
	if u.deps.Covers == nil {
		return ErrNotConfigured
	}
	if game == nil || strings.TrimSpace(sourceImagePath) == "" {
		return ErrInvalidInput
	}
	return u.deps.Covers.SetCustomCover(game, sourceImagePath)
}

func (u *LibraryUseCase) ResetCustomCover(ctx context.Context, game *domain.UnifiedGame) (string, error) {
	if u.deps.Covers == nil {
		return "", ErrNotConfigured
	}
	if game == nil {
		return "", ErrInvalidInput
	}
	return u.deps.Covers.ResetCustomCover(ctx, game)
}

// LaunchAndRecord resolves any on-demand install launch targets, executes the launch,
// and records the launch timestamp in the repository.
func (u *LibraryUseCase) LaunchAndRecord(ctx context.Context, game domain.UnifiedGame) error {
	if u.deps.Launcher == nil {
		return ErrNotConfigured
	}
	if ctx == nil {
		ctx = context.Background()
	}

	if !game.IsInstalled {
		for _, resolver := range u.deps.LaunchResolvers {
			if resolver == nil || resolver.Platform() != game.Platform {
				continue
			}
			if spec, ok := resolver.ResolveLaunchTarget(ctx, game); ok && !spec.IsEmpty() {
				game.LaunchSpec = spec
				break
			}
		}
	}

	if err := u.deps.Launcher.Launch(game); err != nil {
		return err
	}
	if u.deps.Games != nil {
		_ = u.deps.Games.RecordLauncherLaunch(game.Id, u.now())
	}
	return nil
}

// TrackPlaySession monitors a running game session, updates Discord Rich Presence while active,
// and persists accumulated playtime minutes when the session finishes.
func (u *LibraryUseCase) TrackPlaySession(ctx context.Context, game domain.UnifiedGame) (PlaySessionResult, error) {
	if u.deps.ProcessMonitor == nil {
		return PlaySessionResult{}, nil
	}
	if ctx == nil {
		ctx = context.Background()
	}

	discordAppID := ""
	if u.deps.Settings != nil {
		discordAppID = strings.TrimSpace(u.deps.Settings.Current().DiscordApplicationId)
	}

	var (
		presenceOnce      sync.Once
		publishedPresence bool
	)
	onTick := func(_ int) {
		presenceOnce.Do(func() {
			if u.deps.Presence != nil && discordAppID != "" {
				u.deps.Presence.SetPlaying(game.Title, discordAppID)
				publishedPresence = true
			}
		})
	}

	dur, err := u.deps.ProcessMonitor.MonitorSession(ctx, game, onTick)
	if publishedPresence && u.deps.Presence != nil {
		u.deps.Presence.Clear()
	}
	if err != nil {
		return PlaySessionResult{}, err
	}

	mins := int(dur.Minutes())
	if mins < 0 {
		mins = 0
	}
	res := PlaySessionResult{
		ElapsedMinutes: mins,
		Duration:       dur,
	}
	if mins > 0 {
		now := u.now()
		res.LastPlayed = now
		if u.deps.Games != nil {
			if addErr := u.deps.Games.AddPlaytimeMinutes(game.Id, mins); addErr != nil {
				return res, addErr
			}
			_ = u.deps.Games.RecordLauncherLaunch(game.Id, now)
		}
	}
	return res, nil
}

// ClearDatabase removes all persisted games from local storage.
func (u *LibraryUseCase) ClearDatabase() error {
	if u.deps.Games == nil {
		return ErrNotConfigured
	}
	return u.deps.Games.ClearAllGames()
}

// ClearCoverCache deletes cached cover artwork files from disk.
func (u *LibraryUseCase) ClearCoverCache() error {
	if u.deps.Covers == nil {
		return ErrNotConfigured
	}
	return u.deps.Covers.ClearCache()
}

func (u *LibraryUseCase) logWarn(format string, args ...any) {
	if u.deps.Logger != nil {
		u.deps.Logger.Warnf(format, args...)
	}
}
