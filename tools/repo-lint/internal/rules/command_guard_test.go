package rules

import (
	"strings"
	"testing"
)

func guardInputs() Inputs {
	return Inputs{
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
		{"the Go guard has one more", replace(goCommandGuard, `"proxy"}`, `"proxy", "err"}`), "names proxy run, but"},
		{"the Go guard lacks one", replace(goCommandGuard, `"run", `, ""), "names proxy run, but"},
		{"doctor has another one", replace(doctorRtkGuard, `"run"`, `"err"`), "it names err proxy, but"},
		{"the Go guard writes it in another way", replace(goCommandGuard, ", base", ", word"), "cannot be read"},
		{"doctor writes it in another way", replace(doctorRtkGuard, "func ", "var "), "cannot be read"},
		{"an empty list", replace(doctorRtkGuard, `"proxy", "run"`, ""), "cannot be read"},
		{"no guard", func(in Inputs) { in[goCommandGuard] = "package commandguard\n" }, "cannot be read"},
	})
	// Keep recognizing lists split across lines.
	in := guardInputs()
	in[goCommandGuard] = strings.Replace(in[goCommandGuard].(string), `"run", "proxy"`, "\n\t\"run\",\n\t\"proxy\",\n", 1)
	if got := findingsOf(t, rtkRunVerbs(), in); len(got) != 0 {
		t.Errorf("a list on several lines: %v", got)
	}
}
