package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"perch/win"
)

// Perch finds apps by itself. This is what the person changed about which of them show on Home, and in what order.
type homePick struct {
	Order  []string  `json:"order"`
	Hide   []string  `json:"hide"`
	Add    []string  `json:"add"`
	Extra  []Program `json:"extra"`  // programs picked by hand
	Key    string    `json:"key"`    // the shortcut that brings Perch up
	Screen string    `json:"screen"` // the monitor Perch fills
}

type Program struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

var home homePick

func homePath() string {
	if testing != "" {
		return filepath.Join(testing, "home.json")
	}
	return filepath.Join(dataDir(), "home.json")
}

func loadHome() (h homePick) {
	b, _ := os.ReadFile(homePath())
	json.Unmarshal(b, &h)
	return
}

func (a *AppItem) key() string { return strings.ToLower(a.path + "|" + a.args) }

// withExtras adds the programs picked by hand to the ones Perch found.
func withExtras(l []AppItem, h homePick) []AppItem {
	for _, x := range h.Extra {
		l = append(l, AppItem{ID: len(l) + 1, Name: x.Name, Kind: "app", path: x.Path, Icon: win.Icon(x.Path, 96)})
	}
	return l
}

// arrange marks what goes on Home and puts it in the person's order. New finds go last.
func arrange(l []AppItem, h homePick) []AppItem {
	at := map[string]int{}
	for i, k := range h.Order {
		at[k] = i - len(h.Order)
	}
	l = slices.Clone(l)
	for i := range l {
		k := l[i].key()
		l[i].Home = l[i].Kind != "more" && !slices.Contains(h.Hide, k) || slices.Contains(h.Add, k)
		if l[i].Home && l[i].Icon == "" {
			l[i].Icon = win.Icon(l[i].path, 96)
		}
	}
	slices.SortStableFunc(l, func(a, b AppItem) int { return at[a.key()] - at[b.key()] })
	return l
}

func without(l []string, k string) []string {
	return slices.DeleteFunc(slices.Clone(l), func(x string) bool { return x == k })
}

func homeAct(op string, id, to int) {
	i := slices.IndexFunc(p.items, func(a AppItem) bool { return a.ID == id })
	if op == "reset" {
		home = homePick{Extra: home.Extra, Key: home.Key, Screen: home.Screen}
	} else if i < 0 {
		return
	} else {
		a := p.items[i]
		k := a.key()
		switch op {
		case "add":
			home.Hide, home.Add, home.Order = without(home.Hide, k), without(home.Add, k), without(home.Order, k)
			if a.Kind == "more" {
				home.Add = append(home.Add, k)
			}
		case "off":
			home.Hide, home.Add = without(home.Hide, k), without(home.Add, k)
			if a.Kind != "more" {
				home.Hide = append(home.Hide, k)
			}
		case "move":
			var l []string
			for _, x := range p.items {
				if x.Home && x.key() != k {
					l = append(l, x.key())
				}
			}
			home.Order = slices.Insert(l, min(max(to, 0), len(l)), k)
		case "where":
			if err := win.Open(filepath.Join(os.Getenv("WINDIR"), "explorer.exe"), `/select,"`+a.path+`"`); err != nil {
				p.v.Send(jm{"t": "say", "s": "That folder didn't open: " + err.Error()})
			}
			return
		}
	}
	saveHome()
}

func saveHome() {
	slices.SortFunc(p.items, func(a, b AppItem) int { return a.ID - b.ID }) // back to the order they were found in
	p.items = arrange(p.items, home)
	writeHome()
	p.v.Send(jm{"t": "apps", "list": p.items})
}

func writeHome() {
	b, _ := json.Marshal(home)
	if err := os.WriteFile(homePath(), b, 0o600); err != nil {
		p.v.Send(jm{"t": "say", "s": "That wasn't saved: " + err.Error()})
	}
}

// addProgram puts any program or shortcut the person picks on Home.
func addProgram() {
	f := win.PickFile(p.w.H, "Pick a program for Home", "Programs and shortcuts", "*.exe;*.lnk;*.url;*.bat", "All files", "*.*")
	if f == "" {
		return
	}
	for _, a := range p.items {
		if strings.EqualFold(a.path, f) {
			homeAct("add", a.ID, 0)
			return
		}
	}
	x := Program{nice(strings.TrimSuffix(filepath.Base(f), filepath.Ext(f))), f}
	home.Extra = append(home.Extra, x)
	id := 0
	for _, a := range p.items {
		id = max(id, a.ID)
	}
	p.items = append(p.items, AppItem{ID: id + 1, Name: x.Name, Kind: "app", path: f, Icon: win.Icon(f, 96)})
	saveHome()
}

func homeTest(shot func(string)) string {
	var b strings.Builder
	names := func() (l []string) {
		done := make(chan int)
		win.Do(func() {
			for _, a := range p.items {
				if a.Home {
					l = append(l, a.Name)
				}
			}
			close(done)
		})
		<-done
		return
	}
	act := func(op string, id, to int) {
		win.Do(func() { message(fmt.Sprintf(`{"t":"home","s":%q,"id":%d,"x":%d}`, op, id, to)) })
	}
	was := names()
	first, more := 0, 0
	win.Do(func() {
		for _, a := range p.items {
			if a.Home && first == 0 {
				first = a.ID
			}
			if a.Kind == "more" && more == 0 {
				more = a.ID
			}
		}
	})
	names()
	act("move", first, 2)
	moved := names()
	fmt.Fprintf(&b, "%s  moves an app on Home\n", verdict(len(was) > 2 && moved[2] == was[0] && moved[0] == was[1] && len(moved) == len(was)))
	askPage(`(()=>{const l=[...document.querySelectorAll("#dock .app")],mid=e=>{const r=e.getBoundingClientRect();return{x:r.left+r.width/2,y:r.top+r.height/2}},a=mid(l[0]),b=mid(l[3]),f=(n,e,p,k)=>e.dispatchEvent(new MouseEvent(n,{bubbles:true,cancelable:true,button:0,buttons:k,clientX:p.x,clientY:p.y}));f("mousedown",l[0],a,1);f("mousemove",document.body,{x:a.x+12,y:a.y},1);f("mousemove",document.body,b,1);f("mouseup",document.body,b,0)})()`)
	time.Sleep(400 * time.Millisecond)
	dragged := names()
	fmt.Fprintf(&b, "%s  drags an app along Home\n", verdict(len(dragged) == len(moved) && dragged[3] == moved[0] && dragged[0] == moved[1]))
	act("off", first, 0)
	off := names()
	act("add", more, 0)
	on := names()
	kept := loadHome()
	fmt.Fprintf(&b, "%s  takes an app off Home, adds another, and remembers\n", verdict(len(off) == len(was)-1 && len(on) == len(was) && len(kept.Hide) == 1 && len(kept.Add) == 1))
	seen := askPage(`document.querySelectorAll("#dock .app").length`)
	fmt.Fprintf(&b, "%s  Home shows them: %s of %d\n", verdict(seen == fmt.Sprint(len(on))), seen, len(on))
	askPage(`document.querySelector("#dock .app:nth-child(2)").dispatchEvent(new MouseEvent("contextmenu",{bubbles:true,cancelable:true,clientX:260,clientY:480}))`)
	shot("perch-8-app-menu")
	askPage(`shutPop();document.querySelector("#power").click()`)
	shot("perch-8-power")
	askPage(`shutPop()`)
	act("reset", 0, 0)
	fmt.Fprintf(&b, "%s  goes back to how it was\n", verdict(slices.Equal(names(), was)))
	fmt.Fprintf(&b, "%s  won't do a power option that isn't there\n", verdict(win.Power("explode") != nil))

	v, m := win.Volume()
	if v < 0 {
		b.WriteString("SKIP  volume: nothing to play sound on\n")
		return b.String()
	}
	to := v - 1
	if v == 0 {
		to = 1
	}
	win.SetVolume(to)
	time.Sleep(100 * time.Millisecond)
	got, _ := win.Volume()
	win.SetVolume(v)
	win.Mute(m)
	time.Sleep(100 * time.Millisecond)
	end, m2 := win.Volume()
	fmt.Fprintf(&b, "%s  changes the volume by one and puts it back: %d, %d, %d\n", verdict(got == to && end == v && m2 == m), v, got, end)
	return b.String()
}
