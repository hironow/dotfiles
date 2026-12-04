package doctor

import (
	_ "embed"
	"fmt"
	"time"

	"github.com/goccy/go-json"
)

//go:embed baseline.json
var baselineJSON []byte

// Baseline is the reviewed record of which tool release added which
// post-quantum feature, with the primary source and the date it was checked.
type Baseline struct {
	Checked  time.Time
	ReviewBy time.Time
	Tools    []BaselineTool
	Policies []Policy
	Anchors  []Anchor
}

// Policy is a dated rule from outside that changes what the doctor advises
// (a browser that stops trusting a key type, a suite that names a curve), with
// its primary source and the date it was checked.
type Policy struct {
	Name      string
	Statement string
	Effective time.Time // zero when the rule has no start date
	Checked   time.Time
	Source    string
}

// baselinePolicies are the policies the doctor reads; a baseline without one
// of them is refused, so a renamed row cannot drop the advice silently.
var baselinePolicies = []string{"chrome-p256-ca-distrust", "cnsa-1.0"}

// Anchor is a vendor signing key this repository trusts: what it protects,
// its type, and where the repository pins it (none for a key the platform
// uses on our behalf). The repo-lint rule crypto-anchors checks the pins
// against the checkout in CI; the doctor only reports them.
type Anchor struct {
	Name        string   `json:"name"`
	Fingerprint string   `json:"fingerprint"`
	Algorithm   string   `json:"algorithm"`
	Bits        int      `json:"bits"`
	Expires     string   `json:"expires"`
	Protects    string   `json:"protects"`
	Source      string   `json:"source"`
	PinnedIn    []string `json:"pinnedIn"`
	Records     []string `json:"records"`
}

// BaselineTool is one row of the baseline.
type BaselineTool struct {
	Tool    string `json:"tool"`
	Feature string `json:"feature"`
	Since   string `json:"since"`
	Source  string `json:"source"`
}

// baselineTools are the rows the doctor reads; a baseline without one of
// them is refused, so a renamed row cannot turn into an OK judged against nothing.
var baselineTools = []string{"openssh", "openssl", "go", "gnupg"}

// Embedded parses the baseline built into the binary. It panics on bad data:
// the tests run it, so a bad edit never ships.
func Embedded() Baseline {
	b, err := parseBaseline(baselineJSON)
	if err != nil {
		panic(err)
	}
	return b
}

func parseBaseline(data []byte) (Baseline, error) {
	var raw struct {
		Checked  string         `json:"checked"`
		ReviewBy string         `json:"reviewBy"`
		Tools    []BaselineTool `json:"tools"`
		Policies []struct {
			Name      string `json:"name"`
			Statement string `json:"statement"`
			Effective string `json:"effective"`
			Checked   string `json:"checked"`
			Source    string `json:"source"`
		} `json:"policies"`
		Anchors []Anchor `json:"anchors"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return Baseline{}, err
	}
	checked, err := time.Parse(time.DateOnly, raw.Checked)
	if err != nil {
		return Baseline{}, err
	}
	review, err := time.Parse(time.DateOnly, raw.ReviewBy)
	if err != nil {
		return Baseline{}, err
	}
	b := Baseline{Checked: checked, ReviewBy: review, Tools: raw.Tools, Anchors: raw.Anchors}
	for _, rp := range raw.Policies {
		p := Policy{Name: rp.Name, Statement: rp.Statement, Source: rp.Source}
		if p.Statement == "" || p.Source == "" {
			return Baseline{}, fmt.Errorf("baseline: incomplete policy %q", rp.Name)
		}
		if p.Checked, err = time.Parse(time.DateOnly, rp.Checked); err != nil {
			return Baseline{}, fmt.Errorf("baseline: policy %q: %w", rp.Name, err)
		}
		if rp.Effective != "" {
			if p.Effective, err = time.Parse(time.DateOnly, rp.Effective); err != nil {
				return Baseline{}, fmt.Errorf("baseline: policy %q: %w", rp.Name, err)
			}
		}
		b.Policies = append(b.Policies, p)
	}
	for _, name := range baselinePolicies {
		if _, ok := b.Policy(name); !ok {
			return Baseline{}, fmt.Errorf("baseline: no %q policy", name)
		}
	}
	for _, a := range b.Anchors {
		if len(a.Fingerprint) != 40 || a.Algorithm == "" || a.Bits == 0 || a.Protects == "" || a.Source == "" {
			return Baseline{}, fmt.Errorf("baseline: incomplete anchor %q", a.Name)
		}
		if a.Expires != "" {
			if _, err := time.Parse(time.DateOnly, a.Expires); err != nil {
				return Baseline{}, fmt.Errorf("baseline: anchor %q: %w", a.Name, err)
			}
		}
	}
	for _, name := range baselineTools {
		t, ok := b.Tool(name)
		if !ok || t.Since == "" || t.Source == "" {
			return Baseline{}, fmt.Errorf("baseline: no complete %q row", name)
		}
	}
	return b, nil
}

// Tool returns the row for a tool, and false when there is none.
func (b Baseline) Tool(name string) (BaselineTool, bool) {
	for _, t := range b.Tools {
		if t.Tool == name {
			return t, true
		}
	}
	return BaselineTool{}, false
}

// Policy returns the policy of that name, and false when there is none.
func (b Baseline) Policy(name string) (Policy, bool) {
	for _, p := range b.Policies {
		if p.Name == name {
			return p, true
		}
	}
	return Policy{}, false
}

// ReviewFinding says whether the baseline is still within its review date.
// Past it, the versions it names may be out of date: WARN, which clears when
// the data is checked again against the sources and the dates are moved.
func (b Baseline) ReviewFinding(now time.Time) Finding {
	if now.After(b.ReviewBy) {
		return Finding{"WARN", "crypto-baseline", fmt.Sprintf("the tool baseline was checked on %s and was due for review on %s: check each source in tools/crypto-doctor/internal/doctor/baseline.json again, update it, and rebuild.", b.Checked.Format(time.DateOnly), b.ReviewBy.Format(time.DateOnly))}
	}
	return Finding{"OK", "crypto-baseline", fmt.Sprintf("tool baseline checked on %s against primary sources; next review by %s.", b.Checked.Format(time.DateOnly), b.ReviewBy.Format(time.DateOnly))}
}
