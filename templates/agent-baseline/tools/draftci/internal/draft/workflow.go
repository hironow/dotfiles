// Package draft evaluates the draft-PR skip policy from workflow data.
package draft

import (
	"encoding/base64"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

type job struct {
	condition string
	needs     []string
	codeql    bool
}

const (
	// These predicates are false for a draft pull_request. Do not treat a substring as a gate.
	falseAtom     = `^(?:github\.event\.pull_request\.draft\s*==\s*false|!\s*github\.event\.pull_request\.draft|github\.event_name\s*!=\s*'pull_request'|false)$`
	quotedLiteral = `'(?:[^']|'')*'`
	statusCall    = `(?i)\b(?:always|cancelled|failure|success)\s*\(`
)

// splitAt ignores operators inside quoted literals, calls, and subscripts.
func splitAt(s, op string) (string, string, bool) {
	depth := 0
	quote := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '\'' {
			if quote && i+1 < len(s) && s[i+1] == '\'' {
				i++
				continue
			}
			quote = !quote
			continue
		}
		if quote {
			continue
		}
		switch c {
		case '(', '[':
			depth++
		case ')', ']':
			depth--
		}
		if depth == 0 && strings.HasPrefix(s[i:], op) {
			return s[:i], s[i+len(op):], true
		}
	}
	return "", "", false
}

func falseOnDraft(s string, atom *regexp.Regexp) bool {
	s = strings.TrimSpace(s)
	if a, b, ok := splitAt(s, "||"); ok {
		return falseOnDraft(a, atom) && falseOnDraft(b, atom)
	}
	if a, b, ok := splitAt(s, "&&"); ok {
		return falseOnDraft(a, atom) || falseOnDraft(b, atom)
	}
	if strings.HasPrefix(s, "(") && strings.HasSuffix(s, ")") {
		inner := s[1 : len(s)-1] // Strip only an enclosing pair, not (a) == (b).
		if balanced(inner) {
			return falseOnDraft(inner, atom)
		}
	}
	return atom.MatchString(s)
}

func balanced(s string) bool {
	depth := 0
	q := false
	for _, c := range s {
		switch {
		case c == '\'':
			q = !q
		case q:
			continue
		case c == '(':
			depth++
		case c == ')':
			depth--
			if depth < 0 {
				return false
			}
		}
	}
	return depth == 0 && !q
}

// CheckProjection checks an inert TSV projection, never workflow code.
func CheckProjection(out string) error {
	jobs := map[string]job{}
	var types []string
	isPR, sawEvent := false, false
	for line := range strings.SplitSeq(strings.TrimSuffix(out, "\n"), "\n") {
		if line == "" {
			continue
		}
		f := strings.Split(line, "\t")
		switch {
		case len(f) == 2 && f[0] == "event":
			sawEvent = sawEvent || f[1] != "" && f[1] != "null"
			isPR = isPR || f[1] == "pull_request"
		case len(f) == 2 && f[0] == "type":
			types = append(types, f[1])
		case len(f) == 5 && f[0] == "job":
			data, e := base64.StdEncoding.DecodeString(f[2])
			if e != nil {
				return e
			}
			condition := strings.TrimSpace(string(data))
			if strings.HasPrefix(condition, "${{") && strings.HasSuffix(condition, "}}") {
				condition = strings.TrimSpace(condition[3 : len(condition)-2])
			}
			jobs[f[1]] = job{condition, strings.FieldsFunc(f[3], func(r rune) bool { return r == ',' }), f[4] != "0"}
		default:
			return errors.New("invalid workflow projection")
		}
	}
	if !sawEvent {
		return errors.New("missing workflow event")
	}
	if !isPR {
		return nil
	}
	return checkJobs(types, jobs)
}

func checkJobs(types []string, jobs map[string]job) error {
	if len(jobs) == 0 {
		return errors.New("no jobs in pull_request workflow")
	}
	onlyCodeQL := slices.Equal(types, []string{"labeled"})
	for _, j := range jobs {
		onlyCodeQL = onlyCodeQL && j.codeql
	}
	if onlyCodeQL {
		return nil
	}
	if !slices.Contains(types, "ready_for_review") {
		return errors.New("pull_request.types requires ready_for_review")
	}
	// Least fixed point: no cycle or unknown dependency can establish a proof by itself.
	atom, status, literal := regexp.MustCompile(falseAtom), regexp.MustCompile(statusCall), regexp.MustCompile(quotedLiteral)
	skipped := map[string]bool{}
	for {
		before := len(skipped)
		for name, j := range jobs {
			if falseOnDraft(j.condition, atom) {
				skipped[name] = true
				continue
			}
			if !status.MatchString(literal.ReplaceAllString(j.condition, "''")) {
				for _, n := range j.needs {
					if skipped[n] {
						skipped[name] = true
						break
					}
				}
			}
		}
		if before == len(skipped) {
			break
		}
	}
	var unsafe []string
	for name := range jobs {
		if !skipped[name] {
			unsafe = append(unsafe, name)
		}
	}
	if len(unsafe) > 0 {
		slices.Sort(unsafe)
		return fmt.Errorf("draft skip not established for jobs: %s", strings.Join(unsafe, ", "))
	}
	return nil
}
