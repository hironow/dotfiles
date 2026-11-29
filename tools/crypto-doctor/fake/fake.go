// Package fake is a small in-memory machine for tests and local runs.
package fake

import (
	"context"
	"sort"
	"strings"

	"github.com/hironow/dotfiles/tools/crypto-doctor/internal/host"
)

// Read is one ReadHead request, so a test can see how much of a file was asked for.
type Read struct {
	Path  string
	Limit int
}

// Inspector is a fake machine: files by path, command outputs, a keyring.
type Inspector struct {
	OS          string
	HomeDir     string
	Files       map[string]string
	Cmds        map[host.Cmd]string
	Keyring     string
	KeyringErr  error
	Reads       []Read
	RanCommands []host.Cmd
}

func (f *Inspector) GOOS() string { return f.OS }
func (f *Inspector) Home() string { return f.HomeDir }

func (f *Inspector) ReadDir(path string) ([]string, error) {
	prefix := strings.TrimSuffix(path, "/") + "/"
	seen := map[string]bool{}
	for p := range f.Files {
		if rest, ok := strings.CutPrefix(p, prefix); ok {
			seen[strings.SplitN(rest, "/", 2)[0]] = true
		}
	}
	if len(seen) == 0 {
		return nil, host.ErrNotFound
	}
	names := make([]string, 0, len(seen))
	for n := range seen {
		names = append(names, n)
	}
	sort.Strings(names)
	return names, nil
}

func (f *Inspector) ReadHead(path string, limit int) ([]byte, error) {
	f.Reads = append(f.Reads, Read{path, limit})
	text, ok := f.Files[path]
	if !ok {
		return nil, host.ErrNotFound
	}
	b := []byte(text)
	if len(b) > limit {
		b = b[:limit]
	}
	return b, nil
}

func (f *Inspector) Run(_ context.Context, c host.Cmd) (string, error) {
	f.RanCommands = append(f.RanCommands, c)
	out, ok := f.Cmds[c]
	if !ok {
		return "", host.ErrNotFound
	}
	return out, nil
}

func (f *Inspector) PublicKeyring(context.Context) (string, error) {
	if f.KeyringErr != nil {
		return "", f.KeyringErr
	}
	return f.Keyring, nil
}
