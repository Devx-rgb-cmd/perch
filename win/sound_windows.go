package win

import (
	"errors"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// speakers runs fn with the volume control of the speakers or headphones in use.
func speakers(fn func(call func(i int, a ...uintptr) uintptr)) bool {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := windows.CoInitializeEx(0, windows.COINIT_MULTITHREADED); err == nil || err == syscall.Errno(1) {
		defer windows.CoUninitialize()
	}
	do := func(o unsafe.Pointer, i int, a ...uintptr) uintptr {
		vt := *(*unsafe.Pointer)(o)
		r, _, _ := syscall.SyscallN(*(*uintptr)(unsafe.Add(vt, i*8)), append([]uintptr{uintptr(o)}, a...)...)
		return r
	}
	cls, _ := windows.GUIDFromString("{BCDE0395-E52F-467C-8E3D-C4579291692E}")
	iid, _ := windows.GUIDFromString("{A95664D2-9614-4F35-A746-DE8DB63617E6}")
	vid, _ := windows.GUIDFromString("{5CDF2C82-841E-4546-9722-0CF74078229A}")
	list, dev, vol := new(unsafe.Pointer), new(unsafe.Pointer), new(unsafe.Pointer)
	ole := windows.NewLazySystemDLL("ole32.dll")
	if r, _, _ := ole.NewProc("CoCreateInstance").Call(uintptr(unsafe.Pointer(&cls)), 0, 23, uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(list))); int32(r) < 0 || *list == nil {
		return false
	}
	defer do(*list, 2)
	if r := do(*list, 4, 0, 1, uintptr(unsafe.Pointer(dev))); int32(r) < 0 || *dev == nil {
		return false
	}
	defer do(*dev, 2)
	if r := do(*dev, 3, uintptr(unsafe.Pointer(&vid)), 23, 0, uintptr(unsafe.Pointer(vol))); int32(r) < 0 || *vol == nil {
		return false
	}
	defer do(*vol, 2)
	fn(func(i int, a ...uintptr) uintptr { return do(*vol, i, a...) })
	return true
}

// Volume is how loud the computer is set, from 0 to 100, or -1 when there's nothing to play sound on.
func Volume() (level int, muted bool) {
	level = -1
	speakers(func(call func(int, ...uintptr) uintptr) {
		f, m := new(float32), new(int32)
		if int32(call(9, uintptr(unsafe.Pointer(f)))) >= 0 {
			level = int(math.Round(float64(*f) * 100))
		}
		call(15, uintptr(unsafe.Pointer(m)))
		muted = *m != 0
	})
	return
}

func SetVolume(level int) {
	f := float32(min(max(level, 0), 100)) / 100
	speakers(func(call func(int, ...uintptr) uintptr) { call(7, uintptr(math.Float32bits(f)), 0) })
}

func Mute(on bool) {
	v := uintptr(0)
	if on {
		v = 1
	}
	speakers(func(call func(int, ...uintptr) uintptr) { call(14, v, 0) })
}

// Power locks the computer, or puts it to sleep, restarts it or turns it off. Windows still stops for unsaved work.
func Power(what string) error {
	off := func(how string) error {
		return exec.Command(filepath.Join(os.Getenv("WINDIR"), `System32\shutdown.exe`), how, "/t", "0").Run()
	}
	switch what {
	case "lock":
		if r, _, e := P("LockWorkStation").Call(); r == 0 {
			return e
		}
		return nil
	case "sleep":
		var t windows.Token
		if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_ADJUST_PRIVILEGES|windows.TOKEN_QUERY, &t); err != nil {
			return err
		}
		defer t.Close()
		p := windows.Tokenprivileges{PrivilegeCount: 1}
		n, _ := windows.UTF16PtrFromString("SeShutdownPrivilege")
		if err := windows.LookupPrivilegeValue(nil, n, &p.Privileges[0].Luid); err != nil {
			return err
		}
		p.Privileges[0].Attributes = windows.SE_PRIVILEGE_ENABLED
		windows.AdjustTokenPrivileges(t, false, &p, 0, nil, nil)
		if r, _, e := windows.NewLazySystemDLL("powrprof.dll").NewProc("SetSuspendState").Call(0, 0, 0); r == 0 {
			return e
		}
		return nil
	case "restart":
		return off("/r")
	case "shutdown":
		return off("/s")
	}
	return errors.New("there's no such power option")
}
