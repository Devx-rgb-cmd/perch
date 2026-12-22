package main

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"perch/win"
)

// Saved is a tab as it's remembered between runs.
type Saved struct {
	URL    string `json:"url"`
	Title  string `json:"title"`
	Icon   string `json:"icon,omitempty"`
	Pinned bool   `json:"pinned,omitempty"`
	Muted  bool   `json:"muted,omitempty"`
}

// held is whether a key is down right now, even when a page in another process got the press.
func held(k uintptr) bool { r, _, _ := win.P("GetAsyncKeyState").Call(k); return r&0x8000 != 0 }

// remember writes down the open tabs, so a crash or a power cut doesn't lose them.
func (a *App) remember() {
	if !a.back {
		return
	}
	l := []Saved{}
	for _, t := range a.tabs {
		if t.kept() && t.url != "" {
			l = append(l, Saved{t.url, t.title, t.icon, t.pinned, t.muted})
		}
	}
	if !slices.Equal(l, a.st.Tabs) || len(a.st.Open) > 0 {
		a.st.edit(func() { a.st.Tabs, a.st.Open = l, nil })
	}
}

// bringBack opens last time's tabs. They load when you go to them.
func (a *App) bringBack() {
	l := a.st.Tabs
	for _, u := range a.st.Open { // from version 1.2 and older
		l = append(l, Saved{URL: u, Title: hostOf(u)})
	}
	for _, s := range l {
		t := a.newTab(false)
		t.url, t.title, t.icon, t.pinned, t.muted = s.URL, s.Title, s.Icon, s.Pinned, s.Muted
	}
	a.back = true
}

// place puts a tab at a spot in the row. Pinned tabs always come first.
func (a *App) place(t *Tab, to int) {
	i := slices.Index(a.tabs, t)
	if i < 0 {
		return
	}
	l := slices.Delete(slices.Clone(a.tabs), i, i+1)
	pins := 0
	for _, x := range l {
		if x.pinned {
			pins++
		}
	}
	if t.pinned {
		to = min(max(to, 0), pins)
	} else {
		to = min(max(to, pins), len(l))
	}
	a.tabs = slices.Insert(l, to, t)
}

// beside puts a new tab right after the one it came from.
func (a *App) beside(n, t *Tab) {
	if i := slices.Index(a.tabs, t); i >= 0 {
		a.place(n, i+1)
	}
}

func (a *App) tabDo(op string, t *Tab) {
	switch op {
	case "pin":
		i := slices.Index(a.tabs, t)
		t.pinned = !t.pinned
		if t.pinned {
			a.place(t, len(a.tabs))
		} else {
			a.place(t, i)
		}
	case "mute":
		t.muted = !t.muted
		if t.v != nil {
			t.v.Mute(t.muted)
		}
	case "dup":
		if t.url == "" || t.ai {
			return
		}
		n := a.newTab(false)
		n.private = t.private
		a.beside(n, t)
		a.active = n
		a.goTo(n, t.url)
	case "others", "right":
		at := slices.Index(a.tabs, t)
		var l []*Tab
		for i, x := range a.tabs {
			if x != t && !x.pinned && (op == "others" || i > at) {
				l = append(l, x)
			}
		}
		if slices.Contains(l, a.active) {
			a.pick(t)
		}
		for _, x := range l {
			a.close(x)
		}
	}
	a.layout()
	a.state()
}

// zoomFor gives a page the size you last picked for its site.
func (a *App) zoomFor(t *Tab) {
	h := hostOf(t.url)
	if t.ai || h == t.zoomHost {
		return
	}
	t.zoomHost = h
	z := a.st.Zooms[h]
	if z == 0 || t.private {
		z = 1
	}
	if z != t.zoom {
		t.zoom = z
		t.v.Zoom(z)
	}
}

func (a *App) setZoom(t *Tab, z float64) {
	if t == nil || t.v == nil || t.url == "" {
		return
	}
	z = math.Round(min(max(z, 0.3), 4)*20) / 20
	t.zoom = z
	t.v.Zoom(z)
	a.keepZoom(t)
}

func (a *App) keepZoom(t *Tab) {
	if h := hostOf(t.url); t.kept() && h != "" {
		a.st.edit(func() {
			if a.st.Zooms == nil {
				a.st.Zooms = map[string]float64{}
			}
			if t.zoom == 1 {
				delete(a.st.Zooms, h)
			} else {
				a.st.Zooms[h] = t.zoom
			}
		})
		for _, x := range a.tabs { // other open pages of the site follow
			if x != t && x.kept() && x.v != nil && x.zoomHost == h && x.zoom != t.zoom {
				x.zoom = t.zoom
				x.v.Zoom(x.zoom)
			}
		}
	}
	a.state()
}

// wireMore listens for sound, and for zooming with Ctrl and the mouse wheel.
func (a *App) wireMore(t *Tab) {
	if t.muted {
		t.v.Mute(true)
	}
	t.v.OnSound(a.state)
	t.v.OnZoom(func(z float64) {
		if z = math.Round(z*100) / 100; held(0x11) && z != t.zoom && !t.ai {
			t.zoom = z
			a.keepZoom(t)
		}
	})
}

func tabTest(check func(string, bool, string), base string) {
	names := func() string {
		var l []string
		for _, t := range app.tabs {
			if strings.HasPrefix(t.url, base+"/two?q=t") {
				l = append(l, strings.TrimPrefix(t.url, base+"/two?q=t"))
			}
		}
		return strings.Join(l, "")
	}
	var a, b, c *Tab
	got := make([]string, 5)
	on(func() {
		a, b, c = app.open(base+"/two?q=t1", true), app.open(base+"/two?q=t2", false), app.open(base+"/two?q=t3", false)
		app.place(c, 0)
		got[0] = names()
		app.tabDo("pin", b)
		got[1] = names()
		app.place(a, 0) // can't go before a pinned one
		got[2] = names()
	})
	check("moves and pins tabs", got[0] == "312" && got[1] == "231" && got[2] == "213", strings.Join(got[:3], " "))
	time.Sleep(1500 * time.Millisecond)
	var ids [2]int
	on(func() {
		app.place(c, 1)
		ids[0] = app.tabs[1].id
		app.state()
	})
	on(func() {
		app.shell.Run(`(()=>{const l=[...document.querySelectorAll(".tab")],mid=e=>{const r=e.getBoundingClientRect();return{x:r.left+r.width/2,y:r.top+r.height/2}},a=mid(l[1]),b=mid(l[2]),f=(n,e,p,k)=>e.dispatchEvent(new MouseEvent(n,{bubbles:true,cancelable:true,button:0,buttons:k,clientX:p.x,clientY:p.y}));f("mousedown",l[1],a,1);f("mousemove",document.body,{x:a.x+12,y:a.y},1);f("mousemove",document.body,b,1);f("mouseup",document.body,b,0)})()`, func(string, error) {})
	})
	time.Sleep(600 * time.Millisecond)
	on(func() { ids[1] = app.tabs[2].id })
	check("drags a tab along the row", ids[0] == ids[1], fmt.Sprint(ids))
	on(func() { app.place(a, 1); app.place(c, 2) })
	muted, zoomed, saved, left := false, false, "", ""
	on(func() {
		app.tabDo("mute", a)
		muted = a.v.Muted()
		app.setZoom(a, 1.25)
		app.st.edit(func() {})
		app.back = true
		app.remember()
		for _, s := range app.st.Tabs {
			if s.Pinned {
				saved = s.URL
			}
		}
	})
	check("mutes a tab", muted, "")
	on(func() { app.goTo(c, base+"/two?q=t3") })
	time.Sleep(time.Second)
	on(func() { zoomed = c.zoom == 1.25 && app.st.Zooms["127.0.0.1"] == 1.25; app.setZoom(a, 1) })
	twice, shut := (*Tab)(nil), (*Tab)(nil)
	on(func() {
		twice = app.open(base+"/two?q=first", false)
		app.goTo(twice, base+"/two?q=second") // before its page has been made
		shut = app.open(base+"/two?q=shut", false)
		app.close(shut)
	})
	time.Sleep(1500 * time.Millisecond)
	at, gone := "", false
	on(func() {
		if twice.v != nil {
			at = twice.v.URL()
		}
		gone = shut.v == nil
	})
	check("a newer address wins while a page is being made", strings.HasSuffix(at, "q=second") && gone, at)
	on(func() { app.close(twice) })
	check("remembers the zoom for a site", zoomed, "")
	check("saves open tabs as you go", saved == base+"/two?q=t2", saved)
	on(func() {
		app.tabDo("dup", a)
		left = names()
		app.tabDo("right", a)
		left += " " + names()
		app.close(a)
		app.close(b)
	})
	check("duplicates a tab and closes the ones after it", left == "2113 21", left)
}
