package main

import (
	"fmt"

	"github.com/hironow/dotfiles/tools/jev/internal/effort"
	"github.com/hironow/dotfiles/tools/jev/internal/launch"
)

// chooseEffort asks Jev once. No key, no answer, or an answer it cannot use
// all mean the host's own profile: Sonnet 5.5 at medium.
func (w World) chooseEffort(task, key string) string {
	if key == "" {
		fmt.Fprintln(w.Err, "Jev: no TYPESAFE_API_KEY; using Sonnet 5.5 medium")
		return effort.FromAnswers(nil)
	}
	answers, err := w.Oracle.Ask(effort.RequestBody(task), key)
	if err != nil {
		// Never print the body or the headers of a reply: an upstream error
		// may echo the key back.
		fmt.Fprintf(w.Err, "Jev: no valid selection (%s)\n", reason(err))
		return effort.FromAnswers(nil)
	}
	return effort.FromAnswers(answers)
}

// chooseCodex asks Jev for a Codex worker's model and effort.
func (w World) chooseCodex(task, key string) (string, string) {
	if key == "" {
		fmt.Fprintln(w.Err, "Jev: no TYPESAFE_API_KEY; using gpt-6.1-sol medium")
		return effort.CodexFromAnswers(nil)
	}
	answers, err := w.Oracle.Ask(effort.CodexRequestBody(task), key)
	if err != nil {
		fmt.Fprintf(w.Err, "Jev: no valid selection (%s)\n", reason(err))
		return effort.CodexFromAnswers(nil)
	}
	return effort.CodexFromAnswers(answers)
}

// reason is what went wrong, in a few words. The Oracle adapter is the only
// source of these errors and never puts a reply's contents into one.
func reason(err error) string {
	return err.Error()
}

// sessionEffort is the effort for one launch. A session resumed without a
// prompt has nothing for Jev to judge, so it keeps the host's profile.
func (w World) sessionEffort(asked launch.Launch, key string) string {
	if !asked.HasTask() {
		w.tell("Jev: resuming without a prompt; using Sonnet 5.5 medium")
		return effort.FromAnswers(nil)
	}
	return w.chooseEffort(asked.Prompt, key)
}
