module perch

go 1.27.5

replace golang.org/x/sys => github.com/golang/sys v0.30.0

require (
	github.com/Microsoft/go-winio v0.6.2
	github.com/wailsapp/go-webview2 v1.0.23
	golang.org/x/sys v0.27.0
)

require github.com/jchv/go-winloader v0.0.0-20210711035445-715c2860da7e // indirect
