package xbox

import (
	"context"
	"strings"
	"time"

	"github.com/Davidjc13/OpenGameHUB/internal/application"
	"github.com/Davidjc13/OpenGameHUB/internal/domain"
)

// CloseIdleConnections releases idle HTTP/TLS connections owned by the Xbox cloud client.
func (c *CloudClient) CloseIdleConnections() {
	if c != nil && c.HTTP != nil {
		c.HTTP.CloseIdleConnections()
	}
}

// InstalledScanner adapts Xbox / PC Game Pass .GamingRoot + registry scanning to application.InstalledScanner.
type InstalledScanner struct{}

func NewInstalledScanner() *InstalledScanner {
	return &InstalledScanner{}
}

func (s *InstalledScanner) Platform() domain.Platform {
	return domain.PlatformGamePass
}

func (s *InstalledScanner) ScanInstalled(ctx context.Context) ([]domain.UnifiedGame, error) {
	if ctx != nil && ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return ScanInstalled(), nil
}

// CloudProvider adapts *CloudClient (SIGL + DisplayCatalog) to application.CloudLibraryProvider.
type CloudProvider struct {
	Client *CloudClient
}

func NewCloudProvider(client *CloudClient) *CloudProvider {
	return &CloudProvider{Client: client}
}

func (p *CloudProvider) Platform() domain.Platform {
	return domain.PlatformGamePass
}

func (p *CloudProvider) IsAvailable(_ domain.AppSettings) bool {
	return p != nil && p.Client != nil && p.Client.IsAuthenticated()
}

func (p *CloudProvider) FetchCloudGames(ctx context.Context, _ domain.AppSettings, installed []domain.UnifiedGame) ([]domain.UnifiedGame, error) {
	if p == nil || p.Client == nil {
		return nil, nil
	}
	return p.Client.ScanCloudGames(ctx, installed)
}

// AccountGateway adapts *CloudClient OAuth/token operations to application.XboxAccountGateway.
type AccountGateway struct {
	Client *CloudClient
}

func NewAccountGateway(client *CloudClient) *AccountGateway {
	return &AccountGateway{Client: client}
}

func (g *AccountGateway) IsAuthenticated() bool {
	return g != nil && g.Client != nil && g.Client.IsAuthenticated()
}

func (g *AccountGateway) CreateOAuthSession() (application.OAuthSession, error) {
	sess, err := CreateOAuthSession()
	if err != nil {
		return application.OAuthSession{}, err
	}
	return application.OAuthSession{
		AuthorizeURL: sess.AuthorizeURL,
		State:        sess.State,
		CodeVerifier: sess.CodeVerifier,
	}, nil
}

func (g *AccountGateway) CompleteLogin(ctx context.Context, code, codeVerifier string) (string, error) {
	if g == nil || g.Client == nil {
		return "", application.ErrNotConfigured
	}
	return g.Client.CompleteLogin(ctx, code, codeVerifier)
}

func (g *AccountGateway) Logout(_ context.Context) error {
	if g != nil && g.Client != nil && g.Client.Tokens != nil {
		g.Client.Tokens.Clear()
	}
	return nil
}

// LaunchTargetResolver implements application.LaunchTargetResolver for on-demand Game Pass
// PackageFamilyName -> Microsoft Store ProductId resolution prior to install launch.
type LaunchTargetResolver struct {
	Client *CloudClient
}

func NewLaunchTargetResolver(client *CloudClient) *LaunchTargetResolver {
	return &LaunchTargetResolver{Client: client}
}

func (r *LaunchTargetResolver) Platform() domain.Platform {
	return domain.PlatformGamePass
}

func (r *LaunchTargetResolver) ResolveLaunchTarget(ctx context.Context, game domain.UnifiedGame) (domain.LaunchSpec, bool) {
	if r == nil || r.Client == nil || game.IsInstalled {
		return domain.LaunchSpec{}, false
	}
	if game.Platform != domain.PlatformGamePass || strings.TrimSpace(game.PlatformGameId) == "" {
		return domain.LaunchSpec{}, false
	}
	if !strings.HasPrefix(strings.ToLower(strings.TrimSpace(game.LaunchSpec.Value)), "ms-windows-store://") {
		return domain.LaunchSpec{}, false
	}
	if ctx == nil {
		ctx = context.Background()
	}
	resolveCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()

	bigID, err := r.Client.ResolveStoreProductID(resolveCtx, game.PlatformGameId)
	if err != nil || strings.TrimSpace(bigID) == "" {
		return domain.LaunchSpec{}, false
	}
	return domain.ProtocolLaunch("msxbox://game/?productId=" + strings.TrimSpace(bigID)), true
}

var (
	_ application.IdleConnectionCloser = (*CloudClient)(nil)
	_ application.InstalledScanner     = (*InstalledScanner)(nil)
	_ application.CloudLibraryProvider = (*CloudProvider)(nil)
	_ application.XboxAccountGateway   = (*AccountGateway)(nil)
	_ application.LaunchTargetResolver = (*LaunchTargetResolver)(nil)
)
