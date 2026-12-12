//go:build windows

package winapi

import (
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

type ProcessInfo struct {
	PID       uint32
	Name      string
	ImagePath string
}

// SnapshotProcesses enumerates running Windows processes via CreateToolhelp32Snapshot
// with zero WMI overhead.
func SnapshotProcesses() []ProcessInfo {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer windows.CloseHandle(snap)

	var pe windows.ProcessEntry32
	pe.Size = uint32(unsafe.Sizeof(pe))
	if err := windows.Process32First(snap, &pe); err != nil {
		return nil
	}

	var out []ProcessInfo
	for {
		name := syscall.UTF16ToString(pe.ExeFile[:])
		imgPath := queryProcessImagePath(pe.ProcessID)
		out = append(out, ProcessInfo{
			PID:       pe.ProcessID,
			Name:      name,
			ImagePath: imgPath,
		})
		if err := windows.Process32Next(snap, &pe); err != nil {
			break
		}
	}
	return out
}

func queryProcessImagePath(pid uint32) string {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(h)

	buf := make([]uint16, windows.MAX_PATH*2)
	size := uint32(len(buf))
	if err := windows.QueryFullProcessImageName(h, 0, &buf[0], &size); err != nil {
		return ""
	}
	return filepath.Clean(syscall.UTF16ToString(buf[:size]))
}

// IsSteamAppRunning reads HKCU\Software\Valve\Steam\RunningAppID.
func IsSteamAppRunning(appID string) bool {
	want, err := strconv.ParseUint(strings.TrimSpace(appID), 10, 64)
	if err != nil || want == 0 {
		return false
	}
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Valve\Steam`, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()

	val, _, err := k.GetIntegerValue("RunningAppID")
	return err == nil && val == want
}
