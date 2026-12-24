package runner

import (
	"slices"
	"testing"
	"time"
)

func TestAWorkspaceIsColdWhenItsLastUseIsOlderThanTheRetention(t *testing.T) {
	found := []Entry{
		{Name: "cold", Kind: Folder, Changed: now.Add(-2*time.Hour - time.Second)},
		{Name: "boundary", Kind: Folder, Changed: now.Add(-2 * time.Hour)},
		{Name: "warm", Kind: Folder, Changed: now.Add(-time.Hour)},
		{Name: "live", Kind: Folder, Changed: now.Add(-100 * time.Hour)},
		{Name: "_foo", Kind: Folder, Changed: now.Add(-100 * time.Hour)},
		{Name: "notes.txt", Kind: File, Changed: now.Add(-100 * time.Hour)},
		{Name: "linked", Kind: Link, Changed: now.Add(-100 * time.Hour)},
	}
	for _, name := range []string{"_actions", "_diag", "_PipelineMapping", "_temp", "_tool", "_update", "_disk_gc_trash"} {
		found = append(found, Entry{Name: name, Kind: Folder, Changed: now.Add(-100 * time.Hour)})
	}
	if got, want := ColdWorkspaces(found, []string{"live", ""}, now, 2*time.Hour), []string{"cold", "_foo"}; !slices.Equal(got, want) {
		t.Errorf("%q, want %q", got, want)
	}
}

func TestAWorkspaceWhoseLastUseIsUnknownStays(t *testing.T) {
	found := []Entry{{Name: "unknown", Kind: Folder}}
	if got := ColdWorkspaces(found, nil, time.Date(2026, 5, 6, 7, 8, 9, 0, time.UTC), 0); len(got) != 0 {
		t.Errorf("picked %q", got)
	}
}

func TestOnlyFoldersAreFolders(t *testing.T) {
	entries := []Entry{{Name: "a", Kind: Folder}, {Name: "b", Kind: File}, {Name: "c", Kind: Link}, {Name: "d", Kind: Folder}}
	if got := Folders(entries); !slices.Equal(got, []string{"a", "d"}) {
		t.Errorf("%q", got)
	}
}

func TestTheNewestPatchOfTheNewestSeriesStays(t *testing.T) {
	for name, c := range map[string]struct {
		versions []string
		keep     int
		want     []string
	}{
		"patches of one series":    {[]string{"1.25.0", "1.25.11", "1.25.8"}, 5, []string{"1.25.0", "1.25.8"}},
		"one patch of each series": {[]string{"3.10.20", "3.13.1", "3.14.0"}, 5, nil},
		"more series than kept":    {[]string{"1.9.1", "1.10.1", "1.11.1", "1.11.2"}, 2, []string{"1.9.1", "1.11.1"}},
		"short names":              {[]string{"1.2", "1.3", "nightly"}, 5, nil},
		"none kept":                {[]string{"1.2.3"}, 0, []string{"1.2.3"}},
		"nothing there":            {nil, 5, nil},
	} {
		if got := SupersededVersions(c.versions, c.keep); !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

// The expected order is what `sort -V` prints for these names.
func TestVersionsSortLikeSortV(t *testing.T) {
	sorted := []string{
		"0.9", "1", "1.0", "1.0.0", "1.0.1", "1.0.9", "1.0.10", "1.0.10-1", "1.2.0~rc1", "1.2.0", "1.2.0-rc.1", "1.2.0-rc.2", "1.2.0-rc.10",
		"1.2.1", "1.10.0", "2.0.0", "2.0.0A", "2.0.0Z", "2.0.0a", "2.0.0z", "2.0.0+", "2.0.0_", "2.0.0{", "10.0.0", "a1", "a02", "a10", "b1",
	}
	for i, a := range sorted {
		for j, b := range sorted {
			if got, want := compareVersions(a, b), sign(i-j); sign(got) != want {
				t.Errorf("%q against %q: %d, want %d", a, b, got, want)
			}
		}
	}
	if compareVersions("1.01", "1.1") >= 0 {
		t.Error("equal numbers fall back to the order of the bytes")
	}
}

func sign(n int) int { return min(1, max(-1, n)) }

func TestAReplacedRunnerVersionGoesAfterADay(t *testing.T) {
	old, fresh := now.Add(-24*time.Hour-time.Second), now.Add(-24*time.Hour)
	entries := []Entry{
		{Name: "bin", Kind: Link, Changed: old},
		{Name: "bin.2.1", Kind: Folder, Changed: old},
		{Name: "bin.2.2", Kind: Folder, Changed: fresh},
		{Name: "bin.2.3", Kind: Folder, Changed: old},
		{Name: "bin.link", Kind: Link, Changed: old},
		{Name: "bin.file", Kind: File, Changed: old},
		{Name: "externals.2.1", Kind: Folder, Changed: old},
		{Name: "externals.2.3", Kind: Folder, Changed: old},
		{Name: "binary", Kind: Folder, Changed: old},
		{Name: "_diag", Kind: Folder, Changed: old},
		{Name: "actions-runner-linux-x64-2.1.tar.gz", Kind: File, Changed: old},
		{Name: "actions-runner-linux-x64-2.3.tar.gz", Kind: File, Changed: fresh},
		{Name: "actions-runner-x.tar.gz", Kind: Folder, Changed: old},
		{Name: "notes.tar.gz", Kind: File, Changed: old},
		{Name: "actions-runner-notes", Kind: File, Changed: old},
		{Name: "actions-runner-win-x64-2.1.zip", Kind: File, Changed: old},
		{Name: "actions-runner-win-x64-2.3.zip", Kind: File, Changed: fresh},
		{Name: "notes.zip", Kind: File, Changed: old},
	}
	folders, archives := SupersededRunner(entries, []string{"bin.2.3", "externals.2.3"}, now)
	wantArchives := []string{"actions-runner-linux-x64-2.1.tar.gz", "actions-runner-win-x64-2.1.zip"}
	if !slices.Equal(folders, []string{"bin.2.1", "externals.2.1"}) || !slices.Equal(archives, wantArchives) {
		t.Errorf("folders %q, archives %q", folders, archives)
	}
	// Without the links the runner may live in any of these folders, so none
	// of them goes. The archive that the installer left is no part of it.
	for _, current := range [][]string{{"", ""}, {"bin.2.3", ""}, {"", "externals.2.3"}} {
		folders, archives := SupersededRunner(entries, current, now)
		if len(folders) != 0 || !slices.Equal(archives, wantArchives) {
			t.Errorf("links to %q: folders %q, archives %q", current, folders, archives)
		}
	}
}

func TestAStagedUpdateGoesAfterADay(t *testing.T) {
	old, fresh := now.Add(-24*time.Hour-time.Second), now.Add(-24*time.Hour)
	links := []string{"bin.2.3", "externals.2.3"}
	for name, c := range map[string]struct {
		entry   Entry
		current []string
		want    int
	}{
		"old":         {Entry{Name: "_update", Kind: Folder, Changed: old}, links, 1},
		"a day old":   {Entry{Name: "_update", Kind: Folder, Changed: fresh}, links, 0},
		"no links":    {Entry{Name: "_update", Kind: Folder, Changed: old}, []string{"bin.2.3", ""}, 0},
		"a link":      {Entry{Name: "_update", Kind: Link, Changed: old}, links, 0},
		"a workspace": {Entry{Name: "bin.2.1", Kind: Folder, Changed: old}, links, 0},
	} {
		work := []Entry{{Name: "repo", Kind: Folder, Changed: old}, c.entry}
		if got := StagedUpdate(work, c.current, now); len(got) != c.want || c.want == 1 && got[0] != "_update" {
			t.Errorf("%s: %q", name, got)
		}
	}
}

func TestALogGoesAfterItsAge(t *testing.T) {
	logs := []Entry{
		{Name: "old.log", Kind: File, Changed: now.Add(-7*24*time.Hour - time.Second)},
		{Name: "kept.log", Kind: File, Changed: now.Add(-7 * 24 * time.Hour)},
		{Name: "pages", Kind: Folder, Changed: now.Add(-900 * time.Hour)},
		{Name: "linked", Kind: Link, Changed: now.Add(-900 * time.Hour)},
	}
	if got := OldLogs(logs, now, 7*24*time.Hour); !slices.Equal(got, []string{"old.log"}) {
		t.Errorf("%q", got)
	}
}
