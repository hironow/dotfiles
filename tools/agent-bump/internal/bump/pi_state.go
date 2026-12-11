package bump

import (
	"fmt"
	"slices"
)

// PiProblems lists what this machine lacks of the declared Pi npm sources:
// a source Pi's settings do not name, a package with no files, or a pinned
// version that differs. Git sources (EGM) are checked by --verify-egm.
func PiProblems(declared, configured []string, installed map[string]string) []string {
	var problems []string
	for _, source := range declared {
		name, pin, isNpm := NpmName(source)
		if !isNpm {
			continue
		}
		version, has := installed[name]
		switch {
		case !slices.Contains(configured, source):
			problems = append(problems, "pi settings.json does not name "+source)
		case !has:
			problems = append(problems, "pi has no files for "+name)
		case pin != "" && version != pin:
			problems = append(problems, fmt.Sprintf("pi has %s %s, want %s", name, version, pin))
		}
	}
	return problems
}
