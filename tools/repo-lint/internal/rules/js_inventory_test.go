package rules

import (
	"slices"
	"testing"
)

func TestJSTrackedGateInventory(t *testing.T) {
	const index = "**/*"
	const extension = "config/pi/extensions/jev-sonnet-fallback.ts"
	const replacementTest = "tests/unit/rogue.test.ts"
	// Use the actual accepted inventory shape rather than reading the checkout
	// or deriving the expectation from the rule's allowlist.
	base := func() Inputs {
		return Inputs{index: []string{
			"site/copy.js", extension, "tests/unit/jev_sonnet_fallback.test.ts",
			"site/vendor/ui/sdk.mjs", "config/pi/extensions/rtk.ts",
			".semgrep/rules/ui/invalid.tsx", "site/index.html", "untracked-style.JS",
			"site/two-line-endings.ts\r\n\n",
		}}
	}
	add := func(p string) func(Inputs) {
		return func(in Inputs) { in[index] = append(in[index].([]string), p) }
	}
	remove := func(p string) func(Inputs) {
		return func(in Inputs) {
			in[index] = slices.DeleteFunc(in[index].([]string), func(s string) bool { return s == p })
		}
	}
	cases := []ruleCase{
		{"missing source", remove("site/copy.js"), `missing tracked JS/TS "site/copy.js"`},
		{"extra Bun test", add("tests/unit/rogue.test.ts"), `unexpected tracked JS/TS "tests/unit/rogue.test.ts"`},
		{"replacement Bun test", func(in Inputs) {
			remove("tests/unit/jev_sonnet_fallback.test.ts")(in)
			add(replacementTest)(in)
		}, `missing tracked JS/TS "tests/unit/jev_sonnet_fallback.test.ts"`},
		{"conflict", add(extension), `tracked JS/TS "config/pi/extensions/jev-sonnet-fallback.ts" occurs 2 times`},
		{"vendor prefix lookalike", add("site/vendor-other/example.js"), `unexpected tracked JS/TS "site/vendor-other/example.js"`},
		{"Semgrep prefix lookalike", add(".semgrep-other/example.ts"), `unexpected tracked JS/TS ".semgrep-other/example.ts"`},
		{"rtk exemption is a single path", add("config/pi/extensions/rtk-extra.ts"), `unexpected tracked JS/TS "config/pi/extensions/rtk-extra.ts"`},
		{"one trailing LF", add("rogue.js\n"), `unexpected tracked JS/TS "rogue.js\n"`},
		{"one trailing CR", add("rogue.ts\r"), `unexpected tracked JS/TS "rogue.ts\r"`},
		{"one trailing CRLF", add("rogue.ts\r\n"), `unexpected tracked JS/TS "rogue.ts\r\n"`},
		{"empty inventory", func(in Inputs) { in[index] = []string{} }, `missing tracked JS/TS "site/copy.js"`},
	}
	for _, suffix := range []string{"js", "jsx", "ts", "tsx", "mjs", "mts", "cjs", "cts"} {
		name := "other dir/nested/rogue." + suffix
		cases = append(cases, ruleCase{suffix + " is checked", add(name), `unexpected tracked JS/TS "` + name + `"`})
	}
	runCases(t, jsTrackedGateInventory(), base, cases)
}
