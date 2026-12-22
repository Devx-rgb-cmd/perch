package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

// Perch lists and changes plugins through Claude Code's own "claude plugin" command, so Claude Code's
// own checks always apply. A mod is a plugin that changes Claude Code itself.

type Plugin struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	About   string   `json:"about"`
	Version string   `json:"version"`
	From    string   `json:"from"` // account, builtin, local or a marketplace
	Scope   string   `json:"scope"`
	On      bool     `json:"on"`
	Mod     bool     `json:"mod"`
	Parts   []string `json:"parts"`
}

type Offer struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	About   string `json:"about"`
	Market  string `json:"market"`
	Version string `json:"version"`
	Link    string `json:"link"`
	N       int    `json:"n"`
	Have    string `json:"have"` // "yes", or "name" when another plugin has the same name
	low     string
}

var (
	mine   []Plugin
	offers []Offer
	plugL  sync.Mutex
	plugOp sync.Mutex // one change at a time
)

func claudeHome() string {
	if d := os.Getenv("CLAUDE_CONFIG_DIR"); d != "" {
		return d
	}
	h, _ := os.UserHomeDir()
	return filepath.Join(h, ".claude")
}

func claudeRun(wait time.Duration, args ...string) ([]byte, error) {
	exe := findClaude()
	if exe == "" {
		return nil, errors.New("Claude Code isn't installed")
	}
	ctx, stop := context.WithTimeout(context.Background(), wait)
	defer stop()
	c := exec.CommandContext(ctx, exe, args...)
	c.Dir, _ = os.UserHomeDir()
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	var out bytes.Buffer
	c.Stdout = &out
	err := c.Run()
	if ctx.Err() != nil {
		err = errors.New("Claude Code took too long to answer")
	}
	return out.Bytes(), err
}

func clip(s string, n int) string {
	r := []rune(strings.Join(strings.Fields(s), " "))
	if len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return string(r)
}

func loadPlugins() error {
	b, err := claudeRun(time.Minute, "plugin", "list", "--json", "--available")
	if err != nil {
		return err
	}
	var m struct {
		Installed []struct {
			ID, Version, Scope, InstallPath, DisplayName, Summary string
			Enabled                                               bool
		}
		Available []struct {
			PluginID, Name, Description, MarketplaceName, Version string
			InstallCount                                          int
			Source                                                json.RawMessage
		}
	}
	if err := json.Unmarshal(b, &m); err != nil {
		return errors.New("Claude Code's plugin list couldn't be read")
	}
	var ps []Plugin
	ids, names := map[string]bool{}, map[string]bool{}
	for _, x := range m.Installed {
		name, from, _ := strings.Cut(x.ID, "@")
		ids[x.ID], names[name] = true, true
		p := Plugin{ID: x.ID, Name: name, About: x.Summary, Version: x.Version, From: from, Scope: x.Scope, On: x.Enabled}
		if p.Version == "unknown" {
			p.Version = ""
		}
		switch from {
		case "synced":
			p.From = "account"
		case "builtin":
			p.Mod = true
		}
		if x.InstallPath != "" {
			inside(&p, x.InstallPath)
		}
		if x.DisplayName != "" {
			p.Name = x.DisplayName
		}
		ps = append(ps, p)
	}
	dev, _ := filepath.Glob(filepath.Join(claudeHome(), "dev-mods", "*", "*", ".claude-plugin", "plugin.json"))
	for _, f := range dev {
		root := filepath.Dir(filepath.Dir(f))
		p := Plugin{ID: root, Name: filepath.Base(root), From: "local", On: true}
		inside(&p, root)
		p.Mod = true
		ps = append(ps, p)
	}
	sort.SliceStable(ps, func(i, j int) bool { return strings.ToLower(ps[i].Name) < strings.ToLower(ps[j].Name) })
	var os []Offer
	for _, x := range m.Available {
		o := Offer{ID: x.PluginID, Name: x.Name, About: clip(x.Description, 260), Market: x.MarketplaceName, Version: x.Version, N: x.InstallCount}
		var s struct{ URL string }
		if json.Unmarshal(x.Source, &s) == nil && strings.HasPrefix(s.URL, "https://") {
			o.Link = strings.TrimSuffix(s.URL, ".git")
		}
		if ids[o.ID] {
			o.Have = "yes"
		} else if names[o.Name] {
			o.Have = "name"
		}
		o.low = strings.ToLower(o.Name + " " + x.Description)
		os = append(os, o)
	}
	plugL.Lock()
	mine, offers = ps, os
	plugL.Unlock()
	return nil
}

// inside looks in a plugin's folder for what it says about itself and what it adds.
func inside(p *Plugin, root string) {
	var j struct{ Description string }
	b, _ := os.ReadFile(filepath.Join(root, ".claude-plugin", "plugin.json"))
	json.Unmarshal(b, &j)
	if j.Description != "" {
		p.About = clip(j.Description, 260)
	}
	count := func(pat, one, many string) {
		l, _ := filepath.Glob(filepath.Join(root, pat))
		if n := len(l); n == 1 {
			p.Parts = append(p.Parts, "1 "+one)
		} else if n > 1 {
			p.Parts = append(p.Parts, big(n)+" "+many)
		}
	}
	count(`skills\*\SKILL.md`, "skill", "skills")
	count(`commands\*.md`, "command", "commands")
	count(`agents\*.md`, "agent", "agents")
	if b, err := os.ReadFile(filepath.Join(root, "hooks", "hooks.json")); err == nil {
		var h struct{ Modules []json.RawMessage }
		json.Unmarshal(b, &h)
		if len(h.Modules) > 0 {
			p.Mod = true
		} else {
			p.Parts = append(p.Parts, "hooks")
		}
	}
	if _, err := os.Stat(filepath.Join(root, ".mcp.json")); err == nil {
		p.Parts = append(p.Parts, "a connection")
	}
}
func big(n int) string { b, _ := json.Marshal(n); return string(b) }

const pageOf = 30

// searchOffers finds plugins with every word in them. Name matches come first, then the most installed.
func searchOffers(words, market string, from int) ([]Offer, int) {
	plugL.Lock()
	defer plugL.Unlock()
	q := strings.ToLower(strings.TrimSpace(words))
	ws := strings.Fields(q)
	type hit struct {
		o Offer
		s int
	}
	var hits []hit
next:
	for _, o := range offers {
		if market != "" && o.Market != market {
			continue
		}
		name, s := strings.ToLower(o.Name), 0
		for _, w := range ws {
			if !strings.Contains(o.low, w) {
				continue next
			}
			if strings.Contains(name, w) {
				s++
			}
		}
		if q != "" && (name == q || name == strings.ReplaceAll(q, " ", "-")) {
			s += 100
		}
		hits = append(hits, hit{o, s})
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].s != hits[j].s {
			return hits[i].s > hits[j].s
		}
		return hits[i].o.N > hits[j].o.N
	})
	out := []Offer{}
	for i := max(from, 0); i < len(hits) && len(out) < pageOf; i++ {
		out = append(out, hits[i].o)
	}
	return out, len(hits)
}

func plugins() {
	if err := loadPlugins(); err != nil {
		send(jm{"t": "plugins", "err": err.Error()})
		return
	}
	plugL.Lock()
	l, n := mine, len(offers)
	plugL.Unlock()
	send(jm{"t": "plugins", "list": l, "offers": n})
}

func sendOffers(words, market string, from int) {
	l, n := searchOffers(words, market, from)
	send(jm{"t": "offers", "q": words, "market": market, "from": from, "list": l, "n": n})
}

// changePlugin does one thing to one plugin. The name has to be one Claude Code listed itself.
// It never says yes for the person: a plugin that wants to run a command to install is refused by Claude Code.
func changePlugin(op, id string) error {
	plugOp.Lock()
	defer plugOp.Unlock()
	known, scope := false, ""
	plugL.Lock()
	if op == "install" {
		for _, o := range offers {
			known = known || o.ID == id
		}
	} else {
		for _, p := range mine {
			if p.ID == id && p.From != "local" {
				known, scope = true, p.Scope
			}
		}
	}
	plugL.Unlock()
	if !known {
		return errors.New("that plugin isn't in the list any more")
	}
	args := []string{"plugin", op, id, "--json"}
	switch op {
	case "enable", "disable":
	case "install":
		args = append(args, "--scope", "user")
	case "uninstall":
		if scope != "" {
			args = append(args, "--scope", scope)
		}
	default:
		return errors.New("Perch doesn't know how to do that")
	}
	b, err := claudeRun(3*time.Minute, args...)
	var r struct{ Outcome, Message string }
	for _, l := range bytes.Split(b, []byte("\n")) {
		if bytes.HasPrefix(l, []byte("{")) {
			json.Unmarshal(l, &r)
		}
	}
	if r.Outcome == "ok" {
		return nil
	}
	if r.Message != "" {
		return errors.New(r.Message)
	}
	if err == nil {
		err = errors.New("Claude Code didn't say whether it worked")
	}
	return err
}
