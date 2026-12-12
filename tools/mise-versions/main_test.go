package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	sourceRel    = "config/mise/image-tools.toml"
	hostRel      = "config/mise/config.toml"
	featureRel   = ".devcontainer/features/dotfiles-tools/install.sh"
	bootstrapRel = "install.sh"
)

// ---------- helpers ----------

func repoRoot(t *testing.T) string {
	t.Helper()
	root, err := defaultRoot()
	if err != nil {
		t.Fatalf("defaultRoot: %v", err)
	}
	return root
}

func copyFile(t *testing.T, src, dst string) {
	t.Helper()
	data, err := os.ReadFile(src)
	if err != nil {
		t.Fatalf("read %s: %v", src, err)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(dst), err)
	}
	if err := os.WriteFile(dst, data, 0o644); err != nil {
		t.Fatalf("write %s: %v", dst, err)
	}
}

// tree copies the four files the tool reads and writes into a temp checkout.
func tree(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	root := repoRoot(t)
	for _, rel := range []string{sourceRel, hostRel, featureRel, bootstrapRel} {
		copyFile(t, filepath.Join(root, rel), filepath.Join(dir, rel))
	}
	return dir
}

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(data)
}

func mutate(t *testing.T, root, rel, old, new string) {
	t.Helper()
	path := filepath.Join(root, rel)
	text := read(t, path)
	if !strings.Contains(text, old) {
		t.Fatalf("%q is not in %s: the fixture would be a no-op", old, rel)
	}
	if err := os.WriteFile(path, []byte(strings.Replace(text, old, new, 1)), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func runCLI(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := run(args, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// ---------- the CLI ----------

func TestCheckAcceptsTheCommittedTree(t *testing.T) {
	code, stdout, stderr := runCLI(t, "check", "--root", repoRoot(t))
	if code != 0 {
		t.Fatalf("check = %d, want 0 (stdout %q, stderr %q)", code, stdout, stderr)
	}
	if !strings.Contains(stdout, "up to date") {
		t.Errorf("stdout = %q, want it to say up to date", stdout)
	}
}

func TestCheckReportsEveryOneSidedEdit(t *testing.T) {
	for name, tc := range map[string]struct{ rel, old, new string }{
		"source only":        {sourceRel, `"aqua:rossmacarthur/sheldon" = "0.8.5"`, `"aqua:rossmacarthur/sheldon" = "0.9.0"`},
		"host only":          {hostRel, `"aqua:rossmacarthur/sheldon" = { version = "0.8.5"`, `"aqua:rossmacarthur/sheldon" = { version = "0.9.0"`},
		"generated region":   {featureRel, `bun = "1.4.4"`, `bun = "1.4.5"`},
		"bootstrap const":    {bootstrapRel, `_mise_ver="2026.10.17"`, `_mise_ver="2026.8.0"`},
		"feature mise const": {featureRel, `MISE_VERSION="2026.10.17"`, `MISE_VERSION="2026.8.0"`},
	} {
		root := tree(t)
		mutate(t, root, tc.rel, tc.old, tc.new)
		code, stdout, stderr := runCLI(t, "check", "--root", root)
		if code == 0 {
			t.Errorf("%s: check = 0, want non-zero", name)
		}
		if !strings.Contains(stdout+stderr, "mise-versions") {
			t.Errorf("%s: no report (stdout %q, stderr %q)", name, stdout, stderr)
		}
	}
}

func TestRunRequiresDirectoryAfterRoot(t *testing.T) {
	if code, _, stderr := runCLI(t, "check", "--root"); code != 2 || !strings.Contains(stderr, "--root needs a directory") {
		t.Errorf("missing directory: exit %d, stderr %q", code, stderr)
	}
}

func TestSyncRestoresDriftedBootstrapConstant(t *testing.T) {
	root := tree(t)
	path := filepath.Join(root, bootstrapRel)
	want := read(t, path)
	mutate(t, root, bootstrapRel, `_mise_ver="`, `_mise_ver="stale-`)
	stale := read(t, path)
	if code, out, stderr := runCLI(t, "sync", "--dry-run", "--root", root); code != 0 || read(t, path) != stale || !strings.Contains(out, "would write "+bootstrapRel) {
		t.Fatalf("preview: %d %s %s", code, out, stderr)
	}
	if code, _, stderr := runCLI(t, "sync", "--root", root); code != 0 || read(t, path) != want {
		t.Errorf("sync did not restore the bootstrap script: exit %d, stderr %q", code, stderr)
	}
}

func TestSyncIsIdempotentAndWritesNothingWhenItFails(t *testing.T) {
	// The committed tree is already in sync, so nothing is written.
	clean := tree(t)
	if code, stdout, _ := runCLI(t, "check", "--root", clean); code != 0 {
		t.Fatalf("check on the temp copy = %d: %s", code, stdout)
	}
	if code, stdout, _ := runCLI(t, "sync", "--root", clean); code != 0 || !strings.Contains(stdout, "up to date") {
		t.Errorf("sync on a clean tree: code %d, stdout %q", code, stdout)
	}
	// A broken source must not touch either file.
	broken := tree(t)
	before := read(t, filepath.Join(broken, featureRel)) + read(t, filepath.Join(broken, bootstrapRel))
	mutate(t, broken, sourceRel, `node = "24.22.3"`, `node = "24"`)
	if code, _, _ := runCLI(t, "sync", "--root", broken); code == 0 {
		t.Fatal("sync accepted a partial version")
	}
	after := read(t, filepath.Join(broken, featureRel)) + read(t, filepath.Join(broken, bootstrapRel))
	if before != after {
		t.Error("a failed sync wrote to disk")
	}
}

func TestDefaultRootFollowsTheSourceFile(t *testing.T) {
	root, err := defaultRoot()
	if err != nil {
		t.Fatalf("defaultRoot: %v", err)
	}
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		t.Fatal(err)
	}
	wantAbs, err := filepath.Abs(repoRoot(t))
	if err != nil {
		t.Fatal(err)
	}
	if rootAbs != wantAbs {
		t.Errorf("defaultRoot = %q, want %q", rootAbs, wantAbs)
	}
	if !fileExists(filepath.Join(rootAbs, sourceRel)) {
		t.Errorf("defaultRoot %q does not hold %s", rootAbs, sourceRel)
	}
	// The working directory must not matter, and --root must win.
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chdir(cwd) }()
	fromElsewhere, err := defaultRoot()
	if err != nil {
		t.Fatalf("defaultRoot from another directory: %v", err)
	}
	if fromElsewhere != root {
		t.Errorf("defaultRoot depends on the working directory: %q != %q", fromElsewhere, root)
	}
}
