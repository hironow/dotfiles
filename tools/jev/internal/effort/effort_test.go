package effort_test

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	json "github.com/goccy/go-json"

	"github.com/hironow/dotfiles/tools/jev/internal/effort"
)

// The case tables are shared with the Pi extension (TypeScript) and were the
// Python launcher's tables before that. They are the contract for these two
// decisions, so both implementations read the same file.
const cases = "../../../../tests/unit"

func readCases[T any](t *testing.T, name string) []T {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(cases, name))
	if err != nil {
		t.Fatalf("read the case table: %v", err)
	}
	var table []T
	if err := json.Unmarshal(raw, &table); err != nil {
		t.Fatalf("decode the case table: %v", err)
	}
	if len(table) == 0 {
		t.Fatalf("%s holds no cases", name)
	}
	return table
}

func TestFromAnswers(t *testing.T) {
	type testCase struct {
		Name     string         `json:"name"`
		Answers  effort.Answers `json:"answers"`
		Expected string         `json:"expected"`
	}
	for _, c := range readCases[testCase](t, "jev_effort_cases.json") {
		t.Run(c.Name, func(t *testing.T) {
			if got := effort.FromAnswers(c.Answers); got != c.Expected {
				t.Errorf("effort = %q, want %q", got, c.Expected)
			}
		})
	}
}

func TestCodexFromAnswers(t *testing.T) {
	type testCase struct {
		Name     string         `json:"name"`
		Answers  effort.Answers `json:"answers"`
		Expected []string       `json:"expected"`
	}
	for _, c := range readCases[testCase](t, "jev_codex_cases.json") {
		t.Run(c.Name, func(t *testing.T) {
			if len(c.Expected) != 2 {
				t.Fatalf("the case must expect a model and an effort, got %v", c.Expected)
			}
			model, level := effort.CodexFromAnswers(c.Answers)
			if model != c.Expected[0] || level != c.Expected[1] {
				t.Errorf("codex = (%q, %q), want (%q, %q)", model, level, c.Expected[0], c.Expected[1])
			}
		})
	}
}

// The questions are a contract with Jev and with the Pi extension, which sends
// the same ones. The file is the shared copy.
func TestQuestionsMatchTheSharedTable(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(cases, "jev_questions.json"))
	if err != nil {
		t.Fatalf("read the questions: %v", err)
	}
	var want map[string]effort.Question
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatalf("decode the questions: %v", err)
	}
	got := effort.Questions()
	if len(got) != len(want) {
		t.Fatalf("asked %d questions, want %d", len(got), len(want))
	}
	for name, question := range want {
		mine, ok := got[name]
		if !ok {
			t.Fatalf("the question %q is missing", name)
		}
		if mine.Type != question.Type || mine.Instructions != question.Instructions {
			t.Errorf("question %q = %+v, want %+v", name, mine, question)
		}
		if len(mine.Criteria) != len(question.Criteria) {
			t.Fatalf("question %q has %d criteria, want %d", name, len(mine.Criteria), len(question.Criteria))
		}
		for i, criterion := range question.Criteria {
			if mine.Criteria[i] != criterion {
				t.Errorf("question %q criterion %d = %q, want %q", name, i, mine.Criteria[i], criterion)
			}
		}
	}
}

func TestCodexQuestionsAddTwoAndKeepTheOthers(t *testing.T) {
	plain, codex := effort.Questions(), effort.CodexQuestions()
	for name, question := range plain {
		if codex[name].Instructions != question.Instructions {
			t.Errorf("the Codex request changed the question %q", name)
		}
	}
	for _, name := range []string{"well_scoped", "end_to_end"} {
		if codex[name].Type != "noul" {
			t.Errorf("the Codex request is missing the %q question", name)
		}
	}
	if len(codex) != len(plain)+2 {
		t.Errorf("the Codex request asks %d questions, want %d", len(codex), len(plain)+2)
	}
}

func TestRequestBodyClipsTheTaskByRunes(t *testing.T) {
	task := strings.Repeat("あ", effort.TaskLimit+100)
	body := effort.RequestBody(task)
	if got := len([]rune(body.State)); got != effort.TaskLimit {
		t.Errorf("the request carries %d runes, want %d", got, effort.TaskLimit)
	}
	if body.Model != effort.Model {
		t.Errorf("model = %q, want %q", body.Model, effort.Model)
	}
	short := effort.CodexRequestBody("fix the test")
	if short.State != "fix the test" {
		t.Errorf("a short task was changed: %q", short.State)
	}
}

// The thresholds are inclusive, and the three tests below hold each boundary
// where a step either way changes the model or the effort a worker runs at.

func TestAConfidenceExactlyAtTheFloorIsStillUsable(t *testing.T) {
	answers := effort.Answers{"difficulty": map[string]any{
		"score": effort.HardScore, "confidence": effort.ConfidenceFloor,
	}}
	model, level := effort.CodexFromAnswers(answers)
	if model != effort.Sol || level != effort.High {
		t.Fatalf("codex = (%q, %q), want (%q, %q)", model, level, effort.Sol, effort.High)
	}
}

func TestAStrictStructureExactlyAtTheThresholdStepsUp(t *testing.T) {
	answers := effort.Answers{"strict_structure": map[string]any{"noul": effort.StrictStructure}}
	model, level := effort.CodexFromAnswers(answers)
	if model != effort.Sol || level != effort.High {
		t.Fatalf("codex = (%q, %q), want (%q, %q)", model, level, effort.Sol, effort.High)
	}
}

// Half a difficulty answer is no difficulty answer: without a score nothing is
// known about the task, so the well-scoped answer must not pick a model.
func TestADifficultyWithoutAScoreKeepsTheDefault(t *testing.T) {
	answers := effort.Answers{
		"difficulty":  map[string]any{"confidence": 0.9},
		"well_scoped": map[string]any{"noul": 0.9},
	}
	model, level := effort.CodexFromAnswers(answers)
	if model != effort.Sol || level != effort.Medium {
		t.Fatalf("codex = (%q, %q), want (%q, %q)", model, level, effort.Sol, effort.Medium)
	}
}

func TestNumberRejectsWhatIsNotAUsableNumber(t *testing.T) {
	for name, value := range map[string]any{
		"a boolean":  true,
		"a string":   "2",
		"null":       nil,
		"a list":     []any{},
		"an object":  map[string]any{},
		"NaN":        math.NaN(),
		"+infinity":  math.Inf(1),
		"-infinity":  math.Inf(-1),
		"no value":   any(nil),
		"an integer": 2, // usable, checked below
	} {
		got, ok := effort.Number(value)
		if name == "an integer" {
			if !ok || got != 2 {
				t.Errorf("an integer must be usable, got (%v, %v)", got, ok)
			}
			continue
		}
		if ok {
			t.Errorf("%s must be unusable, got %v", name, got)
		}
	}
}
