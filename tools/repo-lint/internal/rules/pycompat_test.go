package rules

import "testing"

// pyRegexp hands back a plain *regexp.Regexp, which cannot check Python's
// \b; a pattern with \b must go through pyCompile instead.
func TestPyRegexpRefusesAWordBoundary(t *testing.T) {
	for _, pattern := range []string{`\bx`, `x\b`, `a\bb`} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("pyRegexp(%q) did not panic", pattern)
				}
			}()
			pyRegexp(pattern)
		}()
	}
}

func TestPyRegexpReadsShorthandLikePython(t *testing.T) {
	// CPython 3.14.5: re.search(r"update\s*=\s*(\S+)", "update =　none").group(1) == "none"
	m := pyRegexp(`update\s*=\s*(\S+)`).FindStringSubmatch("update =　none")
	if m == nil || m[1] != "none" {
		t.Errorf("got %q, want the capture none", m)
	}
}
