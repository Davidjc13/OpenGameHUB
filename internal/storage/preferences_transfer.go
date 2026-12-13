package storage

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/Davidjc13/OpenGameHUB/internal/domain"
)

const PreferencesFormatVersion = 1

type PortableCollection struct {
	Name    string   `json:"Name"`
	GameIDs []string `json:"GameIds"`
}

// PortablePreferences matches OpenGameHUB-preferences.json (no API secrets or custom:* games).
type PortablePreferences struct {
	Version          int                     `json:"Version"`
	Language         string                  `json:"Language"`
	ThemeMode        domain.ThemeMode        `json:"ThemeMode"`
	UiFontScale      domain.UiFontScale      `json:"UiFontScale"`
	CoverQualityMode domain.CoverQualityMode `json:"CoverQualityMode"`
	PageSlideEnabled bool                    `json:"PageSlideEnabled"`
	LibraryViewMode  domain.LibraryViewMode  `json:"LibraryViewMode"`
	GridCardSize     float64                 `json:"GridCardSize"`
	FavoriteGameIDs  []string                `json:"FavoriteGameIds"`
	Collections      []PortableCollection    `json:"Collections"`
}

func ExportPreferences(settings domain.AppSettings, db *GameDatabase) (PortablePreferences, error) {
	games, err := db.GetAllGames()
	if err != nil {
		return PortablePreferences{}, err
	}
	var favs []string
	for _, g := range games {
		if g.IsFavorite && !strings.HasPrefix(strings.ToLower(g.Id), "custom:") {
			favs = append(favs, g.Id)
		}
	}

	cols, err := db.GetUserCollections()
	if err != nil {
		return PortablePreferences{}, err
	}
	var portableCols []PortableCollection
	for _, c := range cols {
		idSet, _ := db.GetCollectionGameIDs(c.Id)
		ids := make([]string, 0, len(idSet))
		for id := range idSet {
			if !strings.HasPrefix(strings.ToLower(id), "custom:") {
				ids = append(ids, id)
			}
		}
		portableCols = append(portableCols, PortableCollection{Name: c.Name, GameIDs: ids})
	}

	return PortablePreferences{
		Version:          PreferencesFormatVersion,
		Language:         settings.Language,
		ThemeMode:        settings.ThemeMode,
		UiFontScale:      settings.UiFontScale,
		CoverQualityMode: settings.CoverQualityMode,
		PageSlideEnabled: settings.PageSlideEnabled,
		LibraryViewMode:  settings.LibraryViewMode,
		GridCardSize:     settings.GridCardSize,
		FavoriteGameIDs:  favs,
		Collections:      portableCols,
	}, nil
}

func WritePreferencesFile(path string, prefs PortablePreferences) error {
	raw, err := json.MarshalIndent(prefs, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0o600)
}

func ReadPreferencesFile(path string) (PortablePreferences, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return PortablePreferences{}, err
	}
	var prefs PortablePreferences
	if err := json.Unmarshal(raw, &prefs); err != nil {
		return PortablePreferences{}, err
	}
	if prefs.Version > PreferencesFormatVersion {
		return PortablePreferences{}, fmt.Errorf("unsupported preferences version %d (max %d)", prefs.Version, PreferencesFormatVersion)
	}
	return prefs, nil
}
