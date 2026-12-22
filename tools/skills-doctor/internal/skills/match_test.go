package skills

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"testing"
)

func sum(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

func testIncident() Incident {
	return Incident{
		ID:           "test-1",
		Files:        []FileHash{{SHA256: sum([]byte("evil")), Label: "loader"}},
		Prefixes:     []PrefixHash{{Bytes: 4, SHA256: sum([]byte("MZxx")), Label: "payload"}},
		Markers:      []string{"EVIL_MARKER"},
		Together:     [][]string{{"inflateRawSync", "runInThisContext"}},
		Paths:        []string{"node_modules/@tsconfig/strictest/index.js", "node_modules/bad-helper", "bad.exe"},
		Hosts:        []string{"bad-kit.surge.sh"},
		Repositories: []string{"mallory/bad-kit"},
	}
}

func TestMatchFile(t *testing.T) {
	for name, tc := range map[string]struct {
		path string
		data string
		want []string
	}{
		"a file with a known hash":                     {"/s/a/index.js", "evil", []string{"known file: loader"}},
		"a payload with padding after the known part":  {"/s/a/x.bin", "MZxx-padding", []string{"known file: payload"}},
		"a payload shorter than the known part":        {"/s/a/x.bin", "MZx", nil},
		"a marker string":                              {"/s/a/x.js", "var EVIL_MARKER = 1", []string{`string "EVIL_MARKER"`}},
		"a new loader variant in a script":             {"/s/a/x.mjs", "runInThisContext(inflateRawSync(b))", []string{`strings "inflateRawSync" and "runInThisContext" in one script`}},
		"half of the loader pattern":                   {"/s/a/x.mjs", "inflateRawSync(b)", nil},
		"the loader pattern in a document":             {"/s/a/x.md", "runInThisContext(inflateRawSync(b))", nil},
		"code in a package that has none":              {"/s/a/node_modules/@tsconfig/strictest/index.js", "", []string{"path node_modules/@tsconfig/strictest/index.js"}},
		"the real package":                             {"/s/a/node_modules/@tsconfig/strictest/tsconfig.json", "{}", nil},
		"any file of a fake package":                   {"/s/a/node_modules/bad-helper/package.json", "{}", []string{"path node_modules/bad-helper"}},
		"a package whose name only starts the same":    {"/s/a/node_modules/bad-helper-2/x", "", nil},
		"a payload name in another case":               {"/s/a/BAD.EXE", "", []string{"path bad.exe"}},
		"a host in a link":                             {"/s/a/SKILL.md", "see https://Bad-Kit.surge.sh/x", []string{"host bad-kit.surge.sh"}},
		"another host that ends the same":              {"/s/a/SKILL.md", "https://not-bad-kit.surge.sh", nil},
		"another host that starts the same":            {"/s/a/SKILL.md", "https://bad-kit.surge.sh.example.com", nil},
		"a host at the end of a sentence":              {"/s/a/SKILL.md", "from bad-kit.surge.sh.", []string{"host bad-kit.surge.sh"}},
		"a repository in a link":                       {"/s/a/SKILL.md", "https://github.com/Mallory/bad-kit.git", []string{"repository mallory/bad-kit"}},
		"a repository as an install argument":          {"/s/a/SKILL.md", "npx skills add mallory/bad-kit@x", []string{"repository mallory/bad-kit"}},
		"a repository whose name only starts the same": {"/s/a/SKILL.md", "mallory/bad-kit-docs", nil},
		"a clean file":                                 {"/s/a/SKILL.md", "# hello", nil},
	} {
		t.Run(name, func(t *testing.T) {
			got := NewIndicators([]Incident{testIncident()}).MatchFile(tc.path, []byte(tc.data))
			var what []string
			for _, m := range got {
				if m.Incident != "test-1" {
					t.Errorf("incident = %q", m.Incident)
				}
				what = append(what, m.What)
			}
			if !slices.Equal(what, tc.want) {
				t.Errorf("got %q, want %q", what, tc.want)
			}
		})
	}
}

func TestMatchSource(t *testing.T) {
	x := NewIndicators([]Incident{testIncident()})
	for source, want := range map[string]int{
		"mallory/bad-kit":                       1,
		"Mallory/Bad-Kit":                       1,
		"https://github.com/mallory/bad-kit":    1,
		"https://bad-kit.surge.sh/.well-known/": 1,
		"alice/good-skills":                     0,
		"":                                      0,
	} {
		if got := x.MatchSource(source); len(got) != want {
			t.Errorf("MatchSource(%q) = %v, want %d match(es)", source, got, want)
		}
	}
}

func TestEmbeddedIncidentsAreValidAndMatchTheirOwnIndicators(t *testing.T) {
	incidents, err := Embedded()
	if err != nil || len(incidents) == 0 {
		t.Fatalf("Embedded() = %d incidents, %v", len(incidents), err)
	}
	x := NewIndicators(incidents)
	for _, i := range incidents {
		for _, m := range i.Markers {
			if len(x.MatchFile("/s/a/x.js", []byte("a "+m+" b"))) == 0 {
				t.Errorf("%s: marker %q does not match", i.ID, m)
			}
		}
		for _, p := range i.Paths {
			if len(x.MatchFile("/s/a/"+p, nil)) == 0 {
				t.Errorf("%s: path %q does not match", i.ID, p)
			}
		}
		for _, s := range append(slices.Clone(i.Hosts), i.Repositories...) {
			if len(x.MatchSource(s)) == 0 {
				t.Errorf("%s: source %q does not match", i.ID, s)
			}
			if len(x.MatchFile("/s/a/SKILL.md", []byte("x https://github.com/"+s+" y"))) == 0 && len(x.MatchFile("/s/a/SKILL.md", []byte("https://"+s+"/"))) == 0 {
				t.Errorf("%s: %q in a file does not match", i.ID, s)
			}
		}
	}
}

func TestMatchFileDoesNotChangeItsInput(t *testing.T) {
	data := []byte("https://Bad-Kit.surge.sh")
	before := bytes.Clone(data)
	NewIndicators([]Incident{testIncident()}).MatchFile("/s/a/SKILL.md", data)
	if !bytes.Equal(before, data) {
		t.Error("the data was changed")
	}
}
