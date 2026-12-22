package main

import (
	"encoding/json"
	"errors"
	"html"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Bookmarks can come from another browser on this computer, or from the file every browser can export.

type source struct {
	Name string `json:"name"`
	N    int    `json:"n"`
	path string
}

func sources(local, roam string) []source {
	var out []source
	for _, b := range []struct{ name, dir string }{
		{"Chrome", filepath.Join(local, `Google\Chrome\User Data`)},
		{"Edge", filepath.Join(local, `Microsoft\Edge\User Data`)},
		{"Brave", filepath.Join(local, `BraveSoftware\Brave-Browser\User Data`)},
		{"Vivaldi", filepath.Join(local, `Vivaldi\User Data`)},
		{"Chromium", filepath.Join(local, `Chromium\User Data`)},
		{"Opera", filepath.Join(roam, `Opera Software\Opera Stable`)},
		{"Opera GX", filepath.Join(roam, `Opera Software\Opera GX Stable`)},
	} {
		l, _ := filepath.Glob(filepath.Join(b.dir, "Bookmarks"))
		more, _ := filepath.Glob(filepath.Join(b.dir, "*", "Bookmarks"))
		for _, f := range append(l, more...) {
			m, err := readMarks(f)
			if err != nil || len(m) == 0 {
				continue
			}
			n := b.name
			if p := filepath.Base(filepath.Dir(f)); p != "Default" && filepath.Dir(f) != b.dir {
				n += " (" + p + ")"
			}
			out = append(out, source{n, len(m), f})
		}
	}
	return out
}

func readMarks(path string) ([]Mark, error) {
	if i, err := os.Stat(path); err != nil {
		return nil, err
	} else if i.Size() > 64<<20 {
		return nil, errors.New("that file is too big to be bookmarks")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if strings.HasPrefix(strings.TrimSpace(string(b[:min(len(b), 200)])), "{") {
		return chromiumMarks(b)
	}
	return exportedMarks(string(b)), nil
}

func good(u string) bool {
	return strings.HasPrefix(u, "https://") || strings.HasPrefix(u, "http://")
}

func chromiumMarks(b []byte) ([]Mark, error) {
	type node struct {
		Type, Name, URL string
		Children        []json.RawMessage
	}
	var file struct{ Roots map[string]json.RawMessage }
	if err := json.Unmarshal(b, &file); err != nil {
		return nil, errors.New("that isn't a bookmarks file")
	}
	var out []Mark
	var walk func(json.RawMessage, string, int)
	walk = func(r json.RawMessage, folder string, deep int) {
		var n node
		if json.Unmarshal(r, &n) != nil || deep > 50 {
			return
		}
		if n.Type == "url" && good(n.URL) {
			out = append(out, Mark{URL: n.URL, Title: n.Name, Folder: folder})
		}
		if deep > 0 && n.Type == "folder" { // the top ones are the browser's own, such as Bookmarks bar
			folder = n.Name
		}
		for _, c := range n.Children {
			walk(c, folder, deep+1)
		}
	}
	for _, k := range []string{"bookmark_bar", "other", "synced"} {
		walk(file.Roots[k], "", 0)
	}
	return out, nil
}

var (
	exported = regexp.MustCompile(`(?is)<h3[^>]*>(.*?)</h3>|<a\s[^>]*?href="([^"]*)"[^>]*>(.*?)</a>|<(/?)dl\b`)
	anyTag   = regexp.MustCompile(`<[^>]*>`)
)

// exportedMarks reads the web page that Firefox, Safari, Chrome and the rest export bookmarks to.
func exportedMarks(s string) []Mark {
	var out []Mark
	var in []string
	next := ""
	text := func(s string) string { return strings.TrimSpace(html.UnescapeString(anyTag.ReplaceAllString(s, ""))) }
	for _, m := range exported.FindAllStringSubmatchIndex(s, -1) {
		part := func(i int) string {
			if m[2*i] < 0 {
				return ""
			}
			return s[m[2*i]:m[2*i+1]]
		}
		switch {
		case m[2] >= 0:
			next = text(part(1))
		case m[4] >= 0:
			if u := html.UnescapeString(part(2)); good(u) {
				f := ""
				if len(in) > 0 {
					f = in[len(in)-1]
				}
				out = append(out, Mark{URL: u, Title: text(part(3)), Folder: f})
			}
		case part(4) == "/":
			if len(in) > 0 {
				in = in[:len(in)-1]
			}
		default:
			in, next = append(in, next), ""
		}
	}
	return out
}

// addMarks saves the ones you don't have yet.
func (s *Store) addMarks(l []Mark) (n int) {
	s.edit(func() {
		have := map[string]bool{}
		for _, m := range s.Marks {
			have[m.URL] = true
		}
		for _, m := range l {
			if !have[m.URL] {
				have[m.URL] = true
				if m.Title == "" {
					m.Title = hostOf(m.URL)
				}
				s.Marks = append(s.Marks, m)
				n++
			}
		}
	})
	return
}

func (s *Store) marked(u string) bool {
	for _, m := range s.Marks {
		if m.URL == u {
			return true
		}
	}
	return false
}

// saved lists bookmarks with every word in them, a page at a time.
func (s *Store) saved(words string, from int) ([]Mark, int) {
	ws := strings.Fields(strings.ToLower(words))
	s.l.Lock()
	defer s.l.Unlock()
	out, n := []Mark{}, 0
next:
	for _, m := range s.Marks {
		low := strings.ToLower(m.Title + " " + m.URL + " " + m.Folder)
		for _, w := range ws {
			if !strings.Contains(low, w) {
				continue next
			}
		}
		if n >= from && len(out) < pageOf {
			out = append(out, m)
		}
		n++
	}
	return out, n
}

// pickFile shows the Windows file picker. It runs on the window's thread.
func pickFile(owner windows.HWND) string {
	file := make([]uint16, 2048)
	filter := utf16.Encode([]rune("Bookmarks exported from a browser\x00*.html;*.htm;*.json\x00All files\x00*.*\x00\x00"))
	title, _ := windows.UTF16PtrFromString("Pick a bookmarks file")
	o := struct {
		size                uint32
		owner, inst         uintptr
		filter, custom      *uint16
		nCustom, index      uint32
		file                *uint16
		nFile               uint32
		name                *uint16
		nName               uint32
		dir, title          *uint16
		flags               uint32
		offset, ext         uint16
		defExt              *uint16
		data, hook          uintptr
		template            *uint16
		reserved            uintptr
		reserved2, flagsExt uint32
	}{owner: uintptr(owner), filter: &filter[0], index: 1, file: &file[0], nFile: uint32(len(file)), title: title, flags: 0x1000 | 0x800 | 0x4 | 0x8}
	o.size = uint32(unsafe.Sizeof(o))
	if ok, _, _ := windows.NewLazySystemDLL("comdlg32.dll").NewProc("GetOpenFileNameW").Call(uintptr(unsafe.Pointer(&o))); ok == 0 {
		return ""
	}
	return windows.UTF16ToString(file)
}
