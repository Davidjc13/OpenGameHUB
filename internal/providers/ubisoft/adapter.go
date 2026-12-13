package ubisoft

import (
	"context"

	"github.com/Davidjc13/OpenGameHUB/internal/application"
	"github.com/Davidjc13/OpenGameHUB/internal/domain"
)

// InstalledScanner adapts Ubisoft Connect registry scanning to application.InstalledScanner.
type InstalledScanner struct{}

func NewInstalledScanner() *InstalledScanner {
	return &InstalledScanner{}
}

func (s *InstalledScanner) Platform() domain.Platform {
	return domain.PlatformUbisoft
}

func (s *InstalledScanner) ScanInstalled(ctx context.Context) ([]domain.UnifiedGame, error) {
	if ctx != nil && ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return ScanInstalled(), nil
}

// CloudProvider adapts Ubisoft Connect configurations cache scanning to application.CloudLibraryProvider.
type CloudProvider struct{}

func NewCloudProvider() *CloudProvider {
	return &CloudProvider{}
}

func (p *CloudProvider) Platform() domain.Platform {
	return domain.PlatformUbisoft
}

func (p *CloudProvider) IsAvailable(_ domain.AppSettings) bool {
	return IsCloudLibraryAvailable()
}

func (p *CloudProvider) FetchCloudGames(ctx context.Context, _ domain.AppSettings, installed []domain.UnifiedGame) ([]domain.UnifiedGame, error) {
	if ctx != nil && ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return ScanCloudGames(installed)
}

// CoverEnricher implements application.PostScanEnricher for Ubisoft Connect catalog cover URLs.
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
