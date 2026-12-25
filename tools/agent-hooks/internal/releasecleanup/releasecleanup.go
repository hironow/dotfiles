// Package releasecleanup says which releases nothing may still run.
package releasecleanup

import (
	"regexp"
	"slices"
	"strings"

	"github.com/goccy/go-json/jsontext"
)

// Advice is what a person has to know before a release goes: a session reads
// its registration when it starts.
const Advice = "agent-hook gc: after removing a direct release block, restart sessions that read it before deleting that release"

// Unreferenced are the ones of names that are a release's ID and that no
// text holds. The texts are what a home may start a release from: where
// each link points, and every registration.
//
// The ID alone decides, however a path spells the rest: a shell reaches
// $HOME/..., a relative path after a cd, or a name built from a variable. So
// a release is kept by a mention that runs nothing, and never deleted under
// one that does.
func Unreferenced(names, texts []string) []string {
	id := regexp.MustCompile(`^[0-9a-f]{16}$`)
	read := slices.Clone(texts)
	for _, text := range texts {
		read = append(read, decoded(text))
	}
	return slices.DeleteFunc(slices.Clone(names), func(name string) bool {
		return !id.MatchString(name) ||
			slices.ContainsFunc(read, func(text string) bool { return strings.Contains(text, name) })
	})
}

// Goes says whether an unreferenced release is deleted now, when the run is
// to delete at all. The texts are read again for it: a person may have named
// the release since. Otherwise line says that it stays, when there is
// something to say.
func Goes(name string, texts []string, remove bool) (goes bool, line string) {
	switch {
	case !remove:
		return false, ""
	case len(Unreferenced([]string{name}, texts)) == 0:
		return false, "agent-hook gc: kept " + name + "; a reference changed"
	}
	return true, "agent-hook gc: deleted " + name
}

// decoded is a JSON text as a harness reads it, with every escape decoded
// (\u0061 is an a), or nothing when it is no JSON.
func decoded(text string) string {
	value := jsontext.Value(text)
	if value.Canonicalize(jsontext.AllowDuplicateNames(true)) != nil {
		return ""
	}
	return string(value)
}
