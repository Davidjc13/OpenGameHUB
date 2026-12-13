package logging

import (
	"fmt"
	"os"

	"github.com/Davidjc13/OpenGameHUB/internal/application"
	"github.com/Davidjc13/OpenGameHUB/internal/storage"
	"github.com/Davidjc13/OpenGameHUB/internal/winapi"
)

// Compile-time port conformance check.
var _ application.Logger = (*LoggerAdapter)(nil)

// LoggerAdapter adapts a *Logger (or the global default logger when nil)
// to application.Logger.
type LoggerAdapter struct {
	logger *Logger
}

// NewLoggerAdapter returns a LoggerAdapter targeting l, or the global default logger if l is nil.
func NewLoggerAdapter(l *Logger) *LoggerAdapter {
	return &LoggerAdapter{logger: l}
}

func (a *LoggerAdapter) Infof(format string, args ...any) {
	if a != nil && a.logger != nil {
		a.logger.Write("INFO", fmt.Sprintf(format, args...))
		return
	}
	Infof(format, args...)
}

func (a *LoggerAdapter) Warnf(format string, args ...any) {
	if a != nil && a.logger != nil {
		a.logger.Write("WARN", fmt.Sprintf(format, args...))
		return
	}
	Warnf(format, args...)
}

func (a *LoggerAdapter) Errorf(format string, args ...any) {
	if a != nil && a.logger != nil {
		a.logger.Write("ERROR", fmt.Sprintf(format, args...))
		return
	}
	Errorf(format, args...)
}

// OpenLogsFolder ensures the logs directory exists and opens it in File Explorer.
func (a *LoggerAdapter) OpenLogsFolder() error {
	dir := storage.LogsDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return winapi.OpenFolderInExplorer(dir)
}
