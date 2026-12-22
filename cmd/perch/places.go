package main

import (
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

// Perch looks for games and projects in the folders people usually keep them in.

func existing(l []string) (out []string) {
	seen := map[string]bool{}
	for _, d := range l {
		if i, err := os.Stat(d); err == nil && i.IsDir() && !seen[strings.ToLower(d)] {
			seen[strings.ToLower(d)] = true
			out = append(out, d)
		}
	}
	return
}

func gameRoots() []string {
	home, _ := os.UserHomeDir()
	return existing([]string{`C:\Games`, `D:\Games`, `E:\Games`, filepath.Join(home, "Games")})
}

func projectRoots() []string {
	home, _ := os.UserHomeDir()
	docs, _ := windows.KnownFolderPath(windows.FOLDERID_Documents, 0)
	l := gameRoots()
	for _, n := range []string{"Projects", `source\repos`, "repos", "dev", "code", "src", "GitHub"} {
		l = append(l, filepath.Join(home, n))
	}
	return existing(append(l, filepath.Join(docs, "GitHub"), filepath.Join(docs, "Projects")))
}

// inEach lists the folders directly inside some others, without tools and archives.
func inEach(roots []string) (out []string) {
	for _, r := range roots {
		l, _ := os.ReadDir(r)
		for _, d := range l {
			if d.IsDir() && d.Name() != "tools" && d.Name()[0] != '.' && !strings.Contains(d.Name(), "archive") && len(out) < 80 {
				out = append(out, filepath.Join(r, d.Name()))
			}
		}
	}
	return
}
