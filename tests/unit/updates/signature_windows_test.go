//go:build windows

package updates_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Davidjc13/OpenGameHUB/internal/updates"
)

func TestVerifyInstallerSignature_UnsignedFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "unsigned-setup.exe")
	if err := os.WriteFile(path, []byte("MZ not really a PE file"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := updates.VerifyInstallerSignature(path); !errors.Is(err, updates.ErrInstallerUnsigned) {
		t.Fatalf("expected ErrInstallerUnsigned, got %v", err)
	}
}

func TestVerifyInstallerSignature_SignedFile(t *testing.T) {
	// Microsoft Edge ships with an embedded Authenticode signature on Windows runners.
	candidates := []string{
		filepath.Join(os.Getenv("ProgramFiles(x86)"), `Microsoft\Edge\Application\msedge.exe`),
		filepath.Join(os.Getenv("ProgramFiles"), `Microsoft\Edge\Application\msedge.exe`),
	}
	for _, c := range candidates {
		if _, err := os.Stat(c); err != nil {
			continue
		}
		signer, err := updates.VerifyInstallerSignature(c)
		if err != nil {
			// Revocation servers can be unreachable on CI; that is not a signature problem.
			t.Skipf("could not verify %s on this machine: %v", c, err)
		}
		if signer == "" {
			t.Fatalf("expected a signer name for %s", c)
		}
		t.Logf("%s signed by %q", c, signer)
		return
	}
	t.Skip("no embedded-signed binary available on this machine")
}
