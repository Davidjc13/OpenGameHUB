package auth_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Davidjc13/OpenGameHUB/internal/auth"
)

func TestCleanupOrphanedProfilesAt(t *testing.T) {
	root := filepath.Join(t.TempDir(), "AuthProfile")
	orphan1 := filepath.Join(root, "session-1")
	orphan2 := filepath.Join(root, "session-2", "EBWebView")
	if err := os.MkdirAll(orphan1, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(orphan2, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(orphan1, "cookie.db"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	auth.CleanupOrphanedProfilesAt(root)

	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatalf("read root: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("expected 0 remaining entries, got %d", len(entries))
	}
}

func TestFindAuthHostExecutableEnvOverride(t *testing.T) {
	tmp := filepath.Join(t.TempDir(), "ogh-auth.exe")
	if err := os.WriteFile(tmp, []byte("stub"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("OPENGAMEHUB_AUTH_HOST_PATH", tmp)
	if got := auth.FindAuthHostExecutable(); got != tmp {
		t.Fatalf("expected %q, got %q", tmp, got)
	}
}

func TestFindAuthHostExecutableBinCandidate(t *testing.T) {
	t.Setenv("OPENGAMEHUB_AUTH_HOST_PATH", "")
	dir := t.TempDir()
	binExe := filepath.Join(dir, "bin", "ogh-auth.exe")
	if err := os.MkdirAll(filepath.Dir(binExe), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(binExe, []byte("stub"), 0o755); err != nil {
		t.Fatal(err)
	}
	origWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chdir(origWD) }()

	got := auth.FindAuthHostExecutable()
	if got != binExe {
		t.Fatalf("expected %q, got %q", binExe, got)
	}
}

func TestAuthHostAllowlistAndCodeExtractors(t *testing.T) {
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
}
