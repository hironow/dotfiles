// Package effort turns Jev's typed answers into an effort for Claude Code and
// into a model and effort for a Codex worker. Values in, values out.
package effort

import "math"

// What Jev is asked, and the thresholds that read its answers. Sonnet 5.5
// guidance: medium for well-specified work, high for harder work. Reserve
// xhigh and max until a workload-specific evaluation proves a gain.
const (
	// URL is the Jev endpoint the shell posts a request to.
	URL = "https://api.typesafe.ai/v1/systemone"
	// Model is the Jev model that answers.
	Model = "jev-latest"
	// TaskLimit is how much of the task text the request carries, in runes.
	TaskLimit = 8000

	// HardScore is the top of the three-level difficulty scale.
	HardScore = 1.5
	// StrictStructure: acting on a false yes costs thinking tokens, so lean high.
	StrictStructure = 0.7
	// ConfidenceFloor: below this Jev is saying "I don't know"; keep the default.
	ConfidenceFloor = 0.5
	// WellScoped marks a specific, repeatable task.
	WellScoped = 0.7
	// EndToEnd marks work that spans many steps and needs sustained judgment.
	EndToEnd = 0.7
	// AstraConfidence: Astra costs far more than Sol, so it needs a confident read.
	AstraConfidence = 0.8
)

// The efforts and models this package returns.
const (
	Medium = "medium"
	High   = "high"
	Low    = "low"

	Sol   = "gpt-6.1-sol"
	Luna  = "gpt-6-luna"
	Astra = "gpt-6-astra"
)

// Answers is Jev's reply, as decoded from JSON.
type Answers map[string]any

// Question is one atomic question for Jev (docs.typesafe.ai).
type Question struct {
	Type         string   `json:"type"`
	Instructions string   `json:"instructions"`
	Criteria     []string `json:"criteria,omitempty"`
}

// Request is the body the shell posts.
type Request struct {
	Model     string              `json:"model"`
	State     string              `json:"state"`
	Questions map[string]Question `json:"questions"`
}

// Questions asks how hard the task is and whether its output must be strictly
// structured.
func Questions() map[string]Question {
	return map[string]Question{
		"difficulty": {
			Type:         "score",
			Instructions: "How demanding is this coding-agent task for the model that performs it?",
			Criteria: []string{
				"Small, well-specified change or lookup with a clear finish line, such as a rename, a typo, or running one command.",
				"Routine multi-step engineering with a known approach, such as adding a test, a simple feature, or a focused bug fix.",
				"Hard or open-ended engineering: unclear cause, cross-cutting design, many files or services, migrations, or long-running multistep tool use.",
			},
		},
		"strict_structure": {
			Type:         "noul",
			Instructions: "Does the task require producing strictly structured output, such as a JSON schema, a typed contract, or a machine-checked format, where a formatting mistake would break a consumer?",
		},
	}
}

// CodexQuestions adds the two questions that pick a gpt-6 model.
//
// OpenAI's guidance (learn.chatgpt.com/docs/models, 2026-09-29): GPT-6.1 Sol has
// near-Astra performance for complex, repeated or long-running work at a lower
// cost, so it is the default for complex coding. Astra is for the most demanding
// end-to-end work (start at low); Luna suits clear, repeatable tasks (start at high).
func CodexQuestions() map[string]Question {
	questions := Questions()
	questions["well_scoped"] = Question{
		Type:         "noul",
		Instructions: "Is this a specific, repeatable task where a good result is easy to recognize, such as extraction, classification, transformation, a structured summary, or a focused code change?",
	}
	questions["end_to_end"] = Question{
		Type:         "noul",
		Instructions: "Does the task span many steps across code, tools, applications or research, and need sustained judgment to reach a complete result?",
	}
	return questions
}

// RequestBody is the request that picks an effort.
func RequestBody(task string) Request {
	return Request{Model: Model, State: clip(task), Questions: Questions()}
}

// CodexRequestBody is the request that picks a Codex model and effort.
func CodexRequestBody(task string) Request {
	return Request{Model: Model, State: clip(task), Questions: CodexQuestions()}
}

func clip(task string) string {
	runes := []rune(task)
	if len(runes) <= TaskLimit {
		return task
	}
	return string(runes[:TaskLimit])
}

// Number reads a usable number. A boolean, a string, null, a missing value,
// NaN and an infinity are all unusable.
func Number(value any) (float64, bool) {
	var number float64
	switch typed := value.(type) {
	case float64:
		number = typed
	case float32:
		number = float64(typed)
	case int:
		number = float64(typed)
	case int64:
		number = float64(typed)
	default:
		return 0, false
	}
	if math.IsNaN(number) || math.IsInf(number, 0) {
		return 0, false
	}
	return number, true
}

// field reads one number out of one answer.
func (a Answers) field(answer, name string) (float64, bool) {
	values, ok := a[answer].(map[string]any)
	if !ok {
		return 0, false
	}
	return Number(values[name])
}

// noul reads a yes/no answer; an unusable one counts as a no.
func (a Answers) noul(answer string) float64 {
	value, ok := a.field(answer, "noul")
	if !ok {
		return -1
	}
	return value
}

// FromAnswers composes the answers into an effort. The strict-structure answer
// is read first: a task whose output must be machine-checked goes high however
// the difficulty reads. Anything unusable means medium.
func FromAnswers(answers Answers) string {
	if noul := answers.noul("strict_structure"); noul >= StrictStructure {
		return High
	}
	score, hasScore := answers.field("difficulty", "score")
	confidence, hasConfidence := answers.field("difficulty", "confidence")
	if !hasScore || !hasConfidence || confidence < ConfidenceFloor {
		return Medium
	}
	if score >= HardScore {
		return High
	}
	return Medium
}

// CodexFromAnswers picks the model and effort for a Codex worker. Anything
// unusable means Sol at medium.
func CodexFromAnswers(answers Answers) (string, string) {
	model, level := Sol, Medium
	score, hasScore := answers.field("difficulty", "score")
	confidence, hasConfidence := answers.field("difficulty", "confidence")
	switch {
	case !hasScore || !hasConfidence || confidence < ConfidenceFloor:
	case score >= HardScore:
		if answers.noul("end_to_end") >= EndToEnd && confidence >= AstraConfidence {
			model, level = Astra, Low
		} else {
			model, level = Sol, High
		}
	case answers.noul("well_scoped") >= WellScoped:
		model, level = Luna, High
	}
	// A strict format means a slip breaks a consumer: one step up where there is room.
	if answers.noul("strict_structure") >= StrictStructure {
		level = stepUp(model, level)
	}
	return model, level
}

func stepUp(model, level string) string {
	switch {
	case model == Sol && level == Medium:
		return High
	case model == Astra && level == Low:
		return Medium
	}
	return level
}
