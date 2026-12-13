package storage

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/Davidjc13/OpenGameHUB/internal/domain"
)

type SettingsService struct {
	mu           sync.RWMutex
	settingsPath string
	secrets      *SecretsStore
	db           *GameDatabase
	current      domain.AppSettings
}

func NewSettingsService(settingsPath, secretsPath string) *SettingsService {
	if settingsPath == "" {
		settingsPath = SettingsPath()
	}
	svc := &SettingsService{
		settingsPath: settingsPath,
		secrets:      NewSecretsStore(secretsPath),
	}
	svc.current = svc.load()
	return svc
}

// AttachDatabase optionally binds a GameDatabase so ExportPreferences and ImportPreferences
// also transfer favorites and user collections alongside UI settings.
func (s *SettingsService) AttachDatabase(db *GameDatabase) {
	s.mu.Lock()
	s.db = db
	s.mu.Unlock()
}

func (s *SettingsService) Current() domain.AppSettings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.current
}

func (s *SettingsService) Save(settings domain.AppSettings) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.saveLocked(settings)
}

func (s *SettingsService) saveLocked(settings domain.AppSettings) error {
	s.current = settings

	if err := s.secrets.Save(settings.Secrets()); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.settingsPath), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(settings.AppSettingsDocument, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.settingsPath, data, 0o600)
}

// ExportPreferences exports portable UI preferences (plus favorites and collections if a DB is attached) to path.
func (s *SettingsService) ExportPreferences(path string) error {
	s.mu.RLock()
	cur := s.current
	db := s.db
	s.mu.RUnlock()

	var (
		prefs PortablePreferences
		err   error
	)
	if db != nil {
		prefs, err = ExportPreferences(cur, db)
		if err != nil {
			return err
		}
	} else {
		prefs = PortablePreferences{
			Version:          PreferencesFormatVersion,
			Language:         cur.Language,
			ThemeMode:        cur.ThemeMode,
			UiFontScale:      cur.UiFontScale,
			CoverQualityMode: cur.CoverQualityMode,
			PageSlideEnabled: cur.PageSlideEnabled,
			LibraryViewMode:  cur.LibraryViewMode,
			GridCardSize:     cur.GridCardSize,
		}
	}
	return WritePreferencesFile(path, prefs)
}

// ImportPreferences reads portable preferences from path, updates and saves settings
// (plus favorites and collections if a DB is attached), and returns the updated AppSettings.
func (s *SettingsService) ImportPreferences(path string) (domain.AppSettings, error) {
	prefs, err := ReadPreferencesFile(path)
	if err != nil {
		return domain.AppSettings{}, err
	}

	s.mu.Lock()
	next := s.current
	db := s.db
	next.Language = prefs.Language
	next.ThemeMode = prefs.ThemeMode
	next.UiFontScale = prefs.UiFontScale
	next.CoverQualityMode = prefs.CoverQualityMode
	next.PageSlideEnabled = prefs.PageSlideEnabled
	next.LibraryViewMode = prefs.LibraryViewMode
	if prefs.GridCardSize > 0 {
		next.GridCardSize = prefs.GridCardSize
	}
	if err := s.saveLocked(next); err != nil {
		s.mu.Unlock()
		return domain.AppSettings{}, err
	}
	s.mu.Unlock()

	if db != nil {
		for _, favID := range prefs.FavoriteGameIDs {
			if !strings.HasPrefix(strings.ToLower(favID), "custom:") {
				_ = db.SetFavorite(favID, true)
			}
		}
		existingCols, _ := db.GetUserCollections()
		byName := make(map[string]string, len(existingCols))
		for _, c := range existingCols {
			byName[strings.ToLower(strings.TrimSpace(c.Name))] = c.Id
		}
		for _, col := range prefs.Collections {
			name := strings.TrimSpace(col.Name)
			if name == "" {
				continue
			}
			colID, ok := byName[strings.ToLower(name)]
			if !ok {
				created, err := db.CreateCollection(name)
				if err != nil {
					continue
				}
				colID = created.Id
				byName[strings.ToLower(name)] = colID
			}
			for _, gid := range col.GameIDs {
				if !strings.HasPrefix(strings.ToLower(gid), "custom:") {
					_ = db.AddGameToCollection(colID, gid)
				}
			}
		}
	}

	return next, nil
}

// ResetAll restores default settings and clears all encrypted secrets on disk.
func (s *SettingsService) ResetAll() error {
	return s.Save(domain.DefaultAppSettings())
}

func (s *SettingsService) load() domain.AppSettings {
	def := domain.DefaultAppSettings()
	raw, err := os.ReadFile(s.settingsPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return def
		}
		return def
	}

	var rawMap map[string]json.RawMessage
	if err := json.Unmarshal(raw, &rawMap); err != nil {
		return def
	}

	doc := def.AppSettingsDocument
	if err := json.Unmarshal(raw, &doc); err != nil {
		return def
	}

	// Preserve C# migration rules for older settings.json files
	if _, hasQuality := rawMap["CoverQualityMode"]; !hasQuality {
		if showRaw, ok := rawMap["ShowGridCovers"]; ok {
			var show bool
			if json.Unmarshal(showRaw, &show) == nil && !show {
				doc.CoverQualityMode = domain.CoverQualityNone
			} else {
				doc.CoverQualityMode = domain.CoverQualityLow
			}
		}
	}
	if _, hasStartup := rawMap["RefreshLibraryOnStartup"]; !hasStartup {
		doc.RefreshLibraryOnStartup = true
	}

	secrets, _ := s.secrets.Load()
	migrated := migrateLegacyPlaintextSecrets(rawMap, &secrets)

	settings := domain.AppSettings{
		AppSettingsDocument: doc,
		SteamApiKey:         secrets.SteamApiKey,
		IgdbClientSecret:    secrets.IgdbClientSecret,
		SteamGridDbApiKey:   secrets.SteamGridDbApiKey,
	}

	if migrated {
		_ = s.Save(settings)
	}
	return settings
}

func migrateLegacyPlaintextSecrets(rawMap map[string]json.RawMessage, secrets *domain.SettingsSecrets) bool {
	migrated := false
	readLegacy := func(key string) (string, bool) {
		raw, ok := rawMap[key]
		if !ok {
			return "", false
		}
		var v string
		if err := json.Unmarshal(raw, &v); err != nil {
			return "", false
		}
		return v, strings.TrimSpace(v) != ""
	}

	if strings.TrimSpace(secrets.SteamApiKey) == "" {
		if v, ok := readLegacy("SteamApiKey"); ok {
			secrets.SteamApiKey = v
			migrated = true
		}
	}
	if strings.TrimSpace(secrets.IgdbClientSecret) == "" {
		if v, ok := readLegacy("IgdbClientSecret"); ok {
			secrets.IgdbClientSecret = v
			migrated = true
		}
	}
	if strings.TrimSpace(secrets.SteamGridDbApiKey) == "" {
		if v, ok := readLegacy("SteamGridDbApiKey"); ok {
			secrets.SteamGridDbApiKey = v
			migrated = true
		}
	}
	return migrated
}
