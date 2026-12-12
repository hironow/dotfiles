package markers

import "testing"

func TestMessage(t *testing.T) {
	for _, tc := range []struct {
		name, msg string
		ok        bool
	}{
		{"ordinary", "docs: explain the footer\n\nUse BREAKING CHANGE: when appropriate.", true},
		{"both", "feat(api)!: change shape\n\nReason for the change.\n\nRefs: #4\nBREAKING CHANGE: use v2\n  or migrate by hand\nSigned-off-by: Example", true},
		{"header alone", "fix!: stop reading v1", false},
		{"footer alone", "feat(api): add v2\n\nBREAKING CHANGE: use v2", false},
		{"empty footer", "feat(api)!: add v2\n\nBREAKING CHANGE:  \nRefs: #4", false},
		{"marker in prose", "fix!: change\n\nExample:\nBREAKING CHANGE: not the actual footer\n\nEnd of explanation.", false},
		{"quoted footer", "fix!: change\n\n> BREAKING CHANGE: this is a quote", false},
		{"unrelated legacy message", "Update docs!", true},
		{"breaking-change line as the whole message", "BREAKING CHANGE: x", true},
		{"marked subject with an unrelated footer", "feat!: x\n\nCloses: #1", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := ValidMessage(tc.msg); got != tc.ok {
				t.Fatalf("ValidMessage=%t, want %t", got, tc.ok)
			}
		})
	}
}
