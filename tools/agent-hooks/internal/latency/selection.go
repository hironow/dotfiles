package latency

import (
	"errors"
	"fmt"
	"regexp"
)

// Select returns measured cases matching the requested name expression.
func Select(expr string) ([]Case, error) {
	pattern, err := regexp.Compile(expr)
	if err != nil {
		return nil, fmt.Errorf("--only: %w", err)
	}
	var cases []Case
	for _, c := range Cases() {
		if pattern.MatchString(c.Name) {
			cases = append(cases, c)
		}
	}
	if len(cases) == 0 {
		return nil, errors.New("--only matches no cases")
	}
	return cases, nil
}
