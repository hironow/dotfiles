package host

import (
	"bytes"
	"context"
	"debug/buildinfo"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
)

const (
	defaultTimeout = 10 * time.Second
	maxOutput      = 1 << 20
)

// OS reads the real machine. It runs a command only from the fixed table
// below, with a fixed environment, a time limit and an output cap.
type OS struct {
	HomeDir string
	Timeout time.Duration // 0 means 10 s
}

func (o OS) GOOS() string { return runtime.GOOS }

// Home is the home directory with "/" separators: paths cross the port in
// that form on every OS, and the methods below turn them into the OS's own.
func (o OS) Home() string { return filepath.ToSlash(o.HomeDir) }

func (o OS) SystemSSHConfig() string {
	if runtime.GOOS == "windows" {
		dir := os.Getenv("ProgramData")
		if !filepath.IsAbs(dir) {
			return "" // a relative path would be read from the working directory
		}
		return filepath.ToSlash(filepath.Join(dir, "ssh", "ssh_config"))
	}
	return "/etc/ssh/ssh_config"
}

func (o OS) ReadDir(path string) ([]string, error) {
	entries, err := os.ReadDir(filepath.FromSlash(path))
	if err != nil {
		return nil, notFound(err)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() {
			name += "/"
		}
		names = append(names, name)
	}
	sort.Strings(names)
	return names, nil
}

func (o OS) ReadHead(path string, limit int) ([]byte, error) {
	if limit < 0 || limit > MaxHead {
		return nil, fmt.Errorf("read limit %d is over %d", limit, MaxHead)
	}
	f, err := os.Open(filepath.FromSlash(path))
	if err != nil {
		return nil, notFound(err)
	}
	defer f.Close()
	b := make([]byte, limit)
	n, err := io.ReadFull(f, b)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return nil, err
	}
	return b[:n], nil
}

func notFound(err error) error {
	if errors.Is(err, fs.ErrNotExist) {
		return ErrNotFound
	}
	return err
}

// argv is the whole list of commands the doctor can run. Nothing here writes.
var argv = map[Cmd][]string{
	SSHQueryKex:    {"ssh", "-Q", "kex"},
	SSHDefaultKex:  {"ssh", "-F", "none", "-G", "localhost"},
	GitSigningKey:  {"git", "config", "--get", "user.signingkey"},
	GitGPGSign:     {"git", "config", "--get", "commit.gpgsign"},
	GitGPGFormat:   {"git", "config", "--get", "gpg.format"},
	OpenSSLListKEM: {"openssl", "list", "-kem-algorithms"},
	OpenSSLVersion: {"openssl", "version"},
	GPGVersion:     {"gpg", "--version"},
	SSHAgentList:   {"ssh-add", "-L"},
}

// sshAddProgram is the ssh-add native Windows runs: the system OpenSSH's,
// which reaches the Windows agent through its named pipe, when it is there.
// The ssh-add of Git for Windows (MSYS) reads only SSH_AUTH_SOCK.
func sshAddProgram(systemRoot string) string {
	if !filepath.IsAbs(systemRoot) {
		return "ssh-add" // a relative path would be read from the working directory
	}
	exe := filepath.Join(systemRoot, "System32", "OpenSSH", "ssh-add.exe")
	if _, err := os.Stat(exe); err == nil { //nolint:gosec // G703: a fixed name under SystemRoot, which is trusted as PATH is; only its existence is read here.
		return exe
	}
	return "ssh-add"
}

// WSLDistro is WSL_DISTRO_NAME.
func (o OS) WSLDistro() string { return os.Getenv("WSL_DISTRO_NAME") }

// GoToolchain reads the version from the build record of the go on PATH and
// runs nothing. Opening the file follows a symlink (Homebrew, /usr/bin/go). A
// mise shim opens as mise, which is not a Go binary; a wrapper written in Go
// (aqua-proxy, golang.org/dl) has a main package other than cmd/go, and its
// version is the Go that built it, not the toolchain it runs.
func (o OS) GoToolchain() (string, error) {
	path, err := exec.LookPath("go")
	if err != nil {
		return "", ErrNotFound
	}
	bi, err := buildinfo.ReadFile(path)
	if err != nil || bi.Path != "cmd/go" {
		return "", ErrNotGoCommand
	}
	return bi.GoVersion, nil
}

func (o OS) env(extra ...string) []string {
	env := []string{"PATH=" + os.Getenv("PATH"), "HOME=" + o.HomeDir, "LC_ALL=C", "GOTOOLCHAIN=local"}
	if runtime.GOOS == "windows" {
		// Windows' OpenSSH stops at start (exit 255) without ProgramData.
		env = append(env, "USERPROFILE="+o.HomeDir, "SystemRoot="+os.Getenv("SystemRoot"), "ProgramData="+os.Getenv("ProgramData"))
	}
	return append(env, extra...)
}

// capped keeps at most maxOutput bytes and remembers that more came.
type capped struct {
	buf      bytes.Buffer
	overflow bool
}

func (c *capped) Write(p []byte) (int, error) {
	n := len(p) // report everything as written: the overflow flag, not a short write, says it was too much
	if room := maxOutput - c.buf.Len(); len(p) > room {
		c.overflow = true
		p = p[:room]
	}
	c.buf.Write(p)
	return n, nil
}

func (o OS) run(ctx context.Context, args []string, env []string) (string, error) {
	timeout := o.Timeout
	if timeout == 0 {
		timeout = defaultTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, args[0], args[1:]...) //nolint:gosec // G204: args are the fixed lists of argv and PublicKeyring, never input.
	cmd.Env = env
	out := &capped{}
	cmd.Stdout = out
	cmd.WaitDelay = time.Second
	err := cmd.Run()
	if ctx.Err() != nil {
		return "", fmt.Errorf("%s timed out", args[0])
	}
	if out.overflow {
		return "", fmt.Errorf("%s printed more than %d bytes", args[0], maxOutput)
	}
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return out.buf.String(), exit
		}
		return "", ErrNotFound
	}
	return out.buf.String(), nil
}

func (o OS) Run(ctx context.Context, c Cmd) (string, error) {
	args, ok := argv[c]
	if !ok {
		return "", fmt.Errorf("command %d is not allowed", c)
	}
	env := o.env()
	if c == SSHAgentList {
		return o.agentList(ctx, args)
	}
	if c == GPGVersion {
		// gpg reads and creates its home even for --version on some builds;
		// give it an empty one that is removed afterwards.
		tmp, err := os.MkdirTemp("", "cd-")
		if err != nil {
			return "", err
		}
		defer os.RemoveAll(tmp)
		env = o.env("GNUPGHOME=" + tmp)
	}
	out, err := o.run(ctx, args, env)
	var exit *exec.ExitError
	if errors.As(err, &exit) && args[0] == "git" && exit.ExitCode() == 1 {
		return "", nil // git config --get: no such key
	}
	return out, err
}

// agentList runs ssh-add -L, the only command given the agent's socket, and
// says what its exit status means: 2 reached no agent, 1 listed no key.
func (o OS) agentList(ctx context.Context, args []string) (string, error) {
	args = append([]string(nil), args...)
	if runtime.GOOS == "windows" {
		args[0] = sshAddProgram(os.Getenv("SystemRoot"))
	}
	var env []string
	if sock := os.Getenv("SSH_AUTH_SOCK"); sock != "" {
		env = o.env("SSH_AUTH_SOCK=" + sock)
	} else {
		env = o.env()
	}
	out, err := o.run(ctx, args, env)
	if exit, ok := errors.AsType[*exec.ExitError](err); ok {
		switch exit.ExitCode() {
		case 1:
			return "", ErrAgentEmpty
		case 2:
			return "", ErrNoAgent
		}
	}
	return out, err
}

// PublicKeyring lists the public keys of GnuPG. Even `gpg --list-keys` writes
// to its home (it creates it, updates the trust database, starts keyboxd), so
// it never runs on the real one: only the public keyring file is copied to a
// private temporary directory, gpg runs there, and the directory is removed.
// Private keys and the lock files are not copied.
func (o OS) PublicKeyring(ctx context.Context) (string, error) {
	gnupg := filepath.Join(o.HomeDir, ".gnupg")
	// GnuPG reads the keyboxd database only when common.conf asks for it;
	// otherwise it reads the classic pubring.kbx.
	rel := "pubring.kbx"
	if conf, err := o.ReadHead(filepath.Join(gnupg, "common.conf"), 4096); err == nil && usesKeyboxd(string(conf)) {
		rel = filepath.Join("public-keys.d", "pubring.db")
	}
	data, err := os.ReadFile(filepath.Join(gnupg, rel))
	if err != nil {
		return "", notFound(err)
	}
	tmp, err := os.MkdirTemp("", "cd-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	dst := filepath.Join(tmp, rel)
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return "", err
	}
	if err := os.WriteFile(dst, data, 0o600); err != nil { //nolint:gosec // G703: dst is a fixed name under a directory made by MkdirTemp.
		return "", err
	}
	if rel != "pubring.kbx" {
		if err := os.WriteFile(filepath.Join(tmp, "common.conf"), []byte("use-keyboxd\n"), 0o600); err != nil {
			return "", err
		}
	}
	env := o.env("GNUPGHOME=" + tmp)
	defer func() { _, _ = o.run(ctx, []string{"gpgconf", "--kill", "all"}, env) }()
	return o.run(ctx, []string{"gpg", "--batch", "--no-auto-check-trustdb", "--no-permission-warning", "--list-keys", "--with-colons"}, env)
}

// usesKeyboxd reports a `use-keyboxd` line that is not a comment.
func usesKeyboxd(conf string) bool {
	for _, line := range strings.Split(conf, "\n") {
		if strings.TrimSpace(line) == "use-keyboxd" {
			return true
		}
	}
	return false
}
