package win

import (
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Screen is one monitor. ID stays the same while it's plugged in.
type Screen struct {
	ID   string `json:"id"`
	Main bool   `json:"main"`
	W    int    `json:"w"`
	H    int    `json:"h"`
	Inch int    `json:"inch"` // corner to corner, 0 when the monitor doesn't say
	X    int    `json:"x"`
	Area windows.Rect
}

type monInfo struct {
	Size      uint32
	Mon, Work windows.Rect
	Flags     uint32
	Name      [32]uint16
}

func infoOf(m uintptr) (i monInfo) {
	i.Size = uint32(unsafe.Sizeof(i))
	pMonInfo.Call(m, uintptr(unsafe.Pointer(&i)))
	return
}

var (
	screenList []Screen
	screenEach = syscall.NewCallback(func(m, _, _, _ uintptr) uintptr {
		i := infoOf(m)
		s := Screen{ID: windows.UTF16ToString(i.Name[:]), Main: i.Flags&1 != 0, Area: i.Mon, X: int(i.Mon.Left), W: int(i.Mon.Right - i.Mon.Left), H: int(i.Mon.Bottom - i.Mon.Top)}
		if dc, _, _ := gdi32.NewProc("CreateDCW").Call(u16("DISPLAY"), u16(s.ID), 0, 0); dc != 0 {
			caps := gdi32.NewProc("GetDeviceCaps")
			w, _, _ := caps.Call(dc, 4) // millimetres
			h, _, _ := caps.Call(dc, 6)
			gdi32.NewProc("DeleteDC").Call(dc)
			for float64(s.Inch*s.Inch)*645.16 < float64(w*w+h*h) {
				s.Inch++
			}
			if s.Inch > 0 && float64(w*w+h*h) < (float64(s.Inch)-.5)*(float64(s.Inch)-.5)*645.16 {
				s.Inch--
			}
		}
		screenList = append(screenList, s)
		return 1
	})
)

// Screens lists the monitors. It runs on the window's thread.
func Screens() []Screen {
	screenList = nil
	P("EnumDisplayMonitors").Call(0, 0, screenEach, 0)
	return screenList
}

// cover makes a full screen window fill the monitor it wants, or the one it's on.
func (x *Window) cover() {
	m, _, _ := pMon.Call(uintptr(x.H), 2)
	r := infoOf(m).Mon
	for _, s := range Screens() {
		if s.ID == x.Want {
			r = s.Area
		}
	}
	pMove.Call(uintptr(x.H), 0, uintptr(r.Left), uintptr(r.Top), uintptr(r.Right-r.Left), uintptr(r.Bottom-r.Top), 0x60)
}

// On picks the monitor for full screen and moves there. An empty name means wherever the window is.
func (x *Window) On(id string) {
	x.Want = id
	if x.Full {
		x.cover()
	}
}

// Where is where the window is on the desktop.
func (x *Window) Where() (r windows.Rect) {
	pWRect.Call(uintptr(x.H), uintptr(unsafe.Pointer(&r)))
	return
}
