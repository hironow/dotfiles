package binarypath_test

import (
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/agent-hooks/internal/binarypath"
)

const (
	posixLink    = "/home/a b/.local/share/dotfiles/agent-hooks/current/work-a/agent-hook"
	posixRelease = "/data/dotfiles/agent-hooks/releases/0123456789ab/agent-hook"
	windowsLink  = `C:\Users\a b\.local\share\dotfiles\agent-hooks\current\codex\agent-hook.exe`
)

var (
	stable = []string{"stable"}
	both   = []string{"stable", "release"}
)

func TestAPathOfTheLayoutIsAllowed(t *testing.T) {
	for _, test := range []struct {
		name, binary, os, shell string
		layouts                 []string
	}{
		{"a stable link", posixLink, "linux", "exec", stable},
		{"a stable link at the root of a disk", "/dotfiles/agent-hooks/current/a/agent-hook", "darwin", "sh", stable},
		{"a release where the definition allows one", posixRelease, "linux", "sh", both},
		{"a Windows link", windowsLink, "windows", "powershell", stable},
		{"a Windows link with slashes", strings.ReplaceAll(windowsLink, `\`, "/"), "windows", "cmd", stable},
		{"a quote, which every shell form escapes", "/it's/dotfiles/agent-hooks/current/a/agent-hook", "linux", "sh", stable},
		{"what only another shell expands", "/$x%!*[?]/dotfiles/agent-hooks/current/a/agent-hook", "linux", "sh", stable},
		{"what only PowerShell expands, in cmd", `C:\[a]\dotfiles\agent-hooks\current\a\agent-hook.exe`, "windows", "cmd", stable},
	} {
		if err := binarypath.Check(test.binary, test.os, test.shell, test.layouts); err != nil {
			t.Errorf("%s: %v", test.name, err)
		}
	}
}

func TestAnyOtherPathIsRefusedWithItsReason(t *testing.T) {
	const inLayout = "/dotfiles/agent-hooks/current/a/agent-hook"
	for _, test := range []struct {
		name, binary, os, shell string
		layouts                 []string
		reason                  string
	}{
		{"the last control character", "/a\x1f" + inLayout, "linux", "sh", stable, "control character"},
		{"delete", "/a\x7f" + inLayout, "linux", "sh", stable, "control character"},
		{"a relative POSIX path", strings.TrimPrefix(posixLink, "/"), "linux", "sh", stable, "must be absolute"},
		{"a POSIX path with a suffix", posixLink + ".exe", "linux", "sh", stable, "must not end in .exe"},
		{"a network path", `\\host\share` + strings.TrimPrefix(windowsLink, "C:"), "windows", "powershell", stable, "drive letter"},
		{"a Windows path without a suffix", strings.TrimSuffix(windowsLink, ".exe"), "windows", "powershell", stable, "must end in .exe"},
		{"a placeholder of Claude", "/${x}" + inLayout, "linux", "exec", stable, "placeholder"},
		{"a variable of cmd", `C:\%x%\dotfiles\agent-hooks\current\a\agent-hook.exe`, "windows", "cmd", stable, "cmd binary path"},
		{"a wildcard of PowerShell", `C:\[a]\dotfiles\agent-hooks\current\a\agent-hook.exe`, "windows", "powershell", stable, "PowerShell binary path"},
		{"a release where only a link is allowed", posixRelease, "linux", "sh", stable, "the home's stable link"},
		{"eleven digits", strings.Replace(posixRelease, "0123456789ab", "0123456789a", 1), "linux", "sh", both, "releases/<12+ lowercase hex>"},
		{"a home in capitals", strings.Replace(posixLink, "work-a", "Work-a", 1), "linux", "sh", stable, "the home's stable link"},
		{"another program", posixLink + "s", "linux", "sh", stable, "the home's stable link"},
		{"a folder that only ends in the name", "/mydotfiles/agent-hooks/current/a/agent-hook", "linux", "sh", stable, "the home's stable link"},
		{"backslashes on POSIX", "/" + strings.ReplaceAll(inLayout, "/", `\`), "linux", "sh", stable, "the home's stable link"},
	} {
		err := binarypath.Check(test.binary, test.os, test.shell, test.layouts)
		if err == nil || !strings.Contains(err.Error(), test.reason) {
			t.Errorf("%s: %v, want a refusal with %q", test.name, err, test.reason)
		}
	}
}
