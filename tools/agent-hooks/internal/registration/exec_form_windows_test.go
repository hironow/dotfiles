//go:build windows

package registration_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	json "github.com/goccy/go-json/v2"

	"github.com/hironow/dotfiles/tools/agent-hooks/internal/registration"
)

// childMark keeps the fixture from starting itself for ever. The stand-in
// binary is a copy of this test binary, so the run it is given would run
// this test again.
const childMark = "AGENT_HOOK_EXEC_FORM_CHILD"

// The script asks Bun to start the rendered form the way Claude does.
// Bun.spawnSync throws when the program cannot be found, which is the one
// failure this test is here to catch.
const bunStarter = `const [program, ...args] = process.argv.slice(2);
try {
  const result = Bun.spawnSync({
    cmd: [program, ...args],
    env: { ...process.env, ` + childMark + `: "1" },
    stdin: new TextEncoder().encode("{}\n"),
    stdout: "pipe",
    stderr: "pipe",
  });
  console.log("started " + result.exitCode);
} catch (error) {
  console.log("not started " + (error && error.code));
}
`

// TestBunStartsTheRenderedExecForm is the guard for the binary's name on
// Windows (the Windows plan, B5b). Claude is a Bun program, and Bun starts
// a child through libuv, which resolves a name by appending .com and .exe:
// a path without the suffix is "program not found", for the release file
// and for the stable link alike. Both are started here through Bun itself,
// because no other starter would show the fault.
func TestBunStartsTheRenderedExecForm(t *testing.T) {
	if os.Getenv(childMark) != "" {
		t.Skip("this run is the fixture's own child")
	}
	bun, err := exec.LookPath("bun")
	if err != nil {
		t.Skip("bun is not installed")
	}
	state := t.TempDir()
	release := filepath.Join(state, "dotfiles", "agent-hooks", "releases", "0123456789abcdef")
	stable := filepath.Join(state, "dotfiles", "agent-hooks", "current", "claude")
	for _, dir := range []string{release, stable} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	// A copy of this test binary stands in for a release: the test is about
	// the name a starter resolves, not about what the program does.
	standIn := filepath.Join(release, "agent-hook.exe")
	self, err := os.ReadFile(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(standIn, self, 0o700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(stable, "agent-hook.exe")
	if err := os.Symlink(standIn, link); err != nil {
		t.Skipf("this machine cannot make a symlink: %v", err)
	}
	script := filepath.Join(t.TempDir(), "start.mjs")
	if err := os.WriteFile(script, []byte(bunStarter), 0o600); err != nil {
		t.Fatal(err)
	}
	// Claude's registration may name only a home's stable link, so that is
	// the one path the renderer produces. The release file is started with
	// the same arguments, because the link resolves to it and a release
	// whose name Bun cannot start would be just as dead.
	program, args := renderedExecForm(t, link)
	if program != link {
		t.Fatalf("the rendered form names %q, want the link %q", program, link)
	}
	for name, path := range map[string]string{"release file": standIn, "stable link": program} {
		t.Run(name, func(t *testing.T) {
			// Audited: bun and the script are this test's own, and the
			// program comes from the renderer under test.
			// nosemgrep: go.lang.security.audit.dangerous-exec-command.dangerous-exec-command
			start := exec.Command(bun, append([]string{script, path}, args...)...) //nolint:gosec // audited above
			out, err := start.CombinedOutput()
			if err != nil {
				t.Fatalf("bun: %v: %s", err, out)
			}
			if !strings.HasPrefix(string(out), "started ") {
				t.Fatalf("Bun could not start the rendered form: %s", out)
			}
		})
	}
}

// renderedExecForm is the first command and arguments of Claude's Windows
// registration for the binary at path.
func renderedExecForm(t *testing.T, path string) (string, []string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	exit := registration.Main(
		[]string{"--harness", "claude", "--os", "windows", "--binary", path}, &stdout, &stderr)
	if exit != 0 {
		t.Fatalf("render: exit %d: %s", exit, &stderr)
	}
	var fragment struct {
		Hooks map[string][]struct {
			Hooks []struct {
				Command string   `json:"command"`
				Args    []string `json:"args"`
			} `json:"hooks"`
		} `json:"hooks"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &fragment); err != nil {
		t.Fatal(err)
	}
	for _, blocks := range fragment.Hooks {
		for _, block := range blocks {
			for _, hook := range block.Hooks {
				if hook.Command != "" {
					return hook.Command, hook.Args
				}
			}
		}
	}
	t.Fatalf("the rendered registration holds no command: %s", &stdout)
	return "", nil
}
