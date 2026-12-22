package main

import (
	"bufio"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Claude Code and OpenCode log each reply on this computer, and Perch logs its own local AI.
// Perch reads only the token counts, the model name and the time. Nothing leaves the computer.

type Tok struct {
	In    int64 `json:"in"`
	Out   int64 `json:"out"`
	Cache int64 `json:"cache"`
}

func (t *Tok) add(o Tok) { t.In += o.In; t.Out += o.Out; t.Cache += o.Cache }
func (t Tok) all() int64 { return t.In + t.Out + t.Cache }

type Named struct {
	Name string `json:"name"`
	Tok
	N int `json:"n"`
}
type Usage struct {
	Files  int      `json:"files"`
	From   []string `json:"from"`
	Days   []Named  `json:"days"`
	Models []Named  `json:"models"` // the last 30 days, as in Days
	Total  int64    `json:"total"`
	Today  Named    `json:"today"`
	Week   Named    `json:"week"`   // today and the six days before
	Recent Named    `json:"recent"` // the last five hours
}

type reply struct {
	at    time.Time
	model string
	id    string
	tok   Tok
}
type seenFile struct {
	size int64
	mod  time.Time
	r    []reply
}

var (
	cache  = map[string]seenFile{}
	cacheL sync.Mutex
)

// parseOpen reads one OpenCode message file.
func parseOpen(path string) []reply {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var m struct {
		ID, ModelID string
		Time        struct{ Created int64 }
		Tokens      struct {
			Input, Output, Reasoning int64
			Cache                    struct{ Read, Write int64 }
		}
	}
	if json.Unmarshal(b, &m) != nil || m.ModelID == "" || m.Time.Created == 0 {
		return nil
	}
	t := m.Tokens
	return []reply{{time.UnixMilli(m.Time.Created), m.ModelID, m.ID, Tok{t.Input + t.Cache.Write, t.Output + t.Reasoning, t.Cache.Read}}}
}

func localLog() string {
	if testing != "" {
		return filepath.Join(testing, "local-ai-test.jsonl") // the test's chat doesn't count as the person's usage
	}
	return filepath.Join(dataDir(), "local-ai.jsonl")
}

func parseLocal(path string) []reply {
	b, _ := os.ReadFile(path)
	var out []reply
	for i, l := range strings.Split(string(b), "\n") {
		var m struct {
			At      time.Time
			Model   string
			In, Out int64
		}
		if json.Unmarshal([]byte(l), &m) == nil && m.Model != "" {
			out = append(out, reply{m.At, m.Model, "local" + strconv.Itoa(i), Tok{In: m.In, Out: m.Out}})
		}
	}
	return out
}
func logLocal(model string, in, out int64) {
	f, err := os.OpenFile(localLog(), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	b, _ := json.Marshal(map[string]any{"at": time.Now(), "model": model, "in": in, "out": out})
	f.Write(append(b, '\n'))
}

func parse(path string) []reply {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	r := bufio.NewReaderSize(f, 1<<20)
	var out []reply
	for {
		line, err := r.ReadBytes('\n')
		if len(line) > 40 && strings.Contains(string(line), `"usage"`) {
			var m struct {
				Timestamp time.Time
				RequestID string `json:"requestId"`
				Message   struct {
					ID, Model string
					Usage     struct {
						In    int64 `json:"input_tokens"`
						Out   int64 `json:"output_tokens"`
						Read  int64 `json:"cache_read_input_tokens"`
						Write int64 `json:"cache_creation_input_tokens"`
					}
				}
			}
			if json.Unmarshal(line, &m) == nil && m.Message.Model != "" && !strings.HasPrefix(m.Message.Model, "<") && !m.Timestamp.IsZero() {
				u := m.Message.Usage
				out = append(out, reply{m.Timestamp.Local(), m.Message.Model, m.Message.ID + m.RequestID, Tok{u.In + u.Write, u.Out, u.Read}})
			}
		}
		if err != nil {
			return out
		}
	}
}

func readUsage() Usage {
	cacheL.Lock()
	defer cacheL.Unlock()
	var u Usage
	home, _ := os.UserHomeDir()
	best := map[string]reply{}
	k := 0
	from := map[string]bool{}
	take := func(name, ext string, read func(string) []reply, p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ext) {
			return nil
		}
		i, err := d.Info()
		if err != nil {
			return nil
		}
		u.Files++
		c, ok := cache[p]
		if !ok || c.size != i.Size() || !c.mod.Equal(i.ModTime()) {
			c = seenFile{i.Size(), i.ModTime(), read(p)}
			cache[p] = c
		}
		for _, r := range c.r { // one reply is logged several times as it grows, so keep the fullest
			id := r.id
			if id == "" {
				k++
				id = strconv.Itoa(k)
			}
			from[name] = true
			if o, ok := best[id]; !ok || r.tok.Out >= o.tok.Out {
				best[id] = r
			}
		}
		return nil
	}
	walk := func(name, ext string, read func(string) []reply, dir string) {
		filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error { return take(name, ext, read, p, d, err) })
	}
	logs, _ := filepath.Glob(filepath.Join(home, ".claude*", "projects"))
	logs = append(logs, filepath.Join(home, ".config", "claude", "projects"))
	for _, d := range logs {
		walk("Claude Code", ".jsonl", parse, d)
	}
	for _, d := range []string{filepath.Join(home, ".local", "share"), os.Getenv("LOCALAPPDATA"), os.Getenv("APPDATA")} {
		walk("OpenCode", ".json", parseOpen, filepath.Join(d, "opencode", "storage", "message"))
	}
	walk("your local AI", ".jsonl", parseLocal, localLog())
	for n := range from {
		u.From = append(u.From, n)
	}
	sort.Strings(u.From)
	days, mods := map[string]*Named{}, map[string]*Named{}
	now := time.Now()
	today := now.Format("2006-01-02")
	week, month := now.AddDate(0, 0, -6).Format("2006-01-02"), now.AddDate(0, 0, -29).Format("2006-01-02")
	put := func(m map[string]*Named, k string, t Tok) {
		if m[k] == nil {
			m[k] = &Named{Name: k}
		}
		m[k].add(t)
		m[k].N++
	}
	for _, r := range best {
		d := r.at.Format("2006-01-02")
		put(days, d, r.tok)
		if d >= month {
			put(mods, r.model, r.tok)
		}
		u.Total += r.tok.all()
		if d == today {
			u.Today.add(r.tok)
			u.Today.N++
		}
		if d >= week {
			u.Week.add(r.tok)
			u.Week.N++
		}
		if now.Sub(r.at) < 5*time.Hour {
			u.Recent.add(r.tok)
			u.Recent.N++
		}
	}
	for i := 29; i >= 0; i-- {
		d := now.AddDate(0, 0, -i).Format("2006-01-02")
		if days[d] != nil {
			u.Days = append(u.Days, *days[d])
		} else {
			u.Days = append(u.Days, Named{Name: d})
		}
	}
	for _, m := range mods {
		u.Models = append(u.Models, *m)
	}
	sort.Slice(u.Models, func(i, j int) bool { return u.Models[i].all() > u.Models[j].all() })
	return u
}

func readLog(n int) []json.RawMessage {
	f, err := os.Open(filepath.Join(dataDir(), "ai-log.jsonl"))
	if err != nil {
		return nil
	}
	defer f.Close()
	if i, err := f.Stat(); err == nil && i.Size() > 200_000 {
		f.Seek(-200_000, 2)
	}
	var l []json.RawMessage
	s := bufio.NewScanner(f)
	for s.Scan() {
		if b := s.Bytes(); json.Valid(b) {
			l = append(l, append(json.RawMessage{}, b...))
		}
	}
	if len(l) > n {
		l = l[len(l)-n:]
	}
	return l
}
