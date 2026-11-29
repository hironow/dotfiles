package host

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Only ssh-add gets the agent's socket: no other command needs it, and a
// command that has it could use the keys.
func TestOnlySSHAddGetsTheAgentSocket(t *testing.T) {
	log := filepath.Join(t.TempDir(), "log")
	fakeBin(t, log, map[string]string{"ssh-add": "echo ssh-ed25519 AAAA k", "ssh": "echo kexes"})
	t.Setenv("SSH_AUTH_SOCK", "/run/agent.sock")
	o := OS{HomeDir: t.TempDir()}
	out, err := o.Run(context.Background(), SSHAgentList)
	if err != nil || strings.TrimSpace(out) != "ssh-ed25519 AAAA k" {
		t.Fatalf("ssh-add -L = %q, %v", out, err)
	}
	if _, err := o.Run(context.Background(), SSHQueryKex); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(log)
	for _, want := range []string{"ssh-add -L | ", "SSH_AUTH_SOCK=/run/agent.sock\n", "ssh -Q kex | ", "LC_ALL=C SSH_AUTH_SOCK=\n"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("log lacks %q:\n%s", want, b)
		}
	}
	if strings.Count(string(b), "/run/agent.sock") != 1 {
		t.Errorf("the agent socket reached a command other than ssh-add:\n%s", b)
	}
}

func TestSSHAddExitCodesSayWhatTheAgentDid(t *testing.T) {
	cases := []struct {
		body string
		want error
	}{
		{"echo 'Could not open a connection to your authentication agent.' >&2; exit 2", ErrNoAgent},
		{"echo 'The agent has no identities.'; exit 1", ErrAgentEmpty},
	}
	for _, c := range cases {
		fakeBin(t, filepath.Join(t.TempDir(), "log"), map[string]string{"ssh-add": c.body})
		if out, err := (OS{HomeDir: t.TempDir()}).Run(context.Background(), SSHAgentList); !errors.Is(err, c.want) || out != "" {
			t.Errorf("%s: = %q, %v; want %v", c.body, out, err, c.want)
		}
	}
}

// Windows' OpenSSH talks to its agent through a named pipe; the ssh-add of Git
// for Windows (MSYS) reads only SSH_AUTH_SOCK and would miss that agent.
func TestSSHAddOnWindowsIsTheSystemOpenSSH(t *testing.T) {
	root := t.TempDir()
	if got := sshAddProgram(root); got != "ssh-add" {
		t.Errorf("with no System32 OpenSSH: %q, want ssh-add", got)
	}
	exe := filepath.Join(root, "System32", "OpenSSH", "ssh-add.exe")
	if err := os.MkdirAll(filepath.Dir(exe), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(exe, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := sshAddProgram(root); got != exe {
		t.Errorf("with System32 OpenSSH: %q, want %q", got, exe)
	}
	// A relative SystemRoot would find a planted ssh-add.exe in the working
	// directory.
	t.Chdir(t.TempDir())
	if err := os.MkdirAll(filepath.Join("Windows", "System32", "OpenSSH"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join("Windows", "System32", "OpenSSH", "ssh-add.exe"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := sshAddProgram("Windows"); got != "ssh-add" {
		t.Errorf("a relative SystemRoot is read from the working directory: %q", got)
	}
}

// The real ssh-add against whatever agent this machine has (none in CI):
// listing writes nothing to the home.
func TestTheRealSSHAddWritesNothingToTheHome(t *testing.T) {
	if _, err := exec.LookPath("ssh-add"); err != nil {
		t.Skip("no ssh-add on PATH")
	}
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, ".ssh"), 0o700); err != nil {
		t.Fatal(err)
	}
	before := tree(t, home)
	o := OS{HomeDir: home}
	_, err := o.Run(context.Background(), SSHAgentList)
	if err != nil && !errors.Is(err, ErrNoAgent) && !errors.Is(err, ErrAgentEmpty) {
		// The doctor drops stderr; run the same program in the same
		// environment once more so the log says why.
		program := "ssh-add"
		if runtime.GOOS == "windows" {
			program = sshAddProgram(os.Getenv("SystemRoot"))
		}
		cmd := exec.CommandContext(context.Background(), program, "-L")
		cmd.Env = o.env()
		said, _ := cmd.CombinedOutput()
		t.Fatalf("%s -L: %v\n%s", program, err, said)
	}
	if strings.Join(before, "\n") != strings.Join(tree(t, home), "\n") {
		t.Errorf("ssh-add -L changed the home directory")
	}
}

// Windows' OpenSSH (ssh.exe, ssh-add.exe) stops at start with exit 255 when
// ProgramData is not set (contrib/win32/win32compat/w32fd.c, init_prog_paths).
func TestTheWindowsEnvironmentCarriesWhatWindowsOpenSSHNeeds(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("the fixed environment differs on Windows only")
	}
	t.Setenv("ProgramData", `C:\ProgramData`)
	env := strings.Join((OS{HomeDir: t.TempDir()}).env(), "\n")
	for _, want := range []string{`ProgramData=C:\ProgramData`, "SystemRoot="} {
		if !strings.Contains(env, want) {
			t.Errorf("the fixed environment lacks %q:\n%s", want, env)
		}
	}
}

func TestWSLDistroIsTheEnvironmentVariable(t *testing.T) {
	t.Setenv("WSL_DISTRO_NAME", "Ubuntu-24.04")
	if got := (OS{}).WSLDistro(); got != "Ubuntu-24.04" {
		t.Errorf("WSLDistro() = %q", got)
	}
}
