package storage_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Davidjc13/OpenGameHUB/internal/domain"
	"github.com/Davidjc13/OpenGameHUB/internal/storage"
)

func TestGameDatabase_SyncPreservesFavoritesCoversAndCollections(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "library.db")
	db, err := storage.OpenGameDatabase(dbPath)
	if err != nil {
		t.Fatalf("OpenGameDatabase failed: %v", err)
	}
	defer db.Close()

	now := time.Now().UTC().Truncate(time.Millisecond)
	initial := []domain.UnifiedGame{
		{
			Id:             "steam:620",
			Platform:       domain.PlatformSteam,
			PlatformGameId: "620",
			Title:          "Portal 2",
			IsInstalled:    true,
			InstallPath:    `C:\Games\Portal2`,
			CoverPath:      `C:\Covers\portal2.jpg`,
			HasCustomCover: true,
			LastPlayed:     &now,
			LaunchSpec:     domain.ProtocolLaunch("steam://rungameid/620"),
		},
		{
			Id:             "epic:legendary:OldGame",
			Platform:       domain.PlatformEpic,
			PlatformGameId: "OldGame",
			Title:          "Removed Game",
			IsInstalled:    false,
			LaunchSpec:     domain.ProtocolLaunch("com.epicgames.launcher://apps/OldGame"),
		},
	}

	if err := db.UpsertGames(initial); err != nil {
		t.Fatalf("UpsertGames failed: %v", err)
	}
	if err := db.SetFavorite("steam:620", true); err != nil {
		t.Fatalf("SetFavorite failed: %v", err)
	}

	col, err := db.CreateCollection("Classics")
	if err != nil {
		t.Fatalf("CreateCollection failed: %v", err)
	}
	if err := db.AddGameToCollection(col.Id, "steam:620"); err != nil {
		t.Fatalf("AddGameToCollection failed: %v", err)
	}
	if err := db.AddGameToCollection(col.Id, "epic:legendary:OldGame"); err != nil {
		t.Fatalf("AddGameToCollection failed: %v", err)
	}

	// Re-sync with only Portal 2 (without cover/favorite/lastPlayed populated by scanner)
	scanned := []domain.UnifiedGame{
		{
			Id:             "steam:620",
			Platform:       domain.PlatformSteam,
			PlatformGameId: "620",
			Title:          "Portal 2",
			IsInstalled:    true,
			InstallPath:    `C:\Games\Portal2`,
			LaunchSpec:     domain.ProtocolLaunch("steam://rungameid/620"),
		},
	}

	if err := db.SyncScannedGames(scanned, strings.TrimSpace); err != nil {
		t.Fatalf("SyncScannedGames failed: %v", err)
	}

	got, err := db.GetAllGames()
	if err != nil {
		t.Fatalf("GetAllGames failed: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("expected 1 game after pruning, got %d", len(got))
	}
	g := got[0]
	if !g.IsFavorite {
		t.Errorf("expected favorite to be preserved")
	}
	if !g.HasCustomCover || g.CoverPath != `C:\Covers\portal2.jpg` {
		t.Errorf("expected custom cover to be preserved, got custom=%v path=%q", g.HasCustomCover, g.CoverPath)
	}
	if g.LastPlayed == nil {
		t.Errorf("expected last_played to be preserved")
	}

	colIDs, err := db.GetCollectionGameIDs(col.Id)
	if err != nil {
		t.Fatalf("GetCollectionGameIDs failed: %v", err)
	}
	if _, ok := colIDs["steam:620"]; !ok {
		t.Errorf("expected steam:620 to remain in collection")
	}
	if _, ok := colIDs["epic:legendary:OldGame"]; ok {
		t.Errorf("expected removed game to be pruned from collection")
	}
}

func TestSecretsStore_DPAPIRoundTrip(t *testing.T) {
	secretsPath := filepath.Join(t.TempDir(), "secrets.dat")
	store := storage.NewSecretsStore(secretsPath)

	want := domain.SettingsSecrets{
		SteamApiKey:       "STEAM-KEY-1234",
		IgdbClientSecret:  "IGDB-SECRET-5678",
		SteamGridDbApiKey: "SGDB-KEY-9012",
	}

	if err := store.Save(want); err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	raw, err := os.ReadFile(secretsPath)
	if err != nil {
		t.Fatalf("ReadFile failed: %v", err)
	}
	if strings.Contains(string(raw), "STEAM-KEY-1234") {
		t.Fatalf("secrets.dat must be encrypted with DPAPI, found plaintext")
	}

	got, err := store.Load()
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if got != want {
		t.Fatalf("round-trip mismatch: got %+v, want %+v", got, want)
	}
}

func TestSettingsService_MigratesLegacyPlaintextSecretsAndShowGridCovers(t *testing.T) {
	dir := t.TempDir()
	settingsPath := filepath.Join(dir, "settings.json")
	secretsPath := filepath.Join(dir, "secrets.dat")

	legacy := map[string]any{
		"Language":       "es",
		"ShowGridCovers": false,
		"SteamApiKey":    "LEGACY-KEY",
		"SteamId":        "76561198000000000",
	}
	raw, _ := json.Marshal(legacy)
	if err := os.WriteFile(settingsPath, raw, 0o600); err != nil {
		t.Fatalf("write legacy settings: %v", err)
	}

	svc := storage.NewSettingsService(settingsPath, secretsPath)
	cur := svc.Current()

	if cur.CoverQualityMode != domain.CoverQualityNone {
		t.Errorf("expected CoverQualityNone from ShowGridCovers=false, got %v", cur.CoverQualityMode)
	}
	if !cur.RefreshLibraryOnStartup {
		t.Errorf("expected RefreshLibraryOnStartup=true when missing in legacy JSON")
	}
	if cur.SteamApiKey != "LEGACY-KEY" {
		t.Errorf("expected migrated SteamApiKey, got %q", cur.SteamApiKey)
	}

	// Ensure plaintext key was stripped from settings.json
	after, _ := os.ReadFile(settingsPath)
	if strings.Contains(string(after), "LEGACY-KEY") {
		t.Errorf("expected SteamApiKey to be removed from settings.json after migration")
	}
}
