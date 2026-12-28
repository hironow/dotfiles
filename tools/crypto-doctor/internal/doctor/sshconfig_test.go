package doctor

import (
	"context"
	"errors"
	"io/fs"
	"slices"
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/crypto-doctor/fake"
	"github.com/hironow/dotfiles/tools/crypto-doctor/internal/host"
)

// What OpenSSH 10 offers by default (ssh -F none -G) and supports (ssh -Q kex).
const (
	defaults10  = "kexalgorithms mlkem768x25519-sha256,sntrup761x25519-sha512,sntrup761x25519-sha512@openssh.com,curve25519-sha256,ecdh-sha2-nistp256\n"
	supported10 = "mlkem768x25519-sha256\nsntrup761x25519-sha512\nsntrup761x25519-sha512@openssh.com\ncurve25519-sha256\necdh-sha2-nistp256\ndiffie-hellman-group14-sha256\ndiffie-hellman-group14-sha1\n"
	// A release that supports sntrup761 but does not use it by default (as
	// before 9.0, which made it the default).
	defaults89  = "kexalgorithms curve25519-sha256,curve25519-sha256@libssh.org,ecdh-sha2-nistp256,sntrup761x25519-sha512@openssh.com\n"
	supported89 = "curve25519-sha256\ncurve25519-sha256@libssh.org\necdh-sha2-nistp256\nsntrup761x25519-sha512@openssh.com\n"
	// A release with no post-quantum key exchange at all.
	defaults84  = "kexalgorithms curve25519-sha256,ecdh-sha2-nistp256\n"
	supported84 = "curve25519-sha256\necdh-sha2-nistp256\n"
)

func sshWith(t *testing.T, user, system, defaults, supported string) []Finding {
	t.Helper()
	files := map[string]string{"/home/u/.ssh/id_ed25519.pub": ed25519Pub}
	if user != "" {
		files["/home/u/.ssh/config"] = user
	}
	if system != "" {
		files["/etc/ssh/ssh_config"] = system
	}
	cmds := map[host.Cmd]string{}
	if defaults != "" {
		cmds[host.SSHDefaultKex] = defaults
	}
	if supported != "" {
		cmds[host.SSHQueryKex] = supported
	}
	return CollectSSH(context.Background(), &fake.Inspector{OS: "linux", HomeDir: "/home/u", Files: files, Cmds: cmds})
}

func userConfig(fs []Finding) *Finding { return find(fs, "crypto-ssh-config", "~/.ssh/config") }

func TestKexAlgorithmsInTheUserConfig(t *testing.T) {
	cases := []struct {
		name, config, level string
	}{
		{"no setting keeps the default hybrid", "Host *\n  ForwardAgent no\n", "OK"},
		{"a pinned list without a hybrid", "Host *\n  KexAlgorithms curve25519-sha256,diffie-hellman-group14-sha256\n", "WARN"},
		{"the keyword is case-insensitive and takes =", "kexalgorithms=curve25519-sha256\n", "WARN"},
		{"a pinned list with the hybrid first", "KexAlgorithms mlkem768x25519-sha256,curve25519-sha256\n", "OK"},
		{"a pinned list with the hybrid after a classical one", "KexAlgorithms curve25519-sha256,mlkem768x25519-sha256\n", "WARN"},
		{"removing one hybrid keeps the other first", "KexAlgorithms -sntrup761x25519-sha512*\n", "OK"},
		{"removing every hybrid", "KexAlgorithms -mlkem768x25519-sha256,sntrup761x25519-sha512*\n", "WARN"},
		{"removing them with wildcards", "KexAlgorithms -*mlkem*,sntrup*\n", "WARN"},
		{"appending keeps the hybrid first", "KexAlgorithms +diffie-hellman-group14-sha256\n", "OK"},
		{"prepending a classical one puts it first", "KexAlgorithms ^curve25519-sha256\n", "WARN"},
		{"prepending the hybrid", "KexAlgorithms ^mlkem768x25519-sha256\n", "OK"},
		{"the first value wins", "KexAlgorithms mlkem768x25519-sha256\nKexAlgorithms curve25519-sha256\n", "OK"},
		{"a comment is not a setting", "# KexAlgorithms curve25519-sha256\n", "OK"},
		{"a tab after the keyword", "KexAlgorithms\tcurve25519-sha256\n", "WARN"},
		{"a quoted value", "KexAlgorithms \"+diffie-hellman-group14-sha256\"\n", "OK"},
		{"a tab after Host", "Host foo\nHost\t*\n  KexAlgorithms curve25519-sha256\n", "WARN"},
		{"a tab after Match", "Host foo\nMatch\tall\n  KexAlgorithms curve25519-sha256\n", "WARN"},
		{"a quoted *", "Host \"*\"\n  KexAlgorithms curve25519-sha256\n", "WARN"},
		{"a comment after Host *", "Host * # every host\n  KexAlgorithms curve25519-sha256\n", "WARN"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := userConfig(sshWith(t, c.config, "", defaults10, supported10))
			if f == nil || f.Level != c.level {
				t.Errorf("level = %+v, want %s", f, c.level)
			}
		})
	}
}

func TestAWarnSaysWhatToWrite(t *testing.T) {
	f := userConfig(sshWith(t, "KexAlgorithms curve25519-sha256\n", "", defaults10, supported10))
	if f == nil || !strings.Contains(f.Detail, "curve25519-sha256") || !strings.Contains(f.Detail, "mlkem768x25519-sha256") {
		t.Errorf("the WARN does not name what is offered first and the hybrid to put first: %+v", f)
	}
}

func TestOneHostsExceptionIsNotAWarnForTheFile(t *testing.T) {
	fs := sshWith(t, "Host legacy-box\n  KexAlgorithms diffie-hellman-group14-sha1\nHost *\n  ForwardAgent no\n", "", defaults10, supported10)
	for _, f := range fs {
		if f.Level == "WARN" {
			t.Errorf("a one-host exception warned: %s", f)
		}
	}
	if f := userConfig(fs); f == nil || f.Level != "OK" {
		t.Errorf("the other hosts keep the hybrid, so the file is OK: %+v", fs)
	}
	if f := find(fs, "crypto-ssh-config", "Host legacy-box"); f == nil || f.Level != "INFO" {
		t.Errorf("the host-specific setting is not named as INFO: %+v", fs)
	}
	if f := userConfig(sshWith(t, "Host *\n  KexAlgorithms curve25519-sha256\n", "", defaults10, supported10)); f == nil || f.Level != "WARN" {
		t.Errorf("Host * applies to every host, so it is a WARN: %+v", f)
	}
}

func TestATopLevelValueOverridesLaterHostBlocks(t *testing.T) {
	fs := sshWith(t, "KexAlgorithms mlkem768x25519-sha256\nHost legacy-box\n  KexAlgorithms diffie-hellman-group14-sha1\n", "", defaults10, supported10)
	if find(fs, "crypto-ssh-config", "Host legacy-box") != nil {
		t.Errorf("a Host block after a top-level value has no effect, so it is not reported: %+v", fs)
	}
}

func TestOldOpenSSHIsNotOK(t *testing.T) {
	// Supports a hybrid but does not use it: the user config can fix it.
	f := userConfig(sshWith(t, "", "", defaults89, supported89))
	if f == nil || f.Level != "WARN" || !strings.Contains(f.Detail, "^sntrup761x25519-sha512@openssh.com") {
		t.Errorf("an ssh with a supported but not default hybrid is not WARN with the line to add: %+v", f)
	}
	// No hybrid at all: only an update fixes it.
	f = userConfig(sshWith(t, "", "", defaults84, supported84))
	if f == nil || f.Level != "INFO" || !strings.Contains(f.Detail, "update OpenSSH") {
		t.Errorf("an ssh with no hybrid is not INFO asking for an update: %+v", f)
	}
	// ssh not available: not assessed, never OK.
	f = userConfig(sshWith(t, "", "", "", ""))
	if f == nil || f.Level != "INFO" || !strings.Contains(f.Detail, "not available") {
		t.Errorf("no ssh is not INFO: %+v", f)
	}
}

// ssh reads ~/.ssh/config, then the system file, then its built-in defaults,
// and the first value it finds wins.
func TestTheSystemConfigCountsWhenTheUserSetsNothing(t *testing.T) {
	f := userConfig(sshWith(t, "", "KexAlgorithms curve25519-sha256\n", defaults10, supported10))
	if f == nil || f.Level != "WARN" || !strings.Contains(f.Detail, "/etc/ssh/ssh_config") || !strings.Contains(f.Detail, "^mlkem768x25519-sha256") {
		t.Errorf("a system file pinning a classical list is not a WARN naming it and the line to add: %+v", f)
	}
	f = userConfig(sshWith(t, "KexAlgorithms ^mlkem768x25519-sha256\n", "KexAlgorithms curve25519-sha256\n", defaults10, supported10))
	if f == nil || f.Level != "OK" {
		t.Errorf("a user value wins over the system file: %+v", f)
	}
	// The system file starts at the top level again, whatever block the user's ended in.
	f = userConfig(sshWith(t, "Host legacy-box\n  User x\n", "KexAlgorithms curve25519-sha256\n", defaults10, supported10))
	if f == nil || f.Level != "WARN" || !strings.Contains(f.Detail, "/etc/ssh/ssh_config") {
		t.Errorf("a top-level value of the system file was read as part of the user's last Host block: %+v", f)
	}
}

func TestIncludesAreFollowed(t *testing.T) {
	m := &fake.Inspector{OS: "linux", HomeDir: "/home/u", Files: map[string]string{
		"/etc/ssh/ssh_config":                  "Include /etc/ssh/ssh_config.d/*.conf\n",
		"/etc/ssh/ssh_config.d/50-policy.conf": "KexAlgorithms curve25519-sha256\n",
		"/etc/ssh/ssh_config.d/README":         "KexAlgorithms nothing\n",
	}, Cmds: map[host.Cmd]string{host.SSHDefaultKex: defaults10, host.SSHQueryKex: supported10}}
	f := userConfig(CollectSSH(context.Background(), m))
	if f == nil || f.Level != "WARN" || !strings.Contains(f.Detail, "/etc/ssh/ssh_config.d/50-policy.conf") {
		t.Errorf("a value in an included system file is not found: %+v", f)
	}
	m.Files["/home/u/.ssh/config"] = "Include config.d/*\n"
	m.Files["/home/u/.ssh/config.d/pq"] = "KexAlgorithms mlkem768x25519-sha256\n"
	if f := userConfig(CollectSSH(context.Background(), m)); f == nil || f.Level != "OK" || !strings.Contains(f.Detail, "~/.ssh/config.d/pq") {
		t.Errorf("a relative Include of ~/.ssh/config is not read from ~/.ssh: %+v", f)
	}
}

func TestAnIncludeThatCannotBeReadIsNotOK(t *testing.T) {
	f := userConfig(sshWith(t, "Include /etc/ssh/*/x.conf\n", "", defaults10, supported10))
	if f == nil || f.Level != "INFO" || !strings.Contains(f.Detail, "/etc/ssh/*/x.conf") {
		t.Errorf("an Include with a wildcard in a directory is not INFO naming it: %+v", f)
	}
	// After the value is found, an unread Include does not matter.
	f = userConfig(sshWith(t, "KexAlgorithms ^mlkem768x25519-sha256\nInclude /etc/ssh/*/x.conf\n", "", defaults10, supported10))
	if f == nil || f.Level != "OK" {
		t.Errorf("an Include after the value is found made it unverified: %+v", f)
	}
}

func TestAnUnreadableUserConfigIsNotOK(t *testing.T) {
	m := &fake.Inspector{
		OS: "linux", HomeDir: "/home/u",
		Files:    map[string]string{"/home/u/.ssh/id_ed25519.pub": ed25519Pub, "/home/u/.ssh/config": "x"},
		ReadErrs: map[string]error{"/home/u/.ssh/config": errors.New("permission denied")},
		Cmds:     map[host.Cmd]string{host.SSHDefaultKex: defaults10, host.SSHQueryKex: supported10},
	}
	if f := userConfig(CollectSSH(context.Background(), m)); f == nil || f.Level != "INFO" || !strings.Contains(f.Detail, "permission denied") {
		t.Errorf("an unreadable ~/.ssh/config is judged like a missing one: %+v", f)
	}
}

func TestWindowsReadsItsOwnSystemConfig(t *testing.T) {
	m := &fake.Inspector{OS: "windows", HomeDir: "C:/Users/u", SystemConfig: "C:/ProgramData/ssh/ssh_config", Files: map[string]string{
		"C:/ProgramData/ssh/ssh_config": "KexAlgorithms curve25519-sha256\n",
		"/etc/ssh/ssh_config":           "KexAlgorithms mlkem768x25519-sha256\n",
	}, Cmds: map[host.Cmd]string{host.SSHDefaultKex: defaults10, host.SSHQueryKex: supported10}}
	f := userConfig(CollectSSH(context.Background(), m))
	if f == nil || f.Level != "WARN" || !strings.Contains(f.Detail, "C:/ProgramData/ssh/ssh_config") {
		t.Errorf("Windows does not read %%ProgramData%%\\ssh\\ssh_config: %+v", f)
	}
}

func TestNoSSHDirectoryStillJudgesTheKeyExchange(t *testing.T) {
	m := &fake.Inspector{OS: "linux", HomeDir: "/home/u", Cmds: map[host.Cmd]string{host.SSHDefaultKex: defaults89, host.SSHQueryKex: supported89}}
	fs := CollectSSH(context.Background(), m)
	if f := userConfig(fs); f == nil || f.Level != "WARN" {
		t.Errorf("a machine with no ~/.ssh and an ssh that can be fixed is not WARN: %+v", fs)
	}
	if find(fs, "crypto-ssh-kex", "") == nil {
		t.Errorf("no crypto-ssh-kex line without ~/.ssh: %+v", fs)
	}
}

func TestAHostBlockAfterHostStarIsNotReported(t *testing.T) {
	fs := sshWith(t, "Host *\n  KexAlgorithms mlkem768x25519-sha256\nHost legacy-box\n  KexAlgorithms diffie-hellman-group14-sha1\n", "", defaults10, supported10)
	if find(fs, "crypto-ssh-config", "Host legacy-box") != nil {
		t.Errorf("a Host block after a Host * value has no effect, so it is not reported: %+v", fs)
	}
}

// ADR-0066 D2: what is not checked is never OK.
func TestAnIncludeOfNothingIsFine(t *testing.T) {
	// ssh ignores an Include that matches no file.
	if f := userConfig(sshWith(t, "Include ~/.ssh/config.d/*\nHost *\n  ForwardAgent no\n", "", defaults10, supported10)); f == nil || f.Level != "OK" {
		t.Errorf("an Include that matches nothing changed the verdict: %+v", f)
	}
	if f := userConfig(sshWith(t, "Include x\nKexAlgorithms curve25519-sha256\n", "", defaults10, supported10)); f == nil || f.Level != "WARN" {
		t.Errorf("a bad setting next to an Include is not WARN anymore: %+v", f)
	}
}

func TestATruncatedFileIsNotOK(t *testing.T) {
	big := strings.Repeat("# padding padding padding padding padding\n", host.MaxHead/40+10)
	f := userConfig(sshWith(t, big, "", defaults10, supported10))
	if f == nil || f.Level != "INFO" || !strings.Contains(f.Detail, "16 KiB") {
		t.Errorf("a file longer than what is read is not INFO saying so: %+v", f)
	}
}

func TestKexFindingUsesTheDefaultOrder(t *testing.T) {
	if f := find(sshWith(t, "", "", defaults10, supported10), "crypto-ssh-kex", "mlkem768x25519-sha256"); f == nil || f.Level != "OK" {
		t.Errorf("a default hybrid is not OK")
	}
	if f := find(sshWith(t, "", "", defaults89, supported89), "crypto-ssh-kex", "not by default"); f == nil || f.Level != "INFO" {
		t.Errorf("a supported but not default hybrid is not INFO")
	}
}

// ssh's glob does not match a leading dot with a wildcard, and skips
// directories; a swap file of an editor must not count.
func TestIncludeGlobSkipsDotFilesAndDirectories(t *testing.T) {
	m := &fake.Inspector{OS: "linux", HomeDir: "/home/u", Files: map[string]string{
		"/home/u/.ssh/config":                       "Include config.d/*\n",
		"/home/u/.ssh/config.d/.50-policy.conf.swp": "KexAlgorithms curve25519-sha256\n",
		"/home/u/.ssh/config.d/sub/x":               "KexAlgorithms curve25519-sha256\n",
	}, Cmds: map[host.Cmd]string{host.SSHDefaultKex: defaults10, host.SSHQueryKex: supported10}}
	if f := userConfig(CollectSSH(context.Background(), m)); f == nil || f.Level != "OK" {
		t.Errorf("a dot file or a directory matched by Include config.d/* was read: %+v", f)
	}
}

func TestAnUnreadFileNamesNoAbsolutePath(t *testing.T) {
	m := &fake.Inspector{
		OS: "linux", HomeDir: "/home/u",
		Files:    map[string]string{"/home/u/.ssh/config": "x"},
		ReadErrs: map[string]error{"/home/u/.ssh/config": &fs.PathError{Op: "open", Path: "/home/u/.ssh/config", Err: fs.ErrPermission}},
		Cmds:     map[host.Cmd]string{host.SSHDefaultKex: defaults10, host.SSHQueryKex: supported10},
	}
	f := userConfig(CollectSSH(context.Background(), m))
	if f == nil || strings.Contains(f.Detail, "/home/u") || !strings.Contains(f.Detail, "permission denied") {
		t.Errorf("an unread file is not named by ~ and the kind of error only: %+v", f)
	}
}

func TestAnUnknownSystemConfigIsNotOK(t *testing.T) {
	m := &fake.Inspector{
		OS: "windows", HomeDir: "C:/Users/u", SystemConfigUnknown: true,
		Cmds: map[host.Cmd]string{host.SSHDefaultKex: defaults10, host.SSHQueryKex: supported10},
	}
	if f := userConfig(CollectSSH(context.Background(), m)); f == nil || f.Level != "INFO" || !strings.Contains(f.Detail, "system ssh_config") {
		t.Errorf("a system ssh_config whose location is unknown was skipped silently: %+v", f)
	}
}

func TestAWarnFromAnIncludedFileSaysToWriteAboveTheInclude(t *testing.T) {
	m := &fake.Inspector{OS: "linux", HomeDir: "/home/u", Files: map[string]string{
		"/home/u/.ssh/config":          "Include config.d/*\n",
		"/home/u/.ssh/config.d/policy": "KexAlgorithms curve25519-sha256\n",
	}, Cmds: map[host.Cmd]string{host.SSHDefaultKex: defaults10, host.SSHQueryKex: supported10}}
	f := userConfig(CollectSSH(context.Background(), m))
	if f == nil || f.Level != "WARN" || !strings.Contains(f.Detail, "above every Include and Host line") {
		t.Errorf("the WARN does not say to write the line above the Include: %+v", f)
	}
}

// ssh goes back to the block around an Include after each file it reads, and a
// block in that file can only narrow the block around it.
func TestABlockAndAnIncludeKeepTheirOwnHosts(t *testing.T) {
	const classical = "KexAlgorithms curve25519-sha256\n"
	cases := []struct {
		name, config, a, b string // ~/.ssh/config, ~/.ssh/config.d/a and /b
		level              string
		specific           string // what is named as set for some hosts only
	}{
		{"a Host block ends with its file", "Include config.d/*\n" + classical, "Host work\n", "", "WARN", ""},
		{"a Match block ends with its file", "Include config.d/*\n" + classical, "Match user x\n", "", "WARN", ""},
		{"it ends before the next file of the same Include", "Include config.d/*\n", "Host work\n", classical, "WARN", ""},
		{"a tab and quotes in the Include line", "Include\t\"config.d/*\"\n", classical, "", "WARN", ""},
		{"Host * in a Host block is for that host", "Host foo\nInclude config.d/*\n", "Host *\n" + classical, "", "OK", "Host foo: KexAlgorithms"},
		{"Match all in a Host block is for that host", "Host foo\nInclude config.d/*\n", "Match all\n" + classical, "", "OK", "Host foo: KexAlgorithms"},
		{"both blocks have to match", "Host foo*\nInclude config.d/*\n", "Host *bar\n" + classical, "", "OK", "Host foo* and Host *bar: KexAlgorithms"},
		{"the block around the Include goes on after it", "Host foo\nInclude config.d/*\n" + classical, "Host bar\n", "", "OK", "Host foo: KexAlgorithms"},
		{"the first value of the block wins inside the Include", "Host foo\nKexAlgorithms ecdh-sha2-nistp256\nInclude config.d/*\n", "Host bar\n" + classical, "", "OK", "Host foo: KexAlgorithms ecdh-sha2-nistp256. "},
		{"the first value of the block wins after the Include", "Host foo\nInclude config.d/*\n" + classical, "Host *\nKexAlgorithms ecdh-sha2-nistp256\n", "", "OK", "Host foo: KexAlgorithms ecdh-sha2-nistp256. "},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m := &fake.Inspector{OS: "linux", HomeDir: "/home/u", Files: map[string]string{
				"/home/u/.ssh/config": c.config, "/home/u/.ssh/config.d/a": c.a, "/home/u/.ssh/config.d/b": c.b,
			}, Cmds: map[host.Cmd]string{host.SSHDefaultKex: defaults10, host.SSHQueryKex: supported10}}
			fs := CollectSSH(context.Background(), m)
			if f := userConfig(fs); f == nil || f.Level != c.level {
				t.Errorf("for every host: %+v, want %s", f, c.level)
			}
			f := find(fs, "crypto-ssh-config", "These apply to those hosts only")
			if (f != nil) != (c.specific != "") || f != nil && (f.Level != "INFO" || !strings.Contains(f.Detail, "~/.ssh/config: "+c.specific)) {
				t.Errorf("for some hosts: %+v, want INFO %q", f, c.specific)
			}
		})
	}
}

// ssh stops with an error at each of these lines, wherever they stand.
func TestALineThatSSHRefusesIsNotJudged(t *testing.T) {
	const hybrid, classical = "KexAlgorithms mlkem768x25519-sha256\n", "KexAlgorithms curve25519-sha256\n"
	for _, line := range []string{
		`KexAlgorithms "mlkem768x25519-sha256`,
		"KexAlgorithms 'curve25519-sha256",
		`KexAlgorithms ""`,
		"KexAlgorithms",
		"KexAlgorithms =",
		"KexAlgorithms # none",
		"KexAlgorithms +",
		"KexAlgorithms mlkem768x25519-sha256, curve25519-sha256",
		"KexAlgorithms mlkem768x25519-sha265",
		"KexAlgorithms ^mlkem768x25519-sha265",
		`User "x`,
		"User",
		`Host "a`,
		`Host a ""`,
		`Match ""`,
		`Match user ""`,
		`Include ""`,
	} {
		for _, rest := range []string{hybrid, classical} {
			for where, config := range map[string]string{
				"line 2 of ~/.ssh/config": "Host foo\n" + line + "\nHost *\n" + rest,
				"line 3 of ~/.ssh/config": rest + "Host foo\n" + line + "\n" + `User "a second one` + "\n",
			} {
				f := userConfig(sshWith(t, config, "", defaults10, supported10))
				if f == nil || f.Level != "INFO" || !strings.Contains(f.Detail, "ssh refuses "+where+" ") || !strings.Contains(f.Detail, "not checked") {
					t.Errorf("%q: %+v", config, f)
				}
			}
		}
	}
	// It stops ssh in a file that is read after the value, too.
	for where, f := range map[string]*Finding{
		"line 1 of /etc/ssh/ssh_config": userConfig(sshWith(t, hybrid, "User \"x\n", defaults10, supported10)),
		"line 2 of ~/.ssh/other": userConfig(CollectSSH(context.Background(), &fake.Inspector{OS: "linux", HomeDir: "/home/u", Files: map[string]string{
			"/home/u/.ssh/config": hybrid + "Host foo\nInclude other missing/*/x\n", "/home/u/.ssh/other": "# x\nUser\n",
		}, Cmds: map[host.Cmd]string{host.SSHDefaultKex: defaults10, host.SSHQueryKex: supported10}})),
	} {
		if f == nil || f.Level != "INFO" || !strings.Contains(f.Detail, "ssh refuses "+where+" ") {
			t.Errorf("%s: %+v", where, f)
		}
	}
	// The real ssh 10.6 takes an empty tag and an empty command.
	for _, line := range []string{`Match tagged ""`, `Match !Tagged "" host x`, `Match command ""`} {
		if f := userConfig(sshWith(t, line+"\nUser x\nHost *\n"+hybrid, "", defaults10, supported10)); f == nil || f.Level != "OK" {
			t.Errorf("%q: %+v, want OK", line, f)
		}
	}
	// Without the list of ssh -Q kex no name is refused.
	if f := userConfig(sshWith(t, classical, "", defaults10, "")); f == nil || strings.Contains(f.Detail, "refuses") {
		t.Errorf("a name is refused though the names that ssh knows are not known: %+v", f)
	}
}

func TestTheLineAtTheReadLimitIsNotAValue(t *testing.T) {
	const cut = "KexAlgorithms mlkem768x25519"
	f := userConfig(sshWith(t, strings.Repeat("#", host.MaxHead-len(cut)-1)+"\n"+cut+"-sha256,x\n", "", defaults10, supported10))
	if f == nil || f.Level != "INFO" || !strings.Contains(f.Detail, "16 KiB") {
		t.Errorf("a line that is cut at the read limit was judged: %+v", f)
	}
}

// The answers are those of OpenSSH 10.6 (ssh -F <file> -G).
func TestSplitLine(t *testing.T) {
	cases := []struct {
		line, key string
		args      []string
	}{
		{"Host # none", "host", nil},
		{"Host a\tb  c", "host", []string{"a", "b", "c"}},
		{"User\t=\tx", "user", []string{"x"}},
		{"User==x", "user", []string{"=x"}},
		{"Include a=b", "include", []string{"a=b"}},
		{`"User" x`, "user", []string{"x"}},
		{`Include "my dir/a" 'my dir/b'`, "include", []string{"my dir/a", "my dir/b"}},
		{`Include my" dir/a"`, "include", []string{"my dir/a"}},
		{`Include "it's"`, "include", []string{"it's"}},
		{`Include my\ dir/a\"b\'c\\d`, "include", []string{`my dir/a"b'c\d`}},
		{`Include "my\ dir"`, "include", []string{`my\ dir`}},
		{`Include C:\ssh\`, "include", []string{`C:\ssh\`}},
		{"Host a#b # c", "host", []string{"a#b"}},
		{`Host "#a"`, "host", []string{"#a"}},
		{`Host "" a`, "host", []string{"", "a"}},
	}
	for _, c := range cases {
		if key, args, whole := splitLine(c.line); key != c.key || !slices.Equal(args, c.args) || !whole {
			t.Errorf("splitLine(%q) = %q, %q, %t; want %q, %q, true", c.line, key, args, whole, c.key, c.args)
		}
	}
	for _, line := range []string{"User", "User = ", `User "x`, "User 'x", `User x "`, `User "x\"`} {
		if _, _, whole := splitLine(line); whole {
			t.Errorf("splitLine(%q) is whole, and ssh refuses it", line)
		}
	}
}
