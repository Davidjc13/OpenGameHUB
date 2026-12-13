package launcher

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/Davidjc13/OpenGameHUB/internal/application"
	"github.com/Davidjc13/OpenGameHUB/internal/domain"
	"github.com/Davidjc13/OpenGameHUB/internal/storage"
	"github.com/Davidjc13/OpenGameHUB/internal/winapi"
)

// Compile-time port conformance check.
var _ application.GameLauncher = (*Launcher)(nil)

// Launcher executes game launch specifications and OS shell actions.
type Launcher struct {
	shellOpenFn  func(target string) error
	openFolderFn func(dir string) error
	startExeFn   func(fileName, rawArgs, workingDir string) error
	logsDirFn    func() string
}

// LauncherOptions configures custom OS shell callbacks for Launcher.
type LauncherOptions struct {
	ShellOpenFn  func(target string) error
	OpenFolderFn func(dir string) error
	StartExeFn   func(fileName, rawArgs, workingDir string) error
	LogsDirFn    func() string
}

// NewLauncher returns a Launcher backed by Windows ShellExecuteW, Explorer, and os/exec.
func NewLauncher() *Launcher {
	return NewLauncherWithOptions(LauncherOptions{
		ShellOpenFn:  winapi.ShellExecuteOpen,
		OpenFolderFn: winapi.OpenFolderInExplorer,
		StartExeFn:   startExecutable,
		LogsDirFn:    storage.LogsDir,
	})
}

// NewLauncherWithOptions returns a Launcher with caller-supplied dependencies.
func NewLauncherWithOptions(opts LauncherOptions) *Launcher {
	shellOpenFn := opts.ShellOpenFn
	if shellOpenFn == nil {
		shellOpenFn = winapi.ShellExecuteOpen
	}
	openFolderFn := opts.OpenFolderFn
	if openFolderFn == nil {
		openFolderFn = winapi.OpenFolderInExplorer
	}
	startExeFn := opts.StartExeFn
	if startExeFn == nil {
		startExeFn = startExecutable
	}
	logsDirFn := opts.LogsDirFn
	if logsDirFn == nil {
		logsDirFn = storage.LogsDir
	}
	return &Launcher{
		shellOpenFn:  shellOpenFn,
		openFolderFn: openFolderFn,
		startExeFn:   startExeFn,
		logsDirFn:    logsDirFn,
	}
}

// Launch executes the game's LaunchSpec with Steam protocol and install-directory fallbacks.
func (l *Launcher) Launch(game domain.UnifiedGame) error {
	var errs []string

	if !game.LaunchSpec.IsEmpty() {
		if err := l.executeLaunchSpec(game.LaunchSpec, game.InstallPath); err == nil {
			return nil
		} else {
			errs = append(errs, err.Error())
		}
	}

	if game.Platform == domain.PlatformSteam && strings.TrimSpace(game.PlatformGameId) != "" {
		if err := l.shellOpen("steam://rungameid/" + strings.TrimSpace(game.PlatformGameId)); err == nil {
			return nil
		} else {
			errs = append(errs, err.Error())
		}
	}

	if strings.TrimSpace(game.InstallPath) != "" {
		if exe := domain.FindBestGameExecutable(game.InstallPath); exe != "" {
			if err := l.startExe(exe, "", game.InstallPath); err == nil {
				return nil
			} else {
				errs = append(errs, err.Error())
			}
		}
	}

	if len(errs) == 0 {
		return errors.New("no launch method available")
	}
	return errors.New(strings.Join(errs, " | "))
}

// OpenFolder opens a local directory in File Explorer.
func (l *Launcher) OpenFolder(path string) error {
	clean := strings.TrimSpace(path)
	if clean == "" {
		return application.ErrInvalidInput
	}
	if l != nil && l.openFolderFn != nil {
		return l.openFolderFn(clean)
	}
	return winapi.OpenFolderInExplorer(clean)
}

// OpenURL opens an HTTP or HTTPS URL in the user's default browser.
func (l *Launcher) OpenURL(rawURL string) error {
	clean := strings.TrimSpace(rawURL)
	if clean == "" {
		return application.ErrInvalidInput
	}
	u, err := url.Parse(clean)
	if err != nil || !u.IsAbs() || (!strings.EqualFold(u.Scheme, "https") && !strings.EqualFold(u.Scheme, "http")) {
		return fmt.Errorf("%w: invalid URL %q", application.ErrInvalidInput, rawURL)
	}
	return l.shellOpen(clean)
}

// OpenLogsFolder ensures the logs directory exists and opens it in File Explorer.
func (l *Launcher) OpenLogsFolder() error {
	dir := storage.LogsDir()
	if l != nil && l.logsDirFn != nil {
		dir = l.logsDirFn()
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return l.OpenFolder(dir)
}

func (l *Launcher) executeLaunchSpec(spec domain.LaunchSpec, workingDir string) error {
	switch spec.Kind {
	case "protocol":
		return l.shellOpen(spec.Value)
	case "executable":
		exe, args, _ := strings.Cut(spec.Value, "|")
		return l.startExe(exe, args, workingDir)
	case "launcher-args":
		launcherPath, args, ok := strings.Cut(spec.Value, "|")
		if !ok || strings.TrimSpace(launcherPath) == "" {
			return fmt.Errorf("invalid launcher-args format: %q", spec.Value)
		}
		return l.startExe(launcherPath, args, workingDir)
	default:
		return fmt.Errorf("unsupported launch kind: %q", spec.Kind)
	}
}

func (l *Launcher) shellOpen(target string) error {
	if l != nil && l.shellOpenFn != nil {
		return l.shellOpenFn(target)
	}
	return winapi.ShellExecuteOpen(target)
}

func (l *Launcher) startExe(fileName, rawArgs, workingDir string) error {
	if l != nil && l.startExeFn != nil {
		return l.startExeFn(fileName, rawArgs, workingDir)
	}
	return startExecutable(fileName, rawArgs, workingDir)
}

func startExecutable(fileName, rawArgs, workingDir string) error {
	absPath, err := filepath.Abs(strings.TrimSpace(fileName))
	if err != nil {
		absPath = strings.TrimSpace(fileName)
	}
	if _, err := os.Stat(absPath); err != nil {
		return fmt.Errorf("executable not found: %s", absPath)
	}

	var args []string
	if strings.TrimSpace(rawArgs) != "" {
		args = splitWindowsArgs(rawArgs)
	}

	cmd := exec.Command(absPath, args...)
	if strings.TrimSpace(workingDir) != "" {
		cmd.Dir = workingDir
	} else {
		cmd.Dir = filepath.Dir(absPath)
	}
	return cmd.Start()
}

func splitWindowsArgs(raw string) []string {
	var args []string
	var cur strings.Builder
	inQuote := false
	for _, r := range raw {
		switch r {
		case '"':
			inQuote = !inQuote
		case ' ', '\t':
			if inQuote {
				cur.WriteRune(r)
			} else if cur.Len() > 0 {
				args = append(args, cur.String())
				cur.Reset()
			}
		default:
			cur.WriteRune(r)
		}
	}
	if cur.Len() > 0 {
		args = append(args, cur.String())
	}
	return args
}
