// Package ui holds the pages the apps draw themselves with.
package ui

import (
	_ "embed"
	"encoding/base64"
	"strings"
)

//go:embed f.woff2
var font []byte

//go:embed skimmer.html
var skimmer string

//go:embed perch.html
var perch string

//go:embed xterm.js
var xterm string

//go:embed xterm-fit.js
var xtermFit string

//go:embed xterm.css
var xtermCSS string

//go:embed outline.js
var Outline string

func fill(s string) string {
	return strings.Replace(s, "FONTDATA", base64.StdEncoding.EncodeToString(font), 1)
}
func Skimmer() string { return fill(skimmer) }
func Perch() string {
	return strings.NewReplacer("/*XTERMCSS*/", xtermCSS, "/*XTERM*/", xterm+"\n;"+xtermFit).Replace(fill(perch))
}
