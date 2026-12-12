//go:build windows

package winapi

import (
	"runtime"
	"syscall"
	"unsafe"
)

var (
	modPsapi                    = syscall.NewLazyDLL("psapi.dll")
	procGetProcessMemInfo       = modPsapi.NewProc("GetProcessMemoryInfo")
	procGetCurrentProcess       = modKernel32.NewProc("GetCurrentProcess")
	procSetProcessWorkingSetSz  = modKernel32.NewProc("SetProcessWorkingSetSize")
)

// TrimWorkingSet asks Windows to release unused physical pages from the process working set
// (identical to C# PostSyncMemoryCleanup.TryTrimWorkingSet).
func TrimWorkingSet() {
	hProc, _, _ := procGetCurrentProcess.Call()
	negOne := ^uintptr(0)
	_, _, _ = procSetProcessWorkingSetSz.Call(hProc, negOne, negOne)
}

type processMemoryCountersEx struct {
	CB                         uint32
	PageFaultCount             uint32
	PeakWorkingSetSize         uintptr
	WorkingSetSize             uintptr
	QuotaPeakPagedPoolUsage    uintptr
	QuotaPagedPoolUsage        uintptr
	QuotaPeakNonPagedPoolUsage uintptr
	QuotaNonPagedPoolUsage     uintptr
	PagefileUsage              uintptr
	PeakPagefileUsage          uintptr
	PrivateUsage               uintptr
}

type MemorySnapshot struct {
	WorkingSetBytes  uint64
	PrivateBytes     uint64
	GoHeapAllocBytes uint64
	GoHeapSysBytes   uint64
	NumGC            uint32
	NumGoroutines    int
}

func CaptureMemorySnapshot() MemorySnapshot {
	var memStats runtime.MemStats
	runtime.ReadMemStats(&memStats)

	snap := MemorySnapshot{
		GoHeapAllocBytes: memStats.HeapAlloc,
		GoHeapSysBytes:   memStats.HeapSys,
		NumGC:            memStats.NumGC,
		NumGoroutines:    runtime.NumGoroutine(),
	}

	hProc, _, _ := procGetCurrentProcess.Call()
	var pmc processMemoryCountersEx
	pmc.CB = uint32(unsafe.Sizeof(pmc))

	r, _, _ := procGetProcessMemInfo.Call(
		hProc,
		uintptr(unsafe.Pointer(&pmc)),
		uintptr(pmc.CB),
	)
	if r != 0 {
		snap.WorkingSetBytes = uint64(pmc.WorkingSetSize)
		snap.PrivateBytes = uint64(pmc.PrivateUsage)
	}

	return snap
}
