package machine_test

import (
	"testing"

	"github.com/hironow/dotfiles/tools/doctor/internal/machine"
)

func TestTheVersionIsReadFromAToolThatWorked(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		answer machine.Answer
		want   string
	}{
		"a version":           {machine.Answer{Found: true, Stdout: "just 1.59.0\r\n"}, "1.59.0"},
		"no version":          {machine.Answer{Found: true, Stdout: "just\n"}, ""},
		"a tool that failed":  {machine.Answer{Found: true, ExitCode: 1, Stdout: "just 1.59.0"}, ""},
		"a tool not here":     {machine.Answer{ExitCode: 127, Stdout: "just 1.59.0"}, ""},
		"only the first line": {machine.Answer{Found: true, Stdout: "just\n1.59.0\n"}, ""},
	} {
		if got := c.answer.Version(); got != c.want {
			t.Errorf("%s: Version() = %q, want %q", name, got, c.want)
		}
	}
}

func TestVersionsAreComparedAsNumbers(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		a, b string
		want int
	}{
		{"1.59.0", "1.59.0", 0},
		{"1.9.0", "1.10.0", -1},
		{"1.60.0", "1.59.9", 1},
		{"2.0.0", "1.59.0", 1},
		{"1.59.0", "1.59", 1},
	} {
		if got := machine.CompareVersions(c.a, c.b); got != c.want {
			t.Errorf("CompareVersions(%q, %q) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}
