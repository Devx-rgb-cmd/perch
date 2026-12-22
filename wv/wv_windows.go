// Package wv is a thin layer over the web engine that ships with Windows (WebView2).
package wv

import (
	"encoding/json"
	"errors"
	"fmt"
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"github.com/wailsapp/go-webview2/pkg/combridge"
	"github.com/wailsapp/go-webview2/webviewloader"
	"golang.org/x/sys/windows"
)

func guid(s string) windows.GUID {
	g, err := windows.GUIDFromString(s)
	if err != nil {
		panic(err)
	}
	return g
}

type obj = unsafe.Pointer

// call runs method number i of a COM object.
//
//go:uintptrescapes
func call(o obj, i int, a ...uintptr) uintptr {
	vt := *(*unsafe.Pointer)(o)
	fn := *(*uintptr)(unsafe.Add(vt, uintptr(i)*unsafe.Sizeof(uintptr(0))))
	r, _, _ := syscall.SyscallN(fn, append([]uintptr{uintptr(o)}, a...)...)
	return r
}
func ok(hr uintptr) bool { return int32(hr) >= 0 }
func hrErr(what string, hr uintptr) error {
	if ok(hr) {
		return nil
	}
	return fmt.Errorf("%s failed (0x%08X)", what, uint32(hr))
}
func query(o obj, id windows.GUID) obj {
	if o == nil {
		return nil
	}
	p := new(obj)
	if !ok(call(o, 0, uintptr(unsafe.Pointer(&id)), uintptr(unsafe.Pointer(p)))) {
		return nil
	}
	return *p
}
func getObj(o obj, i int) obj {
	p := new(obj)
	if !ok(call(o, i, uintptr(unsafe.Pointer(p)))) {
		return nil
	}
	return *p
}
func getStr(o obj, i int) string {
	p := new(*uint16)
	if !ok(call(o, i, uintptr(unsafe.Pointer(p)))) || *p == nil {
		return ""
	}
	s := windows.UTF16PtrToString(*p)
	windows.CoTaskMemFree(unsafe.Pointer(*p))
	return s
}
func getI32(o obj, i int) int32 {
	p := new(int32)
	call(o, i, uintptr(unsafe.Pointer(p)))
	return *p
}
func b2i(b bool) uintptr {
	if b {
		return 1
	}
	return 0
}
func callStr(o obj, i int, s string, rest ...uintptr) uintptr {
	p, err := windows.UTF16PtrFromString(s)
	if err != nil {
		return 0x80070057
	}
	r := call(o, i, append([]uintptr{uintptr(unsafe.Pointer(p))}, rest...)...)
	runtime.KeepAlive(p)
	return r
}
func str(p uintptr) string {
	if p == 0 {
		return ""
	}
	return windows.UTF16PtrToString(*(**uint16)(unsafe.Pointer(&p)))
}
func toObj(p uintptr) obj { return *(*obj)(unsafe.Pointer(&p)) }

// handler is the one COM object this program hands to the engine, for every kind of event.
type handler struct {
	vt   *[4]uintptr
	refs int32
	once bool
	fn   func(a, b uintptr)
}

var (
	handlers  = map[*handler]bool{}
	handlersL sync.Mutex
	iUnknown  = guid("{00000000-0000-0000-C000-000000000046}")
	handlerVT = [4]uintptr{
		windows.NewCallback(func(h *handler, id *windows.GUID, out *uintptr) uintptr {
			if *id == iUnknown {
				*out = uintptr(unsafe.Pointer(h))
				return 0
			}
			*out = 0
			return 0x80004002
		}),
		windows.NewCallback(func(h *handler) uintptr { return 2 }),
		windows.NewCallback(func(h *handler) uintptr { return 1 }),
		windows.NewCallback(func(h *handler, a, b uintptr) uintptr {
			h.fn(a, b)
			if h.once {
				handlersL.Lock()
				delete(handlers, h)
				handlersL.Unlock()
			}
			return 0
		}),
	}
)

func on(fn func(a, b uintptr)) uintptr   { return newHandler(fn, false) }
func once(fn func(a, b uintptr)) uintptr { return newHandler(fn, true) }
func newHandler(fn func(a, b uintptr), one bool) uintptr {
	h := &handler{vt: &handlerVT, fn: fn, once: one}
	handlersL.Lock()
	handlers[h] = true
	handlersL.Unlock()
	return uintptr(unsafe.Pointer(h))
}

// Env is one running copy of the engine. Every View made from it shares its processes.
type Env struct{ o obj }

type envDone struct{ fn func(obj, error) }

func (e *envDone) EnvironmentCompleted(code webviewloader.HRESULT, env *webviewloader.ICoreWebView2Environment) webviewloader.HRESULT {
	if env == nil {
		e.fn(nil, fmt.Errorf("the web engine did not start (0x%08X)", uint32(code)))
		return 0
	}
	(*combridge.IUnknownImpl)(env).AddRef()
	e.fn(obj(env), nil)
	return 0
}

// NewEnv starts the engine. done runs on the window thread.
func NewEnv(dataDir, args string, done func(*Env, error)) error {
	return webviewloader.CreateCoreWebView2EnvironmentWithOptions(&envDone{func(o obj, err error) {
		if err != nil {
			done(nil, err)
			return
		}
		done(&Env{o}, nil)
	}}, webviewloader.WithUserDataFolder(dataDir), webviewloader.WithAdditionalBrowserArguments(args))
}

func (e *Env) Version() string { return getStr(e.o, eGetBrowserVersionString) }

// View is one web page in a window.
type View struct {
	ctl, wv, set obj
	closed       bool
	Accel        func(key uint32) bool
}

type Options struct {
	Profile  string
	Private  bool
	Shell    bool // the app's own interface rather than a web page
	Dark     bool
	Balanced bool // block fewer trackers, for sites whose sign-in needs them
}

// NewView makes a page inside hwnd. done runs on the window thread.
func (e *Env) NewView(hwnd windows.HWND, o Options, done func(*View, error)) {
	h := once(func(hr, c uintptr) {
		if !ok(hr) || c == 0 {
			done(nil, hrErr("Opening a page", hr))
			return
		}
		ctl := toObj(c)
		call(ctl, 1)
		v := &View{ctl: ctl, wv: getObj(ctl, cGetCoreWebView2)}
		if v.wv == nil {
			done(nil, errors.New("the page has no engine"))
			return
		}
		v.setup(o)
		done(v, nil)
	})
	if e10 := query(e.o, IID_Environment10); e10 != nil {
		if opt := getObj(e10, eCreateCoreWebView2ControllerOptions); opt != nil {
			if o.Profile != "" {
				callStr(opt, oPutProfileName, o.Profile)
			}
			call(opt, oPutIsInPrivateModeEnabled, b2i(o.Private))
			if hr := call(e10, eCreateCoreWebView2ControllerWithOptions, uintptr(hwnd), uintptr(opt), h); !ok(hr) {
				done(nil, hrErr("Opening a page", hr))
			}
			return
		}
	}
	if hr := call(e.o, eCreateCoreWebView2Controller, uintptr(hwnd), h); !ok(hr) {
		done(nil, hrErr("Opening a page", hr))
	}
}

func (v *View) setup(o Options) {
	v.set = getObj(v.wv, vGetSettings)
	if o.Shell {
		call(v.set, sPutAreDefaultContextMenusEnabled, 0)
		call(v.set, sPutIsZoomControlEnabled, 0)
		call(v.set, sPutIsStatusBarEnabled, 0)
		call(v.set, sPutAreDevToolsEnabled, 0)
		if s := query(v.set, IID_Settings3); s != nil {
			call(s, sPutAreBrowserAcceleratorKeysEnabled, 0)
		}
		if s := query(v.set, IID_Settings9); s != nil {
			call(s, sPutIsNonClientRegionSupportEnabled, 1)
		}
	} else {
		call(v.set, sPutIsWebMessageEnabled, 0)
		call(v.set, sPutAreHostObjectsAllowed, 0)
		if s := query(v.set, IID_Settings4); s != nil && o.Profile == "" {
			call(s, sPutIsPasswordAutosaveEnabled, 1)
		}
		if p := v.profile(); p != nil {
			if p3 := query(p, IID_Profile3); p3 != nil {
				level := uintptr(3) // strict
				if o.Balanced {
					level = 2
				}
				call(p3, pPutPreferredTrackingPreventionLevel, level)
			}
		}
	}
	tok := new(int64)
	call(v.ctl, cAddAcceleratorKeyPressed, on(func(_, a uintptr) {
		args := toObj(a)
		kind := getI32(args, akGetKeyEventKind)
		if kind != 0 && kind != 2 {
			return
		}
		if v.Accel != nil && v.Accel(uint32(getI32(args, akGetVirtualKey))) {
			call(args, akPutHandled, 1)
		}
	}), uintptr(unsafe.Pointer(tok)))
}

func (v *View) profile() obj {
	w := query(v.wv, IID__13)
	if w == nil {
		return nil
	}
	return getObj(w, vGetProfile)
}
func (v *View) listen(i int, fn func(sender, args obj)) {
	tok := new(int64)
	call(v.wv, i, on(func(a, b uintptr) {
		if !v.closed {
			fn(toObj(a), toObj(b))
		}
	}), uintptr(unsafe.Pointer(tok)))
}

func (v *View) OnMessage(fn func(json string)) {
	v.listen(vAddWebMessageReceived, func(_, a obj) { fn(getStr(a, wmGetWebMessageAsJson)) })
}
func (v *View) OnTitle(fn func(string)) {
	v.listen(vAddDocumentTitleChanged, func(_, _ obj) { fn(getStr(v.wv, vGetDocumentTitle)) })
}
func (v *View) OnSource(fn func(string)) {
	v.listen(vAddSourceChanged, func(_, _ obj) { fn(v.URL()) })
}
func getU64(o obj, i int) uint64 {
	p := new(uint64)
	call(o, i, uintptr(unsafe.Pointer(p)))
	return *p
}

// Only keeps the page to addresses that ok accepts. Any other goes to away instead of being opened.
func (v *View) Only(ok func(url string) bool, away func(url string)) {
	v.listen(vAddNavigationStarting, func(_, a obj) {
		if u := getStr(a, nsGetUri); u != "about:blank" && !ok(u) {
			call(a, nsPutCancel, 1)
			away(u)
		}
	})
}

// OnStart and OnDone give each page load a number, so the end of an old load can be told from a new one.
func (v *View) OnStart(fn func(url string, load uint64)) {
	v.listen(vAddNavigationStarting, func(_, a obj) { fn(getStr(a, nsGetUri), getU64(a, nsGetNavigationId)) })
}
func (v *View) OnDone(fn func(good bool, load uint64)) {
	v.listen(vAddNavigationCompleted, func(_, a obj) {
		fn(getI32(a, ncGetIsSuccess) != 0, getU64(a, ncGetNavigationId))
	})
}

// OnReady runs when a page's own words are there, which can be long before its ads and pictures.
func (v *View) OnReady(fn func()) {
	w := query(v.wv, IID__2)
	if w == nil {
		return
	}
	tok := new(int64)
	call(w, vAddDOMContentLoaded, on(func(_, _ uintptr) {
		if !v.closed {
			fn()
		}
	}), uintptr(unsafe.Pointer(tok)))
}

// OnSound runs when the page starts or stops making sound.
func (v *View) OnSound(fn func()) {
	if w := query(v.wv, IID__8); w != nil {
		call(w, vAddIsDocumentPlayingAudioChanged, on(func(_, _ uintptr) {
			if !v.closed {
				fn()
			}
		}), uintptr(unsafe.Pointer(new(int64))))
	}
}
func (v *View) Mute(b bool) {
	if w := query(v.wv, IID__8); w != nil {
		call(w, vPutIsMuted, b2i(b))
	}
}
func (v *View) Muted() bool {
	w := query(v.wv, IID__8)
	return w != nil && getI32(w, vGetIsMuted) != 0
}

// OnZoom runs when the size of the page changes, also when the person did it with the mouse wheel.
func (v *View) OnZoom(fn func(float64)) {
	call(v.ctl, cAddZoomFactorChanged, on(func(_, _ uintptr) {
		if !v.closed {
			f := new(float64)
			call(v.ctl, cGetZoomFactor, uintptr(unsafe.Pointer(f)))
			fn(*f)
		}
	}), uintptr(unsafe.Pointer(new(int64))))
}

// Playing is whether the page is making sound.
func (v *View) Playing() bool {
	w := query(v.wv, IID__8)
	return w != nil && getI32(w, vGetIsDocumentPlayingAudio) != 0
}
func (v *View) Downloads() {
	if w := query(v.wv, IID__9); w != nil {
		call(w, vOpenDefaultDownloadDialog)
	}
}
func (v *View) OnCrash(fn func(kind int)) {
	v.listen(vAddProcessFailed, func(_, a obj) { fn(int(getI32(a, pfGetProcessFailedKind))) })
}
func (v *View) OnCloseRequest(fn func()) {
	v.listen(vAddWindowCloseRequested, func(_, _ obj) { fn() })
}
func (v *View) OnFullscreen(fn func(bool)) {
	v.listen(vAddContainsFullScreenElementChanged, func(_, _ obj) { fn(getI32(v.wv, vGetContainsFullScreenElement) != 0) })
}
func (v *View) OnIcon(fn func(string)) {
	w := query(v.wv, IID__15)
	if w == nil {
		return
	}
	tok := new(int64)
	call(w, vAddFaviconChanged, on(func(_, _ uintptr) {
		if !v.closed {
			fn(getStr(w, vGetFaviconUri))
		}
	}), uintptr(unsafe.Pointer(tok)))
}

// OnPopup is asked for a page to put a new window in. Call give with it, or nil to refuse.
func (v *View) OnPopup(fn func(url string, byUser bool, give func(*View))) {
	v.listen(vAddNewWindowRequested, func(_, a obj) {
		call(a, 1)
		def := getObj(a, nwGetDeferral)
		call(a, nwPutHandled, 1)
		fn(getStr(a, nwGetUri), getI32(a, nwGetIsUserInitiated) != 0, func(n *View) {
			if n != nil {
				call(a, nwPutNewWindow, uintptr(n.wv))
			}
			if def != nil {
				call(def, dfComplete)
			}
			call(a, 2)
		})
	})
}

func (v *View) URL() string             { return getStr(v.wv, vGetSource) }
func (v *View) Title() string           { return getStr(v.wv, vGetDocumentTitle) }
func (v *View) Navigate(u string) error { return hrErr("Opening "+u, callStr(v.wv, vNavigate, u)) }
func (v *View) HTML(s string) error {
	return hrErr("Showing the page", callStr(v.wv, vNavigateToString, s))
}
func (v *View) Back()            { call(v.wv, vGoBack) }
func (v *View) Forward()         { call(v.wv, vGoForward) }
func (v *View) Reload()          { call(v.wv, vReload) }
func (v *View) Stop()            { call(v.wv, vStop) }
func (v *View) CanBack() bool    { return getI32(v.wv, vGetCanGoBack) != 0 }
func (v *View) CanForward() bool { return getI32(v.wv, vGetCanGoForward) != 0 }
func (v *View) DevTools()        { call(v.wv, vOpenDevToolsWindow) }
func (v *View) Zoom(f float64) {
	bits := *(*uintptr)(unsafe.Pointer(&f))
	callFloat(v.ctl, cPutZoomFactor, bits)
}
func (v *View) Send(x any) {
	b, _ := json.Marshal(x)
	callStr(v.wv, vPostWebMessageAsJson, string(b))
}
func (v *View) Size(w, h int) {
	r := &windows.Rect{Right: int32(w), Bottom: int32(h)}
	call(v.ctl, cPutBounds, uintptr(unsafe.Pointer(r)))
}
func (v *View) Show(b bool) { call(v.ctl, cPutIsVisible, b2i(b)) }
func (v *View) Focus()      { call(v.ctl, cMoveFocus, 0) }
func (v *View) Moved()      { call(v.ctl, cNotifyParentWindowPositionChanged) }
func (v *View) Background(r, g, b byte) {
	if c := query(v.ctl, IID_Controller2); c != nil {
		call(c, cPutDefaultBackgroundColor, uintptr(uint32(255)|uint32(r)<<8|uint32(g)<<16|uint32(b)<<24))
	}
}

// Sleep parks a hidden page: its scripts and timers stop and its memory can be reclaimed.
func (v *View) Sleep(done func(bool)) {
	w := query(v.wv, IID__3)
	if w == nil {
		return
	}
	call(w, vTrySuspend, once(func(hr, good uintptr) { done(ok(hr) && good&0xffffffff != 0) }))
}
func (v *View) LowMemory(b bool) {
	if w := query(v.wv, IID__19); w != nil {
		call(w, vPutMemoryUsageTargetLevel, b2i(b))
	}
}
func (v *View) Wake() {
	if w := query(v.wv, IID__3); w != nil {
		call(w, vResume)
	}
}

// Run runs a script in the page. The result comes back as JSON.
func (v *View) Run(js string, done func(string, error)) {
	h := uintptr(0)
	if done != nil {
		h = once(func(hr, s uintptr) { done(str(s), hrErr("The page script", hr)) })
	}
	callStr(v.wv, vExecuteScript, js, h)
}

// Dev calls the engine's developer protocol.
func (v *View) Dev(method string, params any, done func(string, error)) {
	b, _ := json.Marshal(params)
	m, _ := windows.UTF16PtrFromString(method)
	p, _ := windows.UTF16PtrFromString(string(b))
	h := once(func(hr, s uintptr) {
		if done != nil {
			done(str(s), hrErr(method, hr))
		}
	})
	call(v.wv, vCallDevToolsProtocolMethod, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(p)), h)
	runtime.KeepAlive(m)
	runtime.KeepAlive(p)
}
func (v *View) EngineProcess() uint32 { return uint32(getI32(v.wv, vGetBrowserProcessId)) }
func (v *View) Close() {
	if v.closed {
		return
	}
	v.closed = true
	call(v.ctl, cClose)
}
