package integration_test

// These tests rebuild, byte for byte where it matters, the files the legacy C#
// build (beta-0.1.6) leaves in %LocalAppData%\OpenGameHUB, and check that the Go
// build reads them without losing anything. The C# sources they mirror are noted
// next to each fixture.

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"github.com/Davidjc13/OpenGameHUB/internal/domain"
	"github.com/Davidjc13/OpenGameHUB/internal/storage"
	"github.com/Davidjc13/OpenGameHUB/internal/winapi"
)

// csharpSchema is Infrastructure/Database/GameDatabase.cs (Initialize + Migrate) from beta-0.1.6.
const csharpSchema = `
CREATE TABLE IF NOT EXISTS games (
    id TEXT PRIMARY KEY,
    platform INTEGER NOT NULL,
    platform_game_id TEXT NOT NULL,
    title TEXT NOT NULL,
    is_installed INTEGER NOT NULL,
    install_path TEXT,
    cover_path TEXT,
    playtime_minutes INTEGER NOT NULL DEFAULT 0,
    last_played TEXT,
    is_favorite INTEGER NOT NULL DEFAULT 0,
    launch_kind TEXT NOT NULL,
    launch_value TEXT NOT NULL,
    updated_at TEXT NOT NULL
);
ALTER TABLE games ADD COLUMN custom_cover INTEGER NOT NULL DEFAULT 0;
CREATE TABLE IF NOT EXISTS collections (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    sort_order INTEGER NOT NULL DEFAULT 0,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS collection_games (
    collection_id TEXT NOT NULL REFERENCES collections(id) ON DELETE CASCADE,
    game_id TEXT NOT NULL,
    added_at TEXT NOT NULL,
    PRIMARY KEY (collection_id, game_id)
);
CREATE INDEX IF NOT EXISTS idx_collection_games_game ON collection_games(game_id);
CREATE TABLE IF NOT EXISTS saved_favorites (
    game_id TEXT PRIMARY KEY
);
`

func writeCSharpLibrary(t *testing.T, path string) {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(csharpSchema); err != nil {
		t.Fatalf("create C# schema: %v", err)
	}
	// Timestamps use .NET DateTime.ToString("O"): UTC ("Z"), local (offset) and unspecified kinds.
	rows := []struct {
		id, gameID, title, installPath, coverPath, lastPlayed, kind, value string
		platform, installed, playtime, favorite, customCover               int
	}{
		{"steam:570", "570", "Dota 2", `C:\Steam\steamapps\common\dota 2 beta`, `C:\Users\u\AppData\Local\OpenGameHUB\covers\steam_570.jpg`,
			"2026-10-18T16:41:03.1234567Z", "protocol", "steam://rungameid/570", 1, 1, 1234, 1, 0},
		{"epic:Fortnite", "Fortnite", "Fortnite", "", "", "2026-10-17T20:00:00.0000000+02:00",
			"protocol", "com.epicgames.launcher://apps/Fortnite?action=launch&silent=true", 2, 0, 0, 0, 1},
		{"custom:abc", "abc", "My Game", `D:\Games\MyGame`, "", "2026-10-16T08:30:00.5000000",
			"executable", `D:\Games\MyGame\game.exe|-windowed`, 10, 1, 15, 0, 0},
		{"battlenet:wow", "wow", "World of Warcraft", `C:\WoW`, "", "",
			"launcher-args", `C:\Program Files (x86)\Battle.net\Battle.net.exe|--exec="launch WoW"`, 6, 1, 0, 1, 0},
	}
	now := "2026-10-18T16:41:03.1234567Z"
	for _, r := range rows {
		var last any
		if r.lastPlayed != "" {
			last = r.lastPlayed
		}
		if _, err := db.Exec(`INSERT INTO games (id, platform, platform_game_id, title, is_installed, install_path,
			cover_path, custom_cover, playtime_minutes, last_played, is_favorite, launch_kind, launch_value, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			r.id, r.platform, r.gameID, r.title, r.installed, r.installPath, r.coverPath, r.customCover,
			r.playtime, last, r.favorite, r.kind, r.value, now); err != nil {
			t.Fatalf("insert %s: %v", r.id, err)
		}
	}
	for _, fav := range []string{"steam:570", "battlenet:wow", "gog:uninstalled-but-remembered"} {
		if _, err := db.Exec(`INSERT INTO saved_favorites (game_id) VALUES (?)`, fav); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`INSERT INTO collections (id, name, sort_order, created_at, updated_at)
		VALUES ('3f2a9c1e5b7d4e8a9c217d4e5f6a8b90', 'Favoritos de la semana', 0, ?, ?)`, now, now); err != nil {
		t.Fatal(err)
	}
	for _, g := range []string{"steam:570", "custom:abc"} {
		if _, err := db.Exec(`INSERT INTO collection_games (collection_id, game_id, added_at)
			VALUES ('3f2a9c1e5b7d4e8a9c217d4e5f6a8b90', ?, ?)`, g, now); err != nil {
			t.Fatal(err)
		}
	}
}

func TestCSharpLibraryDatabaseOpensInGo(t *testing.T) {
	path := filepath.Join(t.TempDir(), "library.db")
	writeCSharpLibrary(t, path)

	db, err := storage.OpenGameDatabase(path)
	if err != nil {
		t.Fatalf("OpenGameDatabase on a C# library.db: %v", err)
	}
	defer db.Close()

	games, err := db.GetAllGames()
	if err != nil {
		t.Fatalf("GetAllGames: %v", err)
	}
	byID := map[string]domain.UnifiedGame{}
	for _, g := range games {
		byID[g.Id] = g
	}
	if len(byID) != 4 {
		t.Fatalf("expected the 4 C# games, got %d: %v", len(byID), games)
	}

	dota := byID["steam:570"]
	if dota.Platform != domain.PlatformSteam || dota.Title != "Dota 2" || !dota.IsInstalled ||
		dota.PlaytimeMinutes != 1234 || !dota.IsFavorite ||
		dota.LaunchSpec != (domain.LaunchSpec{Kind: "protocol", Value: "steam://rungameid/570"}) {
		t.Errorf("steam:570 not read as written by C#: %+v", dota)
	}
	wantLast := time.Date(2026, 10, 18, 16, 41, 3, 123456700, time.UTC)
	if dota.LastPlayed == nil || !dota.LastPlayed.Equal(wantLast) {
		t.Errorf("UTC last_played: got %v, want %v", dota.LastPlayed, wantLast)
	}

	fortnite := byID["epic:Fortnite"]
	if !fortnite.HasCustomCover || fortnite.Platform != domain.PlatformEpic {
		t.Errorf("epic:Fortnite custom cover/platform lost: %+v", fortnite)
	}
	if fortnite.LastPlayed == nil || !fortnite.LastPlayed.Equal(time.Date(2026, 10, 17, 18, 0, 0, 0, time.UTC)) {
		t.Errorf("offset last_played: got %v", fortnite.LastPlayed)
	}

	custom := byID["custom:abc"]
	if custom.LastPlayed == nil || custom.LaunchSpec.Kind != "executable" ||
		custom.LaunchSpec.Value != `D:\Games\MyGame\game.exe|-windowed` {
		t.Errorf("custom game not read as written by C#: %+v", custom)
	}

	wow := byID["battlenet:wow"]
	if wow.LastPlayed != nil || wow.LaunchSpec.Kind != "launcher-args" || !wow.IsFavorite {
		t.Errorf("battlenet:wow not read as written by C#: %+v", wow)
	}

	cols, err := db.GetUserCollections()
	if err != nil || len(cols) != 1 || cols[0].Name != "Favoritos de la semana" {
		t.Fatalf("collections: %v %v", cols, err)
	}
	members, err := db.GetCollectionGameIDs(cols[0].Id)
	if err != nil || len(members) != 2 {
		t.Fatalf("collection members: %v %v", members, err)
	}
	for _, id := range []string{"steam:570", "custom:abc"} {
		if _, ok := members[id]; !ok {
			t.Errorf("collection lost %s", id)
		}
	}
}

func TestCSharpSettingsAndSecretsLoadInGo(t *testing.T) {
	dir := t.TempDir()
	settingsPath := filepath.Join(dir, "settings.json")
	secretsPath := filepath.Join(dir, "secrets.dat")

	// Services/Configuration/SettingsService.cs: PascalCase properties, WriteIndented,
	// enums as numbers (CoverQualityMode.High=2, UiFontScale.Large=3, ThemeMode.Dark=2, LibraryViewMode.List=1).
	settingsJSON := `{
  "Language": "es",
  "SteamId": "76561198000000000",
  "IgdbClientId": "igdb-client",
  "CoverQualityMode": 2,
  "UiFontScale": 3,
  "ThemeMode": 2,
  "LibraryViewMode": 1,
  "GridCardSize": 260.5,
  "PageSlideEnabled": true,
  "RefreshLibraryOnStartup": false,
  "DismissSteamApiKeyPrompt": true,
  "DismissEaLibraryPrompt": false,
  "DismissLegendaryPrompt": true,
  "EpicAccountId": "epic-account",
  "EpicDisplayName": "EpicUser",
  "XboxGamertag": "XboxUser",
  "BattleNetDisplayName": "Bnet#1234",
  "DiscordApplicationId": "123456789",
  "DiscordConsoleNotificationsEnabled": false,
  "SuppressSystemDiscordToasts": true
}`
	if err := os.WriteFile(settingsPath, []byte(settingsJSON), 0o600); err != nil {
		t.Fatal(err)
	}

	// Infrastructure/Secrets/SettingsSecretsStore.cs: camelCase envelope, DPAPI CurrentUser, no entropy.
	envelope := `{"version":1,"secrets":{"steamApiKey":"0123456789abcdef0123456789abcdef","igdbClientSecret":"igdb-secret","steamGridDbApiKey":"sgdb-key"}}`
	protected, err := winapi.ProtectData([]byte(envelope))
	if err != nil {
		t.Fatalf("ProtectData: %v", err)
	}
	if err := os.WriteFile(secretsPath, protected, 0o600); err != nil {
		t.Fatal(err)
	}

	got := storage.NewSettingsService(settingsPath, secretsPath).Current()
	want := domain.AppSettings{
		AppSettingsDocument: domain.AppSettingsDocument{
			Language:                           "es",
			SteamId:                            "76561198000000000",
			IgdbClientId:                       "igdb-client",
			CoverQualityMode:                   domain.CoverQualityHigh,
			UiFontScale:                        domain.FontScaleLarge,
			ThemeMode:                          domain.ThemeDark,
			LibraryViewMode:                    domain.ViewModeList,
			GridCardSize:                       260.5,
			PageSlideEnabled:                   true,
			RefreshLibraryOnStartup:            false,
			DismissSteamApiKeyPrompt:           true,
			DismissLegendaryPrompt:             true,
			EpicAccountId:                      "epic-account",
			EpicDisplayName:                    "EpicUser",
			XboxGamertag:                       "XboxUser",
			BattleNetDisplayName:               "Bnet#1234",
			DiscordApplicationId:               "123456789",
			DiscordConsoleNotificationsEnabled: false,
			SuppressSystemDiscordToasts:        true,
		},
		SteamApiKey:       "0123456789abcdef0123456789abcdef",
		IgdbClientSecret:  "igdb-secret",
		SteamGridDbApiKey: "sgdb-key",
	}
	if got != want {
		t.Fatalf("C# settings not read as written:\n got  %+v\n want %+v", got, want)
	}
}

func TestCSharpLegacySecretsFormatsLoadInGo(t *testing.T) {
	dir := t.TempDir()

	// v0 secrets.dat: a bare camelCase SettingsSecrets object, no version header.
	v0Path := filepath.Join(dir, "secrets-v0.dat")
	protected, err := winapi.ProtectData([]byte(`{"steamApiKey":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","igdbClientSecret":"","steamGridDbApiKey":"grid"}`))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(v0Path, protected, 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := storage.NewSecretsStore(v0Path).Load()
	if err != nil || s.SteamApiKey != "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa" || s.SteamGridDbApiKey != "grid" {
		t.Fatalf("v0 secrets: %+v, %v", s, err)
	}

	// Oldest settings.json: secrets in plain text and ShowGridCovers instead of CoverQualityMode.
	settingsPath := filepath.Join(dir, "settings.json")
	secretsPath := filepath.Join(dir, "secrets.dat")
	old := `{"Language":"en","SteamApiKey":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","IgdbClientSecret":"old-igdb","ShowGridCovers":false}`
	if err := os.WriteFile(settingsPath, []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	got := storage.NewSettingsService(settingsPath, secretsPath).Current()
	if got.SteamApiKey != "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb" || got.IgdbClientSecret != "old-igdb" {
		t.Errorf("plain-text secrets not migrated: %+v", got)
	}
	if got.CoverQualityMode != domain.CoverQualityNone || !got.RefreshLibraryOnStartup {
		t.Errorf("C# defaults for old files not applied: %+v", got.AppSettingsDocument)
	}
	rewritten, err := os.ReadFile(settingsPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(rewritten), "bbbbbbbb") || strings.Contains(string(rewritten), "old-igdb") {
		t.Errorf("settings.json still holds plain-text secrets after migration: %s", rewritten)
	}
	if _, err := os.Stat(secretsPath); err != nil {
		t.Errorf("migrated secrets were not written to secrets.dat: %v", err)
	}
}

func TestCSharpXboxTokensLoadInGo(t *testing.T) {
	dir := t.TempDir()
	// Infrastructure/Secrets/XboxTokenStore.cs: camelCase, DPAPI, DateTime.UtcNow ("O" with 7 fraction digits).
	files := map[string]any{
		"login.dat": map[string]any{
			"accessToken": "live-access", "refreshToken": "live-refresh", "expiresIn": 3600,
			"creationDate": "2026-10-18T16:41:03.1234567Z", "userId": "user-1", "tokenType": "bearer",
		},
		"xsts.dat": map[string]any{
			"token": "xsts-token", "issueInstant": "2026-10-18T16:41:03.1234567Z", "notAfter": "2026-10-19T08:41:03.1234567Z",
			"displayClaims": map[string]any{"xui": []any{map[string]any{"uhs": "uhs-1", "xid": "xid-1", "gtg": "Gamertag"}}},
		},
	}
	for name, v := range files {
		raw, _ := json.Marshal(v)
		protected, err := winapi.ProtectData(raw)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), protected, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	store := storage.NewXboxTokenStore(dir)
	if !store.HasTokens() {
		t.Fatal("C# Xbox tokens not detected")
	}
	live, err := store.LoadLiveToken()
	if err != nil || live.RefreshToken != "live-refresh" || live.UserID != "user-1" ||
		!live.CreationDate.Equal(time.Date(2026, 10, 18, 16, 41, 3, 123456700, time.UTC)) {
		t.Fatalf("live token: %+v, %v", live, err)
	}
	xsts, err := store.LoadXstsToken()
	if err != nil || xsts.Token != "xsts-token" || len(xsts.DisplayClaims.Xui) != 1 || xsts.DisplayClaims.Xui[0].Gtg != "Gamertag" {
		t.Fatalf("xsts token: %+v, %v", xsts, err)
	}
}
