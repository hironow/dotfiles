// Package fake holds installed programs that answer from memory.
package fake

import (
	"io"
	"strings"
	"time"
)

// Answer is what a program prints, what it complains about, and its exit code.
type Answer struct {
	Out string
	// Err is what the program complained about when it failed.
	Err  string
	Code int
}

// Programs maps a command line to its answer. A program is installed when one
// of the command lines starts with its name.
type Programs struct {
	Answers map[string]Answer
	// JobQuestion is the command line of the job check. Jobs answers it, with
	// the number of this check, from 1.
	JobQuestion string
	Jobs        func(check int) Answer
	Checks      int
	// Podman answers the commands of podman that Answers does not hold.
	Podman *Podman
	// Ran holds every other command line, in order.
	Ran []string
}

// Has says whether the program is installed.
func (p *Programs) Has(name string) bool {
	if name == "podman" && p.Podman != nil {
		return true
	}
	for line := range p.Answers {
		if line == name || strings.HasPrefix(line, name+" ") {
			return true
		}
	}
	return false
}

// Output answers a command line. One that it does not know did not run.
func (p *Programs) Output(_ time.Duration, name string, args ...string) (out, problem string, code int) {
	line := strings.Join(append([]string{name}, args...), " ")
	if line == p.JobQuestion {
		p.Checks++
		answer := p.Jobs(p.Checks)
		return answer.Out, answer.Err, answer.Code
	}
	p.Ran = append(p.Ran, line)
	if answer, known := p.Answers[line]; known {
		return answer.Out, answer.Err, answer.Code
	}
	if name == "podman" && p.Podman != nil {
		answer := p.Podman.answer(args)
		return answer.Out, answer.Err, answer.Code
	}
	return "", "", -1
}

// Show answers in the same way, and prints to w.
func (p *Programs) Show(w io.Writer, name string, args ...string) (code int) {
	out, _, code := p.Output(0, name, args...)
	_, _ = io.WriteString(w, out)
	return code
}
