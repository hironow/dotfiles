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
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/hironow/dotfiles/tools/doctor/internal/codexhooks"
	"github.com/hironow/dotfiles/tools/doctor/internal/machine"
	"github.com/hironow/dotfiles/tools/doctor/internal/report"
	"github.com/hironow/dotfiles/tools/doctor/internal/system"
)

const usage = `doctor -- read this machine and report what needs attention

  --source <dir>   the checkout this binary should match (tools/doctor);
                   a build older than the checkout adds one warning
  --root <dir>     the checkout to report about (default: this directory)
  --only <check>   print the lines of one check and nothing else, and exit 1
                   when it found a warning or an error (codex-plugin-hooks)
  --help           this text

Without a prune, doctor never writes to this machine:

  doctor npm-rogue --prune        remove the npm copies of the CLIs that mise
                                  manages from every node version
  doctor python-retired --prune   remove the Python tools ADR-0044 retired`

const banner = "🩺 Running environment doctor..."

func main() {
	os.Exit(run(os.Args[1:], os.Stdout))
}

type options struct {
	source string
	root   string
	only   string
	prune  string
	help   bool
}

// prunes are what `doctor <check> --prune` runs.
var prunes = map[string]func(pruner) int{
	"npm-rogue":      pruner.npmGlobals,
	"python-retired": pruner.pythonTools,
}

// checks are the ones that another tool asks for by name.
var checks = map[string]func(*doctor) []machine.Finding{
	codexhooks.Name: (*doctor).codexPluginHooks,
}

// run is the outermost shell: arguments in, lines out, exit code back.
func run(args []string, out io.Writer) int {
	opts, err := parseArgs(args)
	if err != nil {
		fmt.Fprintln(out, report.Line{Level: report.Err, Name: "doctor-arguments", Detail: err.Error()})
		return 2
	}
	if opts.help {
		fmt.Fprintln(out, usage)
		return 0
	}
	if check, ok := checks[opts.only]; ok {
		return printCheck(check(newDoctor(opts.root)), out)
	}
	if prune, ok := prunes[opts.prune]; ok {
		return prune(pruner{
			doctor: newDoctor(opts.root), removal: system.Folders{}, terminal: system.Terminal{},
			environ: os.Environ(), out: out,
		})
	}
	fmt.Fprintln(out, banner)
	findings := buildFreshness(opts.source)
	findings = append(findings, newDoctor(opts.root).report()...)
	return printReport(findings, out)
}

// buildFreshness is doctor's one finding about itself. An old build runs --
// a machine that cannot build is exactly where diagnosing matters -- but it
// says so first.
func buildFreshness(source string) []machine.Finding {
	if source == "" || SourceMatches(source) {
		return nil
	}
	return []machine.Finding{{Line: report.Line{
		Level:  report.Warn,
		Name:   "doctor-build",
		Detail: "this build is older than the checkout -- run: just doctor-build",
	}}}
}

// printReport writes every line, the text under it, and the summary.
func printReport(findings []machine.Finding, out io.Writer) int {
	tally := printFindings(findings, out)
	fmt.Fprintln(out, tally.Summary())
	return tally.ExitCode()
}

// printCheck writes the lines of one check, as the other checkers do for
// their --check.
func printCheck(findings []machine.Finding, out io.Writer) int {
	return printFindings(findings, out).CheckerExitCode()
}

func printFindings(findings []machine.Finding, out io.Writer) report.Tally {
	lines := make([]report.Line, 0, len(findings))
	for _, finding := range findings {
		fmt.Fprintln(out, finding.Line)
		for _, note := range finding.Notes {
			fmt.Fprintln(out, note)
		}
		lines = append(lines, finding.Line)
	}
	return report.Count(lines)
}

func parseArgs(args []string) (options, error) {
	var opts options
	opts.root = "."
	if len(args) == 2 && args[1] == "--prune" && prunes[args[0]] != nil {
		opts.prune = args[0]
		return opts, nil
	}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		name, value, inline := strings.Cut(arg, "=")
		if !inline && (name == "--source" || name == "--root" || name == "--only") {
			rest := args[i+1:]
			if len(rest) == 0 {
				return options{}, errors.New(name + " needs a value")
			}
			value = rest[0]
			i++
		}
		switch name {
		case "--help", "-h":
			opts.help = true
		case "--source":
			opts.source = value
		case "--root":
			opts.root = value
		case "--only":
			if checks[value] == nil {
				return options{}, fmt.Errorf("--only knows no check %q", value)
			}
			opts.only = value
		default:
			return options{}, fmt.Errorf("unknown argument %q", arg)
		}
	}
	return opts, nil
}
