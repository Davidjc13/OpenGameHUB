package domain_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Davidjc13/OpenGameHUB/internal/domain"
)

func TestDeduplicateAndConsolidate(t *testing.T) {
	dir := t.TempDir()
	gameDir := filepath.Join(dir, "Cyberpunk")
	if err := os.MkdirAll(gameDir, 0o755); err != nil {
		t.Fatal(err)
	}

	older := time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC)
	newer := time.Date(2026, 4, 20, 18, 0, 0, 0, time.UTC)

	games := []domain.UnifiedGame{
		{Id: "epic:path:1111", Platform: domain.PlatformEpic, Title: "Cyberpunk 2077", IsInstalled: true, InstallPath: gameDir},
		{Id: "steam:path:2222", Platform: domain.PlatformSteam, PlatformGameId: "1091500", Title: "Cyberpunk 2077", IsInstalled: true, InstallPath: gameDir, PlaytimeMinutes: 40, LastPlayed: &older},
		{Id: "steam:1091500", Platform: domain.PlatformSteam, PlatformGameId: "1091500", Title: "Cyberpunk 2077", IsInstalled: false, PlaytimeMinutes: 300, LastPlayed: &newer, IsFavorite: true, CoverPath: `C:\covers\cp.jpg`, HasCustomCover: true},
		{Id: "gog:catalog:3333", Platform: domain.PlatformGog, Title: "The Witcher 3", IsInstalled: false},
	}

	got := domain.Deduplicate(games)
	if len(got) != 2 {
		t.Fatalf("expected 2 deduplicated games, got %d (%+v)", len(got), got)
	}
	if got[0].Platform != domain.PlatformSteam || !got[0].IsInstalled || !got[0].IsFavorite || got[0].PlaytimeMinutes != 300 || !got[0].HasCustomCover {
		t.Errorf("unexpected merged primary entry: %+v", got[0])
	}
	if got[0].LastPlayed == nil || !got[0].LastPlayed.Equal(newer) {
		t.Errorf("expected latest LastPlayed=%v, got %v", newer, got[0].LastPlayed)
	}
}

func TestPreserveCatalogEntriesAndFilterEpicWrappers(t *testing.T) {
	existing := []domain.UnifiedGame{
		{Id: "epic:legendary:AlanWake2", Platform: domain.PlatformEpic, Title: "Alan Wake 2"},
		{Id: "ea:catalog:123@slug", Platform: domain.PlatformEa, Title: "Dead Space"},
	}
	scanned := []domain.UnifiedGame{
		{Id: "ubisoft:path:1", Platform: domain.PlatformUbisoft, Title: "Assassin's Creed Valhalla", IsInstalled: true},
		{Id: "epic:manifest:1", Platform: domain.PlatformEpic, Title: "Assassin's Creed Valhalla (PC)", IsInstalled: true},
	}

	preserved := domain.PreserveCatalogEntriesForFailedProviders(scanned, existing, map[domain.Platform]bool{domain.PlatformEpic: true})
	if len(preserved) != 3 {
		t.Fatalf("expected 3 games after preserving failed Epic catalog, got %d", len(preserved))
	}

	filtered := domain.FilterEpicWrappers(preserved)
	if len(filtered) != 2 {
		t.Fatalf("expected installed Epic wrapper around Ubisoft native game to be filtered, got %d", len(filtered))
	}
}

func TestGroupByTitleAndInstallTargets(t *testing.T) {
	games := []domain.UnifiedGame{
		{Id: "steam:292030", Platform: domain.PlatformSteam, PlatformGameId: "292030", Title: "The Witcher 3", IsInstalled: false},
		{Id: "gog:1207664643", Platform: domain.PlatformGog, PlatformGameId: "1207664643", Title: "The Witcher 3", IsInstalled: false, CoverPath: `C:\covers\w3.jpg`},
		{Id: "custom:abc", Platform: domain.PlatformCustom, Title: "The Witcher 3", IsInstalled: true},
	}

	grouped := domain.GroupByTitle(games)
	if len(grouped) != 2 {
		t.Fatalf("expected 2 entries (Steam+GOG grouped, Custom untouched), got %d", len(grouped))
	}

	var steamEntry domain.UnifiedGame
	for _, g := range grouped {
		if g.Platform == domain.PlatformSteam {
			steamEntry = g
		}
	}
	if len(steamEntry.AlternateListings) != 1 || steamEntry.CoverPath != `C:\covers\w3.jpg` {
		t.Fatalf("expected GOG alternate and inherited cover path, got %+v", steamEntry)
	}
	if targets := domain.DistinctUninstalledInstallTargets(steamEntry); len(targets) != 2 {
		t.Fatalf("expected 2 distinct uninstalled targets, got %d", len(targets))
	}
	if listings := domain.DistinctStoreListings(steamEntry); len(listings) != 2 {
		t.Fatalf("expected 2 distinct store listings, got %d", len(listings))
	}
}

func TestApplyFilterPipelineWithAlternates(t *testing.T) {
	gog := domain.PlatformGog
	games := []domain.UnifiedGame{
		{
			Id:       "steam:1",
			Platform: domain.PlatformSteam,
			Title:    "Cyberpunk 2077",
			AlternateListings: []domain.UnifiedGame{
				{Id: "gog:1", Platform: domain.PlatformGog, Title: "Cyberpunk 2077"},
			},
		},
	}

	withoutAlt := domain.ApplyFilterPipeline(games, domain.FilterOptions{Platform: &gog, MatchAlternates: false})
	if len(withoutAlt) != 0 {
		t.Fatalf("expected 0 matches when MatchAlternates=false, got %d", len(withoutAlt))
	}
	withAlt := domain.ApplyFilterPipeline(games, domain.FilterOptions{Platform: &gog, MatchAlternates: true})
	if len(withAlt) != 1 {
		t.Fatalf("expected 1 match when MatchAlternates=true, got %d", len(withAlt))
	}
	if domain.ResolveDefaultSort(games) != domain.SortTitleAsc {
		t.Errorf("expected SortTitleAsc when no game has LastPlayed")
	}
}

func TestBuildCustomGame(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "MyIndieGame.exe")
	if err := os.WriteFile(exe, []byte("MZ"), 0o600); err != nil {
		t.Fatal(err)
	}

	g, err := domain.BuildCustomGame("", exe)
	if err != nil {
		t.Fatalf("BuildCustomGame failed: %v", err)
	}
	if g.Platform != domain.PlatformCustom || g.Title != "MyIndieGame" || !g.IsInstalled || g.InstallPath != dir {
		t.Errorf("unexpected custom game: %+v", g)
	}
	if _, err := domain.BuildCustomGame("Missing", filepath.Join(dir, "missing.exe")); err == nil {
		t.Errorf("expected error for missing executable")
	}
}

func TestApplyFilterPipeline_PlaytimeAndDefaultSort(t *testing.T) {
	t1 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	t2 := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)

	games := []domain.UnifiedGame{
		{Id: "1", Platform: domain.PlatformSteam, Title: "Hades", IsInstalled: true, IsFavorite: true, PlaytimeMinutes: 120, LastPlayed: &t1},
		{Id: "2", Platform: domain.PlatformEpic, Title: "Alan Wake 2", IsInstalled: false, IsFavorite: false, PlaytimeMinutes: 600, LastPlayed: &t2},
		{Id: "3", Platform: domain.PlatformSteam, Title: "Hollow Knight", IsInstalled: true, IsFavorite: false, PlaytimeMinutes: 300},
	}

	steam := domain.PlatformSteam
	res := domain.ApplyFilterPipeline(games, domain.FilterOptions{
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

	if domain.ResolveDefaultSort(games) != domain.SortLastPlayedDesc {
		t.Errorf("expected SortLastPlayedDesc when at least one game has LastPlayed")
	}
}

func TestIsExcluded(t *testing.T) {
	if !domain.IsExcluded(domain.UnifiedGame{Platform: domain.PlatformSteam, PlatformGameId: "228980", Title: "Steamworks Common Redistributables"}) {
		t.Errorf("expected Steamworks Common Redistributables to be excluded")
	}
	if !domain.IsExcluded(domain.UnifiedGame{Platform: domain.PlatformRiot, PlatformGameId: "valorant.live", Title: "VALORANT"}) {
		t.Errorf("expected Riot dotted id to be excluded")
	}
	if domain.IsExcluded(domain.UnifiedGame{Platform: domain.PlatformSteam, PlatformGameId: "620", Title: "Portal 2"}) {
		t.Errorf("did not expect Portal 2 to be excluded")
	}
}

func TestDeduplicateAndConsolidate_BothOrderings(t *testing.T) {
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

	for name, input := range map[string][]domain.UnifiedGame{
		"installed_first": {installed, cloud},
		"cloud_first":     {cloud, installed},
	} {
		t.Run(name, func(t *testing.T) {
			for fnName, got := range map[string][]domain.UnifiedGame{
				"Deduplicate":                   domain.Deduplicate(input),
				"ConsolidatePlatformDuplicates": domain.ConsolidatePlatformDuplicates(input),
			} {
				if len(got) != 1 {
					t.Fatalf("%s: expected 1 game, got %d (%+v)", fnName, len(got), got)
				}
				g := got[0]
				if g.Id != installed.Id || !g.IsInstalled || !g.IsFavorite || g.PlaytimeMinutes != 320 ||
					g.LastPlayed == nil || !g.LastPlayed.Equal(newer) ||
					g.CoverPath != cloud.CoverPath || !g.HasCustomCover || g.CatalogCoverUrl != cloud.CatalogCoverUrl {
					t.Errorf("%s: unexpected consolidated game: %+v", fnName, g)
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

	got := domain.ConsolidatePlatformDuplicates(games)
	if len(got) != 4 {
		t.Fatalf("expected 4 games, got %d", len(got))
	}
	if got[0].Id != "epic:manifest:abc" || !got[0].IsInstalled || !got[0].IsFavorite {
		t.Errorf("expected installed Epic entry with IsFavorite=true, got %+v", got[0])
	}
}

func TestGroupByTitle_DuplicateSteamAndGamePass(t *testing.T) {
	games := []domain.UnifiedGame{
		{Id: "steam:path:abc123", Platform: domain.PlatformSteam, PlatformGameId: "753640", Title: "Resident Evil 2", IsInstalled: true, PlaytimeMinutes: 60},
		{Id: "steam:753640", Platform: domain.PlatformSteam, PlatformGameId: "753640", Title: "Resident Evil 2", IsInstalled: false, IsFavorite: true, PlaytimeMinutes: 240},
		{Id: "gamepass:catalog:re2", Platform: domain.PlatformGamePass, PlatformGameId: "9NBLGGH5RE2", Title: "Resident Evil 2", IsInstalled: false, CoverPath: `C:\Covers\gamepass_re2.jpg`},
	}

	grouped := domain.GroupByTitle(games)
	if len(grouped) != 1 {
		t.Fatalf("expected 1 grouped game, got %d (%+v)", len(grouped), grouped)
	}
	primary := grouped[0]
	if primary.Id != "steam:path:abc123" || !primary.IsInstalled || !primary.IsFavorite || primary.PlaytimeMinutes != 240 {
		t.Fatalf("unexpected primary: %+v", primary)
	}
	if len(primary.AlternateListings) != 1 || primary.AlternateListings[0].Platform != domain.PlatformGamePass {
		t.Fatalf("expected 1 Game Pass alternate, got %+v", primary.AlternateListings)
	}
	if primary.CoverPath != `C:\Covers\gamepass_re2.jpg` {
		t.Errorf("expected inherited fallback CoverPath, got %q", primary.CoverPath)
	}
}

func TestUninstalledInstallTargets_OrderAndFiltering(t *testing.T) {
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
	targets := domain.UninstalledInstallTargets(game)
	if len(targets) != 3 || targets[0].Id != "steam:753640" || targets[1].Id != "gamepass:re2" || targets[2].Id != "gog:re2" {
		t.Fatalf("unexpected targets: %+v", targets)
	}

	allInstalled := domain.UnifiedGame{
		Id:          "steam:path:abc",
		Platform:    domain.PlatformSteam,
		IsInstalled: true,
		AlternateListings: []domain.UnifiedGame{
			{Id: "gamepass:re2", Platform: domain.PlatformGamePass, IsInstalled: true},
		},
	}
	if got := domain.UninstalledInstallTargets(allInstalled); len(got) != 0 {
		t.Fatalf("expected 0 uninstalled targets, got %d", len(got))
	}
}
