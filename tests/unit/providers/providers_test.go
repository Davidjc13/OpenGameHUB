package providers_test

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/Davidjc13/OpenGameHUB/internal/covers"
	"github.com/Davidjc13/OpenGameHUB/internal/domain"
	"github.com/Davidjc13/OpenGameHUB/internal/providers/steam"
	"github.com/Davidjc13/OpenGameHUB/internal/providers/xbox"
)

func TestSteamScanInstalledFromDir(t *testing.T) {
	root := t.TempDir()
	steamapps := filepath.Join(root, "steamapps")
	gameDir := filepath.Join(steamapps, "common", "Portal 2")
	if err := os.MkdirAll(gameDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "steam.exe"), []byte("exe"), 0o600); err != nil {
		t.Fatal(err)
	}

	acf := `"AppState"
{
	"appid"		"620"
	"name"		"Portal 2"
	"installdir"	"Portal 2"
}
`
	if err := os.WriteFile(filepath.Join(steamapps, "appmanifest_620.acf"), []byte(acf), 0o600); err != nil {
		t.Fatal(err)
	}

	// Excluded redistributable should be filtered out
	redistDir := filepath.Join(steamapps, "common", "Steamworks Shared")
	_ = os.MkdirAll(redistDir, 0o755)
	redistAcf := `"AppState"
{
	"appid"		"228980"
	"name"		"Steamworks Common Redistributables"
	"installdir"	"Steamworks Shared"
}
`
	_ = os.WriteFile(filepath.Join(steamapps, "appmanifest_228980.acf"), []byte(redistAcf), 0o600)

	games := steam.ScanInstalledFromDir(root)
	if len(games) != 1 {
		t.Fatalf("expected 1 installed steam game, got %d", len(games))
	}
	g := games[0]
	if g.Title != "Portal 2" || g.Platform != domain.PlatformSteam || g.PlatformGameId != "620" {
		t.Errorf("unexpected steam game: %+v", g)
	}
	if g.LaunchSpec.Kind != "launcher-args" {
		t.Errorf("expected launcher-args spec, got %+v", g.LaunchSpec)
	}
}

func TestXboxReadManifest(t *testing.T) {
	dir := t.TempDir()
	logoPath := filepath.Join(dir, "Assets", "Square150x150Logo.png")
	_ = os.MkdirAll(filepath.Dir(logoPath), 0o755)
	_ = os.WriteFile(logoPath, []byte("fake"), 0o600)

	xmlContent := `<?xml version="1.0" encoding="utf-8"?>
<Package xmlns="http://schemas.microsoft.com/appx/manifest/foundation/windows10"
         xmlns:uap="http://schemas.microsoft.com/appx/manifest/uap/windows10">
  <Properties>
    <DisplayName>Halo Infinite</DisplayName>
    <Category>Games</Category>
    <Logo>Assets\Logo.png</Logo>
  </Properties>
  <Applications>
    <Application Id="Game" Executable="HaloInfinite.exe">
      <uap:VisualElements Square150x150Logo="Assets\Square150x150Logo.png" />
    </Application>
  </Applications>
</Package>`

	manifestPath := filepath.Join(dir, "AppxManifest.xml")
	if err := os.WriteFile(manifestPath, []byte(xmlContent), 0o600); err != nil {
		t.Fatal(err)
	}

	info, err := xbox.ReadManifest(manifestPath)
	if err != nil {
		t.Fatalf("ReadManifest failed: %v", err)
	}
	if info.DisplayName != "Halo Infinite" || info.Executable != "HaloInfinite.exe" || info.CoverPath != logoPath {
		t.Errorf("unexpected manifest info: %+v", info)
	}
	if !xbox.IsGameManifest(info) {
		t.Errorf("expected IsGameManifest=true")
	}
}

func TestCoversNormalizeAndLRU(t *testing.T) {
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "src.png")
	dstPath := filepath.Join(dir, "norm.jpg")

	img := image.NewRGBA(image.Rect(0, 0, 1200, 1200))
	for y := 0; y < 1200; y++ {
		for x := 0; x < 1200; x++ {
			img.SetRGBA(x, y, color.RGBA{R: 40, G: 80, B: 160, A: 255})
		}
	}
	f, err := os.Create(srcPath)
	if err != nil {
		t.Fatal(err)
	}
	_ = png.Encode(f, img)
	_ = f.Close()

	if err := covers.NormalizeToCacheFile(srcPath, dstPath); err != nil {
		t.Fatalf("NormalizeToCacheFile failed: %v", err)
	}

	thumb, err := covers.DecodeThumbnail(dstPath, 200, 300)
	if err != nil {
		t.Fatalf("DecodeThumbnail failed: %v", err)
	}
	if thumb.Bounds().Dx() != 200 || thumb.Bounds().Dy() != 300 {
		t.Fatalf("expected 200x300 thumbnail, got %v", thumb.Bounds())
	}

	cache := covers.NewLRUCache(2)
	cache.Put("a", thumb)
	cache.Put("b", thumb)
	cache.Put("c", thumb)
	if cache.Len() != 2 {
		t.Fatalf("expected LRU cap of 2, got %d", cache.Len())
	}
	if _, ok := cache.Get("a"); ok {
		t.Errorf("expected oldest key 'a' to be evicted")
	}
}
