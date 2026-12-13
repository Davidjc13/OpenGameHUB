package launcher_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/Davidjc13/OpenGameHUB/internal/application"
	"github.com/Davidjc13/OpenGameHUB/internal/domain"
	"github.com/Davidjc13/OpenGameHUB/internal/launcher"
)

// MS-SHLLINK specification constants for constructing synthetic .lnk test fixtures.
var testLnkCLSID = []byte{
	0x01, 0x14, 0x02, 0x00, 0x00, 0x00, 0x00, 0x00,
	0xC0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46,
}

const (
	testLnkFlagHasLinkInfo              = 1 << 1
	testLnkInfoVolumeIDAndLocalBasePath = 1 << 0
)

func TestLauncher_LaunchAndShellActions(t *testing.T) {
	var openedTargets []string
	var openedFolders []string
	var startedExes []string

	logsDir := filepath.Join(t.TempDir(), "logs")
	l := launcher.NewLauncherWithOptions(launcher.LauncherOptions{
		ShellOpenFn: func(target string) error {
			openedTargets = append(openedTargets, target)
			return nil
		},
		OpenFolderFn: func(dir string) error {
			openedFolders = append(openedFolders, dir)
			return nil
		},
		StartExeFn: func(fileName, rawArgs, workingDir string) error {
			startedExes = append(startedExes, fileName+"|"+rawArgs)
			return nil
		},
		LogsDirFn: func() string { return logsDir },
	})

	// Protocol launch
	if err := l.Launch(domain.UnifiedGame{
		Platform:   domain.PlatformSteam,
		LaunchSpec: domain.ProtocolLaunch("steam://rungameid/620"),
	}); err != nil {
		t.Fatalf("Launch protocol failed: %v", err)
	}
	if len(openedTargets) != 1 || openedTargets[0] != "steam://rungameid/620" {
		t.Fatalf("unexpected protocol targets: %v", openedTargets)
	}

	// Executable launch
	if err := l.Launch(domain.UnifiedGame{
		Platform:   domain.PlatformCustom,
		LaunchSpec: domain.ExecutableLaunch(`C:\Games\game.exe`, `-fullscreen "arg 2"`),
	}); err != nil {
		t.Fatalf("Launch executable failed: %v", err)
	}
	if len(startedExes) != 1 || startedExes[0] != `C:\Games\game.exe|-fullscreen "arg 2"` {
		t.Fatalf("unexpected startedExes: %v", startedExes)
	}

	// OpenURL validation
	if err := l.OpenURL("https://github.com/Davidjc13/OpenGameHUB"); err != nil {
		t.Fatalf("OpenURL valid failed: %v", err)
	}
	if err := l.OpenURL("javascript:alert(1)"); !errors.Is(err, application.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for non-http scheme, got %v", err)
	}

	// OpenLogsFolder creates directory and opens it
	if err := l.OpenLogsFolder(); err != nil {
		t.Fatalf("OpenLogsFolder failed: %v", err)
	}
	if st, err := os.Stat(logsDir); err != nil || !st.IsDir() {
		t.Fatalf("expected logsDir created: %v", err)
	}
	if len(openedFolders) != 1 || openedFolders[0] != logsDir {
		t.Fatalf("unexpected openedFolders: %v", openedFolders)
	}
}

type fakeCatalog struct {
	procs []application.ProcessInfo
}

func (f *fakeCatalog) Snapshot() []application.ProcessInfo { return f.procs }

type fakeSteam struct {
	running bool
}

func (f *fakeSteam) IsAppRunning(string) bool { return f.running }

func TestProcessMonitor_MonitorSessionLifecycle(t *testing.T) {
	cat := &fakeCatalog{}
	steam := &fakeSteam{}

	cur := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	step := 0
	mon := launcher.NewProcessMonitorWithOptions(launcher.ProcessMonitorOptions{
		Catalog:        cat,
		Steam:          steam,
		PollInterval:   5 * time.Millisecond,
		AcquireTimeout: 25 * time.Second,
		EmptyDebounce:  2 * time.Second,
		Now: func() time.Time {
			step++
			switch step {
			case 1:
				// Initial startedAt
				return cur
			case 2:
				// Still acquiring (no process yet)
				return cur.Add(1 * time.Second)
			case 3:
				// Game running after 2 minutes
				cat.procs = []application.ProcessInfo{{PID: 42, Name: "game.exe", ImagePath: `C:\Games\Demo\game.exe`}}
				return cur.Add(2 * time.Minute)
			case 4:
				// Game exited, within debounce
				cat.procs = nil
				return cur.Add(2*time.Minute + 1*time.Second)
			default:
				// Past debounce -> ended
				return cur.Add(2*time.Minute + 5*time.Second)
			}
		},
	})

	game := domain.UnifiedGame{
		Id:          "custom:demo",
		Platform:    domain.PlatformCustom,
		InstallPath: `C:\Games\Demo`,
	}

	var ticks []int
	dur, err := mon.MonitorSession(context.Background(), game, func(mins int) {
		ticks = append(ticks, mins)
	})
	if err != nil {
		t.Fatalf("MonitorSession failed: %v", err)
	}
	if dur != 2*time.Minute {
		t.Fatalf("expected 2m elapsed, got %v", dur)
	}
	if len(ticks) == 0 || ticks[0] != 2 {
		t.Fatalf("expected onTick with 2 minutes, got %v", ticks)
	}
}

func TestSessionTracker_EvaluateLifecycle(t *testing.T) {
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	cat := &fakeCatalog{}
	st := &fakeSteam{}
	game := domain.UnifiedGame{
		Id:             "steam:620",
		Platform:       domain.PlatformSteam,
		PlatformGameId: "620",
		InstallPath:    `C:\Games\Portal2`,
	}

	tracker := launcher.NewSessionTracker(game, 0, cat, st, func() time.Time { return now })
	if tracker.Evaluate() != application.PhaseAcquiring {
		t.Fatalf("expected PhaseAcquiring initially")
	}

	now = now.Add(2 * time.Second)
	cat.procs = []application.ProcessInfo{{PID: 100, Name: "portal2.exe", ImagePath: `C:\Games\Portal2\portal2.exe`}}
	if tracker.Evaluate() != application.PhasePlaying {
		t.Fatalf("expected PhasePlaying when process appears")
	}

	now = now.Add(5 * time.Minute)
	if tracker.Evaluate() != application.PhasePlaying {
		t.Fatalf("expected still PhasePlaying")
	}

	cat.procs = nil
	now = now.Add(5 * time.Second)
	if tracker.Evaluate() != application.PhaseEnded {
		t.Fatalf("expected PhaseEnded after debounce")
	}
	if tracker.ElapsedMinutes() != 5 {
		t.Errorf("expected 5 elapsed minutes, got %d", tracker.ElapsedMinutes())
	}
}

func TestProgramScanner_ResolveShortcut(t *testing.T) {
	scanner := launcher.NewProgramScanner()

	// Build a minimal valid MS-SHLLINK file with Unicode LinkInfo LocalBasePath
	lnkBytes := buildSyntheticLnk(`C:\Games\HollowKnight\hollow_knight.exe`, true)
	lnkPath := filepath.Join(t.TempDir(), "Hollow Knight.lnk")
	if err := os.WriteFile(lnkPath, lnkBytes, 0o600); err != nil {
		t.Fatalf("write lnk: %v", err)
	}

	got, err := scanner.ResolveShortcut(lnkPath)
	if err != nil {
		t.Fatalf("ResolveShortcut failed: %v", err)
	}
	if got != `C:\Games\HollowKnight\hollow_knight.exe` {
		t.Fatalf("got %q, want %q", got, `C:\Games\HollowKnight\hollow_knight.exe`)
	}

	// ANSI LinkInfo fallback
	ansiBytes := buildSyntheticLnk(`C:\Games\Celeste\Celeste.exe`, false)
	ansiPath := filepath.Join(t.TempDir(), "Celeste.lnk")
	_ = os.WriteFile(ansiPath, ansiBytes, 0o600)
	got, err = scanner.ResolveShortcut(ansiPath)
	if err != nil || got != `C:\Games\Celeste\Celeste.exe` {
		t.Fatalf("ANSI ResolveShortcut: got %q err=%v", got, err)
	}
}

func buildSyntheticLnk(target string, unicode bool) []byte {
	var buf bytes.Buffer
	header := make([]byte, 76)
	binary.LittleEndian.PutUint32(header[0:4], 0x4C)
	copy(header[4:20], testLnkCLSID)
	binary.LittleEndian.PutUint32(header[20:24], testLnkFlagHasLinkInfo)
	buf.Write(header)

	var li bytes.Buffer
	if unicode {
		liHeaderSize := uint32(0x24)
		u16 := utf16.Encode([]rune(target + "\x00"))
		uniBytes := make([]byte, len(u16)*2)
		for i, v := range u16 {
			binary.LittleEndian.PutUint16(uniBytes[i*2:], v)
		}
		liSize := liHeaderSize + uint32(len(uniBytes))
		_ = binary.Write(&li, binary.LittleEndian, liSize)
		_ = binary.Write(&li, binary.LittleEndian, liHeaderSize)
		_ = binary.Write(&li, binary.LittleEndian, uint32(testLnkInfoVolumeIDAndLocalBasePath))
		_ = binary.Write(&li, binary.LittleEndian, uint32(0))            // VolumeIDOffset
		_ = binary.Write(&li, binary.LittleEndian, uint32(0))            // LocalBasePathOffset
		_ = binary.Write(&li, binary.LittleEndian, uint32(0))            // CommonNetworkRelativeLinkOffset
		_ = binary.Write(&li, binary.LittleEndian, uint32(0))            // CommonPathSuffixOffset
		_ = binary.Write(&li, binary.LittleEndian, uint32(liHeaderSize)) // LocalBasePathOffsetUnicode
		_ = binary.Write(&li, binary.LittleEndian, uint32(0))            // CommonPathSuffixOffsetUnicode
		li.Write(uniBytes)
	} else {
		liHeaderSize := uint32(0x1C)
		ansiBytes := append([]byte(target), 0)
		liSize := liHeaderSize + uint32(len(ansiBytes))
		_ = binary.Write(&li, binary.LittleEndian, liSize)
		_ = binary.Write(&li, binary.LittleEndian, liHeaderSize)
		_ = binary.Write(&li, binary.LittleEndian, uint32(testLnkInfoVolumeIDAndLocalBasePath))
		_ = binary.Write(&li, binary.LittleEndian, uint32(0))
		_ = binary.Write(&li, binary.LittleEndian, uint32(liHeaderSize))
		_ = binary.Write(&li, binary.LittleEndian, uint32(0))
		_ = binary.Write(&li, binary.LittleEndian, uint32(0))
		li.Write(ansiBytes)
	}
	buf.Write(li.Bytes())
	return buf.Bytes()
}
