package rules

import (
	"path"
	"strings"
)

// **/* includes root entries as well as subdirectories. Keep the input key
// distinct from crypto's ** glob, which loads contents instead of paths.
const jsInventoryPathspec = "**/*"

func jsTrackedGateInventory() Rule {
	const id = "js-tracked-gate-inventory"
	return Rule{
		ID:     id,
		Why:    "every tracked first-party JS/TS path is accounted for by the frontend gates",
		Inputs: []Input{{Path: jsInventoryPathspec, Format: TrackedPaths, Glob: true}},
		check: func(in Inputs) []Finding {
			r := &report{rule: id, path: "Git index"}
			entries, _ := in[jsInventoryPathspec].([]string)
			// Exact inventory, not typeCheckedFiles: tsconfig intentionally
			// accepts tests/unit/*.test.ts, but a new file needs a reviewed gate.
			want := []string{siteCopy, "config/pi/extensions/jev-sonnet-fallback.ts", "tests/unit/jev_sonnet_fallback.test.ts"}
			counts := map[string]int{}
			for _, file := range want {
				counts[file] = 0
			}
			for _, file := range entries {
				if !isJSInventoryPath(file) || exemptJSInventoryPath(file) {
					continue
				}
				if _, ok := counts[file]; !ok {
					r.add("unexpected tracked JS/TS %q; identify its gate before adding it", file)
					continue
				}
				counts[file]++
			}
			for _, file := range want {
				switch n := counts[file]; n {
				case 0:
					r.add("missing tracked JS/TS %q", file)
				case 1:
				default:
					r.add("tracked JS/TS %q occurs %d times in the index", file, n)
				}
			}
			return r.out
		},
	}
}

func isJSInventoryPath(file string) bool {
	// Preserve the old Python text-mode suffix match, where `$` can match
	// before a single final newline. Keep the original bytes for inventory
	// identity and diagnostics.
	switch path.Ext(strings.TrimSuffix(strings.TrimSuffix(file, "\n"), "\r")) {
	case ".js", ".jsx", ".ts", ".tsx", ".mjs", ".mts", ".cjs", ".cts":
		return true
	default:
		return false
	}
}

func exemptJSInventoryPath(file string) bool {
	return file == piRtkExtension || strings.HasPrefix(file, "site/vendor/") || strings.HasPrefix(file, ".semgrep/")
}
