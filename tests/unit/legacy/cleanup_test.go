package legacy_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Davidjc13/OpenGameHUB/internal/legacy"
)

func write(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func TestRemoveCSharpArtifactsKeepsUserData(t *testing.T) {
	dir := t.TempDir()
	keep := []string{
		"library.db",
		"settings.json",
		"secrets.dat",
		filepath.Join("xbox", "tokens.dat"),
		filepath.Join("epic", "tokens.dat"),
		filepath.Join("covers", "steam_10.jpg"),
		filepath.Join("logs", "app.log"),
		filepath.Join("AuthProfile", "abc", "Local State"),
	}
	for _, k := range keep {
		write(t, filepath.Join(dir, k))
	}
	write(t, filepath.Join(dir, "tools", "legendary.exe"))
	write(t, filepath.Join(dir, "tools", "legendary.exe.download"))
	write(t, filepath.Join(dir, "BattleNetProfile", "EBWebView", "Default", "Cookies"))

	removed, err := legacy.RemoveCSharpArtifacts(dir)
	if err != nil {
		t.Fatalf("RemoveCSharpArtifacts: %v", err)
	}
	if len(removed) != 4 {
		t.Fatalf("expected 4 removed paths (2 files, BattleNetProfile, empty tools), got %v", removed)
	}
	for _, gone := range []string{"tools", "BattleNetProfile"} {
		if exists(filepath.Join(dir, gone)) {
			t.Errorf("%s should have been removed", gone)
		}
	}
	for _, k := range keep {
		if !exists(filepath.Join(dir, k)) {
			t.Errorf("user data %s must be kept", k)
		}
	}

	// Second run is a no-op.
	if removed, err := legacy.RemoveCSharpArtifacts(dir); err != nil || len(removed) != 0 {
		t.Fatalf("second run should do nothing, got %v, %v", removed, err)
	}
}

func TestRemoveCSharpArtifactsKeepsNonEmptyToolsFolder(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "tools", "legendary.exe"))
	write(t, filepath.Join(dir, "tools", "something-else.txt"))

	if _, err := legacy.RemoveCSharpArtifacts(dir); err != nil {
		t.Fatal(err)
	}
	if exists(filepath.Join(dir, "tools", "legendary.exe")) {
		t.Error("legendary.exe should be removed")
	}
	if !exists(filepath.Join(dir, "tools", "something-else.txt")) {
		t.Error("unknown files in tools must be kept")
	}
}

func TestRemoveCSharpArtifactsRejectsEmptyDir(t *testing.T) {
	if _, err := legacy.RemoveCSharpArtifacts(""); err == nil {
		t.Fatal("expected an error for an empty data directory")
	}
}
