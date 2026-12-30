package rules

import (
	"regexp"
	"slices"
	"strings"
)

const (
	goCommandGuard = "tools/agent-hooks/internal/commandguard/walk.go"
	doctorRtkGuard = "tools/doctor/internal/aitools/rtkguard.go"
)

// The command guard and doctor must recognize every rtk verb that runs a command. A
// guard that lacks one lets `rtk <verb> npm ci` through.
func rtkRunVerbs() Rule {
	lists := []struct {
		path string
		list *regexp.Regexp
	}{
		{goCommandGuard, regexp.MustCompile(`slices\.Contains\(\[\]string\{([^}]*)\}, base\):\n\s*w\.rtkRan = true`)},
		{doctorRtkGuard, regexp.MustCompile(`func rtkRunSubcommands\(\) \[\]string \{\n\s*return \[\]string\{([^}]*)\}`)},
	}
	quoted := regexp.MustCompile(`"([^"]+)"`)
	const id = "rtk-run-verbs"
	inputs := make([]Input, 0, len(lists))
	for _, one := range lists {
		inputs = append(inputs, Input{Path: one.path, Format: Text})
	}
	return Rule{
		ID:     id,
		Why:    "the command guard and doctor name the same rtk subcommands that run their operands",
		Inputs: inputs,
		check: func(in Inputs) []Finding {
			r := &report{rule: id, path: goCommandGuard}
			var guard []string
			for _, one := range lists {
				text, _ := in[one.path].(string)
				var verbs []string
				if match := one.list.FindStringSubmatch(text); match != nil {
					for _, verb := range quoted.FindAllStringSubmatch(match[1], -1) {
						verbs = append(verbs, verb[1])
					}
				}
				slices.Sort(verbs)
				switch {
				case len(verbs) == 0:
					r.addAt(one.path, "the list of rtk subcommands that run their operands cannot be read here")
				case guard == nil:
					guard = verbs
				case !slices.Equal(verbs, guard):
					r.addAt(one.path, "it names %s, but %s names %s", strings.Join(verbs, " "), goCommandGuard, strings.Join(guard, " "))
				}
			}
			return r.out
		},
	}
}
