package main

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"perch/win"
)

// A shortcut brings Perch up from any program, and puts it away again.

type homeKey struct {
	name string
	mods uint32 // 1 Alt, 2 Ctrl, 4 Shift
	key  uint32
}

var homeKeys = []homeKey{{"Ctrl+Alt+P", 3, 'P'}, {"Ctrl+Alt+Home", 3, 0x24}, {"Ctrl+Shift+Space", 6, 0x20}, {"Off", 0, 0}}

const summonID = 1

func summon() {
	if !p.w.Minimized() && win.Front() == uintptr(p.w.H) {
		p.w.Minimize()
		return
	}
	win.SwitchTo(uintptr(p.w.H))
	if p.v != nil {
		p.v.Focus()
	}
}

// useKey turns on the shortcut the person picked and tells the page how that went.
func useKey(name string) {
	i := max(0, slices.IndexFunc(homeKeys, func(k homeKey) bool { return k.name == name }))
	k := homeKeys[i]
	var names []string
	for _, x := range homeKeys {
		names = append(names, x.name)
	}
	var err error
	if testing == "" {
		err = p.w.Hotkey(summonID, k.mods, k.key)
	}
	p.v.Send(jm{"t": "key", "name": k.name, "list": names, "taken": err != nil})
}

var music = map[string]byte{"next": 0xB0, "prev": 0xB1, "play": 0xB3}

func keysTest(shot func(string)) string {
	var b strings.Builder
	do := func(fn func()) { c := make(chan int); win.Do(func() { fn(); close(c) }); <-c }

	// An unlikely shortcut, so that nothing the person uses is touched.
	var first, second, third error
	do(func() {
		first = p.w.Hotkey(31, 7, 0x7A)
		second = p.w.Hotkey(32, 7, 0x7A)
		p.w.Hotkey(31, 0, 0)
		third = p.w.Hotkey(32, 7, 0x7A)
		p.w.Hotkey(32, 0, 0)
	})
	if first != nil {
		b.WriteString("SKIP  shortcut: another program uses the test one\n")
	} else {
		fmt.Fprintf(&b, "%s  takes a shortcut, notices when it's taken, and gives it back\n", verdict(second != nil && third == nil))
	}
	var away, back bool
	do(func() { p.w.Minimize(); away = p.w.Minimized() })
	do(func() { win.P("PostMessageW").Call(uintptr(p.w.H), 0x0312, summonID, 0) })
	for i := 0; i < 30 && !back; i++ {
		time.Sleep(100 * time.Millisecond)
		do(func() { back = !p.w.Minimized() })
	}
	fmt.Fprintf(&b, "%s  the shortcut brings Perch back\n", verdict(away && back))

	send(jm{"t": "go", "s": "look"})
	askPage(`document.querySelector("#ky").parentElement.querySelector("h2").scrollIntoView()`)
	shot("perch-8-shortcut")
	send(jm{"t": "go", "s": ""})

	// While Perch holds the music keys no other program gets them, so this doesn't touch what's playing.
	var got []int
	free := true
	was := p.w.OnHotkey
	do(func() {
		for _, k := range music {
			free = p.w.Hotkey(int(k), 0, uint32(k)) == nil && free
		}
		p.w.OnHotkey = func(id int) { got = append(got, id) }
	})
	if free {
		for _, s := range []string{"next", "prev", "play"} {
			do(func() { message(`{"t":"media","s":"` + s + `"}`) })
			time.Sleep(250 * time.Millisecond)
		}
	}
	do(func() {
		for _, k := range music {
			p.w.Hotkey(int(k), 0, 0)
		}
		p.w.OnHotkey = was
	})
	if free {
		fmt.Fprintf(&b, "%s  the music buttons press the right keys: %x\n", verdict(slices.Equal(got, []int{0xB0, 0xB1, 0xB3})), got)
	} else {
		b.WriteString("SKIP  music buttons: another program holds those keys\n")
	}
	return b.String()
}
