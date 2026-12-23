package main

import (
	"os"
	"path/filepath"
	"testing"
)

// The release binary carries one name on every target. A second spelling
// would have to be learned by the switch, the ownership rule, gc, doctor
// and the rendered launchers, and each of them is a place to get it wrong.
func TestBinaryNameIsTheSameOnEveryTarget(t *testing.T) {
	for _, target := range []buildTarget{
		{OS: "windows", Arch: "amd64"},
		{OS: "windows", Arch: "arm64"},
		{OS: "darwin", Arch: "arm64"},
		{OS: "linux", Arch: "amd64"},
	} {
		if name := binaryName(target); name != "agent-hook" {
			t.Errorf("binaryName(%s/%s) = %q, want agent-hook", target.OS, target.Arch, name)
		}
	}
}

// isRelease accepts what the build of this host produces, whatever that is
// called: the two must not be able to drift apart.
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

// The stable link a home runs carries the same name as the release it
// names, so the ownership rule holds one spelling.
func TestLinkNameIsTheBinaryName(t *testing.T) {
	if linkName() != binaryName(hostTarget()) {
		t.Errorf("link name %q differs from binary name %q", linkName(), binaryName(hostTarget()))
	}
}
