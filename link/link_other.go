//go:build !windows

package link

import (
	"errors"
	"net"
)

// Dial always fails here: Skimmer itself is a Windows program.
func Dial(string, bool) (net.Conn, error) {
	return nil, errors.New("Skimmer only runs on Windows")
}
