package main

import (
	"bytes"
	"embed"
	"io/fs"
	"maps"
	"os"
)

//go:embed *.go go.mod go.sum cmd/*/*.go fake/*.go port/*.go internal/*/*.go
var buildSource embed.FS

// SourceMatches says whether dir holds exactly the files this binary was
// built from, byte for byte. It finds a stale build; it is not authentication.
func SourceMatches(dir string) bool {
	return maps.EqualFunc(sources(buildSource), sources(os.DirFS(dir)), bytes.Equal)
}

// sources are the files a binary is built from, tests included, so a build
// older than the checkout cannot run an old rule unnoticed. A tree that
// cannot be read has none.
func sources(tree fs.FS) map[string][]byte {
	files := map[string][]byte{}
	for _, pattern := range []string{
		"*.go", "go.mod", "go.sum", "cmd/*/*.go", "fake/*.go", "port/*.go", "internal/*/*.go",
	} {
		names, err := fs.Glob(tree, pattern)
		if err != nil {
			return nil
		}
		for _, name := range names {
			text, err := fs.ReadFile(tree, name)
			if err != nil {
				return nil
			}
			files[name] = text
		}
	}
	return files
}
