// Package look keeps how each app looks: colours, font, background and the rest. The page decides what the
// settings mean. This only stores them, and the background picture, next to the person's other settings.
package look

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

var (
	Dir   string // where settings are kept
	l     sync.Mutex
	known = map[string]string{} // what each page was last given
)

func file(app string) string    { return filepath.Join(Dir, "look-"+app+".json") }
func picture(app string) string { return filepath.Join(Dir, "look-"+app+".picture") }

// tidy checks that s is a small JSON object and rewrites it so that it's safe inside a page's script.
func tidy(s string) (string, error) {
	var m map[string]any
	if len(s) > 32<<10 || json.Unmarshal([]byte(s), &m) != nil || m == nil {
		return "", errors.New("that isn't a look")
	}
	b, err := json.Marshal(m)
	return string(b), err
}

func read(app string) string {
	b, _ := os.ReadFile(file(app))
	if s, err := tidy(string(b)); err == nil {
		return s
	}
	return "null"
}

// Load gives the saved look as JSON, or null.
func Load(app string) string {
	l.Lock()
	defer l.Unlock()
	known[app] = read(app)
	return known[app]
}

func Save(app, s string) error {
	s, err := tidy(s)
	if err != nil {
		return err
	}
	l.Lock()
	defer l.Unlock()
	known[app] = s
	return os.WriteFile(file(app), []byte(s), 0o600)
}

// Size is the text size the person picked, where 1 is normal.
func Size(app string) float64 {
	var m struct{ Size float64 }
	json.Unmarshal([]byte(Load(app)), &m)
	if m.Size < 70 || m.Size > 160 {
		return 1
	}
	return m.Size / 100
}

// Watch runs fn when another program changes the look.
func Watch(app string, fn func(string)) {
	for range time.Tick(2 * time.Second) {
		l.Lock()
		s := read(app)
		changed := s != known[app]
		known[app] = s
		l.Unlock()
		if changed {
			fn(s)
		}
	}
}

// Copy gives one app's look to another.
func Copy(from, to string) error {
	if b, err := os.ReadFile(picture(from)); err == nil {
		if err := os.WriteFile(picture(to), b, 0o600); err != nil {
			return err
		}
	}
	s := Load(from)
	if s == "null" {
		s = "{}"
	}
	s, err := tidy(s)
	if err != nil {
		return err
	}
	return os.WriteFile(file(to), []byte(s), 0o600) // not Save, so that Watch notices when both apps share a process in tests
}

// Picture is the background picture as a data address, or nothing.
func Picture(app string) string {
	b, err := os.ReadFile(picture(app))
	if err != nil {
		return ""
	}
	t := http.DetectContentType(b)
	if !strings.HasPrefix(t, "image/") {
		return ""
	}
	return "data:" + t + ";base64," + base64.StdEncoding.EncodeToString(b)
}

// SetPicture keeps a copy of a picture, made smaller if it's bigger than a screen needs.
func SetPicture(app, path string) error {
	i, err := os.Stat(path)
	if err != nil {
		return err
	}
	if i.Size() > 60<<20 {
		return errors.New("that picture is over 60 MB")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if t := http.DetectContentType(b); !strings.HasPrefix(t, "image/") {
		return errors.New("that isn't a picture Perch can show. Try a JPG, PNG or WebP")
	}
	if c, _, err := image.DecodeConfig(bytes.NewReader(b)); err == nil {
		if c.Width*c.Height > 120_000_000 {
			return errors.New("that picture has too many pixels")
		}
		if c.Width > 2560 || c.Height > 2560 || len(b) > 4<<20 {
			im, _, err := image.Decode(bytes.NewReader(b))
			if err != nil {
				return err
			}
			var o bytes.Buffer
			if err := jpeg.Encode(&o, fit(im, 2560), &jpeg.Options{Quality: 88}); err != nil {
				return err
			}
			b = o.Bytes()
		}
	} else if len(b) > 8<<20 {
		return errors.New("that picture is too big. Try a JPG or PNG")
	}
	return os.WriteFile(picture(app), b, 0o600)
}

func fit(im image.Image, most int) image.Image {
	r := im.Bounds()
	w, h := r.Dx(), r.Dy()
	if big := max(w, h); big > most {
		w, h = max(1, w*most/big), max(1, h*most/big)
	}
	o := image.NewRGBA(image.Rect(0, 0, w, h))
	const n = 2 // average four points for each new one
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var R, G, B uint32
			for k := 0; k < n*n; k++ {
				cr, cg, cb, _ := im.At(r.Min.X+(x*n+k%n)*r.Dx()/(w*n), r.Min.Y+(y*n+k/n)*r.Dy()/(h*n)).RGBA()
				R, G, B = R+cr, G+cg, B+cb
			}
			o.SetRGBA(x, y, color.RGBA{uint8(R / (n * n) >> 8), uint8(G / (n * n) >> 8), uint8(B / (n * n) >> 8), 255})
		}
	}
	return o
}
