package epic

import (
	"context"

	"github.com/Davidjc13/OpenGameHUB/internal/application"
	"github.com/Davidjc13/OpenGameHUB/internal/domain"
)

// CloseIdleConnections releases idle HTTP/TLS connections owned by the Epic cloud client.
func (c *CloudClient) CloseIdleConnections() {
	if c != nil && c.HTTP != nil {
		c.HTTP.CloseIdleConnections()
	}
}

// InstalledScanner adapts Epic Games Launcher manifest scanning to application.InstalledScanner.
type InstalledScanner struct{}

func NewInstalledScanner() *InstalledScanner {
	return &InstalledScanner{}
}

func (s *InstalledScanner) Platform() domain.Platform {
	return domain.PlatformEpic
}

func (s *InstalledScanner) ScanInstalled(ctx context.Context) ([]domain.UnifiedGame, error) {
	if ctx != nil && ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return ScanInstalledManifests(), nil
}

// CloudProvider adapts *CloudClient to application.CloudLibraryProvider.
type CloudProvider struct {
	Client *CloudClient
}

func NewCloudProvider(client *CloudClient) *CloudProvider {
	return &CloudProvider{Client: client}
}

func (p *CloudProvider) Platform() domain.Platform {
	return domain.PlatformEpic
}

func (p *CloudProvider) IsAvailable(_ domain.AppSettings) bool {
	return p != nil && p.Client != nil && p.Client.IsAuthenticated()
}

func (p *CloudProvider) FetchCloudGames(ctx context.Context, _ domain.AppSettings, installed []domain.UnifiedGame) ([]domain.UnifiedGame, error) {
	if p == nil || p.Client == nil {
		return nil, nil
	}
	return p.Client.ListCloudGames(ctx, installed)
}

// AccountGateway adapts *CloudClient to application.EpicAccountGateway.
type AccountGateway struct {
	Client *CloudClient
}

func NewAccountGateway(client *CloudClient) *AccountGateway {
	return &AccountGateway{Client: client}
}

func (g *AccountGateway) IsAuthenticated() bool {
	return g != nil && g.Client != nil && g.Client.IsAuthenticated()
}

func (g *AccountGateway) AuthorizeURL() string {
	return AuthorizeURL()
}

func (g *AccountGateway) StoredUser() (accountID, displayName string) {
	if g == nil || g.Client == nil {
		return "", ""
	}
	return g.Client.StoredUser()
}

func (g *AccountGateway) CompleteLogin(ctx context.Context, authCode string) (accountID, displayName string, err error) {
	if g == nil || g.Client == nil {
		return "", "", application.ErrNotConfigured
	}
	return g.Client.CompleteLogin(ctx, authCode)
}

func (g *AccountGateway) Logout(ctx context.Context) error {
	if g == nil || g.Client == nil {
		return nil
	}
	g.Client.Logout(ctx)
	return nil
}

var (
	_ application.IdleConnectionCloser = (*CloudClient)(nil)
	_ application.InstalledScanner     = (*InstalledScanner)(nil)
	_ application.CloudLibraryProvider = (*CloudProvider)(nil)
	_ application.EpicAccountGateway   = (*AccountGateway)(nil)
)
