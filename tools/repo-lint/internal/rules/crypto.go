package rules

import (
	"regexp"
	"slices"
	"sort"
	"strings"
)

const (
	// cryptoBaseline is crypto-doctor's reviewed record of the vendor signing
	// keys this repository trusts.
	cryptoBaseline = "tools/crypto-doctor/internal/doctor/baseline.json"
	// trackedFiles is every tracked file; the loader skips submodule gitlinks.
	trackedFiles = "**"
)

// An OpenPGP v4 fingerprint as GnuPG prints it: 40 upper-case hex digits.
// Git object names and Actions pins are lower case, so they do not match.
var keyFingerprint = regexp.MustCompile(`\b[0-9A-F]{40}\b`)

// anchorScope says whether a tracked file is checked for pinned keys: tests,
// test data, decision records and the record itself hold fingerprints as
// data, not as pins.
func anchorScope(p string) bool {
	switch {
	case p == cryptoBaseline, p == "docs/changelogs.md",
		strings.HasPrefix(p, "tests/"), strings.HasPrefix(p, "docs/adr/"),
		strings.HasSuffix(p, "_test.go"), strings.HasSuffix(p, ".jsonl"),
		strings.HasPrefix(p, "testdata/"), strings.Contains(p, "/testdata/"):
		return false
	}
	return true
}

// cryptoAnchors keeps crypto-doctor's record of trusted signing keys equal to
// what the repository pins: every recorded pin is still there, and every key
// fingerprint pinned anywhere is recorded, so the doctor's list cannot miss a
// key (ADR-0097 D8, phase 3).
func cryptoAnchors() Rule {
	const id = "crypto-anchors"
	return Rule{
		ID:     id,
		Why:    "crypto-doctor reports every vendor signing key this repository pins; a pin added or removed without updating its record would go unreported",
		Inputs: []Input{{Path: cryptoBaseline, Format: JSON}, {Path: trackedFiles, Format: Text, Glob: true}},
		Check: func(in Inputs) []Finding {
			r := &report{rule: id}
			files, _ := in[trackedFiles].(map[string]any)
			type anchor struct {
				name     string
				pinnedIn []string
			}
			anchors := map[string]anchor{}
			for _, a := range tables(in[cryptoBaseline], "anchors") {
				fpr, _ := str(a, "fingerprint")
				name, _ := str(a, "name")
				anchors[fpr] = anchor{name: name, pinnedIn: strs(a, "pinnedIn")}
				for _, p := range strs(a, "pinnedIn") {
					text, _ := files[p].(string)
					if !strings.Contains(text, fpr) {
						r.addAt(p, "%s pins the %s key %s, but the file does not have it: update its anchor in %s", cryptoBaseline, name, fpr, cryptoBaseline)
					}
				}
			}
			paths := make([]string, 0, len(files))
			for p := range files {
				paths = append(paths, p)
			}
			sort.Strings(paths)
			for _, p := range paths {
				if !anchorScope(p) {
					continue
				}
				text, _ := files[p].(string)
				seen := map[string]bool{}
				for _, fpr := range keyFingerprint.FindAllString(text, -1) {
					if seen[fpr] {
						continue
					}
					seen[fpr] = true
					a, ok := anchors[fpr]
					switch {
					case !ok:
						r.addAt(p, "pins the key fingerprint %s, which %s does not record: add it as an anchor (what it protects, its type, its source)", fpr, cryptoBaseline)
					case !slices.Contains(a.pinnedIn, p):
						r.addAt(p, "pins the %s key %s, but its anchor in %s does not list this file in pinnedIn", a.name, fpr, cryptoBaseline)
					}
				}
			}
			return r.out
		},
	}
}
