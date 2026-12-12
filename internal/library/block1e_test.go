package library_test

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Davidjc13/OpenGameHUB/internal/auth"
	"github.com/Davidjc13/OpenGameHUB/internal/domain"
	"github.com/Davidjc13/OpenGameHUB/internal/library"
	"github.com/Davidjc13/OpenGameHUB/internal/storage"
	"github.com/Davidjc13/OpenGameHUB/internal/updates"
	"github.com/Davidjc13/OpenGameHUB/internal/winapi"
)

func TestGroupByTitle(t *testing.T) {
	games := []domain.UnifiedGame{
		{Id: "steam:292030", Platform: domain.PlatformSteam, Title: "The Witcher 3", IsInstalled: true},
		{Id: "gog:1207664643", Platform: domain.PlatformGog, Title: "The Witcher 3", IsInstalled: false},
		{Id: "custom:abc", Platform: domain.PlatformCustom, Title: "The Witcher 3", IsInstalled: true},
	}

	grouped := library.GroupByTitle(games)
	if len(grouped) != 2 {
		t.Fatalf("expected 2 entries (Steam+GOG grouped, Custom untouched), got %d", len(grouped))
	}
	foundGrouped := false
	for _, g := range grouped {
		if g.Platform == domain.PlatformSteam && len(g.AlternateListings) == 1 && g.AlternateListings[0].Platform == domain.PlatformGog {
			foundGrouped = true
		}
	}
	if !foundGrouped {
		t.Errorf("expected Steam primary with GOG alternate listing, got %+v", grouped)
	}
}

type fakeCatalog struct{ procs []winapi.ProcessInfo }

func (f *fakeCatalog) Snapshot() []winapi.ProcessInfo { return f.procs }

type fakeSteam struct{ running bool }

func (f *fakeSteam) IsAppRunning(string) bool { return f.running }

func TestGameProcessMonitorLifecycle(t *testing.T) {
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	cat := &fakeCatalog{}
	st := &fakeSteam{}
	game := domain.UnifiedGame{
		Id:             "steam:620",
		Platform:       domain.PlatformSteam,
		PlatformGameId: "620",
		InstallPath:    `C:\Games\Portal2`,
	}

	mon := library.NewGameProcessMonitor(game, 0, cat, st, func() time.Time { return now })
	if mon.Evaluate() != library.PhaseAcquiring {
		t.Fatalf("expected PhaseAcquiring initially")
	}

	now = now.Add(2 * time.Second)
	cat.procs = []winapi.ProcessInfo{{PID: 100, Name: "portal2.exe", ImagePath: `C:\Games\Portal2\portal2.exe`}}
	if mon.Evaluate() != library.PhasePlaying {
		t.Fatalf("expected PhasePlaying when process appears")
	}

	now = now.Add(5 * time.Minute)
	if mon.Evaluate() != library.PhasePlaying {
		t.Fatalf("expected still PhasePlaying")
	}

	cat.procs = nil
	now = now.Add(5 * time.Second)
	if mon.Evaluate() != library.PhaseEnded {
		t.Fatalf("expected PhaseEnded after debounce")
	}
	if mon.ElapsedMinutes() != 5 {
		t.Errorf("expected 5 elapsed minutes, got %d", mon.ElapsedMinutes())
	}
}

func TestCustomGameAndPreferencesTransfer(t *testing.T) {
	dir := t.TempDir()
	db, err := storage.OpenGameDatabase(filepath.Join(dir, "library.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	exePath := filepath.Join(dir, "MyIndieGame.exe")
	_ = os.WriteFile(exePath, []byte("MZ"), 0o600)

	custom, err := library.AddCustomGame(db, "My Indie Game", exePath)
	if err != nil || custom.Platform != domain.PlatformCustom {
		t.Fatalf("AddCustomGame failed: %+v err=%v", custom, err)
	}
	_ = db.SetFavorite(custom.Id, true)

	steamGame := domain.UnifiedGame{
		Id:             "steam:620",
		Platform:       domain.PlatformSteam,
		PlatformGameId: "620",
		Title:          "Portal 2",
		LaunchSpec:     domain.ProtocolLaunch("steam://rungameid/620"),
	}
	_ = db.UpsertGames([]domain.UnifiedGame{steamGame})
	_ = db.SetFavorite("steam:620", true)

	prefs, err := storage.ExportPreferences(domain.DefaultAppSettings(), db)
	if err != nil {
		t.Fatalf("ExportPreferences failed: %v", err)
	}
	// Custom games must be excluded from portable favorites
	if len(prefs.FavoriteGameIDs) != 1 || prefs.FavoriteGameIDs[0] != "steam:620" {
		t.Fatalf("expected only non-custom favorite exported, got %v", prefs.FavoriteGameIDs)
	}

	prefPath := filepath.Join(dir, "OpenGameHUB-preferences.json")
	if err := storage.WritePreferencesFile(prefPath, prefs); err != nil {
		t.Fatal(err)
	}
	loaded, err := storage.ReadPreferencesFile(prefPath)
	if err != nil || loaded.Version != storage.PreferencesFormatVersion {
		t.Fatalf("ReadPreferencesFile mismatch: %+v err=%v", loaded, err)
	}
}

func TestAuthPolicyAndUpdater(t *testing.T) {
	if !auth.IsHostAllowed("store.steamcommunity.com", auth.SteamAllowedHosts) {
		t.Errorf("expected subdomain allowed")
	}
	if auth.IsHostAllowed("evilsteamcommunity.com", auth.SteamAllowedHosts) {
		t.Errorf("expected spoof host rejected")
	}

	code, ok := auth.ExtractXboxAuthCode("https://login.live.com/oauth20_desktop.srf?code=ABC123&state=xyz", "xyz")
	if !ok || code != "ABC123" {
		t.Errorf("expected Xbox code ABC123, got %q ok=%v", code, ok)
	}
	if _, ok := auth.ExtractXboxAuthCode("https://login.live.com/oauth20_desktop.srf?code=ABC123&state=wrong", "xyz"); ok {
		t.Errorf("expected state mismatch rejected")
	}

	epicCode, ok := auth.ExtractEpicAuthCode("https://www.epicgames.com/id/api/redirect", []byte(`{"authorizationCode":"EPIC999"}`))
	if !ok || epicCode != "EPIC999" {
		t.Errorf("expected Epic code EPIC999, got %q ok=%v", epicCode, ok)
	}

	if updates.CompareVersions("alpha-0.0.7", "alpha-0.0.8") >= 0 {
		t.Errorf("expected alpha-0.0.7 < alpha-0.0.8")
	}
	if updates.CompareVersions("beta-1.0.0", "1.0.0") >= 0 {
		t.Errorf("expected beta-1.0.0 < 1.0.0")
	}

	tmp := filepath.Join(t.TempDir(), "file.bin")
	payload := []byte("opengamehub-integrity-check")
	_ = os.WriteFile(tmp, payload, 0o600)
	sum := sha256.Sum256(payload)
	if err := updates.VerifyFileSHA256(tmp, hex.EncodeToString(sum[:])); err != nil {
		t.Errorf("VerifyFileSHA256 failed: %v", err)
	}
}
