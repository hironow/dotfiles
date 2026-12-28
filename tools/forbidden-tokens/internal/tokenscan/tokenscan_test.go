package tokenscan

import (
	"slices"
	"strings"
	"testing"
)

// Synthetic only, never a string the guard protects.
var tokens = ParseTokens("alpha-secret\n999888777\n")

func TestAccepts(t *testing.T) {
	for mode, want := range map[string][3]bool{
		"staged": {true}, "branch": {true}, "tree": {true}, "commit-msg": {1: true}, "file": {1: true, 2: true}, "": {}, "stagd": {},
	} {
		for files, ok := range want {
			if Accepts(mode, files) != ok {
				t.Errorf("Accepts(%q, %d) = %v", mode, files, !ok)
			}
		}
	}
}

func TestParseTokens(t *testing.T) {
	got := ParseTokens("# a comment\n\n  Alpha-Secret  \r\nbeta\n  # indented\nALPHA-secret\nbeta # kept whole\n")
	if want := (Tokens{"alpha-secret", "beta", "beta # kept whole"}); !slices.Equal(got, want) {
		t.Errorf("tokens = %q, want %q", got, want)
	}
	if got := ParseTokens("\n# only\n"); len(got) != 0 {
		t.Errorf("tokens = %q, want none", got)
	}
	// A byte order mark is no part of the first line, and a comment behind it is no token.
	for _, text := range []string{"\uFEFFalpha\nbeta\n", "\uFEFF# a comment\nalpha\nbeta\n"} {
		if got, want := ParseTokens(text), (Tokens{"alpha", "beta"}); !slices.Equal(got, want) {
			t.Errorf("tokens of %q = %q, want %q", text, got, want)
		}
	}
}

func TestSources(t *testing.T) {
	file := Source{Name: "$DOTFILES_FORBIDDEN_TOKENS", Path: "/list"}
	xdg := Source{Name: "$XDG_CONFIG_HOME/dotfiles/forbidden-tokens", Path: "/xdg/dotfiles/forbidden-tokens"}
	home := Source{Name: "~/.config/dotfiles/forbidden-tokens", Path: "/home/me/.config/dotfiles/forbidden-tokens"}
	for name, c := range map[string]struct {
		settings Settings
		want     []Source
	}{
		"the file of the variable wins alone": {Settings{File: "/list", Text: "a", HasText: true, XDGConfig: "/xdg", Home: "/home/me"}, []Source{file}},
		"then the text of the variable":       {Settings{Text: "a", HasText: true, XDGConfig: "/xdg", Home: "/home/me"}, []Source{{Name: "$DOTFILES_FORBIDDEN_TOKENS_TEXT", Text: "a"}}},
		"also an empty one":                   {Settings{HasText: true, Home: "/home/me"}, []Source{{Name: "$DOTFILES_FORBIDDEN_TOKENS_TEXT"}}},
		"then XDG, then the home":             {Settings{XDGConfig: "/xdg", Home: "/home/me"}, []Source{xdg, home}},
		"no XDG":                              {Settings{Home: "/home/me"}, []Source{home}},
	} {
		if got := Sources(c.settings); !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

func TestGateFailsClosed(t *testing.T) {
	two := Tokens{"a", "b"}
	const set = "Set $DOTFILES_FORBIDDEN_TOKENS to the path of the list, or $DOTFILES_FORBIDDEN_TOKENS_TEXT to its text"
	for _, c := range []struct {
		name   string
		gate   Gate
		source string
		tokens Tokens
		want   string
	}{
		{"no gate, no list", Gate{}, "", nil, ""},
		{"no gate, an empty list", Gate{}, "$L", nil, ""},
		{"no list", Gate{RequireList: true, MinTokens: 3}, "", nil, "there is no list of forbidden tokens. " + set},
		{"no list, a floor alone", Gate{MinTokens: 1}, "", nil, "there is no list of forbidden tokens. " + set},
		{"an empty list", Gate{RequireList: true, MinTokens: 3}, "$L", nil, "the list of forbidden tokens is empty ($L)"},
		{"an empty list, a floor alone", Gate{MinTokens: 1}, "$L", nil, "the list of forbidden tokens is empty ($L)"},
		{"a list", Gate{RequireList: true}, "$L", two, ""},
		{"a list below the floor", Gate{RequireList: true, MinTokens: 3}, "$L", two, "the list of forbidden tokens is too short ($L)"},
		{"a list at the floor", Gate{RequireList: true, MinTokens: 2}, "$L", two, ""},
		{"a list above the floor", Gate{RequireList: true, MinTokens: 1}, "$L", two, ""},
	} {
		got := c.gate.Refusal(c.source, c.tokens)
		if (c.want == "") != (got == "") || !strings.Contains(got, c.want) {
			t.Errorf("%s: refusal = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestBases(t *testing.T) {
	if got, want := (Gate{RequireList: true}).Bases(), []string{"refs/remotes/origin/main"}; !slices.Equal(got, want) {
		t.Errorf("required: %q, want %q", got, want)
	}
	if got, want := (Gate{MinTokens: 1}).Bases(), []string{"refs/remotes/origin/main", "refs/heads/main"}; !slices.Equal(got, want) {
		t.Errorf("not required: %q, want %q", got, want)
	}
}

func TestPermissionWarning(t *testing.T) {
	for _, c := range []struct {
		goos string
		mode uint32
		warn bool
	}{
		{"linux", 0o600, false}, {"linux", 0o400, false}, {"linux", 0o640, true}, {"linux", 0o604, true}, {"darwin", 0o644, true}, {"windows", 0o666, false},
	} {
		got := PermissionWarning(c.goos, "/l", c.mode)
		if (got != "") != c.warn || (c.warn && !strings.Contains(got, "0600")) {
			t.Errorf("%s %o: %q", c.goos, c.mode, got)
		}
	}
}

func diffOf(path, hunks string) string {
	return "diff --git a/" + path + " b/" + path + "\nindex 1..2 100644\n--- a/" + path + "\n+++ b/" + path + "\n" + hunks
}

func staged(t *testing.T, c StagedChange, allowBinary bool, want Result) {
	t.Helper()
	got, err := tokens.Staged(c, allowBinary)
	if err != nil || !slices.Equal(got.Refused, want.Refused) || !slices.Equal(got.Findings, want.Findings) {
		t.Errorf("Staged(%+v) =\n%q, %v\nwant\n%q", c, got, err, want)
	}
}

func TestStagedScansEveryAddedLine(t *testing.T) {
	for _, c := range []struct {
		name, diff string
		want       []string
	}{
		{"a new file", diffOf("n.md", "@@ -0,0 +1,2 @@\n+first\n+has alpha-secret\n"), []string{"staged added line n.md:2 matches a forbidden token"}},
		{"any case", diffOf("n.md", "@@ -0,0 +1 @@\n+ALPHA-Secret\n"), []string{"staged added line n.md:1 matches a forbidden token"}},
		{"inside a word", diffOf("n.md", "@@ -0,0 +1 @@\n+x=\"0999888777000\"\n"), []string{"staged added line n.md:1 matches a forbidden token"}},
		{"both tokens on a line", diffOf("n.md", "@@ -0,0 +1 @@\n+999888777 alpha-secret\n"), []string{"staged added line n.md:1 matches a forbidden token"}},
		{"hunks and files", diffOf("a.md", "@@ -1,0 +2 @@ func alpha-secret()\n+alpha-secret\n@@ -9,0 +20,2 @@\n+x\n+alpha-secret\n") + diffOf("b.md", "@@ -3 +3 @@\n-old\n+alpha-secret\n"), []string{
			"staged added line a.md:2 matches a forbidden token", "staged added line a.md:21 matches a forbidden token", "staged added line b.md:3 matches a forbidden token",
		}},
		{"context lines, when git shows them", diffOf("a.md", "@@ -1,3 +1,4 @@\n alpha-secret\n+x\n y\n+alpha-secret\n-z\n"), []string{"staged added line a.md:4 matches a forbidden token"}},
		{"a removed line", diffOf("a.md", "@@ -1,2 +1 @@\n-alpha-secret\n-x\n+y\n"), nil},
		{"a deleted file", "diff --git a/x b/x\ndeleted file mode 100644\n--- a/x\n+++ /dev/null\n@@ -1,2 +0,0 @@\n-alpha-secret\n-x\n", nil},
		{"no newline at the end", diffOf("a.md", "@@ -1 +1 @@\n-alpha-secret\n\\ No newline at end of file\n+x alpha-secret\n\\ No newline at end of file\n"), []string{"staged added line a.md:1 matches a forbidden token"}},
		{"a line that looks like a file header", diffOf("a.md", "@@ -0,0 +1,3 @@\n+++ alpha-secret\n+++ b/other.md\n+alpha-secret\n"), []string{
			"staged added line a.md:1 matches a forbidden token", "staged added line a.md:3 matches a forbidden token",
		}},
		{"a removed line that looks like a file header", diffOf("a.md", "@@ -1,2 +1 @@\n--- a/x\n-y\n+alpha-secret\n"), []string{"staged added line a.md:1 matches a forbidden token"}},
		{"a line that looks like a hunk", diffOf("a.md", "@@ -0,0 +1,2 @@\n+@@ -1 +9 @@\n+alpha-secret\n"), []string{"staged added line a.md:2 matches a forbidden token"}},
		{"after a form feed, a lone CR and a line separator", diffOf("a.md", "@@ -0,0 +1,3 @@\n+x\falpha-secret\n+x\ralpha-secret\n+x\u2028alpha-secret\n"), []string{
			"staged added line a.md:1 matches a forbidden token", "staged added line a.md:2 matches a forbidden token", "staged added line a.md:3 matches a forbidden token",
		}},
		{"a path with a space", "diff --git a/a b.md b/a b.md\n--- a/a b.md\t\n+++ b/a b.md\t\n@@ -0,0 +1 @@\n+alpha-secret\n", []string{"staged added line a b.md:1 matches a forbidden token"}},
		{"a path that holds a token", diffOf("x/Alpha-Secret/n.md", "@@ -0,0 +1 @@\n+alpha-secret\n"), []string{"staged added line x/<redacted>/n.md:1 matches a forbidden token"}},
	} {
		t.Run(c.name, func(t *testing.T) { staged(t, StagedChange{Diff: c.diff}, false, Result{Findings: c.want}) })
	}
}

func TestStagedScansPaths(t *testing.T) {
	staged(t, StagedChange{Names: "a/ALPHA-secret/m.tf\x00clean.md\x00"}, false,
		Result{Findings: []string{"staged path 'a/<redacted>/m.tf' matches a forbidden token"}})
}

// What is left of a masked name must not give away the rest of another token.
func TestAMaskedNameShowsNoPartOfAToken(t *testing.T) {
	list := ParseTokens("acme\nacme-billing\nbilling-eu\nhome/acme\n")
	for name, want := range map[string]string{
		"docs/acme-billing.md":    "docs/<redacted>",
		"docs/acme-billing-eu.md": "docs/<redacted>",
		"docs/ACME/m.tf":          "docs/<redacted>/m.tf",
		"home/acme/m.tf":          "<redacted>",
		"docs/clean.md":           "docs/clean.md",
	} {
		if got := list.Redact(name); got != want {
			t.Errorf("Redact(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestStagedRefusesWhatNobodyCanReview(t *testing.T) {
	for path, reason := range map[string]string{
		"t/plan.tfplan":                "matches *.tfplan",
		"t/plan.tfplan.old":            "matches *.tfplan.*",
		"terraform.tfstate":            "matches *.tfstate",
		"t/terraform.tfstate.1.backup": "matches *.tfstate.*",
		"t/terraform.tfvars":           "matches terraform.tfvars",
		"t/Terraform.TFVARS":           "matches terraform.tfvars",
		"t/prod.auto.tfvars":           "matches *.auto.tfvars",
		"t/backend.hcl":                "matches backend.hcl",
		"t/x.tfbackend":                "matches *.tfbackend",
		".terraform/modules/a.tf":      "lives under .terraform/",
		"t/.terraform/x":               "lives under .terraform/",
		"t/.terraform":                 "lives under .terraform/",
	} {
		staged(t, StagedChange{Names: path + "\x00"}, true, Result{Refused: []string{
			"refusing to stage '" + path + "': unreviewable artifact (" + reason + "); it must never be tracked.",
		}})
	}
	staged(t, StagedChange{Names: "terraform.tfvars.example\x00main.tf\x00my.terraform/x\x00docs/backend.hcl.md\x00"}, false, Result{})
	staged(t, StagedChange{Names: "alpha-secret.tfplan\x00"}, false, Result{
		Refused:  []string{"refusing to stage '<redacted>': unreviewable artifact (matches *.tfplan); it must never be tracked."},
		Findings: []string{"staged path '<redacted>' matches a forbidden token"},
	})
}

func TestStagedRefusesBinaries(t *testing.T) {
	refused := func(path string) string {
		return "refusing to stage '" + path + "': git reports it as binary, so its content cannot be scanned for tokens (set DOTFILES_ALLOW_BINARY=1 to override deliberately)."
	}
	for _, c := range []struct {
		name, numstat string
		allow         bool
		want          []string
	}{
		{"a binary", "3\t1\ta.md\x00-\t-\tlogo.bin\x00", false, []string{refused("logo.bin")}},
		{"a path with a tab", "-\t-\ta\tb.bin\x00", false, []string{refused("a\tb.bin")}},
		{"a renamed binary, by its new name", "-\t-\t\x00old.bin\x00new.bin\x00-\t-\tz.bin\x00", false, []string{refused("new.bin"), refused("z.bin")}},
		{"a renamed text", "1\t0\t\x00-\t-\told\x00new\x00", false, nil},
		{"only one count missing", "-\t0\ta\x000\t-\tb\x00", false, nil},
		{"allowed", "-\t-\tlogo.bin\x00", true, nil},
		{"already refused as an artifact", "-\t-\tx.tfplan\x00", false, nil},
		{"a token in the path", "-\t-\talpha-secret.bin\x00", false, []string{refused("<redacted>")}},
		{"without the last NUL", "-\t-\t\x00old.bin\x00new.bin", false, []string{refused("new.bin")}},
		{"cut off", "-\t-\t\x00old.bin", false, nil},
	} {
		t.Run(c.name, func(t *testing.T) { staged(t, StagedChange{Numstat: c.numstat}, c.allow, Result{Refused: c.want}) })
	}
}

func TestMessageScansWhatGitRecords(t *testing.T) {
	const cut = " ------------------------ >8 ------------------------\n"
	line := func(number string) []string {
		return []string{"commit message line " + number + " matches a forbidden token"}
	}
	for _, c := range []struct {
		name, text, editor, config string
		want                       []string
	}{
		{"the subject", "feat: alpha-secret\n", "", "", line("1")},
		{"the body", "feat: x\n\nsee alpha-secret\n", "", "", line("3")},
		{"a comment", "feat: x\n# On branch alpha-secret\n", "vi", "user.name\nx\x00", nil},
		{"a comment without an editor", "feat: x\n# alpha-secret\n", ":", "commit.cleanup\nstrip\x00", line("2")},
		{"lines are counted without comments", "# x\nfeat: x\n# x\nalpha-secret", "", "", line("2")},
		{"below the scissors", "feat: x\n#" + cut + "+alpha-secret\n", "", "commit.cleanup\nscissors\x00", nil},
		{"scissors without an editor", "feat: x\n#" + cut + "+alpha-secret\n", ":", "commit.cleanup\nscissors\x00commit.verbose\ntrue\x00", line("3")},
		{"scissors that git does not cut at", "feat: x\n#" + cut + "+alpha-secret\n", "", "", line("2")},
		{"scissors with whitespace", "feat: x\n#" + cut + "+alpha-secret\n", "", "commit.cleanup\nwhitespace\x00", line("3")},
		{"scissors with verbatim", "feat: x\n#" + cut + "+alpha-secret\n", "", "commit.cleanup\nverbatim\x00", line("3")},
		{"the diff that the config asks for", "feat: x\n#" + cut + "+alpha-secret\n", "", "commit.cleanup\nverbatim\x00commit.verbose\n2\x00", nil},
		{"the same as a word", "feat: x\n#" + cut + "+alpha-secret\n", "", "commit.verbose\nfalse\x00commit.verbose\nYes\x00", nil},
		{"the last setting asks for none", "feat: x\n#" + cut + "+alpha-secret\n", "", "commit.verbose\non\x00commit.verbose\n0\x00", line("2")},
		{"a setting without a value", "feat: x\n#" + cut + "+alpha-secret\n", "", "commit.verbose\x00", line("2")},
		{"almost scissors", "feat: x\n# --- >8 ---\nalpha-secret\n", "", "commit.cleanup\nscissors\x00", line("3")},
		{"strip", "feat: x\n# alpha-secret\n", "", "commit.cleanup\nwhitespace\x00commit.cleanup\nstrip\x00", nil},
		{"whitespace", "feat: x\n# alpha-secret\n#" + cut + "alpha-secret\n", "", "commit.cleanup\nstrip\x00commit.cleanup\nwhitespace\x00commit.verbose\ntrue\x00", line("2")},
		{"another character", "feat: x\n; alpha-secret\n;" + cut + "alpha-secret\n", "", "core.commentchar\n;\x00commit.verbose\ntrue\x00", nil},
		{"no comment with another character", "feat: x\n# alpha-secret\n", "", "core.commentchar\n;\x00", line("2")},
		{"the last setting counts", "feat: x\n// alpha-secret\n", "", "core.commentchar\n;\x00core.commentstring\n//\x00", nil},
		{"a character that git chooses", "feat: x\n# alpha-secret\n", "", "core.commentchar\nAuto\x00", line("2")},
		{"no character", "feat: x\n# alpha-secret\n", "", "core.commentchar\x00", line("2")},
		{"clean", "feat: x\n", "", "", nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := tokens.Message(CommitMessage{c.text, c.editor, c.config}); !slices.Equal(got.Findings, c.want) || got.Refused != nil {
				t.Errorf("Message = %q, want %q", got, c.want)
			}
		})
	}
}

// people is the author and the committer between the id and the message of a commit.
const people = "\nSomeone <someone@example.com>\nSomeone Else <else@example.com>\n"

func TestBranchCountsPerCommitAndFile(t *testing.T) {
	const first, second = "0123456789abcdef", "fedcba9876543210"
	const one, two = first + people + "clean\n\x00", second + people + "clean\n\x00"
	raw := func(status, names string) string { return ":100644 100644 aaaa bbbb " + status + "\t" + names + "\n" }
	for _, c := range []struct {
		name, changes, messages string
		want                    []string
	}{
		{"nothing", "", "", nil},
		{
			"lines of one file in two commits",
			"commit " + first + "\n\n" + raw("M", "b.md") + "\n" + diffOf("b.md", "@@ -0,0 +1,3 @@\n+alpha-secret 999888777\n+x\n+alpha-secret\n@@ -8,0 +12 @@\n+alpha-secret\n") +
				"\ncommit " + second + "\n\n" + raw("M", "b.md") + "\n" + diffOf("b.md", "@@ -0,0 +1 @@\n+alpha-secret\n"),
			one + two,
			[]string{`commit 0123456789ab, file "b.md": 3`, `commit fedcba987654, file "b.md": 1`},
		},
		{
			"a line that looks like the next commit",
			"commit " + first + "\n\n" + diffOf("b.md", "@@ -0,0 +1,2 @@\n+commit "+second+"\n+alpha-secret\n"),
			one,
			[]string{`commit 0123456789ab, file "b.md": 1`},
		},
		{
			"names", "commit " + first + "\n\n" + raw("A", "x/alpha-secret") + raw("R100", "alpha-secret\tnew.md") + raw("R100", "old.md\tto-alpha-secret.md") + raw("D", "alpha-secret.md") + raw("M", `"tab\\talpha-secret"`),
			one,
			[]string{`commit 0123456789ab, file "x/<redacted>": 1`, `commit 0123456789ab, file "<redacted>": 2`},
		},
		{
			"a quoted name", "commit " + first + "\n\n" + "+++ \"b/a\\tb.md\"\n@@ -0,0 +1 @@\n+alpha-secret\n",
			one,
			[]string{`commit 0123456789ab, file "a\tb.md": 1`},
		},
		{
			"a merge: only what no parent has",
			"commit " + first + " aaaa bbbb\n\n" + raw("M", "m.md") + raw("A", "alpha-secret/new.md") + raw("A", "alpha-secret/theirs.md") + "\n" + diffOf("m.md", "@@ -0,0 +1 @@\n+alpha-secret\n@@ -4,0 +6,2 @@\n+alpha-secret\n+alpha-secret\n") +
				"\ncommit " + first + " aaaa bbbb\n\n" + raw("M", "m.md") + raw("A", "alpha-secret/new.md") + "\n" + diffOf("m.md", "@@ -1,2 +2,0 @@\n-alpha-secret\n-x\n@@ -3,0 +4 @@\n+alpha-secret\n@@ -5,0 +7 @@\n+alpha-secret\n\\ No newline at end of file\n"),
			one,
			[]string{`commit 0123456789ab, file "<redacted>/new.md": 1`, `commit 0123456789ab, file "m.md": 1`},
		},
		{"a merge that one parent already has", "commit " + first + " aaaa bbbb\n\n" + raw("M", "m.md") + "\n" + diffOf("m.md", "@@ -0,0 +1 @@\n+alpha-secret\n"), one, nil},
		{"the parents of a merge do not count for the next commit", "commit " + first + " aaaa bbbb\n\ncommit " + second + "\n\n" + raw("A", "alpha-secret"), one + two, []string{`commit fedcba987654, file "<redacted>": 1`}},
		{
			"messages", "commit " + first + "\ncommit " + second + " aaaa\ncommit 1111111111111111 \n", first + people + "feat: x\n\nalpha-secret\n999888777\n\x00" + second + people + "# alpha-secret\n\x00" + "1111111111111111" + people + "clean\n\x00",
			[]string{"commit 0123456789ab, message: 2", "commit fedcba987654, message: 1"},
		},
		{
			"people", "commit " + first + "\ncommit " + second + " aaaa\n", first + "\nAlpha-Secret alpha-secret <a@example.com>\nB <b@example.com>\nx\n\x00" + second + "\nA <a@example.com>\nB <b@alpha-secret.example>\nalpha-secret\n\x00",
			[]string{"commit 0123456789ab, author", "commit fedcba987654, committer", "commit fedcba987654, message: 1"},
		},
		{"no message at all", "commit " + first + "\n", first + people + "\x00", nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got, err := tokens.Branch(BranchLog{Changes: c.changes, Messages: c.messages, Shallow: "1234123412341234\n"}); err != nil || !slices.Equal(got.Findings, c.want) || got.Refused != nil {
				t.Errorf("Branch = %q, %v, want %q", got, err, c.want)
			} else if want := len(records(c.messages)); len(got.Commits) != want {
				t.Errorf("Branch looked at the commits %q, want %d", got.Commits, want)
			}
		})
	}
}

// To skip a line that cannot be read would make a part of the diff look clean.
func TestAnUnreadableDiffIsNoCleanDiff(t *testing.T) {
	const id, header = "0123456789abcdef", "commit 0123456789abcdef\n\n"
	for name, diff := range map[string]string{
		"a header of a hunk that is no number": diffOf("alpha", "@@ -1 +x @@\n+y\n"),
		"a count below zero":                   diffOf("alpha", "@@ -1 +1,-1 @@\n+y\n"),
		"a combined hunk":                      diffOf("alpha", "@@@ -1 -1 +1 @@@\n++y\n"),
		"a hunk without a file":                "diff --git a/alpha b/alpha\nindex 1..2 100644\n@@ -0,0 +1 @@\n+y\n",
		"a second file without its name":       diffOf("alpha", "@@ -0,0 +1 @@\n+y\n") + "diff --git a/b b/b\n@@ -0,0 +1 @@\n+y\n",
		"a line without a sign":                diffOf("alpha", "@@ -0,0 +1 @@\nalpha\n"),
		"an added line outside a hunk":         diffOf("alpha", "+y\n"),
		"a colour":                             "\x1b[1mdiff --git a/alpha b/alpha\x1b[m\n",
		"another form of a commit":             "commit " + id + " (alpha)\n",
		"a file without a status":              ":100644 100644 aaaa bbbb\talpha\n",
		"a file without a name":                ":100644 100644 aaaa bbbb M\n",
		"another combined file":                "::100644 100644 100644 aaaa bbbb cccc MM\talpha\n",
		"a file of a commit without content":   header + "diff --git a/alpha b/alpha\nindex 1..2 100644\nBinary files a/alpha and b/alpha differ\n",
		"a cut end":                            diffOf("alpha", "@@ -0,0 +1 @@\n+y\n") + "comm",
		"a cut line":                           diffOf("alpha", "@@ -0,0 +1 @@\n+y"),
		"a hunk without a line":                diffOf("alpha", "@@ -0,0 +1 @@\n"),
		"a hunk without its last new line":     diffOf("alpha", "@@ -0,0 +1,2 @@\n+y\n"),
		"a hunk without its last old line":     diffOf("alpha", "@@ -1,2 +1 @@\n-y\n+y\n"),
		"a hunk without its last context line": diffOf("alpha", "@@ -1,2 +1,2 @@\n y\n"),
		"a short hunk before the next one":     diffOf("alpha", "@@ -0,0 +1,2 @@\n+y\n@@ -4,0 +9 @@\n+y\n"),
		"a short hunk before the next file":    diffOf("alpha", "@@ -0,0 +1,2 @@\n+y\n") + diffOf("b", "@@ -0,0 +1 @@\n+y\n"),
		"a short hunk before the next commit":  header + diffOf("alpha", "@@ -0,0 +1,2 @@\n+y\n") + "\ncommit fedcba9876543210\n",
	} {
		t.Run(name, func(t *testing.T) {
			got, err := tokens.Branch(BranchLog{Changes: diff})
			if err == nil || !strings.Contains(err.Error(), "cannot read line ") || strings.Contains(err.Error(), "alpha") {
				t.Errorf("Branch = %q, %v, want an error without the text", got, err)
			}
		})
	}
	if got, err := tokens.Staged(StagedChange{Diff: diffOf("alpha", "@@ -1 +x @@\n+y\n")}, false); err == nil || strings.Contains(err.Error(), "alpha") {
		t.Errorf("Staged = %q, %v, want an error without the text", got, err)
	}
	const other = "do not hold the same commits"
	const message, second = id + people + "x\n\x00", "fedcba9876543210"
	for name, c := range map[string]struct {
		log  BranchLog
		want string
	}{
		"no changes of a commit":                 {BranchLog{Changes: header, Messages: message + second + people + "y\n\x00"}, other},
		"no message of a commit":                 {BranchLog{Changes: header + "\ncommit " + second + "\n", Messages: message}, other},
		"other commits":                          {BranchLog{Changes: header, Messages: second + people + "x\n\x00"}, other},
		"a message twice, another one never":     {BranchLog{Changes: header + "\ncommit " + second + "\n", Messages: message + message}, other},
		"a commit without its people":            {BranchLog{Changes: header, Messages: id + "\nalpha\nx"}, "cannot read entry 1 of git's log of the messages"},
		"a commit twice":                         {BranchLog{Changes: header + header, Messages: message}, "cannot read line 3 of git's diff (commit 0123456789ab)"},
		"a merge more often than it has parents": {BranchLog{Changes: strings.Repeat("commit "+id+" aaaa bbbb\n", 3), Messages: message}, "cannot read line 3 of git's diff (commit 0123456789ab)"},
		"a short hunk at the end":                {BranchLog{Changes: header + diffOf("b.md", "@@ -0,0 +1,2 @@\n+y\n"), Messages: message}, "cannot read line 9 of git's diff (commit 0123456789ab)"},
		"a short hunk before a header":           {BranchLog{Changes: header + diffOf("b.md", "@@ -0,0 +1,2 @@\n+y\n") + "\n", Messages: message}, "cannot read line 9 of git's diff (commit 0123456789ab)"},
		"no commits behind one of a range":       {BranchLog{Changes: header, Messages: message, Shallow: second + "\n" + id + "\n"}, "without the commits behind 0123456789ab"},
	} {
		if got, err := tokens.Branch(c.log); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: Branch = %q, %v", name, got, err)
		}
	}
}

func TestEveryHeaderOfADiffIsKnown(t *testing.T) {
	mode := "diff --git a/x b/x\nold mode 100644\nnew mode 100755\n"
	moved := "diff --git a/x b/y\nsimilarity index 90%\nrename from x\nrename to y\nindex 1..2 100644\n--- a/x\n+++ b/y\n@@ -1 +1 @@ x\n-a\n+alpha-secret\n"
	copied := "diff --git a/x b/z\nsimilarity index 100%\ncopy from x\ncopy to z\n"
	rewritten := "diff --git a/x b/x\ndissimilarity index 90%\nindex 1..2 100644\n--- a/x\n+++ b/x\n@@ -1 +1 @@\n-a\n+b\n"
	added := "diff --git a/n b/n\nnew file mode 100644\nindex 0..2\n--- /dev/null\n+++ b/n\n@@ -0,0 +1 @@\n+b\n"
	index := mode + moved + copied + rewritten + added + "diff --git a/b.bin b/b.bin\nindex 1..2 100644\nBinary files a/b.bin and b/b.bin differ\n* Unmerged path both.md\n"
	staged(t, StagedChange{Diff: index}, false, Result{Findings: []string{"staged added line y:1 matches a forbidden token"}})
}

func TestFileScansEveryLine(t *testing.T) {
	if got, want := tokens.File("alpha-secret/body.md", "x\n\nalpha-secret\n"), []string{"<redacted>/body.md:3 matches a forbidden token"}; !slices.Equal(got.Findings, want) {
		t.Errorf("File = %q, want %q", got.Findings, want)
	}
}

const listing = "100644 blob aaaa\ta.md\x00160000 commit bbbb\tvendor/dep\x00120000 blob cccc\tlink\x00100755 blob dddd\tdir/tab\tname\x00"

func TestBlobsLeavesSubmodulesOut(t *testing.T) {
	want := []Blob{{"aaaa", "a.md"}, {"cccc", "link"}, {"dddd", "dir/tab\tname"}}
	got, err := Blobs(listing)
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("Blobs = %q, %v, want %q", got, err, want)
	}
	for _, broken := range []string{"100644 blob aaaa a.md\x00", "100644 aaaa\ta.md\x00"} {
		if got, err := Blobs(broken); err == nil {
			t.Errorf("Blobs(%q) = %q, want an error", broken, got)
		}
	}
}

func TestTreeScansPathsAndTextBlobs(t *testing.T) {
	blobs := []Blob{{"aaaa", "a.md"}, {"bbbb", "logo.bin"}, {"cccc", "Alpha-Secret.md"}, {"dddd", "empty"}, {"eeee", "z.md"}}
	batch := "aaaa blob 20\nx\nhas alpha-secret\n\n\n" +
		"bbbb blob 14\nalpha-secret\x00\n\n" +
		"cccc blob 12\nalpha-secret\n" +
		"dddd blob 0\n\n" +
		"eeee blob 9\n999888777\n"
	got, err := tokens.Tree(blobs, []byte(batch))
	want := []string{
		"tracked path '<redacted>' matches a forbidden token",
		"tracked a.md:2 matches a forbidden token",
		"tracked <redacted>:1 matches a forbidden token",
		"tracked z.md:1 matches a forbidden token",
	}
	if err != nil || !slices.Equal(got.Findings, want) {
		t.Errorf("Tree = %q, %v, want %q", got.Findings, err, want)
	}
}

func TestTreeRefusesAnAnswerItCannotFollow(t *testing.T) {
	for name, batch := range map[string]string{
		"nothing":         "",
		"no such object":  "aaaa missing\n",
		"another object":  "bbbb blob 1\nx\n",
		"another type":    "aaaa tree 1\nx\n",
		"no size":         "aaaa blob x\nx\n",
		"a negative size": "aaaa blob -1\nx\n",
		"cut content":     "aaaa blob 5\nabcd",
		"no final byte":   "aaaa blob 4\nabcd",
	} {
		if got, err := tokens.Tree([]Blob{{"aaaa", "alpha-secret"}}, []byte(batch)); err == nil || strings.Contains(err.Error(), "alpha") {
			t.Errorf("%s: %q, %v, want an error without the path", name, got, err)
		}
	}
}

func TestClean(t *testing.T) {
	for _, c := range []struct {
		mode    string
		commits []string
		want    string
	}{
		{"tree", nil, "check-forbidden-tokens: OK -- tree scan clean.\n"},
		{"branch", []string{"0123456789abcdef"}, "check-forbidden-tokens: OK -- branch scan clean.\nThe text of tags is not read.\n"},
		{"branch", nil, "check-forbidden-tokens: OK -- the branch scan looked at no commit: there is none that the base does not have.\nThe text of tags is not read.\n"},
	} {
		if got := (Result{Commits: c.commits}).Clean(c.mode); got != c.want {
			t.Errorf("Clean(%q) with the commits %q = %q, want %q", c.mode, c.commits, got, c.want)
		}
	}
}

func TestReport(t *testing.T) {
	if got := (Result{}).Report(); got != "" {
		t.Errorf("clean report = %q", got)
	}
	refused := Result{Refused: []string{"r"}}.Report()
	if !strings.HasPrefix(refused, "check-forbidden-tokens: FAILED -- this repo is PUBLIC") || !strings.HasSuffix(refused, ":\n  - r\n") {
		t.Errorf("refusal report = %q", refused)
	}
	both := Result{Refused: []string{"r"}, Findings: []string{"f"}}.Report()
	if !strings.Contains(both, "\n  - r\n  - f\n") || !strings.HasSuffix(both, "still publishes it.\n") {
		t.Errorf("report = %q", both)
	}
}
