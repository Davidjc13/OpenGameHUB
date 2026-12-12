package library

import (
	"context"
	"runtime/debug"
	"strconv"
	"time"

	"github.com/Davidjc13/OpenGameHUB/internal/bridge"
	"github.com/Davidjc13/OpenGameHUB/internal/domain"
	"github.com/Davidjc13/OpenGameHUB/internal/providers/epic"
	"github.com/Davidjc13/OpenGameHUB/internal/providers/gog"
	"github.com/Davidjc13/OpenGameHUB/internal/providers/steam"
	"github.com/Davidjc13/OpenGameHUB/internal/providers/xbox"
	"github.com/Davidjc13/OpenGameHUB/internal/storage"
)

// Service orchestrates cached library reads, multi-source refreshes (native Go + ephemeral C# bridge),
// deduplication, persistence, and post-sync memory release.
type Service struct {
	DB        *storage.GameDatabase
	Settings  *storage.SettingsService
	Bridge    *bridge.Client
	Legendary *epic.LegendaryClient
}

type RefreshStats struct {
	TotalGames       int
	InstalledGames   int
	CloudGames       int
	BridgeUsed       bool
	Duration         time.Duration
	PlatformFailures []string
}

func NewService(db *storage.GameDatabase, settings *storage.SettingsService, bridgeClient *bridge.Client) *Service {
	if bridgeClient == nil {
		bridgeClient = bridge.NewClient("")
	}
	return &Service{
		DB:        db,
		Settings:  settings,
		Bridge:    bridgeClient,
		Legendary: epic.NewLegendaryClient(),
	}
}

func (s *Service) LoadCachedGames() ([]domain.UnifiedGame, error) {
	return s.DB.GetAllGames()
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

	// 1. Ephemeral C# bridge for GameLib.NET & GameFinder.Xbox (exits immediately after returning JSON)
	if s.Bridge != nil && s.Bridge.IsAvailable() {
		stats.BridgeUsed = true
		if bridgeInstalled, err := s.Bridge.ScanInstalled(ctx); err == nil {
			scanned = append(scanned, bridgeInstalled...)
		} else {
			stats.PlatformFailures = append(stats.PlatformFailures, "bridge-installed: "+err.Error())
		}

		if xboxRaw, err := s.Bridge.ScanXbox(ctx); err == nil {
			scanned = append(scanned, xbox.ConvertBridgeEntries(xboxRaw)...)
		} else {
			stats.PlatformFailures = append(stats.PlatformFailures, "bridge-xbox: "+err.Error())
		}
	}

	// 2. Native Go installed scanners (complementary + Phase 4 strangler replacements)
	scanned = append(scanned, steam.ScanInstalled()...)
	scanned = append(scanned, epic.ScanInstalledManifests()...)

	gogDB := gog.DefaultDatabasePath()
	gogClient := gog.FindGalaxyClientExecutable()
	if gogInstalled, err := gog.ScanInstalledFromDB(gogDB, gogClient); err == nil {
		scanned = append(scanned, gogInstalled...)
	}

	// 3. Cloud providers (each isolated so one failure never aborts refresh)
	curSettings := s.Settings.Current()
	var ownedSteam []steam.OwnedGame
	if curSettings.IsSteamApiConfigured() {
		if owned, err := steam.FetchOwnedGames(ctx, curSettings.SteamApiKey, curSettings.SteamId); err == nil {
			ownedSteam = owned
			for _, o := range owned {
				appID := strconv.Itoa(o.AppID)
				var lp *time.Time
				if o.RtimeLastPlayed > 0 {
					t := time.Unix(o.RtimeLastPlayed, 0).UTC()
					lp = &t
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
		} else {
			failedCloud[domain.PlatformSteam] = true
			stats.PlatformFailures = append(stats.PlatformFailures, "steam-cloud: "+err.Error())
		}
	}

	if s.Legendary != nil && s.Legendary.IsAvailable() && s.Legendary.HasStoredCredentials() {
		if epicCloud, err := s.Legendary.ListCloudGames(ctx, scanned); err == nil {
			scanned = append(scanned, epicCloud...)
		} else {
			failedCloud[domain.PlatformEpic] = true
			stats.PlatformFailures = append(stats.PlatformFailures, "epic-cloud: "+err.Error())
		}
	}

	if gogCloud, err := gog.ScanCloudFromDB(gogDB); err == nil {
		scanned = append(scanned, gogCloud...)
	} else {
		failedCloud[domain.PlatformGog] = true
		stats.PlatformFailures = append(stats.PlatformFailures, "gog-cloud: "+err.Error())
	}

	// 4. Preserve cached cloud entries for providers that failed during this refresh
	scanned = PreserveCatalogEntriesForFailedProviders(scanned, existing, failedCloud)

	// 5. Deduplicate + enrich Steam playtime onto installed entries
	merged := Deduplicate(scanned)
	if len(ownedSteam) > 0 {
		playtimeByApp := make(map[string]steam.OwnedGame, len(ownedSteam))
		for _, o := range ownedSteam {
			playtimeByApp[strconv.Itoa(o.AppID)] = o
		}
		for i := range merged {
			if merged[i].Platform == domain.PlatformSteam {
				if o, ok := playtimeByApp[merged[i].PlatformGameId]; ok {
					if o.PlaytimeForever > merged[i].PlaytimeMinutes {
						merged[i].PlaytimeMinutes = o.PlaytimeForever
					}
					if o.RtimeLastPlayed > 0 && merged[i].LastPlayed == nil {
						t := time.Unix(o.RtimeLastPlayed, 0).UTC()
						merged[i].LastPlayed = &t
					}
				}
			}
		}
	}

	// 6. Persist to SQLite and aggressively release transient memory back to OS
	if len(merged) > 0 {
		if err := s.DB.SyncScannedGames(merged, NormalizeTitle); err != nil {
			return nil, stats, err
		}
	}
	s.DB.ReleaseUnusedMemory()
	debug.FreeOSMemory()

	finalGames, err := s.DB.GetAllGames()
	if err != nil {
		return nil, stats, err
	}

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
