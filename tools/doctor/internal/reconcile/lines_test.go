package reconcile_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/doctor/internal/machine"
	"github.com/hironow/dotfiles/tools/doctor/internal/reconcile"
	"github.com/hironow/dotfiles/tools/doctor/internal/report"
)

func wantLines(t *testing.T, what string, got []report.Line, want ...string) {
	t.Helper()
	var texts []string
	for _, line := range got {
		texts = append(texts, line.String())
	}
	if !slices.Equal(texts, want) {
		t.Errorf("%s = %q, want %q", what, texts, want)
	}
}

func TestEachPlaceSaysWhatWasFixedAndWhatIsLeft(t *testing.T) {
	outcome := reconcile.Outcome{Fixed: []string{"a is missing"}, Problems: []string{"b is missing"}}
	apply := reconcile.Run{Name: "plugins", Recipe: "just install"}
	wantLines(t, "a run", apply.Lines("~/.claude", outcome),
		"OK   plugins - ~/.claude: fixed: a is missing", "WARN plugins - ~/.claude: b is missing")
	check := reconcile.Run{Name: "plugins", Recipe: "just install", Check: true}
	wantLines(t, "a check", check.Lines("", outcome),
		"OK   plugins - fixed: a is missing", "WARN plugins - b is missing: just install")
	wantLines(t, "notes", check.Each(report.Info, []string{"one", "two"}), "INFO plugins - one", "INFO plugins - two")
}

func TestARunEndsWithAPassOnlyWhenThereWasSomethingToJudge(t *testing.T) {
	run := reconcile.Run{Name: "plugins"}
	fixed := []report.Line{run.Line(report.OK, "fixed"), run.Line(report.Info, "a note")}
	wantLines(t, "all right", run.Closing(fixed, 1, "3 in 1 home", "no home"), "OK   plugins - 3 in 1 home")
	wantLines(t, "no place", run.Closing(nil, 0, "3 in 0 homes", "no home"), "INFO plugins - no home")
	wantLines(t, "a warning", run.Closing(append(fixed, run.Line(report.Warn, "x")), 1, "3 in 1 home", "no home"))
	wantLines(t, "a warning without a place", run.Closing([]report.Line{run.Line(report.Warn, "x")}, 0, "3", "no home"))
}

func TestAnAnswerThatIsNoListIsNeverAnEmptyOne(t *testing.T) {
	command := []string{"claude", "plugin", "list"}
	type item struct{ ID string }
	read := func(answer machine.Answer) string {
		listed, err := reconcile.List[item](command, answer)
		if err != nil {
			return err.Error()
		}
		words := []string{"read:"}
		for _, one := range listed {
			words = append(words, one.ID)
		}
		return strings.Join(words, " ")
	}
	for name, one := range map[string]struct {
		answer machine.Answer
		want   string
	}{
		"a list":       {machine.Answer{Found: true, Stdout: `[{"id": "a"}, {"id": "b"}]`}, "read: a b"},
		"an empty one": {machine.Answer{Found: true, Stdout: "[]\n"}, "read:"},
		"null":         {machine.Answer{Found: true, Stdout: "null"}, "cannot read `claude plugin list` (it printed no list)"},
		"an object":    {machine.Answer{Found: true, Stdout: "{}"}, "cannot read `claude plugin list` (it printed something else)"},
		"nothing":      {machine.Answer{Found: true}, "cannot read `claude plugin list` (it printed something else)"},
		"a failure":    {machine.Answer{Found: true, ExitCode: 1, Stdout: "[]", Stderr: "no network"}, "cannot read `claude plugin list` (exit 1: no network)"},
	} {
		if got := read(one.answer); got != one.want {
			t.Errorf("%s: %q, want %q", name, got, one.want)
		}
	}
}
