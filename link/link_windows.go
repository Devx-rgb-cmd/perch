// Package link is how programs on this computer talk to Skimmer.
package link

import (
	"net"
	"os/exec"
	"os/user"
	"time"

	"github.com/Microsoft/go-winio"
)

type Cmd struct {
	Who    string `json:"who,omitempty"`
	Op     string `json:"op"`
	Tab    int    `json:"tab,omitempty"`
	URL    string `json:"url,omitempty"`
	Item   int    `json:"item,omitempty"`
	Text   string `json:"text,omitempty"`
	Enter  bool   `json:"enter,omitempty"`
	From   int    `json:"from,omitempty"`
	Find   string `json:"find,omitempty"`
	Images bool   `json:"images,omitempty"`
	Way    string `json:"way,omitempty"`
}
type Reply struct {
	Text  string `json:"text,omitempty"`
	Image string `json:"image,omitempty"`
	Err   string `json:"err,omitempty"`
}

func Pipe(test bool) string {
	n := `\\.\pipe\skimmer`
	if u, err := user.Current(); err == nil {
		n += "-" + u.Uid
	}
	if test {
		n += "-test"
	}
	return n
}

// Dial connects to Skimmer, starting it if it isn't open.
func Dial(exe string, test bool) (net.Conn, error) {
	d := 400 * time.Millisecond
	c, err := winio.DialPipe(Pipe(test), &d)
	if err == nil || test {
		return c, err
	}
	if err := exec.Command(exe).Start(); err != nil {
		return nil, err
	}
	for i := 0; i < 40; i++ {
		time.Sleep(250 * time.Millisecond)
		if c, err = winio.DialPipe(Pipe(false), &d); err == nil {
			time.Sleep(600 * time.Millisecond)
			return c, nil
		}
	}
	return nil, err
}
