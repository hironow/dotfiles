package rules

import (
	"strings"
	"testing"
)

func guardInputs() Inputs {
	return Inputs{
		pythonCommandGuard: "RTK_RUN_SUBCOMMANDS = {\"proxy\", \"run\"}\nOTHER = {\"x\"}\n",
		goCommandGuard: "	case slices.Contains([]string{\"-c\"}, token):\n		w.shellString = true\n" +
			"	case slices.Contains([]string{\"run\", \"proxy\"}, base):\n		w.rtkRan = true // the real command is next\n",
		doctorRtkGuard: "func rtkRunSubcommands() []string {\n	return []string{\"proxy\", \"run\"}\n}\n",
	}
}

func TestTheGuardsAndDoctorKnowTheSameRtkVerbs(t *testing.T) {
	replace := func(path, old, now string) func(Inputs) {
		return func(in Inputs) { in[path] = strings.Replace(in[path].(string), old, now, 1) }
	}
	runCases(t, rtkRunVerbs(), guardInputs, []ruleCase{
		{"the Python guard has one more", replace(pythonCommandGuard, `"run"}`, `"run", "err"}`), "names proxy run, but"},
		{"the Go guard lacks one", replace(goCommandGuard, `"run", `, ""), "it names proxy, but"},
		{"doctor has another one", replace(doctorRtkGuard, `"run"`, `"err"`), "it names err proxy, but"},
		{"the Python guard writes it in another way", replace(pythonCommandGuard, "= {", "= set("), "cannot be read"},
		{"the Go guard writes it in another way", replace(goCommandGuard, ", base", ", word"), "cannot be read"},
		{"doctor writes it in another way", replace(doctorRtkGuard, "func ", "var "), "cannot be read"},
		{"an empty list", replace(doctorRtkGuard, `"proxy", "run"`, ""), "cannot be read"},
		{"no guard", func(in Inputs) { in[goCommandGuard] = "package commandguard\n" }, "cannot be read"},
	})
	// The Python formatter breaks a long list into lines.
	in := guardInputs()
	in[pythonCommandGuard] = "RTK_RUN_SUBCOMMANDS = {\n    \"proxy\",\n    \"run\",\n}\n"
	if got := findingsOf(t, rtkRunVerbs(), in); len(got) != 0 {
		t.Errorf("a list on several lines: %v", got)
	}
}
