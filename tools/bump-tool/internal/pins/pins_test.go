package pins

import (
	"slices"
	"strings"
	"testing"
)

const lintGroup = "[dependency-groups]\ndev = [\n    \"pytest>=9.1.1\",\n]\nlint = [\n    \"ruff==0.15.22\",\n    \"ty==0.0.77\",\n]\n"

func sources() []Source {
	var out []Source
	for _, d := range Declarations() {
		text := lintGroup
		if strings.HasSuffix(d.Path, "config.toml") {
			text = "[tools]\nuv = \"latest\"\nruff = \"0.15.22\"\nty = \"0.0.77\"\n"
		}
		out = append(out, Source{Declaration: d, Text: text})
	}
	return out
}

func bump(t *testing.T, tool, version string) Bump {
	t.Helper()
	b, err := Parse(tool, version)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestDeclarations(t *testing.T) {
	var paths []string
	for _, d := range Declarations() {
		paths = append(paths, d.Path)
	}
	want := []string{"pyproject.toml", "emulator/pyproject.toml", "tools/rttm/pyproject.toml", "config/mise/config.toml"}
	if !slices.Equal(paths, want) {
		t.Errorf("declarations %q, want %q", paths, want)
	}
}

// written is the plan's new text by path.
func written(steps []Step) map[string]string {
	out := map[string]string{}
	for _, s := range steps {
		if s.Write != nil {
			out[s.Write.Path] = s.Write.Text
		}
	}
	return out
}

func locked(steps []Step) []string {
	var out []string
	for _, s := range steps {
		if s.Lock != nil {
			out = append(out, s.Lock.Project+": "+strings.Join(s.Lock.Args, " "))
		}
	}
	return out
}

func lines(steps []Step) string {
	var out strings.Builder
	for _, s := range steps {
		out.WriteString(s.Line + "\n")
	}
	return out.String()
}

func TestPlanMovesEveryDeclaration(t *testing.T) {
	for _, tc := range []struct{ tool, version, old, pin, mise, kept string }{
		{"ruff", "0.15.23", "0.15.22", `"ruff==0.15.23"`, `ruff = "0.15.23"`, "0.0.77"},
		{"ty", "0.0.79", "0.0.77", `"ty==0.0.79"`, `ty = "0.0.79"`, "0.15.22"},
	} {
		steps, problems := bump(t, tc.tool, tc.version).Plan(sources(), Options{})
		texts := written(steps)
		if len(problems) != 0 || len(texts) != 4 {
			t.Fatalf("%s: %d files, problems %q", tc.tool, len(texts), problems)
		}
		for path, text := range texts {
			want := tc.pin
			if path == "config/mise/config.toml" {
				want = tc.mise
			}
			if !strings.Contains(text, want) || strings.Contains(text, tc.old) || !strings.Contains(text, tc.kept) {
				t.Errorf("%s: %s:\n%s", tc.tool, path, text)
			}
		}
		lock := ": lock --upgrade-package " + tc.tool
		if want := []string{"." + lock, "emulator" + lock, "tools/rttm" + lock}; !slices.Equal(locked(steps), want) {
			t.Errorf("%s: locks %q", tc.tool, locked(steps))
		}
	}
}

func TestPlanKeepsTheRestOfTheFile(t *testing.T) {
	src := sources()
	src[0].Text = "# ruff==0.15.22 stays in prose\r\nlint = [\"ruff==0.15.22\", \"ruff==0.1rc1\"]\r\n"
	src[3].Text = "# ruff = \"0.1\" stays\r\nruff = \"0.15.22\"\r\n  ruff = \"0.2\"\r\nuv = 1\r\n"
	steps, problems := bump(t, "ruff", "0.16.0").Plan(src, Options{})
	if len(problems) != 0 {
		t.Fatal(problems)
	}
	texts := written(steps)
	if want := "# ruff==0.15.22 stays in prose\r\nlint = [\"ruff==0.16.0\", \"ruff==0.16.0\"]\r\n"; texts["pyproject.toml"] != want {
		t.Errorf("got %q", texts["pyproject.toml"])
	}
	if want := "# ruff = \"0.1\" stays\r\nruff = \"0.16.0\"\r\n  ruff = \"0.2\"\r\nuv = 1\r\n"; texts["config/mise/config.toml"] != want {
		t.Errorf("got %q", texts["config/mise/config.toml"])
	}
}

func TestPlanRefusesAMissingPin(t *testing.T) {
	for name, tc := range map[string]struct {
		at        int
		text, why string
		want      string
	}{
		"no pin in mise":     {3, "[tools]\nruff = \"0.15.22\"\n", "", "config/mise/config.toml: no exact ty pin found (mise config)"},
		"a range":            {1, "lint = [\"ty>=0.0.77\"]\n", "", "emulator/pyproject.toml: no exact ty pin found (emulator lint group)"},
		"latest":             {3, "ty = \"latest\"\n", "", "config/mise/config.toml: no exact ty pin found (mise config)"},
		"another tool's pin": {2, "lint = [\"pretty==0.0.77\"]\n", "", "tools/rttm/pyproject.toml: no exact ty pin found (RTTM lint group)"},
		"a file not read":    {0, lintGroup, "access denied", "pyproject.toml: cannot read (access denied)"},
	} {
		src := sources()
		src[tc.at].Text, src[tc.at].Unreadable = tc.text, tc.why
		steps, problems := bump(t, "ty", "0.0.79").Plan(src, Options{})
		if len(steps) != 0 || !slices.Equal(problems, []string{tc.want}) {
			t.Errorf("%s: %d steps, problems %q", name, len(steps), problems)
		}
	}
	src := sources()
	src[0].Text, src[3].Text = "", ""
	if _, problems := bump(t, "ty", "0.0.79").Plan(src, Options{}); len(problems) != 2 {
		t.Errorf("want every problem at once, got %q", problems)
	}
}

func TestPlanOptions(t *testing.T) {
	const (
		set    = "set emulator lint group: emulator/pyproject.toml -> ruff 0.15.23 (sites: 1)\n"
		lock   = "$ (cd emulator && uv lock --upgrade-package ruff)\n"
		skills = "uv add --group lint 'ruff==0.15.23' && just check)\n"
	)
	for _, tc := range []struct {
		opts          Options
		writes, locks int
		has, hasNot   []string
	}{
		{Options{}, 4, 3, []string{"\n" + set, lock, skills}, []string{"would"}},
		{Options{NoLock: true}, 4, 0, []string{"\n" + set, skills}, []string{"would", lock}},
		{Options{DryRun: true}, 0, 0, []string{"\nwould " + set, lock, skills}, nil},
		{Options{NoLock: true, DryRun: true}, 0, 0, []string{"\nwould " + set, skills}, []string{lock}},
	} {
		steps, problems := bump(t, "ruff", "0.15.23").Plan(sources(), tc.opts)
		if len(problems) != 0 || len(written(steps)) != tc.writes || len(locked(steps)) != tc.locks {
			t.Errorf("%+v: %d writes, %d locks, problems %q", tc.opts, len(written(steps)), len(locked(steps)), problems)
		}
		report := lines(steps)
		for _, want := range tc.has {
			if !strings.Contains(report, want) {
				t.Errorf("%+v: the report lacks %q:\n%s", tc.opts, want, report)
			}
		}
		for _, not := range tc.hasNot {
			if strings.Contains(report, not) {
				t.Errorf("%+v: the report holds %q:\n%s", tc.opts, not, report)
			}
		}
	}
}

func TestParse(t *testing.T) {
	for _, ok := range []string{"0.15.23", "1", "0.16.0rc1", "1.0b", "10.20.30.40"} {
		if _, err := Parse("ruff", ok); err != nil {
			t.Errorf("%s: %v", ok, err)
		}
	}
	for _, bad := range []string{"latest", "v0.15.23", "", "0.15.", "0.15.23\n", ">=0.15", "0.15.23-rc1", "0.15 .1", `1"`} {
		if _, err := Parse("ty", bad); err == nil {
			t.Errorf("%q must be refused", bad)
		}
	}
	for _, bad := range []string{"mypy", "", "Ruff"} {
		if _, err := Parse(bad, "1.0"); err == nil {
			t.Errorf("tool %q must be refused", bad)
		}
	}
}
