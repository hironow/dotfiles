// Command doctor reads this machine and reports what needs attention. No
// check writes: what writes to an agent home is agent-plugins and
// skills-lock, which are separate binaries of this module. Only
// `npm-rogue --prune` and `python-retired --prune` remove something, and only
// the two prune recipes start them.
//
// Every finding is one `LEVEL name - detail` line, with the fix commands and
// a checker's own output under it, and the run ends with a summary. doctor
// exits 1 when it printed an error.
//
// scripts/doctor.sh starts this binary. It never builds it: a tool that
// diagnoses a broken machine must not compile or download anything.
package main

import (
	"fmt"
	"io"
	"os"

	"github.com/hironow/dotfiles/tools/doctor/internal/diagnosis"
	"github.com/hironow/dotfiles/tools/doctor/internal/report"
	"github.com/hironow/dotfiles/tools/doctor/internal/system"
)

const usage = `doctor -- read this machine and report what needs attention

  --source <dir>   the checkout this binary should match (tools/doctor);
                   a build older than the checkout adds one warning
  --root <dir>     the checkout to report about (default: this directory)
  --only <check>   print the lines of one check and nothing else, and exit 1
                   when it found a warning or an error (ai-tools: rtk,
                   headroom, Jev and how the agents are wired to them)
  --help           this text

  doctor git-bash --to-set        Windows: print the Git Bash that harden-env
                                  should set for the User, or nothing

Without a prune, doctor never writes to this machine:

  doctor npm-rogue --prune        remove the npm copies of the CLIs that mise
                                  manages from every node version
  doctor python-retired --prune   remove the Python tools ADR-0044 retired`

const banner = "🩺 Running environment doctor..."

func main() {
	os.Exit(run(os.Args[1:], os.Stdout))
}

// run is the outermost shell: arguments in, lines out, exit code back.
func run(args []string, out io.Writer) int {
	request, err := diagnosis.ParseArguments(args)
	if err != nil {
		fmt.Fprintln(out, report.Line{Level: report.Err, Name: "doctor-arguments", Detail: err.Error()})
		return 2
	}
	d := newDoctor(request.Root)
	p := pruner{
		doctor: d, removal: system.Folders{}, terminal: system.Terminal{}, out: out,
	}
	switch request.Action {
	case diagnosis.Help:
		fmt.Fprintln(out, usage)
		return 0
	case diagnosis.AiTools:
		text, exitCode := diagnosis.OneCheck(diagnosis.AiToolLines(d.aiTooling()))
		fmt.Fprint(out, text)
		return exitCode
	case diagnosis.GitBash:
		bash, err := d.gitBashToSet()
		if err != nil {
			fmt.Fprintln(os.Stderr, "doctor: the registry gave no answer:", err)
			return 1
		}
		fmt.Fprintln(out, bash)
		return 0
	case diagnosis.NpmRogue:
		return p.npmGlobals()
	case diagnosis.PythonRetired:
		return p.pythonTools()
	default:
		fmt.Fprintln(out, banner)
		text, exitCode := diagnosis.Whole(append(
			diagnosis.Freshness(request.Source, SourceMatches(request.Source)),
			diagnosis.Findings(d.facts())...))
		fmt.Fprint(out, text)
		return exitCode
	}
}
