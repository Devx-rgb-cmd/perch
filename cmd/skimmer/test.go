package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"perch/win"

	"github.com/Microsoft/go-winio"
)

const testPage = `<!doctype html><title>Tide tables</title><h1>Tide tables</h1><p>High water at Port Ness is 6:42.</p>
<a href="/two">Next harbour</a> <form action="/two"><label>Harbour <input name="q"></label><input type="password" name="pw"><select name="s"><option>Spring</option><option>Neap</option></select><button>Look up</button></form><img src="/pic.png" alt="a boat"><div style="display:none">hidden words</div><p>%s</p><p>The Lighthouse is 100%% automatic.</p><button role="switch" aria-checked="true">Fog horn</button><button disabled>Ring bell</button>`

func selfTest() {
	var b strings.Builder
	t00 := time.Now()
	say := func(f string, a ...any) { // written as it goes, so a test that gets stuck shows where
		fmt.Fprintf(&b, f+"\n", a...)
		os.WriteFile(filepath.Join(testing, "skimmer-report.txt"), fmt.Appendf([]byte(b.String()), "(%.1f s so far)\n", time.Since(t00).Seconds()), 0o644)
	}
	check := func(n string, good bool, more string) {
		v := "pass"
		if !good {
			v = "FAIL"
		}
		say("%s  %s  %s", v, n, more)
	}
	pics := 0
	l, _ := net.Listen("tcp", "127.0.0.1:0")
	go http.Serve(l, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/pic.png" {
			pics++
			return
		}
		if r.URL.Path == "/two" {
			fmt.Fprintf(w, "<title>Second</title><h2>Second page</h2><p>You sent %s and %s</p>", r.FormValue("q"), r.FormValue("s"))
			return
		}
		switch r.URL.Path {
		case "/story": // as strict as sites get about what can be added to a page
			w.Header().Set("Content-Security-Policy", "default-src 'none'; require-trusted-types-for 'script'; trusted-types 'none'")
			fmt.Fprint(w, storyPage)
			return
		case "/wait.js":
			time.Sleep(4 * time.Second)
			return
		case "/slow":
			fmt.Fprint(w, `<title>Slow ads</title><p>The words are here already, before any of the slow extras.</p><script async src="/wait.js"></script>`)
			return
		case "/app":
			fmt.Fprint(w, `<title>App</title><div id="a"></div><script>setTimeout(() => a.textContent = 'Drawn by a script, a little later than the page.', 500)</script>`)
			return
		}
		fmt.Fprintf(w, testPage, strings.Repeat("Slack water lasts about twenty minutes. ", 500))
	}))
	base := "http://" + l.Addr().String()
	defer func() {
		if e := recover(); e != nil {
			say("CRASHED: %v", e)
		}
		os.WriteFile(filepath.Join(testing, "skimmer-report.txt"), []byte(b.String()+"done\n"), 0o644)
		on(func() { app.w.Close() })
	}()
	shot := func(n string) {
		time.Sleep(700 * time.Millisecond)
		on(func() { app.w.Shot(filepath.Join(testing, n+".png")) })
	}
	on(func() { say("engine %s", app.env.Version()) })
	say("ms from launch: engine %d, window usable %d", app.speed["engine ready"], app.speed["window ready"])
	shot("skimmer-1-newtab")
	mem := func(n string) {
		k, m := win.Family(uint32(os.Getpid()))
		say("memory with %s: %d MB in %d processes", n, m>>20, k)
	}
	mem("an empty tab")

	d := 2 * time.Second
	c, err := winio.DialPipe(pipeName(), &d)
	check("pipe opens", err == nil, fmt.Sprint(err))
	if err != nil {
		return
	}
	dec, enc := json.NewDecoder(c), json.NewEncoder(c)
	ask := func(m Cmd) Reply { var r Reply; m.Who = "Self-test"; enc.Encode(m); dec.Decode(&r); return r }
	t0 := time.Now()
	r := ask(Cmd{Op: "open", URL: base})
	say("open to text, first page: %d ms", time.Since(t0).Milliseconds())
	check("reads a page", strings.Contains(r.Text, "High water at Port Ness is 6:42."), r.Err)
	check("hides hidden words", !strings.Contains(r.Text, "hidden words"), "")
	check("numbers things", strings.Contains(r.Text, `[1] link "Next harbour"`) && strings.Contains(r.Text, "[2] box"), firstLines(r.Text, 8))
	check("long page is cut", strings.Contains(r.Text, "more characters"), "")
	check("skips pictures", pics == 0, fmt.Sprint(pics))
	var id int
	fmt.Sscanf(r.Text, "Tab %d:", &id)
	r = ask(Cmd{Op: "read", Tab: id, Find: "lighthouse IS 100%"})
	check("finds words far down a page", strings.Contains(r.Text, "The Lighthouse is 100% automatic.") && strings.Contains(r.Text, `(Found "lighthouse IS 100%" at character`), r.Err+firstLines(r.Text, 4))
	check("tells what's on or disabled", strings.Contains(r.Text, `button (on) "Fog horn"`) && strings.Contains(r.Text, `button (disabled) "Ring bell"`), "")
	r = ask(Cmd{Op: "read", Tab: id, Find: "slack water"})
	next := 0
	if i := strings.Index(r.Text, "with from: "); i > 0 {
		fmt.Sscanf(r.Text[i:], "with from: %d", &next)
	}
	r2 := ask(Cmd{Op: "read", Tab: id, Find: "slack water", From: next})
	check("finds the next one", strings.Contains(r.Text, "There are 499 more") && strings.Contains(r2.Text, "There are 498 more"), r2.Err)
	r = ask(Cmd{Op: "read", Tab: id, Find: "submarine"})
	check("says when words aren't there", strings.Contains(r.Err, "isn't in the text"), r.Err)
	r = ask(Cmd{Op: "act", Tab: id, Way: "type", Item: 3, Text: "secret"})
	check("won't touch a password box", strings.Contains(r.Err, "person has to fill"), r.Err+firstLines(r.Text, 3))
	r = ask(Cmd{Op: "act", Tab: id, Way: "choose", Item: 4, Text: "Neap"})
	check("picks from a menu", strings.Contains(r.Text, `set to "Neap"`), r.Err)
	r = ask(Cmd{Op: "act", Tab: id, Way: "type", Item: 2, Text: "Stornoway", Enter: true})
	check("types and sends a form", strings.Contains(r.Text, "You sent Stornoway and Neap"), r.Err+firstLines(r.Text, 6))
	r = ask(Cmd{Op: "act", Tab: id, Way: "back"})
	check("goes back", strings.Contains(r.Text, "Tide tables"), r.Err)
	r = ask(Cmd{Op: "act", Tab: id, Way: "click", Item: 1})
	check("clicks a link", strings.Contains(r.Text, "Second page"), r.Err)
	t0 = time.Now()
	for i := 0; i < 10; i++ {
		ask(Cmd{Op: "open", Tab: id, URL: base})
	}
	say("open to text, average of 10: %d ms", time.Since(t0).Milliseconds()/10)
	t0 = time.Now()
	r = ask(Cmd{Op: "open", Tab: id, URL: base + "/slow"})
	took := time.Since(t0)
	check("doesn't wait for slow ads", strings.Contains(r.Text, "words are here already") && took < 2*time.Second, fmt.Sprintf("%d ms %s", took.Milliseconds(), r.Err))
	r = ask(Cmd{Op: "open", Tab: id, URL: base + "/two?q=next"})
	check("moves on from a page still loading", strings.Contains(r.Text, "You sent next"), r.Err+firstLines(r.Text, 2))
	r = ask(Cmd{Op: "open", Tab: id, URL: base + "/app"})
	check("waits for pages drawn by scripts", strings.Contains(r.Text, "Drawn by a script"), r.Err)
	r = ask(Cmd{Op: "act", Tab: id, Way: "forward"})
	check("says when there's no next page", strings.Contains(r.Err, "no page to go forward"), r.Err)
	ask(Cmd{Op: "open", Tab: id, URL: base})
	t0 = time.Now()
	r = ask(Cmd{Op: "look", Tab: id})
	p, _ := base64.StdEncoding.DecodeString(r.Image)
	check("takes a picture", len(p) > 2000, fmt.Sprintf("%d KB in %d ms %s", len(p)/1024, time.Since(t0).Milliseconds(), r.Err))
	kept, _ := filepath.Glob(filepath.Join(testing, "shots", "*.jpg"))
	check("keeps the picture for the gallery", len(kept) > 0, "")
	r = ask(Cmd{Op: "open", URL: "file:///C:/Windows/win.ini"})
	check("refuses files on the computer", r.Err != "", r.Err)
	r = ask(Cmd{Op: "read", Tab: 1})
	check("can't see your tabs", r.Err != "", r.Err)
	t0 = time.Now()
	r = ask(Cmd{Op: "open", URL: "example.com"})
	check("opens the real web", strings.Contains(r.Text, "Example Domain"), fmt.Sprintf("%d ms %s", time.Since(t0).Milliseconds(), r.Err))
	mem("3 AI and empty tabs")

	exe, _ := os.Executable()
	run := exec.Command(exe, "--mcp", "--test", testing)
	run.Stdin = strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","clientInfo":{"name":"tester"}}}` + "\n" +
		`{"jsonrpc":"2.0","method":"notifications/initialized"}` + "\n" + `{"jsonrpc":"2.0","id":2,"method":"tools/list"}` + "\n" +
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"open_page","arguments":{"address":"` + base + `/two?q=mcp"}}}` + "\n")
	o, err := run.Output()
	lines := strings.Split(strings.TrimSpace(string(o)), "\n")
	check("AI connector says hello", len(lines) == 3 && strings.Contains(lines[0], "serverInfo"), fmt.Sprint(err, " ", len(lines), " answers"))
	check("AI connector lists its tools", len(lines) == 3 && strings.Count(lines[1], "inputSchema") == 6, "")
	check("AI connector opens a page", len(lines) == 3 && strings.Contains(lines[2], "You sent mcp"), firstLines(lines[len(lines)-1], 1))
	on(func() { app.goTo(app.active, "https://go.dev/") })
	for i := 0; i < 100; i++ {
		time.Sleep(100 * time.Millisecond)
		busy := true
		on(func() { busy = app.active.loading })
		if !busy {
			break
		}
	}
	check("person can browse", strings.Contains(app.active.title, "Go Programming"), app.active.title)
	shot("skimmer-2-page")
	on(func() { app.shell.Send(jm{"t": "panel"}) })
	shot("skimmer-3-panel")
	on(func() { app.shell.Send(jm{"t": "ask", "id": 999, "host": "wikipedia.org", "who": "Claude"}) })
	shot("skimmer-4-ask")
	mem("a real page open")
	on(func() { app.shell.Send(jm{"t": "unask", "id": 999}); app.shell.Send(jm{"t": "panel"}) })
	var sleeper *Tab
	on(func() { sleeper = app.active; app.message(`{"t":"new"}`); sleeper.v.Show(false) })
	good, tries := false, 0
	for ; !good && tries < 6; tries++ { // Windows can say no while it's busy, and the app asks again later too
		d := make(chan bool, 1)
		on(func() { sleeper.v.Sleep(func(g bool) { d <- g }) })
		select {
		case good = <-d:
		case <-time.After(2 * time.Second):
		}
		if !good {
			time.Sleep(500 * time.Millisecond)
		}
	}
	check("puts a page to sleep", good, fmt.Sprintf("asked %d times", tries))
	time.Sleep(2 * time.Second)
	mem("that page asleep")

	visits := func(q string) (n int) { on(func() { _, n = app.st.past(q, 0) }); return }
	check("remembers pages you visit", visits("programming go.dev") == 1 && visits("tide tables") == 0, fmt.Sprintf("%d in history, none from AI tabs", visits("")))
	wait := func() {
		time.Sleep(200 * time.Millisecond)
		for i := 0; i < 60; i++ {
			busy := true
			on(func() { busy = app.active.loading || app.active.v == nil })
			if !busy {
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
	}
	var bird, secret *Tab
	on(func() {
		for _, t := range app.tabs {
			if strings.Contains(t.url, "go.dev") {
				bird = t
			}
		}
		app.message(`{"t":"private"}`)
		secret = app.active
		app.goTo(secret, base+"/two?q=private")
	})
	wait()
	n := visits("private")
	check("private tabs stay out of history", secret.title == "Second" && n == 0, secret.title)
	on(func() {
		app.close(secret)
		app.st.edit(func() {
			for i, d := range []int{1, 1, 2, 30} {
				app.st.History = append([]Visit{{URL: fmt.Sprintf("https://example.com/%d", i), Title: fmt.Sprintf("Example page %d", i), N: 1, Last: time.Now().AddDate(0, 0, -d)}}, app.st.History...)
			}
		})
		app.message(`{"t":"history"}`)
	})
	shot("skimmer-5-history")
	on(func() { app.message(`{"t":"unvisit","s":"https://example.com/0"}`) })
	one := visits("example")
	on(func() { app.message(`{"t":"forget","s":"today"}`) })
	today, old := visits("programming"), visits("example")
	on(func() { app.message(`{"t":"forget","s":"all"}`) })
	check("forgets one page, today, or everything", one == 3 && today == 0 && old == 3 && visits("") == 0, fmt.Sprint(one, today, old, visits("")))
	fake := filepath.Join(testing, "fake")
	put := func(dir, name, s string) string {
		os.MkdirAll(filepath.Join(fake, dir), 0o755)
		f := filepath.Join(fake, dir, name)
		os.WriteFile(f, []byte(s), 0o644)
		return f
	}
	var kids []string
	for i := range 150 {
		kids = append(kids, fmt.Sprintf(`{"type":"url","name":"Harbour %d","url":"https://harbour.example/%d"}`, i, i))
	}
	put(`Google\Chrome\User Data\Default`, "Bookmarks", `{"roots":{"bookmark_bar":{"type":"folder","name":"Bookmarks bar","children":[{"type":"url","name":"Tides","url":"https://tides.example/"},{"type":"url","name":"Script","url":"javascript:alert(1)"},{"type":"folder","name":"Boats","children":[`+strings.Join(kids, ",")+`]}]},"other":{"type":"folder","name":"Other","children":[]},"sync_transaction_version":"7"}}`)
	put(`Microsoft\Edge\User Data\Profile 1`, "Bookmarks", `{"roots":{"bookmark_bar":{"type":"folder","name":"Bar","children":[{"type":"url","name":"Tides again","url":"https://tides.example/"},{"type":"url","name":"Edge page","url":"https://edge.example/"}]}}}`)
	put(`Vivaldi\User Data\Default`, "Bookmarks", `{broken`)
	page := put(".", "firefox.html", "<!DOCTYPE NETSCAPE-Bookmark-file-1>\n<DL><p>\n<DT><A HREF=\"https://fox.example/?a=1&amp;b=2\" ADD_DATE=\"1\">Fox &amp; co</A>\n<DT><H3>Reading</H3>\n<DL><p><DT><A HREF=\"https://book.example/\">Book</A></DL><p>\n<DT><A HREF=\"place:sort=8\">Recent</A></DL>")
	found := sources(fake, fake)
	check("finds other browsers' bookmarks", len(found) == 2 && found[0].Name == "Chrome" && found[0].N == 151 && found[1].Name == "Edge (Profile 1)" && found[1].N == 2, fmt.Sprint(found))
	var got [3]int
	on(func() {
		app.froms = found
		for i, f := range []string{found[0].path, found[1].path, page} {
			l, _ := readMarks(f)
			got[i] = app.st.addMarks(l)
		}
		app.message(`{"t":"bookmarks"}`)
		app.shell.Send(jm{"t": "sources", "list": found})
	})
	l1, n1 := app.st.saved("boats harbour 14", 0)
	_, n2 := app.st.saved("reading", 0)
	l3, _ := app.st.saved("fox", 0)
	check("imports them once each", got == [3]int{151, 1, 2}, fmt.Sprint(got))
	check("keeps folders and names", n1 == 12 && l1[0].Folder == "Boats" && n2 == 1 && len(l3) == 1 && l3[0].Title == "Fox & co" && l3[0].URL == "https://fox.example/?a=1&b=2", fmt.Sprint(n1, n2, l3))
	shot("skimmer-6-bookmarks")
	hits := app.st.suggest("tides")
	check("suggests bookmarks in the address bar", len(hits) == 1 && hits[0].URL == "https://tides.example/", "")
	on(func() { app.message(`{"t":"unmark","s":"https://tides.example/"}`) })
	_, n3 := app.st.saved("tides", 0)
	check("removes a bookmark", n3 == 0, "")
	on(func() {
		app.message(`{"t":"look"}`)
		app.shell.Send(jm{"t": "look", "look": json.RawMessage(`{"c":{"bg":"#141c15","water":"#2f4d35","panel":"#1d2a1f","text":"#e3eee0","accent":"#e0a13c"},"font":"Georgia","title":"Hello there"}`)})
	})
	shot("skimmer-7-customize")
	saw := make(chan string, 1)
	on(func() {
		app.shell.Run(`getComputedStyle(document.documentElement).getPropertyValue("--page").trim()+getComputedStyle(document.body).fontFamily+document.querySelectorAll("#lk select option").length`, func(s string, _ error) { saw <- s })
	})
	got7 := <-saw
	check("can be customized", strings.Contains(got7, "#141c15") && strings.Contains(got7, "Georgia") && app.cover == "look", got7)
	on(func() {
		app.message(`{"t":"new"}`)
		app.message(`{"t":"setlook","s":"{\"size\":125}"}`)
		app.shell.Send(jm{"t": "look", "look": json.RawMessage(`{"size":125}`)})
	})
	shot("skimmer-7-bigger")
	top := 0.0
	on(func() {
		top = app.top
		app.message(`{"t":"setlook","s":"{}"}`)
		app.shell.Send(jm{"t": "look", "look": json.RawMessage(`{}`)})
		app.close(app.active)
	})
	time.Sleep(300 * time.Millisecond)
	check("keeps pages lined up at a bigger text size", top > 107 && top < 108 && app.top == 86, fmt.Sprint(top, " then ", app.top))
	open := false
	on(func() { app.pick(app.find(id)); open = app.cover != "" })
	check("picking a tab leaves history", !open, "")
	if bird != nil {
		on(func() { bird.asleep, bird.used = true, time.Now().Add(-time.Hour); app.tidy() })
		gone := bird.v == nil
		time.Sleep(1500 * time.Millisecond)
		mem("that page put away")
		on(func() { app.pick(bird) })
		wait()
		check("puts old tabs away and brings them back", gone && bird.v != nil && !bird.asleep && strings.Contains(bird.title, "Go Programming"), bird.title)
	}

	count := func() (ai, mine int) {
		on(func() {
			for _, t := range app.tabs {
				if t.ai {
					ai++
				} else {
					mine++
				}
			}
		})
		return
	}
	ai0, mine0 := count()
	on(func() {
		for _, t := range app.tabs {
			if t.ai && t.id != id {
				t.used, t.aiUsed = time.Now().Add(-time.Hour), time.Now().Add(-time.Hour)
			}
		}
		app.tidy()
	})
	ai1, mine1 := count()
	check("closes AI tabs left alone, keeps the rest", ai0 > 1 && ai1 == 1 && mine1 == mine0, fmt.Sprintf("AI %d to %d, yours %d to %d", ai0, ai1, mine0, mine1))
	on(func() { app.pick(app.find(id)); app.message(`{"t":"closeai"}`) })
	ai2, mine2 := count()
	yours := false
	on(func() { yours = app.active != nil && !app.active.ai })
	check("Close AI tabs leaves yours", ai2 == 0 && mine2 == mine0 && yours, fmt.Sprintf("AI %d, yours %d", ai2, mine2))
	tabTest(check, base)
	readerTest(check, shot, base)
	on(func() {
		app.open(base+"/two", false)
		app.open(base, false)
	})
	time.Sleep(500 * time.Millisecond)
	on(func() {
		for i, t := range app.tabs {
			if i < 2 {
				t.pinned = true
			}
		}
		app.state()
		app.shell.Run(`document.querySelectorAll('.tab')[2].dispatchEvent(new MouseEvent('contextmenu',{bubbles:true,cancelable:true,clientX:120,clientY:20}))`, func(string, error) {})
	})
	shot("skimmer-8-tab-menu")
	on(func() {
		for _, t := range app.tabs {
			t.pinned = false
		}
		app.shell.Run("closeMenu()", func(string, error) {})
	})
}

func firstLines(s string, n int) string {
	l := strings.Split(s, "\n")
	return strings.Join(l[:min(n, len(l))], " / ")
}
