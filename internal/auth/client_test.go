package auth

import (
	"os"
	"path/filepath"
	"testing"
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

	CleanupOrphanedProfilesAt(root)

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
	if got := FindAuthHostExecutable(); got != tmp {
		t.Fatalf("expected %q, got %q", tmp, got)
	}
}
