package main

import (
	"fmt"
	"strings"
	"time"
	"unsafe"

	"perch/win"

	"golang.org/x/sys/windows"
)

// screenTest fills every monitor in turn, and checks that Perch still fills it after Windows suggests a smaller size.
func screenTest(shot func(string)) string {
	var b strings.Builder
	do := func(fn func()) { c := make(chan int); win.Do(func() { fn(); close(c) }); <-c }
	var l []win.Screen
	do(func() { l = win.Screens(); p.w.Fullscreen(true) })
	for _, s := range l {
		var at, after windows.Rect
		do(func() { p.w.On(s.ID) })
		time.Sleep(400 * time.Millisecond)
		do(func() {
			at = p.w.Where()
			small := s.Area
			small.Left, small.Right, small.Bottom = small.Left+200, small.Right-200, small.Bottom-200
			win.P("SendMessageW").Call(uintptr(p.w.H), 0x02E0, 96|96<<16, uintptr(unsafe.Pointer(&small)))
		})
		time.Sleep(300 * time.Millisecond)
		w, h := 0, 0
		do(func() { after = p.w.Where(); w, h = p.w.Client() })
		fmt.Fprintf(&b, "%s  fills the %d inch screen, %d x %d, and keeps filling it\n", verdict(at == s.Area && after == s.Area && w == s.W && h == s.H), s.Inch, s.W, s.H)
	}
	do(func() { p.w.On("no such screen") })
	fmt.Fprintf(&b, "%s  stays put when the chosen screen is unplugged\n", verdict(len(l) > 0 && p.w.Where() == l[len(l)-1].Area))
	do(func() { p.w.On("") })
	send(jm{"t": "go", "s": "look"})
	askPage(`document.querySelector("#scr").scrollIntoView()`)
	shot("perch-8-screen")
	send(jm{"t": "go", "s": ""})
	return b.String()
}
