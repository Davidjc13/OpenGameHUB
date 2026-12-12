package library

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Davidjc13/OpenGameHUB/internal/domain"
	"github.com/Davidjc13/OpenGameHUB/internal/winapi"
)

// LaunchGame executes the game's LaunchSpec with fallbacks mirroring C# GameLaunchService.
func LaunchGame(game domain.UnifiedGame) error {
	var errs []string

	if !game.LaunchSpec.IsEmpty() {
		if err := ExecuteLaunchSpec(game.LaunchSpec, game.InstallPath); err == nil {
			return nil
		} else {
			errs = append(errs, err.Error())
		}
	}

	if game.Platform == domain.PlatformSteam && strings.TrimSpace(game.PlatformGameId) != "" {
		if err := winapi.ShellExecuteOpen("steam://rungameid/" + strings.TrimSpace(game.PlatformGameId)); err == nil {
			return nil
		} else {
			errs = append(errs, err.Error())
		}
	}

	if game.InstallPath != "" {
		if exe := FindBestGameExecutable(game.InstallPath); exe != "" {
			if err := startExecutable(exe, "", game.InstallPath); err == nil {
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

func ExecuteLaunchSpec(spec domain.LaunchSpec, workingDir string) error {
	switch spec.Kind {
	case "protocol":
		return winapi.ShellExecuteOpen(spec.Value)
	case "executable":
		exe, args, _ := strings.Cut(spec.Value, "|")
		return startExecutable(exe, args, workingDir)
	case "launcher-args":
		launcher, args, ok := strings.Cut(spec.Value, "|")
		if !ok || strings.TrimSpace(launcher) == "" {
			return fmt.Errorf("invalid launcher-args format: %q", spec.Value)
		}
		return startExecutable(launcher, args, workingDir)
	default:
		return fmt.Errorf("unsupported launch kind: %q", spec.Kind)
	}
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

func FindBestGameExecutable(installPath string) string {
	entries, err := os.ReadDir(installPath)
	if err != nil {
		return ""
	}
	type candidate struct {
		path string
		size int64
	}
	var cands []candidate
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		if !strings.EqualFold(filepath.Ext(entry.Name()), ".exe") {
			continue
		}
		full := filepath.Join(installPath, entry.Name())
		if IsUtilityExecutable(full) {
			continue
		}
		if info, err := entry.Info(); err == nil {
			cands = append(cands, candidate{path: full, size: info.Size()})
		}
	}
	if len(cands) == 0 {
		return ""
	}
	sort.Slice(cands, func(i, j int) bool {
		return cands[i].size > cands[j].size
	})
	return cands[0].path
}

func IsUtilityExecutable(path string) bool {
	name := strings.ToLower(filepath.Base(path))
	for _, token := range []string{
		"unins", "install", "redist", "crash", "setup",
		"autorun", "uplayinstaller", "createdump", "dotnet",
	} {
		if strings.Contains(name, token) {
			return true
		}
	}
	return name == "unitycrashhandler64.exe" || name == "unitycrashhandler32.exe"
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
