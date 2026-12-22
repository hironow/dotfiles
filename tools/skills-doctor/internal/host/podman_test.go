package host

import (
	"archive/tar"
	"bytes"
	"slices"
	"testing"
)

func TestParseMachines(t *testing.T) {
	got, err := parseMachines([]byte(`[{"Name":"a","Running":true,"Starting":false},{"Name":"b","Running":false}]`))
	if want := []Machine{{"a", true}, {"b", false}}; err != nil || !slices.Equal(got, want) {
		t.Errorf("got %v, %v", got, err)
	}
	if got, err := parseMachines([]byte("[]")); err != nil || len(got) != 0 {
		t.Errorf("none: got %v, %v", got, err)
	}
	if _, err := parseMachines([]byte("Error: x")); err == nil {
		t.Error("text that is not JSON was accepted")
	}
}

func TestUnreadBySender(t *testing.T) {
	got, err := unreadBySender("Warning: Permanently added the host\n" +
		"tar: Removing leading `/' from member names\n" +
		"find: '/srv': No such file or directory\n" +
		"find: '/var/x: y': Permission denied\n" +
		"tar: /var/a/key: Warning: Cannot open: Permission denied\n" +
		"tar: /var/a/s: socket ignored\n" +
		"tar: /var/a/log: File shrank by 5 bytes; padding with zeros\n" +
		"find: exit 1\n" +
		"tar: /var/b: Warning: Cannot stat: No such file or directory\n")
	want := []Unread{
		{"/var/x: y", "Permission denied", false},
		{"/var/a/key", "Cannot open: Permission denied", true},
		{"/var/a/log", "File shrank by 5 bytes; padding with zeros", true},
		{"/var/b", "Cannot stat: No such file or directory", true}, // it went away before it was read
	}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("got %v, %v", got, err)
	}
	if got, err := unreadBySender("find: exit 0\n"); err != nil || len(got) != 0 {
		t.Errorf("nothing to say: got %v, %v", got, err)
	}
}

func TestASearchThatDidNotFinishIsAnError(t *testing.T) {
	for _, stderr := range []string{"", "sh: line 1: find: command not found\nfind: exit 127\n", "find: exit 137\n"} {
		if _, err := unreadBySender(stderr); err == nil {
			t.Errorf("%q was taken for a finished search", stderr)
		}
	}
}

func TestTarStreamNamesALinkThatLeavesTheSkill(t *testing.T) {
	var b bytes.Buffer
	w := tar.NewWriter(&b)
	for _, h := range []tar.Header{
		{Typeflag: tar.TypeDir, Name: "s/a/", Mode: 0o755},
		{Typeflag: tar.TypeSymlink, Name: "s/a/inside", Linkname: "lib/run.js"},
		{Typeflag: tar.TypeSymlink, Name: "s/a/folder", Linkname: "./lib"},
		{Typeflag: tar.TypeSymlink, Name: "s/a/outside", Linkname: "../../elsewhere/run.js"},
		{Typeflag: tar.TypeSymlink, Name: "s/a/absolute", Linkname: "/etc/run.js"},
		{Typeflag: tar.TypeReg, Name: "s/a/SKILL.md", Mode: 0o644},
		{Typeflag: tar.TypeDir, Name: "s/a/lib/", Mode: 0o755},
		{Typeflag: tar.TypeReg, Name: "s/a/lib/run.js", Mode: 0o644},
		{Typeflag: tar.TypeLink, Name: "s/a/again.js", Linkname: "s/a/lib/run.js"},
		{Typeflag: tar.TypeLink, Name: "s/a/lost.js", Linkname: "s/b/run.js"},
		{Typeflag: tar.TypeSymlink, Name: "s/a/one", Linkname: "two"},
		{Typeflag: tar.TypeSymlink, Name: "s/a/two", Linkname: "one"},
		{Typeflag: tar.TypeSymlink, Name: "s/a/chain", Linkname: "inside"},
		{Typeflag: tar.TypeFifo, Name: "s/a/pipe", Mode: 0o644},
	} {
		if err := w.WriteHeader(&h); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	unread, err := TarStream(&b).Each(t.Context(), func(File) {})
	var got []string
	for _, u := range unread {
		if !u.InSkill {
			t.Errorf("%v is a part of a skill", u)
		}
		got = append(got, u.Path)
	}
	if want := []string{"/s/a/outside", "/s/a/absolute", "/s/a/lost.js", "/s/a/one", "/s/a/two"}; err != nil || !slices.Equal(got, want) {
		t.Errorf("got %v, %v", unread, err)
	}
}

func TestTarStreamReadsALinkedFileUnderBothNames(t *testing.T) {
	var b bytes.Buffer
	w := tar.NewWriter(&b)
	for _, h := range []tar.Header{
		{Typeflag: tar.TypeSymlink, Name: "s/a/SKILL.md", Linkname: "README.md"},
		{Typeflag: tar.TypeReg, Name: "s/a/README.md", Mode: 0o644, Size: 4},
	} {
		if err := w.WriteHeader(&h); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := w.Write([]byte("text")); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	unread, err := TarStream(&b).Each(t.Context(), func(f File) { got[f.Path] = string(f.Data) })
	if err != nil || len(unread) != 0 || got["/s/a/SKILL.md"] != "text" || got["/s/a/README.md"] != "text" {
		t.Errorf("got %v, unread %v, %v", got, unread, err)
	}
}

// A link through another link ends where the machine says, not where the text
// of its path seems to lead.
func TestTarStreamDoesNotGuessWhereALinkEnds(t *testing.T) {
	var b bytes.Buffer
	w := tar.NewWriter(&b)
	for _, h := range []tar.Header{
		{Typeflag: tar.TypeDir, Name: "home/pdf/", Mode: 0o755},
		{Typeflag: tar.TypeReg, Name: "home/pdf/run.js", Mode: 0o644},
		{Typeflag: tar.TypeSymlink, Name: "home/pdf/lib", Linkname: "/opt/shared/sub"},
		{Typeflag: tar.TypeSymlink, Name: "home/pdf/start.js", Linkname: "lib/../run.js"},
		{Typeflag: tar.TypeSymlink, Name: "home/pdf/through.js", Linkname: "lib/deep.js"},
		{Typeflag: tar.TypeDir, Name: "home/pdf/sub/", Mode: 0o755},
		{Typeflag: tar.TypeSymlink, Name: "home/pdf/up.js", Linkname: "sub/../run.js"},
		{Typeflag: tar.TypeSymlink, Name: "home/pdf/unknown.js", Linkname: "/srv/x/../../home/pdf/run.js"},
		{Typeflag: tar.TypeDir, Name: "opt/shared/", Mode: 0o755},
		{Typeflag: tar.TypeDir, Name: "opt/shared/sub/", Mode: 0o755},
		{Typeflag: tar.TypeReg, Name: "opt/shared/sub/deep.js", Mode: 0o644},
	} {
		if err := w.WriteHeader(&h); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	unread, err := TarStream(&b).Each(t.Context(), func(f File) { got[f.Path] = true })
	if err != nil || len(unread) != 2 || unread[0].Path != "/home/pdf/start.js" || unread[1].Path != "/home/pdf/unknown.js" {
		t.Errorf("unread %v, %v", unread, err)
	}
	if !got["/home/pdf/through.js"] || !got["/home/pdf/up.js"] || got["/home/pdf/start.js"] || got["/home/pdf/unknown.js"] {
		t.Errorf("got %v", got)
	}
}
