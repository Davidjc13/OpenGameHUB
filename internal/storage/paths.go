package storage

import (
	"os"
	"path/filepath"
	"strings"
)

// AppDataDir returns %LocalAppData%\OpenGameHUB (identical to the C# app).
func AppDataDir() string {
	base := os.Getenv("LOCALAPPDATA")
	if strings.TrimSpace(base) == "" {
		home, _ := os.UserHomeDir()
		base = filepath.Join(home, "AppData", "Local")
	}
	return filepath.Join(base, "OpenGameHUB")
}

func LibraryDBPath() string {
	return filepath.Join(AppDataDir(), "library.db")
}

func SettingsPath() string {
	return filepath.Join(AppDataDir(), "settings.json")
}

func SecretsPath() string {
	return filepath.Join(AppDataDir(), "secrets.dat")
}

func CoversDir() string {
	return filepath.Join(AppDataDir(), "covers")
}

func ToolsDir() string {
	return filepath.Join(AppDataDir(), "tools")
}

func LogsDir() string {
	return filepath.Join(AppDataDir(), "logs")
}

func XboxTokensDir() string {
	return filepath.Join(AppDataDir(), "xbox")
}

func EpicTokensDir() string {
	return filepath.Join(AppDataDir(), "epic")
}

// SanitizeFileName mirrors C# CoverPathHelper.SanitizeFileName (replaces Windows invalid filename chars with '_').
func SanitizeFileName(value string) string {
	var b strings.Builder
	b.Grow(len(value))
	for _, r := range value {
		if r < 32 || strings.ContainsRune(`<>:"/\|?*`, r) {
			b.WriteByte('_')
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func CoverCachePath(gameID string) string {
	return filepath.Join(CoversDir(), SanitizeFileName(gameID)+".jpg")
}
