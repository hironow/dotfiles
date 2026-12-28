package npmrogue

import (
	"slices"
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/doctor/internal/machine"
)

func TestTheFolderOfTheNodeVersionsComesFromWhatMiseSaid(t *testing.T) {
	t.Parallel()
	cases := []struct{ where, want string }{
		{"/home/x/.local/share/mise/installs/node/26.15.1\n", "/home/x/.local/share/mise/installs/node"},
		{`C:\Users\x\AppData\Local\mise\installs\node\26.15.1` + "\r\n", "C:/Users/x/AppData/Local/mise/installs/node"},
	}
	for _, c := range cases {
		got, err := NodeInstalls(machine.Answer{Found: true, Stdout: c.where})
		if err != nil || got != c.want {
			t.Errorf("NodeInstalls(%q) = %q, %v; want %q", c.where, got, err, c.want)
		}
	}
	// A prune must never be sent to a folder that is not mise's.
	for _, where := range []string{"", "\n", "26.15.1", "/usr", "/usr/local/node/26", "/x/installs/node", "/x/installs/node-old/26", "installs/node"} {
		if got, err := NodeInstalls(machine.Answer{Found: true, Stdout: where}); err == nil {
			t.Errorf("NodeInstalls(%q) = %q, want an error", where, got)
		}
	}
	failed := machine.Answer{Found: true, ExitCode: 1, Stdout: "/x/installs/node/26", Stderr: "no node"}
	if _, err := NodeInstalls(failed); err == nil || !strings.Contains(err.Error(), "mise where node: exit 1: no node") {
		t.Errorf("NodeInstalls of an answer that failed = %v, want what mise said", err)
	}
}

func TestANodeVersionCountsOnceByTheNameOfItsFolder(t *testing.T) {
	t.Parallel()
	const installs = "/m/installs/node/"
	got := Versions([]Node{
		{Name: "18", Folder: "/opt/node"},
		{Name: "18.1", Folder: "/opt/node"},
		{Name: "22.9.0", Folder: installs + "22.9.0"},
		{Name: "24", Folder: installs + "24.1.0"},
		{Name: "24.1.0", Folder: installs + "24.1.0"},
		{Name: "gone"},
		{Name: "latest", Folder: installs + "24.1.0"},
		{Name: "lost"},
	})
	if want := []string{"18", "22.9.0", "24.1.0", "gone", "lost"}; !slices.Equal(got, want) {
		t.Errorf("Versions() = %q, want %q", got, want)
	}
}

func TestEveryManagedCLIIsLookedForInEveryNodeVersionAndBothLayouts(t *testing.T) {
	t.Parallel()
	copies := candidates([]string{"24.15.0", "26.15.1"})
	if len(copies) != 8 {
		t.Fatalf("copies = %d, want 4 CLIs in 2 node versions", len(copies))
	}
	first := copies[0]
	if first.String() != "24.15.0:@openai/codex:codex" {
		t.Errorf("String() = %q", first)
	}
	if want := []string{"24.15.0/node_modules/@openai/codex", "24.15.0/lib/node_modules/@openai/codex"}; !slices.Equal(first.Folders(), want) {
		t.Errorf("Folders() = %q, want %q", first.Folders(), want)
	}
	if want := []string{"24.15.0/codex", "24.15.0/codex.cmd", "24.15.0/codex.ps1", "24.15.0/bin/codex"}; !slices.Equal(first.Starters(), want) {
		t.Errorf("Starters() = %q, want %q", first.Starters(), want)
	}
	var commands []string
	for _, c := range copies[4:] {
		if c.Node != "26.15.1" {
			t.Errorf("node = %q, want 26.15.1", c.Node)
		}
		commands = append(commands, c.Command)
	}
	if want := []string{"codex", "claude", "copilot", "pi"}; !slices.Equal(commands, want) {
		t.Errorf("commands = %q, want %q", commands, want)
	}
}

func TestOnlyWhatNpmLeftOfTheSamePackageIsALeftover(t *testing.T) {
	t.Parallel()
	codex := candidates([]string{"24"})[0]
	for name, want := range map[string]bool{
		".codex-Ab12Cd": true, "codex": false, ".codex": false, ".codexx-1": false, "codex-1": false, ".other-1": false,
	} {
		if got := codex.IsLeftover(name); got != want {
			t.Errorf("IsLeftover(%q) = %v, want %v", name, got, want)
		}
	}
}

func TestACopyIsThereWhenOneOfItsTwoFoldersIs(t *testing.T) {
	t.Parallel()
	nodes := []string{"22", "24"}
	if places := Places(nodes); len(places) != 16 || !slices.Contains(places, "24/lib/node_modules/@openai/codex") {
		t.Errorf("Places() = %q, want both layouts of 4 CLIs in 2 node versions", places)
	}
	found := CopiesAt(nodes, []string{"22/lib/node_modules/@github/copilot", "24/node_modules/@openai/codex"})
	if len(found) != 2 || found[0].String() != "22:@github/copilot:copilot" || found[1].String() != "24:@openai/codex:codex" {
		t.Errorf("CopiesAt() = %v", found)
	}
	if found := CopiesAt(nodes, nil); len(found) != 0 {
		t.Errorf("CopiesAt() = %v, want none", found)
	}
}

func TestACopyIsRemovedOnlyWhenEveryPartIsKnownAndInTheFolder(t *testing.T) {
	t.Parallel()
	const installs = "/m/installs/node"
	codex := candidates([]string{"20"})[0]
	inside := Part{Name: "24/bin/codex", There: true, Folder: installs + "/24/bin"}
	at := func(folder string) Part { return Part{Name: "20/bin/codex", There: true, Folder: folder} }
	cases := []struct {
		name string
		part Part
		// left is why the copy stays; without it the part goes by the name direct.
		left, direct string
	}{
		{"behind a link in the folder", at(installs + "/store/20/bin"), "", "store/20/bin/codex"},
		{"behind a link to the folder itself", at(installs), "", "codex"},
		{"behind a link out", at("/opt/node/bin"), "a link leads to /opt/node/bin/codex,", "20/bin/codex"},
		{"in a folder with a longer name", at(installs + "-old/20"), "a link leads to " + installs + "-old/20/codex,", "20/bin/codex"},
		{"at the root", at("/"), "a link leads to /codex,", "20/bin/codex"},
		{"not there", Part{Name: "20/bin/codex", Unfollowed: "gone"}, "", ""},
		{"not there, in a folder outside", Part{Name: "20/bin/codex", Folder: "/opt/node/bin"}, "", ""},
		{"closed", Part{Name: "20/bin/codex", Unseen: "denied"}, "cannot tell whether 20/bin/codex is there (denied)", "20/bin/codex"},
		{"nobody knows where", Part{Name: "20/bin/codex", There: true, Unfollowed: "tangled"}, "cannot tell where 20/bin/codex really is (tangled)", "20/bin/codex"},
	}
	for _, c := range cases {
		got := codex.Removal(installs, []Part{inside, c.part, inside})
		if c.left == "" {
			want := "24/bin/codex " + c.direct + " 24/bin/codex"
			if names := strings.Join(got.Names, " "); got.Remark != "" || names != strings.Join(strings.Fields(want), " ") {
				t.Errorf("%s: Removal() = %+v, want %q", c.name, got, want)
			}
			continue
		}
		if want := "left @openai/codex in node 20 and removed nothing of it: " + c.left; got.Names != nil || !strings.HasPrefix(got.Remark, want) {
			t.Errorf("%s: Removal() = %+v, want %q", c.name, got, want)
		}
		if got := c.part.Direct(installs); got != c.direct {
			t.Errorf("%s: Direct() = %q, want its own name", c.name, got)
		}
	}
	if got := codex.Removal(installs, nil); got.Names != nil || got.Remark != "" {
		t.Errorf("Removal() without a part = %+v", got)
	}
}

func TestAScanThatFailedIsNotAnEmptyOne(t *testing.T) {
	t.Parallel()
	copies := candidates([]string{"24"})[:1]
	if sweep := (Found{Copies: copies}).Sweep(); !slices.Equal(sweep.Findings, []string{"24:@openai/codex:codex"}) || sweep.Unanswered != nil {
		t.Errorf("Sweep = %+v", sweep)
	}
	if sweep := (Found{Problem: "exit 1"}).Sweep(); !slices.Equal(sweep.Unanswered, []string{"exit 1"}) || sweep.Findings != nil {
		t.Errorf("Sweep = %+v", sweep)
	}
}
