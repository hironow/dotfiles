package jobaudit

import "time"

// RunWindow counts completed runs in API order, including skipped runs.
type RunWindow struct {
	Limit  int
	read   int
	oldest time.Time
	cut    bool
}
type RunAction struct{ Unfinished, Stop, ReadJobs bool }

func (w RunWindow) More() bool { return w.read < w.Limit }

// Observe consumes one run; unfinished runs are recorded even at the page boundary.
func (w *RunWindow) Observe(status, conclusion string, created time.Time) RunAction {
	if status != "" && status != "completed" {
		return RunAction{Unfinished: true}
	}
	if !w.More() {
		w.cut = true
		return RunAction{Stop: true}
	}
	w.read++
	if w.oldest.IsZero() || created.Before(w.oldest) {
		w.oldest = created
	}
	switch conclusion {
	case "success", "failure", "timed_out", "cancelled":
		return RunAction{ReadJobs: true}
	default:
		return RunAction{}
	}
}

func (w *RunWindow) FullPage() {
	if !w.More() {
		w.cut = true
	}
}

func (w RunWindow) Start() time.Time {
	if w.cut {
		return w.oldest
	}
	return time.Time{}
}

func LaterWindow(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}
