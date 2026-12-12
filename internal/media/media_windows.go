//go:build windows

package media

import (
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"unsafe"
)

const (
	vkVolumeMute      = 0xAD
	vkVolumeDown      = 0xAE
	vkVolumeUp        = 0xAF
	vkMediaNextTrack  = 0xB0
	vkMediaPrevTrack  = 0xB1
	vkMediaPlayPause  = 0xB3
	keyEventKeyUp     = 0x0002

	wmAppCommand      = 0x0319
	appCmdNext        = 11
	appCmdPrevious    = 12
	appCmdPlayPause   = 14

	processQueryLimitedInfo = 0x1000
	clsCtxAll               = 23
	coinitMultithreaded     = 0x0
	eRender                 = 0
	eConsole                = 0
	eMultimedia             = 1
)

var (
	modUser32Media       = syscall.NewLazyDLL("user32.dll")
	procKeybdEvent       = modUser32Media.NewProc("keybd_event")
	procEnumWindows      = modUser32Media.NewProc("EnumWindows")
	procIsWindowVisible  = modUser32Media.NewProc("IsWindowVisible")
	procGetWindowTextW   = modUser32Media.NewProc("GetWindowTextW")
	procGetWindowPIDM    = modUser32Media.NewProc("GetWindowThreadProcessId")
	procSendMessageW     = modUser32Media.NewProc("SendMessageW")

	modKernel32Media          = syscall.NewLazyDLL("kernel32.dll")
	procOpenProcessM          = modKernel32Media.NewProc("OpenProcess")
	procCloseHandleM          = modKernel32Media.NewProc("CloseHandle")
	procQueryFullProcImgNameW = modKernel32Media.NewProc("QueryFullProcessImageNameW")

	modOle32             = syscall.NewLazyDLL("ole32.dll")
	procCoInitializeEx   = modOle32.NewProc("CoInitializeEx")
	procCoUninitialize   = modOle32.NewProc("CoUninitialize")
	procCoCreateInstance = modOle32.NewProc("CoCreateInstance")
)

type guid struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

var (
	clsidMMDeviceEnumerator = guid{0xBCDE0395, 0xE52F, 0x467C, [8]byte{0x8E, 0x3D, 0xC4, 0x57, 0x92, 0x91, 0x69, 0x2E}}
	iidMMDeviceEnumerator   = guid{0xA95664D2, 0x9614, 0x4F35, [8]byte{0xA7, 0x46, 0xDE, 0x8D, 0xB6, 0x36, 0x17, 0xE6}}
	iidAudioEndpointVolume  = guid{0x5CDF2C82, 0x841E, 0x4546, [8]byte{0x97, 0x22, 0x0C, 0xF7, 0x40, 0x78, 0x22, 0x9A}}
)

type windowsTransport struct{}

func newPlatformTransportBackend() TransportBackend { return windowsTransport{} }

func (windowsTransport) QuerySpotifyTitle() (string, bool) {
	_, title, ok := findSpotifyWindow()
	return title, ok
}

func (windowsTransport) SendTransport(t Transport) {
	if hwnd, _, ok := findSpotifyWindow(); ok {
		cmd := uintptr(appCmdPlayPause)
		switch t {
		case TransportNext:
			cmd = appCmdNext
		case TransportPrevious:
			cmd = appCmdPrevious
		}
		_, _, _ = procSendMessageW.Call(hwnd, wmAppCommand, hwnd, cmd<<16)
		return
	}
	sendMediaKey(t)
}

func sendMediaKey(t Transport) {
	vk := uintptr(vkMediaPlayPause)
	switch t {
	case TransportNext:
		vk = vkMediaNextTrack
	case TransportPrevious:
		vk = vkMediaPrevTrack
	}
	tapVirtualKey(vk)
}

func tapVirtualKey(vk uintptr) {
	_, _, _ = procKeybdEvent.Call(vk, 0, 0, 0)
	_, _, _ = procKeybdEvent.Call(vk, 0, keyEventKeyUp, 0)
}

var (
	spotifyEnumMu    sync.Mutex
	spotifyFoundHwnd uintptr
	spotifyFoundText string
	spotifyEnumCB    = syscall.NewCallback(func(hwnd uintptr, _ uintptr) uintptr {
		vis, _, _ := procIsWindowVisible.Call(hwnd)
		if vis == 0 {
			return 1
		}
		var titleBuf [256]uint16
		n, _, _ := procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&titleBuf[0])), uintptr(len(titleBuf)))
		if n == 0 {
			return 1
		}
		var pid uint32
		_, _, _ = procGetWindowPIDM.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
		if pid == 0 {
			return 1
		}
		if !isSpotifyPID(pid) {
			return 1
		}
		title := strings.TrimSpace(syscall.UTF16ToString(titleBuf[:n]))
		if title == "" {
			return 1
		}
		spotifyFoundHwnd = hwnd
		spotifyFoundText = title
		return 0 // stop enumeration
	})
)

func findSpotifyWindow() (uintptr, string, bool) {
	spotifyEnumMu.Lock()
	defer spotifyEnumMu.Unlock()
	spotifyFoundHwnd = 0
	spotifyFoundText = ""
	_, _, _ = procEnumWindows.Call(spotifyEnumCB, 0)
	return spotifyFoundHwnd, spotifyFoundText, spotifyFoundHwnd != 0
}

func isSpotifyPID(pid uint32) bool {
	h, _, _ := procOpenProcessM.Call(processQueryLimitedInfo, 0, uintptr(pid))
	if h == 0 {
		return false
	}
	defer procCloseHandleM.Call(h)

	var buf [512]uint16
	size := uint32(len(buf))
	r, _, _ := procQueryFullProcImgNameW.Call(h, 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)))
	if r == 0 {
		return false
	}
	exe := strings.ToLower(filepath.Base(syscall.UTF16ToString(buf[:size])))
	return exe == "spotify.exe"
}

// windowsCoreAudioVolume controls default Windows render endpoint volume via pure-Go COM vtables
// (zero float register args: uses GetMasterVolumeLevelScalar, GetMute, SetMute, VolumeStepUp/Down).
type windowsCoreAudioVolume struct{}

func newPlatformVolumeBackend() VolumeBackend { return windowsCoreAudioVolume{} }

type comObject struct {
	vtbl *[32]uintptr
}

func comCall(obj *comObject, methodIdx int, args ...uintptr) uintptr {
	fn := obj.vtbl[methodIdx]
	all := make([]uintptr, 0, len(args)+1)
	all = append(all, uintptr(unsafe.Pointer(obj)))
	all = append(all, args...)
	r, _, _ := syscall.SyscallN(fn, all...)
	return r
}

func comRelease(obj *comObject) {
	if obj != nil {
		comCall(obj, 2) // IUnknown::Release
	}
}

func withAudioEndpoint(fn func(ep *comObject) bool) bool {
	done := make(chan bool, 1)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()

		hr, _, _ := procCoInitializeEx.Call(0, coinitMultithreaded)
		inited := hr == 0 || hr == 1 // S_OK or S_FALSE
		if inited {
			defer procCoUninitialize.Call()
		}

		var enumObj *comObject
		hr, _, _ = procCoCreateInstance.Call(
			uintptr(unsafe.Pointer(&clsidMMDeviceEnumerator)),
			0,
			clsCtxAll,
			uintptr(unsafe.Pointer(&iidMMDeviceEnumerator)),
			uintptr(unsafe.Pointer(&enumObj)),
		)
		if hr != 0 || enumObj == nil {
			done <- false
			return
		}
		defer comRelease(enumObj)

		var devObj *comObject
		for _, role := range []uintptr{eMultimedia, eConsole} {
			// IMMDeviceEnumerator::GetDefaultAudioEndpoint (vtable 4)
			if comCall(enumObj, 4, eRender, role, uintptr(unsafe.Pointer(&devObj))) == 0 && devObj != nil {
				break
			}
		}
		if devObj == nil {
			done <- false
			return
		}
		defer comRelease(devObj)

		var epObj *comObject
		// IMMDevice::Activate (vtable 3)
		if comCall(devObj, 3, uintptr(unsafe.Pointer(&iidAudioEndpointVolume)), clsCtxAll, 0, uintptr(unsafe.Pointer(&epObj))) != 0 || epObj == nil {
			done <- false
			return
		}
		defer comRelease(epObj)

		done <- fn(epObj)
	}()
	return <-done
}

func (windowsCoreAudioVolume) GetVolume() (float32, bool, bool) {
	var level float32
	var muted int32
	ok := withAudioEndpoint(func(ep *comObject) bool {
		// vtable 9: GetMasterVolumeLevelScalar(float *pfLevel)
		if comCall(ep, 9, uintptr(unsafe.Pointer(&level))) != 0 {
			return false
		}
		// vtable 15: GetMute(BOOL *pbMute)
		if comCall(ep, 15, uintptr(unsafe.Pointer(&muted))) != 0 {
			return false
		}
		return true
	})
	return level, muted != 0, ok
}

func (windowsCoreAudioVolume) StepVolume(deltaSteps int) (float32, bool, bool) {
	var level float32
	var muted int32
	ok := withAudioEndpoint(func(ep *comObject) bool {
		var zeroGUID guid
		// Unmute first if raising volume
		if deltaSteps > 0 {
			_ = comCall(ep, 14, 0, uintptr(unsafe.Pointer(&zeroGUID)))
		}
		n := deltaSteps
		method := 17 // VolumeStepUp
		if n < 0 {
			n = -n
			method = 18 // VolumeStepDown
		}
		for i := 0; i < n; i++ {
			_ = comCall(ep, method, uintptr(unsafe.Pointer(&zeroGUID)))
		}
		if comCall(ep, 9, uintptr(unsafe.Pointer(&level))) != 0 {
			return false
		}
		if comCall(ep, 15, uintptr(unsafe.Pointer(&muted))) != 0 {
			return false
		}
		return true
	})
	if !ok {
		if deltaSteps > 0 {
			tapVirtualKey(vkVolumeUp)
		} else if deltaSteps < 0 {
			tapVirtualKey(vkVolumeDown)
		}
	}
	return level, muted != 0, ok
}

func (windowsCoreAudioVolume) SetMute(muted bool) bool {
	ok := withAudioEndpoint(func(ep *comObject) bool {
		var zeroGUID guid
		v := uintptr(0)
		if muted {
			v = 1
		}
		// vtable 14: SetMute(BOOL bMute, LPCGUID pguidEventContext)
		return comCall(ep, 14, v, uintptr(unsafe.Pointer(&zeroGUID))) == 0
	})
	if !ok {
		tapVirtualKey(vkVolumeMute)
	}
	return ok
}
