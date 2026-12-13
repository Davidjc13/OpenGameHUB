package application

import (
	"strings"

	"github.com/Davidjc13/OpenGameHUB/internal/domain"
)

// SettingsUseCase manages reading, saving, resetting, and transferring user preferences.
type SettingsUseCase struct {
	store SettingsStore
}

func NewSettingsUseCase(store SettingsStore) *SettingsUseCase {
	return &SettingsUseCase{store: store}
}

func (u *SettingsUseCase) Current() domain.AppSettings {
	if u.store == nil {
		return domain.DefaultAppSettings()
	}
	return u.store.Current()
}

func (u *SettingsUseCase) Save(settings domain.AppSettings) error {
	if u.store == nil {
		return ErrNotConfigured
	}
	return u.store.Save(settings)
}

func (u *SettingsUseCase) ExportPreferences(path string) error {
	if u.store == nil {
		return ErrNotConfigured
	}
	if strings.TrimSpace(path) == "" {
		return ErrInvalidInput
	}
	return u.store.ExportPreferences(path)
}

func (u *SettingsUseCase) ImportPreferences(path string) (domain.AppSettings, error) {
	if u.store == nil {
		return domain.AppSettings{}, ErrNotConfigured
	}
	if strings.TrimSpace(path) == "" {
		return domain.AppSettings{}, ErrInvalidInput
	}
	return u.store.ImportPreferences(path)
}

func (u *SettingsUseCase) ResetAll() error {
	if u.store == nil {
		return ErrNotConfigured
	}
	return u.store.ResetAll()
}

// ResetOnboardingPrompts clears all dismissed onboarding prompt flags and persists the update.
func (u *SettingsUseCase) ResetOnboardingPrompts() (domain.AppSettings, error) {
	if u.store == nil {
		return domain.AppSettings{}, ErrNotConfigured
	}
	cur := u.store.Current()
	cur.DismissSteamApiKeyPrompt = false
	cur.DismissEaLibraryPrompt = false
	cur.DismissLegendaryPrompt = false
	if err := u.store.Save(cur); err != nil {
		return cur, err
	}
	return cur, nil
}
