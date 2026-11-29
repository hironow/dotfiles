package doctor

import (
	"fmt"
	"strings"
	"time"
)

// AnchorFindings reports each vendor signing key the repository trusts. They
// are not ours to replace, so each is INFO, with what it protects, where it is
// pinned, and its expiry.
func AnchorFindings(b Baseline, now time.Time) []Finding {
	out := make([]Finding, 0, len(b.Anchors))
	for _, a := range b.Anchors {
		f := Classify(Asset{Source: "anchor", Where: a.Name + " key " + a.Fingerprint, Algo: a.Algorithm, Bits: a.Bits, Kind: Signature, Managed: Vendor})
		detail := f.Detail + " It protects " + a.Protects + "."
		if len(a.PinnedIn) == 0 {
			detail += " Trusted, not pinned in this repository."
		} else {
			detail += " Pinned in " + strings.Join(a.PinnedIn, ", ") + "."
		}
		if a.Expires != "" {
			exp, _ := time.Parse(time.DateOnly, a.Expires) // parseBaseline checked it
			if now.After(exp) {
				detail += " The key expired on " + a.Expires + "."
			} else {
				detail += " The key expires on " + a.Expires + "."
			}
		}
		detail += fmt.Sprintf(" Source: %s (checked %s).", a.Source, b.Checked.Format(time.DateOnly))
		out = append(out, Finding{"INFO", "crypto-anchor", detail})
	}
	return out
}
