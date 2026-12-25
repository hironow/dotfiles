package shellchoice_test

import (
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/agent-hooks/internal/shellchoice"
)

func TestChooseLooksInCodexsOrder(t *testing.T) {
	const (
		desktop    = `C:\Users\u\AppData\Local\Programs\Codex\resources\pwsh.exe`
		pathPwsh   = `C:\tools\pwsh.exe`
		pathOld    = `C:\old\powershell.exe`
		pwsh       = `C:\Program Files\PowerShell\7\pwsh.exe`
		powershell = `C:\Windows\System32\WindowsPowerShell\v1.0\powershell.exe`
	)
	all := shellchoice.Installed()
	for name, c := range map[string]struct {
		machine shellchoice.Machine
		want    string
	}{
		"the named one first":              {shellchoice.Machine{Named: desktop, Pwsh: pathPwsh, PowerShell: pathOld, Files: all}, desktop},
		"then pwsh on PATH":                {shellchoice.Machine{Pwsh: pathPwsh, PowerShell: pathOld, Files: all}, pathPwsh},
		"then the installed pwsh":          {shellchoice.Machine{PowerShell: pathOld, Files: all}, pwsh},
		"then powershell on PATH":          {shellchoice.Machine{PowerShell: pathOld, Files: []string{powershell}}, pathOld},
		"then the one of Windows":          {shellchoice.Machine{Files: []string{powershell}}, powershell},
		"else none":                        {shellchoice.Machine{}, ""},
		"named in capitals":                {shellchoice.Machine{Named: `d:/PwSh.EXE`, Pwsh: pathPwsh}, `d:/PwSh.EXE`},
		"named on a share":                 {shellchoice.Machine{Named: `\\server\share\pwsh.exe`, Pwsh: pathPwsh}, pathPwsh},
		"named from the drive's directory": {shellchoice.Machine{Named: `C:pwsh.exe`, Pwsh: pathPwsh}, pathPwsh},
		"another program":                  {shellchoice.Machine{Named: `C:\tools\bash.exe`, Pwsh: pathPwsh}, pathPwsh},
		"a program with a longer name":     {shellchoice.Machine{Named: `C:\tools\mypwsh.exe`, Pwsh: pathPwsh}, pathPwsh},
		"the Store's":                      {shellchoice.Machine{Named: `C:\Program Files\WindowsApps\Microsoft.PowerShell_7.6.0_x64\pwsh.exe`, Pwsh: pathPwsh}, pathPwsh},
		"the Store's, by its alias":        {shellchoice.Machine{Named: `C:\Users\u\AppData\Local\Microsoft\WindowsApps\pwsh.exe`, Pwsh: pathPwsh}, pathPwsh},
		"another app of the Store":         {shellchoice.Machine{Named: `C:\Program Files\WindowsApps\OpenAI.Codex_1\pwsh.exe`, Pwsh: pathPwsh}, `C:\Program Files\WindowsApps\OpenAI.Codex_1\pwsh.exe`},
	} {
		if got := shellchoice.Choose(c.machine); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

func TestTheProbeIsStartedAsAHookIs(t *testing.T) {
	argv := shellchoice.Probe(`C:\a b\pwsh.exe`, "token-1")
	if len(argv) != 4 || argv[0] != `C:\a b\pwsh.exe` || argv[1] != "-NoProfile" || argv[2] != "-Command" || strings.Count(argv[3], "'token-1'") != 2 {
		t.Errorf("%q", argv)
	}
}

func TestOnlyTheTokenAloneIsClean(t *testing.T) {
	const shell = `C:\pwsh.exe`
	for name, c := range map[string]struct{ shell, output, failure, want string }{
		"the token":          {shell, "token", "", ""},
		"no shell":           {"", "", "", "no PowerShell found"},
		"it failed":          {shell, "token", "exit 1\n", shell + " does not run a command: exit 1"},
		"something before":   {shell, "hello\ntoken", "", "cleanly"},
		"a line end after":   {shell, "token\r\n", "", "cleanly"},
		"it kept the input":  {shell, "stdin", "", "cleanly"},
		"it wrote nothing":   {shell, "", "", "cleanly"},
		"no shell, no token": {"", "token", "", "no PowerShell found"},
	} {
		got := shellchoice.Unready(c.shell, c.output, c.failure, "token")
		if (got == "") != (c.want == "") || !strings.Contains(got, c.want) || strings.HasSuffix(got, "\n") {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}
