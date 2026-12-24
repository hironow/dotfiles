// Command doctor reads this machine and reports what needs attention. It
// never writes: what writes to an agent home is agent-plugins and
// skills-lock, which are separate binaries of this module.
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

	"github.com/hironow/dotfiles/tools/doctor/internal/machine"
	"github.com/hironow/dotfiles/tools/doctor/internal/report"
)

const usage = `doctor -- read this machine and report what needs attention

  --source <dir>   the checkout this binary should match (tools/doctor);
                   a build older than the checkout adds one warning
  --root <dir>     the checkout to report about (default: this directory)
  --help           this text

doctor never writes to this machine.`

const banner = "🩺 Running environment doctor..."

func main() {
	os.Exit(run(os.Args[1:], os.Stdout))
}

type options struct {
	source string
	root   string
	help   bool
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
	lines := make([]report.Line, 0, len(findings))
	for _, finding := range findings {
		fmt.Fprintln(out, finding.Line)
		for _, note := range finding.Notes {
			fmt.Fprintln(out, note)
		}
		lines = append(lines, finding.Line)
	}
	tally := report.Count(lines)
	fmt.Fprintln(out, tally.Summary())
	return tally.ExitCode()
}

func parseArgs(args []string) (options, error) {
	var opts options
	opts.root = "."
	for i := 0; i < len(args); i++ {
		arg := args[i]
		name, value, inline := strings.Cut(arg, "=")
		if !inline && (name == "--source" || name == "--root") {
			rest := args[i+1:]
			if len(rest) == 0 {
				return options{}, errors.New(name + " needs a directory")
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
		default:
			return options{}, fmt.Errorf("unknown argument %q", arg)
		}
	}
	return opts, nil
}
