package application

import (
	"context"
	"time"

	"github.com/Davidjc13/OpenGameHUB/internal/domain"
)

// GameReader provides read-only access to persisted library games.
type GameReader interface {
	GetAllGames() ([]domain.UnifiedGame, error)
}

// GameWriter provides mutation operations on persisted library games.
type GameWriter interface {
	SyncScannedGames(games []domain.UnifiedGame) error
	UpsertGame(game domain.UnifiedGame) error
	DeleteGame(gameID string) error
	SetFavorite(gameID string, isFavorite bool) error
	RecordLauncherLaunch(gameID string, when time.Time) error
	AddPlaytimeMinutes(gameID string, minutes int) error
	ClearAllGames() error
}

// CoverPathStore persists cover path and custom cover flag updates.
type CoverPathStore interface {
	UpdateCoverPath(gameID, coverPath string) error
	SetCustomCover(gameID, coverPath string) error
	ResetCustomCover(gameID string) error
}

// GameRepository composes all game persistence capabilities plus memory trimming.
type GameRepository interface {
	GameReader
	GameWriter
	CoverPathStore
	ReleaseUnusedMemory()
}

// CollectionRepository persists user-defined game collections and memberships.
type CollectionRepository interface {
	GetAllCollections() ([]domain.UserCollection, error)
	CreateCollection(name string) (domain.UserCollection, error)
	RenameCollection(id, newName string) error
	DeleteCollection(id string) error
	GetAllCollectionMemberships() (map[string][]string, error)
	SetGameInCollection(gameID, collectionID string, member bool) error
}

// SettingsReader provides read-only access to the active application settings.
type SettingsReader interface {
	Current() domain.AppSettings
}

// SettingsStore manages persistence and portable export/import of application settings.
type SettingsStore interface {
	SettingsReader
	Save(settings domain.AppSettings) error
	ExportPreferences(path string) error
	ImportPreferences(path string) (domain.AppSettings, error)
	ResetAll() error
}

// InstalledScanner discovers locally installed games for a single platform (OCP/DIP).
type InstalledScanner interface {
	Platform() domain.Platform
	ScanInstalled(ctx context.Context) ([]domain.UnifiedGame, error)
}

// CloudLibraryProvider fetches owned/catalog games for a single platform (OCP/DIP).
type CloudLibraryProvider interface {
	Platform() domain.Platform
	IsAvailable(settings domain.AppSettings) bool
	FetchCloudGames(ctx context.Context, settings domain.AppSettings, installed []domain.UnifiedGame) ([]domain.UnifiedGame, error)
}

// PostScanEnricher enriches merged games with platform metadata (playtime, catalog cover URLs, etc.).
type PostScanEnricher interface {
	Enrich(ctx context.Context, settings domain.AppSettings, games []domain.UnifiedGame) []domain.UnifiedGame
}

// LaunchTargetResolver optionally resolves an on-demand launch/install spec prior to launching
// (for example, resolving a Game Pass PFN to a Microsoft Store product ID).
type LaunchTargetResolver interface {
	Platform() domain.Platform
	ResolveLaunchTarget(ctx context.Context, game domain.UnifiedGame) (domain.LaunchSpec, bool)
}

// IdleConnectionCloser releases idle HTTP/TLS pools after sync or cover loading.
type IdleConnectionCloser interface {
	CloseIdleConnections()
}

// CoverSource resolves a cover image URL or local file path for a game from a single provider.
type CoverSource interface {
	Name() string
	Resolve(ctx context.Context, game domain.UnifiedGame, settings domain.AppSettings) (string, error)
}

// CoverService manages disk cover cache reconciliation, downloading, and custom covers.
type CoverService interface {
	ReconcileCachedCovers(games []domain.UnifiedGame) int
	EnsureCover(ctx context.Context, game *domain.UnifiedGame) (string, error)
	EnrichCovers(ctx context.Context, games []domain.UnifiedGame, maxCovers int, onProgress func(done, total int)) int
	SetCustomCover(game *domain.UnifiedGame, sourceImagePath string) error
	ResetCustomCover(ctx context.Context, game *domain.UnifiedGame) (string, error)
	CachePathFor(gameID string) string
	ClearCache() error
}

// GameLauncher executes game launch specifications and OS shell actions.
type GameLauncher interface {
	Launch(game domain.UnifiedGame) error
	OpenFolder(path string) error
	OpenURL(rawURL string) error
	OpenLogsFolder() error
}

// ProcessMonitor tracks a launched game session until exit and reports elapsed playtime.
type ProcessMonitor interface {
	MonitorSession(ctx context.Context, game domain.UnifiedGame, onTick func(minutes int)) (time.Duration, error)
}

// InstalledProgramScanner discovers installed desktop programs and resolves shortcuts (.lnk).
type InstalledProgramScanner interface {
	ScanInstalledPrograms() []InstalledProgram
	ResolveShortcut(path string) (string, error)
}

// AuthHostRunner spawns the ephemeral isolated WebView2 auth helper process.
type AuthHostRunner interface {
	RunIsolatedAuth(ctx context.Context, provider, startURL, state, title string) (*AuthHostResult, error)
	CleanupOrphanedProfiles()
}

// XboxAccountGateway encapsulates Xbox Live / Game Pass OAuth & token operations.
type XboxAccountGateway interface {
	IsAuthenticated() bool
	CreateOAuthSession() (OAuthSession, error)
	CompleteLogin(ctx context.Context, code, codeVerifier string) (gamertag string, err error)
	Logout(ctx context.Context) error
}

// EpicAccountGateway encapsulates Epic Games OAuth & token operations.
type EpicAccountGateway interface {
	IsAuthenticated() bool
	AuthorizeURL() string
	StoredUser() (accountID, displayName string)
	CompleteLogin(ctx context.Context, authCode string) (accountID, displayName string, err error)
	Logout(ctx context.Context) error
}

// SteamAccountGateway encapsulates Steam local account detection and Web API validation.
type SteamAccountGateway interface {
	AuthorizeURL() string
	DetectLocalAccount() *SteamLocalAccount
	VerifyCredentials(ctx context.Context, apiKey, steamID string) (ownedCount int, err error)
}

// BattleNetAccountGateway encapsulates Battle.net account integration metadata.
type BattleNetAccountGateway interface {
	AuthorizeURL() string
	IsAuthenticated(settings domain.AppSettings) bool
}

// UpdateService checks for GitHub releases and downloads/installs verified updates.
type UpdateService interface {
	CheckLatest(ctx context.Context, currentVersion string) (*ReleaseInfo, error)
	DownloadAndInstall(ctx context.Context, rel *ReleaseInfo, onProgress func(downloaded, total int64)) error
}

// PresenceClient publishes Rich Presence (e.g. Discord IPC).
type PresenceClient interface {
	SetPlaying(title, appID string)
	SetActivity(details, state, appID string)
	Clear()
	Close()
}

// MemoryMonitor reports process memory usage and trims OS working set pages.
type MemoryMonitor interface {
	CaptureSnapshot() MemorySnapshot
	TrimWorkingSet()
}

// FileDialogService abstracts native OS file pickers and message dialogs.
type FileDialogService interface {
	OpenExecutable() (string, error)
	OpenImage() (string, error)
	OpenJSON() (string, error)
	SaveJSON(defaultName string) (string, error)
	ShowError(title, msg string)
}

// MediaController coordinates system media transport, track metadata, volume, and OSD.
type MediaController interface {
	SetOnChange(fn func())
	Start()
	Stop()
	Refresh()
	Snapshot() MediaSnapshot
	TogglePlayPause()
	Next()
	Previous()
	BumpVolume(steps int)
	ToggleMute()
}

// SystemThemeDetector reports whether the host OS prefers a light UI theme.
type SystemThemeDetector interface {
	IsSystemLightTheme() bool
}

// Logger provides structured diagnostic logging for application use cases.
type Logger interface {
	Infof(format string, args ...any)
	Warnf(format string, args ...any)
	Errorf(format string, args ...any)
}
