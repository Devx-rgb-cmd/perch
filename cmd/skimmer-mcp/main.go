//go:build !windows

// Skimmer-mcp is Skimmer's AI connector without the browser. Skimmer is a Windows program, so on other
// systems this lists the tools and says so when one is used. Directories use it to read the tool list.
package main

import (
	"os"

	"perch/mcp"
)

func main() { mcp.Serve(os.Stdin, os.Stdout, false) }
