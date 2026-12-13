package application

import (
	"path/filepath"
	"strings"

	"github.com/Davidjc13/OpenGameHUB/internal/domain"
)

// CustomGameUseCase handles user-added custom executable games and installed program discovery.
type CustomGameUseCase struct {
	games   GameWriter
	scanner InstalledProgramScanner
}

func NewCustomGameUseCase(games GameWriter, scanner InstalledProgramScanner) *CustomGameUseCase {
	return &CustomGameUseCase{
		games:   games,
		scanner: scanner,
	}
}

// BuildCustomGame resolves shortcuts when applicable and builds a validated PlatformCustom game entity.
func (u *CustomGameUseCase) BuildCustomGame(title, executablePath string) (domain.UnifiedGame, error) {
	exe := strings.TrimSpace(executablePath)
	if exe != "" && strings.EqualFold(filepath.Ext(exe), ".lnk") && u.scanner != nil {
		if resolved, err := u.scanner.ResolveShortcut(exe); err == nil && strings.TrimSpace(resolved) != "" {
			if strings.TrimSpace(title) == "" {
				title = strings.TrimSuffix(filepath.Base(exe), filepath.Ext(exe))
			}
			exe = resolved
		}
	}
	return domain.BuildCustomGame(title, exe)
}

// AddCustomGame validates, constructs, and persists a custom executable game.
func (u *CustomGameUseCase) AddCustomGame(title, executablePath string) (domain.UnifiedGame, error) {
	if u.games == nil {
		return domain.UnifiedGame{}, ErrNotConfigured
	}
	game, err := u.BuildCustomGame(title, executablePath)
	if err != nil {
		return domain.UnifiedGame{}, err
	}
	if err := u.games.UpsertGame(game); err != nil {
		return domain.UnifiedGame{}, err
	}
	return game, nil
}

// DeleteCustomGame removes a custom game by ID.
func (u *CustomGameUseCase) DeleteCustomGame(gameID string) error {
	if u.games == nil {
		return ErrNotConfigured
	}
	if strings.TrimSpace(gameID) == "" {
		return ErrInvalidInput
	}
	return u.games.DeleteGame(gameID)
}

// ScanInstalledPrograms enumerates installed desktop applications via the injected scanner.
func (u *CustomGameUseCase) ScanInstalledPrograms() []InstalledProgram {
	if u.scanner == nil {
		return nil
	}
	return u.scanner.ScanInstalledPrograms()
}

// ResolveShortcut resolves a Windows .lnk shortcut path to its target executable.
func (u *CustomGameUseCase) ResolveShortcut(path string) (string, error) {
	if u.scanner == nil {
		return "", ErrNotConfigured
	}
	if strings.TrimSpace(path) == "" {
		return "", ErrInvalidInput
	}
	return u.scanner.ResolveShortcut(path)
}
