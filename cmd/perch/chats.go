package main

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

// Claude Code writes every chat to a file on this computer, and clears old ones after about a month.
// Perch lists them, and keeps its own packed copies so that none are lost. It never changes or removes
// Claude Code's files. The one thing it adds there is a chat that was cleared, when the person opens it again.

type Line struct {
	Who  string    `json:"who"` // you, claude or did
	At   time.Time `json:"at"`
	Text string    `json:"text"`
}

type Chat struct {
	ID     string    `json:"id"`
	Title  string    `json:"title"`
	Folder string    `json:"folder"`
	Start  time.Time `json:"start"`
	End    time.Time `json:"end"`
	Asked  int       `json:"asked"`   // messages from the person
	Said   int       `json:"replies"` // messages from Claude
	Kept   bool      `json:"kept"`    // Perch has a copy
	Only   bool      `json:"only"`    // Claude Code's own file is gone
	Bit    string    `json:"bit,omitempty"`
	path   string
	group  string
	lines  []Line
	low    string // every word, for searching
}

type readChat struct {
	size int64
	mod  time.Time
	c    *Chat
}

// shelf is where chats live: Claude Code's own folder and Perch's copies.
type shelf struct {
	live, keep string
	l          sync.Mutex
	seen       map[string]readChat
	list       map[string]*Chat
	packing    sync.Mutex
}

var chats *shelf

func newShelf(live, keep string) *shelf {
	return &shelf{live: live, keep: keep, seen: map[string]readChat{}, list: map[string]*Chat{}}
}

var chatName = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

func openChat(path string) (io.ReadCloser, error) {
	f, err := os.Open(path)
	if err != nil || !strings.HasSuffix(path, ".gz") {
		return f, err
	}
	z, err := gzip.NewReader(f)
	if err != nil {
		f.Close()
		return nil, err
	}
	return struct {
		io.Reader
		io.Closer
	}{z, f}, nil
}

// words takes the readable part out of a message and leaves pictures, tool results and notes to Claude.
func words(raw json.RawMessage) (text string, tools []string) {
	if json.Unmarshal(raw, &text) == nil {
		return text, nil
	}
	var parts []struct{ Type, Text, Name string }
	json.Unmarshal(raw, &parts)
	var l []string
	for _, p := range parts {
		switch p.Type {
		case "text":
			l = append(l, p.Text)
		case "tool_use":
			tools = append(tools, p.Name)
		}
	}
	return strings.Join(l, "\n\n"), tools
}

var tagged = regexp.MustCompile(`^\s*<[a-z][a-z-]*[ >]`)

func parseChat(path string) (*Chat, error) {
	f, err := openChat(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	c := &Chat{}
	name, given := "", ""
	r := bufio.NewReaderSize(f, 1<<20)
	did := map[string]int{}
	var order []string
	var didAt time.Time
	flush := func() {
		if len(order) == 0 {
			return
		}
		for i, n := range order {
			if did[n] > 1 {
				order[i] = fmt.Sprintf("%s, %d times", n, did[n])
			}
		}
		c.lines = append(c.lines, Line{"did", didAt, "Used " + strings.Join(order, "; ")})
		order, did = nil, map[string]int{}
	}
	for {
		b, err := r.ReadBytes('\n')
		if bytes.Contains(b, []byte(`"type":"user"`)) || bytes.Contains(b, []byte(`"type":"assistant"`)) || bytes.Contains(b, []byte(`-title"`)) || bytes.Contains(b, []byte(`"type":"summary"`)) {
			var m struct {
				Type, AITitle, CustomTitle, Summary, Cwd string
				Timestamp                                time.Time
				IsMeta, IsSidechain, IsCompactSummary    bool
				Message                                  struct{ Content json.RawMessage }
			}
			if json.Unmarshal(b, &m) == nil {
				switch {
				case m.CustomTitle != "":
					given = m.CustomTitle
				case m.AITitle != "":
					name = m.AITitle
				case m.Type == "summary" && name == "":
					name = m.Summary
				case (m.Type == "user" || m.Type == "assistant") && !m.IsMeta && !m.IsSidechain && !m.IsCompactSummary:
					if c.Folder == "" {
						c.Folder = m.Cwd
					}
					if !m.Timestamp.IsZero() {
						if c.Start.IsZero() {
							c.Start = m.Timestamp
						}
						c.End = m.Timestamp
					}
					text, tools := words(m.Message.Content)
					text = strings.TrimSpace(text)
					if m.Type == "user" && text != "" && !tagged.MatchString(text) {
						flush()
						c.lines = append(c.lines, Line{"you", m.Timestamp, text})
						c.Asked++
					} else if m.Type == "assistant" && text != "" {
						flush()
						c.lines = append(c.lines, Line{"claude", m.Timestamp, text})
						c.Said++
					}
					for _, t := range tools {
						if did[t]++; did[t] == 1 {
							order = append(order, t)
						}
						didAt = m.Timestamp
					}
				}
			}
		}
		if err == io.EOF {
			break
		} else if err != nil {
			return nil, err
		}
	}
	flush()
	c.Title = given
	if c.Title == "" {
		c.Title = name
	}
	var low strings.Builder
	low.WriteString(strings.ToLower(c.Title + "\n" + c.Folder + "\n"))
	for _, x := range c.lines {
		if x.Who == "you" && c.Title == "" {
			c.Title = strings.Join(strings.Fields(cut(x.Text, 90)), " ")
		}
		if x.Who != "did" {
			low.WriteString(strings.ToLower(x.Text) + "\n")
		}
	}
	c.low = low.String()
	return c, nil
}

func cut(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

func (s *shelf) files(root, ext string) map[string]string {
	out := map[string]string{}
	l, _ := filepath.Glob(filepath.Join(root, "*", "*"+ext))
	for _, f := range l {
		if id := strings.TrimSuffix(filepath.Base(f), ext); chatName.MatchString(id) {
			out[id] = f
		}
	}
	return out
}

func (s *shelf) load() []*Chat {
	s.l.Lock()
	defer s.l.Unlock()
	live, kept := s.files(s.live, ".jsonl"), s.files(s.keep, ".jsonl.gz")
	s.list = map[string]*Chat{}
	get := func(id, path string, only bool) {
		i, err := os.Stat(path)
		if err != nil {
			return
		}
		r, ok := s.seen[path]
		if !ok || r.size != i.Size() || !r.mod.Equal(i.ModTime()) {
			c, err := parseChat(path)
			if err != nil {
				return
			}
			r = readChat{i.Size(), i.ModTime(), c}
			s.seen[path] = r
		}
		if r.c.Asked == 0 {
			return
		}
		c := *r.c
		c.ID, c.path, c.group, c.Only = id, path, filepath.Base(filepath.Dir(path)), only
		_, c.Kept = kept[id]
		s.list[id] = &c
	}
	for id, f := range live {
		get(id, f, false)
	}
	for id, f := range kept {
		if live[id] == "" {
			get(id, f, true)
		}
	}
	var l []*Chat
	for _, c := range s.list {
		l = append(l, c)
	}
	sort.Slice(l, func(i, j int) bool { return l[i].End.After(l[j].End) })
	return l
}

// find lists the chats with every one of these words in them, and shows where the first word is.
func (s *shelf) find(q string) (out []*Chat, all int) {
	l := s.load()
	ws := strings.Fields(strings.ToLower(q))
	out = []*Chat{}
next:
	for _, c := range l {
		for _, w := range ws {
			if !strings.Contains(c.low, w) {
				continue next
			}
		}
		if len(ws) > 0 {
			for _, x := range c.lines {
				if i := strings.Index(strings.ToLower(x.Text), ws[0]); i >= 0 && x.Who != "did" {
					r := []rune(x.Text)
					at := min(len([]rune(strings.ToLower(x.Text)[:i])), len(r))
					c.Bit = strings.Join(strings.Fields(string(r[max(0, at-50):min(len(r), at+110)])), " ")
					break
				}
			}
		}
		out = append(out, c)
	}
	return out, len(l)
}

const pageOfChat = 200

// read gives the lines of a chat that end before a place in it, or the last ones.
func (s *shelf) read(id string, before int) (c *Chat, l []Line, from int) {
	s.l.Lock()
	c = s.list[id]
	s.l.Unlock()
	if c == nil {
		return nil, nil, 0
	}
	if before <= 0 || before > len(c.lines) {
		before = len(c.lines)
	}
	from = max(0, before-pageOfChat)
	l = []Line{}
	for _, x := range c.lines[from:before] {
		x.Text = cut(x.Text, 20000)
		l = append(l, x)
	}
	return c, l, from
}

// pack copies chats that changed. An older copy is put aside, not replaced, if it holds more than the new one.
func (s *shelf) pack() (n int, err error) {
	s.packing.Lock()
	defer s.packing.Unlock()
	for id, f := range s.files(s.live, ".jsonl") {
		i, e := os.Stat(f)
		if e != nil {
			continue
		}
		dir := filepath.Join(s.keep, filepath.Base(filepath.Dir(f)))
		to := filepath.Join(dir, id+".jsonl.gz")
		if o, e := os.Stat(to); e == nil {
			if o.ModTime().Equal(i.ModTime()) {
				continue
			}
			if full(to) > i.Size() {
				os.Rename(to, filepath.Join(dir, fmt.Sprintf("%s-older-%d.jsonl.gz", id, o.ModTime().Unix())))
			}
		}
		if e := packOne(f, to, i.ModTime()); e != nil {
			err = e
			continue
		}
		n++
	}
	return
}

// full is how big a packed file was before packing.
func full(path string) (n int64) {
	f, err := openChat(path)
	if err != nil {
		return 0
	}
	defer f.Close()
	n, _ = io.Copy(io.Discard, f)
	return
}

func packOne(from, to string, mod time.Time) error {
	if err := os.MkdirAll(filepath.Dir(to), 0o700); err != nil {
		return err
	}
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := to + ".new"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	z, _ := gzip.NewWriterLevel(f, gzip.BestSpeed)
	_, err = io.Copy(z, in)
	if e := z.Close(); err == nil {
		err = e
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err == nil {
		os.Chtimes(tmp, mod, mod)
		err = os.Rename(tmp, to)
	}
	if err != nil {
		os.Remove(tmp)
	}
	return err
}

// restore puts a cleared chat back where Claude Code looks for it. It never writes over a file.
func (s *shelf) restore(c *Chat) error {
	if !c.Only {
		return nil
	}
	in, err := openChat(c.path)
	if err != nil {
		return err
	}
	defer in.Close()
	dir := filepath.Join(s.live, c.group)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	to := filepath.Join(dir, c.ID+".jsonl")
	f, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, in)
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		os.Remove(to)
	}
	return err
}

func keepChats() {
	for {
		if !loadPick().NoKeep {
			chats.pack()
		}
		time.Sleep(5 * time.Minute)
	}
}

func sendChats(q string) {
	l, n := chats.find(q)
	send(jm{"t": "chats", "q": q, "list": l, "all": n, "keep": !loadPick().NoKeep})
}

func sendChat(id string, before int) {
	c, l, from := chats.read(id, before)
	if c == nil {
		send(jm{"t": "say", "s": "That chat isn't there any more."})
		return
	}
	send(jm{"t": "chat", "chat": c, "lines": l, "from": from, "more": before > 0, "open": time.Since(c.End) < 3*time.Minute && !c.Only})
}

var carry string // a chat to carry on with as soon as Perch opens

func carryOn(id string) {
	chats.load()
	c, _, _ := chats.read(id, 0)
	if c == nil {
		send(jm{"t": "say", "s": "That chat isn't on this computer."})
		return
	}
	send(claudeInfo())
	send(jm{"t": "carry", "chat": c})
}

func resumeClaude(id, mode string, cols, rows int) {
	err := func() error {
		if running() != nil {
			return errors.New("Claude Code is already running on the Terminal page. Stop it first")
		}
		c, _, _ := chats.read(id, 0)
		if c == nil {
			return errors.New("that chat isn't there any more")
		}
		exe := findClaude()
		if exe == "" {
			return errors.New("Claude Code isn't installed")
		}
		if i, err := os.Stat(c.Folder); err != nil || !i.IsDir() {
			return errors.New("the folder it worked in is gone: " + c.Folder)
		}
		if err := chats.restore(c); err != nil {
			return err
		}
		l, err := claudeLine(exe, mode, "--resume "+c.ID)
		if err != nil {
			return err
		}
		return runInPage(l, c.Folder, cols, rows)
	}()
	if err != nil {
		send(jm{"t": "say", "s": "That chat didn't open: " + err.Error() + "."})
		send(claudeInfo())
	}
}

func chatTest() string {
	var b strings.Builder
	say := func(good bool, f string, a ...any) { fmt.Fprintf(&b, "%s  %s\n", verdict(good), fmt.Sprintf(f, a...)) }
	root := filepath.Join(testing, "fake-claude")
	os.RemoveAll(root) // this test's own folder
	s := newShelf(filepath.Join(root, "projects"), filepath.Join(root, "copies"))
	const id = "11111111-2222-3333-4444-555555555555"
	dir := filepath.Join(s.live, "C--Boats")
	os.MkdirAll(dir, 0o700)
	f := filepath.Join(dir, id+".jsonl")
	row := func(kind, extra, content string) string {
		return `{"type":"` + kind + `","timestamp":"2026-01-02T03:04:05Z","cwd":"C:\\Boats"` + extra + `,"message":{"content":` + content + `}}` + "\n"
	}
	text := row("user", "", `"How deep is the harbour?"`) + row("user", `,"isMeta":true`, `"hidden note"`) + row("user", "", `"<bash-stdout>noise</bash-stdout>"`) +
		row("assistant", "", `[{"type":"tool_use","name":"Read"}]`) + row("assistant", "", `[{"type":"tool_use","name":"Read"}]`) + row("user", "", `[{"type":"tool_result","content":"secret result"}]`) +
		row("assistant", "", `[{"type":"text","text":"Four metres at LOW water."}]`) + `{"type":"ai-title","aiTitle":"Harbour depth"}` + "\n" + `{broken` + "\n"
	os.WriteFile(f, []byte(text), 0o600)
	l, n := s.find("low HARBOUR")
	say(n == 1 && len(l) == 1 && l[0].Title == "Harbour depth" && l[0].Asked == 1 && l[0].Said == 1 && l[0].Folder == `C:\Boats`, "lists a Claude chat")
	_, lines, _ := s.read(id, 0)
	say(len(lines) == 3 && lines[1].Text == "Used Read, 2 times", "shows what was said and leaves out the noise")
	l, _ = s.find("secret")
	say(len(l) == 0, "finds only chats that match")
	made, err := s.pack()
	again, _ := s.pack()
	say(made == 1 && again == 0 && err == nil, "keeps a copy, once")
	os.Remove(f)
	l, _ = s.find("depth")
	say(len(l) == 1 && l[0].Only && l[0].Kept, "still has a chat that Claude Code cleared")
	if len(l) == 1 {
		err = s.restore(l[0])
		back, _ := os.ReadFile(f)
		say(err == nil && string(back) == text, "puts it back exactly as it was")
		say(s.restore(l[0]) != nil, "won't write over a chat")
	}
	os.WriteFile(f, []byte(row("user", "", `"Shorter"`)), 0o600)
	s.pack()
	old, _ := filepath.Glob(filepath.Join(s.keep, "*", id+"-older-*.jsonl.gz"))
	say(len(old) == 1, "puts a fuller copy aside instead of replacing it")
	t0 := time.Now()
	real := chats.load()
	fmt.Fprintf(&b, "claude chats: %d read in %d ms\n", len(real), time.Since(t0).Milliseconds())
	line, err := claudeLine(`C:\x\claude.exe`, "plan", "--resume "+id)
	say(err == nil && strings.HasSuffix(line, "--permission-mode plan --resume "+id), "opens a chat again by its number")
	return b.String()
}
