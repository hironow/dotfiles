// Package rtkpolicy decides which RTK rewrites to forward and which fields to retain.
package rtkpolicy

import (
	"errors"
	"strconv"
	"strings"

	"github.com/hironow/dotfiles/tools/agent-hooks/internal/ir"
	"github.com/hironow/dotfiles/tools/agent-hooks/internal/pyshlex"
)

const (
	launcher       = "rtk"
	vetoedCommand  = "git"
	worktreeMarker = "/.claude/worktrees/"
)

// Rewrite distinguishes absent or non-string commands from empty strings.
type Rewrite struct {
	Command              string
	HasCommand, HasEvent bool
}

type Edit struct {
	Command          string
	UpdatedInputOnly bool
	DefaultEvent     string
}

// Claude strips permission decisions (ADR 0047), even when no command changes.
func Claude(in Rewrite, cwd, miseLauncher string) (Edit, bool) {
	if in.HasCommand && inIsolationWorktree(cwd) && isVetoedRewrite(in.Command) {
		return Edit{}, false
	}
	edit := Edit{UpdatedInputOnly: true}
	if !in.HasEvent {
		edit.DefaultEvent = "PreToolUse"
	}
	if miseLauncher != "" && in.HasCommand {
		rest, ok := plainRewrite(in.Command)
		if !ok {
			return Edit{}, false
		}
		edit.Command = Quote(miseLauncher) + rest
	}
	return edit, true
}

// Codex retains the entire answer, including denials. The path must work unquoted in pwsh.
func Codex(in Rewrite, launcher string) (Edit, bool) {
	rest, ok := plainRewrite(in.Command)
	path := windowsPathWithSlashes(launcher)
	if !ok || !isUnquotedPath(path) {
		return Edit{}, false
	}
	return Edit{Command: path + rest}, true
}

// CodexLauncher is rtk's real binary for Codex: mise's answer to `mise which
// rtk`, else the rtk on PATH unless it is a shim (in a directory named shims,
// in any case), else "". A shim needs mise's config, which Codex's sandbox
// cannot read.
func CodexLauncher(miseAnswer, onPath string) string {
	if miseAnswer != "" {
		return miseAnswer
	}
	if onPath == "" {
		return ""
	}
	parts := strings.Split(windowsPathWithSlashes(onPath), "/")
	if len(parts) >= 2 && strings.EqualFold(parts[len(parts)-2], "shims") {
		return ""
	}
	return onPath
}

// plainRewrite returns what follows `rtk` in a rewrite of the plain shape
// `rtk <args>`, whose leading launcher is its only "rtk".
func plainRewrite(command string) (string, bool) {
	args, ok := strings.CutPrefix(command, launcher+" ")
	if !ok || strings.Contains(args, launcher) {
		return "", false
	}
	return command[len(launcher):], true
}

// inIsolationWorktree reports whether cwd is inside a Claude Code isolation
// worktree, which the harness creates under .claude/worktrees/.
func inIsolationWorktree(cwd string) bool {
	normalized := strings.TrimRight(strings.ReplaceAll(cwd, `\`, "/"), "/") + "/"
	return strings.Contains(normalized, worktreeMarker)
}

// isVetoedRewrite reports whether `rtk [rtk options] git` appears anywhere in
// the rewrite, the form Claude Code's worktree guard cannot look through. It
// splits as the script does (Python's shlex, no comments); text it cannot
// split is vetoed when "git" appears in it at all.
func isVetoedRewrite(command string) bool {
	words, err := pyshlex.SplitWithoutComments(command)
	if err != nil {
		return strings.Contains(command, vetoedCommand)
	}
	for i, word := range words {
		if baseName(word) != launcher {
			continue
		}
		for _, operand := range words[i+1:] {
			if strings.HasPrefix(operand, "-") {
				continue // rtk's own options, such as --ultra-compact
			}
			if baseName(operand) == vetoedCommand {
				return true
			}
			break
		}
	}
	return false
}

// baseName is the script's _basename: the last part of a path written with
// either separator.
func baseName(word string) string {
	word = strings.ReplaceAll(word, `\`, "/")
	return word[strings.LastIndex(word, "/")+1:]
}

// windowsPathWithSlashes is the Codex script's _posix: a path that starts
// with a drive letter gets forward slashes; any other path stays as it is,
// since a backslash there is part of a name.
func windowsPathWithSlashes(path string) string {
	if len(path) >= 3 && isASCIILetter(path[0]) && path[1] == ':' && (path[2] == '\\' || path[2] == '/') {
		return strings.ReplaceAll(path, `\`, "/")
	}
	return path
}

// isUnquotedPath reports whether pwsh and sh both run the path as a command
// without quoting: [A-Za-z0-9_./:-]+.
func isUnquotedPath(path string) bool {
	if path == "" {
		return false
	}
	for i := range len(path) {
		c := path[i]
		if !isASCIILetter(c) && !isASCIIDigit(c) && !strings.ContainsRune("_./:-", rune(c)) {
			return false
		}
	}
	return true
}

// Quote is Python's shlex.quote (3.14): the text as it is when it is ASCII
// and only `%+,-./0-9:=@A-Z_a-z`, else in single quotes with each `'` as
// `'"'"'`; the empty text is ”.
func Quote(text string) string {
	if text == "" {
		return "''"
	}
	safe := true
	for i := range len(text) {
		c := text[i]
		if !isASCIILetter(c) && !isASCIIDigit(c) && !strings.ContainsRune("%+,-./:=@_", rune(c)) {
			safe = false
			break
		}
	}
	if safe {
		return text
	}
	return "'" + strings.ReplaceAll(text, "'", `'"'"'`) + "'"
}

// AsPosix is Python's PurePosixPath(path).as_posix(): runs of slashes become
// one, except a leading pair, which POSIX lets mean something else; "."
// segments go; a trailing slash goes; an empty result is ".".
func AsPosix(path string) string {
	root := ""
	switch {
	case strings.HasPrefix(path, "//") && !strings.HasPrefix(path, "///"):
		root = "//"
	case strings.HasPrefix(path, "/"):
		root = "/"
	}
	var parts []string
	for part := range strings.SplitSeq(path, "/") {
		if part != "" && part != "." {
			parts = append(parts, part)
		}
	}
	if root == "" && len(parts) == 0 {
		return "."
	}
	return root + strings.Join(parts, "/")
}

// VetoCwd is the working directory the Claude script checks for a worktree:
// `payload.get("cwd") or os.getcwd()`, then "" unless that is a string. A cwd
// that is absent or falsy in Python (null, false, "", zero, [], {}) gives the
// process's cwd; any other value that is not a string gives "".
func VetoCwd(value ir.Value, present bool, processCwd string) string {
	if !present || pythonFalsy(value) {
		return processCwd
	}
	if value.IsString {
		return value.Text
	}
	return ""
}

// pythonFalsy reports whether Python's bool() is false for the JSON value:
// "", a number equal to zero (also one too small to hold, which Python reads
// as 0.0), [], {}, null, false.
func pythonFalsy(value ir.Value) bool {
	if value.IsString {
		return value.Text == ""
	}
	switch value.Text {
	case "null", "false", "[]", "{}":
		return true
	}
	if f, err := strconv.ParseFloat(value.Text, 64); err == nil || errors.Is(err, strconv.ErrRange) {
		return f == 0
	}
	return false
}

func isASCIILetter(c byte) bool { return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') }

func isASCIIDigit(c byte) bool { return c >= '0' && c <= '9' }
