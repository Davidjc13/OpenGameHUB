package library

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Davidjc13/OpenGameHUB/internal/domain"
	"github.com/Davidjc13/OpenGameHUB/internal/providers/steam"
	"github.com/Davidjc13/OpenGameHUB/internal/storage"
)

func TestDeduplicate_PrefersInstalledAndHigherPlatformPriority(t *testing.T) {
	dir := t.TempDir()
	gameDir := filepath.Join(dir, "Cyberpunk")
	if err := os.MkdirAll(gameDir, 0o755); err != nil {
		t.Fatal(err)
	}

	games := []domain.UnifiedGame{
		{
			Id:          "epic:path:1111",
			Platform:    domain.PlatformEpic,
			Title:       "Cyberpunk 2077",
			IsInstalled: true,
			InstallPath: gameDir,
		},
		{
			Id:          "steam:path:2222",
			Platform:    domain.PlatformSteam,
			Title:       "Cyberpunk 2077",
			IsInstalled: true,
			InstallPath: gameDir,
		},
		{
			Id:          "gog:catalog:3333",
			Platform:    domain.PlatformGog,
			Title:       "The Witcher 3",
			IsInstalled: false,
		},
	}

	got := Deduplicate(games)
	if len(got) != 2 {
		t.Fatalf("expected 2 deduplicated games, got %d", len(got))
	}
	if got[0].Platform != domain.PlatformSteam {
		t.Errorf("expected Steam to win over Epic for same install path, got %v", got[0].Platform)
	}
}

func TestPreserveCatalogEntriesForFailedProviders(t *testing.T) {
	existing := []domain.UnifiedGame{
		{Id: "epic:legendary:AlanWake2", Platform: domain.PlatformEpic, Title: "Alan Wake 2"},
		{Id: "ea:catalog:123@slug", Platform: domain.PlatformEa, Title: "Dead Space"},
	}
	scanned := []domain.UnifiedGame{
		{Id: "steam:620", Platform: domain.PlatformSteam, Title: "Portal 2"},
	}
	failed := map[domain.Platform]bool{domain.PlatformEpic: true}

	merged := PreserveCatalogEntriesForFailedProviders(scanned, existing, failed)
	if len(merged) != 2 {
		t.Fatalf("expected 2 games (Portal 2 + preserved Epic catalog), got %d", len(merged))
	}
	if merged[1].Id != "epic:legendary:AlanWake2" {
		t.Errorf("expected AlanWake2 preserved, got %s", merged[1].Id)
	}
}

func TestApplyFilterPipeline(t *testing.T) {
	t1 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	t2 := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)

	games := []domain.UnifiedGame{
		{Id: "1", Platform: domain.PlatformSteam, Title: "Hades", IsInstalled: true, IsFavorite: true, PlaytimeMinutes: 120, LastPlayed: &t1},
		{Id: "2", Platform: domain.PlatformEpic, Title: "Alan Wake 2", IsInstalled: false, IsFavorite: false, PlaytimeMinutes: 600, LastPlayed: &t2},
		{Id: "3", Platform: domain.PlatformSteam, Title: "Hollow Knight", IsInstalled: true, IsFavorite: false, PlaytimeMinutes: 300},
	}

	steam := domain.PlatformSteam
	res := ApplyFilterPipeline(games, FilterOptions{
		ViewKind:   domain.ViewInstalled,
		Platform:   &steam,
		SearchText: "h",
		Sort:       domain.SortPlaytimeDesc,
	})
	if len(res) != 2 {
		t.Fatalf("expected 2 steam installed games matching 'h', got %d", len(res))
	}
	if res[0].Title != "Hollow Knight" {
		t.Errorf("expected Hollow Knight first by playtime, got %s", res[0].Title)
	}

	if ResolveDefaultSort(games) != domain.SortLastPlayedDesc {
		t.Errorf("expected LastPlayedDesc when at least one game has LastPlayed")
	}
}

func TestIsExcluded(t *testing.T) {
	if !IsExcluded(domain.UnifiedGame{Platform: domain.PlatformSteam, PlatformGameId: "228980", Title: "Steamworks Common Redistributables"}) {
		t.Errorf("expected Steamworks Common Redistributables to be excluded")
	}
	if !IsExcluded(domain.UnifiedGame{Platform: domain.PlatformRiot, PlatformGameId: "valorant.live", Title: "VALORANT"}) {
		t.Errorf("expected Riot dotted id to be excluded")
	}
	if IsExcluded(domain.UnifiedGame{Platform: domain.PlatformSteam, PlatformGameId: "620", Title: "Portal 2"}) {
		t.Errorf("did not expect Portal 2 to be excluded")
	}
}

func TestDeduplicateAndConsolidate_SteamInstalledAndCloud(t *testing.T) {
	older := time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC)
	newer := time.Date(2026, 3, 20, 18, 30, 0, 0, time.UTC)

	installed := domain.UnifiedGame{
		Id:              "steam:path:deadbeef01",
		Platform:        domain.PlatformSteam,
		PlatformGameId:  "753640",
		Title:           "Resident Evil 2",
		IsInstalled:     true,
		InstallPath:     `C:\SteamLibrary\steamapps\common\RESIDENT EVIL 2`,
		PlaytimeMinutes: 45,
		LastPlayed:      &older,
		IsFavorite:      false,
	}
	cloud := domain.UnifiedGame{
		Id:              "steam:753640",
		Platform:        domain.PlatformSteam,
		PlatformGameId:  "753640",
		Title:           "Resident Evil 2",
		IsInstalled:     false,
		CoverPath:       `C:\Covers\steam_753640.jpg`,
		HasCustomCover:  true,
		CatalogCoverUrl: "https://cdn.akamai.steamstatic.com/steam/apps/753640/library_600x900_2x.jpg",
		PlaytimeMinutes: 320,
		LastPlayed:      &newer,
		IsFavorite:      true,
	}

	// Test both input orderings through Deduplicate and ConsolidatePlatformDuplicates.
	for name, input := range map[string][]domain.UnifiedGame{
		"installed_first": {installed, cloud},
		"cloud_first":     {cloud, installed},
	} {
		t.Run(name, func(t *testing.T) {
			for fnName, got := range map[string][]domain.UnifiedGame{
				"Deduplicate":                   Deduplicate(input),
				"ConsolidatePlatformDuplicates": ConsolidatePlatformDuplicates(input),
			} {
				if len(got) != 1 {
					t.Fatalf("%s: expected 1 game, got %d (%+v)", fnName, len(got), got)
				}
				g := got[0]
				if g.Id != installed.Id || !g.IsInstalled {
					t.Errorf("%s: expected installed entry %q to win, got id=%q installed=%v", fnName, installed.Id, g.Id, g.IsInstalled)
				}
				if !g.IsFavorite {
					t.Errorf("%s: expected IsFavorite=true preserved from cloud duplicate", fnName)
				}
				if g.PlaytimeMinutes != 320 {
					t.Errorf("%s: expected max PlaytimeMinutes=320, got %d", fnName, g.PlaytimeMinutes)
				}
				if g.LastPlayed == nil || !g.LastPlayed.Equal(newer) {
					t.Errorf("%s: expected latest LastPlayed=%v, got %v", fnName, newer, g.LastPlayed)
				}
				if g.CoverPath != cloud.CoverPath {
					t.Errorf("%s: expected CoverPath=%q, got %q", fnName, cloud.CoverPath, g.CoverPath)
				}
				if !g.HasCustomCover {
					t.Errorf("%s: expected HasCustomCover=true preserved", fnName)
				}
				if g.CatalogCoverUrl != cloud.CatalogCoverUrl {
					t.Errorf("%s: expected CatalogCoverUrl=%q, got %q", fnName, cloud.CatalogCoverUrl, g.CatalogCoverUrl)
				}
			}
		})
	}
}

func TestConsolidatePlatformDuplicates_CaseInsensitiveAndEmptyIDs(t *testing.T) {
	games := []domain.UnifiedGame{
		{Id: "epic:legendary:abc", Platform: domain.PlatformEpic, PlatformGameId: "AppIdA", Title: "Alan Wake 2", IsInstalled: false, IsFavorite: true},
		{Id: "epic:manifest:abc", Platform: domain.PlatformEpic, PlatformGameId: "appida", Title: "Alan Wake 2", IsInstalled: true},
		{Id: "gog:1", Platform: domain.PlatformGog, PlatformGameId: "", Title: "Game One"},
		{Id: "gog:2", Platform: domain.PlatformGog, PlatformGameId: "", Title: "Game Two"},
		{Id: "steam:appida", Platform: domain.PlatformSteam, PlatformGameId: "appida", Title: "Other Platform Same ID"},
	}

	got := ConsolidatePlatformDuplicates(games)
	if len(got) != 4 {
		t.Fatalf("expected 4 games (Epic collapsed, empty IDs and other platform preserved), got %d", len(got))
	}
	if got[0].Id != "epic:manifest:abc" || !got[0].IsInstalled || !got[0].IsFavorite {
		t.Errorf("expected installed Epic entry with IsFavorite=true, got %+v", got[0])
	}
}

func TestGroupByTitle_DuplicateSteamAndGamePass(t *testing.T) {
	games := []domain.UnifiedGame{
		{
			Id:              "steam:path:abc123",
			Platform:        domain.PlatformSteam,
			PlatformGameId:  "753640",
			Title:           "Resident Evil 2",
			IsInstalled:     true,
			PlaytimeMinutes: 60,
		},
		{
			Id:              "steam:753640",
			Platform:        domain.PlatformSteam,
			PlatformGameId:  "753640",
			Title:           "Resident Evil 2",
			IsInstalled:     false,
			IsFavorite:      true,
			PlaytimeMinutes: 240,
		},
		{
			Id:             "gamepass:catalog:re2",
			Platform:       domain.PlatformGamePass,
			PlatformGameId: "9NBLGGH5RE2",
			Title:          "Resident Evil 2",
			IsInstalled:    false,
			CoverPath:      `C:\Covers\gamepass_re2.jpg`,
		},
	}

	grouped := GroupByTitle(games)
	if len(grouped) != 1 {
		t.Fatalf("expected 1 grouped game, got %d (%+v)", len(grouped), grouped)
	}
	primary := grouped[0]
	if primary.Id != "steam:path:abc123" || !primary.IsInstalled {
		t.Fatalf("expected installed Steam primary, got %+v", primary)
	}
	if !primary.IsFavorite || primary.PlaytimeMinutes != 240 {
		t.Errorf("expected merged favorite/playtime on primary, got fav=%v playtime=%d", primary.IsFavorite, primary.PlaytimeMinutes)
	}
	if len(primary.AlternateListings) != 1 {
		t.Fatalf("expected exactly 1 alternate listing (Game Pass), got %d (%+v)", len(primary.AlternateListings), primary.AlternateListings)
	}
	if primary.AlternateListings[0].Platform != domain.PlatformGamePass {
		t.Errorf("expected Game Pass alternate listing, got %v", primary.AlternateListings[0].Platform)
	}
	if primary.CoverPath != `C:\Covers\gamepass_re2.jpg` {
		t.Errorf("expected primary to inherit fallback CoverPath from alternate listing, got %q", primary.CoverPath)
	}
}

func TestUninstalledInstallTargets(t *testing.T) {
	t.Run("primary_and_uninstalled_alts_in_order", func(t *testing.T) {
		game := domain.UnifiedGame{
			Id:          "steam:753640",
			Platform:    domain.PlatformSteam,
			Title:       "Resident Evil 2",
			IsInstalled: false,
			AlternateListings: []domain.UnifiedGame{
				{Id: "epic:re2", Platform: domain.PlatformEpic, Title: "Resident Evil 2", IsInstalled: true},
				{Id: "gamepass:re2", Platform: domain.PlatformGamePass, Title: "Resident Evil 2", IsInstalled: false},
				{Id: "gog:re2", Platform: domain.PlatformGog, Title: "Resident Evil 2", IsInstalled: false},
			},
		}
		targets := UninstalledInstallTargets(game)
		if len(targets) != 3 {
			t.Fatalf("expected 3 uninstalled targets, got %d", len(targets))
		}
		wantIDs := []string{"steam:753640", "gamepass:re2", "gog:re2"}
		for i, want := range wantIDs {
			if targets[i].Id != want {
				t.Errorf("target[%d]: expected %q, got %q", i, want, targets[i].Id)
			}
		}
	})

	t.Run("installed_primary_with_uninstalled_alt", func(t *testing.T) {
		game := domain.UnifiedGame{
			Id:          "steam:path:abc",
			Platform:    domain.PlatformSteam,
			Title:       "Resident Evil 2",
			IsInstalled: true,
			AlternateListings: []domain.UnifiedGame{
				{Id: "gamepass:re2", Platform: domain.PlatformGamePass, Title: "Resident Evil 2", IsInstalled: false},
			},
		}
		targets := UninstalledInstallTargets(game)
		if len(targets) != 1 || targets[0].Id != "gamepass:re2" {
			t.Fatalf("expected only gamepass:re2 target, got %+v", targets)
		}
	})

	t.Run("all_installed", func(t *testing.T) {
		game := domain.UnifiedGame{
			Id:          "steam:path:abc",
			Platform:    domain.PlatformSteam,
			IsInstalled: true,
			AlternateListings: []domain.UnifiedGame{
				{Id: "gamepass:re2", Platform: domain.PlatformGamePass, IsInstalled: true},
			},
		}
		if targets := UninstalledInstallTargets(game); len(targets) != 0 {
			t.Fatalf("expected 0 uninstalled targets, got %d", len(targets))
		}
	})
}

func TestAppendSteamCloud_SkipsInstalledAndTransfersStats(t *testing.T) {
	older := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	newer := time.Date(2026, 4, 15, 10, 0, 0, 0, time.UTC)

	t.Run("steam_web_api", func(t *testing.T) {
		scanned := []domain.UnifiedGame{
			{
				Id:              "steam:path:abc",
				Platform:        domain.PlatformSteam,
				PlatformGameId:  "753640",
				Title:           "Resident Evil 2",
				IsInstalled:     true,
				PlaytimeMinutes: 30,
				LastPlayed:      &older,
			},
		}
		owned := []steam.OwnedGame{
			{AppID: 753640, Name: "Resident Evil 2", PlaytimeForever: 410, RtimeLastPlayed: newer.Unix()},
			{AppID: 620, Name: "Portal 2", PlaytimeForever: 120, RtimeLastPlayed: older.Unix()},
		}

		got := appendSteamOwnedGames(scanned, owned)
		if len(got) != 2 {
			t.Fatalf("expected 2 entries (installed 753640 + cloud 620), got %d (%+v)", len(got), got)
		}
		if got[0].Id != "steam:path:abc" || got[0].PlaytimeMinutes != 410 || got[0].LastPlayed == nil || !got[0].LastPlayed.Equal(newer) {
			t.Errorf("expected installed 753640 to receive higher playtime & newer lastPlayed, got %+v", got[0])
		}
		if got[1].Id != "steam:620" || got[1].IsInstalled {
			t.Errorf("expected uninstalled cloud steam:620 appended, got %+v", got[1])
		}
	})

	t.Run("steam_local_vdf", func(t *testing.T) {
		scanned := []domain.UnifiedGame{
			{
				Id:              "steam:path:abc",
				Platform:        domain.PlatformSteam,
				PlatformGameId:  "753640",
				Title:           "Resident Evil 2",
				IsInstalled:     true,
				PlaytimeMinutes: 500,
				LastPlayed:      &newer,
			},
		}
		localApps := []steam.LocalAppEntry{
			{AppID: 753640, PlaytimeMinutes: 100, LastPlayed: &older},
			{AppID: 620, PlaytimeMinutes: 80, LastPlayed: &older},
		}

		got := appendSteamLocalOwnedApps(scanned, localApps)
		if len(got) != 2 {
			t.Fatalf("expected 2 entries (installed 753640 + local 620), got %d (%+v)", len(got), got)
		}
		if got[0].PlaytimeMinutes != 500 || got[0].LastPlayed == nil || !got[0].LastPlayed.Equal(newer) {
			t.Errorf("expected installed 753640 to retain higher playtime & newer lastPlayed, got %+v", got[0])
		}
		if got[1].Id != "steam:620" || got[1].IsInstalled {
			t.Errorf("expected uninstalled local steam:620 appended, got %+v", got[1])
		}
	})
}

func TestLoadCachedGames_ConsolidatesLegacySteamDuplicates(t *testing.T) {
	dir := t.TempDir()
	db, err := storage.OpenGameDatabase(filepath.Join(dir, "library.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	newer := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	coverPath := filepath.Join(dir, "re2.jpg")
	if err := os.WriteFile(coverPath, []byte("cover"), 0o600); err != nil {
		t.Fatal(err)
	}

	err = db.UpsertGames([]domain.UnifiedGame{
		{
			Id:              "steam:path:abc123",
			Platform:        domain.PlatformSteam,
			PlatformGameId:  "753640",
			Title:           "Resident Evil 2",
			IsInstalled:     true,
			PlaytimeMinutes: 10,
			LaunchSpec:      domain.ProtocolLaunch("steam://rungameid/753640"),
		},
		{
			Id:              "steam:753640",
			Platform:        domain.PlatformSteam,
			PlatformGameId:  "753640",
			Title:           "Resident Evil 2",
			IsInstalled:     false,
			CoverPath:       coverPath,
			PlaytimeMinutes: 180,
			LastPlayed:      &newer,
			IsFavorite:      true,
			LaunchSpec:      domain.ProtocolLaunch("steam://install/753640"),
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	svc := &Service{DB: db}
	games, err := svc.LoadCachedGames()
	if err != nil {
		t.Fatal(err)
	}
	if len(games) != 1 {
		t.Fatalf("expected LoadCachedGames to collapse duplicates to 1 game, got %d (%+v)", len(games), games)
	}
	if games[0].Id != "steam:path:abc123" || !games[0].IsInstalled || !games[0].IsFavorite || games[0].PlaytimeMinutes != 180 || games[0].CoverPath != coverPath {
		t.Errorf("unexpected consolidated cached game: %+v", games[0])
	}
}
