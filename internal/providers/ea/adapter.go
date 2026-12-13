package ea

import (
	"context"

	"github.com/Davidjc13/OpenGameHUB/internal/application"
	"github.com/Davidjc13/OpenGameHUB/internal/domain"
)

// InstalledScanner adapts EA Desktop / Origin installed game detection to application.InstalledScanner.
type InstalledScanner struct{}

func NewInstalledScanner() *InstalledScanner {
	return &InstalledScanner{}
}

func (s *InstalledScanner) Platform() domain.Platform {
	return domain.PlatformEa
}

func (s *InstalledScanner) ScanInstalled(ctx context.Context) ([]domain.UnifiedGame, error) {
	if ctx != nil && ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return ScanInstalled(), nil
}

// CloudProvider adapts EA InstallInfo decryption and log fallback to application.CloudLibraryProvider.
type CloudProvider struct{}

func NewCloudProvider() *CloudProvider {
	return &CloudProvider{}
}

func (p *CloudProvider) Platform() domain.Platform {
	return domain.PlatformEa
}

func (p *CloudProvider) IsAvailable(_ domain.AppSettings) bool {
	return FindEaDesktopExecutable() != ""
}

func (p *CloudProvider) FetchCloudGames(ctx context.Context, _ domain.AppSettings, installed []domain.UnifiedGame) ([]domain.UnifiedGame, error) {
	if ctx != nil && ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return ScanCloudGames(installed)
}

var (
	_ application.InstalledScanner     = (*InstalledScanner)(nil)
	_ application.CloudLibraryProvider = (*CloudProvider)(nil)
)
