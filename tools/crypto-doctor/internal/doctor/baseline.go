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
	b := Baseline{Checked: checked, ReviewBy: review, Tools: raw.Tools}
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

// ReviewFinding says whether the baseline is still within its review date.
// Past it, the versions it names may be out of date: WARN, which clears when
// the data is checked again against the sources and the dates are moved.
func (b Baseline) ReviewFinding(now time.Time) Finding {
	if now.After(b.ReviewBy) {
		return Finding{"WARN", "crypto-baseline", fmt.Sprintf("the tool baseline was checked on %s and was due for review on %s: check each source in tools/crypto-doctor/internal/doctor/baseline.json again, update it, and rebuild.", b.Checked.Format(time.DateOnly), b.ReviewBy.Format(time.DateOnly))}
	}
	return Finding{"OK", "crypto-baseline", fmt.Sprintf("tool baseline checked on %s against primary sources; next review by %s.", b.Checked.Format(time.DateOnly), b.ReviewBy.Format(time.DateOnly))}
}
