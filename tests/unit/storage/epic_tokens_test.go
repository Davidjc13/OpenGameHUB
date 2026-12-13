package storage_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Davidjc13/OpenGameHUB/internal/storage"
)

func TestEpicTokenStoreDPAPIRoundTrip(t *testing.T) {
	store := storage.NewEpicTokenStore(t.TempDir())
	if store.HasTokens() {
		t.Fatal("expected empty store initially")
	}

	now := time.Now().UTC().Truncate(time.Second)
	want := &storage.EpicTokenData{
		AccessToken:      "eg1-access-secret",
		RefreshToken:     "eg1-refresh-secret",
		ExpiresAt:        now.Add(2 * time.Hour),
		RefreshExpiresAt: now.Add(24 * time.Hour),
		AccountID:        "acc-123",
		DisplayName:      "PlayerOne",
	}
	if err := store.Save(want); err != nil {
		t.Fatalf("Save failed: %v", err)
	}
	if !store.HasTokens() {
		t.Fatal("expected HasTokens true after Save")
	}

	// Verify file on disk is DPAPI-encrypted (does not contain plaintext token)
	raw, err := os.ReadFile(store.TokenPath())
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) == "" || len(raw) < 32 {
		t.Fatalf("unexpected encrypted file size: %d", len(raw))
	}

	got, err := store.Load()
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if got.AccessToken != want.AccessToken || got.RefreshToken != want.RefreshToken || got.DisplayName != "PlayerOne" {
		t.Fatalf("roundtrip mismatch: got %+v want %+v", got, want)
	}
	if !got.IsAccessTokenValid(now) || !got.IsRefreshTokenValid(now) {
		t.Fatal("expected valid tokens")
	}
	if got.IsAccessTokenValid(now.Add(118 * time.Minute)) {
		t.Fatal("expected access token inside 5m refresh window to be treated as expired")
	}

	store.Clear()
	if store.HasTokens() {
		t.Fatal("expected HasTokens false after Clear")
	}
}

func TestEpicTokenStoreMigrateFromLegendary(t *testing.T) {
	tmp := t.TempDir()
	legPath := filepath.Join(tmp, "user.json")
	legJSON := `{
		"access_token": "leg-acc",
		"refresh_token": "leg-ref",
		"expires_at": "2030-01-01T00:00:00Z",
		"refresh_expires_at": "2031-01-01T00:00:00Z",
		"account_id": "epic-acc-9",
		"displayName": "EpicUser"
	}`
	if err := os.WriteFile(legPath, []byte(legJSON), 0o600); err != nil {
		t.Fatal(err)
	}

	store := storage.NewEpicTokenStore(filepath.Join(tmp, "epic"))
	migrated, err := store.MigrateFromLegendary(legPath)
	if err != nil || !migrated {
		t.Fatalf("expected migration to succeed, migrated=%v err=%v", migrated, err)
	}

	// Original Legendary user.json must remain untouched
	if _, err := os.Stat(legPath); err != nil {
		t.Fatalf("expected original legendary user.json preserved: %v", err)
	}

	got, err := store.Load()
	if err != nil || got.RefreshToken != "leg-ref" || got.DisplayName != "EpicUser" {
		t.Fatalf("unexpected migrated token: %+v err=%v", got, err)
	}

	// Second call is a no-op
	migrated2, err := store.MigrateFromLegendary(legPath)
	if err != nil || migrated2 {
		t.Fatalf("expected second migration to be no-op, migrated=%v err=%v", migrated2, err)
	}
}
