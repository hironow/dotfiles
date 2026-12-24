package status

import "strings"

// endings are the file names that the runner accepts as a hook. It refuses
// every other path, and says so only in the log of the job.
var endings = []string{".sh", ".ps1", ".js"}

// Hook judges the path that the runner starts when a job ends. A value with a
// space is a command line, not a path, and the runner refuses it as well.
func Hook(at, path string) Line {
	switch {
	case path == "":
		return broken("hook: not set in %s", at)
	case strings.ContainsAny(path, " \t"):
		return broken("hook: has arguments, so it is not a path — the runner rejects it: %s", path)
	case !endsWell(path):
		return broken("hook: missing a .sh/.ps1/.js ending — the runner rejects it: %s", path)
	}
	return good("hook: %s", path)
}

func endsWell(path string) bool {
	for _, ending := range endings {
		if strings.HasSuffix(path, ending) {
			return true
		}
	}
	return false
}

// Rejection is the sentence that the runner writes into the log of a job when
// it refuses the hook. It names the path, so that the body of a pull request
// that quotes the sentence is not read as a refusal.
func Rejection(path string) string { return path + " is not a valid path to a script" }

// HookProof says what the logs of the jobs since the hook was set prove. A job
// older than that setting proves nothing, because a repair came after it.
func HookProof(rejected, since int) Line {
	switch {
	case rejected > 0:
		return broken("hook REJECTED in %d of the %d job(s) since it was set", rejected, since)
	case since > 0:
		return good("hook: accepted in all %d job(s) since it was set", since)
	}
	return doubt("hook: no job has run since it was set — unproven")
}
