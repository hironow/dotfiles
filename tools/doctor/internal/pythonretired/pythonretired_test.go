package pythonretired

import (
	"slices"
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/doctor/internal/machine"
)

func said(text string) machine.Answer { return machine.Answer{Found: true, Stdout: text} }

const (
	miseList = `{
  "node": [{"version": "26.15.1", "installed": true}],
  "ruff": [
    {"version": "0.12.7", "installed": true, "active": false},
    {"version": "0.15.0", "installed": false},
    {"version": "0.17.8", "installed": true, "source": {"type": "mise.toml", "path": "/x/mise.toml"}},
    {"version": "0.16.6", "installed": true, "source": {"type": ".tool-versions", "path": "/y/.tool-versions"}}
  ],
  "ty": [{"version": "1.5.0", "installed": true, "source": {"type": "mise.toml", "path": "/x/mise.toml"}}]
}`
	extensions = "esbenp.prettier-vscode\r\nms-python.mypy-type-checker\r\n"
)

// oldMac is a machine from before the switch, with things that must stay.
func oldMac() Facts {
	return Facts{
		Executables: []Executable{
			{Name: "mypy", Path: "/x/bin/mypy", Target: "/x/uv/tools/mypy/bin/mypy"},
			{Name: "pyright", Path: "/p/bin/pyright", Target: "/p/lib/node_modules/pyright/index.js"},
		},
		Uv:      said("/x/uv/tools\n"),
		UvTools: []string{"marimo", "mypy", "ruff"},
		Brew:    said("jq\nruff\nruff-lsp\n"),
		Mise:    said(miseList),
		VSCode:  said(extensions),
	}
}

func texts(artefacts []Artefact) []string {
	var out []string
	for _, a := range artefacts {
		out = append(out, a.String())
	}
	return out
}

func TestEveryRetiredCopyIsFoundAndNothingElse(t *testing.T) {
	t.Parallel()
	found := Find(oldMac())
	want := []string{
		"uv-tool:mypy", "uv-tool:ruff", "brew:ruff", "mise-unmanaged:ruff@0.12.7",
		"path:mypy:/x/bin/mypy", "path:pyright:/p/bin/pyright", "vscode:ms-python.mypy-type-checker",
	}
	if got := texts(found.Artefacts); !slices.Equal(got, want) {
		t.Errorf("artefacts = %q\nwant        %q", got, want)
	}
	if found.Unanswered != nil {
		t.Errorf("unanswered = %q, want none", found.Unanswered)
	}
	if sweep := found.Sweep(); !slices.Equal(sweep.Findings, want) {
		t.Errorf("sweep = %+v", sweep)
	}
}

func TestAMachineWithoutTheToolsHasNothingRetired(t *testing.T) {
	t.Parallel()
	clean := Facts{Uv: said("/x"), UvTools: []string{"marimo"}, Brew: said("jq\n"), Mise: said("{}"), VSCode: said("")}
	for name, facts := range map[string]Facts{"only uv": {Uv: said("/x")}, "nothing retired": clean} {
		if found := Find(facts); found.Artefacts != nil || found.Unanswered != nil {
			t.Errorf("%s: Find = %+v, want nothing", name, found)
		}
	}
}

// What uv installed stays when uv goes, and only uv says where that is.
func TestWithoutUvItsToolsAreNotLookedAt(t *testing.T) {
	t.Parallel()
	found := Find(Facts{Brew: said("jq\n")})
	want := []string{"uv: it is not on PATH, and what it installed may still be here"}
	if found.Artefacts != nil || !slices.Equal(found.Unanswered, want) {
		t.Errorf("Find = %+v, want %q not looked at", found, want)
	}
	remarks := []string{"not looked at: " + want[0], "no retired Python tool was found elsewhere"}
	if got := found.Remarks(); !slices.Equal(got, remarks) {
		t.Errorf("remarks = %q, want %q", got, remarks)
	}
}

func TestAToolThatDidNotAnswerIsNamedAndNotTrusted(t *testing.T) {
	t.Parallel()
	failed := func(text string) machine.Answer {
		return machine.Answer{Found: true, ExitCode: 1, Stdout: text, Stderr: "no"}
	}
	found := Find(Facts{
		Uv: failed("/x"), UvTools: []string{"mypy"}, Brew: failed("ruff"), Mise: failed(miseList), VSCode: failed(extensions),
	})
	if found.Artefacts != nil {
		t.Errorf("artefacts = %q, want none: a tool that failed proves nothing", texts(found.Artefacts))
	}
	want := []string{"uv: exit 1: no", "brew: exit 1: no", "mise: exit 1: no", "code: exit 1: no"}
	if !slices.Equal(found.Unanswered, want) || !slices.Equal(found.Sweep().Unanswered, want) {
		t.Errorf("unanswered = %q, want %q", found.Unanswered, want)
	}
	odd := Find(Facts{Uv: said("/x"), Mise: said("mise 2026")})
	if len(odd.Unanswered) != 1 || !strings.HasPrefix(odd.Unanswered[0], "mise: ") {
		t.Errorf("unanswered = %q, want the list that is no JSON", odd.Unanswered)
	}
}

func TestWhatBroughtACopyTakesItAway(t *testing.T) {
	t.Parallel()
	cases := []struct {
		artefact Artefact
		there    bool
		want     Removal
	}{
		{Artefact{Kind: uvTool, Name: "mypy"}, false, Removal{Command: []string{"uv", "tool", "uninstall", "mypy"}}},
		{Artefact{Kind: brewFormula, Name: "ruff"}, false, Removal{Command: []string{"brew", "uninstall", "ruff"}}},
		{Artefact{Kind: miseVersion, Name: "ruff@0.12.7"}, false, Removal{Command: []string{"mise", "uninstall", "ruff@0.12.7"}}},
		{Artefact{Kind: extension, Name: "x"}, false, Removal{Remark: "left vscode:x (an extension of the editor -- uninstall it in VS Code)"}},
		{
			Artefact{Kind: executable, Name: "pyright", Path: "/p/bin/pyright", Target: "/p/lib/node_modules/pyright/index.js"},
			true,
			Removal{Paths: []string{"/p/lib/node_modules/pyright", "/p/bin/pyright"}},
		},
		{
			Artefact{Kind: executable, Name: "pyright", Path: "/proj/node_modules/.bin/pyright", Target: "/proj/node_modules/pyright/index.js"},
			true,
			Removal{Remark: "left path:pyright:/proj/node_modules/.bin/pyright (nothing here knows what brought it -- remove it by hand)"},
		},
		{
			Artefact{Kind: executable, Name: "pyright", Path: "/p", Target: "/p/lib/node_modules/pyright-extra/index.js"},
			true,
			Removal{Remark: "left path:pyright:/p (nothing here knows what brought it -- remove it by hand)"},
		},
		{
			Artefact{Kind: executable, Name: "pyright", Path: "/b/bin/pyright", Target: "/b/Cellar/pyright/1.1/libexec/lib/node_modules/pyright/index.js"},
			true,
			Removal{Remark: "left path:pyright:/b/bin/pyright (it is inside a Homebrew formula -- uninstall that with brew)"},
		},
		{
			Artefact{Kind: executable, Name: "pyright", Path: "/b/bin/pyright", Target: "/b/Cellar/pyright/1.1/libexec/lib/node_modules/pyright/index.js"},
			false,
			Removal{Remark: "gone path:pyright:/b/bin/pyright"},
		},
		{
			Artefact{Kind: executable, Name: "mypy", Path: "/x/bin/mypy", Target: "/x/uv/tools/mypy/bin/mypy"},
			false,
			Removal{Remark: "gone path:mypy:/x/bin/mypy"},
		},
	}
	for _, c := range cases {
		got := c.artefact.Removal(c.there)
		if !slices.Equal(got.Command, c.want.Command) || !slices.Equal(got.Paths, c.want.Paths) || got.Remark != c.want.Remark {
			t.Errorf("%s: Removal() = %+v, want %+v", c.artefact, got, c.want)
		}
	}
}

func TestAPruneSaysWhatItCouldNotLookAtAndThatThereIsNothingToDo(t *testing.T) {
	t.Parallel()
	cases := []struct {
		found Found
		want  []string
	}{
		{Found{}, []string{"no retired Python tool was found"}},
		{Found{Unanswered: []string{"uv: exit 1"}}, []string{"not looked at: uv: exit 1", "no retired Python tool was found elsewhere"}},
		{Found{Artefacts: []Artefact{{Kind: uvTool, Name: "mypy"}}}, nil},
	}
	for _, c := range cases {
		if got := c.found.Remarks(); !slices.Equal(got, c.want) {
			t.Errorf("Remarks() of %+v = %q, want %q", c.found, got, c.want)
		}
	}
}
