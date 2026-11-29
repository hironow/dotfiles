package host

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// tree lists every path under root with its mode and size, so a test can show
// that nothing was created, changed or removed.
func tree(t *testing.T, root string) []string {
	t.Helper()
	var out []string
	_ = filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		out = append(out, p+" "+info.Mode().String()+" "+strings.Repeat("x", int(info.Size()%7)))
		return nil
	})
	return out
}

// fakeBin puts scripts named ssh, git, gpg and gpgconf first on PATH. Each
// appends its arguments and the variables that matter to $LOG.
func fakeBin(t *testing.T, log string, scripts map[string]string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("fake commands are shell scripts")
	}
	dir := t.TempDir()
	for name, body := range scripts {
		script := "#!/bin/sh\necho \"" + name + " $* | GNUPGHOME=$GNUPGHOME GOTOOLCHAIN=$GOTOOLCHAIN LC_ALL=$LC_ALL SSH_AUTH_SOCK=$SSH_AUTH_SOCK\" >> '" + log + "'\n" + body + "\n"
		if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+"/usr/bin:/bin")
}

func TestRunUsesFixedArgumentsAndEnvironment(t *testing.T) {
	home := t.TempDir()
	log := filepath.Join(t.TempDir(), "log")
	fakeBin(t, log, map[string]string{"ssh": "echo kexes", "git": "exit 0"})
	before := tree(t, home)
	o := OS{HomeDir: home}
	out, err := o.Run(context.Background(), SSHQueryKex)
	if err != nil || strings.TrimSpace(out) != "kexes" {
		t.Fatalf("ssh -Q kex = %q, %v", out, err)
	}
	if _, err := o.Run(context.Background(), GitSigningKey); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(log)
	for _, want := range []string{"ssh -Q kex | ", "git config --get user.signingkey | ", "GOTOOLCHAIN=local", "LC_ALL=C"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("log lacks %q:\n%s", want, b)
		}
	}
	if strings.Join(before, "\n") != strings.Join(tree(t, home), "\n") {
		t.Errorf("running commands changed the home directory")
	}
}

func TestRunRefusesACommandOutsideTheList(t *testing.T) {
	if _, err := (OS{HomeDir: t.TempDir()}).Run(context.Background(), Cmd(99)); err == nil {
		t.Fatal("an unknown command was run")
	}
}

func TestGitConfigWithNoValueIsEmptyNotAnError(t *testing.T) {
	fakeBin(t, filepath.Join(t.TempDir(), "log"), map[string]string{"git": "exit 1"})
	out, err := (OS{HomeDir: t.TempDir()}).Run(context.Background(), GitGPGFormat)
	if err != nil || out != "" {
		t.Fatalf("git config with no value = %q, %v; want empty and no error", out, err)
	}
}

func TestRunTimesOutAndCapsOutput(t *testing.T) {
	fakeBin(t, filepath.Join(t.TempDir(), "log"), map[string]string{"ssh": "sleep 5"})
	o := OS{HomeDir: t.TempDir(), Timeout: 100 * time.Millisecond}
	if _, err := o.Run(context.Background(), SSHQueryKex); err == nil {
		t.Fatal("a command that hangs did not time out")
	}
	fakeBin(t, filepath.Join(t.TempDir(), "log"), map[string]string{"ssh": "yes | head -c 3000000"})
	if _, err := (OS{HomeDir: t.TempDir()}).Run(context.Background(), SSHQueryKex); err == nil {
		t.Fatal("output over the cap was accepted")
	}
}

func TestReadHeadLimitsAndReadDir(t *testing.T) {
	home := t.TempDir()
	if err := os.WriteFile(filepath.Join(home, "f"), []byte(strings.Repeat("a", 100)), 0o600); err != nil {
		t.Fatal(err)
	}
	o := OS{HomeDir: home}
	b, err := o.ReadHead(filepath.Join(home, "f"), 10)
	if err != nil || len(b) != 10 {
		t.Fatalf("ReadHead = %d bytes, %v", len(b), err)
	}
	if _, err := o.ReadHead(filepath.Join(home, "f"), MaxHead+1); err == nil {
		t.Error("a limit over MaxHead was accepted")
	}
	if _, err := o.ReadHead(filepath.Join(home, "missing"), 10); !errors.Is(err, ErrNotFound) {
		t.Errorf("a missing file = %v, want ErrNotFound", err)
	}
	if _, err := o.ReadDir(filepath.Join(home, "missing")); !errors.Is(err, ErrNotFound) {
		t.Errorf("a missing directory = %v, want ErrNotFound", err)
	}
}

func TestPublicKeyringRunsOnACopyAndNeverCopiesPrivateKeys(t *testing.T) {
	home := t.TempDir()
	gnupg := filepath.Join(home, ".gnupg")
	for p, body := range map[string]string{
		"public-keys.d/pubring.db":      "PUBLIC",
		"public-keys.d/pubring.db.lock": "LOCK",
		"private-keys-v1.d/abc.key":     "SECRET-CANARY",
		"trustdb.gpg":                   "TRUST",
		"common.conf":                   "use-keyboxd\n",
	} {
		full := filepath.Join(gnupg, p)
		if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	log := filepath.Join(t.TempDir(), "log")
	seen := filepath.Join(t.TempDir(), "seen")
	fakeBin(t, log, map[string]string{
		"gpg":     "find \"$GNUPGHOME\" -type f >> '" + seen + "'; cat \"$GNUPGHOME\"/public-keys.d/pubring.db >> '" + seen + "'; echo 'pub:-:2048:1:K'",
		"gpgconf": "exit 0",
	})
	before := tree(t, home)
	out, err := (OS{HomeDir: home}).PublicKeyring(context.Background())
	if err != nil || !strings.Contains(out, "pub:") {
		t.Fatalf("PublicKeyring = %q, %v", out, err)
	}
	if strings.Join(before, "\n") != strings.Join(tree(t, home), "\n") {
		t.Errorf("listing the keyring changed ~/.gnupg")
	}
	b, _ := os.ReadFile(log)
	if strings.Contains(string(b), "GNUPGHOME="+gnupg) {
		t.Errorf("gpg ran against the real ~/.gnupg:\n%s", b)
	}
	for _, want := range []string{"--batch", "--no-auto-check-trustdb", "--no-permission-warning", "--list-keys", "--with-colons", "gpgconf --kill all"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("log lacks %q:\n%s", want, b)
		}
	}
	s, _ := os.ReadFile(seen)
	if strings.Contains(string(s), "private-keys") || strings.Contains(string(s), "SECRET-CANARY") || strings.Contains(string(s), "LOCK") {
		t.Errorf("the copy held private keys or a lock file:\n%s", s)
	}
	if !strings.Contains(string(s), "PUBLIC") {
		t.Errorf("the copy lacked the public keyring:\n%s", s)
	}
}

func TestPublicKeyringWithNoGnuPGHome(t *testing.T) {
	if _, err := (OS{HomeDir: t.TempDir()}).PublicKeyring(context.Background()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("no ~/.gnupg = %v, want ErrNotFound", err)
	}
}

func writeFiles(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for p, body := range files {
		full := filepath.Join(root, p)
		if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func keyringSeen(t *testing.T, files map[string]string) string {
	t.Helper()
	home := t.TempDir()
	writeFiles(t, filepath.Join(home, ".gnupg"), files)
	seen := filepath.Join(t.TempDir(), "seen")
	fakeBin(t, filepath.Join(t.TempDir(), "log"), map[string]string{
		"gpg":     "for f in \"$GNUPGHOME\"/pubring.kbx \"$GNUPGHOME\"/public-keys.d/pubring.db; do [ -f \"$f\" ] && cat \"$f\" >> '" + seen + "'; done; echo 'pub:-:2048:1:K'",
		"gpgconf": "exit 0",
	})
	if _, err := (OS{HomeDir: home}).PublicKeyring(context.Background()); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(seen)
	return string(b)
}

func TestPublicKeyringFollowsTheFormatTheHomeUses(t *testing.T) {
	both := map[string]string{"pubring.kbx": "CLASSIC", "public-keys.d/pubring.db": "KEYBOXD"}
	if got := keyringSeen(t, both); got != "CLASSIC" {
		t.Errorf("without use-keyboxd the classic pubring.kbx must be copied, got %q", got)
	}
	withConf := map[string]string{"pubring.kbx": "CLASSIC", "public-keys.d/pubring.db": "KEYBOXD", "common.conf": "# comment\nuse-keyboxd\n"}
	if got := keyringSeen(t, withConf); got != "KEYBOXD" {
		t.Errorf("with use-keyboxd the keyboxd database must be copied, got %q", got)
	}
	commented := map[string]string{"pubring.kbx": "CLASSIC", "common.conf": "# use-keyboxd\n"}
	if got := keyringSeen(t, commented); got != "CLASSIC" {
		t.Errorf("a commented use-keyboxd must not count, got %q", got)
	}
}

// The core joins paths with "/" on every OS; the adapter turns them into the
// OS's own form. On Windows this is what keeps C:\Users\u working.
func TestPathsCrossThePortWithSlashes(t *testing.T) {
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, ".ssh"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".ssh", "k.pub"), []byte("ssh-ed25519 AAAA"), 0o600); err != nil {
		t.Fatal(err)
	}
	o := OS{HomeDir: home}
	if strings.Contains(o.Home(), `\`) {
		t.Fatalf("Home() = %q: the port carries slash paths", o.Home())
	}
	if err := os.MkdirAll(filepath.Join(home, ".ssh", "sub"), 0o700); err != nil {
		t.Fatal(err)
	}
	names, err := o.ReadDir(o.Home() + "/.ssh")
	if err != nil || len(names) != 2 || names[0] != "k.pub" || names[1] != "sub/" {
		t.Fatalf("ReadDir(slash path) = %v, %v", names, err)
	}
	if b, err := o.ReadHead(o.Home()+"/.ssh/k.pub", 64); err != nil || !strings.HasPrefix(string(b), "ssh-ed25519") {
		t.Fatalf("ReadHead(slash path) = %q, %v", b, err)
	}
}

func TestGPGVersionUsesAnEmptyHome(t *testing.T) {
	home := t.TempDir()
	log := filepath.Join(t.TempDir(), "log")
	fakeBin(t, log, map[string]string{"gpg": `echo "gpg (GnuPG) 2.5.24"; [ -n "$GNUPGHOME" ] && [ -d "$GNUPGHOME" ] && [ -z "$(ls -A "$GNUPGHOME")" ] && echo EMPTY-HOME >> '` + log + `'`})
	before := tree(t, home)
	out, err := (OS{HomeDir: home}).Run(context.Background(), GPGVersion)
	if err != nil || !strings.Contains(out, "2.5.24") {
		t.Fatalf("gpg --version = %q, %v", out, err)
	}
	b, _ := os.ReadFile(log)
	if !strings.Contains(string(b), "gpg --version") || !strings.Contains(string(b), "EMPTY-HOME") {
		t.Errorf("gpg --version did not run in an empty GNUPGHOME of its own:\n%s", b)
	}
	if strings.Contains(string(b), "GNUPGHOME="+filepath.Join(home, ".gnupg")) {
		t.Errorf("gpg --version ran against the real ~/.gnupg:\n%s", b)
	}
	if strings.Join(before, "\n") != strings.Join(tree(t, home), "\n") {
		t.Errorf("gpg --version changed the home directory")
	}
}

func TestWindowsWithoutProgramDataHasNoSystemConfigPath(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("the %ProgramData% location exists only on Windows")
	}
	t.Setenv("ProgramData", "")
	if got := (OS{}).SystemSSHConfig(); got != "" {
		t.Errorf("SystemSSHConfig() = %q with no ProgramData; want \"\" (unknown), not a relative path", got)
	}
}
