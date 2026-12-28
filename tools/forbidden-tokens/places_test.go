package main

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// publish makes a branch that puts a word into every place that a push
// publishes, and takes all of them out again at its end. It returns what the
// scan has to say when each of these words is on the list.
func publish(t *testing.T, word func() string) []string {
	t.Helper()
	root := repository(t)
	var want []string
	found := func(places ...string) {
		for _, place := range places {
			want = append(want, "  - commit "+head(t)+", "+place)
		}
	}
	// The index can hold a name that this system has no file for.
	blob := func(text string) string {
		return command(t, "hash-object", "-w", "--", write(t, t.TempDir()+"/blob", text))
	}
	name := func(mode, object, name string) {
		command(t, "-c", "core.protectNTFS=false", "update-index", "--add", "--cacheinfo", mode+","+object+","+name)
		command(t, "commit", "-q", "-m", "feat: a name")
	}
	sides := func(side string) {
		stage(t, "both.bin", "\x00"+side+"\n")
		stage(t, "end.md", "base\n"+side+"\n")
		commit(t, "both.md", "base\n"+side+"\n", "feat: "+side)
	}
	sides("base")
	command(t, "checkout", "-q", "-b", "feat")

	commit(t, "line.md", "a line with "+word()+" in it\n", "feat: a line")
	found(`file "line.md": 1`)
	commit(t, "line.md", "clean\n", "fix: take it out")
	commit(t, "end-of-file.md", "clean\n"+word(), "feat: no newline at the end")
	found(`file "end-of-file.md": 1`)
	commit(t, "logo.bin", "\x00\x01"+word()+"\x00\xff", "feat: a binary")
	found(`file "logo.bin": 1`)
	commit(t, "message.md", "clean\n", "feat: a message\n\nabout "+word()+"\n# and "+word())
	found("message: 2")

	sides("ours")
	command(t, "checkout", "-q", "main")
	sides("theirs")
	command(t, "checkout", "-q", "feat")
	merge(t, root, "main")
	stage(t, "both.bin", "\x00"+word()+"\n")
	stage(t, "end.md", "base\n")
	commit(t, "both.md", "base\nours\n"+word()+"\ntheirs\n", "chore: merge main\n\nwith "+word())
	found(`file "both.bin": 1`, `file "both.md": 1`, "message: 1")

	name("100644", blob("clean\n"), "docs/"+word()+"/a.md")
	found(`file "docs/<redacted>/a.md": 1`)
	name("100644", blob("clean\n"), "a\tb/\"c\"/"+word())
	found(`file "a\tb/\"c\"/<redacted>": 1`)
	name("120000", blob("../"+word()), "link")
	found(`file "link": 1`)
	name("160000", command(t, "rev-parse", "HEAD"), "vendor/"+word())
	found(`file "vendor/<redacted>": 1`)

	command(t, "rm", "-q", "-r", "--cached", ".")
	commit(t, "clean.md", "clean\n", "fix: take all of it out")
	command(t, "update-ref", "refs/remotes/origin/main", "main")
	return want
}

func TestBranchNamesEveryPlaceAndOnlyThose(t *testing.T) {
	const places = 12
	var words []string
	for i := range places {
		words = append(words, fmt.Sprintf("zz-made-up-%02d", i))
	}
	next := 0
	want := publish(t, func() string { next++; return words[next-1] })
	if next != places {
		t.Fatalf("%d of %d words are in the branch", next, places)
	}
	declare(t, words...)
	expect(t, 0, "OK -- tree", "tree")

	var stdout, stderr strings.Builder
	code := run([]string{"branch", "--require-list", "--min-tokens", "12"}, &stdout, &stderr)
	var got []string
	for line := range strings.Lines(stderr.String()) {
		if strings.HasPrefix(line, "  - ") {
			got = append(got, strings.TrimSuffix(line, "\n"))
		}
	}
	slices.Sort(got)
	slices.Sort(want)
	if code != 1 || !slices.Equal(got, want) {
		t.Errorf("code = %d\n%s\nwant\n%s", code, strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if all := stdout.String() + stderr.String(); strings.Contains(all, "zz-made-up") {
		t.Errorf("a word was printed:\n%s", all)
	}

	publish(t, func() string { return "harmless" })
	declare(t, words...)
	expect(t, 0, "OK -- branch scan clean against 12 forbidden token(s).\n", "branch", "--require-list", "--min-tokens", "12")
}
