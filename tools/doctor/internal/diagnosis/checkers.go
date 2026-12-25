package diagnosis

import (
	"path"

	"github.com/hironow/dotfiles/tools/doctor/internal/machine"
	"github.com/hironow/dotfiles/tools/doctor/internal/report"
)

// Checker is a doctor of its own that reads one part of this machine and
// prints the same lines. doctor runs it, never builds it.
type Checker struct {
	Program string
	Args    []string
	name    string
	// built marks a Go binary of this repository. It counts nothing for
	// doctor and must end with the exit code that fits its lines.
	built bool
	// advisory marks a checker whose error is advice this repository cannot
	// act on, so it may never fail the run (ADR-0065).
	advisory bool
	// missing is the whole line when the program is not there.
	missing string
	// notApplicableExit is the exit code with which the checker says this
	// host is outside its policy. Zero means it has no such answer.
	notApplicableExit int
	// violationExit is the exit code with which the checker says it ran and
	// found an error. Zero means it ends with 0 whatever it found.
	violationExit int
}

// Checked is a checker and what it said.
type Checked struct {
	Checker Checker
	Answer  machine.Answer
}

// Checkers are those of the checkout at root. caOffline is what
// CA_DOCTOR_OFFLINE is set to: with 1 the operator keeps the CA check off the
// network.
func Checkers(host machine.Host, root, caOffline string) []Checker {
	built := func(name string, args ...string) Checker {
		program := path.Join(root, "output", name+"-doctor", name+"-doctor")
		if host.OS == machine.Windows {
			program += ".exe"
		}
		return Checker{
			Program: program,
			Args:    append([]string{"--source", path.Join(root, "tools", name+"-doctor")}, args...),
			name:    name, built: true,
		}
	}
	script := func(name, file string, args ...string) Checker {
		return Checker{
			Program: "uv",
			Args:    append([]string{"run", "--frozen", path.Join(root, "scripts", file)}, args...),
			name:    name,
		}
	}

	ca := built("ca", "--summary")
	ca.missing = "CA check unavailable -- run: just ca-doctor-build; then just doctor (docs/runbook/ca-doctor.md)"
	if caOffline == "1" {
		ca.Args = append(ca.Args, "--offline")
	}
	crypto := built("crypto", "--summary")
	crypto.missing = "crypto check unavailable -- run: just crypto-doctor-build; then just doctor (crypto-doctor --help)"
	kernel := built("kernel")
	kernel.advisory = true
	kernel.missing = "kernel check unavailable -- run: just kernel-doctor-build; then just doctor (docs/runbook/kernel-doctor.md)"

	aiTools := script("ai-tools", "ai_tools_check.py")
	aiTools.missing = "uv missing: cannot check rtk / headroom"
	agentHook := script("agent-hook", "agent_hook_doctor.py")
	agentHook.missing = "uv missing: cannot check agent-hook"
	ollama := script("ollama-inspection", "ollama_host.py", "--check")
	ollama.missing = "uv missing: Ollama ownership unverified"
	ollama.notApplicableExit = 3
	ollama.violationExit = 1

	return []Checker{ca, crypto, kernel, aiTools, agentHook, ollama}
}

// findings are the lines the checker was believed for, and the line that says
// why it was not.
func (c Checked) findings() []machine.Finding {
	verdict := c.verdict()
	var findings []machine.Finding
	for _, line := range verdict.Lines {
		findings = append(findings, machine.Finding{Line: line})
	}
	if verdict.Problem != (report.Line{}) {
		findings = append(findings, machine.Finding{Line: verdict.Problem})
	}
	return findings
}

func (c Checked) verdict() report.ChildVerdict {
	checker, answer := c.Checker, c.Answer
	if !checker.built {
		// The script speaks on stdout. stderr carries what `uv run` has to say
		// about this environment, which is never a finding about the machine.
		return report.Lenient{
			Name: checker.name, Ran: answer.Found, Unavailable: checker.missing,
			NotApplicableExit: checker.notApplicableExit, ViolationExit: checker.violationExit,
		}.Take(report.ChildRun{ExitCode: answer.ExitCode, Output: answer.Stdout, Noise: answer.Stderr})
	}
	if !answer.Found {
		return report.ChildVerdict{Problem: report.Line{
			Level: report.Warn, Name: checker.name + "-build", Detail: checker.missing,
		}}
	}
	run := report.ChildRun{ExitCode: answer.ExitCode, Output: answer.Combined()}
	if checker.advisory {
		return report.AcceptAdvisoryChild(checker.name, run)
	}
	return report.AcceptChild(checker.name, run)
}
