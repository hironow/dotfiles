package main

import (
	"path/filepath"
	"runtime"

	"github.com/hironow/dotfiles/tools/doctor/internal/machine"
	"github.com/hironow/dotfiles/tools/doctor/internal/report"
	"github.com/hironow/dotfiles/tools/doctor/port"
)

// builtChild is a doctor of its own: a built Go binary that reads one part of
// this machine and prints the same lines. doctor runs it, never builds it.
type builtChild struct {
	// name is what its lines and its own findings are named after.
	name string
	// source is the checkout the binary must match, under tools/.
	source string
	args   []string
	// offlineVar is the environment variable with which the operator keeps
	// this checker off the network, by setting it to 1. The checker must
	// know --offline. Empty means the checker has no such switch.
	offlineVar string
	// advisory marks a checker whose error is advice this repository cannot
	// act on, so it may never fail the run (ADR-0065).
	advisory bool
	// missing is the whole line when the binary is not there.
	missing string
}

var builtChildren = []builtChild{
	{
		name:       "ca",
		source:     "ca-doctor",
		args:       []string{"--summary"},
		offlineVar: "CA_DOCTOR_OFFLINE",
		missing:    "CA check unavailable -- run: just ca-doctor-build; then just doctor (docs/runbook/ca-doctor.md)",
	},
	{
		name:    "crypto",
		source:  "crypto-doctor",
		args:    []string{"--summary"},
		missing: "crypto check unavailable -- run: just crypto-doctor-build; then just doctor (crypto-doctor --help)",
	},
	{
		name:     "kernel",
		source:   "kernel-doctor",
		advisory: true,
		missing:  "kernel check unavailable -- run: just kernel-doctor-build; then just doctor (docs/runbook/kernel-doctor.md)",
	},
}

// pythonChild is a checker that still lives in scripts/ and speaks the same
// line protocol. It counts its own findings, so doctor takes its lines and
// watches only for the run that produced none.
type pythonChild struct {
	name string
	// script is the file under scripts/.
	script string
	args   []string
	// unavailable is the line when uv is missing and nothing can be run.
	unavailable string
	// notApplicableExit is the exit code with which the checker says this
	// host is outside its policy.
	notApplicableExit int
	// violationExit is the exit code with which the checker says it ran and
	// found an error. Zero means it ends with 0 whatever it found.
	violationExit int
}

var pythonChildren = []pythonChild{
	{
		name:        "ai-tools",
		script:      "ai_tools_check.py",
		unavailable: "uv missing: cannot check rtk / headroom",
	},
	{
		name:        "agent-hook",
		script:      "agent_hook_doctor.py",
		unavailable: "uv missing: cannot check agent-hook",
	},
	{
		name:              "ollama-inspection",
		script:            "ollama_host.py",
		args:              []string{"--check"},
		unavailable:       "uv missing: Ollama ownership unverified",
		notApplicableExit: 3,
		violationExit:     1,
	},
}

// children runs every child tool and folds its answer into this report.
func (d *doctor) children() []machine.Finding {
	var findings []machine.Finding
	for _, child := range builtChildren {
		findings = append(findings, d.builtChild(child)...)
	}
	hasUv := d.has("uv")
	for _, child := range pythonChildren {
		findings = append(findings, d.pythonChild(child, hasUv)...)
	}
	return findings
}

func (d *doctor) builtChild(child builtChild) []machine.Finding {
	binary := d.path("output", child.source, child.source)
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	if !executable(d.files, binary) {
		return []machine.Finding{{Line: report.Line{
			Level: report.Warn, Name: child.name + "-build", Detail: child.missing,
		}}}
	}
	args := append([]string{"--source", d.path("tools", child.source)}, child.args...)
	if child.offlineVar != "" && d.env(child.offlineVar) == "1" {
		args = append(args, "--offline")
	}
	out := d.run(binary, args...)
	run := report.ChildRun{ExitCode: out.ExitCode, Output: out.Combined()}
	verdict := report.AcceptChild(child.name, run)
	if child.advisory {
		verdict = report.AcceptAdvisoryChild(child.name, run)
	}
	return fromVerdict(verdict)
}

func (d *doctor) pythonChild(child pythonChild, hasUv bool) []machine.Finding {
	policy := report.Lenient{
		Name:              child.name,
		Ran:               hasUv,
		Unavailable:       child.unavailable,
		NotApplicableExit: child.notApplicableExit,
		ViolationExit:     child.violationExit,
	}
	var out port.Output
	if hasUv {
		args := append([]string{"run", "--frozen", filepath.Join(d.root, "scripts", child.script)}, child.args...)
		out = d.run("uv", args...)
	}
	// The checker speaks on stdout. stderr carries what `uv run` has to say
	// about this environment, which is never a finding about the machine.
	return fromVerdict(policy.Take(report.ChildRun{
		ExitCode: out.ExitCode,
		Output:   out.Stdout,
		Noise:    out.Stderr,
	}))
}

// fromVerdict turns a child's verdict into this report's findings: the lines
// it was believed for, or the single line that says why it was not.
func fromVerdict(verdict report.ChildVerdict) []machine.Finding {
	var findings []machine.Finding
	for _, line := range verdict.Lines {
		findings = append(findings, machine.Finding{Line: line})
	}
	if verdict.Problem != (report.Line{}) {
		findings = append(findings, machine.Finding{Line: verdict.Problem})
	}
	return findings
}
