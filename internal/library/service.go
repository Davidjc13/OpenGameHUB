package library

import (
	"context"
	"net/http"
	"os"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"time"

	"github.com/Davidjc13/OpenGameHUB/internal/covers"
	"github.com/Davidjc13/OpenGameHUB/internal/domain"
	"github.com/Davidjc13/OpenGameHUB/internal/providers/battlenet"
	"github.com/Davidjc13/OpenGameHUB/internal/providers/ea"
	"github.com/Davidjc13/OpenGameHUB/internal/providers/epic"
	"github.com/Davidjc13/OpenGameHUB/internal/providers/gog"
	"github.com/Davidjc13/OpenGameHUB/internal/providers/riot"
	"github.com/Davidjc13/OpenGameHUB/internal/providers/rockstar"
	"github.com/Davidjc13/OpenGameHUB/internal/providers/steam"
	"github.com/Davidjc13/OpenGameHUB/internal/providers/ubisoft"
	"github.com/Davidjc13/OpenGameHUB/internal/providers/xbox"
	"github.com/Davidjc13/OpenGameHUB/internal/storage"
	"github.com/Davidjc13/OpenGameHUB/internal/winapi"
)

// Service orchestrates cached library reads, all 9 platform providers (100% native Go scanners),
// deduplication, cover URL enrichment, persistence, and post-sync memory release.
type Service struct {
	DB        *storage.GameDatabase
	Settings  *storage.SettingsService
	EpicCloud *epic.CloudClient
	XboxCloud *xbox.CloudClient
	Metadata  *covers.MetadataService
}

type RefreshStats struct {
	TotalGames       int
	InstalledGames   int
	CloudGames       int
	Duration         time.Duration
	PlatformFailures []string
}

func NewService(db *storage.GameDatabase, settings *storage.SettingsService) *Service {
	return &Service{
		DB:        db,
		Settings:  settings,
		EpicCloud: epic.NewCloudClient(),
		XboxCloud: xbox.NewCloudClient(),
		Metadata:  covers.NewMetadataService(db, settings),
	}
}

func (s *Service) LoadCachedGames() ([]domain.UnifiedGame, error) {
	games, err := s.DB.GetAllGames()
	if err != nil {
		return nil, err
	}
	if s.Metadata != nil {
		s.Metadata.ReconcileCachedCovers(games)
	}
	games = ConsolidatePlatformDuplicates(games)
	return games, nil
}

func (s *Service) EnsureCover(ctx context.Context, game *domain.UnifiedGame) (string, error) {
	if s.Metadata == nil {
		return "", nil
	}
	return s.Metadata.EnsureCover(ctx, game)
}

func (s *Service) EnrichCovers(ctx context.Context, games []domain.UnifiedGame, maxCovers int, onProgress func(done, total int)) int {
	if s.Metadata == nil {
		return 0
	}
	return s.Metadata.EnrichCovers(ctx, games, maxCovers, onProgress)
}

func (s *Service) SetCustomCover(game *domain.UnifiedGame, sourceImagePath string) error {
	if s.Metadata == nil {
		return nil
	}
	return s.Metadata.SetCustomCover(game, sourceImagePath)
}

func (s *Service) ResetCustomCover(ctx context.Context, game *domain.UnifiedGame) (string, error) {
	if s.Metadata == nil {
		return "", nil
	}
	return s.Metadata.ResetCustomCover(ctx, game)
}

func (s *Service) ToggleFavorite(gameID string, isFavorite bool) error {
	return s.DB.SetFavorite(gameID, isFavorite)
}

func (s *Service) LaunchAndRecord(game domain.UnifiedGame) error {
	if err := LaunchGame(game); err != nil {
		return err
	}
	_ = s.DB.RecordLauncherLaunch(game.Id, time.Now().UTC())
	return nil
}

func (s *Service) RefreshLibrary(ctx context.Context) ([]domain.UnifiedGame, RefreshStats, error) {
	started := time.Now()
	stats := RefreshStats{}

	existing, _ := s.DB.GetAllGames()
	var scanned []domain.UnifiedGame
	failedCloud := make(map[domain.Platform]bool)

	// 0. Preserve user-added Custom games across scans
	for _, g := range existing {
		if g.Platform == domain.PlatformCustom {
			scanned = append(scanned, g)
		}
	}

	// 1. Native Go installed scanners across all 9 platforms
	scanned = append(scanned, steam.ScanInstalled()...)
	scanned = append(scanned, epic.ScanInstalledManifests()...)
	scanned = append(scanned, ea.ScanInstalled()...)
	scanned = append(scanned, battlenet.ScanInstalledFromRegistry()...)
	scanned = append(scanned, ubisoft.ScanInstalled()...)
	scanned = append(scanned, riot.ScanInstalled()...)
	scanned = append(scanned, rockstar.ScanInstalled()...)
	scanned = append(scanned, xbox.ScanInstalled()...)

	gogDB := gog.DefaultDatabasePath()
	gogClient := gog.FindGalaxyClientExecutable()
	if gogInstalled, err := gog.ScanInstalledFromDB(gogDB, gogClient); err == nil {
		scanned = append(scanned, gogInstalled...)
	}

	// 3. Cloud providers (all 9 platforms — each isolated so one failure never aborts sync)
	curSettings := s.Settings.Current()

	// 3.1 Steam cloud (Web API if configured, otherwise local VDF account/library)
	var ownedSteam []steam.OwnedGame
	if curSettings.IsSteamApiConfigured() {
		if owned, err := steam.FetchOwnedGames(ctx, curSettings.SteamApiKey, curSettings.SteamId); err == nil {
			ownedSteam = owned
			scanned = appendSteamOwnedGames(scanned, owned)
		} else {
			failedCloud[domain.PlatformSteam] = true
			stats.PlatformFailures = append(stats.PlatformFailures, "steam-cloud: "+err.Error())
		}
	} else {
		scanned = appendSteamLocalOwnedApps(scanned, steam.ReadLocalOwnedApps(""))
	}

	// 3.2 Epic cloud (native Go OAuth2 + Assets + Bulk Catalog client with DPAPI tokens)
	if s.EpicCloud != nil && s.EpicCloud.IsAuthenticated() {
		if epicCloud, err := s.EpicCloud.ListCloudGames(ctx, scanned); err == nil {
			scanned = append(scanned, epicCloud...)
		} else {
			failedCloud[domain.PlatformEpic] = true
			stats.PlatformFailures = append(stats.PlatformFailures, "epic-cloud: "+err.Error())
		}
	}

	// 3.3 GOG cloud (galaxy-2.0.db)
	if gogCloud, err := gog.ScanCloudFromDB(gogDB); err == nil {
		scanned = append(scanned, gogCloud...)
	} else {
		failedCloud[domain.PlatformGog] = true
		stats.PlatformFailures = append(stats.PlatformFailures, "gog-cloud: "+err.Error())
	}

	// 3.4 Ubisoft cloud (configurations protobuf + YAML)
	if ubiCloud, err := ubisoft.ScanCloudGames(scanned); err == nil {
		scanned = append(scanned, ubiCloud...)
	} else {
		failedCloud[domain.PlatformUbisoft] = true
		stats.PlatformFailures = append(stats.PlatformFailures, "ubisoft-cloud: "+err.Error())
	}

	// 3.5 EA cloud (native Go SHA3-256/AES-256-CBC InstallInfo decrypt + EA log fallback)
	if eaCloud, err := ea.ScanCloudGames(scanned); err == nil {
		scanned = append(scanned, eaCloud...)
	} else {
		failedCloud[domain.PlatformEa] = true
		stats.PlatformFailures = append(stats.PlatformFailures, "ea-cloud: "+err.Error())
	}

	// 3.6 Riot cloud (known products + ProgramData Metadata)
	scanned = append(scanned, riot.ScanCloudGames(scanned)...)

	// 3.7 Rockstar cloud (AES titles.dat)
	scanned = append(scanned, rockstar.ScanCloudGames(scanned)...)

	// 3.8 Battle.net cloud (product.db protobuf + account cache)
	scanned = append(scanned, battlenet.ScanCloudGames(scanned)...)

	// 3.9 Xbox / Game Pass cloud (SIGL + DisplayCatalog + DPAPI tokens)
	if s.XboxCloud != nil && s.XboxCloud.IsAuthenticated() {
		if xboxCloud, err := s.XboxCloud.ScanCloudGames(ctx, scanned); err == nil {
			scanned = append(scanned, xboxCloud...)
		} else {
			failedCloud[domain.PlatformGamePass] = true
			stats.PlatformFailures = append(stats.PlatformFailures, "xbox-cloud: "+err.Error())
		}
	}

	// 4. Preserve cached cloud entries for providers that failed during this refresh
	scanned = PreserveCatalogEntriesForFailedProviders(scanned, existing, failedCloud)

	// 5. Filter Epic wrappers, deduplicate, enrich Steam playtime & platform catalog cover URLs
	scanned = FilterEpicWrappers(scanned)
	merged := Deduplicate(scanned)
	if len(ownedSteam) > 0 {
		playtimeByApp := make(map[string]steam.OwnedGame, len(ownedSteam))
		for _, o := range ownedSteam {
			playtimeByApp[strconv.Itoa(o.AppID)] = o
		}
		for i := range merged {
			if merged[i].Platform == domain.PlatformSteam {
				if o, ok := playtimeByApp[strings.TrimSpace(merged[i].PlatformGameId)]; ok {
					var lp *time.Time
					if o.RtimeLastPlayed > 0 {
						t := time.Unix(o.RtimeLastPlayed, 0).UTC()
						lp = &t
					}
					mergeSteamCloudStats(&merged[i], o.PlaytimeForever, lp)
				}
			}
		}
	}

	// Enrich catalog cover URLs across platforms (used by MetadataService in Block 1D)
	for i := range merged {
		if merged[i].Platform == domain.PlatformSteam && merged[i].CatalogCoverUrl == "" && merged[i].PlatformGameId != "" {
			merged[i].CatalogCoverUrl = steam.SteamCoverURL(merged[i].PlatformGameId)
		}
	}
	ubisoft.EnrichCatalogCoverURLs(merged)
	riot.EnrichCatalogCoverURLs(merged)
	rockstar.EnrichCatalogCoverURLs(merged)
	battlenet.EnrichCatalogCoverURLs(merged)

	// 6. Persist to SQLite and aggressively release transient memory back to OS
	if len(merged) > 0 {
		if err := s.DB.SyncScannedGames(merged, NormalizeTitle); err != nil {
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
	ownedSteam = nil

	finalGames, err := s.DB.GetAllGames()
	if err != nil {
		return nil, stats, err
	}
	for i := range finalGames {
		if finalGames[i].CoverPath == "" {
			if u, ok := coverURLByID[finalGames[i].Id]; ok {
				finalGames[i].CatalogCoverUrl = u
			}
		}
	}
	coverURLByID = nil

	s.ReleasePostSyncMemory()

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

// ReleasePostSyncMemory closes idle HTTP/TLS pools, shrinks SQLite page cache,
// forces Go GC + OS memory return, and trims the Windows working set.
func (s *Service) ReleasePostSyncMemory() {
	if s.EpicCloud != nil && s.EpicCloud.HTTP != nil {
		s.EpicCloud.HTTP.CloseIdleConnections()
	}
	if s.XboxCloud != nil && s.XboxCloud.HTTP != nil {
		s.XboxCloud.HTTP.CloseIdleConnections()
	}
	if s.Metadata != nil && s.Metadata.HTTP != nil {
		s.Metadata.HTTP.CloseIdleConnections()
	}
	if tr, ok := http.DefaultTransport.(*http.Transport); ok {
		tr.CloseIdleConnections()
	}
	if s.DB != nil {
		s.DB.ReleaseUnusedMemory()
	}
	if os.Getenv("OPENGAMEHUB_NO_POST_SYNC_IDLE") == "1" {
		return
	}
	runtime.GC()
	debug.FreeOSMemory()
	if os.Getenv("OPENGAMEHUB_NO_POST_SYNC_TRIM") != "1" {
		winapi.TrimWorkingSet()
	}
}

func indexInstalledSteamByAppID(games []domain.UnifiedGame) map[string][]int {
	installed := make(map[string][]int)
	for i := range games {
		if games[i].Platform == domain.PlatformSteam && games[i].IsInstalled {
			if appID := strings.ToLower(strings.TrimSpace(games[i].PlatformGameId)); appID != "" {
				installed[appID] = append(installed[appID], i)
			}
		}
	}
	return installed
}

func mergeSteamCloudStats(dst *domain.UnifiedGame, playtimeMinutes int, lastPlayed *time.Time) {
	if playtimeMinutes > dst.PlaytimeMinutes {
		dst.PlaytimeMinutes = playtimeMinutes
	}
	if lastPlayed != nil && (dst.LastPlayed == nil || lastPlayed.After(*dst.LastPlayed)) {
		lp := *lastPlayed
		dst.LastPlayed = &lp
	}
}

func appendSteamOwnedGames(scanned []domain.UnifiedGame, owned []steam.OwnedGame) []domain.UnifiedGame {
	installedByAppID := indexInstalledSteamByAppID(scanned)
	for _, o := range owned {
		appID := strconv.Itoa(o.AppID)
		var lp *time.Time
		if o.RtimeLastPlayed > 0 {
			t := time.Unix(o.RtimeLastPlayed, 0).UTC()
			lp = &t
		}
		if idxs, ok := installedByAppID[strings.ToLower(appID)]; ok {
			for _, idx := range idxs {
				mergeSteamCloudStats(&scanned[idx], o.PlaytimeForever, lp)
			}
			continue
		}
		g := domain.UnifiedGame{
			Id:              "steam:" + appID,
			Platform:        domain.PlatformSteam,
			PlatformGameId:  appID,
			Title:           o.Name,
			IsInstalled:     false,
			PlaytimeMinutes: o.PlaytimeForever,
			LastPlayed:      lp,
			CatalogCoverUrl: steam.SteamCoverURL(appID),
			LaunchSpec:      domain.ProtocolLaunch("steam://install/" + appID),
		}
		if !IsExcluded(g) {
			scanned = append(scanned, g)
		}
	}
	return scanned
}

func appendSteamLocalOwnedApps(scanned []domain.UnifiedGame, localApps []steam.LocalAppEntry) []domain.UnifiedGame {
	installedByAppID := indexInstalledSteamByAppID(scanned)
	for _, localApp := range localApps {
		appID := strconv.Itoa(localApp.AppID)
		if idxs, ok := installedByAppID[strings.ToLower(appID)]; ok {
			for _, idx := range idxs {
				mergeSteamCloudStats(&scanned[idx], localApp.PlaytimeMinutes, localApp.LastPlayed)
			}
			continue
		}
		g := domain.UnifiedGame{
			Id:              "steam:" + appID,
			Platform:        domain.PlatformSteam,
			PlatformGameId:  appID,
			Title:           "Steam App " + appID,
			IsInstalled:     false,
			PlaytimeMinutes: localApp.PlaytimeMinutes,
			LastPlayed:      localApp.LastPlayed,
			CatalogCoverUrl: steam.SteamCoverURL(appID),
			LaunchSpec:      domain.ProtocolLaunch("steam://install/" + appID),
		}
		if !IsExcluded(g) {
			scanned = append(scanned, g)
		}
	}
	return scanned
}
