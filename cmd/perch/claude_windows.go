package main

import (
	"encoding/base64"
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
	"unsafe"

	"perch/win"

	"golang.org/x/sys/windows"
)

// Perch runs the real Claude Code in a terminal on its own page. Claude Code keeps its own sign-in,
// settings and permission prompts. Perch only starts it, in the folder and mode the person picked.

// term is one program running in a Windows pseudo console.
type term struct {
	con  windows.Handle
	in   *os.File
	proc windows.Handle
	l    sync.Mutex
	shut bool
}

func startTerm(line, dir string, cols, rows int, each func([]byte), over func(code uint32)) (*term, error) {
	var inR, inW, outR, outW windows.Handle
	if err := windows.CreatePipe(&inR, &inW, nil, 0); err != nil {
		return nil, err
	}
	if err := windows.CreatePipe(&outR, &outW, nil, 0); err != nil {
		windows.CloseHandle(inR)
		windows.CloseHandle(inW)
		return nil, err
	}
	t := &term{in: os.NewFile(uintptr(inW), "in")}
	out := os.NewFile(uintptr(outR), "out")
	err := windows.CreatePseudoConsole(size(cols, rows), inR, outW, 0, &t.con)
	windows.CloseHandle(inR)
	windows.CloseHandle(outW)
	if err != nil {
		t.in.Close()
		out.Close()
		return nil, err
	}
	fail := func(err error) (*term, error) {
		go windows.ClosePseudoConsole(t.con)
		t.in.Close()
		out.Close()
		return nil, err
	}
	attrs, err := windows.NewProcThreadAttributeList(1)
	if err != nil {
		return fail(err)
	}
	defer attrs.Delete()
	// This attribute takes the handle itself, not a pointer to it.
	if err := attrs.Update(windows.PROC_THREAD_ATTRIBUTE_PSEUDOCONSOLE, *(*unsafe.Pointer)(unsafe.Pointer(&t.con)), unsafe.Sizeof(t.con)); err != nil {
		return fail(err)
	}
	var si windows.StartupInfoEx
	si.Cb = uint32(unsafe.Sizeof(si))
	si.Flags = windows.STARTF_USESTDHANDLES
	si.ProcThreadAttributeList = attrs.List()
	cl, err := windows.UTF16PtrFromString(line)
	if err != nil {
		return fail(err)
	}
	cd, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return fail(err)
	}
	var pi windows.ProcessInformation
	if err := windows.CreateProcess(nil, cl, nil, nil, false, windows.EXTENDED_STARTUPINFO_PRESENT|windows.CREATE_UNICODE_ENVIRONMENT, nil, cd, &si.StartupInfo, &pi); err != nil {
		return fail(err)
	}
	windows.CloseHandle(pi.Thread)
	t.proc = pi.Process
	read := make(chan int)
	go func() {
		b := make([]byte, 32<<10)
		for {
			n, err := out.Read(b)
			if n > 0 {
				each(append([]byte{}, b[:n]...))
			}
			if err != nil {
				break
			}
		}
		out.Close()
		close(read)
	}()
	go func() {
		windows.WaitForSingleObject(pi.Process, windows.INFINITE)
		var code uint32
		windows.GetExitCodeProcess(pi.Process, &code)
		time.Sleep(150 * time.Millisecond) // let the last words arrive
		t.close()
		<-read
		windows.CloseHandle(pi.Process)
		over(code)
	}()
	return t, nil
}

func size(c, r int) windows.Coord {
	return windows.Coord{X: int16(min(max(c, 20), 500)), Y: int16(min(max(r, 5), 200))}
}
func (t *term) resize(c, r int) {
	t.l.Lock()
	defer t.l.Unlock()
	if !t.shut {
		windows.ResizePseudoConsole(t.con, size(c, r))
	}
}
func (t *term) write(s string) { t.in.WriteString(s) }

// close ends the program and everything it started in this terminal.
func (t *term) close() {
	t.l.Lock()
	defer t.l.Unlock()
	if !t.shut {
		t.shut = true
		windows.ClosePseudoConsole(t.con)
		t.in.Close()
	}
}

// findClaude looks everywhere Claude Code installs itself. The copy inside the Claude app comes last.
func findClaude() string {
	home, _ := os.UserHomeDir()
	loc, roam := os.Getenv("LOCALAPPDATA"), os.Getenv("APPDATA")
	spots := []string{filepath.Join(home, ".local", "bin", "claude.exe")}
	if f, err := exec.LookPath("claude"); err == nil && !strings.Contains(strings.ToLower(f), "windowsapps") {
		spots = append(spots, f) // the one in WindowsApps is the Claude app, not Claude Code
	}
	spots = append(spots,
		filepath.Join(loc, `Microsoft\WinGet\Links\claude.exe`),
		filepath.Join(loc, `Microsoft\WinGet\Packages\Anthropic.ClaudeCode*\claude.exe`),
		filepath.Join(roam, `npm\claude.cmd`),
		filepath.Join(home, `.bun\bin\claude.exe`),
		filepath.Join(roam, `Claude\claude-code\*\claude.exe`),
		filepath.Join(loc, `Claude\claude-code\*\claude.exe`),
		filepath.Join(loc, `Packages\Claude_*\LocalCache\Roaming\Claude\claude-code\*\claude.exe`),
	)
	for _, s := range spots {
		l, _ := filepath.Glob(s)
		sort.Slice(l, func(i, j int) bool { return when(l[i]).After(when(l[j])) })
		if len(l) > 0 {
			return l[0]
		}
	}
	return ""
}
func when(p string) time.Time {
	if i, err := os.Stat(p); err == nil {
		return i.ModTime()
	}
	return time.Time{}
}

type claudePick struct {
	Dir    string   `json:"dir"`
	Mode   string   `json:"mode"`
	Dirs   []string `json:"dirs"`   // folders picked by hand
	NoKeep bool     `json:"noKeep"` // the person doesn't want copies of chats
}

func pickPath() string { return filepath.Join(dataDir(), "claude.json") }
func loadPick() (c claudePick) {
	b, _ := os.ReadFile(pickPath())
	json.Unmarshal(b, &c)
	return
}
func savePick(c claudePick) {
	if testing == "" {
		b, _ := json.Marshal(c)
		os.WriteFile(pickPath(), b, 0o600)
	}
}

// The person's own choice on the page decides which of these is used. Claude Code asks once more
// by itself before it first runs with bypassPermissions.
var modes = map[string]bool{"acceptEdits": true, "auto": true, "plan": true, "bypassPermissions": true}

func claudeInfo() jm {
	c := loadPick()
	var dirs []string
	add := func(d string) {
		if i, err := os.Stat(d); err == nil && i.IsDir() {
			for _, x := range dirs {
				if strings.EqualFold(x, d) {
					return
				}
			}
			dirs = append(dirs, d)
		}
	}
	for _, d := range c.Dirs {
		add(d)
	}
	docs, _ := windows.KnownFolderPath(windows.FOLDERID_Documents, 0)
	add(docs)
	for _, d := range inEach(projectRoots()) {
		add(d)
	}
	home, _ := os.UserHomeDir()
	add(home)
	if c.Dir == "" {
		c.Dir = docs
	}
	return jm{"t": "claude", "found": findClaude() != "", "dirs": dirs, "dir": c.Dir, "mode": c.Mode, "on": running() != nil}
}

var (
	cc  *term
	ccL sync.Mutex
)

func running() *term { ccL.Lock(); defer ccL.Unlock(); return cc }

func q(s string) string { return syscall.EscapeArg(s) }

func claudeLine(exe, mode, more string) (string, error) {
	conf := filepath.Join(dataDir(), "skimmer-for-claude.json")
	if testing != "" {
		conf = filepath.Join(testing, "skimmer-for-claude.json")
	}
	b, _ := json.MarshalIndent(jm{"mcpServers": jm{"skimmer": jm{"command": here("Skimmer.exe"), "args": []string{"--mcp"}}}}, "", "  ")
	if err := os.WriteFile(conf, b, 0o600); err != nil {
		return "", err
	}
	l := q(exe) + " --mcp-config " + q(conf)
	if modes[mode] {
		l += " --permission-mode " + mode
	}
	if more != "" {
		l += " " + more
	}
	if strings.EqualFold(filepath.Ext(exe), ".cmd") {
		l = `cmd.exe /d /s /c "` + l + `"`
	}
	return l, nil
}

func startClaude(dir, mode string, again bool, cols, rows int) {
	if running() != nil {
		return
	}
	exe := findClaude()
	if exe == "" {
		send(claudeInfo())
		return
	}
	if i, err := os.Stat(dir); err != nil || !i.IsDir() {
		send(jm{"t": "say", "s": "That folder isn't there any more. Pick another one."})
		return
	}
	c := loadPick()
	c.Dir, c.Mode = dir, mode
	savePick(c)
	more := ""
	if again {
		more = "--continue"
	}
	l, err := claudeLine(exe, mode, more)
	if err == nil {
		err = runInPage(l, dir, cols, rows)
	}
	if err != nil {
		send(jm{"t": "say", "s": "Claude Code didn't start: " + err.Error()})
	}
}

// installClaude runs Anthropic's own installer, where the person can watch it.
func installClaude(cols, rows int) {
	home, _ := os.UserHomeDir()
	if err := runInPage(`powershell.exe -NoProfile -Command "irm https://claude.ai/install.ps1 | iex"`, home, cols, rows); err != nil {
		send(jm{"t": "say", "s": "The installer didn't start: " + err.Error()})
	}
}

func runInPage(line, dir string, cols, rows int) error {
	ccL.Lock()
	defer ccL.Unlock()
	if cc != nil {
		return errors.New("something is already running here")
	}
	t, err := startTerm(line, dir, cols, rows, func(b []byte) {
		send(jm{"t": "out", "b": base64.StdEncoding.EncodeToString(b)})
	}, func(code uint32) {
		ccL.Lock()
		cc = nil
		ccL.Unlock()
		send(jm{"t": "ended", "code": code})
		send(claudeInfo())
	})
	if err != nil {
		return err
	}
	cc = t
	send(jm{"t": "began"})
	return nil
}

var (
	shell32      = windows.NewLazySystemDLL("shell32.dll")
	browseFolder = shell32.NewProc("SHBrowseForFolderW")
	pathFromID   = shell32.NewProc("SHGetPathFromIDListW")
)

// chooseFolder shows the Windows folder picker. It runs on the window's thread.
func chooseFolder() {
	title, _ := windows.UTF16PtrFromString("Pick the folder Claude Code should work in")
	name := make([]uint16, windows.MAX_PATH)
	info := struct {
		owner, root uintptr
		name, title *uint16
		flags       uint32
		fn, param   uintptr
		image       int32
	}{owner: uintptr(p.w.H), name: &name[0], title: title, flags: 0x1 | 0x40}
	id, _, _ := browseFolder.Call(uintptr(unsafe.Pointer(&info)))
	if id == 0 {
		return
	}
	defer windows.CoTaskMemFree(*(*unsafe.Pointer)(unsafe.Pointer(&id)))
	path := make([]uint16, windows.MAX_PATH)
	if ok, _, _ := pathFromID.Call(id, uintptr(unsafe.Pointer(&path[0]))); ok == 0 {
		return
	}
	d := windows.UTF16ToString(path)
	c := loadPick()
	c.Dir = d
	l := []string{d}
	for _, x := range c.Dirs {
		if !strings.EqualFold(x, d) && len(l) < 6 {
			l = append(l, x)
		}
	}
	c.Dirs = l
	savePick(c)
	go func() { send(claudeInfo()) }()
}

func openLink(s string) {
	if strings.HasPrefix(s, "https://") || strings.HasPrefix(s, "http://") {
		win.Open(s, "")
	}
}
