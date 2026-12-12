package policy

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
)

type (
	Dependency struct {
		Name  string `xml:"name"`
		Kind  string `xml:"kind"`
		Group string `xml:"group"`
		Spec  string `xml:"spec"`
	}
	Package struct {
		Name    string       `xml:"name"`
		Version string       `xml:"version"`
		Source  string       `xml:"source"`
		Markers string       `xml:"markers"`
		Edges   []Dependency `xml:"edge"`
	}
	Lock struct {
		Format   int       `xml:"format"`
		Packages []Package `xml:"pkg"`
	}
)

const finalVersion = `^[0-9]+(?:\.[0-9]+){0,2}$`

func capped(s string) bool {
	if !regexp.MustCompile(finalVersion).MatchString(s) {
		return false
	}
	var v [3]int
	for i, part := range strings.Split(s, ".") {
		n, e := strconv.Atoi(part)
		if e != nil {
			return false
		}
		v[i] = n
	}
	cap := [3]int{1, 106, 2}
	for i, n := range v {
		if n != cap[i] {
			return n < cap[i]
		}
	}
	return true
}

type use struct {
	Parent, Source, Marker string
	Edge                   Dependency
}

func uses(l Lock, checkVersion bool) (map[use]bool, error) {
	reach := map[string]bool{"litellm": true}
	out := map[use]bool{}
	for {
		n := len(reach)
		for _, p := range l.Packages {
			name := strings.ToLower(p.Name)
			if name == "litellm" {
				if checkVersion && !capped(p.Version) {
					return nil, errors.New("retained LiteLLM version above cap or unverifiable")
				}
				out[use{Parent: name, Source: p.Source, Marker: p.Markers}] = true
			}
			for _, edge := range p.Edges {
				if reach[strings.ToLower(edge.Name)] {
					out[use{name, p.Source, p.Markers, edge}] = true
					reach[name] = true
				}
			}
		}
		if len(reach) == n {
			break
		}
	}
	return out, nil
}

// Comparison asks the shell to load the old blob only when needed.
type Comparison struct{ after map[use]bool }

func PlanLock(next Lock, sameBlob bool) (Comparison, error) {
	after, err := uses(next, true)
	if err != nil {
		return Comparison{}, err
	}
	if sameBlob {
		return Comparison{}, nil
	}
	return Comparison{after}, nil
}
func (c Comparison) NeedsBase() bool { return len(c.after) > 0 }
func (c Comparison) Compare(old Lock) error {
	before, err := uses(old, false)
	if err != nil {
		return err
	}
	for u := range c.after {
		if !before[u] {
			return errors.New("new or expanded LiteLLM use")
		}
	}
	return nil
}
