//go:build darwin && (amd64 || arm64)

package guesthooktree

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	linux "github.com/goccy/go-linux"
)

func TestLinuxDeadlineStopsDescendants(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	binary := filepath.Join(t.TempDir(), "subject")
	build := exec.CommandContext(ctx, "go", "test", "-c", "-trimpath", "-o", binary, "./internal/launch")
	build.Dir = "../agent-hooks"
	build.Env = append(os.Environ(), "GOOS=linux", "GOARCH=arm64", "CGO_ENABLED=0", "GOWORK=off")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build Linux subject: %v: %s", err, output)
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
	put := func(src, dst string, mode os.FileMode) {
		t.Helper()
		data, err := os.ReadFile(src)
		if err != nil {
			t.Fatal(err)
		}
		if err := fsys.WriteFile(dst, data, mode); err != nil {
			t.Fatal(err)
		}
	}
	put(binary, "tmp/subject", 0o755)
	put("testdata/scenario.sh", "tmp/scenario.sh", 0o644)
	res, err := vm.Exec(ctx, "sh", "/tmp/scenario.sh")
	if err != nil || res.ExitCode != 0 {
		t.Fatalf("guest exit=%d: %v\n%s%s", res.ExitCode, err, res.Stdout, res.Stderr)
	}
}
