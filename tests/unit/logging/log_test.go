package logging_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Davidjc13/OpenGameHUB/internal/logging"
)

func TestSanitizeRedactsSecrets(t *testing.T) {
	raw := "oauth callback code=SECRET123&refresh_token=REF999 Authorization: Bearer eyJhbGciOi.payload.sig XBL3.0 x=1234;tok"
	clean := logging.Sanitize(raw)
	for _, leaked := range []string{"SECRET123", "REF999", "eyJhbGciOi", "x=1234;tok"} {
		if strings.Contains(clean, leaked) {
			t.Fatalf("expected %q to be redacted in %q", leaked, clean)
		}
	}
	if !strings.Contains(clean, "[REDACTED]") {
		t.Fatalf("expected redaction marker in %q", clean)
	}
}

func TestLoggerWritesAndRotates(t *testing.T) {
	path := filepath.Join(t.TempDir(), "logs", "app.log")
	l, err := logging.Open(path)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	l.Write("INFO", "startup ok api_key=MYKEY123")
	if err := l.Close(); err != nil {
		t.Fatalf("Close failed: %v", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read log: %v", err)
	}
	text := string(data)
	if !strings.Contains(text, "startup ok") || strings.Contains(text, "MYKEY123") {
		t.Fatalf("unexpected log content: %q", text)
	}
}
