package aitools

import (
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/hironow/dotfiles/tools/doctor/internal/machine"
	"github.com/hironow/dotfiles/tools/doctor/internal/report"
)

// Copies are the copies of one tool on PATH, and the one mise would run.
type Copies struct {
	// Paths are in the order of PATH.
	Paths []string
	// Version is what the first one said to `--version`.
	Version machine.Answer
	// MiseWhich is the answer of `mise which <tool>`.
	MiseWhich machine.Answer
}

// FileNames are the names under which a folder of PATH can hold a tool. The
// first that is there counts.
func FileNames(tool string) []string { return []string{tool, tool + ".exe", tool + ".cmd"} }

// First is the copy that a shell runs, or nothing.
func (c Copies) First() string {
	if len(c.Paths) == 0 {
		return ""
	}
	return c.Paths[0]
}

// Distinct leaves out what PATH names twice.
func Distinct(host machine.Host, files []string) []string {
	var distinct []string
	for _, file := range files {
		if !slices.ContainsFunc(distinct, func(seen string) bool { return plain(host, seen) == plain(host, file) }) {
			distinct = append(distinct, file)
		}
	}
	return distinct
}

// plain is a path in the form in which two of them can be compared.
func plain(host machine.Host, name string) string {
	if host.OS == machine.Windows {
		name = strings.ToLower(strings.ReplaceAll(name, `\`, "/"))
	}
	return strings.TrimSuffix(path.Clean(name), ".exe")
}

// managed says that a copy is mise's own: the install that mise resolves, or
// the shim that runs it.
func (c Copies) managed(host machine.Host, file string) bool {
	if c.MiseWhich.Said() == "" {
		return false
	}
	install, copied := plain(host, c.MiseWhich.Said()), plain(host, file)
	if copied == install {
		return true
	}
	data := strings.LastIndex(install, "/installs/")
	return data >= 0 && path.Dir(copied) == install[:data]+"/shims"
}

func (c Copies) findings(host machine.Host, name, pkg string) []machine.Finding {
	if len(c.Paths) == 0 {
		return one(report.Warn, name, "not on PATH: mise install "+pkg)
	}
	var others []string
	for _, file := range c.Paths {
		if !c.managed(host, file) {
			others = append(others, file)
		}
	}
	switch {
	case len(others) == 0:
		return one(report.OK, name, c.shown()+" via mise")
	case len(c.Paths) == 1:
		return one(report.Warn, name, others[0]+" is not mise's: mise install "+pkg)
	}
	return one(report.Warn, name, "copies on PATH that mise does not manage ("+strings.Join(others, ", ")+
		"): remove them, keeping mise's (a winget package, a hand-placed ~/.local/bin copy)")
}

// version is the version that the first copy says it has, or nothing.
func (c Copies) version() string {
	return regexp.MustCompile(`\d+\.\d+\.\d+`).FindString(c.Version.Said())
}

func (c Copies) shown() string {
	if version := c.version(); version != "" {
		return version
	}
	return "?"
}

// RtkExtension is the vendored Pi extension, below the checkout.
const RtkExtension = "config/pi/extensions/rtk.ts"

// rtkExtension compares the vendored copy with the installed rtk, which can
// change its own Pi extension.
func (f Facts) rtkExtension() []machine.Finding {
	const name = "rtk-pi-extension"
	if f.RtkExtension.Problem != "" || f.RtkExtension.Body == nil {
		return one(report.Warn, name, "cannot read "+RtkExtension+" in this checkout")
	}
	match := regexp.MustCompile(`Vendored from rtk (\d+\.\d+\.\d+)`).FindSubmatch(f.RtkExtension.Body)
	if match == nil {
		return one(report.Warn, name, RtkExtension+" does not say from which rtk it is: just rtk-pi-refresh")
	}
	vendored, installed := string(match[1]), f.Rtk.version()
	fine := one(report.OK, name, "vendored from rtk "+vendored)
	if installed == "" {
		return fine
	}
	fix := "just rtk-pi-refresh"
	switch slices.Compare(numbers(installed), numbers(vendored)) {
	case 0:
		return fine
	case -1:
		// A refresh copies from the installed rtk, so on an older one it
		// would roll the tracked file back.
		fix = "mise up rtk"
	}
	return one(report.Warn, name, RtkExtension+" is from rtk "+vendored+", installed is "+installed+": "+fix)
}

func numbers(version string) []int {
	var numbers []int
	for part := range strings.SplitSeq(version, ".") {
		number, _ := strconv.Atoi(part) // the pattern lets only digits through
		numbers = append(numbers, number)
	}
	return numbers
}
