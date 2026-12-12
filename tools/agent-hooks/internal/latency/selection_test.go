package latency_test

import (
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/agent-hooks/internal/latency"
)

func TestSelectMatchesFiltersAndRejectsEmpties(t *testing.T) {
	cases, err := latency.Select(".")
	if err != nil || len(cases) == 0 {
		t.Fatalf(".: %v", err)
	}
	if _, err := latency.Select("("); err == nil || !strings.Contains(err.Error(), "--only") {
		t.Fatalf("invalid pattern: %v", err)
	}
	if _, err := latency.Select("definitely-not-a-case"); err == nil {
		t.Fatal("a pattern matching no cases must fail")
	}
}
