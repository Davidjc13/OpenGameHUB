package providers_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Davidjc13/OpenGameHUB/internal/domain"
	"github.com/Davidjc13/OpenGameHUB/internal/library"
	"github.com/Davidjc13/OpenGameHUB/internal/providers/riot"
	"github.com/Davidjc13/OpenGameHUB/internal/providers/rockstar"
	"github.com/Davidjc13/OpenGameHUB/internal/providers/ubisoft"
)

func TestUbisoftBuildInstalledGame(t *testing.T) {
	dir := t.TempDir()
	g, ok := ubisoft.BuildInstalledGame("5059", dir, "Assassin's Creed Valhalla", "https://ubistatic3-a.akamaihd.net/test.jpg")
	if !ok {
		t.Fatal("expected valid ubisoft installed game")
	}
	if g.Platform != domain.PlatformUbisoft || !strings.HasPrefix(g.Id, "ubisoft:path:") || g.LaunchSpec.Value != "uplay://launch/5059/0" {
		t.Fatalf("unexpected ubisoft game: %+v", g)
	}
}

func TestRiotScanInstalledFromDir(t *testing.T) {
	tmp := t.TempDir()
	metaDir := filepath.Join(tmp, "Metadata")
	gameDir := filepath.Join(tmp, "VALORANT", "live")
	if err := os.MkdirAll(filepath.Join(metaDir, "valorant.live"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(gameDir, 0o755); err != nil {
		t.Fatal(err)
	}
	yamlCfg := "product_install_full_path: \"" + filepath.ToSlash(gameDir) + "\"\n"
	if err := os.WriteFile(filepath.Join(metaDir, "valorant.live", "valorant.live.product_settings.yaml"), []byte(yamlCfg), 0o644); err != nil {
		t.Fatal(err)
	}

	games := riot.ScanInstalledFromDir(metaDir, `C:\Riot Games\Riot Client\RiotClientServices.exe`)
	if len(games) != 1 {
		t.Fatalf("expected 1 riot game, got %d: %+v", len(games), games)
	}
	if games[0].Title != "VALORANT" || !strings.HasPrefix(games[0].Id, "riot:path:") || games[0].CatalogCoverUrl == "" {
		t.Fatalf("unexpected riot game: %+v", games[0])
	}
}

func TestRockstarBuildInstalledGame(t *testing.T) {
	dir := t.TempDir()
	g, ok := rockstar.BuildInstalledGame("rdr2", "Red Dead Redemption 2", dir, `C:\Program Files\Rockstar Games\Launcher\Launcher.exe`)
	if !ok {
		t.Fatal("expected valid rockstar installed game")
	}
	if g.Platform != domain.PlatformRockstar || !strings.HasPrefix(g.Id, "rockstar:path:") || g.CatalogCoverUrl == "" {
		t.Fatalf("unexpected rockstar game: %+v", g)
	}
}

func TestFilterEpicWrappers(t *testing.T) {
	in := []domain.UnifiedGame{
		{Id: "riot:path:1111", Platform: domain.PlatformRiot, Title: "VALORANT", IsInstalled: true},
		{Id: "epic:manifest:val", Platform: domain.PlatformEpic, Title: "VALORANT", IsInstalled: true},
		{Id: "epic:manifest:alan", Platform: domain.PlatformEpic, Title: "Alan Wake 2", IsInstalled: true},
	}
	out := library.FilterEpicWrappers(in)
	if len(out) != 2 {
		t.Fatalf("expected 2 games after removing Epic wrapper, got %d: %+v", len(out), out)
	}
	for _, g := range out {
		if g.Id == "epic:manifest:val" {
			t.Fatal("Epic wrapper for VALORANT should have been filtered out")
		}
	}
}
