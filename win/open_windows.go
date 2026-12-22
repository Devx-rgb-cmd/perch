package win

import (
	"os"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Opened is a window some other program has open, the kind that shows on the taskbar.
type Opened struct {
	H     uintptr
	Title string
	Exe   string
	Min   bool
}

var (
	enumL    sync.Mutex
	enumList []uintptr
	enumEach = syscall.NewCallback(func(h, _ uintptr) uintptr { enumList = append(enumList, h); return 1 })
)

// OpenWindows lists what's open, front to back, without this program's own windows.
func OpenWindows() []Opened {
	enumL.Lock()
	enumList = nil
	P("EnumWindows").Call(enumEach, 0)
	hs := enumList
	enumL.Unlock()
	var l []Opened
	me := uint32(os.Getpid())
	for _, h := range hs {
		if v, _, _ := P("IsWindowVisible").Call(h); v == 0 {
			continue
		}
		style, _, _ := P("GetWindowLongPtrW").Call(h, ^uintptr(19)) // extended style
		owner, _, _ := P("GetWindow").Call(h, 4)
		if app := style&0x40000 != 0; !app && (owner != 0 || style&0x80 != 0 || style&0x08000000 != 0) {
			continue // a tool box, a tooltip or a dialog that belongs to another window
		}
		var cloaked uint32 // on another desktop, or a sleeping Store app
		dwm.NewProc("DwmGetWindowAttribute").Call(h, 14, uintptr(unsafe.Pointer(&cloaked)), 4)
		if cloaked != 0 {
			continue
		}
		var pid uint32
		P("GetWindowThreadProcessId").Call(h, uintptr(unsafe.Pointer(&pid)))
		if pid == me || pid == 0 {
			continue
		}
		class := make([]uint16, 64)
		P("GetClassNameW").Call(h, uintptr(unsafe.Pointer(&class[0])), 64)
		if c := windows.UTF16ToString(class); c == "Progman" || c == "WorkerW" || c == "Shell_TrayWnd" {
			continue // the desktop and the taskbar
		}
		t := make([]uint16, 300)
		P("GetWindowTextW").Call(h, uintptr(unsafe.Pointer(&t[0])), 300)
		title := windows.UTF16ToString(t)
		if title == "" {
			continue
		}
		min, _, _ := P("IsIconic").Call(h)
		l = append(l, Opened{H: h, Title: title, Exe: exeOf(pid), Min: min != 0})
	}
	return l
}

func exeOf(pid uint32) string {
	p, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(p)
	b := make([]uint16, 1024)
	n := uint32(len(b))
	if windows.QueryFullProcessImageName(p, 0, &b[0], &n) != nil {
		return ""
	}
	return windows.UTF16ToString(b[:n])
}

// SwitchTo brings a window to the front, opening it up if it's minimized.
func SwitchTo(h uintptr) {
	if m, _, _ := P("IsIconic").Call(h); m != 0 {
		P("ShowWindowAsync").Call(h, 9)
	}
	pFront.Call(h)
}

// AskToClose does what the window's own close button does, so it can still ask about unsaved work.
func AskToClose(h uintptr) { pPost.Call(h, 0x10, 0, 0) }

func Front() uintptr { h, _, _ := P("GetForegroundWindow").Call(); return h }
