package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// BuildCustomGame validates and constructs a UnifiedGame entity for a user-added executable.
func BuildCustomGame(title, executablePath string) (UnifiedGame, error) {
	exe := strings.TrimSpace(executablePath)
	if exe == "" {
		return UnifiedGame{}, fmt.Errorf("executable path is required")
	}
	absExe, err := filepath.Abs(exe)
	if err != nil {
		absExe = exe
	}
	st, err := os.Stat(absExe)
	if err != nil || st.IsDir() {
		return UnifiedGame{}, fmt.Errorf("executable not found: %s", absExe)
	}

	cleanTitle := strings.TrimSpace(title)
	if cleanTitle == "" {
		cleanTitle = strings.TrimSuffix(filepath.Base(absExe), filepath.Ext(absExe))
	}

	sum := sha256.Sum256([]byte(strings.ToLower(absExe)))
	id := "custom:" + hex.EncodeToString(sum[:])[:16]

	return UnifiedGame{
		Id:             id,
		Platform:       PlatformCustom,
		PlatformGameId: id,
		Title:          cleanTitle,
		IsInstalled:    true,
		InstallPath:    filepath.Dir(absExe),
		LaunchSpec:     ExecutableLaunch(absExe),
	}, nil
}
