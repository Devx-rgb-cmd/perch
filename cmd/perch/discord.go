package main

import (
	"fmt"
	"net/url"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"

	"perch/win"
	"perch/wv"

	"golang.org/x/sys/windows"
)

// The Discord page is Discord's own website in a page of its own, with its own sign-in. It can't talk
// to Perch, and it can't leave Discord: other links open in Skimmer.

const discordHome = "https://discord.com/app"

var disc struct {
	host    windows.HWND
	v       *wv.View
	opening bool
	on      bool // the Discord page is showing
	full    bool // a video fills the window
	area    win.Rect
	away    string // the last address sent to Skimmer
}

func isDiscord(s string) bool {
	u, err := url.Parse(s)
	if err != nil {
		return false
	}
	h := strings.ToLower(u.Hostname())
	return u.Scheme == "https" && (h == "discord.com" || strings.HasSuffix(h, ".discord.com"))
}

func leaveDiscord(s string) {
	if u, err := url.Parse(s); err != nil || u.Scheme != "https" && u.Scheme != "http" {
		return
	}
	disc.away = s
	if testing == "" {
		exec.Command(here("Skimmer.exe"), "--", s).Start()
	}
}

// showDiscord puts Discord over its part of the Perch page, or hides it. It keeps running while hidden,
// so calls carry on. It runs on the window's thread.
func showDiscord(on bool, area win.Rect) {
	was := disc.on
	disc.on = on
	if on {
		disc.area = area
	}
	if on && disc.v == nil && !disc.opening {
		openDiscord()
	}
	placeDiscord()
	if on && !was && disc.v != nil {
		disc.v.Focus()
	}
}

func placeDiscord() {
	if disc.host == 0 {
		return
	}
	r := disc.area
	if disc.full {
		w, h := p.w.Client()
		r = win.Rect{W: w, H: h}
	}
	win.Place(disc.host, r, true, disc.on)
	if disc.v != nil {
		disc.v.Size(r.W, r.H)
		disc.v.Show(disc.on)
	}
}

func openDiscord() {
	disc.opening = true
	if disc.host == 0 {
		disc.host = p.w.Host()
	}
	placeDiscord()
	p.env.NewView(disc.host, wv.Options{Profile: "discord", Balanced: true}, func(v *wv.View, err error) {
		disc.opening = false
		if err != nil {
			p.v.Send(jm{"t": "say", "s": "Discord didn't open: " + err.Error()})
			return
		}
		disc.v = v
		v.Background(0x1e, 0x1f, 0x22)
		v.Only(isDiscord, leaveDiscord)
		v.OnPopup(func(u string, user bool, give func(*wv.View)) {
			give(nil)
			if !user {
				return
			}
			if isDiscord(u) {
				v.Navigate(u)
			} else {
				leaveDiscord(u)
			}
		})
		v.OnTitle(func(t string) { p.v.Send(jm{"t": "unread", "n": unread(t)}) })
		v.OnFullscreen(func(b bool) { disc.full = b; placeDiscord() })
		v.OnCrash(func(int) {
			win.Do(func() {
				if disc.v == v {
					disc.v = nil
					v.Close()
					if disc.on {
						openDiscord()
					}
				}
			})
		})
		v.Navigate(discordHome)
		placeDiscord()
		if disc.on {
			v.Focus()
		}
	})
}

var count = regexp.MustCompile(`^\((\d+)\)`)

// unread reads how many mentions are waiting from the page's title, such as "(3) Discord".
func unread(title string) int {
	if m := count.FindStringSubmatch(title); m != nil {
		n, _ := strconv.Atoi(m[1])
		return n
	}
	return 0
}

func discordTest(shot func(string)) string {
	var b strings.Builder
	send(jm{"t": "go", "s": "discord"})
	title, at := "", ""
	look := func(f func() bool) (good bool) {
		for i := 0; i < 100 && !good; i++ {
			time.Sleep(100 * time.Millisecond)
			d := make(chan bool)
			win.Do(func() { d <- disc.v != nil && f() })
			good = <-d
		}
		return
	}
	good := look(func() bool {
		title, at = disc.v.Title(), disc.v.URL()
		return strings.Contains(title, "Discord") && isDiscord(at)
	})
	fmt.Fprintf(&b, "%s  opens Discord: %q at %s\n", verdict(good), title, at)
	words, t0 := "", time.Now() // the title comes long before anything can be seen
	for len(words) < 40 && time.Since(t0) < 40*time.Second {
		got := make(chan string, 1)
		win.Do(func() {
			if disc.v == nil {
				got <- ""
				return
			}
			at = disc.v.URL()
			disc.v.Run(`document.body ? document.body.innerText.slice(0, 200) : ""`, func(s string, _ error) { got <- s })
		})
		select {
		case words = <-got:
		case <-time.After(5 * time.Second):
		}
		time.Sleep(300 * time.Millisecond)
	}
	fmt.Fprintf(&b, "%s  Discord shows its page: %d ms, at %s, %s\n", verdict(len(words) >= 40), time.Since(t0).Milliseconds(), at, words)
	time.Sleep(time.Second)
	shot("perch-0-discord")
	if good {
		win.Do(func() { disc.v.Run(`location.href = "https://example.com/"`, nil) })
		sent := look(func() bool { return disc.away == "https://example.com/" })
		stayed := look(func() bool { return isDiscord(disc.v.URL()) })
		fmt.Fprintf(&b, "%s  sends other sites to Skimmer and stays on Discord\n", verdict(sent && stayed))
	}
	fmt.Fprintf(&b, "%s  only trusts Discord's own addresses\n", verdict(isDiscord("https://discord.com/login") && isDiscord("https://ptb.discord.com/") && !isDiscord("http://discord.com/") && !isDiscord("https://discord.com.evil.example/") && !isDiscord("https://notdiscord.com/") && !isDiscord("https://discord.com@evil.example/")))
	fmt.Fprintf(&b, "%s  counts mentions\n", verdict(unread("(12) Discord | Friends") == 12 && unread("Discord") == 0))
	send(jm{"t": "find", "s": "note"})
	hid := look(func() bool { return !disc.on })
	send(jm{"t": "find", "s": ""})
	back := look(func() bool { return disc.on })
	send(jm{"t": "go", "s": ""})
	gone := look(func() bool { return !disc.on })
	fmt.Fprintf(&b, "%s  makes way for Search and other pages\n", verdict(hid && back && gone))
	return b.String()
}
