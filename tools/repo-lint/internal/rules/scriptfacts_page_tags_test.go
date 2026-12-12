package rules

import (
	"slices"
	"testing"
)

func TestReadPageLinkAfterQuotedGreaterThan(t *testing.T) {
	p := readPage(`<a title="2 > 1" href=level>level</a>`)
	if !slices.Equal(p.links, []string{"level"}) {
		t.Errorf("links = %q, want [level]", p.links)
	}
}

func TestPageUnescapeAttrPreservesExtendedEntityNames(t *testing.T) {
	for _, suffix := range []string{"a", "z", "A", "Z", "0", "9"} {
		attr := "&copy" + suffix + ";"
		if got := newHTMLReferences().pageUnescapeAttr(attr); got != attr {
			t.Errorf("pageUnescapeAttr(%q) = %q, want unchanged", attr, got)
		}
	}
}
