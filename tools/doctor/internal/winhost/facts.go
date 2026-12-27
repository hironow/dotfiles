package winhost

import (
	"slices"
	"strings"

	"github.com/hironow/dotfiles/tools/doctor/internal/machine"
)

// Facts is what the shell read on a native Windows host.
type Facts struct {
	// PersistedPath is the User and the Machine PATH that the registry keeps,
	// as PowerShell printed them, and MachinePath the Machine one alone.
	PersistedPath machine.Answer
	MachinePath   machine.Answer
	// PathEntries are the entries of the Machine PATH and where they lead.
	PathEntries []PathEntry
	// Git is the git on PATH, and GitExecPath the answer of
	// `git --exec-path`.
	Git         string
	GitExecPath machine.Answer
	Wsl         machine.WslProbe
	// Profile is the answer of scripts/ps_profile_facts.sh.
	Profile machine.Answer
	// AppData is where Windows keeps the settings of programs. UvToml says
	// that uv/uv.toml is in there.
	AppData    string
	UvToml     bool
	Jq         bool
	Shellcheck bool
	// Justfile is the text of the checkout's justfile, and Justs are all
	// copies of just on PATH, in its order.
	Justfile string
	Justs    []JustCopy
	// WinGetShims are the names in the folder that WinGet puts on PATH.
	WinGetShims []string
	// MiseWhich is the answer of `mise which <name>` for each managed CLI.
	MiseWhich map[string]machine.Answer
}

// Report judges a native Windows host.
func Report(facts Facts) []machine.Finding {
	return slices.Concat(
		MachinePath(pathOf(facts.MachinePath)),
		facts.git(),
		machine.WslRoots(machine.Host{OS: machine.Windows}, facts.Wsl),
		Profile(facts.Profile),
		UvHardening(facts.AppData != "" && facts.UvToml),
		UnixClis(facts.Jq, facts.Shellcheck),
		facts.Just(),
		WinGetShadow(linked(facts.WinGetShims), managed(facts.MiseWhich)),
	)
}

func (f Facts) git() []machine.Finding {
	root := gitRoot(f.Git, f.GitExecPath)
	if root == "" {
		return GitInstall(f.Git, root)
	}
	persisted := pathOf(f.PersistedPath)
	return slices.Concat(
		Cygpath(persisted, root+`\usr\bin`),
		GitCmd(persisted, root+`\cmd`),
		BashShadow(f.PathEntries, root+`\bin`),
	)
}

// gitRoot is the Git for Windows install that owns the git on PATH. The path
// of a shim (scoop's, for one) says nothing about the install, so that git
// says where its own programs are.
func gitRoot(git string, execPath machine.Answer) string {
	if root := GitRootFrom(git); root != "" {
		return root
	}
	return GitRootFromExecPath(execPath.Said())
}

// Entries are those of a PATH that PowerShell printed.
func Entries(path machine.Answer) []string { return SplitPath(pathOf(path)) }

func pathOf(answer machine.Answer) string {
	return strings.TrimSpace(strings.ReplaceAll(answer.Stdout, "\r", ""))
}

// PowerShell is where Windows keeps it. A session born from a broken Machine
// PATH has no System32 at all, and doctor must keep working exactly then.
func PowerShell(systemRoot string) string {
	if systemRoot == "" {
		systemRoot = `C:\Windows`
	}
	return systemRoot + `\System32\WindowsPowerShell\v1.0\powershell.exe`
}
