package main

import (
	"bytes"
	"encoding/base64"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	_ "image/png"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/windows"
)

// The gallery shows screenshots already on this computer. It reads them where they are and changes nothing.

type Shot struct {
	ID   int       `json:"id"`
	Name string    `json:"name"`
	From string    `json:"from"`
	At   time.Time `json:"at"`
	path string
}

const maxShots = 600

var (
	shots   = map[int]Shot{}
	shotIDs = map[string]int{} // a picture keeps its number while Perch is open
	thumbs  = map[string]string{}
	shotL   sync.Mutex
	drawing = make(chan struct{}, 3) // pictures being shrunk at once
)

func isPicture(p string) bool {
	switch strings.ToLower(filepath.Ext(p)) {
	case ".png", ".jpg", ".jpeg":
		return true
	}
	return false
}

func findShots() []Shot {
	var l []Shot
	seen := map[string]bool{}
	take := func(from, root string) {
		filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() {
				switch d.Name() {
				case "node_modules", ".git", "bundled-skills":
					return filepath.SkipDir
				}
				return nil
			}
			if !isPicture(p) || seen[strings.ToLower(p)] {
				return nil
			}
			i, err := d.Info()
			if err != nil || i.Size() < 4<<10 { // smaller ones are icons
				return nil
			}
			seen[strings.ToLower(p)] = true
			l = append(l, Shot{Name: d.Name(), From: from, At: i.ModTime(), path: p})
			return nil
		})
	}
	if d, err := windows.KnownFolderPath(windows.FOLDERID_Screenshots, 0); err == nil {
		take("Your screenshots", d)
	}
	take("AI in Skimmer", filepath.Join(dataDir(), "shots"))
	take("Claude's work", filepath.Join(os.TempDir(), "claude"))
	take("Perch tests", here("test"))
	for _, root := range inEach(projectRoots()) {
		name := nice(filepath.Base(root))
		for _, s := range []string{"Screenshots", "Shots"} { // Saved can be a link to another folder, which the walk below won't follow
			take(name, filepath.Join(root, "Saved", s))
		}
		filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil || !d.IsDir() {
				return nil
			}
			switch strings.ToLower(d.Name()) {
			case "screenshots", "shots":
				take(name, p)
				return filepath.SkipDir
			case "node_modules", ".git", "content", "intermediate", "deriveddatacache", "binaries", "venv", ".venv", "target":
				return filepath.SkipDir
			}
			if r, _ := filepath.Rel(root, p); strings.Count(r, `\`) >= 3 {
				return filepath.SkipDir
			}
			return nil
		})
	}
	sort.Slice(l, func(i, j int) bool { return l[i].At.After(l[j].At) })
	l = l[:min(len(l), maxShots)]
	shotL.Lock()
	defer shotL.Unlock()
	for i := range l {
		id := shotIDs[l[i].path]
		if id == 0 {
			id = len(shotIDs) + 1
			shotIDs[l[i].path] = id
		}
		l[i].ID = id
		shots[id] = l[i]
	}
	return l
}

func shotAt(id int) (Shot, bool) {
	shotL.Lock()
	defer shotL.Unlock()
	s, ok := shots[id]
	return s, ok
}

func thumb(s Shot) string {
	key := s.path + s.At.String()
	shotL.Lock()
	t, ok := thumbs[key]
	shotL.Unlock()
	if ok {
		return t
	}
	drawing <- struct{}{}
	defer func() { <-drawing }()
	t, err := shrink(s.path, 420)
	if err != nil {
		return ""
	}
	shotL.Lock()
	thumbs[key] = t
	shotL.Unlock()
	return t
}

func shrink(path string, w int) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	c, _, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil {
		return "", err
	}
	if c.Width < 1 || c.Height < 1 || c.Width*c.Height > 60_000_000 {
		return "", errors.New("too big to shrink")
	}
	im, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return "", err
	}
	r := im.Bounds()
	w = min(w, r.Dx())
	h := max(1, r.Dy()*w/r.Dx())
	if h > 1200 { // a very long page only needs its top
		h = 1200
	}
	o := image.NewRGBA(image.Rect(0, 0, w, h))
	const n = 3 // average nine points for each new one
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var R, G, B uint32
			for k := 0; k < n*n; k++ {
				cr, cg, cb, a := im.At(r.Min.X+(x*n+k%n)*r.Dx()/(w*n), min(r.Min.Y+(y*n+k/n)*r.Dx()/(w*n), r.Max.Y-1)).RGBA()
				white := 0xffff - a // see-through parts show as white
				R, G, B = R+cr+white, G+cg+white, B+cb+white
			}
			o.SetRGBA(x, y, color.RGBA{uint8(R / (n * n) >> 8), uint8(G / (n * n) >> 8), uint8(B / (n * n) >> 8), 255})
		}
	}
	var out bytes.Buffer
	if err := jpeg.Encode(&out, o, &jpeg.Options{Quality: 78}); err != nil {
		return "", err
	}
	return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(out.Bytes()), nil
}

func fullShot(s Shot) string {
	i, err := os.Stat(s.path)
	if err != nil || i.Size() > 40<<20 {
		return ""
	}
	b, err := os.ReadFile(s.path)
	if err != nil {
		return ""
	}
	return "data:" + http.DetectContentType(b) + ";base64," + base64.StdEncoding.EncodeToString(b)
}
