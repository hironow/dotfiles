package doctor

import "fmt"

// Summarize is the doctor's short form for `just doctor`: every OK, WARN and
// ERR line as it is, and the INFO lines of a name with more than one folded
// into one line where the first was. A name with one INFO line (the premise,
// the coverage note) keeps its text, and the premise stays first.
func Summarize(fs []Finding) []Finding {
	count := map[string]int{}
	for _, f := range fs {
		if f.Level == "INFO" {
			count[f.Name]++
		}
	}
	out := make([]Finding, 0, len(fs))
	folded := map[string]bool{}
	for _, f := range fs {
		if f.Level != "INFO" || count[f.Name] == 1 {
			out = append(out, f)
			continue
		}
		if !folded[f.Name] {
			folded[f.Name] = true
			out = append(out, Finding{"INFO", f.Name, fmt.Sprintf("%d items; `just crypto-doctor` lists each one.", count[f.Name])})
		}
	}
	return out
}
