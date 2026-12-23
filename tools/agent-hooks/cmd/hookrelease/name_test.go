package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// One place spells the release binary's name, and it is the name the
// renderer requires on each OS: .exe on Windows, plain elsewhere.
func TestBinaryNameMatchesWhatTheRendererRequires(t *testing.T) {
	for _, want := range []struct {
		target buildTarget
		name   string
	}{
		{buildTarget{OS: "windows", Arch: "amd64"}, "agent-hook.exe"},
		{buildTarget{OS: "windows", Arch: "arm64"}, "agent-hook.exe"},
		{buildTarget{OS: "darwin", Arch: "arm64"}, "agent-hook"},
		{buildTarget{OS: "linux", Arch: "amd64"}, "agent-hook"},
	} {
		if name := binaryName(want.target); name != want.name {
			t.Errorf("binaryName(%s/%s) = %q, want %q", want.target.OS, want.target.Arch, name, want.name)
		}
	}
}

// isRelease accepts what the build of this host produces, whatever that is
// called: the two must not be able to drift apart. Before this test the
// build wrote agent-hook.exe on Windows while isRelease demanded
// agent-hook, so native Windows refused the release it had just built.
func TestIsReleaseAcceptsTheNameTheBuildProduces(t *testing.T) {
	root := t.TempDir()
	id := "0123456789abcdef"
	dir := filepath.Join(root, "releases", id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	name := binaryName(hostTarget())
	target := filepath.Join(dir, name)
	if err := os.WriteFile(target, []byte("binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := isRelease(root, target); err != nil {
		t.Fatalf("isRelease refuses the built name %q: %v", name, err)
	}
}

// isRelease still refuses a file under another name in a release
// directory: a home's link may name nothing but the release.
func TestIsReleaseRefusesAnotherName(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "releases", "0123456789abcdef")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(dir, "agent-hook-copy")
	if err := os.WriteFile(other, []byte("binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := isRelease(root, other); err == nil {
		t.Fatal("isRelease accepted a file that is not the release binary")
	}
}

// The stable link a home runs carries the release binary's own name, so
// the ownership rule and the renderer hold one spelling.
func TestLinkNameIsTheBinaryName(t *testing.T) {
	if linkName() != binaryName(hostTarget()) {
		t.Errorf("link name %q differs from binary name %q", linkName(), binaryName(hostTarget()))
	}
	if strings.ContainsAny(linkName(), `/\`) {
		t.Errorf("link name %q is not a bare file name", linkName())
	}
}
