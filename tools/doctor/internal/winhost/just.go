package winhost

import (
	"regexp"
	"strings"

	"github.com/hironow/dotfiles/tools/doctor/internal/machine"
	"github.com/hironow/dotfiles/tools/doctor/internal/report"
)

// JustCopy is one copy of just on PATH.
type JustCopy struct {
	Place string
	// Version is what it said to `--version`.
	Version machine.Answer
}

// Just reports the copies of just on PATH that the justfile turns away. Two
// copies are normal (ADR 0039): scoop's for the bootstrap, and mise's. The
// shell in which doctor runs finds mise's first, but an app that opens its own
// Git Bash can find the other one, and with an old one no recipe runs there.
func (f Facts) Just() []machine.Finding {
	const name = "win-just"
	if len(f.Justs) == 0 {
		return nil // doctor's line about just itself says that it is missing.
	}
	needed := regexp.MustCompile(`(?m)^set minimum-version := "(\d+(?:\.\d+)*)"`).FindStringSubmatch(f.Justfile)
	if needed == nil {
		return one(report.Warn, name, "cannot read minimum-version in the justfile of this checkout")
	}
	var old, remedies []string
	scoop, other := false, false
	for _, found := range f.Justs {
		version := found.Version.Version()
		if version == "" {
			version = "no version"
		} else if machine.CompareVersions(version, needed[1]) >= 0 {
			continue
		}
		old = append(old, found.Place+" ("+version+")")
		if strings.Contains(normalize(found.Place), `\scoop\`) {
			scoop = true
		} else {
			other = true
		}
	}
	if len(old) == 0 {
		return one(report.OK, name, "every just on PATH is "+needed[1]+" or newer")
	}
	if scoop {
		remedies = append(remedies, "    Fix for scoop's copy: scoop update just")
	}
	if other {
		remedies = append(remedies, "    Fix for another copy: update or remove it with what installed it")
	}
	return one(report.Warn, name, "the justfile needs just "+needed[1]+
		", so no recipe runs in a shell that finds one of these first: "+strings.Join(old, ", "), remedies...)
}
