package win

import (
	"slices"
	"strings"
	"sync"
	"syscall"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

// PickFile shows the Windows file picker. kinds is pairs of a name and its patterns. It runs on the window's
// thread, and not from inside a page's message, because it keeps the window running while it's open.
func PickFile(owner windows.HWND, title string, kinds ...string) string {
	file := make([]uint16, 2048)
	filter := utf16.Encode([]rune(strings.Join(kinds, "\x00") + "\x00\x00"))
	name, _ := windows.UTF16PtrFromString(title)
	o := struct {
		size                uint32
		owner, inst         uintptr
		filter, custom      *uint16
		nCustom, index      uint32
		file                *uint16
		nFile               uint32
		name                *uint16
		nName               uint32
		dir, title          *uint16
		flags               uint32
		offset, ext         uint16
		defExt              *uint16
		data, hook          uintptr
		template            *uint16
		reserved            uintptr
		reserved2, flagsExt uint32
	}{owner: uintptr(owner), filter: &filter[0], index: 1, file: &file[0], nFile: uint32(len(file)), title: name, flags: 0x1000 | 0x800 | 0x4 | 0x8}
	o.size = uint32(unsafe.Sizeof(o))
	if ok, _, _ := windows.NewLazySystemDLL("comdlg32.dll").NewProc("GetOpenFileNameW").Call(uintptr(unsafe.Pointer(&o))); ok == 0 {
		return ""
	}
	return windows.UTF16ToString(file)
}

var (
	fontL    sync.Mutex
	fontList []string
	fontEach = syscall.NewCallback(func(f *[46]uint16, _, _, _ uintptr) uintptr { // a LOGFONTW, whose name starts 28 bytes in
		if n := windows.UTF16ToString(f[14:]); n != "" && n[0] != '@' {
			fontList = append(fontList, n)
		}
		return 1
	})
)

// Fonts lists the fonts installed on this computer.
func Fonts() []string {
	fontL.Lock()
	defer fontL.Unlock()
	fontList = nil
	var f [46]uint16
	f[11] = 1 << 8 // any character set
	dc, _, _ := P("GetDC").Call(0)
	gdi32.NewProc("EnumFontFamiliesExW").Call(dc, uintptr(unsafe.Pointer(&f[0])), fontEach, 0, 0)
	P("ReleaseDC").Call(0, dc)
	slices.SortFunc(fontList, func(a, b string) int { return strings.Compare(strings.ToLower(a), strings.ToLower(b)) })
	return slices.Clone(slices.Compact(fontList))
}
