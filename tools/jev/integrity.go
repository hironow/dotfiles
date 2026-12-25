package main

import (
	"bytes"
	"embed"
	"io/fs"
	"maps"
	"os"
)

// buildSource is what this binary was built from, tests included, so a build
// older than the checkout cannot run an old rule unnoticed.
//
//go:embed *.go go.mod go.sum fake/*.go internal/*/*.go
var buildSource embed.FS

// sourceMatches says whether dir holds exactly the files this binary was built
// from, byte for byte. It finds a stale build; it is not authentication.
func sourceMatches(dir string) bool {
	built, builtErr := sourceFiles(buildSource)
	here, hereErr := sourceFiles(os.DirFS(dir))
	return builtErr == nil && hereErr == nil && maps.EqualFunc(built, here, bytes.Equal)
}

// sourceFiles reads the files the build takes in, by name.
func sourceFiles(dir fs.FS) (map[string][]byte, error) {
	files := map[string][]byte{}
	for _, pattern := range []string{"*.go", "go.mod", "go.sum", "fake/*.go", "internal/*/*.go"} {
		names, err := fs.Glob(dir, pattern)
		if err != nil {
			return nil, err
		}
		for _, name := range names {
			if files[name], err = fs.ReadFile(dir, name); err != nil {
				return nil, err
			}
		}
	}
	return files, nil
}
