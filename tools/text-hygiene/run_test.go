package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// The copy named git only answers the two read-only queries used by run.
func TestMain(m *testing.M) {
	if strings.TrimSuffix(filepath.Base(os.Args[0]), ".exe") == "git" {
		switch {
		case slices.Equal(os.Args[1:], []string{"rev-parse", "--show-toplevel"}):
			fmt.Println(os.Getenv("TEXT_HYGIENE_TEST_TOP"))
		case slices.Equal(os.Args[1:], []string{"ls-files", "-z"}):
			fmt.Print("tracked.txt\x00")
		default:
			os.Exit(2)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestRunSelectsFilesWithinGitRoot(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("TEXT_HYGIENE_TEST_TOP", root)
	bin := t.TempDir()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	image, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	git := "git"
	if runtime.GOOS == "windows" {
		git += ".exe"
	}
	if err := os.WriteFile(filepath.Join(bin, git), image, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	if err := os.Mkdir("nested", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("tracked.txt", []byte("dirty \n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("clean.txt", []byte("clean\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name       string
		args       []string
		code       int
		diagnostic string
	}{
		{"explicit clean file", []string{"--root", root, "clean.txt"}, 0, ""},
		{"default checks tracked files", nil, 1, "tracked.txt:1: trailing whitespace"},
		{"explicit subdirectory is not the root", []string{"--root", "nested"}, 1, "--root must name the Git top-level directory"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var stderr bytes.Buffer
			code := run(tc.args, &stderr)
			if code != tc.code || (tc.code == 0 && stderr.Len() != 0) || !strings.Contains(stderr.String(), tc.diagnostic) {
				t.Fatalf("run(%q): exit %d, stderr %q; want exit %d, diagnostic %q", tc.args, code, stderr.String(), tc.code, tc.diagnostic)
			}
		})
	}
}
