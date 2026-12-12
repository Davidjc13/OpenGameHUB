package storage

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/Davidjc13/OpenGameHUB/internal/domain"
)

type SettingsService struct {
	settingsPath string
	secrets      *SecretsStore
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

func (s *SettingsService) Current() domain.AppSettings {
	return s.current
}

func (s *SettingsService) Save(settings domain.AppSettings) error {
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
