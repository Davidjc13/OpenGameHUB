package storage

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"github.com/Davidjc13/OpenGameHUB/internal/domain"
	"github.com/Davidjc13/OpenGameHUB/internal/winapi"
)

const secretsEnvelopeVersion = 1

type secretsEnvelope struct {
	Version int                    `json:"version"`
	Secrets domain.SettingsSecrets `json:"secrets"`
}

// SecretsStore manages DPAPI-encrypted API secrets in secrets.dat,
// byte-for-byte compatible with C# SettingsSecretsStore.
type SecretsStore struct {
	path string
}

func NewSecretsStore(path string) *SecretsStore {
	if path == "" {
		path = SecretsPath()
	}
	return &SecretsStore{path: path}
}

func (s *SecretsStore) Load() (domain.SettingsSecrets, error) {
	raw, err := os.ReadFile(s.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return domain.SettingsSecrets{}, nil
		}
		return domain.SettingsSecrets{}, err
	}

	plain, err := winapi.UnprotectData(raw)
	if err != nil {
		return domain.SettingsSecrets{}, err
	}

	var env secretsEnvelope
	if err := json.Unmarshal(plain, &env); err == nil && env.Version == secretsEnvelopeVersion {
		return env.Secrets, nil
	}

	// Legacy unversioned JSON fallback
	var legacy domain.SettingsSecrets
	if err := json.Unmarshal(plain, &legacy); err != nil {
		return domain.SettingsSecrets{}, err
	}
	return legacy, nil
}

func (s *SecretsStore) Save(secrets domain.SettingsSecrets) error {
	if secrets.IsEmpty() {
		if err := os.Remove(s.path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}

	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}

	env := secretsEnvelope{
		Version: secretsEnvelopeVersion,
		Secrets: secrets,
	}
	plain, err := json.Marshal(env)
	if err != nil {
		return err
	}

	protected, err := winapi.ProtectData(plain)
	if err != nil {
		return err
	}

	return os.WriteFile(s.path, protected, 0o600)
}
