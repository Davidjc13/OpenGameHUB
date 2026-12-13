//go:build windows

package auth

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	// Win32 constants
	csHRedraw           = 0x0002
	csVRedraw           = 0x0001
	wsOverlappedWindow  = 0x00CF0000
	swShow              = 5
	smCXScreen          = 0
	smCYScreen          = 1
	idcArrow            = 32512
	colorWindow         = 5
	wmDestroy           = 0x0002
	wmMove              = 0x0003
	wmSize              = 0x0005
	wmClose             = 0x0010
	coinitApartment     = 0x2
	sOK                 = 0x00000000
	sFalse              = 0x00000001
	eNoInterface        = 0x80004002
	dpiAwarePerMonV2    = ^uintptr(3) // DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 = (HANDLE)-4
	edgeWebViewClientID = "{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}"

	// COM vtable indices verified against Microsoft.Web.WebView2 1.0.2903.40 WebView2.h
	vtblIUnknownQueryInterface = 0
	vtblIUnknownAddRef         = 1
	vtblIUnknownRelease        = 2

	// ICoreWebView2Environment
	vtblEnvCreateController = 3

	// ICoreWebView2Controller
	vtblCtrlPutIsVisible          = 4
	vtblCtrlPutBounds             = 6
	vtblCtrlNotifyParentPosChange = 23
	vtblCtrlClose                 = 24
	vtblCtrlGetCoreWebView2       = 25

	// ICoreWebView2
	vtblWVGetSettings          = 3
	vtblWVNavigate             = 5
	vtblWVAddNavigationStart   = 7
	vtblWVAddNewWindowRequest  = 44
	vtblWV2AddWebRespReceived  = 61 // ICoreWebView2_2
	vtblWV4AddDownloadStarting = 75 // ICoreWebView2_4

	// ICoreWebView2Settings & ICoreWebView2Settings3
	vtblSetPutIsStatusBarEnabled     = 10
	vtblSetPutAreDevToolsEnabled     = 12
	vtblSetPutAreDefaultContextMenus = 14
	vtblSetPutAreHostObjectsAllowed  = 16
	vtblSetPutIsZoomControlEnabled   = 18
	vtblSetPutIsBuiltInErrorPage     = 20
	vtblSet3PutAreBrowserAccelKeys   = 24 // ICoreWebView2Settings3

	// EventArgs & WebResource interfaces
	vtblNavArgsGetUri         = 3
	vtblNavArgsPutCancel      = 8
	vtblNewWinArgsPutHandled  = 6
	vtblDlArgsPutCancel       = 5
	vtblDlArgsPutHandled      = 9
	vtblRespArgsGetRequest    = 3
	vtblRespArgsGetResponse   = 4
	vtblWebReqGetUri          = 3
	vtblWebRespViewGetContent = 6
	vtblIStreamRead           = 3
)

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")
	ole32    = windows.NewLazySystemDLL("ole32.dll")

	procRegisterClassExW      = user32.NewProc("RegisterClassExW")
	procUnregisterClassW      = user32.NewProc("UnregisterClassW")
	procCreateWindowExW       = user32.NewProc("CreateWindowExW")
	procDestroyWindow         = user32.NewProc("DestroyWindow")
	procShowWindow            = user32.NewProc("ShowWindow")
	procUpdateWindow          = user32.NewProc("UpdateWindow")
	procGetMessageW           = user32.NewProc("GetMessageW")
	procTranslateMessage      = user32.NewProc("TranslateMessage")
	procDispatchMessageW      = user32.NewProc("DispatchMessageW")
	procDefWindowProcW        = user32.NewProc("DefWindowProcW")
	procPostQuitMessage       = user32.NewProc("PostQuitMessage")
	procPostMessageW          = user32.NewProc("PostMessageW")
	procGetClientRect         = user32.NewProc("GetClientRect")
	procGetSystemMetrics      = user32.NewProc("GetSystemMetrics")
	procLoadCursorW           = user32.NewProc("LoadCursorW")
	procSetProcessDpiAwareCtx = user32.NewProc("SetProcessDpiAwarenessContext")
	procGetModuleHandleW      = kernel32.NewProc("GetModuleHandleW")
	procCoInitializeEx        = ole32.NewProc("CoInitializeEx")
	procCoUninitialize        = ole32.NewProc("CoUninitialize")
	procCoTaskMemFree         = ole32.NewProc("CoTaskMemFree")

	iidIUnknown                = mustGUID("{00000000-0000-0000-C000-000000000046}")
	iidEnvCompletedHandler     = mustGUID("{4e8a3389-c9d8-4bd2-b6b5-124fee6cc14d}")
	iidCtrlCompletedHandler    = mustGUID("{6c4819f3-c9b7-4260-8127-c9f5bde7f68c}")
	iidNavStartingHandler      = mustGUID("{9adbe429-f36d-432b-9ddc-f8881fbd76e3}")
	iidNewWindowHandler        = mustGUID("{d4c185fe-c81c-4989-97af-2d3fa7ab5651}")
	iidDownloadStartingHandler = mustGUID("{efedc989-c396-41ca-83f7-07f845a55724}")
	iidRespReceivedHandler     = mustGUID("{7de9898a-24f5-40c3-a2de-d4f458e69828}")
	iidGetContentHandler       = mustGUID("{875738e1-9fa2-40e3-8b74-2e8972dd6fe7}")
	iidCoreWebView2_2          = mustGUID("{9e8f0cf8-e670-4b5e-b2bc-73e061e3184c}")
	iidCoreWebView2_4          = mustGUID("{20d02d59-6df2-42dc-bd06-f98a694b1302}")
	iidCoreWebView2Settings3   = mustGUID("{fdb5ab74-af33-4854-84f0-0a631deb5eba}")
)

func mustGUID(s string) windows.GUID {
	g, err := windows.GUIDFromString(s)
	if err != nil {
		panic(err)
	}
	return g
}

type winRect struct {
	Left, Top, Right, Bottom int32
}

type winPoint struct {
	X, Y int32
}

type winMsg struct {
	HWnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      winPoint
}

type wndClassExW struct {
	CbSize        uint32
	Style         uint32
	LpfnWndProc   uintptr
	CbClsExtra    int32
	CbWndExtra    int32
	HInstance     uintptr
	HIcon         uintptr
	HCursor       uintptr
	HbrBackground uintptr
	LpszMenuName  *uint16
	LpszClassName *uint16
	HIconSm       uintptr
}

// comObject is a generic COM interface pointer whose first word points to its vtable.
type comObject struct {
	vtbl *[128]uintptr
}

func comCall(obj *comObject, slot int, args ...uintptr) uintptr {
	if obj == nil || obj.vtbl == nil {
		return 0x80004003 // E_POINTER
	}
	all := make([]uintptr, 0, len(args)+1)
	all = append(all, uintptr(unsafe.Pointer(obj)))
	all = append(all, args...)
	hr, _, _ := syscall.SyscallN(obj.vtbl[slot], all...)
	return hr
}

func comAddRef(obj *comObject) {
	if obj != nil {
		comCall(obj, vtblIUnknownAddRef)
	}
}

func comRelease(obj *comObject) {
	if obj != nil {
		comCall(obj, vtblIUnknownRelease)
	}
}

func comQueryInterface(obj *comObject, iid *windows.GUID) (*comObject, bool) {
	if obj == nil {
		return nil, false
	}
	var out *comObject
	hr := comCall(obj, vtblIUnknownQueryInterface,
		uintptr(unsafe.Pointer(iid)),
		uintptr(unsafe.Pointer(&out)),
	)
	if int32(hr) < 0 || out == nil {
		return nil, false
	}
	return out, true
}

//go:nosplit
func rawPtr(u uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&u))
}

func objFromUintptr(u uintptr) *comObject {
	if u == 0 {
		return nil
	}
	return (*comObject)(rawPtr(u))
}

func coTaskMemUTF16ToString(p uintptr) string {
	if p == 0 {
		return ""
	}
	s := windows.UTF16PtrToString((*uint16)(rawPtr(p)))
	_, _, _ = procCoTaskMemFree.Call(p)
	return s
}

// comHandlerVtbl matches IUnknown + Invoke(this, arg1, arg2).
type comHandlerVtbl struct {
	QueryInterface uintptr
	AddRef         uintptr
	Release        uintptr
	Invoke         uintptr
}

type comHandler struct {
	vtbl   *comHandlerVtbl
	iid    windows.GUID
	refs   int32
	invoke func(arg1, arg2 uintptr) uintptr
	pinner runtime.Pinner
}

var (
	handlerInitOnce  sync.Once
	sharedVtbl       comHandlerVtbl
	sharedVtblPinner runtime.Pinner
	handlerMu        sync.Mutex
	liveHandlers     = map[uintptr]*comHandler{}
)

func initSharedHandlerVtbl() {
	handlerInitOnce.Do(func() {
		sharedVtbl = comHandlerVtbl{
			QueryInterface: syscall.NewCallback(cbQueryInterface),
			AddRef:         syscall.NewCallback(cbAddRef),
			Release:        syscall.NewCallback(cbRelease),
			Invoke:         syscall.NewCallback(cbInvoke),
		}
		sharedVtblPinner.Pin(&sharedVtbl)
	})
}

func lookupHandler(this uintptr) *comHandler {
	handlerMu.Lock()
	h := liveHandlers[this]
	handlerMu.Unlock()
	return h
}

func newCOMHandler(iid windows.GUID, invoke func(arg1, arg2 uintptr) uintptr) *comHandler {
	initSharedHandlerVtbl()
	h := &comHandler{
		vtbl:   &sharedVtbl,
		iid:    iid,
		refs:   1,
		invoke: invoke,
	}
	h.pinner.Pin(h)
	ptr := uintptr(unsafe.Pointer(h))
	handlerMu.Lock()
	liveHandlers[ptr] = h
	handlerMu.Unlock()
	return h
}

func (h *comHandler) ptr() uintptr {
	return uintptr(unsafe.Pointer(h))
}

func (h *comHandler) release() {
	if h == nil {
		return
	}
	cbRelease(h.ptr())
}

func cbQueryInterface(this, riid, ppvObject uintptr) uintptr {
	if ppvObject == 0 {
		return 0x80004003 // E_POINTER
	}
	out := (*uintptr)(rawPtr(ppvObject))
	*out = 0
	h := lookupHandler(this)
	if h == nil || riid == 0 {
		return eNoInterface
	}
	req := *(*windows.GUID)(rawPtr(riid))
	if req == iidIUnknown || req == h.iid {
		*out = this
		atomic.AddInt32(&h.refs, 1)
		return sOK
	}
	return eNoInterface
}

func cbAddRef(this uintptr) uintptr {
	h := lookupHandler(this)
	if h == nil {
		return 0
	}
	return uintptr(atomic.AddInt32(&h.refs, 1))
}

func cbRelease(this uintptr) uintptr {
	h := lookupHandler(this)
	if h == nil {
		return 0
	}
	n := atomic.AddInt32(&h.refs, -1)
	if n == 0 {
		handlerMu.Lock()
		delete(liveHandlers, this)
		handlerMu.Unlock()
		h.pinner.Unpin()
	}
	return uintptr(n)
}

func cbInvoke(this, arg1, arg2 uintptr) uintptr {
	h := lookupHandler(this)
	if h == nil || h.invoke == nil {
		return sOK
	}
	return h.invoke(arg1, arg2)
}

func readCappedIStream(stream *comObject, maxBytes int) ([]byte, error) {
	if stream == nil {
		return nil, nil
	}
	buf := make([]byte, 0, 16384)
	chunk := make([]byte, 16384)
	for len(buf) < maxBytes {
		want := len(chunk)
		if rem := maxBytes - len(buf); rem < want {
			want = rem
		}
		var n uint32
		hr := comCall(stream, vtblIStreamRead,
			uintptr(unsafe.Pointer(&chunk[0])),
			uintptr(want),
			uintptr(unsafe.Pointer(&n)),
		)
		if int32(hr) < 0 {
			return nil, fmt.Errorf("IStream::Read failed: 0x%08x", uint32(hr))
		}
		if n == 0 {
			break
		}
		if int(n) > want {
			n = uint32(want)
		}
		buf = append(buf, chunk[:n]...)
		if hr == sFalse {
			break
		}
	}
	return buf, nil
}

// FindEmbeddedWebViewDLL discovers the installed Evergreen WebView2 Runtime's
// EmbeddedBrowserWebView.dll via the official EdgeUpdate registry keys, falling
// back to scanning standard EdgeWebView\Application directories.
func FindEmbeddedWebViewDLL() (string, error) {
	arch := webViewArchDir()
	type regLoc struct {
		root registry.Key
		path string
	}
	regPaths := []regLoc{
		{registry.LOCAL_MACHINE, `SOFTWARE\WOW6432Node\Microsoft\EdgeUpdate\Clients\` + edgeWebViewClientID},
		{registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\EdgeUpdate\Clients\` + edgeWebViewClientID},
		{registry.CURRENT_USER, `SOFTWARE\WOW6432Node\Microsoft\EdgeUpdate\Clients\` + edgeWebViewClientID},
		{registry.CURRENT_USER, `SOFTWARE\Microsoft\EdgeUpdate\Clients\` + edgeWebViewClientID},
	}

	appBases := defaultEdgeWebViewAppDirs()

	for _, rl := range regPaths {
		k, err := registry.OpenKey(rl.root, rl.path, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		pv, _, pvErr := k.GetStringValue("pv")
		loc, _, _ := k.GetStringValue("location")
		_ = k.Close()
		if pvErr != nil || strings.TrimSpace(pv) == "" || pv == "0.0.0.0" {
			continue
		}
		if loc != "" {
			cand := filepath.Join(loc, pv, "EBWebView", arch, "EmbeddedBrowserWebView.dll")
			if fileExists(cand) {
				return cand, nil
			}
		}
		for _, base := range appBases {
			cand := filepath.Join(base, pv, "EBWebView", arch, "EmbeddedBrowserWebView.dll")
			if fileExists(cand) {
				return cand, nil
			}
		}
	}

	// Fallback directory scan across standard EdgeWebView install locations.
	type versionedDLL struct {
		ver  string
		path string
	}
	var found []versionedDLL
	for _, base := range appBases {
		entries, err := os.ReadDir(base)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			cand := filepath.Join(base, e.Name(), "EBWebView", arch, "EmbeddedBrowserWebView.dll")
			if fileExists(cand) {
				found = append(found, versionedDLL{ver: e.Name(), path: cand})
			}
		}
	}
	if len(found) > 0 {
		sort.Slice(found, func(i, j int) bool {
			return compareVersionDesc(found[i].ver, found[j].ver)
		})
		return found[0].path, nil
	}

	return "", errors.New("Microsoft Edge WebView2 Runtime not found")
}

func webViewArchDir() string {
	switch runtime.GOARCH {
	case "arm64":
		return "arm64"
	case "386":
		return "x86"
	default:
		return "x64"
	}
}

func defaultEdgeWebViewAppDirs() []string {
	var dirs []string
	seen := map[string]bool{}
	add := func(base string) {
		if strings.TrimSpace(base) == "" {
			return
		}
		p := filepath.Join(base, "Microsoft", "EdgeWebView", "Application")
		key := strings.ToLower(p)
		if !seen[key] {
			seen[key] = true
			dirs = append(dirs, p)
		}
	}
	add(os.Getenv("ProgramFiles(x86)"))
	add(os.Getenv("ProgramFiles"))
	add(os.Getenv("LOCALAPPDATA"))
	return dirs
}

func fileExists(path string) bool {
	st, err := os.Stat(path)
	return err == nil && !st.IsDir()
}

func compareVersionDesc(a, b string) bool {
	pa := strings.Split(a, ".")
	pb := strings.Split(b, ".")
	maxLen := len(pa)
	if len(pb) > maxLen {
		maxLen = len(pb)
	}
	for i := 0; i < maxLen; i++ {
		var na, nb int
		if i < len(pa) {
			na, _ = strconv.Atoi(pa[i])
		}
		if i < len(pb) {
			nb, _ = strconv.Atoi(pb[i])
		}
		if na != nb {
			return na > nb
		}
	}
	return a > b
}

type webviewHost struct {
	hwnd       uintptr
	startURL   string
	profileDir string
	session    *CaptureSession

	env        *comObject
	controller *comObject
	webview    *comObject
	webview2   *comObject
	webview4   *comObject

	handlers []*comHandler
	initErr  error
	closing  int32
}

var (
	hostMu     sync.Mutex
	activeHost *webviewHost
	wndProcCB  uintptr
	wndOnce    sync.Once
)

func getWndProc() uintptr {
	wndOnce.Do(func() {
		wndProcCB = syscall.NewCallback(authWndProc)
	})
	return wndProcCB
}

func authWndProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	hostMu.Lock()
	h := activeHost
	hostMu.Unlock()

	switch msg {
	case wmSize:
		if h != nil && h.hwnd == hwnd {
			h.resizeController()
		}
		return 0
	case wmMove:
		if h != nil && h.hwnd == hwnd && h.controller != nil {
			comCall(h.controller, vtblCtrlNotifyParentPosChange)
		}
		return 0
	case wmClose:
		_, _, _ = procDestroyWindow.Call(hwnd)
		return 0
	case wmDestroy:
		if h != nil && h.hwnd == hwnd {
			h.teardownCOM()
		}
		_, _, _ = procPostQuitMessage.Call(0)
		return 0
	}
	ret, _, _ := procDefWindowProcW.Call(hwnd, msg, wParam, lParam)
	return ret
}

func (h *webviewHost) requestClose() {
	if atomic.CompareAndSwapInt32(&h.closing, 0, 1) && h.hwnd != 0 {
		_, _, _ = procPostMessageW.Call(h.hwnd, wmClose, 0, 0)
	}
}

func (h *webviewHost) failAndClose(err error) {
	if h.initErr == nil {
		h.initErr = err
	}
	h.requestClose()
}

func (h *webviewHost) trackHandler(ch *comHandler) *comHandler {
	h.handlers = append(h.handlers, ch)
	return ch
}

func (h *webviewHost) resizeController() {
	if h.controller == nil || h.hwnd == 0 {
		return
	}
	var rc winRect
	_, _, _ = procGetClientRect.Call(h.hwnd, uintptr(unsafe.Pointer(&rc)))
	switch runtime.GOARCH {
	case "amd64":
		// Windows x64 ABI passes 16-byte RECT by pointer.
		comCall(h.controller, vtblCtrlPutBounds, uintptr(unsafe.Pointer(&rc)))
	case "arm64":
		lo := uintptr(uint32(rc.Left)) | (uintptr(uint32(rc.Top)) << 32)
		hi := uintptr(uint32(rc.Right)) | (uintptr(uint32(rc.Bottom)) << 32)
		comCall(h.controller, vtblCtrlPutBounds, lo, hi)
	default:
		comCall(h.controller, vtblCtrlPutBounds,
			uintptr(uint32(rc.Left)),
			uintptr(uint32(rc.Top)),
			uintptr(uint32(rc.Right)),
			uintptr(uint32(rc.Bottom)),
		)
	}
}

func (h *webviewHost) teardownCOM() {
	if h.controller != nil {
		comCall(h.controller, vtblCtrlClose)
	}
	if h.webview4 != nil {
		comRelease(h.webview4)
		h.webview4 = nil
	}
	if h.webview2 != nil {
		comRelease(h.webview2)
		h.webview2 = nil
	}
	if h.webview != nil {
		comRelease(h.webview)
		h.webview = nil
	}
	if h.controller != nil {
		comRelease(h.controller)
		h.controller = nil
	}
	if h.env != nil {
		comRelease(h.env)
		h.env = nil
	}
	for _, ch := range h.handlers {
		ch.release()
	}
	h.handlers = nil
}

func (h *webviewHost) onEnvironmentCreated(hr uintptr, envPtr uintptr) uintptr {
	if int32(hr) < 0 || envPtr == 0 {
		h.failAndClose(fmt.Errorf("WebView2 environment creation failed: 0x%08x", uint32(hr)))
		return sOK
	}
	env := objFromUintptr(envPtr)
	comAddRef(env)
	h.env = env

	ctrlHandler := h.trackHandler(newCOMHandler(iidCtrlCompletedHandler, h.onControllerCreated))
	callHR := comCall(env, vtblEnvCreateController, h.hwnd, ctrlHandler.ptr())
	if int32(callHR) < 0 {
		h.failAndClose(fmt.Errorf("CreateCoreWebView2Controller failed: 0x%08x", uint32(callHR)))
	}
	return sOK
}

func (h *webviewHost) onControllerCreated(hr uintptr, ctrlPtr uintptr) uintptr {
	if int32(hr) < 0 || ctrlPtr == 0 {
		h.failAndClose(fmt.Errorf("WebView2 controller creation failed: 0x%08x", uint32(hr)))
		return sOK
	}
	ctrl := objFromUintptr(ctrlPtr)
	comAddRef(ctrl)
	h.controller = ctrl

	h.resizeController()
	comCall(ctrl, vtblCtrlPutIsVisible, 1)

	var wv *comObject
	if wvHR := comCall(ctrl, vtblCtrlGetCoreWebView2, uintptr(unsafe.Pointer(&wv))); int32(wvHR) < 0 || wv == nil {
		h.failAndClose(fmt.Errorf("get_CoreWebView2 failed: 0x%08x", uint32(wvHR)))
		return sOK
	}
	h.webview = wv

	// Harden WebView2 settings (docs/auth-browser-security.md):
	// Disable DevTools, context menus, accelerator keys, status bar, zoom, built-in error page, host objects.
	// Never call ExecuteScript, AddScriptToExecuteOnDocumentCreated, or AddHostObjectToScript.
	var settings *comObject
	if sHR := comCall(wv, vtblWVGetSettings, uintptr(unsafe.Pointer(&settings))); int32(sHR) >= 0 && settings != nil {
		comCall(settings, vtblSetPutIsStatusBarEnabled, 0)
		comCall(settings, vtblSetPutAreDevToolsEnabled, 0)
		comCall(settings, vtblSetPutAreDefaultContextMenus, 0)
		comCall(settings, vtblSetPutAreHostObjectsAllowed, 0)
		comCall(settings, vtblSetPutIsZoomControlEnabled, 0)
		comCall(settings, vtblSetPutIsBuiltInErrorPage, 0)
		if settings3, ok := comQueryInterface(settings, &iidCoreWebView2Settings3); ok {
			comCall(settings3, vtblSet3PutAreBrowserAccelKeys, 0)
			comRelease(settings3)
		}
		comRelease(settings)
	}

	var token int64
	navHandler := h.trackHandler(newCOMHandler(iidNavStartingHandler, h.onNavigationStarting))
	comCall(wv, vtblWVAddNavigationStart, navHandler.ptr(), uintptr(unsafe.Pointer(&token)))

	newWinHandler := h.trackHandler(newCOMHandler(iidNewWindowHandler, h.onNewWindowRequested))
	comCall(wv, vtblWVAddNewWindowRequest, newWinHandler.ptr(), uintptr(unsafe.Pointer(&token)))

	if wv2, ok := comQueryInterface(wv, &iidCoreWebView2_2); ok {
		h.webview2 = wv2
		respHandler := h.trackHandler(newCOMHandler(iidRespReceivedHandler, h.onWebResourceResponseReceived))
		comCall(wv2, vtblWV2AddWebRespReceived, respHandler.ptr(), uintptr(unsafe.Pointer(&token)))
	}

	if wv4, ok := comQueryInterface(wv, &iidCoreWebView2_4); ok {
		h.webview4 = wv4
		dlHandler := h.trackHandler(newCOMHandler(iidDownloadStartingHandler, h.onDownloadStarting))
		comCall(wv4, vtblWV4AddDownloadStarting, dlHandler.ptr(), uintptr(unsafe.Pointer(&token)))
	}

	urlUTF16, err := windows.UTF16PtrFromString(h.startURL)
	if err != nil {
		h.failAndClose(fmt.Errorf("invalid start URL: %w", err))
		return sOK
	}
	if navHR := comCall(wv, vtblWVNavigate, uintptr(unsafe.Pointer(urlUTF16))); int32(navHR) < 0 {
		h.failAndClose(fmt.Errorf("WebView2 Navigate failed: 0x%08x", uint32(navHR)))
	}
	return sOK
}

func (h *webviewHost) onNavigationStarting(_ uintptr, argsPtr uintptr) uintptr {
	args := objFromUintptr(argsPtr)
	if args == nil {
		return sOK
	}
	var uriPtr uintptr
	if hr := comCall(args, vtblNavArgsGetUri, uintptr(unsafe.Pointer(&uriPtr))); int32(hr) < 0 {
		comCall(args, vtblNavArgsPutCancel, 1)
		return sOK
	}
	uri := coTaskMemUTF16ToString(uriPtr)
	cancel, done := h.session.OnNavigationStarting(uri)
	if cancel {
		comCall(args, vtblNavArgsPutCancel, 1)
	}
	if done {
		h.requestClose()
	}
	return sOK
}

func (h *webviewHost) onNewWindowRequested(_ uintptr, argsPtr uintptr) uintptr {
	if args := objFromUintptr(argsPtr); args != nil {
		comCall(args, vtblNewWinArgsPutHandled, 1)
	}
	return sOK
}

func (h *webviewHost) onDownloadStarting(_ uintptr, argsPtr uintptr) uintptr {
	if args := objFromUintptr(argsPtr); args != nil {
		comCall(args, vtblDlArgsPutCancel, 1)
		comCall(args, vtblDlArgsPutHandled, 1)
	}
	return sOK
}

func (h *webviewHost) onWebResourceResponseReceived(_ uintptr, argsPtr uintptr) uintptr {
	args := objFromUintptr(argsPtr)
	if args == nil {
		return sOK
	}
	var req *comObject
	if hr := comCall(args, vtblRespArgsGetRequest, uintptr(unsafe.Pointer(&req))); int32(hr) < 0 || req == nil {
		return sOK
	}
	var uriPtr uintptr
	uriHR := comCall(req, vtblWebReqGetUri, uintptr(unsafe.Pointer(&uriPtr)))
	comRelease(req)
	if int32(uriHR) < 0 {
		return sOK
	}
	uri := coTaskMemUTF16ToString(uriPtr)
	if !h.session.ShouldInspectResponse(uri) {
		return sOK
	}

	var resp *comObject
	if hr := comCall(args, vtblRespArgsGetResponse, uintptr(unsafe.Pointer(&resp))); int32(hr) < 0 || resp == nil {
		return sOK
	}
	defer comRelease(resp)

	// Per-response completion handler; Go releases its initial reference right after GetContent
	// so COM's internal AddRef/Release pair governs its lifetime and frees/unpins it after Invoke.
	contentHandler := newCOMHandler(iidGetContentHandler, func(hr uintptr, streamPtr uintptr) uintptr {
		if int32(hr) < 0 || streamPtr == 0 {
			return sOK
		}
		body, err := readCappedIStream(objFromUintptr(streamPtr), MaxResponseBytes)
		if err != nil || len(body) == 0 {
			return sOK
		}
		if h.session.OnResponseBody(uri, body) {
			h.requestClose()
		}
		return sOK
	})
	_ = comCall(resp, vtblWebRespViewGetContent, contentHandler.ptr())
	contentHandler.release()
	return sOK
}

func runAuthWindow(title, startURL, profileDir string, session *CaptureSession) error {
	dllPath, err := FindEmbeddedWebViewDLL()
	if err != nil {
		return err
	}
	dllHandle, err := windows.LoadLibraryEx(dllPath, 0, windows.LOAD_WITH_ALTERED_SEARCH_PATH)
	if err != nil {
		return fmt.Errorf("load EmbeddedBrowserWebView.dll: %w", err)
	}
	createEnvProc, err := windows.GetProcAddress(dllHandle, "CreateWebViewEnvironmentWithOptionsInternal")
	if err != nil {
		return fmt.Errorf("resolve CreateWebViewEnvironmentWithOptionsInternal: %w", err)
	}

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	if procSetProcessDpiAwareCtx.Find() == nil {
		_, _, _ = procSetProcessDpiAwareCtx.Call(dpiAwarePerMonV2)
	}

	coHR, _, _ := procCoInitializeEx.Call(0, coinitApartment)
	if int32(coHR) < 0 {
		return fmt.Errorf("CoInitializeEx failed: 0x%08x", uint32(coHR))
	}
	defer procCoUninitialize.Call()

	hInstance, _, _ := procGetModuleHandleW.Call(0)
	className, err := windows.UTF16PtrFromString("OpenGameHUBAuthHostWindow")
	if err != nil {
		return err
	}
	titleUTF16, err := windows.UTF16PtrFromString(title)
	if err != nil {
		return err
	}
	profileUTF16, err := windows.UTF16PtrFromString(profileDir)
	if err != nil {
		return err
	}

	cursor, _, _ := procLoadCursorW.Call(0, idcArrow)
	wc := wndClassExW{
		CbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		Style:         csHRedraw | csVRedraw,
		LpfnWndProc:   getWndProc(),
		HInstance:     hInstance,
		HCursor:       cursor,
		HbrBackground: uintptr(colorWindow + 1),
		LpszClassName: className,
	}
	if atom, _, regErr := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); atom == 0 {
		return fmt.Errorf("RegisterClassExW failed: %w", regErr)
	}
	defer procUnregisterClassW.Call(uintptr(unsafe.Pointer(className)), hInstance)

	const winW, winH = 520, 720
	screenW, _, _ := procGetSystemMetrics.Call(smCXScreen)
	screenH, _, _ := procGetSystemMetrics.Call(smCYScreen)
	posX := (int(screenW) - winW) / 2
	posY := (int(screenH) - winH) / 2
	if posX < 0 {
		posX = 0
	}
	if posY < 0 {
		posY = 0
	}

	host := &webviewHost{
		startURL:   startURL,
		profileDir: profileDir,
		session:    session,
	}
	hostMu.Lock()
	activeHost = host
	hostMu.Unlock()
	defer func() {
		host.teardownCOM()
		hostMu.Lock()
		if activeHost == host {
			activeHost = nil
		}
		hostMu.Unlock()
	}()

	hwnd, _, winErr := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(titleUTF16)),
		wsOverlappedWindow,
		uintptr(posX),
		uintptr(posY),
		winW,
		winH,
		0,
		0,
		hInstance,
		0,
	)
	if hwnd == 0 {
		return fmt.Errorf("CreateWindowExW failed: %w", winErr)
	}
	host.hwnd = hwnd

	_, _, _ = procShowWindow.Call(hwnd, swShow)
	_, _, _ = procUpdateWindow.Call(hwnd)

	envHandler := host.trackHandler(newCOMHandler(iidEnvCompletedHandler, host.onEnvironmentCreated))
	// CreateWebViewEnvironmentWithOptionsInternal(
	//   bool checkRunningInstance = true (1),
	//   int runtimeType = 0 (Evergreen/Installed),
	//   PCWSTR userDataFolder,
	//   IUnknown* environmentOptions = nil,
	//   ICoreWebView2CreateCoreWebView2EnvironmentCompletedHandler* handler
	// )
	hr, _, _ := syscall.SyscallN(
		createEnvProc,
		1,
		0,
		uintptr(unsafe.Pointer(profileUTF16)),
		0,
		envHandler.ptr(),
	)
	if int32(hr) < 0 {
		_, _, _ = procDestroyWindow.Call(hwnd)
		return fmt.Errorf("CreateWebViewEnvironmentWithOptionsInternal failed: 0x%08x", uint32(hr))
	}

	var msg winMsg
	for {
		r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		_, _, _ = procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		_, _, _ = procDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
	}

	return host.initErr
}
