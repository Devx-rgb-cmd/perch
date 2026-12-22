package main

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"perch/ui"
	"perch/win"

	"golang.org/x/sys/windows"
)

type reading struct {
	Can, On bool
	Words   int
	Title   string
}

// read opens or closes the reading view. look holds the colours and font to use.
func (a *App) read(t *Tab, look string, then func(reading)) {
	var l map[string]string
	if t == nil || t.v == nil || t.url == "" || a.cover != "" || json.Unmarshal([]byte(look), &l) != nil {
		return
	}
	b, _ := json.Marshal(l)
	t.v.Run("("+ui.Reader+")('open',"+string(b)+")", func(s string, _ error) {
		var r reading
		json.Unmarshal([]byte(s), &r)
		if then != nil {
			then(r)
		}
	})
	t.v.Focus()
}

// canRead checks whether a page has an article in it, so the reading view is only offered when it would work.
func (a *App) canRead(t *Tab) {
	if t.ai || t.v == nil || t.asleep || !slices.Contains(a.tabs, t) {
		return
	}
	t.v.Run("("+ui.Reader+")('check')", func(s string, _ error) {
		var r reading
		json.Unmarshal([]byte(s), &r)
		if r.Can != t.readable {
			t.readable = r.Can
			a.state()
		}
	})
}

// fromOutside opens what another program handed over: an address, words to search for, or a page saved on this computer.
func (a *App) fromOutside(s string) *Tab {
	if filepath.IsAbs(s) {
		if f, err := os.Stat(s); err == nil && !f.IsDir() {
			s = (&url.URL{Scheme: "file", Path: "/" + filepath.ToSlash(s)}).String()
		}
	}
	return a.open(s, true)
}

// beDefault lists Skimmer as a browser and opens the page in Settings where the person can choose it.
func (a *App) beDefault() {
	exe, _ := os.Executable()
	err := win.RegisterBrowser("Software", exe)
	if err == nil {
		err = win.Open("ms-settings:defaultapps?registeredAppUser=Skimmer", "")
	}
	if err != nil {
		t, _ := windows.UTF16PtrFromString("Skimmer")
		m, _ := windows.UTF16PtrFromString("Windows didn't let Skimmer be listed as a browser: " + err.Error())
		windows.MessageBox(a.w.H, m, t, 0x30)
	}
}

// stayListed keeps links working after Skimmer's folder was moved. It does nothing if Skimmer was never listed.
func stayListed() {
	exe, _ := os.Executable()
	if c := win.BrowserCommand("Software"); c != "" && !strings.HasPrefix(c, `"`+exe+`"`) {
		win.RegisterBrowser("Software", exe)
	}
}

const testLook = `{"page":"#e3ecef","ink":"#12303b","soft":"#4d6b76","line":"#b4c9d1","water":"#2b6c7e","field":"#f8fbfb","font":"Georgia"}`

// storyPage has an article in the middle of clutter. Its article has three paragraphs of 80 words, a heading of 2 and a line of 4.
var storyPage = `<!doctype html><title>Skimmers | Bird News</title><nav><a href="/">Home</a> <a href="/two">Birds</a></nav><h1>How skimmers fish</h1>
<div class="share-bar">Share this with everyone</div><article><p>` + strings.Repeat("The skimmer flies low with its beak open. ", 10) + `</p><p>` + strings.Repeat("It feels a fish and snaps the beak. ", 10) + `</p><h2>At night</h2><p>` + strings.Repeat("Calm water at dusk suits it best now. ", 10) + `</p>
<p onclick="alert(1)">Read about <a href="/two">other birds</a></p><div class="newsletter">Sign up for our newsletter today</div><script>document.title += '!'</script></article><aside><p>` + strings.Repeat("Buy a boat from us today, it is cheap. ", 20) + `</p></aside>`

func readerTest(check func(string, bool, string), shot func(string), base string) {
	settle := func(t *Tab) {
		for range 60 {
			time.Sleep(100 * time.Millisecond)
			busy := true
			on(func() { busy = t.loading || t.v == nil })
			if !busy {
				break
			}
		}
		time.Sleep(300 * time.Millisecond)
	}
	var t *Tab
	on(func() { t = app.open(base+"/two", true) })
	settle(t)
	plain, story := false, false
	on(func() { plain = t.readable; app.goTo(t, base+"/story") })
	settle(t)
	on(func() { story = t.readable })
	check("offers the reading view only for articles", !plain && story, fmt.Sprint(plain, story))
	open := func() (r reading) {
		c := make(chan reading, 1)
		on(func() { app.read(t, testLook, func(r reading) { c <- r }) })
		select {
		case r = <-c:
		case <-time.After(5 * time.Second):
		}
		return
	}
	r := open()
	want := 3*80 + 2 + 4
	check("reading view keeps the article and drops the clutter", r.On && r.Title == "How skimmers fish" && r.Words == want, fmt.Sprintf("%d words, %d in the article", r.Words, want))
	shot("skimmer-9-reading")
	r = open()
	check("reading view closes again", !r.On && r.Can, "")
	on(func() { app.close(t) })

	f := filepath.Join(testing, "fake", "a saved page #1.html")
	os.MkdirAll(filepath.Dir(f), 0o755)
	os.WriteFile(f, []byte("<title>Saved page</title>Hello"), 0o644)
	on(func() { t = app.fromOutside(f) })
	settle(t)
	check("opens a saved page from another program", t.title == "Saved page", t.url)
	on(func() { app.close(t) })

	const spare = `Software\SkimmerSelfTest`
	err := win.RegisterBrowser(spare, `C:\Some Folder\Skimmer.exe`)
	c := win.BrowserCommand(spare)
	exec.Command("reg.exe", "delete", `HKCU\`+spare, "/f").Run()
	check("can be listed as a browser", err == nil && c == `"C:\Some Folder\Skimmer.exe" -- "%1"` && win.BrowserCommand(spare) == "", c)
}
