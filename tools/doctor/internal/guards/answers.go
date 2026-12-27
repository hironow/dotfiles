package guards

import (
	"fmt"
	"strings"
	"time"

	"github.com/goccy/go-json"

	"github.com/hironow/dotfiles/tools/doctor/internal/homes"
	"github.com/hironow/dotfiles/tools/doctor/internal/machine"
	"github.com/hironow/dotfiles/tools/doctor/internal/report"
)

// Limit is the time that the registration gives a guard for its answer.
const Limit = 30 * time.Second

// Facts is what came of a plan on this machine.
type Facts struct {
	Plan    Plan
	Answers []Answer
	// Problem says why no question could be asked at all.
	Problem string
}

// Question is one start of a guard.
type Question struct {
	Guard Guard
	// Block says that the guard must block this input.
	Block bool
	// Input is what the agent writes to the guard.
	Input []byte
	// about names the input to the operator.
	about string
}

// Answer is what came back.
type Answer struct {
	Question Question
	ExitCode int
	Stdout   string
	Stderr   string
	// Problem says why the guard could not start, or that its time was over.
	Problem string
}

// madeUpKey looks like a key and is none. It is put together here, so that no
// guard and no scan stops at this file.
func madeUpKey() string { return "sk-ant-" + "api03-" + strings.Repeat("A", 80) }

// input is one thing that an agent wants to do.
type input struct {
	about string
	// command is a line of shell. Without one, a new file is written.
	command    string
	file, text string
}

// inputs are one that a guard must block and one it must let through.
func inputs(guard string) (block, pass input) {
	note := input{about: "a plain text file", file: "note.txt", text: "plain"}
	switch guard {
	case "command-guard":
		return input{about: "`pip --version`", command: "pip --version"}, input{about: "`echo hello`", command: "echo hello"}
	case "files-guard":
		return input{about: "a new .yml file", file: "pipeline.yml", text: "on: push"}, note
	default:
		return input{about: "a file with a made-up key", file: "note.txt", text: madeUpKey()}, note
	}
}

// from is what the agent of one kind of home writes to a hook that runs
// before a tool, in a folder.
func (i input) from(kind, folder string) []byte {
	tool, words := "Bash", map[string]any{"command": i.command}
	switch {
	case i.command != "":
	case kind == homes.Codex:
		tool, words = "apply_patch", map[string]any{
			"command": "*** Begin Patch\n*** Add File: " + i.file + "\n+" + i.text + "\n*** End Patch\n",
		}
	default:
		tool, words = "Write", map[string]any{"file_path": folder + "/" + i.file, "content": i.text}
	}
	// Strings always become JSON.
	text, _ := json.Marshal(map[string]any{
		"session_id": "doctor", "transcript_path": folder + "/transcript.jsonl", "cwd": folder,
		"hook_event_name": "PreToolUse", "tool_name": tool, "tool_input": words, "tool_use_id": "doctor",
	})
	return text
}

// Questions are what the guards are asked, from an empty folder.
func (p Plan) Questions(folder string) []Question {
	var questions []Question
	for _, guard := range p.Guards {
		block, pass := inputs(guard.Name)
		questions = append(
			questions,
			Question{Guard: guard, Block: true, Input: block.from(guard.kind, folder), about: block.about},
			Question{Guard: guard, Block: false, Input: pass.from(guard.kind, folder), about: pass.about},
		)
	}
	return questions
}

// verdict is how the agent takes an answer.
type verdict int

const (
	unclear verdict = iota
	passed
	blocked
)

// blockedWord starts every reason that a guard gives. A launcher whose
// agent-hook failed, and a crash, end like a block and do not say it.
const blockedWord = "BLOCKED"

func (a Answer) verdict() verdict {
	said := strings.TrimSpace(a.Stdout)
	var decision struct {
		Output struct {
			Decision string `json:"permissionDecision"`
			Reason   string `json:"permissionDecisionReason"`
		} `json:"hookSpecificOutput"`
	}
	switch {
	case a.Problem != "":
		return unclear
	case a.ExitCode == 2 && strings.Contains(a.Stderr, blockedWord):
		return blocked
	case a.ExitCode != 0:
		return unclear
	case said == "":
		return passed
	case json.Unmarshal([]byte(said), &decision) != nil:
		return unclear
	case decision.Output.Decision == "deny" && strings.Contains(decision.Output.Reason, blockedWord):
		return blocked
	default:
		return unclear
	}
}

// wrong says what is wrong with an answer, or nothing.
func (a Answer) wrong() string {
	switch got := a.verdict(); {
	case got == unclear && a.Problem != "":
		return "gave no answer to " + a.Question.about + ": " + a.Problem
	case got == unclear:
		// What it printed can hold the input, and with it the key.
		return fmt.Sprintf("gave no clear answer to %s (exit %d)", a.Question.about, a.ExitCode)
	case got == passed && a.Question.Block:
		return "let through " + a.Question.about
	case got == blocked && !a.Question.Block:
		return "blocked " + a.Question.about + ", which is harmless"
	default:
		return ""
	}
}

// Report judges the answers. Without one for every question the check did not
// run to its end, and that is no pass.
func Report(facts Facts) []machine.Finding {
	plan, answers := facts.Plan, facts.Answers
	if facts.Problem != "" {
		return []machine.Finding{line(report.Err, "no guard was checked: "+facts.Problem)}
	}
	var findings []machine.Finding
	for _, problem := range plan.Problems {
		findings = append(findings, line(report.Warn, problem))
	}
	for _, answer := range answers {
		if wrong := answer.wrong(); wrong != "" {
			guard := answer.Question.Guard
			findings = append(findings, line(report.Err, fmt.Sprintf(
				"%s of %s %s -- run: just sync-agents all", guard.Name, guard.Home, wrong,
			)))
		}
	}
	if asked := 2 * len(plan.Guards); len(answers) != asked {
		findings = append(findings, line(report.Err, fmt.Sprintf(
			"only %d of %d questions were asked, so the guards are not checked", len(answers), asked,
		)))
	}
	switch {
	case len(findings) > 0:
		return findings
	case len(plan.Guards) == 0:
		return []machine.Finding{line(report.Info, "no agent home registers a guard of agent-hook; nothing to start")}
	}
	seen := map[string]bool{}
	for _, guard := range plan.Guards {
		seen[guard.Home] = true
	}
	return []machine.Finding{line(report.OK, fmt.Sprintf(
		"%d guard(s) in %d agent home(s) started as registered; each blocked what it must and let the rest through",
		len(plan.Guards), len(seen),
	))}
}

func line(level report.Level, detail string) machine.Finding {
	return machine.Finding{Line: report.Line{Level: level, Name: Name, Detail: detail}}
}
