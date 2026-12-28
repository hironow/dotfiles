package doctor

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/crypto-doctor/internal/host"
)

// plainFolder has no character with a meaning in ssh_config, in a glob or in an
// expansion of ssh.
var plainFolder = regexp.MustCompile(`^/[A-Za-z0-9/._+-]+$`)

// sshCommand is the only way to ssh in this file but for ssh -V. The configuration names dir
// without quotes, and an Include that ssh reads as a relative path is looked up
// in the real ~/.ssh, so there is no command for a dir that is not plain. -G
// prints the configuration and exits before ssh connects.
func sshCommand(ctx context.Context, ssh, dir, file, name string) (*exec.Cmd, error) {
	if !plainFolder.MatchString(dir) {
		return nil, fmt.Errorf("ssh is not started: it could read an Include below %q as a path in the real ~/.ssh; set TMPDIR to a folder with a plain path", dir)
	}
	cmd := exec.CommandContext(ctx, ssh, "-v", "-G", "-F", file, name)
	cmd.Env = []string{"HOME=" + dir, "LC_ALL=C"}
	return cmd, nil
}

func TestSSHIsNotStartedForAFolderItCouldMisread(t *testing.T) {
	const plain = "/var/folders/x1/T_-+.a/001"
	if cmd, err := sshCommand(t.Context(), "ssh", plain, plain+"/config", "h"); err != nil || cmd == nil {
		t.Errorf("a plain folder is refused: %v", err)
	}
	for _, dir := range []string{
		"", "tmp/x", "~/x", "/tmp/a b", "/tmp/a\tb", "/tmp/a\nb", "/tmp/#a", "/tmp/a=b", `/tmp/a"b`, "/tmp/a'b", `/tmp/a\b`,
		"/tmp/a*", "/tmp/a?", "/tmp/[a]", "/tmp/{a}", "/tmp/%d", "/tmp/${HOME}", "/tmp/日本",
	} {
		if cmd, err := sshCommand(t.Context(), "ssh", dir, dir+"/config", "h"); err == nil || cmd != nil {
			t.Errorf("ssh would start with an Include below %q", dir)
		}
	}
}

// runSSH runs ssh with file as its only configuration and returns what it
// prints; refused is an exit with an error. -v names each configuration file
// that ssh opens: one outside dir fails the test.
func runSSH(t *testing.T, ssh, dir, file, name string) (printed, said string, refused bool) {
	t.Helper()
	cmd, err := sshCommand(t.Context(), ssh, dir, file, name)
	if err != nil {
		t.Fatal(err)
	}
	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err = cmd.Run()
	if exit := new(exec.ExitError); err != nil && !errors.As(err, &exit) {
		t.Fatal(err)
	}
	opened := 0
	for line := range strings.Lines(stderr.String()) {
		if _, config, ok := strings.Cut(line, "Reading configuration data "); ok {
			opened++
			if !strings.HasPrefix(config, dir+"/") {
				t.Fatalf("ssh read a file outside %s: %s", dir, config)
			}
		}
	}
	if opened == 0 {
		t.Fatalf("ssh -v did not say which configuration it read:\n%s", stderr.String())
	}
	return stdout.String(), stderr.String(), err != nil
}

// sshReads is the list of key exchanges that the real ssh takes for name.
func sshReads(t *testing.T, ssh, dir, file, name string) []string {
	t.Helper()
	printed, said, refused := runSSH(t, ssh, dir, file, name)
	if refused {
		t.Fatalf("ssh refuses %s:\n%s", file, said)
	}
	for line := range strings.Lines(printed) {
		if list, ok := strings.CutPrefix(line, "kexalgorithms "); ok {
			return strings.Split(strings.TrimSpace(list), ",")
		}
	}
	t.Fatalf("ssh -G printed no kexalgorithms:\n%s", printed)
	return nil
}

// doctorReads is the list that crypto-doctor takes for name from the same file.
func doctorReads(t *testing.T, dir, file, name string, defaults []string) []string {
	t.Helper()
	r := &configReader{in: host.OS{HomeDir: dir}, unread: map[int][]string{}}
	r.read(file, dir, 0)
	if len(r.unread) > 0 || r.refused != "" {
		t.Errorf("crypto-doctor did not read %v and refuses %q", r.unread, r.refused)
	}
	c := judgeLines(r)
	for _, s := range c.specific {
		if label, value, _ := strings.Cut(s, ": KexAlgorithms "); labelNames(label, name) {
			return effective(value, defaults)
		}
	}
	return effective(c.value, defaults)
}

// labelNames reports whether each line of a label such as "Host foo* and Match
// host *bar" has a pattern for name.
func labelNames(label, name string) bool {
	for line := range strings.SplitSeq(label, " and ") {
		if !slices.ContainsFunc(strings.Fields(line)[1:], func(pattern string) bool {
			ok, _ := path.Match(pattern, name)
			return ok
		}) {
			return false
		}
	}
	return true
}

var sshVersion = regexp.MustCompile(`^OpenSSH_([0-9]+)\.([0-9]+)`)

// unfitVersion says why an ssh that answers -V with said is no reference here;
// "" when it is one. 9.2 is the oldest one that was compared: older ones can read ^,
// single quotes and the arguments of Include in another way, and could take an
// absolute Include for a relative one.
func unfitVersion(said string) string {
	if m := sshVersion.FindStringSubmatch(said); m != nil {
		major, errMajor := strconv.Atoi(m[1])
		minor, errMinor := strconv.Atoi(m[2])
		if errMajor == nil && errMinor == nil {
			if major < 9 || major == 9 && minor < 2 {
				return "this ssh is older than 9.2, the oldest one that was compared: " + m[0]
			}
			return ""
		}
	}
	return fmt.Sprintf("the version of ssh cannot be read from its answer to -V: %q", said)
}

func TestOnlyAnSSHThatWasComparedIsTheReference(t *testing.T) {
	for _, said := range []string{"OpenSSH_9.2p1 Debian-2+deb12u10, OpenSSL 3.0.22 25 Aug 2026\n", "OpenSSH_9.10p1", "OpenSSH_10.0p2, LibreSSL 3.3.6", "OpenSSH_10.6p1, LibreSSL 3.3.6"} {
		if why := unfitVersion(said); why != "" {
			t.Errorf("%q: %s", said, why)
		}
	}
	for said, want := range map[string]string{
		"OpenSSH_9.1p1, OpenSSL 3.0.7": "older than 9.2", "OpenSSH_8.10p1": "older than 9.2", "OpenSSH_6.6.1p1 Ubuntu-2ubuntu2": "older than 9.2",
		"": "cannot be read", "OpenSSH_10": "cannot be read", "Sun_SSH_2.4": "cannot be read", "usage: ssh 9.9": "cannot be read", "OpenSSH_99999999999999999999.1": "cannot be read",
	} {
		if why := unfitVersion(said); !strings.Contains(why, want) {
			t.Errorf("%q: %q, want a reason with %q", said, why, want)
		}
	}
}

// realSSH is the reference: the ssh on this machine, not a copy of its answers.
// ssh -V reads no configuration, and no other start of ssh comes before it.
func realSSH(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("a path with a drive letter can count as relative there, and ssh looks for a relative Include in the real ~/.ssh")
	}
	ssh, err := exec.LookPath("ssh")
	if err != nil {
		t.Skip("no ssh on PATH, and its answers are the reference of this test")
	}
	said, _ := exec.CommandContext(t.Context(), ssh, "-V").CombinedOutput()
	if why := unfitVersion(string(said)); why != "" {
		t.Skip(why)
	}
	return ssh
}

// ssh and crypto-doctor have to agree on which line stops ssh.
func TestTheRealSSHRefusesTheSameLines(t *testing.T) {
	ssh, dir := realSSH(t), t.TempDir()
	config := path.Join(dir, "config")
	for _, text := range []string{
		"KexAlgorithms \"ecdh-sha2-nistp256", "KexAlgorithms 'ecdh-sha2-nistp256", "KexAlgorithms \"\"", "KexAlgorithms", "KexAlgorithms =", "KexAlgorithms # none",
		"KexAlgorithms ecdh-sha2-nistp256 x", "KexAlgorithms ecdh-sha2-nistp256, ecdh-sha2-nistp384", "KexAlgorithms ecdh-sha2-nistp256,", "KexAlgorithms ,ecdh-sha2-nistp256",
		"KexAlgorithms +", "KexAlgorithms ^", "KexAlgorithms -", "KexAlgorithms nothing", "KexAlgorithms +nothing", "KexAlgorithms ^ecdh-sha2-nistp384,nothing", "KexAlgorithms -nothing", "KexAlgorithms +ecdh*", "KexAlgorithms -ecdh*",
		"Host foo\nKexAlgorithms nothing", "Host foo\nUser \"x", "KexAlgorithms ecdh-sha2-nistp256\nUser \"x", "KexAlgorithms ecdh-sha2-nistp256\nKexAlgorithms nothing",
		"KexAlgorithms ecdh-sha2-nistp256\nHost foo\nInclude DIR/bad\nHost *\nUser x", "KexAlgorithms ecdh-sha2-nistp256\nHost foo\nInclude DIR/none",
		"User \"x", "User", "User x # don't", "ProxyCommand sh -c 'x", "ProxyCommand sh -c it\\'s",
		"Host \"a", "Host", "Host \"\"", "Host a \"\"", "Host # none", "Match host \"a", "Match", "Match \"\"",
		"Include \"DIR/none", "Include DIR/none", "Include DIR/none \"\"",
	} {
		writeConfigs(t, dir, map[string]string{"config": text + "\n", "bad": "User \"x\n"})
		_, said, want := runSSH(t, ssh, dir, config, "other")
		r := &configReader{in: host.OS{HomeDir: dir}, unread: map[int][]string{}, known: []string{"ecdh-sha2-nistp256", "ecdh-sha2-nistp384"}}
		r.read(config, dir, 0)
		if got := judgeLines(r).refused != ""; got != want {
			t.Errorf("%q: ssh refuses it: %t, crypto-doctor: %t\n%s", text, want, got, said)
		}
	}
}

// DIR is a temporary folder, and each Include names it: ssh looks for a relative
// path in the real ~/.ssh.
func TestTheRealSSHReadsTheSameKeyExchange(t *testing.T) {
	ssh := realSSH(t)
	const (
		p256 = "KexAlgorithms ecdh-sha2-nistp256\n"
		p384 = "KexAlgorithms ecdh-sha2-nistp384\n"
		p521 = "KexAlgorithms ecdh-sha2-nistp521\n"
	)
	cases := []struct {
		name, config string
		a, b         string // DIR/inc/a (also DIR/my "dir/a=b) and DIR/inc/b
	}{
		{"a Host block ends with its file", "Include DIR/inc/*\n" + p256, "Host foo\n" + p384, ""},
		{"a Match block ends with its file", "Include DIR/inc/*\n" + p256, "Match host foo\n" + p384, ""},
		{"a block ends before the next file", "Include DIR/inc/*\n", "Host foo\n" + p384, p256},
		{"Host * in a Host block", "Host foo\nInclude DIR/inc/a\n", "Host *\n" + p256, ""},
		{"Match all in a Host block", "Host foo\nInclude DIR/inc/a\n", "Match all\n" + p256, ""},
		{"a Host block in a Host block", "Host foo*\nInclude DIR/inc/a\nHost *\n" + p256, "Host *r\n" + p384, ""},
		{"an Include in an Include", "Host foo*\nInclude DIR/inc/a\n" + p256, "Host *bar\nInclude DIR/inc/b\n" + p384, "Host *\n" + p521},
		{"a block goes on after its Include", "Host foo\nInclude DIR/inc/a\n" + p256, "Host foobar\n" + p384, ""},
		{"the first value of a block is in its Include", "Host foo\nInclude DIR/inc/a\n" + p256 + "Host *\n" + p521, "Host *\n" + p384, ""},
		{"tabs", "Host\tfoo\n\tKexAlgorithms\tecdh-sha2-nistp256\nHost\t*\n\tInclude\tDIR/inc/a\n", p384, ""},
		{"a tab after Match", "Host foo\nMatch\tall\n" + p256, "", ""},
		{"equals signs", "Host=foo\nKexAlgorithms = ecdh-sha2-nistp256\nHost = *\nKexAlgorithms\t=\tecdh-sha2-nistp384\n", "", ""},
		{"double quotes", "Host \"foo\"\nKexAlgorithms \"^ecdh-sha2-nistp521\"\nHost \"*\"\nInclude \"DIR/my \\\"dir/a=b\"\n", p384, ""},
		{"single quotes", "Host 'foo'\nKexAlgorithms '^ecdh-sha2-nistp521'\nHost '*'\nInclude 'DIR/my \"dir/a=b'\n", p384, ""},
		{"a quoted keyword", "\"KexAlgorithms\" ecdh-sha2-nistp256\n", "", ""},
		{"escapes", "Include DIR/my\\ \\\"dir/a=b\n", p384, ""},
		{"trailing comments", "Host foo # one\nKexAlgorithms ecdh-sha2-nistp256 # note\nHost * # all\nInclude DIR/inc/a # more\n", p384, ""},
	}
	empty := t.TempDir()
	writeConfigs(t, empty, map[string]string{"config": ""})
	defaults := sshReads(t, ssh, empty, path.Join(empty, "config"), "other")
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			writeConfigs(t, dir, map[string]string{"config": c.config, "inc/a": c.a, "inc/b": c.b, `my "dir/a=b`: c.a})
			config := path.Join(dir, "config")
			for _, name := range []string{"foo", "foobar", "other"} {
				want := sshReads(t, ssh, dir, config, name)
				if got := doctorReads(t, dir, config, name, defaults); !slices.Equal(got, want) {
					t.Errorf("for %s ssh reads %v and crypto-doctor %v", name, want, got)
				}
			}
		})
	}
}

// writeConfigs writes each file under dir, with dir in the place of DIR. ssh
// refuses an included file that others can write.
func writeConfigs(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, text := range files {
		for line := range strings.Lines(text) {
			if strings.Contains(line, "Include") && !strings.Contains(line, "DIR/") {
				t.Fatalf("this Include can reach the real ~/.ssh: %s", line)
			}
		}
		file := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(strings.ReplaceAll(text, "DIR", dir)), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}
