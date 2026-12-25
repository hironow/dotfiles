package launch

import (
	"fmt"
	"strings"
)

// IsBatchFile says whether Windows hands this file to cmd.exe instead of
// starting it. mise and npm can put such a shim on PATH in front of a program.
func IsBatchFile(path string) bool {
	lower := strings.ToLower(path)
	return strings.HasSuffix(lower, ".cmd") || strings.HasSuffix(lower, ".bat")
}

// ShimName is the program a shim stands for: its file name without the ending.
func ShimName(shim string) string {
	name := shim[strings.LastIndexAny(shim, `\/`)+1:]
	return name[:strings.LastIndexByte(name, '.')]
}

// BehindShim is the program to start for a batch file, given what `mise which`
// answered about its name.
//
// The batch file itself is never the answer. cmd.exe reads the quotes in an
// argument by its own rules, and programs disagree on how to undo them, so the
// JSON that every new session gets would arrive changed.
func BehindShim(shim, answer string) (string, error) {
	program := strings.TrimSpace(answer)
	if strings.HasSuffix(strings.ToLower(program), ".exe") {
		return program, nil
	}
	return "", fmt.Errorf("%s is a batch file, and cmd.exe would change the arguments; "+
		"install %s with mise, so that the program behind it can be started", shim, ShimName(shim))
}
