package shardcheck

import "regexp"

// secretShape matches text that looks like a credential. The cases of a
// secret scanner's own tests carry such text in their ids.
const excludedIDPattern = `(?i)(sk-|sk_live|ghp_|github_pat_|xox[bp]-|glpat-|AKIA|AIza|tskey-|-----BEGIN)`

// PublishableDurations drops the ids that hold credential-shaped text. The
// durations file is committed, and GitHub's push protection and the repo's
// private-key hook both reject such text. pytest-split gives a test it has no
// duration for the mean of the others, so leaving a few out costs nothing.
func PublishableDurations(durations map[string]float64) map[string]float64 {
	pattern := regexp.MustCompile(excludedIDPattern)
	kept := make(map[string]float64, len(durations))
	for id, seconds := range durations {
		if !pattern.MatchString(id) {
			kept[id] = seconds
		}
	}
	return kept
}
