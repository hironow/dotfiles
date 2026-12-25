package skills_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/hironow/dotfiles/tools/doctor/internal/skills"
)

func TestAReportThatHasNothingToSay(t *testing.T) {
	report := &skills.Report{}
	wanted := []skills.Message{{Text: "   linked 0, copied 0, refreshed 0, replaced 0, kept 0, missing 0, recovered 0, failed 0"}}
	if got := report.Messages(); !slices.Equal(got, wanted) || report.ExitCode() != 0 {
		t.Errorf("%+v, exit %d", got, report.ExitCode())
	}
}

func TestAReportNamesEverySkillAndSendsProblemsToStderr(t *testing.T) {
	report := &skills.Report{}
	report.Placed(skills.Replaced, ".claude/a")
	report.Placed(skills.Linked, ".claude/b")
	report.Placed(skills.Linked, ".claude/c")
	report.Recovered(".claude/d")
	report.Kept(".claude/e")
	report.Unlisted(".claude", []string{".f.skills-lock-old"})
	report.Missing("g")
	report.Untouched(".codex", "it is held")
	report.Failed(".claude/h", errors.New("in use"))
	report.NoLinks()
	wanted := []skills.Message{
		{Text: "↩️  recovered after an interrupted run: .claude/d"},
		{Text: "   linked    .claude/b"},
		{Text: "   linked    .claude/c"},
		{Text: "   replaced  .claude/a"},
		{Text: "⚠️  kept (differs from the store; --force replaces): .claude/e"},
		{Text: "⚠️  leftover of an unknown swap (not touched; look at it, then remove it yourself): .claude/skills/.f.skills-lock-old"},
		{Text: "❌ not in the store (run restore): g", Problem: true},
		{Text: "❌ home not touched: .codex: it is held", Problem: true},
		{Text: "❌ not placed: .claude/h (in use)", Problem: true},
		{Text: "⚠️  symlinks unavailable here; consumers hold tracked copies instead"},
		{Text: "   linked 2, copied 0, refreshed 0, replaced 1, kept 1, missing 1, recovered 1, failed 2"},
	}
	got := report.Messages()
	for i := range max(len(got), len(wanted)) {
		if i >= len(got) || i >= len(wanted) || got[i] != wanted[i] {
			t.Fatalf("line %d differs:\n%+v\n%+v", i, got, wanted)
		}
	}
}

func TestExitCodeSaysWhetherAPersonHasSomethingToDo(t *testing.T) {
	for name, c := range map[string]struct {
		add  func(*skills.Report)
		exit int
	}{
		"placed":    {func(r *skills.Report) { r.Placed(skills.Copied, "x") }, 0},
		"recovered": {func(r *skills.Report) { r.Recovered("x") }, 0},
		"unlisted":  {func(r *skills.Report) { r.Unlisted("x", []string{"y"}) }, 0},
		"no links":  {(*skills.Report).NoLinks, 0},
		"kept":      {func(r *skills.Report) { r.Kept("x"); r.Kept("y") }, 1},
		"missing":   {func(r *skills.Report) { r.Missing("x") }, 1},
		"untouched": {func(r *skills.Report) { r.Untouched("x", "y") }, 1},
		"failed":    {func(r *skills.Report) { r.Failed("x", errors.New("y")) }, 1},
	} {
		report := &skills.Report{}
		c.add(report)
		if got := report.ExitCode(); got != c.exit {
			t.Errorf("%s: exit %d, want %d", name, got, c.exit)
		}
	}
}
