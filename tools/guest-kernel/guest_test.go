//go:build (linux || darwin) && (amd64 || arm64)

package guestkernel

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	linux "github.com/goccy/go-linux"
)

func TestKernelObservation(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	const source = "../../tools/kernel-doctor"
	binary := filepath.Join(t.TempDir(), "subject")
	build := exec.CommandContext(ctx, "go", "build", "-trimpath", "-o", binary, ".")
	build.Dir = source
	build.Env = append(os.Environ(), "GOOS=linux", "GOARCH=arm64", "CGO_ENABLED=0", "GOWORK=off")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build guest binary: %v\n%s", err, out)
	}
	vm, err := linux.New(linux.Config{})
	if err != nil {
		t.Fatal(err)
	}
	defer vm.Close()
	fsys, err := vm.FS(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer fsys.Close()
	put := func(host, guest string, mode os.FileMode) {
		t.Helper()
		data, err := os.ReadFile(host)
		if err != nil {
			t.Fatal(err)
		}
		if err := fsys.WriteFile("tmp/"+guest, data, mode); err != nil {
			t.Fatal(err)
		}
	}
	put(binary, "subject", 0o755)
	put("testdata/scenario.sh", "scenario.sh", 0o644)
	// Supply the unaltered inputs the production source-freshness check expects.
	if err := fsys.Mkdir("tmp/incidents", 0o755); err != nil {
		t.Fatal(err)
	}
	for _, pattern := range []string{"*.go", "go.mod", "incidents/*.json"} {
		matches, err := filepath.Glob(filepath.Join(source, pattern))
		if err != nil || len(matches) == 0 {
			t.Fatalf("source inputs %s: %v", pattern, err)
		}
		for _, p := range matches {
			rel, err := filepath.Rel(source, p)
			if err != nil {
				t.Fatal(err)
			}
			put(p, filepath.ToSlash(rel), 0o644)
		}
	}
	res, err := vm.Exec(ctx, "sh", "/tmp/scenario.sh")
	if err != nil || res.ExitCode != 0 {
		t.Fatalf("guest scenario: exit=%d err=%v stdout=%q stderr=%q", res.ExitCode, err, res.Stdout, res.Stderr)
	}
}
