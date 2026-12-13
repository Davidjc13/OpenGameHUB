package steam

import (
	"context"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Davidjc13/OpenGameHUB/internal/application"
	"github.com/Davidjc13/OpenGameHUB/internal/domain"
)

const steamAPIKeyAuthorizeURL = "https://steamcommunity.com/dev/apikey"

// InstalledScanner adapts Steam's native VDF/ACF scanner to application.InstalledScanner.
type InstalledScanner struct {
	// SteamDir optionally overrides auto-detected Steam installation directory (used in tests).
	SteamDir string
}

func NewInstalledScanner() *InstalledScanner {
	return &InstalledScanner{}
}

func (s *InstalledScanner) Platform() domain.Platform {
	return domain.PlatformSteam
}

func (s *InstalledScanner) ScanInstalled(ctx context.Context) ([]domain.UnifiedGame, error) {
	if ctx != nil && ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if strings.TrimSpace(s.SteamDir) != "" {
		return ScanInstalledFromDir(s.SteamDir), nil
	}
	return ScanInstalled(), nil
}

type steamCloudStats struct {
	playtimeMinutes int
	lastPlayed      *time.Time
}

// CloudProvider adapts Steam Web API (with local VDF fallback) to application.CloudLibraryProvider,
// and retains the latest scan's playtime/last-played stats so Enricher can apply them without re-fetching.
type CloudProvider struct {
	// Optional hooks for testing; nil uses the default production implementations.
	FetchOwned func(ctx context.Context, apiKey, steamID string) ([]OwnedGame, error)
	ReadLocal  func(steamDir string) []LocalAppEntry
	SteamDir   string

	mu        sync.Mutex
	lastStats map[string]steamCloudStats
}

func NewCloudProvider() *CloudProvider {
	return &CloudProvider{}
}

func (p *CloudProvider) Platform() domain.Platform {
	return domain.PlatformSteam
}

func (p *CloudProvider) IsAvailable(_ domain.AppSettings) bool {
	// Available either via Steam Web API or via local Steam VDF fallback.
	return true
}

func (p *CloudProvider) FetchCloudGames(ctx context.Context, settings domain.AppSettings, installed []domain.UnifiedGame) ([]domain.UnifiedGame, error) {
	if ctx != nil && ctx.Err() != nil {
		return nil, ctx.Err()
	}

	// Clear any cached stats from an earlier scan before attempting a new fetch.
	p.setLastStats(nil)

	installedAppIDs := make(map[string]struct{}, len(installed))
	for _, g := range installed {
		if g.Platform == domain.PlatformSteam && g.IsInstalled {
			if id := strings.ToLower(strings.TrimSpace(g.PlatformGameId)); id != "" {
				installedAppIDs[id] = struct{}{}
			}
		}
	}

	if settings.IsSteamApiConfigured() {
		fetchFn := p.FetchOwned
		if fetchFn == nil {
			fetchFn = FetchOwnedGames
		}
		owned, err := fetchFn(ctx, settings.SteamApiKey, settings.SteamId)
		if err != nil {
			return nil, err
		}

		stats := make(map[string]steamCloudStats, len(owned))
		var out []domain.UnifiedGame
		for _, o := range owned {
			appID := strconv.Itoa(o.AppID)
			var lp *time.Time
			if o.RtimeLastPlayed > 0 {
				t := time.Unix(o.RtimeLastPlayed, 0).UTC()
				lp = &t
			}
			stats[strings.ToLower(appID)] = steamCloudStats{
				playtimeMinutes: o.PlaytimeForever,
				lastPlayed:      lp,
			}
			if _, isInst := installedAppIDs[strings.ToLower(appID)]; isInst {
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
				CatalogCoverUrl: SteamCoverURL(appID),
				LaunchSpec:      domain.ProtocolLaunch("steam://install/" + appID),
			}
			if !domain.IsExcluded(g) {
				out = append(out, g)
			}
		}
		p.setLastStats(stats)
		return out, nil
	}

	readLocalFn := p.ReadLocal
	if readLocalFn == nil {
		readLocalFn = ReadLocalOwnedApps
	}
	localApps := readLocalFn(p.SteamDir)
	stats := make(map[string]steamCloudStats, len(localApps))
	var out []domain.UnifiedGame
	for _, localApp := range localApps {
		appID := strconv.Itoa(localApp.AppID)
		stats[strings.ToLower(appID)] = steamCloudStats{
			playtimeMinutes: localApp.PlaytimeMinutes,
			lastPlayed:      localApp.LastPlayed,
		}
		if _, isInst := installedAppIDs[strings.ToLower(appID)]; isInst {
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
			CatalogCoverUrl: SteamCoverURL(appID),
			LaunchSpec:      domain.ProtocolLaunch("steam://install/" + appID),
		}
		if !domain.IsExcluded(g) {
			out = append(out, g)
		}
	}
	p.setLastStats(stats)
	return out, nil
}

func (p *CloudProvider) setLastStats(stats map[string]steamCloudStats) {
	p.mu.Lock()
	p.lastStats = stats
	p.mu.Unlock()
}

func (p *CloudProvider) takeLastStats() map[string]steamCloudStats {
	p.mu.Lock()
	stats := p.lastStats
	p.lastStats = nil
	p.mu.Unlock()
	return stats
}

// Enricher implements application.PostScanEnricher for Steam: merges cloud/local playtime
// and last-played timestamps onto installed/deduplicated Steam games and ensures Steam CDN
// CatalogCoverUrl is populated.
type Enricher struct {
	Cloud *CloudProvider
}

func NewEnricher(cloud *CloudProvider) *Enricher {
	return &Enricher{Cloud: cloud}
}

func (e *Enricher) Enrich(_ context.Context, _ domain.AppSettings, games []domain.UnifiedGame) []domain.UnifiedGame {
	var stats map[string]steamCloudStats
	if e != nil && e.Cloud != nil {
		stats = e.Cloud.takeLastStats()
	}

	for i := range games {
		if games[i].Platform != domain.PlatformSteam {
			continue
		}
		appID := strings.TrimSpace(games[i].PlatformGameId)
		if appID != "" && len(stats) > 0 {
			if st, ok := stats[strings.ToLower(appID)]; ok {
				if st.playtimeMinutes > games[i].PlaytimeMinutes {
					games[i].PlaytimeMinutes = st.playtimeMinutes
				}
				if st.lastPlayed != nil && (games[i].LastPlayed == nil || st.lastPlayed.After(*games[i].LastPlayed)) {
					lp := *st.lastPlayed
					games[i].LastPlayed = &lp
				}
			}
		}
		if games[i].CatalogCoverUrl == "" && appID != "" {
			games[i].CatalogCoverUrl = SteamCoverURL(appID)
		}
	}
	return games
}

// AccountGateway adapts Steam local account detection and Web API validation
// to application.SteamAccountGateway.
type AccountGateway struct {
	SteamDir   string
	FetchOwned func(ctx context.Context, apiKey, steamID string) ([]OwnedGame, error)
}

func NewAccountGateway() *AccountGateway {
	return &AccountGateway{}
}

func (g *AccountGateway) AuthorizeURL() string {
	return steamAPIKeyAuthorizeURL
}

func (g *AccountGateway) DetectLocalAccount() *application.SteamLocalAccount {
	acc := DetectActiveLocalAccount(g.SteamDir)
	if acc == nil {
		return nil
	}
	return &application.SteamLocalAccount{
		SteamID64:   acc.SteamID64,
		AccountName: acc.AccountName,
		PersonaName: acc.PersonaName,
		MostRecent:  acc.MostRecent,
		Timestamp:   acc.Timestamp,
	}
}

func (g *AccountGateway) VerifyCredentials(ctx context.Context, apiKey, steamID string) (int, error) {
	cleanKey := strings.TrimSpace(apiKey)
	cleanID := strings.TrimSpace(steamID)
	if cleanKey == "" || cleanID == "" {
		return 0, application.ErrInvalidInput
	}
	fetchFn := g.FetchOwned
	if fetchFn == nil {
		fetchFn = FetchOwnedGames
	}
	owned, err := fetchFn(ctx, cleanKey, cleanID)
	if err != nil {
		return 0, err
	}
	return len(owned), nil
}

var (
	_ application.InstalledScanner     = (*InstalledScanner)(nil)
	_ application.CloudLibraryProvider = (*CloudProvider)(nil)
	_ application.PostScanEnricher     = (*Enricher)(nil)
	_ application.SteamAccountGateway  = (*AccountGateway)(nil)
)
