package gog

import (
	"context"
	"os"
	"strings"

	"github.com/Davidjc13/OpenGameHUB/internal/application"
	"github.com/Davidjc13/OpenGameHUB/internal/domain"
)

// InstalledScanner adapts GOG Galaxy galaxy-2.0.db installed scanning to application.InstalledScanner.
type InstalledScanner struct {
	DBPath    string
	ClientExe string
}

func NewInstalledScanner() *InstalledScanner {
	return &InstalledScanner{}
}

func (s *InstalledScanner) Platform() domain.Platform {
	return domain.PlatformGog
}

func (s *InstalledScanner) ScanInstalled(ctx context.Context) ([]domain.UnifiedGame, error) {
	if ctx != nil && ctx.Err() != nil {
		return nil, ctx.Err()
	}
	dbPath := strings.TrimSpace(s.DBPath)
	if dbPath == "" {
		dbPath = DefaultDatabasePath()
	}
	clientExe := strings.TrimSpace(s.ClientExe)
	if clientExe == "" {
		clientExe = FindGalaxyClientExecutable()
	}
	return ScanInstalledFromDB(dbPath, clientExe)
}

// CloudProvider adapts GOG Galaxy galaxy-2.0.db owned library scanning to application.CloudLibraryProvider.
type CloudProvider struct {
	DBPath string
}

func NewCloudProvider() *CloudProvider {
	return &CloudProvider{}
}

func (p *CloudProvider) Platform() domain.Platform {
	return domain.PlatformGog
}

func (p *CloudProvider) dbPath() string {
	if p != nil && strings.TrimSpace(p.DBPath) != "" {
		return strings.TrimSpace(p.DBPath)
	}
	return DefaultDatabasePath()
}

func (p *CloudProvider) IsAvailable(_ domain.AppSettings) bool {
	st, err := os.Stat(p.dbPath())
	return err == nil && !st.IsDir()
}

func (p *CloudProvider) FetchCloudGames(ctx context.Context, _ domain.AppSettings, _ []domain.UnifiedGame) ([]domain.UnifiedGame, error) {
	if ctx != nil && ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return ScanCloudFromDB(p.dbPath())
}

var (
	_ application.InstalledScanner     = (*InstalledScanner)(nil)
	_ application.CloudLibraryProvider = (*CloudProvider)(nil)
)
