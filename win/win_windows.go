// Package win makes borderless windows with real Windows snapping, shadows and resizing.
package win

import (
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32  = windows.NewLazySystemDLL("user32.dll")
	gdi32   = windows.NewLazySystemDLL("gdi32.dll")
	dwm     = windows.NewLazySystemDLL("dwmapi.dll")
	kernel  = windows.NewLazySystemDLL("kernel32.dll")
	shell32 = windows.NewLazySystemDLL("shell32.dll")
	P       = func(n string) *windows.LazyProc { return user32.NewProc(n) }

	pDef, pCreate, pReg, pShow, pMove = P("DefWindowProcW"), P("CreateWindowExW"), P("RegisterClassExW"), P("ShowWindow"), P("SetWindowPos")
	pGet, pTrans, pDisp, pPost        = P("GetMessageW"), P("TranslateMessage"), P("DispatchMessageW"), P("PostMessageW")
	pRect, pDpi, pZoomed, pSend       = P("GetClientRect"), P("GetDpiForWindow"), P("IsZoomed"), P("SendMessageW")
	pMetric, pRgn, pFront, pRelease   = P("GetSystemMetricsForDpi"), P("SetWindowRgn"), P("SetForegroundWindow"), P("ReleaseCapture")
	pQuit, pDestroy, pText            = P("PostQuitMessage"), P("DestroyWindow"), P("SetWindowTextW")
	pMon, pMonInfo, pIcon, pCursor    = P("MonitorFromWindow"), P("GetMonitorInfoW"), P("LoadImageW"), P("LoadCursorW")
	pWRect, pFind                     = P("GetWindowRect"), P("FindWindowW")
	pBrush, pRectRgn, pCombine, pDel  = gdi32.NewProc("CreateSolidBrush"), gdi32.NewProc("CreateRectRgn"), gdi32.NewProc("CombineRgn"), gdi32.NewProc("DeleteObject")
	pAttr, pExtend                    = dwm.NewProc("DwmSetWindowAttribute"), dwm.NewProc("DwmExtendFrameIntoClientArea")
	pModule                           = kernel.NewProc("GetModuleHandleW")
)

const (
	wmApp   = 0x8000
	wmWake  = wmApp + 7
	wmCover = wmApp + 8
)

type Rect struct{ X, Y, W, H int }

type wndClass struct {
	Size, Style                        uint32
	Proc                               uintptr
	Extra, WndExtra                    int32
	Instance, Icon, Cursor, Background uintptr
	Menu, Name                         *uint16
	IconSm                             uintptr
}
type point struct{ X, Y int32 }
type msg struct {
	Hwnd    uintptr
	Message uint32
	W, L    uintptr
	Time    uint32
	Pt      point
	_       uint32
}

type Window struct {
	H          windows.HWND
	OnSize     func(w, h int, scale float64)
	OnMove     func()
	OnClose    func() bool
	OnCopy     func(kind uintptr, data string)
	OnHotkey   func(id int)
	Full       bool
	Want       string // the monitor to fill
	before     windows.Rect
	wasMax     bool
	MinW, MinH int
}

var (
	windowsL = map[windows.HWND]*Window{}
	queue    []func()
	queueL   sync.Mutex
	mainWin  windows.HWND
	instance uintptr
)

// Do runs fn on the window thread soon.
func Do(fn func()) {
	queueL.Lock()
	queue = append(queue, fn)
	queueL.Unlock()
	pPost.Call(uintptr(mainWin), wmWake, 0, 0)
}

func loword(l uintptr) int { return int(int16(l & 0xffff)) }
func hiword(l uintptr) int { return int(int16(l >> 16 & 0xffff)) }

type copyData struct {
	Kind uintptr
	Size uint32
	Ptr  uintptr
}

func proc(h windows.HWND, m uint32, w, l uintptr) uintptr {
	if m == wmWake {
		for {
			queueL.Lock()
			if len(queue) == 0 {
				queueL.Unlock()
				return 0
			}
			fn := queue[0]
			queue = queue[1:]
			queueL.Unlock()
			fn()
		}
	}
	x := windowsL[h]
	if x == nil {
		r, _, _ := pDef.Call(uintptr(h), uintptr(m), w, l)
		return r
	}
	switch m {
	case 0x0083: // WM_NCCALCSIZE: hide the title bar, keep the side and bottom edges for resizing
		if w != 0 {
			r := (*windows.Rect)(*(*unsafe.Pointer)(unsafe.Pointer(&l)))
			top := r.Top
			if x.Full {
				return 0
			}
			pDef.Call(uintptr(h), uintptr(m), w, l)
			r.Top = top
			if z, _, _ := pZoomed.Call(uintptr(h)); z != 0 {
				r.Top = top + int32(x.metric(33)+x.metric(92))
			}
			return 0
		}
	case 0x0005: // WM_SIZE
		if x.OnSize != nil && w != 1 {
			x.OnSize(loword(l), hiword(l), x.Scale())
		}
		return 0
	case 0x0003:
		if x.OnMove != nil {
			x.OnMove()
		}
	case 0x02E0: // WM_DPICHANGED
		r := (*windows.Rect)(*(*unsafe.Pointer)(unsafe.Pointer(&l)))
		pMove.Call(uintptr(h), 0, uintptr(r.Left), uintptr(r.Top), uintptr(r.Right-r.Left), uintptr(r.Bottom-r.Top), 0x14)
		if x.Full { // Windows suggests a size for a window, which would leave a gap around the edge
			x.cover()
		}
		return 0
	case 0x007E: // WM_DISPLAYCHANGE: a monitor was plugged in, unplugged or changed
		if x.Full {
			pPost.Call(uintptr(h), wmCover, 0, 0) // after Windows has moved everything
		}
	case wmCover:
		if x.Full {
			x.cover()
		}
		return 0
	case 0x0024: // WM_GETMINMAXINFO
		if x.MinW > 0 {
			i := (*[5]point)(*(*unsafe.Pointer)(unsafe.Pointer(&l)))
			i[3] = point{int32(float64(x.MinW) * x.Scale()), int32(float64(x.MinH) * x.Scale())}
			return 0
		}
	case 0x0014: // WM_ERASEBKGND
		return 1
	case 0x004A: // WM_COPYDATA
		c := (*copyData)(*(*unsafe.Pointer)(unsafe.Pointer(&l)))
		if x.OnCopy != nil && c.Size > 0 && c.Size < 1<<16 {
			x.OnCopy(c.Kind, string(unsafe.Slice((*byte)(*(*unsafe.Pointer)(unsafe.Pointer(&c.Ptr))), c.Size)))
		}
		return 1
	case 0x0312: // WM_HOTKEY
		if x.OnHotkey != nil {
			x.OnHotkey(int(w))
		}
		return 0
	case 0x0010: // WM_CLOSE
		if x.OnClose != nil && !x.OnClose() {
			return 0
		}
		pDestroy.Call(uintptr(h))
		return 0
	case 0x0002:
		if h == mainWin {
			pQuit.Call(0)
		}
		return 0
	}
	r, _, _ := pDef.Call(uintptr(h), uintptr(m), w, l)
	return r
}

func u16(s string) uintptr { p, _ := windows.UTF16PtrFromString(s); return uintptr(unsafe.Pointer(p)) }

// Init must run first, on the main goroutine.
func Init(appID string) {
	runtime.LockOSThread()
	P("SetProcessDpiAwarenessContext").Call(^uintptr(3))
	windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED|windows.COINIT_DISABLE_OLE1DDE)
	shell32.NewProc("SetCurrentProcessExplicitAppUserModelID").Call(u16(appID))
	instance, _, _ = pModule.Call(0)
	cur, _, _ := pCursor.Call(0, 32512)
	big, _, _ := pIcon.Call(instance, 1, 1, 48, 48, 0)
	small, _, _ := pIcon.Call(instance, 1, 1, 16, 16, 0)
	cb := syscall.NewCallback(proc)
	for _, n := range []string{appID, "PerchHost"} {
		c := wndClass{Proc: cb, Instance: instance, Icon: big, IconSm: small, Cursor: cur}
		c.Name, _ = windows.UTF16PtrFromString(n)
		c.Size = uint32(unsafe.Sizeof(c))
		pReg.Call(uintptr(unsafe.Pointer(&c)))
	}
}

func Send(class string, kind uintptr, data string) bool {
	h, _, _ := pFind.Call(u16(class), 0)
	if h == 0 {
		return false
	}
	b := append([]byte(data), ' ')
	c := copyData{kind, uint32(len(b)), uintptr(unsafe.Pointer(&b[0]))}
	pShow.Call(h, 9)
	pFront.Call(h)
	pSend.Call(h, 0x4A, 0, uintptr(unsafe.Pointer(&c)))
	runtime.KeepAlive(b)
	return true
}

func New(class, title string, wd, ht int) *Window {
	x := &Window{}
	dpi, _, _ := P("GetDpiForSystem").Call()
	s := float64(dpi) / 96
	sw, _, _ := P("GetSystemMetrics").Call(0)
	sh, _, _ := P("GetSystemMetrics").Call(1)
	w, h := min(int(float64(wd)*s), int(sw)-40), min(int(float64(ht)*s), int(sh)-90)
	r, _, _ := pCreate.Call(0, u16(class), u16(title), 0x00CF0000|0x02000000, uintptr((int(sw)-w)/2), uintptr((int(sh)-h)/2-20), uintptr(w), uintptr(h), 0, 0, instance, 0)
	x.H = windows.HWND(r)
	windowsL[x.H] = x
	if mainWin == 0 {
		mainWin = x.H
	}
	m := [4]int32{0, 0, 1, 0}
	pExtend.Call(r, uintptr(unsafe.Pointer(&m)))
	pMove.Call(r, 0, 0, 0, 0, 0, 0x27)
	return x
}

// Host makes a plain child window for a page to live in.
func (x *Window) Host() windows.HWND {
	r, _, _ := pCreate.Call(0, u16("PerchHost"), 0, 0x40000000|0x02000000|0x04000000, 0, 0, 10, 10, uintptr(x.H), 0, instance, 0)
	return windows.HWND(r)
}

func (x *Window) metric(i int) int {
	d, _, _ := pDpi.Call(uintptr(x.H))
	r, _, _ := pMetric.Call(uintptr(i), d)
	return int(r)
}
func (x *Window) Scale() float64 {
	d, _, _ := pDpi.Call(uintptr(x.H))
	if d == 0 {
		return 1
	}
	return float64(d) / 96
}
func (x *Window) Client() (int, int) {
	var r windows.Rect
	pRect.Call(uintptr(x.H), uintptr(unsafe.Pointer(&r)))
	return int(r.Right), int(r.Bottom)
}
func (x *Window) Title(s string) { pText.Call(uintptr(x.H), u16(s)) }
func (x *Window) Show(max bool) {
	n := uintptr(5)
	if max {
		n = 3
	}
	pShow.Call(uintptr(x.H), n)
	pFront.Call(uintptr(x.H))
}
func (x *Window) Minimize()       { pShow.Call(uintptr(x.H), 6) }
func (x *Window) Close()          { pPost.Call(uintptr(x.H), 0x10, 0, 0) }
func (x *Window) Maximized() bool { z, _, _ := pZoomed.Call(uintptr(x.H)); return z != 0 }
func (x *Window) ToggleMax() {
	n := uintptr(3)
	if x.Maximized() {
		n = 9
	}
	pShow.Call(uintptr(x.H), n)
}
func (x *Window) DragTop() { pRelease.Call(); pPost.Call(uintptr(x.H), 0xA1, 12, 0) }
func (x *Window) Dark(b bool) {
	v := int32(0)
	if b {
		v = 1
	}
	pAttr.Call(uintptr(x.H), 20, uintptr(unsafe.Pointer(&v)), 4)
}

// Resize sets the window's size in units that look the same on every screen.
func (x *Window) Resize(w, h int) {
	s := x.Scale()
	pMove.Call(uintptr(x.H), 0, 0, 0, uintptr(int(float64(w)*s)), uintptr(int(float64(h)*s)), 0x16)
}

// Fullscreen covers the monitor, taskbar included.
func (x *Window) Fullscreen(b bool) {
	if b == x.Full {
		return
	}
	x.Full = b
	style := P("GetWindowLongPtrW")
	set := P("SetWindowLongPtrW")
	idx := ^uintptr(15)
	st, _, _ := style.Call(uintptr(x.H), idx)
	if b {
		x.wasMax = x.Maximized()
		pWRect.Call(uintptr(x.H), uintptr(unsafe.Pointer(&x.before)))
		set.Call(uintptr(x.H), idx, st&^0x00CF0000|0x80000000)
		x.cover()
		return
	}
	set.Call(uintptr(x.H), idx, st&^0x80000000|0x00CF0000)
	r := x.before
	pMove.Call(uintptr(x.H), 0, uintptr(r.Left), uintptr(r.Top), uintptr(r.Right-r.Left), uintptr(r.Bottom-r.Top), 0x60)
}

func Place(h windows.HWND, r Rect, top, show bool) {
	after, flags := uintptr(1), uintptr(0x10)
	if top {
		after = 0
	}
	if show {
		flags |= 0x40
	} else {
		flags |= 0x80
	}
	pMove.Call(uintptr(h), after, uintptr(r.X), uintptr(r.Y), uintptr(max(r.W, 1)), uintptr(max(r.H, 1)), flags)
}

// Clip cuts a child window down to a few rectangles, so whatever is under the rest shows through.
func Clip(h windows.HWND, rs []Rect) {
	if rs == nil {
		pRgn.Call(uintptr(h), 0, 1)
		return
	}
	all, _, _ := pRectRgn.Call(0, 0, 0, 0)
	for _, r := range rs {
		n, _, _ := pRectRgn.Call(uintptr(r.X), uintptr(r.Y), uintptr(r.X+r.W), uintptr(r.Y+r.H))
		pCombine.Call(all, all, n, 2)
		pDel.Call(n)
	}
	pRgn.Call(uintptr(h), all, 1)
}
func Destroy(h windows.HWND) { pDestroy.Call(uintptr(h)) }

func Loop() {
	var m msg
	for {
		r, _, _ := pGet.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			return
		}
		pTrans.Call(uintptr(unsafe.Pointer(&m)))
		pDisp.Call(uintptr(unsafe.Pointer(&m)))
	}
}

// Open hands a file, folder, link or shortcut to Windows.
func Open(what, args string) error {
	w, err := windows.UTF16PtrFromString(what)
	if err != nil {
		return err
	}
	a, _ := windows.UTF16PtrFromString(args)
	return windows.ShellExecute(0, nil, w, a, nil, 1)
}
