package battlenet

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/Davidjc13/OpenGameHUB/internal/application"
	"github.com/Davidjc13/OpenGameHUB/internal/domain"
	"github.com/Davidjc13/OpenGameHUB/internal/storage"
)

const battleNetAccountURL = "https://account.battle.net/games"

// InstalledScanner adapts Battle.net Windows Registry scanning to application.InstalledScanner.
type InstalledScanner struct{}

func NewInstalledScanner() *InstalledScanner {
	return &InstalledScanner{}
}

func (s *InstalledScanner) Platform() domain.Platform {
	return domain.PlatformBattleNet
}

func (s *InstalledScanner) ScanInstalled(ctx context.Context) ([]domain.UnifiedGame, error) {
	if ctx != nil && ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return ScanInstalledFromRegistry(), nil
}

// CloudProvider adapts Battle.net product.db + account library cache to application.CloudLibraryProvider.
type CloudProvider struct{}

func NewCloudProvider() *CloudProvider {
	return &CloudProvider{}
}

func (p *CloudProvider) Platform() domain.Platform {
	return domain.PlatformBattleNet
}

func (p *CloudProvider) IsAvailable(_ domain.AppSettings) bool {
	return FindLauncherExecutable() != ""
}

func (p *CloudProvider) FetchCloudGames(ctx context.Context, _ domain.AppSettings, installed []domain.UnifiedGame) ([]domain.UnifiedGame, error) {
	if ctx != nil && ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return ScanCloudGames(installed), nil
}

// CoverEnricher implements application.PostScanEnricher for Battle.net catalog cover URLs.
type CoverEnricher struct{}

func NewCoverEnricher() *CoverEnricher {
	return &CoverEnricher{}
}

func (e *CoverEnricher) Enrich(_ context.Context, _ domain.AppSettings, games []domain.UnifiedGame) []domain.UnifiedGame {
	EnrichCatalogCoverURLs(games)
	return games
}

// AccountGateway adapts Battle.net account metadata to application.BattleNetAccountGateway.
type AccountGateway struct {
	// CachePath optionally overrides the local Battle.net library-cache.json path (used in tests).
	CachePath string
}

func NewAccountGateway() *AccountGateway {
	return &AccountGateway{}
}

func (g *AccountGateway) AuthorizeURL() string {
	return battleNetAccountURL
}

func (g *AccountGateway) IsAuthenticated(settings domain.AppSettings) bool {
	if settings.HasBattleNetAuth() {
		return true
	}
	cachePath := strings.TrimSpace(g.CachePath)
	if cachePath == "" {
		cachePath = filepath.Join(storage.AppDataDir(), "battlenet", "library-cache.json")
	}
	st, err := os.Stat(cachePath)
	return err == nil && !st.IsDir() && st.Size() > 0
}

var (
	_ application.InstalledScanner        = (*InstalledScanner)(nil)
	_ application.CloudLibraryProvider    = (*CloudProvider)(nil)
	_ application.PostScanEnricher        = (*CoverEnricher)(nil)
	_ application.BattleNetAccountGateway = (*AccountGateway)(nil)
)
