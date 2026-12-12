package storage

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/Davidjc13/OpenGameHUB/internal/winapi"
)

type XboxLiveTokenData struct {
	AccessToken  string    `json:"accessToken"`
	RefreshToken string    `json:"refreshToken"`
	ExpiresIn    int       `json:"expiresIn"`
	CreationDate time.Time `json:"creationDate"`
	TokenType    string    `json:"tokenType"`
	UserID       string    `json:"userId"`
}

type XboxAuthorizationData struct {
	IssueInstant  string `json:"issueInstant"`
	NotAfter      string `json:"notAfter"`
	Token         string `json:"token"`
	DisplayClaims struct {
		Xui []struct {
			Uhs string `json:"uhs"`
			Xid string `json:"xid"`
			Gtg string `json:"gtg"`
		} `json:"xui"`
	} `json:"displayClaims"`
}

// XboxTokenStore manages DPAPI-encrypted Xbox tokens in %LocalAppData%\OpenGameHUB\xbox\,
// 100% compatible with C# XboxTokenStore.
type XboxTokenStore struct {
	dir string
}

func NewXboxTokenStore(dir string) *XboxTokenStore {
	if dir == "" {
		dir = XboxTokensDir()
	}
	return &XboxTokenStore{dir: dir}
}

func (s *XboxTokenStore) HasTokens() bool {
	return fileNonEmpty(filepath.Join(s.dir, "login.dat")) &&
		fileNonEmpty(filepath.Join(s.dir, "xsts.dat"))
}

func (s *XboxTokenStore) LoadLiveToken() (*XboxLiveTokenData, error) {
	var t XboxLiveTokenData
	if err := s.loadEncrypted("login.dat", &t); err != nil {
		return nil, err
	}
	return &t, nil
}

func (s *XboxTokenStore) SaveLiveToken(t *XboxLiveTokenData) error {
	return s.saveEncrypted("login.dat", t)
}

func (s *XboxTokenStore) LoadXstsToken() (*XboxAuthorizationData, error) {
	var t XboxAuthorizationData
	if err := s.loadEncrypted("xsts.dat", &t); err != nil {
		return nil, err
	}
	return &t, nil
}

func (s *XboxTokenStore) SaveXstsToken(t *XboxAuthorizationData) error {
	return s.saveEncrypted("xsts.dat", t)
}

func (s *XboxTokenStore) Clear() {
	for _, name := range []string{"login.dat", "xsts.dat", "xsts-licensing.dat"} {
		_ = os.Remove(filepath.Join(s.dir, name))
	}
}

func (s *XboxTokenStore) loadEncrypted(name string, dst any) error {
	raw, err := os.ReadFile(filepath.Join(s.dir, name))
	if err != nil {
		return err
	}
	plain, err := winapi.UnprotectData(raw)
	if err != nil {
		return err
	}
	return json.Unmarshal(plain, dst)
}

func (s *XboxTokenStore) saveEncrypted(name string, value any) error {
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return err
	}
	plain, err := json.Marshal(value)
	if err != nil {
		return err
	}
	enc, err := winapi.ProtectData(plain)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(s.dir, name), enc, 0o600)
}

func fileNonEmpty(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir() && st.Size() > 0 && !errors.Is(err, os.ErrNotExist)
}
