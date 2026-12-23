// Command doctor reads this machine and reports what needs attention. It
// never writes: what writes to an agent home is agent-plugins and
// skills-lock, which are separate binaries of this module.
//
// Every finding is one `LEVEL name - detail` line, and the run ends with a
// summary. doctor exits 1 when it printed an error.
//
// The checks move here from scripts/doctor.sh one group at a time; this build
// carries the line protocol, the ports and the launcher contract only.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/hironow/dotfiles/tools/doctor/internal/report"
)

const usage = `doctor -- read this machine and report what needs attention

  --source <dir>   the checkout this binary should match (tools/doctor);
                   a build older than the checkout adds one warning
  --help           this text

doctor never writes to this machine.`

func main() {
	os.Exit(run(os.Args[1:], os.Stdout))
}

// run is the shell of the tool: it reads the arguments, gathers what the core
// needs, and writes the lines the core decided on.
func run(args []string, out io.Writer) int {
	source, help, err := parseArgs(args)
	if err != nil {
		fmt.Fprintln(out, report.Line{
			Level:  report.Err,
			Name:   "doctor-arguments",
			Detail: err.Error(),
		})
		return 2
	}
	if help {
		fmt.Fprintln(out, usage)
		return 0
	}

	var lines []report.Line
	if source != "" && !SourceMatches(source) {
		lines = append(lines, report.Line{
			Level:  report.Warn,
			Name:   "doctor-build",
			Detail: "this build is older than the checkout -- run: just doctor-build",
		})
	}

	for _, line := range lines {
		fmt.Fprintln(out, line)
	}
	tally := report.Count(lines)
	fmt.Fprintln(out, tally.Summary())
	return tally.ExitCode()
}

func parseArgs(args []string) (source string, help bool, err error) {
	for i := 0; i < len(args); i++ {
		switch arg := args[i]; {
		case arg == "--help" || arg == "-h":
			return "", true, nil
		case arg == "--source":
			if i+1 >= len(args) {
				return "", false, errors.New("--source needs the checkout directory")
			}
			i++
			source = args[i]
		case strings.HasPrefix(arg, "--source="):
			source = strings.TrimPrefix(arg, "--source=")
		default:
			return "", false, fmt.Errorf("unknown argument %q", arg)
		}
	}
	return source, false, nil
}
