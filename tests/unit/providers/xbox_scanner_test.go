package providers_test

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/Davidjc13/OpenGameHUB/internal/domain"
	"github.com/Davidjc13/OpenGameHUB/internal/providers/xbox"
)

func buildGamingRootBytes(relPath string) []byte {
	var buf bytes.Buffer
	buf.WriteString("RGBX")
	_ = binary.Write(&buf, binary.LittleEndian, uint32(1))
	for _, u := range utf16.Encode([]rune(relPath)) {
		_ = binary.Write(&buf, binary.LittleEndian, u)
	}
	_ = binary.Write(&buf, binary.LittleEndian, uint16(0))
	return buf.Bytes()
}

func TestParseGamingRoot(t *testing.T) {
	raw := buildGamingRootBytes(`XboxGames\`)
	got, ok := xbox.ParseGamingRoot(raw)
	if !ok || got != `XboxGames\` {
		t.Fatalf("expected XboxGames\\, got %q ok=%v", got, ok)
	}

	if _, ok := xbox.ParseGamingRoot([]byte("NOPE123456")); ok {
		t.Fatal("expected invalid magic to fail")
	}
}

func TestScanInstalledFromRoots(t *testing.T) {
	root := filepath.Join(t.TempDir(), "XboxGames")
	gameContent := filepath.Join(root, "Halo Infinite", "Content")
	if err := os.MkdirAll(gameContent, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(gameContent, "HaloInfinite.exe"), []byte("exe"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(gameContent, "logo.png"), []byte("png"), 0o644); err != nil {
		t.Fatal(err)
	}
	manifest := `<?xml version="1.0" encoding="utf-8"?>
<Package>
  <Identity Name="Microsoft.254428597CFE2" />
  <Properties>
    <DisplayName>Halo Infinite</DisplayName>
    <Logo>logo.png</Logo>
    <Category>Games</Category>
  </Properties>
  <Applications>
    <Application Id="Game" Executable="HaloInfinite.exe">
      <VisualElements Square150x150Logo="logo.png" />
    </Application>
  </Applications>
</Package>`
	if err := os.WriteFile(filepath.Join(gameContent, "AppxManifest.xml"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}

	games := xbox.ScanInstalledFromRoots([]string{root})
	if len(games) != 1 {
		t.Fatalf("expected 1 game, got %d: %+v", len(games), games)
	}
	g := games[0]
	if g.Platform != domain.PlatformGamePass || g.Title != "Halo Infinite" || g.PlatformGameId != "Microsoft.254428597CFE2" {
		t.Fatalf("unexpected game fields: %+v", g)
	}
	exePart := strings.Split(g.LaunchSpec.Value, "|")[0]
	if g.LaunchSpec.Kind != "executable" || filepath.Base(exePart) != "HaloInfinite.exe" {
		t.Fatalf("unexpected launch spec: %+v", g.LaunchSpec)
	}
	if filepath.Base(g.CatalogCoverUrl) != "logo.png" {
		t.Fatalf("expected cover logo.png, got %q", g.CatalogCoverUrl)
	}
}
