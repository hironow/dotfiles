package rules

import (
	"maps"
	"testing"
)

func TestPagesVendoredSDKNeedsBothAssets(t *testing.T) {
	files := map[string]string{
		pagesIndex:  `<link href="site/vendor/ui-sdk/demo/web.css"><img src="site/vendor/ui-sdk/demo/icon.svg">`,
		pagesScript: `import { announce } from "./vendor/ui-sdk/demo/core.js";`,
	}
	if got := pageVendoredSDK("demo")(files); len(got) != 1 {
		t.Errorf("stylesheet and icon but no web.js: got %v, want one missing asset", got)
	}
}

func TestPagesScriptNeedsNonemptySource(t *testing.T) {
	files := map[string]string{
		pagesIndex:  `<script type="module" src="site/copy.js"></script><script src=""></script>`,
		pagesScript: copyJsFixture,
	}
	if got := pageScriptsLiveInCopyJs(files); len(got) != 1 {
		t.Errorf("module followed by a script without a source: got %v, want one finding", got)
	}
}

func TestReadPageCollectedTextBoundaries(t *testing.T) {
	for _, tc := range []struct{ name, src, text string }{
		{"empty element", `<p id=note></p>`, ""},
		{"empty comment", `<p id=note>one<!---->two</p>`, "onetwo"},
		{"empty CDATA section", `<svg id=note><![CDATA[]]><text>label</text></svg>`, "label"},
		// readPage consumes one feed without signaling EOF. Complete text is
		// collected, but an unfinished reference, tag or raw-text span waits.
		{"complete reference", `<p id=note>&amp;`, "&"},
		{"pending reference", `<p id=note>&amp`, ""},
		{"pending opening bracket", `<p id=note>text<`, "text"},
		{"pending title close", `<title id=note>text</title`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			want := map[string]string{"note": tc.text}
			if got := readPage(tc.src).text; !maps.Equal(got, want) {
				t.Errorf("collected text = %q, want %q", got, want)
			}
		})
	}
}

func TestPageAttributeSeparatorBoundary(t *testing.T) {
	for _, tc := range []struct {
		text string
		want int
	}{
		{" / name", 3}, {" />", 1}, {" \t", 2}, {" /", 2},
	} {
		if got := pageSkipSpaceAndSlash(tc.text, 0); got != tc.want {
			t.Fatalf("separators in %q end at %d, want %d", tc.text, got, tc.want)
		}
	}
}

func TestPageASCIITagLetters(t *testing.T) {
	for _, c := range []byte("aAzZ") {
		if !isASCIILetter(c) {
			t.Errorf("%q should be a tag-name letter", c)
		}
	}
	for _, c := range []byte("@[`{") {
		if isASCIILetter(c) {
			t.Errorf("%q should not be a tag-name letter", c)
		}
	}
}

func TestPageASCIITagNameCaseFolding(t *testing.T) {
	if !asciiEqualFold("AZ", "az") || !asciiEqualFold("az", "AZ") {
		t.Error("tag names AZ and az must compare equal in either order")
	}
}
