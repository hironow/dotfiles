package skills

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"path"
	"strings"
)

// Match is one indicator of one incident.
type Match struct {
	Incident string
	What     string
}

type needle struct {
	incident string
	what     string
	all      [][]byte
}

type prefix struct {
	incident string
	PrefixHash
}

// Indicators are the indicators of every incident, prepared for matching. They
// do not change after NewIndicators, so goroutines may share them.
type Indicators struct {
	files    map[string]Match
	prefixes []prefix
	markers  []needle
	together []needle
	paths    []needle
	hosts    map[string]Match
	repos    map[string]Match
}

// NewIndicators prepares the indicators of the incidents.
func NewIndicators(incidents []Incident) Indicators {
	x := Indicators{files: map[string]Match{}, hosts: map[string]Match{}, repos: map[string]Match{}}
	for _, i := range incidents {
		for _, f := range i.Files {
			x.files[f.SHA256] = Match{i.ID, "known file: " + f.Label}
		}
		for _, p := range i.Prefixes {
			x.prefixes = append(x.prefixes, prefix{i.ID, p})
		}
		for _, m := range i.Markers {
			x.markers = append(x.markers, needle{i.ID, `string "` + m + `"`, lower(m)})
		}
		for _, all := range i.Together {
			x.together = append(x.together, needle{i.ID, `strings "` + strings.Join(all, `" and "`) + `" in one script`, lower(all...)})
		}
		for _, p := range i.Paths {
			x.paths = append(x.paths, needle{i.ID, "path " + p, lower("/" + p + "/")})
		}
		for _, h := range i.Hosts {
			x.hosts[h] = Match{i.ID, "host " + h}
		}
		for _, r := range i.Repositories {
			x.repos[r] = Match{i.ID, "repository " + r}
		}
	}
	return x
}

func lower(all ...string) [][]byte {
	out := make([][]byte, len(all))
	for n, s := range all {
		out[n] = []byte(strings.ToLower(s))
	}
	return out
}

func (n needle) in(data []byte) bool {
	for _, s := range n.all {
		if !bytes.Contains(data, s) {
			return false
		}
	}
	return true
}

// MatchFile returns the indicators in one file; p is its slash path.
func (x Indicators) MatchFile(p string, data []byte) []Match {
	var out []Match
	h := sha256.Sum256(data)
	if m, ok := x.files[hex.EncodeToString(h[:])]; ok {
		out = append(out, m)
	}
	for _, known := range x.prefixes {
		if len(data) < known.Bytes {
			continue
		}
		h := sha256.Sum256(data[:known.Bytes])
		if hex.EncodeToString(h[:]) == known.SHA256 {
			out = append(out, Match{known.incident, "known file: " + known.Label})
		}
	}
	tail := []byte(strings.ToLower(p) + "/")
	for _, n := range x.paths {
		if n.in(tail) {
			out = append(out, Match{n.incident, n.what})
		}
	}
	text := bytes.ToLower(data)
	for _, n := range x.markers {
		if n.in(text) {
			out = append(out, Match{n.incident, n.what})
		}
	}
	if isScript(p) {
		for _, n := range x.together {
			if n.in(text) {
				out = append(out, Match{n.incident, n.what})
			}
		}
	}
	return append(out, x.matchPublishers(text)...)
}

// MatchSource returns the indicators in a recorded source: "owner/name" or a URL.
func (x Indicators) MatchSource(source string) []Match {
	return x.matchPublishers(bytes.ToLower([]byte(source)))
}

func isScript(p string) bool {
	switch strings.ToLower(path.Ext(p)) {
	case ".js", ".mjs", ".cjs", ".ts", ".mts", ".cts":
		return true
	}
	return false
}

// matchPublishers looks for the hosts and the owner/name repositories in
// lower-case text, each one once. It compares whole words, so a longer name
// that only contains a known one does not match.
func (x Indicators) matchPublishers(text []byte) []Match {
	var out []Match
	seen := map[Match]bool{}
	add := func(m Match, ok bool) {
		if ok && !seen[m] {
			seen[m] = true
			out = append(out, m)
		}
	}
	var before []byte // the word in front, when one slash separates the two
	for start := 0; start < len(text); {
		end := start
		for end < len(text) && isNameByte(text[end]) {
			end++
		}
		word := bytes.TrimRight(text[start:end], ".")
		if len(word) > 0 {
			m, ok := x.hosts[string(word)]
			add(m, ok)
		}
		if len(word) > 0 && len(before) > 0 {
			m, ok := x.repos[string(before)+"/"+string(bytes.TrimSuffix(word, []byte(".git")))]
			add(m, ok)
		}
		before = nil
		if end < len(text) && text[end] == '/' {
			before = word
		}
		start = end + 1
	}
	return out
}

func isNameByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '.' || c == '-' || c == '_'
}
