// Command h3sim is the zero-dependency headless Heroes III Quick-Battle
// simulator CLI (Go port of tools/vcmi_quickbattle/cli.py).
package main

import (
	"os"

	"github.com/nickhuang99/gohe/internal/battlesim/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:], os.Stdout, os.Stderr))
}
