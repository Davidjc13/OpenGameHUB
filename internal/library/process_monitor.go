package library

import (
	"path/filepath"
	"strings"
	"time"

	"github.com/Davidjc13/OpenGameHUB/internal/domain"
	"github.com/Davidjc13/OpenGameHUB/internal/winapi"
)

type MonitorPhase int

const (
	PhaseAcquiring MonitorPhase = iota
	PhasePlaying
	PhaseEnded
)

type ProcessCatalog interface {
	Snapshot() []winapi.ProcessInfo
}

type SteamRunningReader interface {
	IsAppRunning(appID string) bool
}

type liveProcessCatalog struct{}

func (liveProcessCatalog) Snapshot() []winapi.ProcessInfo { return winapi.SnapshotProcesses() }

type liveSteamRunningReader struct{}

func (liveSteamRunningReader) IsAppRunning(appID string) bool { return winapi.IsSteamAppRunning(appID) }

// GameProcessMonitor tracks a launched game session across Acquire -> Playing -> Ended
// to accumulate accurate playtime minutes.
type GameProcessMonitor struct {
	game           domain.UnifiedGame
	launchedPID    uint32
	catalog        ProcessCatalog
	steam          SteamRunningReader
	now            func() time.Time
	acquireTimeout time.Duration
	emptyDebounce  time.Duration
	startedAt      time.Time
	seenGame       bool
	lastSeenAt     time.Time
}

func NewGameProcessMonitor(
	game domain.UnifiedGame,
	launchedPID uint32,
	catalog ProcessCatalog,
	steam SteamRunningReader,
	now func() time.Time,
) *GameProcessMonitor {
	if catalog == nil {
		catalog = liveProcessCatalog{}
	}
	if steam == nil {
		steam = liveSteamRunningReader{}
	}
	if now == nil {
		now = func() time.Time { return time.Now().UTC() }
	}
	return &GameProcessMonitor{
		game:           game,
		launchedPID:    launchedPID,
		catalog:        catalog,
		steam:          steam,
		now:            now,
		acquireTimeout: 25 * time.Second,
		emptyDebounce:  2 * time.Second,
		startedAt:      now(),
	}
}

func (m *GameProcessMonitor) Evaluate() MonitorPhase {
	cur := m.now()
	if m.IsGameRunning() {
		m.seenGame = true
		m.lastSeenAt = cur
		return PhasePlaying
	}
	if !m.seenGame {
		if cur.Sub(m.startedAt) >= m.acquireTimeout {
			return PhaseEnded
		}
		return PhaseAcquiring
	}
	if cur.Sub(m.lastSeenAt) >= m.emptyDebounce {
		return PhaseEnded
	}
	return PhasePlaying
}

func (m *GameProcessMonitor) ElapsedMinutes() int {
	if !m.seenGame {
		return 0
	}
	mins := int(m.lastSeenAt.Sub(m.startedAt).Minutes())
	if mins < 0 {
		return 0
	}
	return mins
}

func (m *GameProcessMonitor) IsGameRunning() bool {
	if m.game.Platform == domain.PlatformSteam && m.steam.IsAppRunning(m.game.PlatformGameId) {
		return true
	}

	normInstall := strings.ToLower(strings.TrimRight(filepath.Clean(m.game.InstallPath), `\/`))
	hasInstall := strings.TrimSpace(m.game.InstallPath) != ""

	for _, p := range m.catalog.Snapshot() {
		if m.launchedPID != 0 && p.PID == m.launchedPID {
			return true
		}
		if hasInstall && p.ImagePath != "" {
			imgLower := strings.ToLower(filepath.Clean(p.ImagePath))
			if strings.HasPrefix(imgLower, normInstall+`\`) && !domain.IsUtilityExecutable(p.ImagePath) {
				return true
			}
		}
	}
	return false
}
