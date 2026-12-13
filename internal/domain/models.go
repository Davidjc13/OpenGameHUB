package domain

import (
	"strings"
	"time"
)

type CoverQualityMode int

const (
	CoverQualityNone CoverQualityMode = 0
	CoverQualityLow  CoverQualityMode = 1
	CoverQualityHigh CoverQualityMode = 2
)

type UiFontScale int

const (
	FontScaleExtraSmall UiFontScale = 0
	FontScaleSmall      UiFontScale = 1
	FontScaleNormal     UiFontScale = 2
	FontScaleLarge      UiFontScale = 3
	FontScaleExtraLarge UiFontScale = 4
)

type ThemeMode int

const (
	ThemeSystem ThemeMode = 0
	ThemeLight  ThemeMode = 1
	ThemeDark   ThemeMode = 2
)

type LibraryViewMode int

const (
	ViewModeGrid LibraryViewMode = 0
	ViewModeList LibraryViewMode = 1
)

type SortOption int

const (
	SortLastPlayedDesc SortOption = 0
	SortTitleAsc       SortOption = 1
	SortTitleDesc      SortOption = 2
	SortPlatform       SortOption = 3
	SortInstalledFirst SortOption = 4
	SortPlaytimeDesc   SortOption = 5
)

type LibraryViewKind int

const (
	ViewAllGames       LibraryViewKind = 0
	ViewFavorites      LibraryViewKind = 1
	ViewInstalled      LibraryViewKind = 2
	ViewUserCollection LibraryViewKind = 3
)

type LaunchSpec struct {
	Kind  string `json:"kind"`
	Value string `json:"value"`
}

func ProtocolLaunch(url string) LaunchSpec {
	return LaunchSpec{Kind: "protocol", Value: url}
}

func ExecutableLaunch(path string, args ...string) LaunchSpec {
	if len(args) > 0 && strings.TrimSpace(args[0]) != "" {
		return LaunchSpec{Kind: "executable", Value: path + "|" + args[0]}
	}
	return LaunchSpec{Kind: "executable", Value: path}
}

func LauncherArgsLaunch(launcherPath, args string) LaunchSpec {
	return LaunchSpec{Kind: "launcher-args", Value: launcherPath + "|" + args}
}

func (l LaunchSpec) IsEmpty() bool {
	return strings.TrimSpace(l.Kind) == "" || strings.TrimSpace(l.Value) == ""
}

type UnifiedGame struct {
	Id                string        `json:"id"`
	Platform          Platform      `json:"platform"`
	PlatformGameId    string        `json:"platformGameId"`
	Title             string        `json:"title"`
	IsInstalled       bool          `json:"isInstalled"`
	InstallPath       string        `json:"installPath,omitempty"`
	CoverPath         string        `json:"coverPath,omitempty"`
	HasCustomCover    bool          `json:"hasCustomCover"`
	CatalogCoverUrl   string        `json:"-"` // Transient, not persisted in DB
	PlaytimeMinutes   int           `json:"playtimeMinutes"`
	LastPlayed        *time.Time    `json:"lastPlayed,omitempty"`
	IsFavorite        bool          `json:"isFavorite"`
	LaunchSpec        LaunchSpec    `json:"launchSpec"`
	AlternateListings []UnifiedGame `json:"alternateListings,omitempty"`
}

type UserCollection struct {
	Id        string `json:"id"`
	Name      string `json:"name"`
	SortOrder int    `json:"sortOrder"`
}

type SettingsSecrets struct {
	SteamApiKey       string `json:"steamApiKey"`
	IgdbClientSecret  string `json:"igdbClientSecret"`
	SteamGridDbApiKey string `json:"steamGridDbApiKey"`
}

func (s SettingsSecrets) IsEmpty() bool {
	return strings.TrimSpace(s.SteamApiKey) == "" &&
		strings.TrimSpace(s.IgdbClientSecret) == "" &&
		strings.TrimSpace(s.SteamGridDbApiKey) == ""
}

// AppSettingsDocument matches the exact PascalCase JSON fields of C# settings.json.
type AppSettingsDocument struct {
	Language                           string           `json:"Language"`
	SteamId                            string           `json:"SteamId"`
	IgdbClientId                       string           `json:"IgdbClientId"`
	CoverQualityMode                   CoverQualityMode `json:"CoverQualityMode"`
	UiFontScale                        UiFontScale      `json:"UiFontScale"`
	ThemeMode                          ThemeMode        `json:"ThemeMode"`
	LibraryViewMode                    LibraryViewMode  `json:"LibraryViewMode"`
	GridCardSize                       float64          `json:"GridCardSize"`
	PageSlideEnabled                   bool             `json:"PageSlideEnabled"`
	RefreshLibraryOnStartup            bool             `json:"RefreshLibraryOnStartup"`
	DismissSteamApiKeyPrompt           bool             `json:"DismissSteamApiKeyPrompt"`
	DismissEaLibraryPrompt             bool             `json:"DismissEaLibraryPrompt"`
	DismissLegendaryPrompt             bool             `json:"DismissLegendaryPrompt"`
	EpicAccountId                      string           `json:"EpicAccountId"`
	EpicDisplayName                    string           `json:"EpicDisplayName"`
	XboxGamertag                       string           `json:"XboxGamertag"`
	BattleNetDisplayName               string           `json:"BattleNetDisplayName"`
	DiscordApplicationId               string           `json:"DiscordApplicationId"`
	DiscordConsoleNotificationsEnabled bool             `json:"DiscordConsoleNotificationsEnabled"`
	SuppressSystemDiscordToasts        bool             `json:"SuppressSystemDiscordToasts"`
}

type AppSettings struct {
	AppSettingsDocument
	SteamApiKey       string
	IgdbClientSecret  string
	SteamGridDbApiKey string
}

func DefaultAppSettings() AppSettings {
	return AppSettings{
		AppSettingsDocument: AppSettingsDocument{
			CoverQualityMode:                   CoverQualityLow,
			UiFontScale:                        FontScaleNormal,
			ThemeMode:                          ThemeSystem,
			LibraryViewMode:                    ViewModeGrid,
			GridCardSize:                       224,
			DiscordConsoleNotificationsEnabled: true,
			SuppressSystemDiscordToasts:        true,
		},
	}
}

func (s AppSettings) Secrets() SettingsSecrets {
	return SettingsSecrets{
		SteamApiKey:       s.SteamApiKey,
		IgdbClientSecret:  s.IgdbClientSecret,
		SteamGridDbApiKey: s.SteamGridDbApiKey,
	}
}

func (s AppSettings) HasEpicAuth() bool {
	return strings.TrimSpace(s.EpicAccountId) != ""
}

func (s AppSettings) HasBattleNetAuth() bool {
	return strings.TrimSpace(s.BattleNetDisplayName) != ""
}

func (s AppSettings) IsSteamApiConfigured() bool {
	return strings.TrimSpace(s.SteamApiKey) != "" && strings.TrimSpace(s.SteamId) != ""
}

func (s AppSettings) IsIgdbConfigured() bool {
	return strings.TrimSpace(s.IgdbClientId) != "" && strings.TrimSpace(s.IgdbClientSecret) != ""
}

func (s AppSettings) IsSteamGridDbConfigured() bool {
	return strings.TrimSpace(s.SteamGridDbApiKey) != ""
}
