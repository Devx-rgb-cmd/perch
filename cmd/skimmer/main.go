// Skimmer is a small, quick web browser that a person and an AI can both use.
package main

import (
	"encoding/json"
	"flag"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"perch/look"
	"perch/mcp"
	"perch/ui"
	"perch/win"
	"perch/wv"

	"golang.org/x/sys/windows"
)

const class = "SkimmerWindow"

type Tab struct {
	id       int
	host     windows.HWND
	v        *wv.View
	url      string
	title    string
	icon     string
	want     string
	loading  bool
	ai       bool // opened by an AI, in its own profile with none of your sign-ins
	shared   bool // yours, and you let the AI use it
	asleep   bool
	crashed  bool
	used     time.Time
	aiUsed   time.Time
	zoom     float64
	onDone   []waiter
	onReady  []waiter
	onMade   []func() // what to do once the page has been made
	load     uint64   // the page load going on now
	loads    int      // how many there have been
	private  bool     // leaves nothing behind when it closes
	images   bool
	low      bool
	pinned   bool
	muted    bool
	readable bool   // has an article for the reading view
	zoomHost string // the site that zoom was set for
}

type waiter struct {
	after int // only a load that starts after this many counts
	fn    func()
}

// tell runs the waiters whose load has begun and gives back the rest.
func tell(l []waiter, loads int) (rest []waiter) {
	for _, w := range l {
		if loads > w.after {
			w.fn()
		} else {
			rest = append(rest, w)
		}
	}
	return
}

// kept is whether a tab goes in your history and comes back next time.
func (t *Tab) kept() bool { return !t.ai && !t.private }

// light asks the engine to hand back memory while a page is out of sight.
func (t *Tab) light(b bool) {
	if t.low != b {
		t.low = b
		t.v.LowMemory(b)
	}
}

type App struct {
	w      *win.Window
	env    *wv.Env
	shell  *wv.View
	shellH windows.HWND
	tabs   []*Tab
	active *Tab
	next   int
	st     *Store
	top    float64
	right  float64
	pops   []win.Rect
	full   bool
	cover  string // history or marks, when that page is over the tab
	froms  []source
	ready  bool
	asks   map[int]chan string
	askN   int
	who    string
	whoAt  time.Time
	born   time.Time
	speed  map[string]int64
	closed []string
	back   bool // last time's tabs are open again
}

var app *App

// Ad and tracking hosts, refused inside the engine before a connection is made.
var trackers = []string{"*://*.doubleclick.net/*", "*://*.googlesyndication.com/*", "*://*.google-analytics.com/*", "*://*.googletagservices.com/*", "*://*.adnxs.com/*", "*://*.taboola.com/*", "*://*.outbrain.com/*", "*://*.criteo.com/*", "*://*.criteo.net/*", "*://*.scorecardresearch.com/*", "*://*.quantserve.com/*", "*://*.hotjar.com/*", "*://*.amazon-adsystem.com/*", "*://*.rubiconproject.com/*", "*://*.pubmatic.com/*", "*://*.openx.net/*", "*://*.moatads.com/*", "*://*.adsrvr.org/*", "*://*.casalemedia.com/*", "*://*.fullstory.com/*", "*://*.mouseflow.com/*", "*://connect.facebook.net/*/fbevents.js*", "*://*.ads-twitter.com/*"}
var heavy = []string{"*.png*", "*.jpg*", "*.jpeg*", "*.gif*", "*.webp*", "*.avif*", "*.mp4*", "*.webm*", "*.m3u8*", "*.woff*", "*.ttf*", "*.otf*", "*.mp3*"}

func main() {
	connect := flag.Bool("mcp", false, "speak the Model Context Protocol on stdin and stdout, for AI apps")
	test := flag.String("test", "", "run the self-test and write results to this folder")
	flag.Parse()
	testing = *test
	if *connect {
		mcp.Serve(os.Stdin, os.Stdout, testing != "")
		return
	}
	arg := flag.Arg(0)
	name := class
	if testing != "" {
		os.MkdirAll(testing, 0o755)
		name = "SkimmerTest"
	} else if win.Send(class, 1, arg) {
		return
	}
	app = &App{st: loadStore(), top: 86, asks: map[int]chan string{}, born: time.Now(), speed: map[string]int64{}}
	win.Init(name)
	look.Dir = dataDir()
	if testing != "" {
		look.Dir = testing
	}
	a := app
	a.w = win.New(name, "Skimmer", 1320, 860)
	a.w.MinW, a.w.MinH = 620, 420
	a.w.OnSize = func(_, _ int, _ float64) { a.layout(); a.state() }
	a.w.OnMove = func() {
		if a.shell != nil {
			a.shell.Moved()
		}
	}
	a.w.OnCopy = func(_ uintptr, u string) {
		a.w.Show(a.w.Maximized())
		if u = strings.TrimSpace(u); u != "" {
			a.fromOutside(u)
		}
	}
	a.w.OnClose = func() bool {
		a.remember()
		a.st.save()
		return true
	}
	data := filepath.Join(dataDir(), "engine")
	if testing != "" {
		data = filepath.Join(os.TempDir(), "skimmer-test-engine")
	}
	args := "--disable-features=CalculateNativeWinOcclusion --enable-features=msWebView2EnableDraggableRegions --process-per-site"
	if err := wv.NewEnv(data, args, func(e *wv.Env, err error) {
		if err != nil {
			fail(err)
			return
		}
		a.env = e
		a.speed["engine ready"] = time.Since(a.born).Milliseconds()
		a.shellH = a.w.Host()
		cw, ch := a.w.Client()
		win.Place(a.shellH, win.Rect{W: cw, H: ch}, true, true) // a page made in a hidden window never starts drawing
		e.NewView(a.shellH, wv.Options{Profile: "shell", Shell: true}, func(v *wv.View, err error) {
			if err != nil {
				fail(err)
				return
			}
			a.shell = v
			v.Background(0xE3, 0xEC, 0xEF)
			v.OnMessage(a.message)
			v.Accel = a.key
			v.Show(true)
			v.HTML(ui.Skimmer(look.Load("skimmer")))
			a.layout()
		})
	}); err != nil {
		fail(err)
	}
	a.w.Show(false)
	go serveAI()
	go func() {
		for range time.Tick(20 * time.Second) {
			win.Do(func() { a.tidy(); a.remember() })
			a.st.save()
		}
	}()
	win.Loop()
	a.st.save()
}

func fail(err error) {
	t, _ := windows.UTF16PtrFromString("Skimmer can't start")
	m, _ := windows.UTF16PtrFromString(err.Error() + "\n\nSkimmer uses the web engine that comes with Windows (Microsoft Edge WebView2). If it's missing, install it from Microsoft and try again.")
	windows.MessageBox(0, m, t, 0x10)
	os.Exit(1)
}

func (a *App) layout() {
	if a.shell == nil {
		return
	}
	w, h := a.w.Client()
	s := a.w.Scale()
	px := func(f float64) int { return int(f*s + 0.5) }
	blank := a.active == nil || a.active.v == nil || a.active.url == "" || a.active.crashed || a.cover != ""
	win.Place(a.shellH, win.Rect{W: w, H: h}, true, true)
	a.shell.Size(w, h)
	if a.full && !blank {
		win.Clip(a.shellH, []win.Rect{})
	} else if blank {
		win.Clip(a.shellH, nil)
	} else {
		rs := []win.Rect{{X: 0, Y: 0, W: w, H: px(a.top)}}
		if a.right > 0 {
			rs = append(rs, win.Rect{X: w - px(a.right), Y: 0, W: px(a.right), H: h})
		}
		for _, p := range a.pops {
			rs = append(rs, win.Rect{X: int(float64(p.X) * s), Y: int(float64(p.Y) * s), W: px(float64(p.W)), H: px(float64(p.H))})
		}
		win.Clip(a.shellH, rs)
	}
	r := win.Rect{X: 0, Y: px(a.top), W: w - px(a.right), H: h - px(a.top)}
	if a.full {
		r = win.Rect{W: w, H: h}
	}
	for _, t := range a.tabs {
		if t.v == nil {
			continue
		}
		on := t == a.active && !blank
		busy := time.Since(t.aiUsed) < 25*time.Second
		if on || busy {
			win.Place(t.host, r, false, true)
			t.v.Size(r.W, r.H)
			t.v.Show(true)
			t.light(false)
		} else {
			t.v.Show(false)
			t.light(true)
			win.Place(t.host, r, false, false)
		}
	}
	if !blank {
		win.Place(a.active.host, r, true, true)
	}
	win.Place(a.shellH, win.Rect{W: w, H: h}, true, true)
}

type jm = map[string]any

func (a *App) state() {
	if !a.ready {
		return
	}
	var ts []jm
	for _, t := range a.tabs {
		ts = append(ts, jm{"id": t.id, "title": t.title, "url": t.url, "icon": t.icon, "loading": t.loading, "ai": t.ai, "shared": t.shared, "asleep": t.asleep, "busy": time.Since(t.aiUsed) < 4*time.Second, "crashed": t.crashed, "private": t.private, "pinned": t.pinned, "muted": t.muted, "sound": t.v != nil && t.v.Playing()})
	}
	m := jm{"t": "state", "tabs": ts, "active": 0, "max": a.w.Maximized(), "cover": a.cover, "access": a.st.Access, "block": a.st.Block, "search": a.st.Search, "marks": a.st.Marks[:min(len(a.st.Marks), 7)], "saved": len(a.st.Marks), "sites": a.st.Sites, "who": a.who, "connected": time.Since(a.whoAt) < 10*time.Minute && a.who != ""}
	if t := a.active; t != nil {
		m["read"] = t.readable
		m["active"], m["marked"], m["zoom"] = t.id, a.st.marked(t.url), math.Round(t.zoom*100)
		if t.v != nil {
			m["back"], m["fwd"] = t.v.CanBack(), t.v.CanForward()
		}
	}
	a.shell.Send(m)
}

var hostLike = regexp.MustCompile(`^([a-z0-9-]+\.)+[a-z]{2,}(:\d+)?([/?#].*)?$|^localhost(:\d+)?([/?#].*)?$|^\d+\.\d+\.\d+\.\d+(:\d+)?([/?#].*)?$`)

func (a *App) resolve(s string) string {
	s = strings.TrimSpace(s)
	l := strings.ToLower(s)
	switch {
	case s == "":
		return ""
	case strings.HasPrefix(l, "http://"), strings.HasPrefix(l, "https://"), strings.HasPrefix(l, "file:///"), l == "about:blank":
		return s
	case !strings.ContainsAny(s, " \t") && hostLike.MatchString(l):
		if strings.HasPrefix(l, "localhost") || regexp.MustCompile(`^\d+\.\d+\.\d+\.\d+`).MatchString(l) {
			return "http://" + s
		}
		return "https://" + s
	}
	return a.st.Search + url.QueryEscape(s)
}

func hostOf(u string) string {
	p, err := url.Parse(u)
	if err != nil {
		return ""
	}
	return strings.TrimPrefix(strings.ToLower(p.Hostname()), "www.")
}

func (a *App) newTab(ai bool) *Tab {
	a.next++
	t := &Tab{id: a.next, ai: ai, used: time.Now(), zoom: 1}
	a.tabs = append(a.tabs, t)
	return t
}
func (a *App) open(s string, show bool) *Tab {
	t := a.newTab(false)
	if show || a.active == nil {
		a.active = t
	}
	a.goTo(t, a.resolve(s))
	return t
}

// need makes sure a tab has a live page. New tabs have none, so they open at once and use no memory.
func (a *App) need(t *Tab, then func()) {
	if t.v != nil {
		then()
		return
	}
	t.onMade = append(t.onMade, then)
	if t.host != 0 { // it's being made now
		return
	}
	t.host = a.w.Host()
	o := wv.Options{}
	if t.ai {
		o.Profile = "ai"
	} else if t.private {
		o.Profile, o.Private = "private", true
	}
	a.env.NewView(t.host, o, func(v *wv.View, err error) {
		if !slices.Contains(a.tabs, t) { // closed while its page was being made
			if v != nil {
				v.Close()
			}
			return
		}
		l := t.onMade
		t.onMade = nil
		if err != nil {
			win.Destroy(t.host)
			t.host, t.crashed, t.loading = 0, true, false // so that it can be tried again
			a.layout()
			a.state()
			return
		}
		t.v = v
		a.wire(t)
		for _, fn := range l {
			fn()
		}
	})
}

func (a *App) blockList(t *Tab) []string {
	var l []string
	if a.st.Block || t.ai {
		l = append(l, trackers...)
	}
	if t.ai && !t.images {
		l = append(l, heavy...)
	}
	return l
}
func (a *App) applyBlock(t *Tab, then func()) {
	l := a.blockList(t)
	if len(l) == 0 {
		if then != nil {
			then()
		}
		return
	}
	t.v.Dev("Network.enable", jm{}, nil)
	t.v.Dev("Network.setBlockedURLs", jm{"urls": l}, func(string, error) {
		if then != nil {
			then()
		}
	})
}

func (a *App) wire(t *Tab) {
	v := t.v
	v.Accel = a.key
	a.wireMore(t)
	v.OnTitle(func(s string) {
		t.title = s
		if t.kept() {
			a.st.visit(t.url, s, "")
		}
		a.state()
	})
	v.OnSource(func(u string) {
		if u != "about:blank" {
			t.url = u
			a.zoomFor(t)
			time.AfterFunc(1500*time.Millisecond, func() { win.Do(func() { a.canRead(t) }) }) // sites that change pages without loading
		}
		a.layout()
		a.state()
	})
	v.OnIcon(func(s string) {
		t.icon = s
		if t.kept() {
			a.st.visit(t.url, t.title, s)
		}
		a.state()
	})
	v.OnStart(func(u string, load uint64) {
		t.loading, t.icon, t.crashed, t.load, t.readable = true, "", false, load, false
		t.loads++
		a.state()
	})
	v.OnReady(func() { t.onReady = tell(t.onReady, t.loads) })
	v.OnDone(func(good bool, load uint64) {
		if load != t.load { // an older load that a newer one cut short
			return
		}
		t.loading = false
		if good && t.kept() {
			a.st.visit(t.url, t.title, t.icon)
		}
		t.onReady = tell(t.onReady, t.loads)
		t.onDone = tell(t.onDone, t.loads)
		a.canRead(t)
		a.state()
	})
	v.OnCrash(func(kind int) {
		if kind <= 1 {
			t.crashed, t.loading = true, false
			a.layout()
			a.state()
		}
	})
	v.OnCloseRequest(func() { a.close(t) })
	v.OnFullscreen(func(b bool) { a.full = b; a.w.Fullscreen(b); a.layout() })
	v.OnPopup(func(u string, user bool, give func(*wv.View)) {
		if !user && !t.ai {
			give(nil)
			return
		}
		n := a.newTab(t.ai)
		n.aiUsed, n.url, n.images, n.private = t.aiUsed, u, t.images, t.private
		a.beside(n, t)
		if (!t.ai || a.active == t) && (!held(0x11) || held(0x10)) { // Ctrl and a click opens it without going there
			a.active, a.cover = n, ""
		}
		a.need(n, func() { a.applyBlock(n, func() { give(n.v) }); a.layout(); a.state() })
	})
}

func (a *App) goTo(t *Tab, u string) {
	if t == a.active {
		a.cover = ""
	}
	if u == "" {
		a.layout()
		a.state()
		return
	}
	t.url, t.loading, t.crashed, t.used = u, true, false, time.Now()
	if t.title == "" {
		t.title = hostOf(u)
	}
	first := t.v == nil
	a.need(t, func() {
		go2 := func() {
			if err := t.v.Navigate(u); err != nil {
				t.loading = false
			}
			a.layout()
			if t == a.active && !t.ai {
				t.v.Focus()
			}
			a.state()
		}
		if first {
			a.applyBlock(t, go2)
		} else {
			go2()
		}
	})
	a.state()
}

func (a *App) pick(t *Tab) {
	if t == nil {
		return
	}
	a.active, a.cover = t, ""
	t.used = time.Now()
	if t.v != nil {
		if t.asleep {
			t.v.Wake()
			t.asleep = false
		}
	} else if t.url != "" {
		t.asleep = false
		a.goTo(t, t.url)
	}
	a.layout()
	if t.v != nil && t.url != "" {
		t.v.Focus()
	}
	a.state()
}
func (a *App) find(id int) *Tab {
	for _, t := range a.tabs {
		if t.id == id {
			return t
		}
	}
	return nil
}
func (a *App) close(t *Tab) {
	for i, x := range a.tabs {
		if x != t {
			continue
		}
		a.tabs = append(a.tabs[:i:i], a.tabs[i+1:]...)
		if t.url != "" && t.kept() {
			a.closed = append(a.closed, t.url)
		}
		if t.v != nil {
			t.v.Close()
		}
		if t.host != 0 {
			win.Destroy(t.host)
		}
		if a.active == t {
			a.active = nil
			if len(a.tabs) == 0 {
				a.active = a.newTab(false)
			}
			if a.active == nil {
				a.pick(a.tabs[min(i, len(a.tabs)-1)])
			}
		}
		a.layout()
		a.state()
		return
	}
}

// closeAI closes every tab an AI opened and leaves yours alone.
func (a *App) closeAI() {
	if a.active != nil && a.active.ai { // move to one of your tabs first, so closing doesn't wake each AI tab in turn
		var mine *Tab
		for _, t := range a.tabs {
			if !t.ai {
				mine = t
			}
		}
		if mine == nil {
			mine = a.newTab(false)
		}
		a.pick(mine)
	}
	for _, t := range a.tabs {
		if t.ai {
			a.close(t)
		}
	}
}

const (
	aiTabLife = 30 * time.Minute
	parkAfter = 45 * time.Minute
)

// park gives back all of a sleeping page's memory. The tab stays, and loads again when you go to it.
func (a *App) park(t *Tab) {
	t.v.Close()
	win.Destroy(t.host)
	t.v, t.host, t.low, t.zoom, t.onDone, t.onReady = nil, 0, false, 1, nil, nil
	t.zoomHost = ""
}

// tidy closes AI tabs nobody has used for half an hour, and puts pages you haven't looked at for five minutes to sleep.
func (a *App) tidy() {
	for _, t := range a.tabs {
		if t.ai && t != a.active && time.Since(t.used) > aiTabLife && time.Since(t.aiUsed) > aiTabLife {
			a.close(t)
		}
	}
	for _, t := range a.tabs {
		if t.kept() && t.asleep && !t.shared && t.v != nil && t != a.active && t.url != "" && time.Since(t.used) > parkAfter {
			a.park(t)
		}
		if t == a.active || t.v == nil || t.asleep || t.loading || t.v.Playing() || time.Since(t.used) < 5*time.Minute || time.Since(t.aiUsed) < 2*time.Minute {
			continue
		}
		t.v.Show(false)
		t.v.Sleep(func(good bool) {
			if good && t != a.active {
				t.asleep = true
				a.state()
			}
		})
	}
	a.layout()
	a.state()
}

func ctrl() bool  { r, _, _ := win.P("GetKeyState").Call(0x11); return r&0x8000 != 0 }
func shift() bool { r, _, _ := win.P("GetKeyState").Call(0x10); return r&0x8000 != 0 }
func alt() bool   { r, _, _ := win.P("GetKeyState").Call(0x12); return r&0x8000 != 0 }

func (a *App) key(k uint32) bool {
	if alt() && !ctrl() {
		if a.active != nil && a.active.v != nil && k == 0x25 {
			a.active.v.Back()
			return true
		}
		if a.active != nil && a.active.v != nil && k == 0x27 {
			a.active.v.Forward()
			return true
		}
		return false
	}
	if k == 0x7A { // F11
		a.full = !a.full
		a.w.Fullscreen(a.full)
		a.layout()
		return true
	}
	if k == 0x78 { // F9
		if a.active != nil && a.active.readable {
			a.shell.Send(jm{"t": "read"})
		}
		return true
	}
	if !ctrl() {
		return false
	}
	do := func(m jm) { b, _ := json.Marshal(m); win.Do(func() { a.message(string(b)) }) }
	switch {
	case k == 'T' && shift():
		do(jm{"t": "reopen"})
	case k == 'N' && shift():
		do(jm{"t": "private"})
	case k == 'H':
		do(jm{"t": "history"})
	case k == 'O' && shift():
		do(jm{"t": "bookmarks"})
	case k == 'J':
		do(jm{"t": "downloads"})
	case k == 'T':
		do(jm{"t": "new"})
	case k == 'W':
		if a.active != nil {
			do(jm{"t": "close", "id": a.active.id})
		}
	case k == 'L':
		do(jm{"t": "focus"})
	case k == 'D':
		do(jm{"t": "mark"})
	case k == 0x09:
		for i, t := range a.tabs {
			if t == a.active {
				d := 1
				if shift() {
					d = len(a.tabs) - 1
				}
				n := a.tabs[(i+d)%len(a.tabs)]
				win.Do(func() { a.pick(n) })
				break
			}
		}
	case k >= '1' && k <= '9':
		i := int(k - '1')
		if k == '9' || i >= len(a.tabs) {
			i = len(a.tabs) - 1
		}
		n := a.tabs[i]
		win.Do(func() { a.pick(n) })
	case k == 0xBB, k == 0xBD, k == '0':
		if t := a.active; t != nil && t.v != nil {
			do(jm{"t": "zoom", "id": map[uint32]int{0xBB: 1, 0xBD: -1}[k]})
		}
	default:
		return false
	}
	return true
}

func (a *App) message(s string) {
	var m struct {
		T, S, URL, Title string
		ID, To           int
		Top, Right       float64
		Pops             []win.Rect
		On               bool
	}
	if json.Unmarshal([]byte(s), &m) != nil {
		return
	}
	t := a.active
	switch m.T {
	case "ready":
		a.ready = true
		a.speed["window ready"] = time.Since(a.born).Milliseconds()
		a.shell.Zoom(look.Size("skimmer"))
		if s := look.Picture("skimmer"); s != "" {
			a.shell.Send(jm{"t": "lookpic", "src": s})
		}
		go look.Watch("skimmer", func(s string) {
			src := look.Picture("skimmer")
			win.Do(func() {
				a.shell.Send(jm{"t": "look", "look": json.RawMessage(s)})
				a.shell.Send(jm{"t": "lookpic", "src": src})
				a.shell.Zoom(look.Size("skimmer"))
			})
		})
		if len(a.tabs) == 0 {
			if testing == "" {
				stayListed()
				a.bringBack()
			}
			if u := flag.Arg(0); u != "" {
				a.fromOutside(u)
			} else {
				a.active = a.newTab(false)
			}
		}
		a.layout()
		a.state()
		if testing != "" {
			go selfTest()
		}
	case "layout":
		a.top, a.right, a.pops = m.Top, m.Right, m.Pops
		a.layout()
	case "go":
		if t != nil {
			a.goTo(t, a.resolve(m.S))
		}
	case "new", "private":
		a.active, a.cover = a.newTab(false), ""
		a.active.private = m.T == "private"
		a.layout()
		a.state()
		a.shell.Focus()
		a.shell.Send(jm{"t": "focus"})
	case "setlook":
		look.Save("skimmer", m.S)
		a.shell.Zoom(look.Size("skimmer"))
	case "lookboth":
		look.Copy("skimmer", "perch")
	case "lookpic":
		win.Do(func() {
			f := win.PickFile(a.w.H, "Pick a background picture", "Pictures", "*.jpg;*.jpeg;*.png;*.webp;*.gif", "All files", "*.*")
			if f == "" {
				return
			}
			go func() {
				r := jm{"t": "lookpic", "picked": true}
				if err := look.SetPicture("skimmer", f); err != nil {
					r = jm{"t": "lookbad", "s": err.Error()}
				} else {
					r["src"] = look.Picture("skimmer")
				}
				win.Do(func() { a.shell.Send(r) })
			}()
		})
	case "fonts":
		go func() {
			l := win.Fonts()
			win.Do(func() { a.shell.Send(jm{"t": "fonts", "list": l}) })
		}()
	case "history", "bookmarks", "look":
		if a.cover == m.T {
			a.cover = ""
		} else {
			a.cover = m.T
		}
		a.layout()
		a.state()
		if a.cover != "" {
			a.shell.Focus()
		} else if t != nil && t.v != nil && t.url != "" {
			t.v.Focus()
		}
	case "hist":
		l, n := a.st.past(m.S, m.ID)
		a.shell.Send(jm{"t": "hist", "of": "history", "q": m.S, "from": m.ID, "list": l, "n": n})
	case "saved":
		l, n := a.st.saved(m.S, m.ID)
		a.shell.Send(jm{"t": "hist", "of": "bookmarks", "q": m.S, "from": m.ID, "list": l, "n": n})
	case "unmark":
		a.st.edit(func() { a.st.Marks = slices.DeleteFunc(a.st.Marks, func(k Mark) bool { return k.URL == m.S }) })
		a.state()
	case "sources":
		a.froms = sources(os.Getenv("LOCALAPPDATA"), os.Getenv("APPDATA"))
		a.shell.Send(jm{"t": "sources", "list": a.froms})
	case "import":
		win.Do(func() { // the file picker keeps the window running while it's open, so it can't start inside a message
			path := ""
			if m.S == "file" {
				path = win.PickFile(a.w.H, "Pick a bookmarks file", "Bookmarks exported from a browser", "*.html;*.htm;*.json", "All files", "*.*")
			} else if m.ID >= 0 && m.ID < len(a.froms) {
				path = a.froms[m.ID].path
			}
			if path == "" {
				return
			}
			r := jm{"t": "imported"}
			if l, err := readMarks(path); err != nil {
				r["err"] = err.Error()
			} else {
				r["found"], r["n"] = len(l), a.st.addMarks(l)
			}
			a.shell.Send(r)
			a.state()
		})
	case "unvisit":
		a.st.forget(func(h Visit) bool { return h.URL == m.S })
		a.shell.Send(jm{"t": "suggest", "q": "", "list": a.st.suggest("")})
	case "downloads":
		if t != nil && t.v != nil && a.cover == "" {
			t.v.Downloads()
		}
	case "openin":
		a.open(m.S, true)
	case "focus":
		a.shell.Focus()
		a.shell.Send(jm{"t": "focus"})
	case "pick":
		a.pick(a.find(m.ID))
	case "close":
		if x := a.find(m.ID); x != nil {
			a.close(x)
		}
	case "closeai":
		a.closeAI()
	case "tab":
		if x := a.find(m.ID); x != nil {
			a.tabDo(m.S, x)
		}
	case "move":
		if x := a.find(m.ID); x != nil {
			a.place(x, m.To)
			a.state()
		}
	case "zoom":
		if t != nil && m.ID == 0 {
			a.setZoom(t, 1)
		} else if t != nil {
			a.setZoom(t, t.zoom+0.1*float64(m.ID))
		}
	case "read":
		a.read(t, m.S, nil)
	case "isdef":
		a.shell.Send(jm{"t": "def", "on": win.IsBrowser()})
	case "makedef":
		if testing == "" {
			win.Do(a.beDefault)
		}
	case "print":
		if t != nil && t.v != nil && t.url != "" && a.cover == "" {
			t.v.Run("window.print()", func(string, error) {})
		}
	case "reopen":
		if n := len(a.closed); n > 0 {
			u := a.closed[n-1]
			a.closed = a.closed[:n-1]
			a.open(u, true)
		}
	case "back", "fwd", "reload", "stop", "dev":
		if t != nil && t.v == nil && t.crashed && m.T == "reload" {
			a.goTo(t, t.url)
		}
		if t == nil || t.v == nil {
			return
		}
		if a.cover != "" {
			a.cover = ""
			a.layout()
			a.state()
		}
		switch m.T {
		case "back":
			t.v.Back()
		case "fwd":
			t.v.Forward()
		case "reload":
			if t.crashed {
				a.goTo(t, t.url)
			} else {
				t.v.Reload()
			}
		case "stop":
			t.v.Stop()
		case "dev":
			t.v.DevTools()
		}
	case "suggest":
		a.shell.Send(jm{"t": "suggest", "q": m.S, "list": a.st.suggest(m.S)})
	case "mark":
		if t == nil || t.url == "" {
			return
		}
		a.st.edit(func() {
			for i, k := range a.st.Marks {
				if k.URL == t.url {
					a.st.Marks = append(a.st.Marks[:i:i], a.st.Marks[i+1:]...)
					return
				}
			}
			a.st.Marks = append([]Mark{{URL: t.url, Title: t.title}}, a.st.Marks...)
		})
		a.state()
	case "share":
		if t != nil && !t.ai {
			t.shared = !t.shared
			a.state()
		}
	case "access":
		if m.S == "ask" || m.S == "on" || m.S == "off" {
			a.st.edit(func() { a.st.Access = m.S })
			a.state()
		}
	case "site":
		a.st.edit(func() { delete(a.st.Sites, m.S) })
		a.state()
	case "block":
		a.st.edit(func() { a.st.Block = m.On })
		a.state()
	case "search":
		if strings.HasPrefix(m.S, "https://") {
			a.st.edit(func() { a.st.Search = m.S })
			a.state()
		}
	case "forget":
		now := time.Now()
		since := time.Time{}
		switch m.S {
		case "hour":
			since = now.Add(-time.Hour)
		case "today":
			since = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
		}
		a.st.forget(func(h Visit) bool { return !h.Last.Before(since) })
		if m.S != "hour" && m.S != "today" {
			a.closed = nil
		}
		a.shell.Send(jm{"t": "suggest", "q": "", "list": a.st.suggest("")})
		a.shell.Send(jm{"t": "forgot"})
	case "answer":
		if c := a.asks[m.ID]; c != nil {
			delete(a.asks, m.ID)
			c <- m.S
		}
	case "connect":
		exe, _ := os.Executable()
		a.shell.Send(jm{"t": "connect", "exe": exe})
	case "min":
		a.w.Minimize()
	case "max":
		a.w.ToggleMax()
	case "quit":
		a.w.Close()
	case "dragtop":
		a.w.DragTop()
	}
}
