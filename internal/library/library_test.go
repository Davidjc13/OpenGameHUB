package library

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Davidjc13/OpenGameHUB/internal/domain"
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
