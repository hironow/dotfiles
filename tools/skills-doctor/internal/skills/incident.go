// Package skills judges installed agent skills against reviewed incident
// records. It is pure: it takes file contents and lock files as values, and
// reads no disk, network or clock.
package skills

import (
	"bytes"
	"embed"
	"errors"
	"fmt"
	"net/url"
	"path"
	"regexp"
	"strings"
	"time"

	"github.com/goccy/go-json"
)

// FileHash is one published malicious file.
type FileHash struct {
	SHA256 string `json:"sha256"`
	Label  string `json:"label"`
}

// PrefixHash is a published malicious file that each victim gets with its own
// padding behind it: only the first Bytes bytes are the same everywhere.
type PrefixHash struct {
	Bytes  int    `json:"bytes"`
	SHA256 string `json:"sha256"`
	Label  string `json:"label"`
}

// Incident is one reviewed attack on published skills. A new attack is a new
// file in incidents/, not new code.
type Incident struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Source      string `json:"source"`
	ReviewedAt  string `json:"reviewedAt"`
	ReviewAfter string `json:"reviewAfter"`
	Advice      string `json:"advice"`

	Files    []FileHash   `json:"files"`
	Prefixes []PrefixHash `json:"prefixes"`
	// Markers are strings no legitimate skill has; case is ignored.
	Markers []string `json:"markers"`
	// Together are strings that are harmless alone and mark a loader when one
	// script has them all; they catch a variant whose hash is not published.
	Together [][]string `json:"together"`
	// Paths are the last segments of a path: a file, or a folder and all in it.
	Paths []string `json:"paths"`
	// Hosts and Repositories are where the malicious skills were published.
	Hosts        []string `json:"hosts"`
	Repositories []string `json:"repositories"`
}

//go:embed incidents/*.json
var incidentFiles embed.FS

// Embedded returns the incident records this binary was built with.
func Embedded() ([]Incident, error) {
	entries, err := incidentFiles.ReadDir("incidents")
	if err != nil {
		return nil, fmt.Errorf("incident records: %w", err)
	}
	var out []Incident
	seen := map[string]bool{}
	for _, e := range entries {
		data, err := incidentFiles.ReadFile("incidents/" + e.Name())
		if err != nil {
			return nil, fmt.Errorf("incident %s: %w", e.Name(), err)
		}
		i, err := ParseIncident(data)
		if err != nil {
			return nil, fmt.Errorf("incident %s: %w", e.Name(), err)
		}
		if seen[i.ID] {
			return nil, fmt.Errorf("incident %s: id %s is used twice", e.Name(), i.ID)
		}
		seen[i.ID] = true
		out = append(out, i)
	}
	return out, nil
}

var (
	incidentID = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)
	sha256Hex  = regexp.MustCompile(`^[0-9a-f]{64}$`)
	hostName   = regexp.MustCompile(`^[a-z0-9-]+(\.[a-z0-9-]+)+$`)
	lowerRepo  = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*/[a-z0-9._-]+$`)
)

// minMarker keeps a marker long enough not to match by chance.
const minMarker = 8

// ParseIncident refuses a record it does not fully understand: a half-read
// record would silently weaken every scan.
func ParseIncident(data []byte) (Incident, error) {
	var i Incident
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(&i); err != nil {
		return i, fmt.Errorf("parse: %w", err)
	}
	if err := i.validateMeta(); err != nil {
		return i, err
	}
	return i, i.validateIndicators()
}

func (i Incident) validateMeta() error {
	if !incidentID.MatchString(i.ID) || i.Title == "" || i.Advice == "" {
		return errors.New("id, title and advice are required")
	}
	if u, err := url.Parse(i.Source); err != nil || u.Scheme != "https" || u.Host == "" {
		return errors.New("source must be an https URL")
	}
	reviewed, err := time.Parse(time.DateOnly, i.ReviewedAt)
	if err != nil {
		return fmt.Errorf("reviewedAt: %w", err)
	}
	after, err := time.Parse(time.DateOnly, i.ReviewAfter)
	if err != nil || !after.After(reviewed) {
		return errors.New("reviewAfter must be a date after reviewedAt")
	}
	return nil
}

func (i Incident) validateIndicators() error {
	if len(i.Files)+len(i.Prefixes)+len(i.Markers)+len(i.Together)+len(i.Paths)+len(i.Hosts)+len(i.Repositories) == 0 {
		return errors.New("a record needs an indicator")
	}
	for _, f := range i.Files {
		if !sha256Hex.MatchString(f.SHA256) || f.Label == "" {
			return fmt.Errorf("file %q needs a lower-case SHA-256 and a label", f.SHA256)
		}
	}
	for _, p := range i.Prefixes {
		if !sha256Hex.MatchString(p.SHA256) || p.Label == "" || p.Bytes <= 0 {
			return fmt.Errorf("prefix %q needs a lower-case SHA-256, a label and a length", p.SHA256)
		}
	}
	for _, m := range i.Markers {
		if len(m) < minMarker {
			return fmt.Errorf("marker %q is shorter than %d bytes", m, minMarker)
		}
	}
	for _, all := range i.Together {
		if len(all) < 2 {
			return errors.New("together needs at least two strings")
		}
		for _, s := range all {
			if len(s) < minMarker {
				return fmt.Errorf("together: %q is shorter than %d bytes", s, minMarker)
			}
		}
	}
	for _, p := range i.Paths {
		if p == "" || path.IsAbs(p) || path.Clean(p) != p || strings.HasPrefix(p, "..") || strings.ToLower(p) != p {
			return fmt.Errorf("path %q must be relative, clean and lower-case", p)
		}
	}
	for _, h := range i.Hosts {
		if !hostName.MatchString(h) {
			return fmt.Errorf("host %q must be a lower-case host name", h)
		}
	}
	for _, r := range i.Repositories {
		if !lowerRepo.MatchString(r) {
			return fmt.Errorf("repository %q must be a lower-case owner/name", r)
		}
	}
	return nil
}

// Overdue says whether the record is past its last review day.
func (i Incident) Overdue(now time.Time) bool {
	return now.UTC().Format(time.DateOnly) > i.ReviewAfter
}
