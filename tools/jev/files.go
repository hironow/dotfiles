package main

import (
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strconv"

	"github.com/hironow/dotfiles/tools/jev/internal/piagent"
)

// files is the real file system.
type files struct{}

func (files) IsFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func (files) Read(path string) (string, error) {
	data, err := os.ReadFile(path)
	return string(data), err
}

// Write replaces a file in one step: a temporary file in the same directory,
// then a rename. A reader never sees half a file, and a run that dies in the
// middle leaves the old contents.
func (files) Write(path, contents string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	temporary, err := os.CreateTemp(dir, "."+filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	name := temporary.Name()
	defer os.Remove(name)
	if _, err := temporary.WriteString(contents); err != nil {
		temporary.Close()
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}

// Append adds one piece of text in a single write, so that two writers never
// tear each other's lines.
func (files) Append(path, text string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer file.Close()
	_, err = file.WriteString(text)
	return err
}

func (files) Remove(path string) error { return os.Remove(path) }

func (files) List(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	sort.Strings(names)
	return names, nil
}

func (files) TempDir(prefix string) (string, func(), error) {
	dir, err := os.MkdirTemp("", prefix)
	if err != nil {
		return "", func() {}, err
	}
	return dir, func() { os.RemoveAll(dir) }, nil
}

// Placed reports what sits at a destination. A link counts as ours only when
// its stored target is exactly the source path we would link to. Nothing is
// resolved: a person's link may loop, or spell our path through another link.
func (files) Placed(destination, source string) (piagent.Placed, error) {
	info, err := os.Lstat(destination)
	if errors.Is(err, os.ErrNotExist) {
		return piagent.Placed{}, nil
	}
	if err != nil {
		return piagent.Placed{}, err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		stored, err := os.Readlink(destination)
		if err != nil {
			return piagent.Placed{Link: true}, nil
		}
		target := piagent.DropExtendedLengthPrefix(stored)
		return piagent.Placed{Link: true, LinkToSource: filepath.Clean(target) == filepath.Clean(source)}, nil
	}
	if !info.Mode().IsRegular() {
		return piagent.Placed{}, nil
	}
	// A person's file need not be UTF-8, so it is read leniently.
	data, err := os.ReadFile(destination)
	if err != nil {
		return piagent.Placed{}, err
	}
	return piagent.Placed{File: true, Text: string(data)}, nil
}

// errNoPermissions says the permissions of a file could not be read at all,
// which is not the same answer as "someone else may read it".
var errNoPermissions = errors.New("the permissions could not be read")

func exitOf(err error) int {
	var exit *exitError
	if errors.As(err, &exit) {
		return exit.code
	}
	return 1
}

// exitError carries a program's exit code.
type exitError struct {
	code int
}

func (e *exitError) Error() string { return "exit status " + strconv.Itoa(e.code) }

func (files) IsDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func (files) MkdirAll(path string) error { return os.MkdirAll(path, 0o755) }

// Link makes destination a link to source. A destination that is already there
// is left alone: the caller decides what may be replaced.
func (files) Link(source, destination string) error {
	if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
		return err
	}
	return os.Symlink(source, destination)
}

// Copy replaces destination with source's contents in one step.
func (f files) Copy(source, destination string) error {
	data, err := os.ReadFile(source)
	if err != nil {
		return err
	}
	return f.Write(destination, string(data))
}
