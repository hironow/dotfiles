package main

import (
	"cmp"
	"errors"
	"os"
	"path/filepath"
	"slices"
)

// testHookBeforeOpen runs between making sure the releases directory is
// there and locking it, so a test can remove it in that window.
var testHookBeforeOpen = func() {}

// deepestFirst orders directories of one path so that each comes before
// its parent, each once.
func deepestFirst(dirs []string) []string {
	slices.SortFunc(dirs, func(a, b string) int { return cmp.Compare(len(b), len(a)) })
	return slices.Compact(dirs)
}

func removeEmptyDirectories(paths []string) {
	for _, path := range paths {
		_ = os.Remove(path)
	}
}

// makeReleaseParents records only directories this build created.
func makeReleaseParents(dir string) ([]string, error) {
	err := os.Mkdir(dir, 0o755)
	if err == nil {
		return []string{dir}, nil
	}
	if errors.Is(err, os.ErrExist) {
		return nil, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	parents, err := makeReleaseParents(filepath.Dir(dir))
	if err != nil {
		return nil, err
	}
	if err := os.Mkdir(dir, 0o755); err == nil {
		return append([]string{dir}, parents...), nil
	} else if !errors.Is(err, os.ErrExist) {
		removeEmptyDirectories(parents)
		return nil, err
	}
	return parents, nil
}
