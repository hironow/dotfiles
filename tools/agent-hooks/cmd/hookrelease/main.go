// Command hookrelease builds immutable, reproducible agent-hook releases.
package main

import (
	"os"

	"github.com/hironow/dotfiles/tools/agent-hooks/internal/releasestore"
)

func main() {
	os.Exit(releasestore.Run(os.Args[1:], os.Stdout, os.Stderr))
}
