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
}

func TestListPaths(t *testing.T) {
	for _, c := range []struct {
		name, explicit, xdg, home string
		want                      []string
	}{
		{"the variable wins alone", "/list", "/xdg", "/home/me", []string{"/list"}},
		{"then XDG, then the home", "", "/xdg", "/home/me", []string{"/xdg/dotfiles/forbidden-tokens", "/home/me/.config/dotfiles/forbidden-tokens"}},
		{"no XDG", "", "", "/home/me", []string{"/home/me/.config/dotfiles/forbidden-tokens"}},
	} {
		if got := ListPaths(c.explicit, c.xdg, c.home); !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestGateFailsClosed(t *testing.T) {
	two := Tokens{"a", "b"}
	for _, c := range []struct {
		name   string
		gate   Gate
		tokens Tokens
		want   string
	}{
		{"no gate, no list", Gate{}, nil, ""},
		{"no list", Gate{RequireList: true}, nil, "--require-list was given and no forbidden token loaded (list: /l)"},
		{"a list", Gate{RequireList: true}, two, ""},
		{"a list below the floor", Gate{RequireList: true, MinTokens: 3}, two, "--min-tokens 3 was given and the list holds 2"},
		{"a list at the floor", Gate{RequireList: true, MinTokens: 2}, two, ""},
		{"a list above the floor", Gate{RequireList: true, MinTokens: 1}, two, ""},
		{"a floor alone", Gate{MinTokens: 1}, nil, "--min-tokens 1 was given and the list holds 0"},
	} {
		got := c.gate.Refusal("/l", c.tokens)
		if (c.want == "") != (got == "") || !strings.Contains(got, c.want) {
			t.Errorf("%s: refusal = %q, want %q", c.name, got, c.want)
		}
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
	got := tokens.Staged(c, allowBinary)
	if !slices.Equal(got.Refused, want.Refused) || !slices.Equal(got.Findings, want.Findings) {
		t.Errorf("Staged(%+v) =\n%q\nwant\n%q", c, got, want)
	}
}

func TestStagedScansEveryAddedLine(t *testing.T) {
	for _, c := range []struct {
		name, diff string
		want       []string
	}{
		{"a new file", diffOf("n.md", "@@ -0,0 +1,2 @@\n+first\n+has alpha-secret\n"), []string{"staged added line n.md:2 matches forbidden token #1"}},
		{"any case", diffOf("n.md", "@@ -0,0 +1 @@\n+ALPHA-Secret\n"), []string{"staged added line n.md:1 matches forbidden token #1"}},
		{"inside a word", diffOf("n.md", "@@ -0,0 +1 @@\n+x=\"0999888777000\"\n"), []string{"staged added line n.md:1 matches forbidden token #2"}},
		{"both tokens on a line", diffOf("n.md", "@@ -0,0 +1 @@\n+999888777 alpha-secret\n"), []string{
			"staged added line n.md:1 matches forbidden token #1", "staged added line n.md:1 matches forbidden token #2",
		}},
		{"hunks and files", diffOf("a.md", "@@ -1,0 +2 @@ func alpha-secret()\n+alpha-secret\n@@ -9,0 +20,2 @@\n+x\n+alpha-secret\n") + diffOf("b.md", "@@ -3 +3 @@\n-old\n+alpha-secret\n"), []string{
			"staged added line a.md:2 matches forbidden token #1", "staged added line a.md:21 matches forbidden token #1", "staged added line b.md:3 matches forbidden token #1",
		}},
		{"context lines, when git shows them", diffOf("a.md", "@@ -1,3 +1,4 @@\n alpha-secret\n+x\n y\n+alpha-secret\n-z\n"), []string{"staged added line a.md:4 matches forbidden token #1"}},
		{"a removed line", diffOf("a.md", "@@ -1,2 +1 @@\n-alpha-secret\n-x\n+y\n"), nil},
		{"a deleted file", "diff --git a/x b/x\ndeleted file mode 100644\n--- a/x\n+++ /dev/null\n@@ -1,2 +0,0 @@\n-alpha-secret\n-x\n", nil},
		{"no newline at the end", diffOf("a.md", "@@ -1 +1 @@\n-alpha-secret\n\\ No newline at end of file\n+x alpha-secret\n\\ No newline at end of file\n"), []string{"staged added line a.md:1 matches forbidden token #1"}},
		{"a line that looks like a file header", diffOf("a.md", "@@ -0,0 +1,3 @@\n+++ alpha-secret\n+++ b/other.md\n+alpha-secret\n"), []string{
			"staged added line a.md:1 matches forbidden token #1", "staged added line a.md:3 matches forbidden token #1",
		}},
		{"a removed line that looks like a file header", diffOf("a.md", "@@ -1,2 +1 @@\n--- a/x\n-y\n+alpha-secret\n"), []string{"staged added line a.md:1 matches forbidden token #1"}},
		{"a line that looks like a hunk", diffOf("a.md", "@@ -0,0 +1,2 @@\n+@@ -1 +9 @@\n+alpha-secret\n"), []string{"staged added line a.md:2 matches forbidden token #1"}},
		{"after a form feed, a lone CR and a line separator", diffOf("a.md", "@@ -0,0 +1,3 @@\n+x\falpha-secret\n+x\ralpha-secret\n+x\u2028alpha-secret\n"), []string{
			"staged added line a.md:1 matches forbidden token #1", "staged added line a.md:2 matches forbidden token #1", "staged added line a.md:3 matches forbidden token #1",
		}},
		{"a path with a space", "--- a/a b.md\t\n+++ b/a b.md\t\n@@ -0,0 +1 @@\n+alpha-secret\n", []string{"staged added line a b.md:1 matches forbidden token #1"}},
		{"a path that holds a token", diffOf("x/Alpha-Secret/n.md", "@@ -0,0 +1 @@\n+alpha-secret\n"), []string{"staged added line x/<redacted>/n.md:1 matches forbidden token #1"}},
	} {
		t.Run(c.name, func(t *testing.T) { staged(t, StagedChange{Diff: c.diff}, false, Result{Findings: c.want}) })
	}
}

func TestStagedScansPaths(t *testing.T) {
	staged(t, StagedChange{Names: "a/ALPHA-secret/m.tf\x00clean.md\x00"}, false,
		Result{Findings: []string{"staged path 'a/<redacted>/m.tf' matches forbidden token #1"}})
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
		if got := list.redact(name); got != want {
			t.Errorf("redact(%q) = %q, want %q", name, got, want)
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
		Findings: []string{"staged path '<redacted>' matches forbidden token #1"},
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
	for _, c := range []struct {
		name, raw string
		want      []string
	}{
		{"the subject", "feat: alpha-secret\n", []string{"commit message line 1 matches forbidden token #1"}},
		{"the body", "feat: x\n\nsee alpha-secret\n", []string{"commit message line 3 matches forbidden token #1"}},
		{"a comment", "feat: x\n# On branch alpha-secret\n", nil},
		{"lines are counted without comments", "# x\nfeat: x\n# x\nalpha-secret", []string{"commit message line 2 matches forbidden token #1"}},
		{"below the scissors", "feat: x\n# ------------------------ >8 ------------------------\n+alpha-secret\n", nil},
		{"below scissors with CRLF", "feat: x\r\n# --- >8 ---\r\n+alpha-secret\r\n", nil},
		{"no scissors", "feat: x\n---- >8 ----\nalpha-secret\n", []string{"commit message line 3 matches forbidden token #1"}},
		{"clean", "feat: x\n", nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := tokens.Message(c.raw); !slices.Equal(got.Findings, c.want) || got.Refused != nil {
				t.Errorf("Message = %q, want %q", got, c.want)
			}
		})
	}
}

func TestBranchCountsPerCommitAndFile(t *testing.T) {
	const first, second = "0123456789abcdef", "fedcba9876543210"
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
			"",
			[]string{`commit 0123456789ab, file "b.md": 3`, `commit fedcba987654, file "b.md": 1`},
		},
		{
			"a line that looks like the next commit",
			"commit " + first + "\n\n" + diffOf("b.md", "@@ -0,0 +1,2 @@\n+commit "+second+"\n+alpha-secret\n"),
			"",
			[]string{`commit 0123456789ab, file "b.md": 1`},
		},
		{
			"names", "commit " + first + "\n\n" + raw("A", "x/alpha-secret") + raw("R100", "alpha-secret\tnew.md") + raw("R100", "old.md\tto-alpha-secret.md") + raw("D", "alpha-secret.md") + raw("M", `"tab\\talpha-secret"`),
			"",
			[]string{`commit 0123456789ab, file "x/<redacted>": 1`, `commit 0123456789ab, file "<redacted>": 2`},
		},
		{
			"a quoted name", "commit " + first + "\n\n" + "+++ \"b/a\\tb.md\"\n@@ -0,0 +1 @@\n+alpha-secret\n",
			"",
			[]string{`commit 0123456789ab, file "a\tb.md": 1`},
		},
		{
			"a merge: only what no parent has",
			"commit " + first + " aaaa bbbb\n\n" + raw("M", "m.md") + raw("A", "alpha-secret/new.md") + raw("A", "alpha-secret/theirs.md") + "\n" + diffOf("m.md", "@@ -0,0 +1 @@\n+alpha-secret\n@@ -4,0 +6,2 @@\n+alpha-secret\n+alpha-secret\n") +
				"\ncommit " + first + " aaaa bbbb\n\n" + raw("M", "m.md") + raw("A", "alpha-secret/new.md") + "\n" + diffOf("m.md", "@@ -1,2 +2,0 @@\n-alpha-secret\n-x\n@@ -3,0 +4 @@\n+alpha-secret\n@@ -5,0 +7 @@\n+alpha-secret\n\\ No newline at end of file\n"),
			"",
			[]string{`commit 0123456789ab, file "<redacted>/new.md": 1`, `commit 0123456789ab, file "m.md": 1`},
		},
		{"a merge that one parent already has", "commit " + first + " aaaa bbbb\n\n" + raw("M", "m.md") + "\n" + diffOf("m.md", "@@ -0,0 +1 @@\n+alpha-secret\n"), "", nil},
		{"the parents of a merge do not count for the next commit", "commit " + first + " aaaa bbbb\n\ncommit " + second + "\n\n" + raw("A", "alpha-secret"), "", []string{`commit fedcba987654, file "<redacted>": 1`}},
		{
			"messages", "", first + "\nfeat: x\n\nalpha-secret\n999888777\n\x00" + second + "\n# alpha-secret\n\x00" + "1111111111111111\nclean\n\x00",
			[]string{"commit 0123456789ab, message: 2", "commit fedcba987654, message: 1"},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := tokens.Branch(c.changes, c.messages); !slices.Equal(got.Findings, c.want) || got.Refused != nil {
				t.Errorf("Branch = %q, want %q", got, c.want)
			}
		})
	}
}

func TestFileScansEveryLine(t *testing.T) {
	if got, want := tokens.File("alpha-secret/body.md", "x\n\nalpha-secret\n"), []string{"<redacted>/body.md:3 matches forbidden token #1"}; !slices.Equal(got.Findings, want) {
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
		"tracked path '<redacted>' matches forbidden token #1",
		"tracked a.md:2 matches forbidden token #1",
		"tracked <redacted>:1 matches forbidden token #1",
		"tracked z.md:1 matches forbidden token #2",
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
