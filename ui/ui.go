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

//go:embed reader.js
var Reader string

//go:embed look.js
var lookJS string

//go:embed look.css
var lookCSS string

// fill puts the shared parts into a page. look is the person's saved look as JSON, or null.
func fill(s, look string) string {
	look = strings.ReplaceAll(look, "/", `\/`) // so that no words in it can match a marker below
	s = strings.NewReplacer("/*LOOKCSS*/", lookCSS, "/*LOOKJS*/", strings.Replace(lookJS, "/*LOOK*/null", look, 1)).Replace(s)
	return strings.Replace(s, "FONTDATA", base64.StdEncoding.EncodeToString(font), 1)
}
func Skimmer(look string) string { return fill(skimmer, look) }
func Perch(look string) string {
	return strings.NewReplacer("/*XTERMCSS*/", xtermCSS, "/*XTERM*/", xterm+"\n;"+xtermFit).Replace(fill(perch, look))
}
