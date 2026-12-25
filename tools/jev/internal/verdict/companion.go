package verdict

import "strings"

// punctuation are the shell characters that join or redirect commands. They
// never belong to a word, so a run of them becomes a token of its own and the
// invocation is refused.
const punctuation = "();<>|&"

// companionBooleans take no value.
func companionBooleans() []string {
	return []string{"json", "write", "resume-last", "resume", "fresh", "background"}
}

// companionValues take one.
func companionValues() []string {
	return []string{"model", "effort", "cwd", "prompt-file"}
}

// CompanionArguments reads the flags of a simple companion invocation. It is
// evidence only: the string is never run. A compound command, a substitution, a
// repeated flag or an unknown option cannot prove the invocation, so it is
// refused. The task's own quoted text is one argument, not a source of flags.
func CompanionArguments(command string) (map[string]string, bool) {
	for _, forbidden := range []string{"\n", "\r", "`", "$("} {
		if strings.Contains(command, forbidden) {
			return nil, false
		}
	}
	argv, ok := split(command)
	if !ok {
		return nil, false
	}
	for _, token := range argv {
		if token != "" && strings.Trim(token, punctuation) == "" {
			return nil, false
		}
	}
	if len(argv) < 3 {
		return nil, false
	}
	if base(argv[0]) != "node" && base(argv[0]) != "node.exe" {
		return nil, false
	}
	if base(argv[1]) != "codex-companion.mjs" || argv[2] != "task" {
		return nil, false
	}
	booleans, valued := companionBooleans(), companionValues()
	values := map[string]string{}
	for index := 3; index < len(argv); {
		token := argv[index]
		index++
		if token == "--" {
			break
		}
		if !strings.HasPrefix(token, "-") || token == "-" {
			continue
		}
		option, value, separated := strings.Cut(token, "=")
		// The companion's own short-option parser aliases the exact -m token only.
		if option == "-m" && separated {
			return nil, false
		}
		name := strings.TrimPrefix(option, "--")
		if option == "-m" {
			name = "model"
		}
		if contains(booleans, name) {
			continue
		}
		if !contains(valued, name) {
			return nil, false
		}
		if _, repeated := values[name]; repeated {
			return nil, false
		}
		if !separated {
			if index == len(argv) {
				return nil, false
			}
			value = argv[index]
			index++
		}
		values[name] = value
	}
	return values, true
}

// CompanionChoice is the model and effort a companion invocation carries.
func CompanionChoice(command string) (string, string, bool) {
	values, ok := CompanionArguments(command)
	if !ok {
		return "", "", false
	}
	model, hasModel := values["model"]
	effort, hasEffort := values["effort"]
	if !hasModel || !hasEffort {
		return "", "", false
	}
	return model, effort, true
}

// split reads a command line the way a POSIX shell words it, with each run of
// punctuation as its own token. An unbalanced quote means it cannot be read.
func split(command string) ([]string, bool) {
	var argv []string
	var token strings.Builder
	started := false
	flush := func() {
		if started {
			argv = append(argv, token.String())
			token.Reset()
			started = false
		}
	}
	runes := []rune(command)
	for index := 0; index < len(runes); index++ {
		c := runes[index]
		switch {
		case c == ' ' || c == '\t':
			flush()
		case c == '#':
			// A comment ends the word and hides the rest of the line, so what
			// follows it never reached the companion.
			flush()
			return argv, true
		case c == '\\':
			if index+1 == len(runes) {
				return nil, false
			}
			index++
			token.WriteRune(runes[index])
			started = true
		case c == '\'':
			end := indexFrom(runes, index+1, '\'')
			if end < 0 {
				return nil, false
			}
			token.WriteString(string(runes[index+1 : end]))
			started = true
			index = end
		case c == '"':
			index++
			for index < len(runes) && runes[index] != '"' {
				if runes[index] == '\\' && index+1 < len(runes) {
					index++
				}
				token.WriteRune(runes[index])
				index++
			}
			if index == len(runes) {
				return nil, false
			}
			started = true
		case strings.ContainsRune(punctuation, c):
			flush()
			token.WriteRune(c)
			for index+1 < len(runes) && strings.ContainsRune(punctuation, runes[index+1]) {
				index++
				token.WriteRune(runes[index])
			}
			started = true
			flush()
		default:
			token.WriteRune(c)
			started = true
		}
	}
	flush()
	return argv, true
}

func indexFrom(runes []rune, from int, want rune) int {
	for index := from; index < len(runes); index++ {
		if runes[index] == want {
			return index
		}
	}
	return -1
}

func base(path string) string {
	path = strings.ReplaceAll(path, "\\", "/")
	if at := strings.LastIndex(path, "/"); at >= 0 {
		return path[at+1:]
	}
	return path
}

func contains(known []string, value string) bool {
	for _, one := range known {
		if one == value {
			return true
		}
	}
	return false
}
