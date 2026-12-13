//go:build windows

package winapi

import "golang.org/x/sys/windows"

var procSetProcessDpiAwarenessContext = windows.NewLazySystemDLL("user32.dll").NewProc("SetProcessDpiAwarenessContext")

// dpiAwarenessContextPerMonitorAwareV2 corresponds to DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 ((DPI_AWARENESS_CONTEXT)-4).
const dpiAwarenessContextPerMonitorAwareV2 = ^uintptr(3)

// EnablePerMonitorV2DPI ensures the entire process (not only Gio's window thread)
// runs with Per-Monitor V2 DPI awareness. Without process-level PerMonitorV2,
// Windows mixed-mode DPI virtualization scales WM_POINTERUPDATE coordinates by
// 1/scale during SetCapture drags (e.g. 0.8x at 125% DPI) while WM_POINTERDOWN
// and WM_POINTERUP stay in physical pixels.
func EnablePerMonitorV2DPI() {
	if err := procSetProcessDpiAwarenessContext.Find(); err != nil {
		return
	}
	_, _, _ = procSetProcessDpiAwarenessContext.Call(dpiAwarenessContextPerMonitorAwareV2)
}
