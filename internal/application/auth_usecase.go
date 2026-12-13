package application

import (
	"context"
	"fmt"
	"strings"

	"github.com/Davidjc13/OpenGameHUB/internal/domain"
)

const (
	defaultSteamAPIKeyURL  = "https://steamcommunity.com/dev/apikey"
	defaultBattleNetAccURL = "https://account.battle.net/games"
)

// AuthDeps holds the segregated port dependencies required by AuthUseCase.
type AuthDeps struct {
	Settings  SettingsStore
	AuthHost  AuthHostRunner
	Launcher  GameLauncher
	Xbox      XboxAccountGateway
	Epic      EpicAccountGateway
	Steam     SteamAccountGateway
	BattleNet BattleNetAccountGateway
}

// AuthUseCase orchestrates account connection/disconnection flows and status aggregation.
type AuthUseCase struct {
	deps AuthDeps
}

func NewAuthUseCase(deps AuthDeps) *AuthUseCase {
	return &AuthUseCase{deps: deps}
}

// CleanupOrphanedProfiles removes stale WebView2 auth helper profiles at startup.
func (u *AuthUseCase) CleanupOrphanedProfiles() {
	if u.deps.AuthHost != nil {
		u.deps.AuthHost.CleanupOrphanedProfiles()
	}
}

// AccountStatuses returns the current connection status for all supported account integrations.
func (u *AuthUseCase) AccountStatuses() AccountStatuses {
	cur := domain.DefaultAppSettings()
	if u.deps.Settings != nil {
		cur = u.deps.Settings.Current()
	}

	steamStatus := AccountStatus{
		Platform:    domain.PlatformSteam,
		Connected:   cur.IsSteamApiConfigured(),
		AccountID:   cur.SteamId,
		DisplayName: cur.SteamId,
	}

	epicAuth := u.deps.Epic != nil && u.deps.Epic.IsAuthenticated()
	epicID := cur.EpicAccountId
	epicName := cur.EpicDisplayName
	if epicAuth && (epicID == "" || epicName == "") {
		storedID, storedName := u.deps.Epic.StoredUser()
		if epicID == "" {
			epicID = storedID
		}
		if epicName == "" {
			epicName = storedName
		}
	}
	epicStatus := AccountStatus{
		Platform:    domain.PlatformEpic,
		Connected:   epicAuth || cur.HasEpicAuth(),
		AccountID:   epicID,
		DisplayName: epicName,
	}

	xboxAuth := u.deps.Xbox != nil && u.deps.Xbox.IsAuthenticated()
	xboxStatus := AccountStatus{
		Platform:    domain.PlatformGamePass,
		Connected:   xboxAuth,
		DisplayName: cur.XboxGamertag,
	}

	bnetAuth := cur.HasBattleNetAuth()
	if u.deps.BattleNet != nil && u.deps.BattleNet.IsAuthenticated(cur) {
		bnetAuth = true
	}
	bnetStatus := AccountStatus{
		Platform:    domain.PlatformBattleNet,
		Connected:   bnetAuth,
		DisplayName: cur.BattleNetDisplayName,
	}

	return AccountStatuses{
		Steam:     steamStatus,
		Epic:      epicStatus,
		Xbox:      xboxStatus,
		BattleNet: bnetStatus,
	}
}

// ConnectXbox runs the isolated Xbox OAuth PKCE flow, completes token exchange, and persists the gamertag.
func (u *AuthUseCase) ConnectXbox(ctx context.Context) (AuthOutcome, error) {
	if u.deps.Xbox == nil {
		return AuthOutcome{Platform: domain.PlatformGamePass}, ErrNotConfigured
	}
	if ctx == nil {
		ctx = context.Background()
	}

	sess, err := u.deps.Xbox.CreateOAuthSession()
	if err != nil {
		return AuthOutcome{
			Platform: domain.PlatformGamePass,
			Message:  "Xbox OAuth init error: " + err.Error(),
		}, err
	}

	res, err := u.runIsolatedAuth(ctx, "xbox", sess.AuthorizeURL, sess.State, "Sign in — Xbox")
	if err != nil {
		u.openFallbackURL(sess.AuthorizeURL)
		return AuthOutcome{
			Platform:            domain.PlatformGamePass,
			OpenedSystemBrowser: true,
			Message:             "Opened Xbox login in system browser (" + err.Error() + ")",
		}, nil
	}
	if res == nil || res.Cancelled {
		return AuthOutcome{
			Platform:  domain.PlatformGamePass,
			Cancelled: true,
			Message:   "Xbox sign-in cancelled",
		}, nil
	}

	gtg, err := u.deps.Xbox.CompleteLogin(ctx, res.Code, sess.CodeVerifier)
	if err != nil {
		return AuthOutcome{
			Platform: domain.PlatformGamePass,
			Message:  "Xbox token exchange failed: " + err.Error(),
		}, err
	}

	if u.deps.Settings != nil {
		cur := u.deps.Settings.Current()
		cur.XboxGamertag = gtg
		if saveErr := u.deps.Settings.Save(cur); saveErr != nil {
			return AuthOutcome{Platform: domain.PlatformGamePass}, saveErr
		}
	}

	return AuthOutcome{
		Platform:    domain.PlatformGamePass,
		Connected:   true,
		DisplayName: gtg,
		Message:     "Xbox connected (" + gtg + ")",
	}, nil
}

// DisconnectXbox clears Xbox tokens and removes the stored gamertag from settings.
func (u *AuthUseCase) DisconnectXbox(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if u.deps.Xbox != nil {
		if err := u.deps.Xbox.Logout(ctx); err != nil {
			return err
		}
	}
	if u.deps.Settings != nil {
		cur := u.deps.Settings.Current()
		cur.XboxGamertag = ""
		return u.deps.Settings.Save(cur)
	}
	return nil
}

// ConnectEpic runs the isolated Epic Games OAuth flow, completes login, and persists account info.
func (u *AuthUseCase) ConnectEpic(ctx context.Context) (AuthOutcome, error) {
	if u.deps.Epic == nil {
		return AuthOutcome{Platform: domain.PlatformEpic}, ErrNotConfigured
	}
	if ctx == nil {
		ctx = context.Background()
	}

	epicURL := u.deps.Epic.AuthorizeURL()
	res, err := u.runIsolatedAuth(ctx, "epic", epicURL, "", "Sign in — Epic Games")
	if err != nil {
		u.openFallbackURL(epicURL)
		return AuthOutcome{
			Platform:            domain.PlatformEpic,
			OpenedSystemBrowser: true,
			Message:             "Opened Epic login in system browser (" + err.Error() + ")",
		}, nil
	}
	if res == nil || res.Cancelled {
		return AuthOutcome{
			Platform:  domain.PlatformEpic,
			Cancelled: true,
			Message:   "Epic sign-in cancelled",
		}, nil
	}

	accID, disp, err := u.deps.Epic.CompleteLogin(ctx, res.Code)
	if err != nil {
		return AuthOutcome{
			Platform: domain.PlatformEpic,
			Message:  "Epic auth failed: " + err.Error(),
		}, err
	}

	if u.deps.Settings != nil {
		cur := u.deps.Settings.Current()
		cur.EpicAccountId = accID
		cur.EpicDisplayName = disp
		if saveErr := u.deps.Settings.Save(cur); saveErr != nil {
			return AuthOutcome{Platform: domain.PlatformEpic}, saveErr
		}
	}

	return AuthOutcome{
		Platform:    domain.PlatformEpic,
		Connected:   true,
		AccountID:   accID,
		DisplayName: disp,
		Message:     "Epic connected (" + disp + ")",
	}, nil
}

// DisconnectEpic revokes/clears Epic tokens and clears Epic fields from settings.
func (u *AuthUseCase) DisconnectEpic(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if u.deps.Epic != nil {
		if err := u.deps.Epic.Logout(ctx); err != nil {
			return err
		}
	}
	if u.deps.Settings != nil {
		cur := u.deps.Settings.Current()
		cur.EpicAccountId = ""
		cur.EpicDisplayName = ""
		return u.deps.Settings.Save(cur)
	}
	return nil
}

// ConnectSteamBrowser runs the isolated browser capture for Steam Web API credentials.
func (u *AuthUseCase) ConnectSteamBrowser(ctx context.Context) (AuthOutcome, error) {
	if ctx == nil {
		ctx = context.Background()
	}

	steamURL := defaultSteamAPIKeyURL
	if u.deps.Steam != nil && strings.TrimSpace(u.deps.Steam.AuthorizeURL()) != "" {
		steamURL = u.deps.Steam.AuthorizeURL()
	}

	res, err := u.runIsolatedAuth(ctx, "steam", steamURL, "", "Sign in — Steam")
	if err != nil {
		u.openFallbackURL(steamURL)
		return AuthOutcome{
			Platform:            domain.PlatformSteam,
			OpenedSystemBrowser: true,
			Message:             "Opened Steam API key page in browser",
		}, nil
	}
	if res == nil || res.Cancelled {
		return AuthOutcome{
			Platform:  domain.PlatformSteam,
			Cancelled: true,
			Message:   "Steam sign-in cancelled",
		}, nil
	}

	if u.deps.Settings != nil {
		cur := u.deps.Settings.Current()
		cur.SteamId = res.SteamID
		cur.SteamApiKey = res.SteamApiKey
		if saveErr := u.deps.Settings.Save(cur); saveErr != nil {
			return AuthOutcome{Platform: domain.PlatformSteam}, saveErr
		}
	}

	return AuthOutcome{
		Platform:    domain.PlatformSteam,
		Connected:   true,
		AccountID:   res.SteamID,
		DisplayName: res.SteamID,
		SteamApiKey: res.SteamApiKey,
		Message:     "Steam Web API connected (" + res.SteamID + ")",
	}, nil
}

// DisconnectSteam clears stored Steam Web API credentials.
func (u *AuthUseCase) DisconnectSteam() error {
	if u.deps.Settings == nil {
		return ErrNotConfigured
	}
	cur := u.deps.Settings.Current()
	cur.SteamApiKey = ""
	cur.SteamId = ""
	return u.deps.Settings.Save(cur)
}

// DetectSteamLocal inspects the local Steam installation for an active account.
func (u *AuthUseCase) DetectSteamLocal() *SteamLocalAccount {
	if u.deps.Steam == nil {
		return nil
	}
	return u.deps.Steam.DetectLocalAccount()
}

// TestAndSaveSteam validates Steam Web API credentials and persists them on success.
func (u *AuthUseCase) TestAndSaveSteam(ctx context.Context, apiKey, steamID string) (int, error) {
	if u.deps.Steam == nil {
		return 0, ErrNotConfigured
	}
	if ctx == nil {
		ctx = context.Background()
	}
	cleanKey := strings.TrimSpace(apiKey)
	cleanID := strings.TrimSpace(steamID)
	if cleanKey == "" || cleanID == "" {
		return 0, ErrInvalidInput
	}

	ownedCount, err := u.deps.Steam.VerifyCredentials(ctx, cleanKey, cleanID)
	if err != nil {
		return 0, err
	}

	if u.deps.Settings != nil {
		cur := u.deps.Settings.Current()
		cur.SteamApiKey = cleanKey
		cur.SteamId = cleanID
		if saveErr := u.deps.Settings.Save(cur); saveErr != nil {
			return ownedCount, saveErr
		}
	}
	return ownedCount, nil
}

// ConnectBattleNet opens the Battle.net account games flow in the system browser.
func (u *AuthUseCase) ConnectBattleNet(_ context.Context) (AuthOutcome, error) {
	targetURL := defaultBattleNetAccURL
	if u.deps.BattleNet != nil && strings.TrimSpace(u.deps.BattleNet.AuthorizeURL()) != "" {
		targetURL = u.deps.BattleNet.AuthorizeURL()
	}
	u.openFallbackURL(targetURL)
	return AuthOutcome{
		Platform:            domain.PlatformBattleNet,
		OpenedSystemBrowser: true,
		Message:             fmt.Sprintf("Opened %s sign-in flow", domain.PlatformBattleNet.Label()),
	}, nil
}

func (u *AuthUseCase) runIsolatedAuth(ctx context.Context, provider, startURL, state, title string) (*AuthHostResult, error) {
	if u.deps.AuthHost == nil {
		return nil, ErrNotConfigured
	}
	return u.deps.AuthHost.RunIsolatedAuth(ctx, provider, startURL, state, title)
}

func (u *AuthUseCase) openFallbackURL(rawURL string) {
	if u.deps.Launcher != nil && strings.TrimSpace(rawURL) != "" {
		_ = u.deps.Launcher.OpenURL(rawURL)
	}
}
