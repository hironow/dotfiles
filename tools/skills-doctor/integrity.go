package main

import (
	"bytes"
	"embed"
	"io/fs"
	"os"
	"path/filepath"
)

// sourcePatterns are the files the binary is built from, tests included, so a
// stale build cannot run a changed rule or incident record unnoticed.
var sourcePatterns = []string{"*.go", "go.mod", "go.sum", "fake/*.go", "internal/skills/*.go", "internal/skills/incidents/*.json", "internal/host/*.go"}

//go:embed *.go go.mod go.sum fake/*.go internal/skills/*.go internal/skills/incidents/*.json internal/host/*.go
var buildSource embed.FS

// SourceMatches says whether dir holds exactly the files this binary was built
// from, byte for byte. It detects a stale build; it is not authentication.
func SourceMatches(dir string) bool {
	var embedded []string
	names := map[string]bool{}
	for _, pattern := range sourcePatterns {
		matches, err := fs.Glob(buildSource, pattern)
		if err != nil {
			return false
		}
		embedded = append(embedded, matches...)
		current, err := filepath.Glob(filepath.Join(dir, filepath.FromSlash(pattern)))
		if err != nil {
			return false
		}
		for _, name := range current {
			relative, err := filepath.Rel(dir, name)
			if err != nil {
				return false
			}
			names[filepath.ToSlash(relative)] = true
		}
	}
	if len(names) != len(embedded) {
		return false
	}
	for _, name := range embedded {
		if !names[name] {
			return false
		}
		expected, err := buildSource.ReadFile(name)
		if err != nil {
			return false
		}
		actual, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name))) //nolint:gosec // G304: a source file under the directory the operator passed.
		if err != nil || !bytes.Equal(actual, expected) {
			return false
		}
	}
	return true
}
