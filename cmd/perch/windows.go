package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"time"

	"perch/win"
)

// The home screen shows what else is open, so you can go straight to it.

type OpenWin struct {
	ID    uintptr `json:"id"`
	Title string  `json:"title"`
	Icon  string  `json:"icon"`
	Min   bool    `json:"min"`
}

var (
	winL     sync.Mutex
	winSeen  = map[uintptr]bool{} // the windows the page was last told about
	winIcons = map[string]string{}
)

func openWins() []OpenWin {
	l := []OpenWin{}
	winL.Lock()
	defer winL.Unlock()
	clear(winSeen)
	for _, o := range win.OpenWindows() {
		ic, ok := winIcons[o.Exe]
		if !ok && o.Exe != "" {
			ic = win.Icon(o.Exe, 48)
			winIcons[o.Exe] = ic
		}
		winSeen[o.H] = true
		l = append(l, OpenWin{o.H, o.Title, ic, o.Min})
	}
	slices.SortFunc(l, func(a, b OpenWin) int { return int(int64(a.ID) - int64(b.ID)) }) // keeps each one in its place as you switch
	return l
}

func feedWins() {
	var last []byte
	for {
		l := openWins()
		if b, _ := json.Marshal(l); !bytes.Equal(b, last) {
			last = b
			send(jm{"t": "wins", "list": l})
		}
		time.Sleep(time.Second)
	}
}

func winAct(id int, what string) {
	winL.Lock()
	ok := winSeen[uintptr(id)]
	winL.Unlock()
	if !ok {
		return
	}
	if what == "winclose" {
		win.AskToClose(uintptr(id))
	} else {
		win.SwitchTo(uintptr(id))
	}
}

// winTest opens Character Map, which comes with Windows, switches to it and closes it.
func winTest() string {
	c := exec.Command("charmap.exe")
	if err := c.Start(); err != nil {
		return "SKIP  switches windows: " + err.Error() + "\n"
	}
	var b strings.Builder
	find := func() (h uintptr) {
		for _, o := range win.OpenWindows() {
			if strings.HasSuffix(strings.ToLower(o.Exe), `\charmap.exe`) {
				h = o.H
			}
		}
		return
	}
	until := func(f func() bool) bool {
		for i := 0; i < 50; i++ {
			if f() {
				return true
			}
			time.Sleep(100 * time.Millisecond)
		}
		return false
	}
	seen := until(func() bool { return find() != 0 })
	h := find()
	fmt.Fprintf(&b, "%s  sees a window open\n", verdict(seen))
	if seen {
		openWins()
		win.Do(func() { p.w.Show(false) }) // Perch in front first, as when a person clicks on it
		time.Sleep(300 * time.Millisecond)
		win.Do(func() { winAct(int(h), "winswitch") })
		if until(func() bool { return win.Front() == h }) {
			b.WriteString("pass  switches to it\n")
		} else { // Windows can refuse this when someone is typing elsewhere
			b.WriteString("SKIP  switches to it: Windows kept another window in front\n")
		}
		winAct(int(h), "winclose")
		fmt.Fprintf(&b, "%s  closes it\n", verdict(until(func() bool { return find() == 0 })))
	}
	if find() != 0 {
		c.Process.Kill()
	}
	win.Do(func() { p.w.Show(false) })
	return b.String()
}
