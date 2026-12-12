package logging

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/Davidjc13/OpenGameHUB/internal/storage"
)

const maxLogBytes = 2 << 20 // 2 MiB rotation threshold

// Logger writes timestamped, secret-sanitized diagnostic entries to app.log with rotation.
type Logger struct {
	mu   sync.Mutex
	path string
	file *os.File
}

var (
	defaultMu sync.Mutex
	defaultL  *Logger

	secretKVRe     = regexp.MustCompile(`(?i)\b(access_token|refresh_token|id_token|code|code_verifier|api_key|apikey|key|client_secret|password|token)=([^&\s"']+)`)
	bearerRe       = regexp.MustCompile(`(?i)\bBearer\s+[A-Za-z0-9._\-+/=]+`)
	xblHeaderRe    = regexp.MustCompile(`(?i)\bXBL3\.0\s+x=[^;\s]+;[^\s"']+`)
)

// Sanitize redacts common OAuth tokens, authorization codes, and API keys from log lines.
func Sanitize(msg string) string {
	s := secretKVRe.ReplaceAllString(msg, "$1=[REDACTED]")
	s = bearerRe.ReplaceAllString(s, "Bearer [REDACTED]")
	s = xblHeaderRe.ReplaceAllString(s, "XBL3.0 [REDACTED]")
	return s
}

// DefaultLogPath returns %LocalAppData%\OpenGameHUB\logs\app.log.
func DefaultLogPath() string {
	return filepath.Join(storage.LogsDir(), "app.log")
}

// Open opens (or creates) a persistent log file at path.
func Open(path string) (*Logger, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	l := &Logger{path: path}
	if err := l.openFileLocked(); err != nil {
		return nil, err
	}
	return l, nil
}

// InitDefault initializes the global logger at DefaultLogPath.
func InitDefault() (*Logger, error) {
	defaultMu.Lock()
	defer defaultMu.Unlock()
	if defaultL != nil {
		return defaultL, nil
	}
	l, err := Open(DefaultLogPath())
	if err != nil {
		return nil, err
	}
	defaultL = l
	return l, nil
}

// CloseDefault closes the global logger if initialized.
func CloseDefault() {
	defaultMu.Lock()
	l := defaultL
	defaultL = nil
	defaultMu.Unlock()
	if l != nil {
		_ = l.Close()
	}
}

func Infof(format string, args ...any) {
	if l := getDefault(); l != nil {
		l.Write("INFO", fmt.Sprintf(format, args...))
	}
}

func Warnf(format string, args ...any) {
	if l := getDefault(); l != nil {
		l.Write("WARN", fmt.Sprintf(format, args...))
	}
}

func Errorf(format string, args ...any) {
	if l := getDefault(); l != nil {
		l.Write("ERROR", fmt.Sprintf(format, args...))
	}
}

func Crash(recovered any, stack []byte) {
	if l := getDefault(); l != nil {
		l.Write("FATAL", fmt.Sprintf("panic: %v\n%s", recovered, strings.TrimSpace(string(stack))))
	}
}

func getDefault() *Logger {
	defaultMu.Lock()
	defer defaultMu.Unlock()
	return defaultL
}

func (l *Logger) Path() string {
	return l.path
}

func (l *Logger) Write(level, message string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.file == nil {
		return
	}
	l.rotateIfNeededLocked()
	ts := time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
	line := fmt.Sprintf("%s [%s] %s\n", ts, level, Sanitize(message))
	_, _ = l.file.WriteString(line)
	_ = l.file.Sync()
}

func (l *Logger) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.file == nil {
		return nil
	}
	err := l.file.Close()
	l.file = nil
	return err
}

func (l *Logger) openFileLocked() error {
	f, err := os.OpenFile(l.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	l.file = f
	return nil
}

func (l *Logger) rotateIfNeededLocked() {
	st, err := l.file.Stat()
	if err != nil || st.Size() < maxLogBytes {
		return
	}
	_ = l.file.Close()
	l.file = nil
	backup := l.path + ".1"
	_ = os.Remove(backup)
	_ = os.Rename(l.path, backup)
	_ = l.openFileLocked()
}
