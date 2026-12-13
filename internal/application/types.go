package application

import (
	"errors"
	"time"

	"github.com/Davidjc13/OpenGameHUB/internal/domain"
)

var (
	// ErrNotConfigured indicates a required port or external service was not wired.
	ErrNotConfigured = errors.New("service not configured")
	// ErrInvalidInput indicates a caller passed invalid or empty arguments.
	ErrInvalidInput = errors.New("invalid input")
	// ErrNoChecksum indicates an update release lacks a .sha256 verification asset.
	ErrNoChecksum = errors.New("release does not provide a .sha256 checksum asset")
)

// RefreshStats summarizes a single RefreshLibrary run.
type RefreshStats struct {
	TotalGames       int
	InstalledGames   int
	CloudGames       int
	Duration         time.Duration
	PlatformFailures []string
}

// InstalledProgram describes a Windows-installed application discovered for custom game picking.
type InstalledProgram struct {
	DisplayName     string
	InstallLocation string
	ExecutablePath  string
}

// ReleaseInfo describes an available OpenGameHUB release.
type ReleaseInfo struct {
	TagName             string
	HTMLURL             string
	DownloadURL         string
	AssetName           string
	AssetSizeBytes      int64
	ChecksumDownloadURL string
}

// MemorySnapshot captures process and Go runtime memory telemetry.
type MemorySnapshot struct {
	WorkingSetBytes  uint64
	PrivateBytes     uint64
	GoHeapAllocBytes uint64
	GoHeapSysBytes   uint64
	NumGC            uint32
	NumGoroutines    int
}

// AuthHostResult mirrors the JSON output of the isolated WebView2 auth helper process.
type AuthHostResult struct {
	Ok          bool   `json:"ok"`
	Cancelled   bool   `json:"cancelled"`
	Error       string `json:"error"`
	Code        string `json:"code"`
	SteamID     string `json:"steamId"`
	SteamApiKey string `json:"steamApiKey"`
}

// OAuthSession holds PKCE/CSRF parameters for an interactive OAuth2 login flow.
type OAuthSession struct {
	AuthorizeURL string
	State        string
	CodeVerifier string
}

// SteamLocalAccount describes a locally detected Steam account from loginusers.vdf.
type SteamLocalAccount struct {
	SteamID64   string
	AccountName string
	PersonaName string
	MostRecent  bool
	Timestamp   int64
}

// AccountStatus summarizes the sign-in state of a single platform account.
type AccountStatus struct {
	Platform    domain.Platform
	Connected   bool
	AccountID   string
	DisplayName string
}

// AccountStatuses aggregates sign-in states across all supported cloud account integrations.
type AccountStatuses struct {
	Steam     AccountStatus
	Epic      AccountStatus
	Xbox      AccountStatus
	BattleNet AccountStatus
}

// AuthOutcome describes the result of an interactive connect workflow.
type AuthOutcome struct {
	Platform            domain.Platform
	Connected           bool
	Cancelled           bool
	OpenedSystemBrowser bool
	AccountID           string
	DisplayName         string
	SteamApiKey         string
	Message             string
}

// MediaSnapshot captures current system/Spotify media playback, volume, and OSD state.
type MediaSnapshot struct {
	Available  bool
	Title      string
	Artist     string
	IsPlaying  bool
	SourceApp  string
	Volume     int // 0..100
	Muted      bool
	CanVolume  bool
	OSDVisible bool
	OSDText    string
}

// ProcessInfo represents a running OS process for session tracking.
type ProcessInfo struct {
	PID       uint32
	Name      string
	ImagePath string
}

// MonitorPhase tracks the lifecycle of a launched game process.
type MonitorPhase int

const (
	PhaseAcquiring MonitorPhase = iota
	PhasePlaying
	PhaseEnded
)

// PlaySessionResult summarizes a completed monitored play session.
type PlaySessionResult struct {
	ElapsedMinutes int
	Duration       time.Duration
	LastPlayed     time.Time
}
