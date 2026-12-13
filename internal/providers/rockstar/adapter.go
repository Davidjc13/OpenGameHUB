package rockstar

import (
	"context"

	"github.com/Davidjc13/OpenGameHUB/internal/application"
	"github.com/Davidjc13/OpenGameHUB/internal/domain"
)

// InstalledScanner adapts Rockstar Games Launcher scanning to application.InstalledScanner.
type InstalledScanner struct{}

func NewInstalledScanner() *InstalledScanner {
	return &InstalledScanner{}
}

func (s *InstalledScanner) Platform() domain.Platform {
	return domain.PlatformRockstar
}

func (s *InstalledScanner) ScanInstalled(ctx context.Context) ([]domain.UnifiedGame, error) {
	if ctx != nil && ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return ScanInstalled(), nil
}

// CloudProvider adapts Rockstar AES titles.dat catalog scanning to application.CloudLibraryProvider.
type CloudProvider struct{}

func NewCloudProvider() *CloudProvider {
	return &CloudProvider{}
}

func (p *CloudProvider) Platform() domain.Platform {
	return domain.PlatformRockstar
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

// CoverEnricher implements application.PostScanEnricher for Rockstar catalog cover URLs.
type CoverEnricher struct{}

func NewCoverEnricher() *CoverEnricher {
	return &CoverEnricher{}
}

func (e *CoverEnricher) Enrich(_ context.Context, _ domain.AppSettings, games []domain.UnifiedGame) []domain.UnifiedGame {
	EnrichCatalogCoverURLs(games)
	return games
}

var (
	_ application.InstalledScanner     = (*InstalledScanner)(nil)
	_ application.CloudLibraryProvider = (*CloudProvider)(nil)
	_ application.PostScanEnricher     = (*CoverEnricher)(nil)
)
