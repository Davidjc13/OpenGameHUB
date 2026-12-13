package storage

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Davidjc13/OpenGameHUB/internal/winapi"
)

// EpicTokenData holds OAuth2 session tokens for the native Go Epic Games client.
// Persisted exclusively in DPAPI-encrypted %LocalAppData%\OpenGameHUB\epic\tokens.dat.
type EpicTokenData struct {
	AccessToken      string    `json:"accessToken"`
	RefreshToken     string    `json:"refreshToken"`
	ExpiresAt        time.Time `json:"expiresAt"`
	RefreshExpiresAt time.Time `json:"refreshExpiresAt"`
	AccountID        string    `json:"accountId"`
	DisplayName      string    `json:"displayName"`
}

func (t *EpicTokenData) IsAccessTokenValid(now time.Time) bool {
	if t == nil || strings.TrimSpace(t.AccessToken) == "" {
		return false
	}
	if t.ExpiresAt.IsZero() {
		return false
	}
	return now.Add(5 * time.Minute).Before(t.ExpiresAt)
}

func (t *EpicTokenData) IsRefreshTokenValid(now time.Time) bool {
	if t == nil || strings.TrimSpace(t.RefreshToken) == "" {
		return false
	}
	if t.RefreshExpiresAt.IsZero() {
		return true
	}
	return now.Before(t.RefreshExpiresAt)
}

// EpicTokenStore manages DPAPI-encrypted Epic OAuth tokens in %LocalAppData%\OpenGameHUB\epic\.
type EpicTokenStore struct {
	dir string
}

func NewEpicTokenStore(dir string) *EpicTokenStore {
	if dir == "" {
		dir = EpicTokensDir()
	}
	return &EpicTokenStore{dir: dir}
}

// TokenPath returns the on-disk path of the DPAPI-encrypted Epic tokens file.
func (s *EpicTokenStore) TokenPath() string {
	return filepath.Join(s.dir, "tokens.dat")
}

func (s *EpicTokenStore) tokenPath() string {
	return s.TokenPath()
}

func (s *EpicTokenStore) HasTokens() bool {
	return fileNonEmpty(s.tokenPath())
}

func (s *EpicTokenStore) Load() (*EpicTokenData, error) {
	raw, err := os.ReadFile(s.tokenPath())
	if err != nil {
		return nil, err
	}
	plain, err := winapi.UnprotectData(raw)
	if err != nil {
		return nil, err
	}
	var t EpicTokenData
	if err := json.Unmarshal(plain, &t); err != nil {
		return nil, err
	}
	return &t, nil
}

func (s *EpicTokenStore) Save(t *EpicTokenData) error {
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return err
	}
	plain, err := json.Marshal(t)
	if err != nil {
		return err
	}
	enc, err := winapi.ProtectData(plain)
	if err != nil {
		return err
	}
	return os.WriteFile(s.tokenPath(), enc, 0o600)
}

func (s *EpicTokenStore) Clear() {
	_ = os.Remove(s.tokenPath())
}

// DefaultLegendaryUserPath returns %LEGENDARY_CONFIG_PATH%\user.json or ~/.config/legendary/user.json.
func DefaultLegendaryUserPath() string {
	cfgDir := strings.TrimSpace(os.Getenv("LEGENDARY_CONFIG_PATH"))
	if cfgDir == "" {
		home, _ := os.UserHomeDir()
		cfgDir = filepath.Join(home, ".config", "legendary")
	}
	return filepath.Join(cfgDir, "user.json")
}

// MigrateFromLegendary performs a one-time non-destructive import from Legendary's user.json
// into the DPAPI-encrypted EpicTokenStore if no tokens.dat exists yet.
// Returns true if credentials were imported.
func (s *EpicTokenStore) MigrateFromLegendary(legendaryUserPath string) (bool, error) {
	if s.HasTokens() {
		return false, nil
	}
	if strings.TrimSpace(legendaryUserPath) == "" {
		legendaryUserPath = DefaultLegendaryUserPath()
	}
	raw, err := os.ReadFile(legendaryUserPath)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}

	var doc struct {
		AccessToken      string `json:"access_token"`
		RefreshToken     string `json:"refresh_token"`
		ExpiresAt        string `json:"expires_at"`
		RefreshExpiresAt string `json:"refresh_expires_at"`
		AccountID        string `json:"account_id"`
		DisplayName      string `json:"displayName"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return false, err
	}
	if strings.TrimSpace(doc.RefreshToken) == "" {
		return false, nil
	}

	exp, _ := time.Parse(time.RFC3339, strings.TrimSpace(doc.ExpiresAt))
	refExp, _ := time.Parse(time.RFC3339, strings.TrimSpace(doc.RefreshExpiresAt))
	tok := &EpicTokenData{
		AccessToken:      strings.TrimSpace(doc.AccessToken),
		RefreshToken:     strings.TrimSpace(doc.RefreshToken),
		ExpiresAt:        exp,
		RefreshExpiresAt: refExp,
		AccountID:        strings.TrimSpace(doc.AccountID),
		DisplayName:      strings.TrimSpace(doc.DisplayName),
	}
	if err := s.Save(tok); err != nil {
		return false, err
	}
	return true, nil
}
