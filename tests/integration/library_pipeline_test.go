package integration_test

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Davidjc13/OpenGameHUB/internal/application"
	"github.com/Davidjc13/OpenGameHUB/internal/covers"
	"github.com/Davidjc13/OpenGameHUB/internal/domain"
	"github.com/Davidjc13/OpenGameHUB/internal/storage"
)

type stubInstalledScanner struct {
	plat  domain.Platform
	games []domain.UnifiedGame
}

func (s *stubInstalledScanner) Platform() domain.Platform { return s.plat }
func (s *stubInstalledScanner) ScanInstalled(context.Context) ([]domain.UnifiedGame, error) {
	out := make([]domain.UnifiedGame, len(s.games))
	copy(out, s.games)
	return out, nil
}

type stubCloudProvider struct {
	plat      domain.Platform
	available bool
	games     []domain.UnifiedGame
}

func (p *stubCloudProvider) Platform() domain.Platform           { return p.plat }
func (p *stubCloudProvider) IsAvailable(domain.AppSettings) bool { return p.available }
func (p *stubCloudProvider) FetchCloudGames(context.Context, domain.AppSettings, []domain.UnifiedGame) ([]domain.UnifiedGame, error) {
	out := make([]domain.UnifiedGame, len(p.games))
	copy(out, p.games)
	return out, nil
}

func TestLibraryPipeline_EndToEnd(t *testing.T) {
	t.Setenv("OPENGAMEHUB_NO_POST_SYNC_TRIM", "1")
	t.Setenv("OPENGAMEHUB_NO_POST_SYNC_IDLE", "1")

	root := t.TempDir()
	dbPath := filepath.Join(root, "library.db")
	settingsPath := filepath.Join(root, "settings.json")
	secretsPath := filepath.Join(root, "secrets.dat")
	coverCacheDir := filepath.Join(root, "covers")
	exportPath := filepath.Join(root, "OpenGameHUB-preferences.json")

	// Wire real SQLite, real SettingsService (with DB attached), and real MetadataService.
	db, err := storage.OpenGameDatabase(dbPath)
	if err != nil {
		t.Fatalf("OpenGameDatabase: %v", err)
	}
	defer db.Close()

	repo := storage.NewGameRepositoryAdapter(db)
	settingsSvc := storage.NewSettingsService(settingsPath, secretsPath)
	settingsSvc.AttachDatabase(db)
	coverSvc := covers.NewMetadataServiceWithSources(repo, settingsSvc, coverCacheDir)

	steamInstallDir := filepath.Join(root, "SteamLibrary", "Portal 2")
	if err := os.MkdirAll(steamInstallDir, 0o755); err != nil {
		t.Fatalf("mkdir steamInstallDir: %v", err)
	}

	older := time.Date(2026, 2, 10, 10, 0, 0, 0, time.UTC)
	newer := time.Date(2026, 5, 15, 19, 30, 0, 0, time.UTC)

	steamScanner := &stubInstalledScanner{
		plat: domain.PlatformSteam,
		games: []domain.UnifiedGame{
			{
				Id:              "steam:path:portal2",
				Platform:        domain.PlatformSteam,
				PlatformGameId:  "620",
				Title:           "Portal 2",
				IsInstalled:     true,
				InstallPath:     steamInstallDir,
				PlaytimeMinutes: 45,
				LastPlayed:      &older,
				LaunchSpec:      domain.ProtocolLaunch("steam://rungameid/620"),
			},
		},
	}

	steamCloud := &stubCloudProvider{
		plat:      domain.PlatformSteam,
		available: true,
		games: []domain.UnifiedGame{
			{
				Id:              "steam:620",
				Platform:        domain.PlatformSteam,
				PlatformGameId:  "620",
				Title:           "Portal 2",
				IsInstalled:     false,
				PlaytimeMinutes: 240,
				LastPlayed:      &newer,
				LaunchSpec:      domain.ProtocolLaunch("steam://rungameid/620"),
			},
			{
				Id:             "steam:400",
				Platform:       domain.PlatformSteam,
				PlatformGameId: "400",
				Title:          "Portal",
				IsInstalled:    false,
				LaunchSpec:     domain.ProtocolLaunch("steam://rungameid/400"),
			},
		},
	}

	epicCloud := &stubCloudProvider{
		plat:      domain.PlatformEpic,
		available: true,
		games: []domain.UnifiedGame{
			{
				Id:             "epic:legendary:AlanWake2",
				Platform:       domain.PlatformEpic,
				PlatformGameId: "AlanWake2",
				Title:          "Alan Wake 2",
				IsInstalled:    false,
				LaunchSpec:     domain.ProtocolLaunch("com.epicgames.launcher://apps/AlanWake2"),
			},
		},
	}

	libUC := application.NewLibraryUseCase(application.LibraryDeps{
		Games:          repo,
		Settings:       settingsSvc,
		Covers:         coverSvc,
		Scanners:       []application.InstalledScanner{steamScanner},
		CloudProviders: []application.CloudLibraryProvider{steamCloud, epicCloud},
	})
	colUC := application.NewCollectionUseCase(repo)
	customUC := application.NewCustomGameUseCase(repo, nil)
	settingsUC := application.NewSettingsUseCase(settingsSvc)

	// 1. Refresh -> Deduplicate (installed + cloud Portal 2 collapse) -> Persist
	refreshed, stats, err := libUC.RefreshLibrary(context.Background())
	if err != nil {
		t.Fatalf("RefreshLibrary #1 failed: %v", err)
	}
	if stats.TotalGames != 3 || stats.InstalledGames != 1 || stats.CloudGames != 2 {
		t.Fatalf("unexpected RefreshLibrary #1 stats: %+v", stats)
	}
	if len(refreshed) != 3 {
		t.Fatalf("expected 3 deduplicated games, got %d", len(refreshed))
	}

	// Verify Portal 2 deduplicated into the installed entry with merged cloud playtime & last played.
	portal2 := findGameByID(t, refreshed, "steam:path:portal2")
	if !portal2.IsInstalled || portal2.PlaytimeMinutes != 240 || portal2.LastPlayed == nil || !portal2.LastPlayed.Equal(newer) {
		t.Fatalf("unexpected deduplicated Portal 2: %+v", portal2)
	}

	// 2. LoadCachedGames reconciles cached cover on disk and matches persisted state.
	portal2CachePath := coverSvc.CachePathFor("steam:path:portal2")
	if err := os.MkdirAll(filepath.Dir(portal2CachePath), 0o755); err != nil {
		t.Fatalf("mkdir coverCacheDir: %v", err)
	}
	img := image.NewRGBA(image.Rect(0, 0, 16, 24))
	for y := 0; y < 24; y++ {
		for x := 0; x < 16; x++ {
			img.Set(x, y, color.RGBA{R: 32, G: 96, B: 200, A: 255})
		}
	}
	var jpgBuf bytes.Buffer
	if err := jpeg.Encode(&jpgBuf, img, &jpeg.Options{Quality: 85}); err != nil {
		t.Fatalf("encode test cover jpeg: %v", err)
	}
	if err := os.WriteFile(portal2CachePath, jpgBuf.Bytes(), 0o600); err != nil {
		t.Fatalf("write test cover jpeg: %v", err)
	}

	cached, err := libUC.LoadCachedGames()
	if err != nil {
		t.Fatalf("LoadCachedGames failed: %v", err)
	}
	if len(cached) != 3 {
		t.Fatalf("expected 3 cached games, got %d", len(cached))
	}
	cachedPortal2 := findGameByID(t, cached, "steam:path:portal2")
	if cachedPortal2.CoverPath != portal2CachePath {
		t.Fatalf("expected reconciled cover path %q, got %q", portal2CachePath, cachedPortal2.CoverPath)
	}

	// 3. Set Favorite + create Collection & add membership, then add a Custom Game.
	if err := libUC.ToggleFavorite("steam:path:portal2", true); err != nil {
		t.Fatalf("ToggleFavorite failed: %v", err)
	}
	col, err := colUC.Create("Puzzle Classics")
	if err != nil {
		t.Fatalf("Create collection failed: %v", err)
	}
	if err := colUC.SetMembership("steam:path:portal2", col.Id, true); err != nil {
		t.Fatalf("SetMembership failed: %v", err)
	}

	customExeDir := filepath.Join(root, "IndieGame")
	if err := os.MkdirAll(customExeDir, 0o755); err != nil {
		t.Fatalf("mkdir customExeDir: %v", err)
	}
	customExe := filepath.Join(customExeDir, "MyIndie.exe")
	if err := os.WriteFile(customExe, []byte("MZ"), 0o600); err != nil {
		t.Fatalf("write customExe: %v", err)
	}

	customGame, err := customUC.AddCustomGame("My Indie Adventure", customExe)
	if err != nil {
		t.Fatalf("AddCustomGame failed: %v", err)
	}
	if customGame.Platform != domain.PlatformCustom || customGame.Title != "My Indie Adventure" {
		t.Fatalf("unexpected custom game: %+v", customGame)
	}

	// 4. Re-sync (rescan) must preserve Favorites, Collections, and Custom Games.
	resynced, resyncStats, err := libUC.RefreshLibrary(context.Background())
	if err != nil {
		t.Fatalf("RefreshLibrary #2 failed: %v", err)
	}
	if resyncStats.TotalGames != 4 || resyncStats.InstalledGames != 2 {
		t.Fatalf("expected 4 total (2 installed incl. custom) after resync, got %+v", resyncStats)
	}
	resyncedPortal2 := findGameByID(t, resynced, "steam:path:portal2")
	if !resyncedPortal2.IsFavorite {
		t.Fatalf("expected Portal 2 favorite preserved across resync")
	}
	_ = findGameByID(t, resynced, customGame.Id)

	memSet, err := colUC.MembershipSet()
	if err != nil {
		t.Fatalf("MembershipSet failed: %v", err)
	}
	if _, ok := memSet["steam:path:portal2"][col.Id]; !ok {
		t.Fatalf("expected Portal 2 membership in %q preserved across resync, got %+v", col.Id, memSet)
	}

	// 5. Delete custom game and verify removal.
	if err := customUC.DeleteCustomGame(customGame.Id); err != nil {
		t.Fatalf("DeleteCustomGame failed: %v", err)
	}
	afterDelete, err := libUC.LoadCachedGames()
	if err != nil {
		t.Fatalf("LoadCachedGames after delete failed: %v", err)
	}
	if len(afterDelete) != 3 {
		t.Fatalf("expected 3 games after deleting custom game, got %d", len(afterDelete))
	}

	// 6. Export / Reset / Import Preferences round-trip (settings + favorites + collections).
	curSettings := settingsUC.Current()
	curSettings.Language = "es"
	curSettings.ThemeMode = domain.ThemeDark
	curSettings.GridCardSize = 240
	curSettings.LibraryViewMode = domain.ViewModeList
	if err := settingsUC.Save(curSettings); err != nil {
		t.Fatalf("Save settings failed: %v", err)
	}

	if err := settingsUC.ExportPreferences(exportPath); err != nil {
		t.Fatalf("ExportPreferences failed: %v", err)
	}

	// Wipe settings, clear favorite, and delete collection to prove ImportPreferences restores them all.
	if err := settingsUC.ResetAll(); err != nil {
		t.Fatalf("ResetAll failed: %v", err)
	}
	if err := libUC.ToggleFavorite("steam:path:portal2", false); err != nil {
		t.Fatalf("clear favorite failed: %v", err)
	}
	if err := colUC.Delete(col.Id); err != nil {
		t.Fatalf("delete collection failed: %v", err)
	}

	imported, err := settingsUC.ImportPreferences(exportPath)
	if err != nil {
		t.Fatalf("ImportPreferences failed: %v", err)
	}
	if imported.Language != "es" || imported.ThemeMode != domain.ThemeDark || imported.GridCardSize != 240 || imported.LibraryViewMode != domain.ViewModeList {
		t.Fatalf("unexpected imported settings: %+v", imported)
	}

	restoredGames, err := libUC.LoadCachedGames()
	if err != nil {
		t.Fatalf("LoadCachedGames after import failed: %v", err)
	}
	if !findGameByID(t, restoredGames, "steam:path:portal2").IsFavorite {
		t.Fatalf("expected Portal 2 favorite restored by ImportPreferences")
	}

	restoredCols, err := colUC.List()
	if err != nil {
		t.Fatalf("List collections after import failed: %v", err)
	}
	if len(restoredCols) != 1 || restoredCols[0].Name != "Puzzle Classics" {
		t.Fatalf("expected 'Puzzle Classics' collection restored, got %+v", restoredCols)
	}
	restoredMemSet, err := colUC.MembershipSet()
	if err != nil {
		t.Fatalf("MembershipSet after import failed: %v", err)
	}
	if _, ok := restoredMemSet["steam:path:portal2"][restoredCols[0].Id]; !ok {
		t.Fatalf("expected Portal 2 membership restored in %q, got %+v", restoredCols[0].Id, restoredMemSet)
	}
}

func findGameByID(t *testing.T, games []domain.UnifiedGame, id string) domain.UnifiedGame {
	t.Helper()
	for _, g := range games {
		if g.Id == id {
			return g
		}
	}
	t.Fatalf("game %q not found in %d games", id, len(games))
	return domain.UnifiedGame{}
}
