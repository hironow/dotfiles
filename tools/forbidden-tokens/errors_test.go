package main

import (
	"path/filepath"
	"testing"
)

// An error can hold a listed word: in the name of a file, in a path, in the
// value of a flag, or in what git says. expect also fails when a word is
// printed.
func TestNoErrorShowsAWord(t *testing.T) {
	const gitFailed = "failed with exit code "
	for _, c := range []struct {
		name, want string
		args       []string
		env        map[string]string // each value is the name of a broken file in a folder named by the word
	}{
		{"a file", "cannot read docs/<redacted>/a.md: ", []string{"file", "docs/" + secret + "/a.md"}, nil},
		{"a message", "cannot read docs/<redacted>: ", []string{"commit-msg", "docs/" + secret}, nil},
		{"a base", "(--base): git rev-parse " + gitFailed + "128", []string{"branch", "--base", secret}, nil},
		{"a head", "(--head): git rev-parse " + gitFailed + "128", []string{"branch", "--head", secret}, nil},
		{"an unknown flag", "a flag is unknown", []string{"staged", "--" + secret}, nil},
		{"a file that looks like a flag", "a flag is unknown", []string{"file", "-" + secret + ".md"}, nil},
		{"a wrong value", "a flag is unknown", []string{"staged", "--min-tokens", secret}, nil},
		{"a mode", "usage: ", []string{secret}, nil},
		{"the index", "git diff " + gitFailed + "128", []string{"staged"}, map[string]string{"GIT_INDEX_FILE": "index"}},
		{"the config", "git config " + gitFailed + "128", []string{"commit-msg", "README.md"}, map[string]string{"GIT_CONFIG_GLOBAL": "config"}},
		{"the repository", "git ls-tree " + gitFailed + "128", []string{"tree"}, map[string]string{"GIT_DIR": "repository"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			repository(t)
			declare(t, secret)
			for name, file := range c.env {
				t.Setenv(name, write(t, filepath.Join(t.TempDir(), secret, file), "broken, long enough for a header\n"))
			}
			expect(t, 2, c.want, c.args...)
		})
	}
	t.Run("no git", func(t *testing.T) {
		repository(t)
		t.Setenv("PATH", filepath.Join(t.TempDir(), secret))
		expect(t, 2, "git ls-tree "+gitFailed+"-1", "tree")
	})
}
