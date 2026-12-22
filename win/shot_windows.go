package win

import (
	"image"
	"image/png"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Shot saves a picture of the whole window, pages included.
func (x *Window) Shot(path string) error {
	w, h := x.Client()
	dc, _, _ := P("GetDC").Call(uintptr(x.H))
	mem, _, _ := gdi32.NewProc("CreateCompatibleDC").Call(dc)
	bm, _, _ := gdi32.NewProc("CreateCompatibleBitmap").Call(dc, uintptr(w), uintptr(h))
	gdi32.NewProc("SelectObject").Call(mem, bm)
	P("PrintWindow").Call(uintptr(x.H), mem, 3)
	hd := struct {
		Size                   uint32
		W, H                   int32
		Planes, Bits           uint16
		Comp, SizeImg          uint32
		XP, YP                 int32
		Used, Important, extra uint32
	}{Size: 40, W: int32(w), H: -int32(h), Planes: 1, Bits: 32}
	buf := make([]byte, w*h*4)
	gdi32.NewProc("GetDIBits").Call(mem, bm, 0, uintptr(h), uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&hd)), 0)
	pDel.Call(bm)
	gdi32.NewProc("DeleteDC").Call(mem)
	P("ReleaseDC").Call(uintptr(x.H), dc)
	im := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(buf); i += 4 {
		im.Pix[i], im.Pix[i+1], im.Pix[i+2], im.Pix[i+3] = buf[i+2], buf[i+1], buf[i], 255
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return png.Encode(f, im)
}

type procEntry struct {
	PID, Parent uint32
	Name        string
}

func Processes() []procEntry {
	s, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer windows.CloseHandle(s)
	var e windows.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	var out []procEntry
	for err = windows.Process32First(s, &e); err == nil; err = windows.Process32Next(s, &e) {
		out = append(out, procEntry{e.ProcessID, e.ParentProcessID, windows.UTF16ToString(e.ExeFile[:])})
	}
	return out
}

// Memory is what each process has in this computer's memory right now and shares with no other, in bytes.
// Task Manager shows the same numbers. Asking for all at once includes processes that can't be opened.
func Memory() map[uint32]uint64 {
	m := map[uint32]uint64{}
	b := make([]byte, 1<<20)
	for {
		var n uint32
		err := windows.NtQuerySystemInformation(windows.SystemProcessInformation, unsafe.Pointer(&b[0]), uint32(len(b)), &n)
		if err == nil {
			break
		}
		if err != windows.STATUS_INFO_LENGTH_MISMATCH || len(b) > 1<<26 {
			return m
		}
		b = make([]byte, int(n)+1<<18)
	}
	for at := 0; ; {
		p := (*windows.SYSTEM_PROCESS_INFORMATION)(unsafe.Pointer(&b[at]))
		m[uint32(p.UniqueProcessID)] = uint64(p.WorkingSetPrivateSize)
		if p.NextEntryOffset == 0 {
			return m
		}
		at += int(p.NextEntryOffset)
	}
}

// Family adds up a process and everything it started.
func Family(root uint32) (n int, bytes uint64) {
	kids, mem := map[uint32][]uint32{}, Memory()
	for _, p := range Processes() {
		kids[p.Parent] = append(kids[p.Parent], p.PID)
	}
	todo := []uint32{root}
	seen := map[uint32]bool{}
	for len(todo) > 0 {
		p := todo[0]
		todo = todo[1:]
		if seen[p] {
			continue
		}
		seen[p] = true
		n++
		bytes += mem[p]
		todo = append(todo, kids[p]...)
	}
	return
}
