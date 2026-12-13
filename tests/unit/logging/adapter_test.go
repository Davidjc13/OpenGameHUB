package logging_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Davidjc13/OpenGameHUB/internal/logging"
)

func TestLoggerAdapter_WritesSanitizedLines(t *testing.T) {
	logPath := filepath.Join(t.TempDir(), "adapter.log")
	l, err := logging.Open(logPath)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer l.Close()

	adapter := logging.NewLoggerAdapter(l)
	adapter.Infof("connected token=secret123")
	adapter.Warnf("warning %d", 1)
	adapter.Errorf("error %s", "boom")

	raw, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	text := string(raw)
	if strings.Contains(text, "secret123") || !strings.Contains(text, "token=[REDACTED]") {
		t.Fatalf("expected sanitized output, got %q", text)
	}
	if !strings.Contains(text, "[WARN] warning 1") || !strings.Contains(text, "[ERROR] error boom") {
		t.Fatalf("missing expected log levels in %q", text)
	}
}
