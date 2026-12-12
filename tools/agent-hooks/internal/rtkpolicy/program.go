package rtkpolicy

import (
	"strings"
	"unicode/utf8"

	"github.com/hironow/dotfiles/tools/agent-hooks/internal/commandguard"
)

type Source int

const (
	Unavailable Source = iota
	FromPath
	FromMise
)

// A relative PATH hit is unsafe, not a miss that permits a fallback.
func ClaudeSource(found, relative bool) Source {
	if !found {
		return FromMise
	}
	if relative {
		return Unavailable
	}
	return FromPath
}

// After a PATH miss, mise must supply an explicit path.
func ClaudeCandidate(path string, windows bool) bool {
	return NamesPath(path, windows)
}

// ToolOutput mirrors the scripts' strict UTF-8 decoding and Python whitespace rules.
func ToolOutput(stdout []byte, ended bool, exit int) string {
	if !ended || exit != 0 || !utf8.Valid(stdout) {
		return ""
	}
	return commandguard.StripPython(string(stdout))
}

func SelectCodex(miseAnswer, onPath string, relative bool) string {
	if relative {
		onPath = ""
	}
	return CodexLauncher(miseAnswer, onPath)
}

func NamesPath(program string, windows bool) bool {
	return strings.Contains(program, "/") || (windows && strings.Contains(program, `\`))
}
