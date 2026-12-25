// Package doctor classifies the cryptographic assets of one machine by what an
// RSA break, or a quantum computer, would do to them. It is pure: collectors
// read the machine through host.Inspector, and nothing here writes anything.
package doctor

import (
	"fmt"
	"io"
	"strings"
)

// Finding is one line of the doctor protocol: `LEVEL name - detail`, LEVEL
// padded to four (tools/doctor/internal/report is the reader).
type Finding struct {
	Level  string `json:"level"`
	Name   string `json:"name"`
	Detail string `json:"detail"`
}

func (f Finding) String() string {
	return fmt.Sprintf("%-4s %s - %s", f.Level, clean(f.Name), clean(f.Detail))
}

// clean drops control characters: a value read from a file (a key type, a
// path) must not forge a second doctor line.
func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 32 || r == 127 {
			return ' '
		}
		return r
	}, s)
}

// Report writes the findings and returns the exit code: 0 for OK and INFO,
// 1 when a WARN remains, 2 for ERR. A WARN is only ever raised for an asset
// the operator can replace now, so it can clear; what cannot be replaced yet
// is INFO.
func Report(out io.Writer, findings []Finding) int {
	code := 0
	for _, f := range findings {
		if _, err := fmt.Fprintln(out, f.String()); err != nil {
			return 2
		}
		switch f.Level {
		case "WARN":
			code = max(code, 1)
		case "ERR":
			code = 2
		}
	}
	return code
}
