package launcher

import (
	"context"
	"path/filepath"
	"strings"
	"time"

	"github.com/Davidjc13/OpenGameHUB/internal/application"
	"github.com/Davidjc13/OpenGameHUB/internal/domain"
	"github.com/Davidjc13/OpenGameHUB/internal/winapi"
)

// Compile-time port conformance check.
var _ application.ProcessMonitor = (*ProcessMonitor)(nil)

// ProcessCatalog snapshots currently running OS processes.
type ProcessCatalog interface {
	Snapshot() []application.ProcessInfo
}

// SteamRunningReader reports whether a given Steam AppID is currently running.
type SteamRunningReader interface {
	IsAppRunning(appID string) bool
}

type liveProcessCatalog struct{}

func (liveProcessCatalog) Snapshot() []application.ProcessInfo {
	raw := winapi.SnapshotProcesses()
	out := make([]application.ProcessInfo, len(raw))
	for i, p := range raw {
		out[i] = application.ProcessInfo{
			PID:       p.PID,
			Name:      p.Name,
			ImagePath: p.ImagePath,
		}
	}
	return out
}

type liveSteamRunningReader struct{}

func (liveSteamRunningReader) IsAppRunning(appID string) bool {
	return winapi.IsSteamAppRunning(appID)
}

// SessionTracker tracks a single launched game session across Acquire -> Playing -> Ended
// to accumulate accurate playtime duration and minutes.
type SessionTracker struct {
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

// NewSessionTracker creates a deterministic session tracker for a launched game.
func NewSessionTracker(
	game domain.UnifiedGame,
	launchedPID uint32,
	catalog ProcessCatalog,
	steam SteamRunningReader,
	now func() time.Time,
) *SessionTracker {
	if catalog == nil {
		catalog = liveProcessCatalog{}
	}
	if steam == nil {
		steam = liveSteamRunningReader{}
	}
	if now == nil {
		now = func() time.Time { return time.Now().UTC() }
	}
	return &SessionTracker{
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

func (t *SessionTracker) Evaluate() application.MonitorPhase {
	cur := t.now()
	if t.IsGameRunning() {
		t.seenGame = true
		t.lastSeenAt = cur
		return application.PhasePlaying
	}
	if !t.seenGame {
		if cur.Sub(t.startedAt) >= t.acquireTimeout {
			return application.PhaseEnded
		}
		return application.PhaseAcquiring
	}
	if cur.Sub(t.lastSeenAt) >= t.emptyDebounce {
		return application.PhaseEnded
	}
	return application.PhasePlaying
}

func (t *SessionTracker) Elapsed() time.Duration {
	if !t.seenGame {
		return 0
	}
	d := t.lastSeenAt.Sub(t.startedAt)
	if d < 0 {
		return 0
	}
	return d
}

func (t *SessionTracker) ElapsedMinutes() int {
	mins := int(t.Elapsed().Minutes())
	if mins < 0 {
		return 0
	}
	return mins
}

func (t *SessionTracker) IsGameRunning() bool {
	if t.game.Platform == domain.PlatformSteam && t.steam.IsAppRunning(t.game.PlatformGameId) {
		return true
	}

	normInstall := strings.ToLower(strings.TrimRight(filepath.Clean(t.game.InstallPath), `\/`))
	hasInstall := strings.TrimSpace(t.game.InstallPath) != ""

	for _, p := range t.catalog.Snapshot() {
		if t.launchedPID != 0 && p.PID == t.launchedPID {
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

// ProcessMonitor implements application.ProcessMonitor by polling a SessionTracker
// until the game exits or the context is cancelled.
type ProcessMonitor struct {
	catalog        ProcessCatalog
	steam          SteamRunningReader
	now            func() time.Time
	pollInterval   time.Duration
	acquireTimeout time.Duration
	emptyDebounce  time.Duration
}

// ProcessMonitorOptions configures timing and OS readers for ProcessMonitor.
type ProcessMonitorOptions struct {
	Catalog        ProcessCatalog
	Steam          SteamRunningReader
	Now            func() time.Time
	PollInterval   time.Duration
	AcquireTimeout time.Duration
	EmptyDebounce  time.Duration
}

// NewProcessMonitor creates a ProcessMonitor with live Windows defaults for nil dependencies.
func NewProcessMonitor(catalog ProcessCatalog, steam SteamRunningReader, pollInterval time.Duration) *ProcessMonitor {
	return NewProcessMonitorWithOptions(ProcessMonitorOptions{
		Catalog:      catalog,
		Steam:        steam,
		PollInterval: pollInterval,
	})
}

// NewProcessMonitorWithOptions creates a ProcessMonitor with caller-supplied dependencies and timings.
func NewProcessMonitorWithOptions(opts ProcessMonitorOptions) *ProcessMonitor {
	pollInterval := opts.PollInterval
	if pollInterval <= 0 {
		pollInterval = 2 * time.Second
	}
	acquireTimeout := opts.AcquireTimeout
	if acquireTimeout <= 0 {
		acquireTimeout = 25 * time.Second
	}
	emptyDebounce := opts.EmptyDebounce
	if emptyDebounce <= 0 {
		emptyDebounce = 2 * time.Second
	}
	nowFn := opts.Now
	if nowFn == nil {
		nowFn = func() time.Time { return time.Now().UTC() }
	}
	return &ProcessMonitor{
		catalog:        opts.Catalog,
		steam:          opts.Steam,
		now:            nowFn,
		pollInterval:   pollInterval,
		acquireTimeout: acquireTimeout,
		emptyDebounce:  emptyDebounce,
	}
}

func (m *ProcessMonitor) MonitorSession(ctx context.Context, game domain.UnifiedGame, onTick func(minutes int)) (time.Duration, error) {
	if ctx == nil {
		ctx = context.Background()
	}

	tracker := NewSessionTracker(game, 0, m.catalog, m.steam, m.now)
	if m.acquireTimeout > 0 {
		tracker.acquireTimeout = m.acquireTimeout
	}
	if m.emptyDebounce > 0 {
		tracker.emptyDebounce = m.emptyDebounce
	}

	pollInterval := m.pollInterval
	if pollInterval <= 0 {
		pollInterval = 2 * time.Second
	}

	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return tracker.Elapsed(), ctx.Err()
		case <-ticker.C:
			phase := tracker.Evaluate()
			if phase == application.PhasePlaying && onTick != nil {
				onTick(tracker.ElapsedMinutes())
			}
			if phase == application.PhaseEnded {
				return tracker.Elapsed(), nil
			}
		}
	}
}
