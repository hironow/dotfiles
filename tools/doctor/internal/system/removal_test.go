package system_test

import (
	"maps"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"github.com/hironow/dotfiles/tools/doctor/fake"
	"github.com/hironow/dotfiles/tools/doctor/internal/system"
	"github.com/hironow/dotfiles/tools/doctor/port"
)

// A test with the fake proves something about a prune only when the fake
// refuses what the disk refuses.
func TestTheFakeRemovesWhatTheDiskRemoves(t *testing.T) {
	t.Parallel()
	contents := []string{"in/20/codex/x", "in/20/keep/x", "out/x"}
	links := map[string]string{"in/20/last": "out/x", "in/20/scope": "out", "in/linked": "out"}
	type removal func(r port.Removal, in string) error
	below := func(name string) removal {
		return func(r port.Removal, in string) error { return r.RemoveBelow(in, name) }
	}
	empty := func(name string) removal {
		return func(r port.Removal, in string) error { return r.RemoveEmptyBelow(in, name) }
	}
	whole := func(name string) removal {
		return func(r port.Removal, in string) error { return r.Remove(in + "/" + name) }
	}
	cases := map[string]struct {
		remove removal
		fails  bool
		gone   []string
	}{
		"a folder":                        {below("20/codex"), false, []string{"in/20/codex/x"}},
		"a link":                          {below("20/last"), false, []string{"in/20/last"}},
		"nothing":                         {below("20/gone"), false, nil},
		"nothing in no folder":            {below("gone/x"), false, nil},
		"through a link out":              {below("linked/x"), true, nil},
		"over the folder":                 {below("../out/x"), true, nil},
		"over the folder, as on Windows":  {below(`..\out/x`), runtime.GOOS == "windows", nil},
		"over the folder, from a drive":   {below(`C:\..\..\out/x`), runtime.GOOS == "windows", nil},
		"the folder itself":               {below("."), true, nil},
		"an absolute name":                {below("/20/codex"), true, nil},
		"an absolute name in the folder":  {func(r port.Removal, in string) error { return r.RemoveBelow(in, in+"/20/codex") }, true, nil},
		"out of the folder and back":      {below("20/../../in/20/codex"), true, nil},
		"up and down in the folder":       {below("20/../20/codex"), false, []string{"in/20/codex/x"}},
		"an absolute empty name":          {empty("/20/scope"), true, nil},
		"empty, out and back":             {empty("../in/20/scope"), true, nil},
		"a folder that holds a name":      {empty("20/keep"), true, nil},
		"a link to a folder":              {empty("20/scope"), false, []string{"in/20/scope"}},
		"no empty folder":                 {empty("20/gone"), true, nil},
		"no empty folder in no folder":    {empty("gone/x"), true, nil},
		"no empty folder behind a link":   {empty("linked/gone"), true, nil},
		"below a folder that is not one":  {func(r port.Removal, in string) error { return r.RemoveBelow(in+"-gone", "x") }, true, nil},
		"empty below what is not one":     {func(r port.Removal, in string) error { return r.RemoveEmptyBelow(in+"-gone", "x") }, true, nil},
		"a whole path":                    {whole("20/codex"), false, []string{"in/20/codex/x"}},
		"a whole path through a link out": {whole("linked/x"), false, []string{"out/x"}},
		"a whole path to a link":          {whole("linked"), false, []string{"in/linked"}},
		"a whole path to nothing":         {whole("20/gone"), false, nil},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := map[string]string{}
			for _, content := range contents {
				files[content] = ""
			}
			root := tree(t, files)
			memory := fake.NewFiles(nil)
			for content := range files {
				memory.Put("/"+content, "")
			}
			for from, to := range links {
				link(t, filepath.Join(root, to), filepath.Join(root, from))
				memory.Link("/"+from, "/"+to)
			}
			for side, it := range map[string]struct {
				port.Removal
				port.Files
				root string
			}{"disk": {system.Folders{}, system.Files{}, filepath.ToSlash(root)}, "fake": {memory, memory, ""}} {
				if err := c.remove(it.Removal, it.root+"/in"); (err != nil) != c.fails {
					t.Errorf("%s: %v, want an error = %v", side, err, c.fails)
				}
				for _, place := range slices.Concat(contents, slices.Collect(maps.Keys(links))) {
					names, _ := it.ListDir(it.root + "/" + filepath.ToSlash(filepath.Dir(place)))
					if there := slices.Contains(names, filepath.Base(place)); there == slices.Contains(c.gone, place) {
						t.Errorf("%s: %s is there = %v", side, place, there)
					}
				}
			}
		})
	}
}
