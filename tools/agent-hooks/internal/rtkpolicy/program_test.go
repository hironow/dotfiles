package rtkpolicy

import (
	"testing"

	"github.com/hironow/dotfiles/tools/agent-hooks/internal/ir"
)

func TestPiRunsOnlyForShell(t *testing.T) {
	if !ProbePi(ir.Call{Kind: ir.KindShell}) || ProbePi(ir.Call{}) {
		t.Fatal("RTK requires a shell tool")
	}
}

func TestToolOutput(t *testing.T) {
	for _, tc := range []struct {
		text  string
		ended bool
		exit  int
		want  string
	}{
		{" /bin/rtk\n", true, 0, "/bin/rtk"},
		{"\xff", true, 0, ""},
		{" /bin/rtk", false, 0, ""},
		{" /bin/rtk", true, 1, ""},
		{"\x1f", true, 0, ""},
	} {
		if got := ToolOutput([]byte(tc.text), tc.ended, tc.exit); got != tc.want {
			t.Errorf("%+v got %q", tc, got)
		}
	}
}

func TestLauncherSources(t *testing.T) {
	if got := SelectCodex("/mise/rtk", "rtk", true); got != "/mise/rtk" {
		t.Error(got)
	}
	if got := SelectCodex("", "rtk", true); got != "" {
		t.Error(got)
	}
	if got := SelectCodex("", "/bin/rtk", false); got != "/bin/rtk" {
		t.Error(got)
	}
	if !NamesPath("a/b", false) || NamesPath("a\\b", false) || !NamesPath("a\\b", true) || NamesPath("rtk", true) {
		t.Error("wrong path separator")
	}
}

func TestClaudeUsesMiseOnlyWhenRTKIsAbsent(t *testing.T) {
	for _, tc := range []struct {
		found, relative bool
		want            Source
	}{
		{true, false, FromPath}, {true, true, Unavailable}, {false, false, FromMise},
	} {
		if got := ClaudeSource(tc.found, tc.relative); got != tc.want {
			t.Errorf("%+v: source %v", tc, got)
		}
	}
	if ClaudeCandidate("rtk", false) || !ClaudeCandidate("/opt/rtk", false) || !ClaudeCandidate("C:\\rtk", true) {
		t.Error("expected an explicit launcher path")
	}
}
