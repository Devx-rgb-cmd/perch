package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

type Mark struct {
	URL    string `json:"url"`
	Title  string `json:"title"`
	Folder string `json:"folder,omitempty"`
}
type Visit struct {
	URL   string    `json:"url"`
	Title string    `json:"title"`
	Icon  string    `json:"icon,omitempty"`
	N     int       `json:"n"`
	Last  time.Time `json:"last"`
}

// Store is everything Skimmer remembers. It is one file on this computer.
type Store struct {
	Search  string             `json:"search"`
	Access  string             `json:"access"` // ask, on or off
	Block   bool               `json:"block"`
	Sites   map[string]string  `json:"sites"`
	Marks   []Mark             `json:"marks"`
	History []Visit            `json:"history"`
	Open    []string           `json:"open,omitempty"` // tabs, as version 1.2 and older kept them
	Tabs    []Saved            `json:"tabs"`
	Zooms   map[string]float64 `json:"zooms"`
	l       sync.Mutex
	dirty   bool
}

func dataDir() string {
	d, err := os.UserCacheDir()
	if err != nil {
		d = os.TempDir()
	}
	d = filepath.Join(d, "Perch")
	os.MkdirAll(d, 0o700)
	return d
}

var testing string

func storePath() string {
	if testing != "" {
		return filepath.Join(testing, "skimmer-test.json")
	}
	return filepath.Join(dataDir(), "skimmer.json")
}

func loadStore() *Store {
	s := &Store{Search: "https://duckduckgo.com/?q=", Access: "ask", Block: true}
	if b, err := os.ReadFile(storePath()); err == nil && testing == "" {
		json.Unmarshal(b, s)
	}
	if s.Sites == nil {
		s.Sites = map[string]string{}
	}
	if s.Access != "on" && s.Access != "off" {
		s.Access = "ask"
	}
	return s
}
func (s *Store) save() {
	s.l.Lock()
	defer s.l.Unlock()
	if !s.dirty {
		return
	}
	s.dirty = false
	b, _ := json.MarshalIndent(s, "", " ")
	t := storePath() + ".new"
	if os.WriteFile(t, b, 0o600) == nil {
		os.Rename(t, storePath())
	}
}
func (s *Store) edit(fn func()) { s.l.Lock(); fn(); s.dirty = true; s.l.Unlock() }

func (s *Store) visit(url, title, icon string) {
	if !strings.HasPrefix(url, "http") {
		return
	}
	s.edit(func() {
		for i := range s.History {
			if s.History[i].URL == url {
				h := s.History[i]
				if title != "" {
					h.Title = title
				}
				if icon != "" {
					h.Icon = icon
				}
				if time.Since(h.Last) > 20*time.Second {
					h.N++
				}
				h.Last = time.Now()
				s.History = append(append(s.History[:i:i], s.History[i+1:]...), h)
				return
			}
		}
		s.History = append(s.History, Visit{url, title, icon, 1, time.Now()})
		if len(s.History) > 3000 {
			s.History = s.History[len(s.History)-3000:]
		}
	})
}

const pageOf = 100

// past lists history, newest first: the pages with every word in them, a hundred at a time.
func (s *Store) past(words string, from int) ([]Visit, int) {
	ws := strings.Fields(strings.ToLower(words))
	s.l.Lock()
	defer s.l.Unlock()
	out, n := []Visit{}, 0
next:
	for i := len(s.History) - 1; i >= 0; i-- {
		h := s.History[i]
		if len(ws) > 0 {
			low := strings.ToLower(h.Title + " " + h.URL)
			for _, w := range ws {
				if !strings.Contains(low, w) {
					continue next
				}
			}
		}
		if n >= from && len(out) < pageOf {
			out = append(out, h)
		}
		n++
	}
	return out, n
}

func (s *Store) forget(which func(Visit) bool) {
	s.edit(func() { s.History = slices.DeleteFunc(s.History, which) })
}

func (s *Store) suggest(q string) []Visit {
	q = strings.ToLower(strings.TrimSpace(q))
	s.l.Lock()
	defer s.l.Unlock()
	type hit struct {
		v Visit
		s float64
	}
	var hits []hit
	for _, h := range s.History {
		bare := strings.TrimPrefix(strings.TrimPrefix(strings.TrimPrefix(strings.ToLower(h.URL), "https://"), "http://"), "www.")
		sc := 0.0
		switch {
		case q == "":
			sc = 1
		case strings.HasPrefix(bare, q):
			sc = 6
		case strings.Contains(strings.ToLower(h.Title), q):
			sc = 3
		case strings.Contains(bare, q):
			sc = 2
		}
		if sc > 0 {
			age := time.Since(h.Last).Hours() / 24
			hits = append(hits, hit{h, sc * float64(h.N+1) / (1 + age/5)})
		}
	}
	if q != "" { // bookmarks you haven't visited lately come up too
		have := map[string]bool{}
		for _, h := range hits {
			have[h.v.URL] = true
		}
		for _, m := range s.Marks {
			if !have[m.URL] && strings.Contains(strings.ToLower(m.Title+" "+m.URL), q) {
				hits = append(hits, hit{Visit{URL: m.URL, Title: m.Title}, 2.5})
			}
		}
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].s > hits[j].s })
	var out []Visit
	for i := 0; i < len(hits) && i < 7; i++ {
		out = append(out, hits[i].v)
	}
	return out
}

type LogLine struct {
	At    time.Time `json:"at"`
	Who   string    `json:"who"`
	Did   string    `json:"did"`
	Host  string    `json:"host,omitempty"`
	Title string    `json:"title,omitempty"`
	Chars int       `json:"chars,omitempty"`
}

const keepShots = 200

// saveShot keeps a picture an AI took of one of its own tabs, so the person can see it in Perch's gallery.
func saveShot(host string, jpg []byte) {
	d := filepath.Join(dataDir(), "shots")
	if testing != "" {
		d = filepath.Join(testing, "shots")
	}
	if os.MkdirAll(d, 0o700) != nil {
		return
	}
	safe := strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '.' || r == '-' {
			return r
		}
		return '_'
	}, host)
	os.WriteFile(filepath.Join(d, time.Now().Format("2006-01-02 150405.000")+" "+safe[:min(len(safe), 80)]+".jpg"), jpg, 0o600)
	l, _ := filepath.Glob(filepath.Join(d, "*.jpg")) // in name order, so the oldest come first
	for i := 0; i < len(l)-keepShots; i++ {
		os.Remove(l[i])
	}
}

var logL sync.Mutex

func appendLog(l LogLine) {
	logL.Lock()
	defer logL.Unlock()
	p := filepath.Join(dataDir(), "ai-log.jsonl")
	if testing != "" {
		p = filepath.Join(testing, "ai-log-test.jsonl")
	}
	f, err := os.OpenFile(p, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	b, _ := json.Marshal(l)
	f.Write(append(b, '\n'))
}
