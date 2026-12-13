package storage_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Davidjc13/OpenGameHUB/internal/application"
	"github.com/Davidjc13/OpenGameHUB/internal/domain"
	"github.com/Davidjc13/OpenGameHUB/internal/storage"
)

func TestGameRepositoryAdapter_FullPortLifecycle(t *testing.T) {
	db, err := storage.OpenGameDatabase(filepath.Join(t.TempDir(), "library.db"))
	if err != nil {
		t.Fatalf("OpenGameDatabase: %v", err)
	}
	defer db.Close()

	var repo application.GameRepository = storage.NewGameRepositoryAdapter(db)
	var colRepo application.CollectionRepository = storage.NewGameRepositoryAdapter(db)

	g1 := domain.UnifiedGame{
		Id:             "steam:400",
		Platform:       domain.PlatformSteam,
		PlatformGameId: "400",
		Title:          "Portal",
		IsInstalled:    true,
		LaunchSpec:     domain.ProtocolLaunch("steam://rungameid/400"),
	}
	if err := repo.UpsertGame(g1); err != nil {
		t.Fatalf("UpsertGame: %v", err)
	}

	if err := repo.SetCustomCover(g1.Id, `C:\Covers\portal.jpg`); err != nil {
		t.Fatalf("SetCustomCover: %v", err)
	}
	if err := repo.AddPlaytimeMinutes(g1.Id, 45); err != nil {
		t.Fatalf("AddPlaytimeMinutes: %v", err)
	}
	now := time.Now().UTC().Truncate(time.Second)
	if err := repo.RecordLauncherLaunch(g1.Id, now); err != nil {
		t.Fatalf("RecordLauncherLaunch: %v", err)
	}

	games, err := repo.GetAllGames()
	if err != nil || len(games) != 1 {
		t.Fatalf("GetAllGames: len=%d err=%v", len(games), err)
	}
	if !games[0].HasCustomCover || games[0].CoverPath != `C:\Covers\portal.jpg` {
		t.Fatalf("expected custom cover saved, got custom=%v path=%q", games[0].HasCustomCover, games[0].CoverPath)
	}
	if games[0].PlaytimeMinutes != 45 {
		t.Fatalf("expected 45 playtime minutes, got %d", games[0].PlaytimeMinutes)
	}

	if err := repo.ResetCustomCover(g1.Id); err != nil {
		t.Fatalf("ResetCustomCover: %v", err)
	}
	games, _ = repo.GetAllGames()
	if games[0].HasCustomCover || games[0].CoverPath != "" {
		t.Fatalf("expected custom cover cleared, got custom=%v path=%q", games[0].HasCustomCover, games[0].CoverPath)
	}

	col, err := colRepo.CreateCollection("Favorites Plus")
	if err != nil {
		t.Fatalf("CreateCollection: %v", err)
	}
	if err := colRepo.SetGameInCollection(g1.Id, col.Id, true); err != nil {
		t.Fatalf("SetGameInCollection(true): %v", err)
	}
	mems, err := colRepo.GetAllCollectionMemberships()
	if err != nil || len(mems[g1.Id]) != 1 || mems[g1.Id][0] != col.Id {
		t.Fatalf("unexpected memberships: %+v err=%v", mems, err)
	}
	if err := colRepo.SetGameInCollection(g1.Id, col.Id, false); err != nil {
		t.Fatalf("SetGameInCollection(false): %v", err)
	}
	mems, _ = colRepo.GetAllCollectionMemberships()
	if len(mems[g1.Id]) != 0 {
		t.Fatalf("expected empty membership after removal, got %+v", mems)
	}

	if err := repo.DeleteGame(g1.Id); err != nil {
		t.Fatalf("DeleteGame: %v", err)
	}
	if err := repo.SyncScannedGames([]domain.UnifiedGame{g1}); err != nil {
		t.Fatalf("SyncScannedGames: %v", err)
	}
	if err := repo.ClearAllGames(); err != nil {
		t.Fatalf("ClearAllGames: %v", err)
	}
	games, _ = repo.GetAllGames()
	if len(games) != 0 {
		t.Fatalf("expected 0 games after ClearAllGames, got %d", len(games))
	}
	repo.ReleaseUnusedMemory()
}

func TestSettingsService_ExportImportAndResetAll(t *testing.T) {
	dir := t.TempDir()
	settingsPath := filepath.Join(dir, "settings.json")
	secretsPath := filepath.Join(dir, "secrets.dat")
	exportPath := filepath.Join(dir, "prefs.json")

	db, err := storage.OpenGameDatabase(filepath.Join(dir, "library.db"))
	if err != nil {
		t.Fatalf("OpenGameDatabase: %v", err)
	}
	defer db.Close()

	svc := storage.NewSettingsService(settingsPath, secretsPath)
	svc.AttachDatabase(db)

	s := svc.Current()
	s.Language = "es"
	s.ThemeMode = domain.ThemeDark
	s.GridCardSize = 260
	s.SteamApiKey = "SECRET-KEY-123"
	if err := svc.Save(s); err != nil {
		t.Fatalf("Save: %v", err)
	}

	_ = db.UpsertGame(domain.UnifiedGame{
		Id:             "steam:620",
		Platform:       domain.PlatformSteam,
		PlatformGameId: "620",
		Title:          "Portal 2",
		LaunchSpec:     domain.ProtocolLaunch("steam://rungameid/620"),
	})
	_ = db.SetFavorite("steam:620", true)
	_ = db.UpsertGame(domain.UnifiedGame{
		Id:         "custom:local-indie",
		Platform:   domain.PlatformCustom,
		Title:      "My Local Indie",
		LaunchSpec: domain.ExecutableLaunch(`C:\Indie\game.exe`, ""),
	})
	_ = db.SetFavorite("custom:local-indie", true)
	col, _ := db.CreateCollection("Co-op")
	_ = db.AddGameToCollection(col.Id, "steam:620")

	if err := svc.ExportPreferences(exportPath); err != nil {
		t.Fatalf("ExportPreferences: %v", err)
	}
	exported, err := storage.ReadPreferencesFile(exportPath)
	if err != nil {
		t.Fatalf("ReadPreferencesFile: %v", err)
	}
	if len(exported.FavoriteGameIDs) != 1 || exported.FavoriteGameIDs[0] != "steam:620" {
		t.Fatalf("expected only non-custom favorite exported, got %v", exported.FavoriteGameIDs)
	}

	if err := svc.ResetAll(); err != nil {
		t.Fatalf("ResetAll: %v", err)
	}
	if svc.Current().Language != "" || svc.Current().SteamApiKey != "" {
		t.Fatalf("expected defaults after ResetAll, got %+v", svc.Current())
	}
	if _, err := os.Stat(secretsPath); !os.IsNotExist(err) {
		t.Fatalf("expected secrets.dat to be removed on ResetAll")
	}

	imported, err := svc.ImportPreferences(exportPath)
	if err != nil {
		t.Fatalf("ImportPreferences: %v", err)
	}
	if imported.Language != "es" || imported.ThemeMode != domain.ThemeDark || imported.GridCardSize != 260 {
		t.Fatalf("unexpected imported settings: %+v", imported)
	}
}
