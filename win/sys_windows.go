package win

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/png"
	"os"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

type Stats struct {
	CPU      float64 `json:"cpu"`
	Mem      float64 `json:"mem"`
	MemUsed  uint64  `json:"memUsed"`
	MemAll   uint64  `json:"memAll"`
	Disk     float64 `json:"disk"`
	DiskFree uint64  `json:"diskFree"`
	Battery  int     `json:"battery"` // -1 when there is none
	Plugged  bool    `json:"plugged"`
	Charging bool    `json:"charging"`
	DiskAll  uint64  `json:"diskAll"`
	Drive    string  `json:"drive"`
	Volume   int     `json:"volume"` // -1 when there's nothing to play sound on
	Muted    bool    `json:"muted"`
	Down, Up float64
}

var lastIdle, lastAll uint64

func ReadStats() Stats {
	var s Stats
	var idle, kern, usr windows.Filetime
	kernel.NewProc("GetSystemTimes").Call(uintptr(unsafe.Pointer(&idle)), uintptr(unsafe.Pointer(&kern)), uintptr(unsafe.Pointer(&usr)))
	n := func(f windows.Filetime) uint64 { return uint64(f.HighDateTime)<<32 | uint64(f.LowDateTime) }
	i, a := n(idle), n(kern)+n(usr)
	if lastAll > 0 && a > lastAll {
		s.CPU = 100 * (1 - float64(i-lastIdle)/float64(a-lastAll))
	}
	lastIdle, lastAll = i, a
	var m struct {
		Len, Load                                  uint32
		All, Free, PageAll, PageFree, V, VF, Extra uint64
	}
	m.Len = uint32(unsafe.Sizeof(m))
	kernel.NewProc("GlobalMemoryStatusEx").Call(uintptr(unsafe.Pointer(&m)))
	s.MemAll, s.MemUsed = m.All, m.All-m.Free
	if m.All > 0 {
		s.Mem = 100 * float64(s.MemUsed) / float64(m.All)
	}
	var free, all, tot uint64
	root, _ := windows.UTF16PtrFromString(os.Getenv("SystemDrive") + `\`)
	if windows.GetDiskFreeSpaceEx(root, &free, &all, &tot) == nil && all > 0 {
		s.Disk, s.DiskFree, s.DiskAll, s.Drive = 100*float64(all-free)/float64(all), free, all, os.Getenv("SystemDrive")
	}
	var b struct {
		AC, Flag, Pct, Saver byte
		Life, Full           uint32
	}
	kernel.NewProc("GetSystemPowerStatus").Call(uintptr(unsafe.Pointer(&b)))
	s.Battery, s.Plugged, s.Charging = int(b.Pct), b.AC == 1, b.Flag != 255 && b.Flag&8 != 0
	if b.Pct > 100 || b.Flag&128 != 0 {
		s.Battery = -1
	}
	s.Volume, s.Muted = Volume()
	return s
}

// Icon is a file's Windows icon as a data address, or nothing.
func Icon(path string, px int) string {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return ""
	}
	id, _ := windows.GUIDFromString("{bcc18b79-ba16-442f-80c4-8a59c30c463b}")
	f := new(unsafe.Pointer)
	if r, _, _ := shell32.NewProc("SHCreateItemFromParsingName").Call(uintptr(unsafe.Pointer(p)), 0, uintptr(unsafe.Pointer(&id)), uintptr(unsafe.Pointer(f))); int32(r) < 0 || *f == nil {
		return ""
	}
	vt := *(*[4]uintptr)(*(*unsafe.Pointer)(*f))
	defer syscall.SyscallN(vt[2], uintptr(*f))
	bm := new(uintptr)
	if r, _, _ := syscall.SyscallN(vt[3], uintptr(*f), uintptr(uint32(px))|uintptr(uint32(px))<<32, 4, uintptr(unsafe.Pointer(bm))); int32(r) < 0 || *bm == 0 {
		return ""
	}
	defer pDel.Call(*bm)
	hd := struct {
		Size                   uint32
		W, H                   int32
		Planes, Bits           uint16
		Comp, SizeImg          uint32
		XP, YP                 int32
		Used, Important, extra uint32
	}{Size: 40, W: int32(px), H: -int32(px), Planes: 1, Bits: 32}
	buf := make([]byte, px*px*4)
	dc, _, _ := P("GetDC").Call(0)
	gdi32.NewProc("GetDIBits").Call(dc, *bm, 0, uintptr(px), uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&hd)), 0)
	P("ReleaseDC").Call(0, dc)
	im := image.NewRGBA(image.Rect(0, 0, px, px))
	any := false
	for i := 0; i < len(buf); i += 4 {
		im.Pix[i], im.Pix[i+1], im.Pix[i+2], im.Pix[i+3] = buf[i+2], buf[i+1], buf[i], buf[i+3]
		any = any || buf[i+3] != 0
	}
	if !any {
		return ""
	}
	var o bytes.Buffer
	png.Encode(&o, im)
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(o.Bytes())
}

const runKey = `Software\Microsoft\Windows\CurrentVersion\Run`

func StartsWithWindows(name string) bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	_, _, err = k.GetStringValue(name)
	return err == nil
}
func SetStartWithWindows(name, cmd string, on bool) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if on {
		return k.SetStringValue(name, cmd)
	}
	return k.DeleteValue(name)
}
