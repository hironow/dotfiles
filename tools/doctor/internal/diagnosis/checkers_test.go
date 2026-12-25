package diagnosis

import (
	"slices"
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/doctor/internal/machine"
)

func byName(t *testing.T, checkers []Checker, name string) Checker {
	t.Helper()
	for _, checker := range checkers {
		if checker.name == name {
			return checker
		}
	}
	t.Fatalf("no checker %q", name)
	return Checker{}
}

func TestACheckerIsStartedFromTheCheckout(t *testing.T) {
	t.Parallel()
	cases := []struct {
		system  machine.OS
		name    string
		program string
		args    []string
	}{
		{machine.Linux, "ca", "/c/output/ca-doctor/ca-doctor", []string{"--source", "/c/tools/ca-doctor", "--summary"}},
		{machine.Windows, "crypto", "/c/output/crypto-doctor/crypto-doctor.exe", []string{"--source", "/c/tools/crypto-doctor", "--summary"}},
		{machine.Darwin, "kernel", "/c/output/kernel-doctor/kernel-doctor", []string{"--source", "/c/tools/kernel-doctor"}},
		{machine.Linux, "ai-tools", "uv", []string{"run", "--frozen", "/c/scripts/ai_tools_check.py"}},
		{machine.Windows, "agent-hook", "uv", []string{"run", "--frozen", "/c/scripts/agent_hook_doctor.py"}},
		{machine.Linux, "ollama-inspection", "uv", []string{"run", "--frozen", "/c/scripts/ollama_host.py", "--check"}},
	}
	for _, c := range cases {
		checker := byName(t, Checkers(machine.Host{OS: c.system}, "/c", ""), c.name)
		if checker.Program != c.program || !slices.Equal(checker.Args, c.args) {
			t.Errorf("%s = %q %q, want %q %q", c.name, checker.Program, checker.Args, c.program, c.args)
		}
	}
	if all := Checkers(machine.Host{}, "/c", ""); len(all) != 6 {
		t.Errorf("checkers = %d, want 6", len(all))
	}
}

func TestTheCaCheckGoesOnTheNetworkUnlessTheOperatorSaysOffline(t *testing.T) {
	t.Parallel()
	for value, offline := range map[string]bool{"": false, "0": false, "1": true} {
		for _, checker := range Checkers(machine.Host{}, "/c", value) {
			// The variable is the CA check's own: the others keep theirs.
			want := offline && checker.name == "ca"
			if got := slices.Contains(checker.Args, "--offline"); got != want {
				t.Errorf("CA_DOCTOR_OFFLINE=%q: %s has --offline = %v, want %v", value, checker.name, got, want)
			}
		}
	}
}

func TestACheckersAnswerIsBelievedOnlyWhenItFits(t *testing.T) {
	t.Parallel()
	missing := machine.Answer{ExitCode: 127, Stderr: "not found"}
	answer := func(exitCode int, stdout, stderr string) machine.Answer {
		return machine.Answer{Found: true, ExitCode: exitCode, Stdout: stdout, Stderr: stderr}
	}
	cases := []struct {
		about  string
		name   string
		answer machine.Answer
		want   []string
	}{
		{"a built one that is not there", "ca", missing, []string{"WARN ca-build - CA check unavailable"}},
		{"another one", "crypto", missing, []string{"WARN crypto-build - crypto check unavailable"}},
		{"and the last one", "kernel", missing, []string{"WARN kernel-build - kernel check unavailable"}},
		{"its own lines", "ca", answer(0, "OK   a - b", ""), []string{"OK   a - b"}},
		{"an error of a built one", "ca", answer(2, "ERR  a - b", ""), []string{"ERR  a - b"}},
		{"a crash on stderr", "ca", answer(2, "OK   a - b", "panic: x"), []string{"WARN ca-check - 1 line(s)"}},
		{"an exit code that does not fit", "crypto", answer(1, "OK   a - b", ""), []string{"WARN crypto-check - checker did not finish"}},
		{"advice is no error", "kernel", answer(2, "ERR  a - b", ""), []string{"WARN kernel-check - checker did not finish"}},
		{"advice may warn", "kernel", answer(1, "WARN a - b", ""), []string{"WARN a - b"}},
		{"no uv", "ai-tools", missing, []string{"WARN ai-tools - uv missing: cannot check rtk / headroom"}},
		{"no uv for the hook", "agent-hook", missing, []string{"WARN agent-hook - uv missing: cannot check agent-hook"}},
		{"no uv for ollama", "ollama-inspection", missing, []string{"WARN ollama-inspection - uv missing: Ollama ownership unverified"}},
		{"what uv says is no finding", "ai-tools", answer(0, "OK   a - b", "Installed 3 packages"), []string{"OK   a - b"}},
		{"a script that crashed", "agent-hook", answer(1, "", "Traceback\nboom"), []string{"WARN agent-hook - check did not run (exit 1): boom"}},
		{"a host outside its policy", "ollama-inspection", answer(3, "", ""), nil},
		{"only ollama knows that answer", "ai-tools", answer(3, "", ""), []string{"WARN ai-tools - check did not run (exit 3)"}},
		{"a violation is an answer", "ollama-inspection", answer(1, "ERR  a - b", ""), []string{"ERR  a - b"}},
		{"a line and a doubt", "ai-tools", answer(1, "ERR  a - b", ""), []string{"ERR  a - b", "WARN ai-tools - check did not run (exit 1)"}},
	}
	for _, c := range cases {
		t.Run(c.about, func(t *testing.T) {
			t.Parallel()
			checked := Checked{Checker: byName(t, Checkers(machine.Host{}, "/c", ""), c.name), Answer: c.answer}
			got := checked.findings()
			if len(got) != len(c.want) {
				t.Fatalf("lines = %v, want %q", got, c.want)
			}
			for i, want := range c.want {
				if !strings.HasPrefix(got[i].Line.String(), want) {
					t.Errorf("line = %q, want %q", got[i].Line, want)
				}
			}
		})
	}
}

func TestTheCheckersSpeakLast(t *testing.T) {
	t.Parallel()
	checked := Checked{Checker: Checkers(machine.Host{}, "/c", "")[0], Answer: said("OK   a - b")}
	got := names(Findings(Facts{Checked: []Checked{checked}}))
	if got[len(got)-1] != "a" {
		t.Errorf("lines = %q, want that of the checker at the end", got)
	}
}
