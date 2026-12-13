//go:build windows

package winapi

import (
	"strings"

	"golang.org/x/sys/windows/registry"

	"github.com/Davidjc13/OpenGameHUB/internal/application"
)

// Compile-time port conformance checks.
var (
	_ application.FileDialogService   = (*DialogAdapter)(nil)
	_ application.MemoryMonitor       = (*MemoryAdapter)(nil)
	_ application.PresenceClient      = (*PresenceAdapter)(nil)
	_ application.SystemThemeDetector = (*ThemeAdapter)(nil)
)

// DialogAdapter adapts Win32 common file dialogs and message boxes to application.FileDialogService.
type DialogAdapter struct{}

func NewDialogAdapter() *DialogAdapter {
	return &DialogAdapter{}
}

func (d *DialogAdapter) OpenExecutable() (string, error) {
	p, ok := OpenFileDialog(
		"Select Game Executable",
		"Executables & Shortcuts (*.exe;*.lnk)", "*.exe;*.lnk",
		"All Files (*.*)", "*.*",
	)
	if !ok {
		return "", nil
	}
	return p, nil
}

func (d *DialogAdapter) OpenImage() (string, error) {
	p, ok := OpenFileDialog(
		"Select Cover Image",
		"Images (*.jpg;*.jpeg;*.png;*.webp)", "*.jpg;*.jpeg;*.png;*.webp",
		"All Files (*.*)", "*.*",
	)
	if !ok {
		return "", nil
	}
	return p, nil
}

func (d *DialogAdapter) OpenJSON() (string, error) {
	p, ok := OpenFileDialog(
		"Import Preferences",
		"JSON Files (*.json)", "*.json",
		"All Files (*.*)", "*.*",
	)
	if !ok {
		return "", nil
	}
	return p, nil
}

func (d *DialogAdapter) SaveJSON(defaultName string) (string, error) {
	if strings.TrimSpace(defaultName) == "" {
		defaultName = "OpenGameHUB-preferences.json"
	}
	p, ok := SaveFileDialog(
		"Export Preferences",
		defaultName,
		"json",
		"JSON Files (*.json)", "*.json",
	)
	if !ok {
		return "", nil
	}
	return p, nil
}

func (d *DialogAdapter) ShowError(title, msg string) {
	ShowErrorMessageBox(title, msg)
}

// MemoryAdapter adapts Windows process memory telemetry and working-set trimming
// to application.MemoryMonitor.
type MemoryAdapter struct{}

func NewMemoryAdapter() *MemoryAdapter {
	return &MemoryAdapter{}
}

func (m *MemoryAdapter) CaptureSnapshot() application.MemorySnapshot {
	snap := CaptureMemorySnapshot()
	return application.MemorySnapshot{
		WorkingSetBytes:  snap.WorkingSetBytes,
		PrivateBytes:     snap.PrivateBytes,
		GoHeapAllocBytes: snap.GoHeapAllocBytes,
		GoHeapSysBytes:   snap.GoHeapSysBytes,
		NumGC:            snap.NumGC,
		NumGoroutines:    snap.NumGoroutines,
	}
}

func (m *MemoryAdapter) TrimWorkingSet() {
	TrimWorkingSet()
}

// PresenceAdapter wraps *DiscordIPC to implement application.PresenceClient.
type PresenceAdapter struct {
	ipc *DiscordIPC
}

func NewPresenceAdapter(ipc *DiscordIPC) *PresenceAdapter {
	if ipc == nil {
		ipc = NewDiscordIPC()
	}
	return &PresenceAdapter{ipc: ipc}
}

func (p *PresenceAdapter) SetPlaying(title, appID string) {
	if p == nil || p.ipc == nil {
		return
	}
	p.ipc.Publish(appID, &DiscordActivity{
		Details: strings.TrimSpace(title),
		State:   "Playing via OpenGameHUB",
	})
}

func (p *PresenceAdapter) SetActivity(details, state, appID string) {
	if p == nil || p.ipc == nil {
		return
	}
	p.ipc.Publish(appID, &DiscordActivity{
		Details: details,
		State:   state,
	})
}

func (p *PresenceAdapter) Clear() {
	if p == nil || p.ipc == nil {
		return
	}
	p.ipc.Publish("", nil)
}

func (p *PresenceAdapter) Close() {
	if p == nil || p.ipc == nil {
		return
	}
	p.ipc.Close()
}

// ThemeAdapter queries the Windows registry for the user's preferred app theme.
type ThemeAdapter struct{}

func NewThemeAdapter() *ThemeAdapter {
	return &ThemeAdapter{}
}

func (t *ThemeAdapter) IsSystemLightTheme() bool {
	return IsWindowsLightTheme()
}

// IsWindowsLightTheme returns true if Windows AppsUseLightTheme is enabled.
func IsWindowsLightTheme() bool {
	k, err := registry.OpenKey(
		registry.CURRENT_USER,
		`Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`,
		registry.QUERY_VALUE,
	)
	if err != nil {
		return false
	}
	defer k.Close()
	val, _, err := k.GetIntegerValue("AppsUseLightTheme")
	return err == nil && val == 1
}
