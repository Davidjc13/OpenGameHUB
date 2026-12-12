//go:build windows

package winapi

import (
	"os/exec"
	"strings"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

var (
	modComdlg32          = syscall.NewLazyDLL("comdlg32.dll")
	procGetOpenFileNameW = modComdlg32.NewProc("GetOpenFileNameW")
	procGetSaveFileNameW = modComdlg32.NewProc("GetSaveFileNameW")
	modUser32            = syscall.NewLazyDLL("user32.dll")
	procMessageBoxW      = modUser32.NewProc("MessageBoxW")
)

const (
	ofnPathMustExist   = 0x00000800
	ofnFileMustExist   = 0x00001000
	ofnOverwritePrompt = 0x00000002
	ofnNoChangeDir     = 0x00000008
	mbOK               = 0x00000000
	mbIconError        = 0x00000010
	mbIconInfo         = 0x00000040
)

type openFileNameW struct {
	lStructSize       uint32
	hwndOwner         uintptr
	hInstance         uintptr
	lpstrFilter       *uint16
	lpstrCustomFilter *uint16
	nMaxCustFilter    uint32
	nFilterIndex      uint32
	lpstrFile         *uint16
	nMaxFile          uint32
	lpstrFileTitle    *uint16
	nMaxFileTitle     uint32
	lpstrInitialDir   *uint16
	lpstrTitle        *uint16
	flags             uint32
	nFileOffset       uint16
	nFileExtension    uint16
	lpstrDefExt       *uint16
	lCustData         uintptr
	lpfnHook          uintptr
	lpTemplateName    *uint16
	pvReserved        uintptr
	dwReserved        uint32
	flagsEx           uint32
}

// OpenFileDialog opens a native Windows file picker.
// filterPairs must be alternating label/pattern entries, e.g. "Images", "*.jpg;*.jpeg;*.png;*.webp".
func OpenFileDialog(title string, filterPairs ...string) (string, bool) {
	buf := make([]uint16, 4096)
	titlePtr, _ := syscall.UTF16PtrFromString(title)
	filterUTF16 := encodeFilter(filterPairs)

	ofn := openFileNameW{
		lStructSize: uint32(unsafe.Sizeof(openFileNameW{})),
		lpstrFile:   &buf[0],
		nMaxFile:    uint32(len(buf)),
		lpstrTitle:  titlePtr,
		flags:       ofnPathMustExist | ofnFileMustExist | ofnNoChangeDir,
	}
	if len(filterUTF16) > 0 {
		ofn.lpstrFilter = &filterUTF16[0]
		ofn.nFilterIndex = 1
	}

	r, _, _ := procGetOpenFileNameW.Call(uintptr(unsafe.Pointer(&ofn)))
	if r == 0 {
		return "", false
	}
	return syscall.UTF16ToString(buf), true
}

func SaveFileDialog(title, defaultFileName, defaultExt string, filterPairs ...string) (string, bool) {
	buf := make([]uint16, 4096)
	if defaultFileName != "" {
		copy(buf, utf16.Encode([]rune(defaultFileName)))
	}
	titlePtr, _ := syscall.UTF16PtrFromString(title)
	defExtPtr, _ := syscall.UTF16PtrFromString(defaultExt)
	filterUTF16 := encodeFilter(filterPairs)

	ofn := openFileNameW{
		lStructSize: uint32(unsafe.Sizeof(openFileNameW{})),
		lpstrFile:   &buf[0],
		nMaxFile:    uint32(len(buf)),
		lpstrTitle:  titlePtr,
		lpstrDefExt: defExtPtr,
		flags:       ofnOverwritePrompt | ofnPathMustExist | ofnNoChangeDir,
	}
	if len(filterUTF16) > 0 {
		ofn.lpstrFilter = &filterUTF16[0]
		ofn.nFilterIndex = 1
	}

	r, _, _ := procGetSaveFileNameW.Call(uintptr(unsafe.Pointer(&ofn)))
	if r == 0 {
		return "", false
	}
	return syscall.UTF16ToString(buf), true
}

func OpenFolderInExplorer(dir string) error {
	if strings.TrimSpace(dir) == "" {
		return nil
	}
	return exec.Command("explorer.exe", dir).Start()
}

func ShowErrorMessageBox(title, message string) {
	tPtr, _ := syscall.UTF16PtrFromString(title)
	mPtr, _ := syscall.UTF16PtrFromString(message)
	_, _, _ = procMessageBoxW.Call(0, uintptr(unsafe.Pointer(mPtr)), uintptr(unsafe.Pointer(tPtr)), mbOK|mbIconError)
}

func ShowInfoMessageBox(title, message string) {
	tPtr, _ := syscall.UTF16PtrFromString(title)
	mPtr, _ := syscall.UTF16PtrFromString(message)
	_, _, _ = procMessageBoxW.Call(0, uintptr(unsafe.Pointer(mPtr)), uintptr(unsafe.Pointer(tPtr)), mbOK|mbIconInfo)
}

func encodeFilter(pairs []string) []uint16 {
	if len(pairs) < 2 {
		return nil
	}
	var out []uint16
	for _, s := range pairs {
		out = append(out, utf16.Encode([]rune(s))...)
		out = append(out, 0)
	}
	out = append(out, 0)
	return out
}
