// Perch is a full-screen home for working with AI: usage, activity, apps, notes and a local AI to talk to.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"perch/look"
	"perch/ui"
	"perch/win"
	"perch/wv"

	"golang.org/x/sys/windows"
)

type jm = map[string]any

type AppItem struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
	Kind string `json:"kind"` // game, app or tool, or more for the rest of the Start menu
	Icon string `json:"icon"`
	Home bool   `json:"home"` // shows on the home screen
	path string
	args string
}

type Perch struct {
	w     *win.Window
	v     *wv.View
	env   *wv.Env
	items []AppItem
	born  time.Time
	up    int64
}

var p *Perch
var testing string

func dataDir() string {
	d, err := os.UserCacheDir()
	if err != nil {
		d = os.TempDir()
	}
	d = filepath.Join(d, "Perch")
	os.MkdirAll(d, 0o700)
	return d
}
func here(n string) string { e, _ := os.Executable(); return filepath.Join(filepath.Dir(e), n) }

func send(m jm) {
	win.Do(func() {
		if p.v != nil {
			p.v.Send(m)
		}
	})
}

func main() {
	test := flag.String("test", "", "run the self-test and write results to this folder")
	windowed := flag.Bool("window", false, "open in a window")
	flag.StringVar(&carry, "chat", "", "open and carry on with the Claude Code chat that has this number")
	flag.Parse()
	testing = *test
	class := "PerchWindow"
	if testing != "" {
		os.MkdirAll(testing, 0o755)
		class = "PerchTest"
	} else if win.Send(class, 1, "") {
		return
	}
	p = &Perch{born: time.Now()}
	look.Dir = dataDir()
	if testing != "" {
		look.Dir = testing
	}
	chats = newShelf(filepath.Join(claudeHome(), "projects"), filepath.Join(dataDir(), "claude-chats"))
	win.Init(class)
	p.w = win.New(class, "Perch", 1440, 900)
	p.w.MinW, p.w.MinH = 900, 600
	host := p.w.Host()
	fit := func() {
		w, h := p.w.Client()
		win.Place(host, win.Rect{W: w, H: h}, true, true)
		if p.v != nil {
			p.v.Size(w, h)
		}
		placeDiscord()
	}
	p.w.OnSize = func(_, _ int, _ float64) { fit() }
	p.w.OnHotkey = func(int) { summon() }
	data := filepath.Join(dataDir(), "engine-perch")
	if testing != "" {
		data = filepath.Join(os.TempDir(), "perch-test-engine")
	}
	stop := func(err error) {
		m, _ := windows.UTF16PtrFromString(err.Error() + "\n\nPerch uses the web engine that comes with Windows (Microsoft Edge WebView2).")
		t, _ := windows.UTF16PtrFromString("Perch can't start")
		windows.MessageBox(0, m, t, 0x10)
		os.Exit(1)
	}
	if err := wv.NewEnv(data, "--enable-features=msWebView2EnableDraggableRegions", func(e *wv.Env, err error) {
		if err != nil {
			stop(err)
		}
		p.env = e
		e.NewView(host, wv.Options{Shell: true}, func(v *wv.View, err error) {
			if err != nil {
				stop(err)
			}
			p.v = v
			v.Background(0x12, 0x30, 0x3b)
			v.OnMessage(message)
			v.HTML(ui.Perch(look.Load("perch")))
			fit()
		})
	}); err != nil {
		stop(err)
	}
	p.w.Want = loadHome().Screen
	p.w.Show(false)
	if !*windowed {
		p.w.Fullscreen(true)
	}
	win.Loop()
}

func message(s string) {
	var m struct {
		T, S, Model, Mode string
		ID, Cols, Rows    int
		X, Y, W, H        int
		On                bool
	}
	if json.Unmarshal([]byte(s), &m) != nil {
		return
	}
	switch m.T {
	case "ready":
		p.up = time.Since(p.born).Milliseconds()
		notes, _ := os.ReadFile(notesPath())
		p.v.Send(jm{"t": "hello", "notes": string(notes), "startup": win.StartsWithWindows("Perch"), "full": p.w.Full})
		p.v.Zoom(look.Size("perch"))
		go sendPicture(false)
		go look.Watch("perch", func(s string) { newLook(s); sendPicture(false) })
		if testing == "" {
			go keepChats()
		}
		if carry != "" {
			go carryOn(carry)
			carry = ""
		}
		go feed()
		go feedWins()
		go func() {
			h := loadHome()
			items := arrange(withExtras(findApps(), h), h)
			win.Do(func() { home, p.items = h, items; p.v.Send(jm{"t": "apps", "list": items}); useKey(h.Key) })
		}()
		if testing != "" {
			go selfTest()
		}
	case "run":
		for _, a := range p.items {
			if a.ID == m.ID {
				if err := win.Open(a.path, a.args); err != nil {
					p.v.Send(jm{"t": "say", "s": a.Name + " didn't open: " + err.Error()})
				}
			}
		}
	case "home":
		homeAct(m.S, m.ID, m.X)
	case "program":
		win.Do(addProgram)
	case "volume":
		go win.SetVolume(m.ID)
	case "key":
		if p.items != nil { // the saved choices have been read
			home.Key = m.S
			writeHome()
			useKey(m.S)
		}
	case "screens":
		sendScreens()
	case "screen":
		if p.items != nil { // the saved choices have been read
			home.Screen = m.S
			writeHome()
			win.Do(func() {
				p.w.On(m.S)
				if m.S != "" && !p.w.Full {
					p.w.Fullscreen(true)
					p.v.Send(jm{"t": "full", "on": true})
				}
				sendScreens()
			})
		}
	case "media":
		if k := music[m.S]; k != 0 {
			go win.Press(k)
		}
	case "mute":
		go win.Mute(m.On)
	case "power":
		if testing == "" {
			go func() {
				if err := win.Power(m.S); err != nil {
					send(jm{"t": "say", "s": "Windows said no: " + err.Error()})
				}
			}()
		}
	case "icon": // icons for the rest of the Start menu are only fetched when they show up in a search
		for _, a := range p.items {
			if a.ID == m.ID {
				go func() { send(jm{"t": "icon", "id": a.ID, "src": win.Icon(a.path, 64)}) }()
			}
		}
	case "winswitch", "winclose":
		winAct(m.ID, m.T)
	case "setlook":
		if err := look.Save("perch", m.S); err != nil {
			p.v.Send(jm{"t": "say", "s": "Your look wasn't saved: " + err.Error()})
		}
		p.v.Zoom(look.Size("perch"))
	case "lookboth":
		if err := look.Copy("perch", "skimmer"); err != nil {
			p.v.Send(jm{"t": "say", "s": "Skimmer didn't get this look: " + err.Error()})
		}
	case "lookpic":
		win.Do(func() {
			f := win.PickFile(p.w.H, "Pick a background picture", "Pictures", "*.jpg;*.jpeg;*.png;*.webp;*.gif", "All files", "*.*")
			if f == "" {
				return
			}
			go func() {
				if err := look.SetPicture("perch", f); err != nil {
					send(jm{"t": "say", "s": "That picture didn't work: " + err.Error() + "."})
					return
				}
				sendPicture(true)
			}()
		})
	case "fonts":
		go func() { send(jm{"t": "fonts", "list": win.Fonts()}) }()
	case "chats":
		go sendChats(m.S)
	case "readchat":
		go sendChat(m.S, m.ID)
	case "resume":
		go resumeClaude(m.S, m.Mode, m.Cols, m.Rows)
	case "keepchats":
		c := loadPick()
		c.NoKeep = !m.On
		savePick(c)
		if m.On {
			go func() { chats.pack(); sendChats("") }()
		}
	case "chatfolder":
		os.MkdirAll(chats.keep, 0o700)
		win.Open(chats.keep, "")
	case "discord":
		win.Do(func() { showDiscord(m.On, win.Rect{X: m.X, Y: m.Y, W: m.W, H: m.H}) }) // a page can't be made inside another page's message
	case "browse":
		exec.Command(here("Skimmer.exe"), "--", m.S).Start()
	case "chat":
		go chat(m.Model, m.S)
	case "hush":
		stopChat()
	case "fresh":
		clearChat()
	case "models":
		go func() { send(jm{"t": "models", "list": models()}) }()
	case "claude":
		go func() { send(claudeInfo()) }()
	case "start":
		go startClaude(m.S, m.Mode, m.On, m.Cols, m.Rows)
	case "install":
		go installClaude(m.Cols, m.Rows)
	case "folder":
		win.Do(chooseFolder)
	case "keys":
		if t := running(); t != nil {
			t.write(m.S)
		}
	case "size":
		if t := running(); t != nil {
			t.resize(m.Cols, m.Rows)
		}
	case "end":
		if t := running(); t != nil {
			go t.close()
		}
	case "shots":
		go func() { send(jm{"t": "shots", "list": findShots()}) }()
	case "thumb", "shot":
		go func() {
			if s, ok := shotAt(m.ID); ok && m.T == "thumb" {
				send(jm{"t": "thumb", "id": m.ID, "src": thumb(s)})
			} else if ok {
				send(jm{"t": "shot", "id": m.ID, "src": fullShot(s)})
			}
		}()
	case "shotopen", "shotfolder":
		if s, ok := shotAt(m.ID); ok {
			what, args := s.path, ""
			if m.T == "shotfolder" {
				what, args = filepath.Join(os.Getenv("WINDIR"), "explorer.exe"), `/select,"`+s.path+`"`
			}
			if err := win.Open(what, args); err != nil {
				p.v.Send(jm{"t": "say", "s": "That picture didn't open: " + err.Error()})
			}
		}
	case "plugins":
		go plugins()
	case "offers":
		go sendOffers(m.S, m.Mode, m.ID)
	case "plug":
		go func() {
			err := changePlugin(m.Mode, m.S)
			r := jm{"t": "plugged", "op": m.Mode, "id": m.S}
			if err != nil {
				r["err"] = err.Error()
			}
			send(r)
			plugins()
		}()
	case "link":
		openLink(m.S)
	case "notes":
		if testing == "" {
			os.WriteFile(notesPath(), []byte(m.S), 0o600)
		}
	case "startup":
		e, _ := os.Executable()
		if err := win.SetStartWithWindows("Perch", `"`+e+`"`, m.On); err != nil {
			p.v.Send(jm{"t": "say", "s": "That setting couldn't be changed: " + err.Error()})
		}
	case "full":
		p.w.Fullscreen(!p.w.Full)
		p.v.Send(jm{"t": "full", "on": p.w.Full})
	case "min":
		p.w.Minimize()
	case "quit":
		p.w.Close()
	}
}

// sendPicture gives the page its background. picked is true when the person just chose it.
func sendPicture(picked bool) {
	send(jm{"t": "lookpic", "src": look.Picture("perch"), "picked": picked})
}

func sendScreens() {
	p.v.Send(jm{"t": "screens", "list": win.Screens(), "want": p.w.Want})
}

func newLook(s string) {
	win.Do(func() {
		p.v.Send(jm{"t": "look", "look": json.RawMessage(s)})
		p.v.Zoom(look.Size("perch"))
	})
}

func notesPath() string { return filepath.Join(dataDir(), "notes.txt") }

func feed() {
	go func() {
		for {
			u := readUsage()
			send(jm{"t": "usage", "u": u})
			send(jm{"t": "log", "list": readLog(60)})
			time.Sleep(12 * time.Second)
		}
	}()
	win.ReadStats()
	for i := 0; ; i++ {
		time.Sleep(1500 * time.Millisecond)
		send(jm{"t": "stats", "s": win.ReadStats()})
		if i%4 == 0 {
			send(jm{"t": "procs", "list": procs()})
		}
	}
}

type Proc struct {
	Name string `json:"name"`
	N    int    `json:"n"`
	Mem  uint64 `json:"mem"`
}

func procs() []Proc {
	by, mem := map[string]*Proc{}, win.Memory()
	for _, x := range win.Processes() {
		n := strings.TrimSuffix(strings.TrimSuffix(x.Name, ".exe"), ".EXE")
		if n == "Memory Compression" {
			n = "Windows, squeezed to save space"
		}
		if by[n] == nil {
			by[n] = &Proc{Name: n}
		}
		by[n].N++
		by[n].Mem += mem[x.PID]
	}
	var l []Proc
	for _, v := range by {
		l = append(l, *v)
	}
	sort.Slice(l, func(i, j int) bool { return l[i].Mem > l[j].Mem })
	return l[:min(8, len(l))]
}

var notGames = []string{"crash", "unins", "redist", "setup", "helper", "console", "shipping", "editor"}

func findApps() (l []AppItem) {
	add := func(name, kind, path, args, icon string) {
		if icon == "" {
			icon = path
		}
		l = append(l, AppItem{ID: len(l) + 1, Name: name, Kind: kind, path: path, args: args, Icon: win.Icon(icon, 96)})
	}
	add("Skimmer", "app", here("Skimmer.exe"), "", "")
	for _, dir := range inEach(gameRoots()) {
		best := ""
		for _, sub := range []string{`Play\Windows`, `Packaged\Windows`, `Dist\Windows`, "Packaged", "Dist", "build", "."} {
			fs, _ := filepath.Glob(filepath.Join(dir, sub, "*.exe"))
			for _, f := range fs {
				low := strings.ToLower(filepath.Base(f))
				skip := false
				for _, x := range notGames {
					skip = skip || strings.Contains(low, x)
				}
				if !skip && best == "" {
					best = f
				}
			}
		}
		if best != "" {
			n := nice(strings.TrimSuffix(filepath.Base(best), ".exe"))
			for _, x := range l {
				if strings.EqualFold(x.Name, n) {
					n = strings.ToUpper(filepath.Base(dir)[:1]) + nice(filepath.Base(dir))[1:]
				}
			}
			add(n, "game", best, "", "")
		}
	}
	seen := map[string]bool{"skimmer": true, "perch": true}
	for _, id := range []*windows.KNOWNFOLDERID{windows.FOLDERID_Desktop, windows.FOLDERID_PublicDesktop} {
		dir, err := windows.KnownFolderPath(id, 0)
		if err != nil {
			continue
		}
		fs, _ := os.ReadDir(dir)
		for _, f := range fs {
			x := strings.ToLower(filepath.Ext(f.Name()))
			n := strings.TrimSuffix(f.Name(), filepath.Ext(f.Name()))
			if (x == ".lnk" || x == ".url") && !seen[strings.ToLower(n)] {
				seen[strings.ToLower(n)] = true
				add(n, "app", filepath.Join(dir, f.Name()), "", linkIcon(filepath.Join(dir, f.Name())))
			}
		}
	}
	w := os.Getenv("WINDIR")
	defer func() {
		for _, x := range []string{"files", "terminal", "task manager", "settings", "file explorer"} {
			seen[x] = true
		}
		for _, x := range l {
			seen[strings.ToLower(x.Name)] = true
		}
		for _, id := range []*windows.KNOWNFOLDERID{windows.FOLDERID_Programs, windows.FOLDERID_CommonPrograms} {
			dir, err := windows.KnownFolderPath(id, 0)
			if err != nil {
				continue
			}
			filepath.WalkDir(dir, func(f string, d fs.DirEntry, err error) error {
				if err != nil || d.IsDir() {
					return nil
				}
				x := filepath.Ext(f)
				n := strings.TrimSuffix(d.Name(), x)
				low := strings.ToLower(n)
				if (strings.EqualFold(x, ".lnk") || strings.EqualFold(x, ".url")) && !seen[low] && !strings.Contains(low, "uninstall") {
					seen[low] = true
					l = append(l, AppItem{ID: len(l) + 1, Name: n, Kind: "more", path: f})
				}
				return nil
			})
		}
	}()
	add("Files", "tool", filepath.Join(w, "explorer.exe"), "", "")
	add("Terminal", "tool", "cmd.exe", "", filepath.Join(w, `System32\cmd.exe`))
	add("Task Manager", "tool", filepath.Join(w, `System32\Taskmgr.exe`), "", "")
	add("Settings", "tool", "ms-settings:", "", filepath.Join(w, `ImmersiveControlPanel\SystemSettings.exe`))
	return l
}

// linkIcon finds the picture named inside a web-style shortcut, the kind Steam makes.
func linkIcon(path string) string {
	if !strings.EqualFold(filepath.Ext(path), ".url") {
		return ""
	}
	b, _ := os.ReadFile(path)
	for _, l := range strings.Split(string(b), "\n") {
		if v, ok := strings.CutPrefix(strings.TrimSpace(l), "IconFile="); ok {
			if _, err := os.Stat(v); err == nil {
				return v
			}
		}
	}
	return ""
}

// nice turns TideTables into Tide Tables.
func nice(s string) string {
	r := []rune(s)
	var o []rune
	for i, c := range r {
		if i > 0 && c >= 'A' && c <= 'Z' && r[i-1] >= 'a' && r[i-1] <= 'z' {
			o = append(o, ' ')
		}
		if c == '_' || c == '-' {
			c = ' '
		}
		o = append(o, c)
	}
	return string(o)
}

func selfTest() {
	time.Sleep(6 * time.Second)
	for found, i := false, 0; !found && i < 40; i++ { // finding every app takes longer on a busy computer
		time.Sleep(500 * time.Millisecond)
		d := make(chan int)
		win.Do(func() { found = len(p.items) > 0; close(d) })
		<-d
	}
	var b strings.Builder
	shot := func(n string) {
		time.Sleep(900 * time.Millisecond)
		d := make(chan int)
		win.Do(func() { p.w.Shot(filepath.Join(testing, n+".png")); close(d) })
		<-d
	}
	fmt.Fprintf(&b, "ready in %d ms\n", p.up)
	more := make(chan string, 1) // checked while the local AI is busy, to save time
	go func() { more <- galleryTest() + chatTest() + pluginTest() + winTest() }()
	rest := 0
	for _, a := range p.items {
		if a.Kind == "more" {
			rest++
			continue
		}
		fmt.Fprintf(&b, "%s: %s, picture %v\n", a.Kind, a.Name, a.Icon != "")
	}
	fmt.Fprintf(&b, "%s  finds the rest of the Start menu: %d more\n", verdict(rest > 0), rest)
	u := readUsage()
	fmt.Fprintf(&b, "usage: %d files, %d days, %d models, %d tokens, from %v\n", u.Files, len(u.Days), len(u.Models), u.Total, u.From)
	fmt.Fprintf(&b, "local models: %v\n", len(models()))
	ms := models()
	sort.Slice(ms, func(i, j int) bool { return ms[i].Size < ms[j].Size })
	chatted := make(chan time.Duration, 1) // the local AI is slow, so it answers while the other pages are checked
	if len(ms) > 0 {
		go func() {
			t0 := time.Now()
			chat(ms[0].Name, "Say hello in five words.")
			chatted <- time.Since(t0)
		}()
	}
	pageTest(&b, shot, more)
	if len(ms) > 0 {
		var took time.Duration
		select {
		case took = <-chatted:
		case <-time.After(30 * time.Second):
			b.WriteString("SLOW  the local AI was still answering after the time limit, so it was stopped\n")
			stopChat()
			took = <-chatted
		}
		send(jm{"t": "go", "s": "chat"})
		talkL.Lock()
		a := talk[len(talk)-1]
		talkL.Unlock()
		fmt.Fprintf(&b, "local chat with %s: %s said %q in %.1f s\n", ms[0].Name, a.Role, a.Content, took.Seconds())
		u = readUsage()
		fmt.Fprintf(&b, "usage after chatting: %d tokens from %v\n", u.Total, u.From)
		send(jm{"t": "usage", "u": u})
		shot("perch-0-chat")
	}
	os.WriteFile(filepath.Join(testing, "perch-report.txt"), []byte(b.String()+"done\n"), 0o644)
	win.Do(func() { p.w.Close() })
}

func pageTest(out *strings.Builder, shot func(string), more chan string) {
	var b strings.Builder
	defer func() { out.WriteString(b.String()) }()
	claudeTest(&b, shot)
	b.WriteString(<-more)
	send(jm{"t": "go", "s": "claude"})
	for _, x := range []string{"chats", "gallery", "plugins", "browse"} {
		send(jm{"t": "tab", "s": x})
		time.Sleep(3 * time.Second)
		shot("perch-0-" + x)
		if x == "gallery" {
			send(jm{"t": "peek"})
			time.Sleep(time.Second)
			shot("perch-0-picture")
			send(jm{"t": "unpeek"})
		}
	}
	send(jm{"t": "tab", "s": "term"})
	b.WriteString(discordTest(shot))
	b.WriteString(numbersTest())
	s := win.ReadStats()
	fmt.Fprintf(&b, "stats: cpu %.0f mem %.0f disk %.0f battery %d\n", s.CPU, s.Mem, s.Disk, s.Battery)
	n, mem := win.Family(uint32(os.Getpid()))
	fmt.Fprintf(&b, "memory %d MB in %d processes\n", mem>>20, n)
	shot("perch-1-home")
	send(jm{"t": "find", "s": "ex"})
	shot("perch-1-find")
	send(jm{"t": "find", "s": ""})
	win.Do(func() { p.w.Fullscreen(false); p.w.Resize(1100, 680) })
	shot("perch-1-small")
	win.Do(func() { p.w.Fullscreen(true) })
	send(jm{"t": "find", "s": ""})
	b.WriteString(homeTest(shot))
	b.WriteString(keysTest(shot))
	b.WriteString(screenTest(shot))
	b.WriteString(lookTest(shot))
	for i, x := range []string{"usage", "activity", "chat", "notes"} {
		send(jm{"t": "go", "s": x})
		shot(fmt.Sprintf("perch-%d-%s", i+2, x))
	}
}

func verdict(good bool) string {
	if good {
		return "pass"
	}
	return "FAIL"
}

func galleryTest() string {
	var b strings.Builder
	t0 := time.Now()
	l := findShots()
	from := map[string]int{}
	for _, s := range l {
		from[s.From]++
	}
	fmt.Fprintf(&b, "gallery: %d pictures in %d ms, from %v\n", len(l), time.Since(t0).Milliseconds(), from)
	bad, t0 := 0, time.Now()
	n := min(20, len(l))
	for _, s := range l[:n] {
		if thumb(s) == "" {
			bad++
			fmt.Fprintf(&b, "  no small picture for %s\n", s.Name)
		}
	}
	fmt.Fprintf(&b, "%s  shrinks pictures: %d of %d, %d ms each\n", verdict(bad == 0), n-bad, n, time.Since(t0).Milliseconds()/int64(max(n, 1)))
	_, ok := shotAt(-1)
	fmt.Fprintf(&b, "%s  won't open a picture it didn't list\n", verdict(!ok))
	return b.String()
}

func pluginTest() string {
	if findClaude() == "" {
		return "SKIP  plugins: Claude Code isn't installed here\n"
	}
	var b strings.Builder
	t0 := time.Now()
	if err := loadPlugins(); err != nil {
		return "FAIL  plugin list: " + err.Error() + "\n"
	}
	mods, bare := 0, 0
	for _, x := range mine {
		if x.Mod {
			mods++
		}
		if x.About == "" {
			bare++
		}
	}
	fmt.Fprintf(&b, "plugins: %d installed, %d of them mods, %d with no description, %d to browse, in %d ms\n", len(mine), mods, bare, len(offers), time.Since(t0).Milliseconds())
	if len(offers) == 0 { // everything there is may be installed already
		b.WriteString("SKIP  finds a plugin by name: none to browse\n")
	} else {
		want := offers[len(offers)/2].Name // one that is really on offer, typed the way a person would
		l, n := searchOffers(strings.ReplaceAll(want, "-", " "), "", 0)
		fmt.Fprintf(&b, "%s  finds a plugin by name: %q, %d found\n", verdict(len(l) > 0 && strings.EqualFold(l[0].Name, want)), want, n)
	}
	_, n := searchOffers("zzqqxx", "", 0)
	fmt.Fprintf(&b, "%s  finds nothing for nonsense\n", verdict(n == 0))
	err := changePlugin("install", "--help")
	fmt.Fprintf(&b, "%s  won't install a name it didn't list: %v\n", verdict(err != nil), err)
	// Changes are only tried on a spare copy of Claude's settings, never the person's own.
	spare := os.Getenv("PERCH_SPARE_CLAUDE")
	if spare == "" {
		return b.String()
	}
	os.Setenv("CLAUDE_CONFIG_DIR", spare)
	defer func() { os.Unsetenv("CLAUDE_CONFIG_DIR"); loadPlugins() }()
	const id = "gopls-lsp@claude-plugins-official"
	state := func() (have, on bool) {
		loadPlugins()
		for _, x := range mine {
			if x.ID == id {
				return true, x.On
			}
		}
		return
	}
	for _, s := range []struct {
		op       string
		have, on bool
	}{{"install", true, true}, {"disable", true, false}, {"enable", true, true}, {"uninstall", false, false}} {
		err := changePlugin(s.op, id)
		have, on := state()
		fmt.Fprintf(&b, "%s  %s on a spare copy: %v\n", verdict(err == nil && have == s.have && on == s.on), s.op, err)
	}
	return b.String()
}

// claudeTest starts the terminal with harmless commands and asks Claude Code for its version.
func claudeTest(b *strings.Builder, shot func(string)) {
	send(jm{"t": "go", "s": "claude"})
	time.Sleep(time.Second)
	run := func(name, line string) {
		var got strings.Builder
		over := make(chan uint32, 1)
		t, err := startTerm(line, os.TempDir(), 100, 30, func(x []byte) { got.Write(x) }, func(c uint32) { over <- c })
		if err != nil {
			fmt.Fprintf(b, "%s: didn't start: %v\n", name, err)
			return
		}
		select {
		case c := <-over:
			fmt.Fprintf(b, "%s: ended %d, said %q\n", name, c, got.String())
		case <-time.After(20 * time.Second):
			t.close()
			fmt.Fprintf(b, "%s: no answer in 20 s, said %q\n", name, got.String())
		}
	}
	run("terminal", `cmd.exe /d /c echo perch terminal works`)
	exe := findClaude()
	home, _ := os.UserHomeDir()
	fmt.Fprintf(b, "claude code: %q\n", strings.Replace(exe, home, "~", 1))
	if exe != "" {
		run("claude version", q(exe)+" --version")
	}
	runInPage(`cmd.exe /d /k echo Perch terminal test`, os.TempDir(), 100, 30)
	time.Sleep(time.Second)
	if t := running(); t != nil {
		t.write("echo typed by the test\r")
	}
	shot("perch-0-claude")
	if t := running(); t != nil {
		t.close()
	}
	send(jm{"t": "go", "s": ""})
}
