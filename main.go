// Command pluck installs versioned agent packages from a git marketplace
// into a repo, rendered for each declared AI coding harness.
package main

import (
	"os"

	"github.com/adamsaul314/pluck/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:], os.Stdout, os.Stderr))
}
