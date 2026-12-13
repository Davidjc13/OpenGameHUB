package providers

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Davidjc13/OpenGameHUB/internal/application"
	"github.com/Davidjc13/OpenGameHUB/internal/domain"
	"github.com/Davidjc13/OpenGameHUB/internal/providers/battlenet"
	"github.com/Davidjc13/OpenGameHUB/internal/providers/riot"
	"github.com/Davidjc13/OpenGameHUB/internal/providers/rockstar"
	"github.com/Davidjc13/OpenGameHUB/internal/providers/steam"
)

// SteamLocalCoverSource resolves Level-0 locally cached covers from Steam's
// appcache/librarycache directory with zero network requests.
type SteamLocalCoverSource struct {
	// SteamDir optionally overrides auto-detected Steam installation directory (used in tests).
	SteamDir string
}

func NewSteamLocalCoverSource() *SteamLocalCoverSource {
	return &SteamLocalCoverSource{}
}

func (s *SteamLocalCoverSource) Name() string { return "steam-local-cache" }

func (s *SteamLocalCoverSource) Resolve(_ context.Context, game domain.UnifiedGame, _ domain.AppSettings) (string, error) {
	if game.Platform != domain.PlatformSteam || !isNumericAppID(game.PlatformGameId) {
		return "", nil
	}
	if strings.TrimSpace(s.SteamDir) != "" {
		return steam.FindLocalCachedCover(s.SteamDir, game.PlatformGameId), nil
	}
	return steam.FindLocalCachedCoverDefault(game.PlatformGameId), nil
}

// CatalogURLCoverSource resolves a cover directly from game.CatalogCoverUrl when it is an HTTP(S) URL
// (covers Epic keyImages, Xbox DisplayCatalog Posters, Ubisoft CDN assets, Steam CDN, etc.).
type CatalogURLCoverSource struct{}

func NewCatalogURLCoverSource() *CatalogURLCoverSource {
	return &CatalogURLCoverSource{}
}

func (s *CatalogURLCoverSource) Name() string { return "catalog-url" }

func (s *CatalogURLCoverSource) Resolve(_ context.Context, game domain.UnifiedGame, _ domain.AppSettings) (string, error) {
	return normalizeHTTPS(game.CatalogCoverUrl), nil
}

// SteamCDNCoverSource resolves deterministic Steam Fastly CDN artwork URLs.
type SteamCDNCoverSource struct{}

func NewSteamCDNCoverSource() *SteamCDNCoverSource {
	return &SteamCDNCoverSource{}
}

func (s *SteamCDNCoverSource) Name() string { return "steam-cdn" }

func (s *SteamCDNCoverSource) ResolveAll(_ context.Context, game domain.UnifiedGame, _ domain.AppSettings) ([]string, error) {
	if game.Platform != domain.PlatformSteam || !isNumericAppID(game.PlatformGameId) {
		return nil, nil
	}
	id := strings.TrimSpace(game.PlatformGameId)
	return []string{
		"https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/" + id + "/library_600x900.jpg",
		"https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/" + id + "/library_600x900_2x.jpg",
		"https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/" + id + "/header.jpg",
	}, nil
}

func (s *SteamCDNCoverSource) Resolve(ctx context.Context, game domain.UnifiedGame, settings domain.AppSettings) (string, error) {
	urls, err := s.ResolveAll(ctx, game, settings)
	if err != nil || len(urls) == 0 {
		return "", err
	}
	return urls[0], nil
}

// BattleNetCoverSource resolves Battle.net CDN and IGDB catalog cover URLs.
type BattleNetCoverSource struct{}

func NewBattleNetCoverSource() *BattleNetCoverSource {
	return &BattleNetCoverSource{}
}

func (s *BattleNetCoverSource) Name() string { return "battlenet-cdn" }

func (s *BattleNetCoverSource) ResolveAll(_ context.Context, game domain.UnifiedGame, _ domain.AppSettings) ([]string, error) {
	if game.Platform != domain.PlatformBattleNet {
		return nil, nil
	}
	return battlenet.GetCoverURLs(game.PlatformGameId, game.Title), nil
}

func (s *BattleNetCoverSource) Resolve(ctx context.Context, game domain.UnifiedGame, settings domain.AppSettings) (string, error) {
	urls, err := s.ResolveAll(ctx, game, settings)
	if err != nil || len(urls) == 0 {
		return "", err
	}
	return urls[0], nil
}

// RiotCoverSource resolves Riot Games catalog cover URLs.
type RiotCoverSource struct{}

func NewRiotCoverSource() *RiotCoverSource {
	return &RiotCoverSource{}
}

func (s *RiotCoverSource) Name() string { return "riot-catalog" }

func (s *RiotCoverSource) ResolveAll(_ context.Context, game domain.UnifiedGame, _ domain.AppSettings) ([]string, error) {
	if game.Platform != domain.PlatformRiot {
		return nil, nil
	}
	return riot.GetCoverURLs(game.PlatformGameId, game.Title, game.LaunchSpec.Value), nil
}

func (s *RiotCoverSource) Resolve(ctx context.Context, game domain.UnifiedGame, settings domain.AppSettings) (string, error) {
	urls, err := s.ResolveAll(ctx, game, settings)
	if err != nil || len(urls) == 0 {
		return "", err
	}
	return urls[0], nil
}

// RockstarCoverSource resolves Rockstar FOB CDN and IGDB fallback cover URLs.
type RockstarCoverSource struct{}

func NewRockstarCoverSource() *RockstarCoverSource {
	return &RockstarCoverSource{}
}

func (s *RockstarCoverSource) Name() string { return "rockstar-cdn" }

func (s *RockstarCoverSource) ResolveAll(_ context.Context, game domain.UnifiedGame, _ domain.AppSettings) ([]string, error) {
	if game.Platform != domain.PlatformRockstar {
		return nil, nil
	}
	return rockstar.GetCoverURLs(game.PlatformGameId, game.Title), nil
}

func (s *RockstarCoverSource) Resolve(ctx context.Context, game domain.UnifiedGame, settings domain.AppSettings) (string, error) {
	urls, err := s.ResolveAll(ctx, game, settings)
	if err != nil || len(urls) == 0 {
		return "", err
	}
	return urls[0], nil
}

// SteamStoreAPICoverSource resolves hash-based Steam Store artwork URLs via Steam's appdetails API.
type SteamStoreAPICoverSource struct {
	HTTP *http.Client
}

func NewSteamStoreAPICoverSource(client *http.Client) *SteamStoreAPICoverSource {
	if client == nil {
		client = &http.Client{Timeout: 8 * time.Second}
	}
	return &SteamStoreAPICoverSource{HTTP: client}
}

func (s *SteamStoreAPICoverSource) Name() string { return "steam-store-api" }

func (s *SteamStoreAPICoverSource) CloseIdleConnections() {
	if s != nil && s.HTTP != nil {
		s.HTTP.CloseIdleConnections()
	}
}

func (s *SteamStoreAPICoverSource) ResolveAll(ctx context.Context, game domain.UnifiedGame, _ domain.AppSettings) ([]string, error) {
	if game.Platform != domain.PlatformSteam || !isNumericAppID(game.PlatformGameId) {
		return nil, nil
	}
	client := s.HTTP
	if client == nil {
		client = &http.Client{Timeout: 8 * time.Second}
	}
	return steam.FetchStoreCoverURLs(ctx, client, game.PlatformGameId), nil
}

func (s *SteamStoreAPICoverSource) Resolve(ctx context.Context, game domain.UnifiedGame, settings domain.AppSettings) (string, error) {
	urls, err := s.ResolveAll(ctx, game, settings)
	if err != nil || len(urls) == 0 {
		return "", err
	}
	return urls[0], nil
}

func isNumericAppID(appID string) bool {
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

func normalizeHTTPS(raw string) string {
	u := strings.TrimSpace(raw)
	if u == "" {
		return ""
	}
	lower := strings.ToLower(u)
	if strings.HasPrefix(lower, "http://") {
		return "https://" + u[len("http://"):]
	}
	if strings.HasPrefix(lower, "https://") {
		return u
	}
	return ""
}

var (
	_ application.CoverSource          = (*SteamLocalCoverSource)(nil)
	_ application.CoverSource          = (*CatalogURLCoverSource)(nil)
	_ application.CoverSource          = (*SteamCDNCoverSource)(nil)
	_ application.CoverSource          = (*BattleNetCoverSource)(nil)
	_ application.CoverSource          = (*RiotCoverSource)(nil)
	_ application.CoverSource          = (*RockstarCoverSource)(nil)
	_ application.CoverSource          = (*SteamStoreAPICoverSource)(nil)
	_ application.IdleConnectionCloser = (*SteamStoreAPICoverSource)(nil)
)
