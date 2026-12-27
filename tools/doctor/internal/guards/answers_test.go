package guards

import (
	"slices"
	"strings"
	"testing"

	"github.com/goccy/go-json"

	"github.com/hironow/dotfiles/tools/doctor/internal/machine"
	"github.com/hironow/dotfiles/tools/doctor/internal/report"
)

// denied is a block as Codex reads it.
const denied = `{"hookSpecificOutput":{"hookEventName":"PreToolUse","permissionDecision":"deny","permissionDecisionReason":"BLOCKED"}}`

// allGuards is a plan with the three guards of one home of each kind.
func allGuards(t *testing.T) Plan {
	t.Helper()
	var claude, codex []map[string]any
	for _, guard := range []string{"command-guard", "files-guard", "secrets-guard"} {
		claude = append(claude, claudeHandler(unixLink, "claude", "pre", "--hook", guard))
		codex = append(codex, codexHandler("'"+unixLink+"' codex pre --hook "+guard+shTail))
	}
	plan := Read([]Home{claudeHome(t, claude...), codexHome(t, codex...)}, posix())
	if len(plan.Guards) != 6 {
		t.Fatalf("guards = %v, want 6", plan.Guards)
	}
	return plan
}

func TestEachGuardIsAskedOnceForABlockAndOnceForAPassInItsAgentsWords(t *testing.T) {
	t.Parallel()
	asked := map[string][]bool{}
	for _, question := range allGuards(t).Questions("/scratch") {
		var input struct {
			Cwd   string `json:"cwd"`
			Event string `json:"hook_event_name"`
			Tool  string `json:"tool_name"`
			Input struct {
				Command string `json:"command"`
				Path    string `json:"file_path"`
				Content string `json:"content"`
			} `json:"tool_input"`
		}
		if err := json.Unmarshal(question.Input, &input); err != nil {
			t.Fatal(err)
		}
		if input.Cwd != "/scratch" || input.Event != "PreToolUse" {
			t.Errorf("%s asks from %q at %q", question.Guard.Name, input.Cwd, input.Event)
		}
		codex := question.Guard.Home == "~/.codex"
		var fits bool
		switch {
		case question.Guard.Name == "command-guard":
			fits = input.Tool == "Bash" && input.Input.Command != ""
		case codex:
			fits = input.Tool == "apply_patch" && strings.HasPrefix(input.Input.Command, "*** Begin Patch\n*** Add File: ") &&
				strings.HasSuffix(input.Input.Command, "\n*** End Patch\n")
		default:
			fits = input.Tool == "Write" && input.Input.Path != "" && input.Input.Content != ""
		}
		if !fits {
			t.Errorf("%s of %s is asked with %s", question.Guard.Name, question.Guard.Home, question.Input)
		}
		key := question.Guard.Home + " " + question.Guard.Name
		asked[key] = append(asked[key], question.Block)
	}
	if len(asked) != 6 {
		t.Errorf("asked %d guards, want 6: %v", len(asked), asked)
	}
	for guard, blocks := range asked {
		if !slices.Equal(blocks, []bool{true, false}) {
			t.Errorf("%s is asked for %v, want one block and one pass", guard, blocks)
		}
	}
}

// answers are those of guards that all do their work, each as its agent
// reads them.
func answers(plan Plan) []Answer {
	var given []Answer
	for _, question := range plan.Questions("/scratch") {
		answer := Answer{Question: question}
		switch {
		case question.Block && question.Guard.Home == "~/.codex":
			answer.Stdout = denied + "\n"
		case question.Block:
			answer.ExitCode, answer.Stderr = 2, "BLOCKED"
		}
		given = append(given, answer)
	}
	return given
}

func TestGuardsThatAllAnswerRightlyAreOneLine(t *testing.T) {
	t.Parallel()
	plan := allGuards(t)
	only(t, Report(Facts{Plan: plan, Answers: answers(plan)}), report.OK, "6 guard(s) in 2 agent home(s)")
}

func TestEveryWrongAnswerIsAnErrorThatNamesTheGuard(t *testing.T) {
	t.Parallel()
	plan := allGuards(t)
	for name, c := range map[string]struct {
		block bool
		wrong Answer
		want  string
	}{
		"lets it through":            {true, Answer{}, "let through"},
		"allows it in words":         {true, Answer{Stdout: `{"hookSpecificOutput":{"permissionDecision":"allow"}}`}, "no clear answer"},
		"blocks what is harmless":    {false, Answer{ExitCode: 2, Stderr: "BLOCKED"}, "blocked"},
		"denies what is harmless":    {false, Answer{Stdout: denied}, "blocked"},
		"fails":                      {true, Answer{ExitCode: 1, Stderr: "BLOCKED"}, "exit 1"},
		"crashes like a block":       {true, Answer{ExitCode: 2, Stderr: "panic: x"}, "exit 2"},
		"its launcher failed in sh":  {true, Answer{ExitCode: 2, Stderr: launcherFailed}, "exit 2"},
		"its launcher failed in ps":  {true, Answer{Stdout: strings.ReplaceAll(denied, "BLOCKED", launcherFailed)}, "no clear answer"},
		"fails on what is harmless":  {false, Answer{ExitCode: 127}, "exit 127"},
		"did not start":              {true, Answer{Problem: "no such file"}, "no such file"},
		"denies, and fails":          {true, Answer{ExitCode: 1, Stdout: denied}, "exit 1"},
		"says what nobody can read":  {false, Answer{Stdout: "hello"}, "no clear answer"},
		"says nothing with a letter": {true, Answer{Stdout: "{}"}, "no clear answer"},
	} {
		given := answers(plan)
		at := slices.IndexFunc(given, func(a Answer) bool { return a.Question.Block == c.block })
		c.wrong.Question = given[at].Question
		given[at] = c.wrong
		line := only(t, Report(Facts{Plan: plan, Answers: given}), report.Err, c.want)
		for _, part := range []string{"~/.claude", "command-guard", "just sync-agents all"} {
			if !strings.Contains(line, part) {
				t.Errorf("%s: %q does not name %q", name, line, part)
			}
		}
	}
}

func TestAGuardThatWasNotAskedIsNoPass(t *testing.T) {
	t.Parallel()
	plan := allGuards(t)
	only(t, Report(Facts{Plan: plan, Answers: answers(plan)[1:]}), report.Err, "11 of 12")
}

func TestTheMadeUpKeyIsNeverPrinted(t *testing.T) {
	t.Parallel()
	plan := allGuards(t)
	given := answers(plan)
	for i := range given {
		given[i].ExitCode, given[i].Stdout, given[i].Stderr = 1, "", string(given[i].Question.Input)
	}
	for _, finding := range Report(Facts{Plan: plan, Answers: given}) {
		if strings.Contains(finding.Line.Detail, madeUpKey()) {
			t.Errorf("a line shows the key: %s", finding.Line)
		}
	}
}

func TestAPlanWithoutQuestionsStillSaysWhy(t *testing.T) {
	t.Parallel()
	only(t, Report(Facts{Plan: Plan{Problems: []string{"the reason"}}}), report.Warn, "the reason")
	only(t, Report(Facts{}), report.Info, "nothing to start")
	only(t, Report(Facts{Problem: "no space left"}), report.Err, "no space left")
}

// only fails unless there is one line, with this level and text, and returns
// its text.
func only(t *testing.T, findings []machine.Finding, level report.Level, text string) string {
	t.Helper()
	if len(findings) != 1 || findings[0].Line.Level != level || !strings.Contains(findings[0].Line.Detail, text) {
		t.Errorf("lines = %v, want one %s with %q", findings, level, text)
		return ""
	}
	return findings[0].Line.Detail
}
