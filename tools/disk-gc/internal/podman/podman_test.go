package podman

import (
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	hexA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	hexB = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	old  = "2020-01-01T00:00:00Z"
)

var rules = Rules{Cutoff: time.Date(2029, 12, 31, 22, 0, 0, 0, time.UTC), KeepTagPrefix: "keep/"}

func TestAnImageIDIsTheWholeHash(t *testing.T) {
	for _, text := range []string{hexA, "sha256:" + hexA} {
		if got, err := ImageID(text); err != nil || got != hexA {
			t.Errorf("%q: %q, %v", text, got, err)
		}
	}
	for _, text := range []string{
		"", "abc", "sha512:" + hexA, strings.ToUpper(hexA), "sha256:" + hexA + "0", hexA + "\n", hexA + "\x00", "sha256:sha256:" + hexA, "g" + hexA[1:],
	} {
		if got, err := ImageID(text); err == nil {
			t.Errorf("%q was read as %q", text, got)
		}
	}
}

func TestIDsAreReadLineByLine(t *testing.T) {
	if got, err := ContainerIDs("cafe\n0123\n"); err != nil || len(got) != 2 || got[0] != "cafe" || got[1] != "0123" {
		t.Errorf("%q, %v", got, err)
	}
	for _, text := range []string{"cafe\nxyz\n", "--all\n", "CAFE"} {
		if got, err := ContainerIDs(text); err == nil {
			t.Errorf("%q was read as %q", text, got)
		}
	}
	if got := ImageIDs("sha256:" + hexB + "\nbad\n" + hexA + "\n" + hexB + "\n"); len(got) != 2 || got[0] != hexA || got[1] != hexB {
		t.Errorf("each image once: %q", got)
	}
}

// A Podman that fails says nothing about its version, so nobody is sent to
// update it: the log carries what Podman complained about.
func TestAPodmanThatFailsIsNotCalledOld(t *testing.T) {
	const complaint = "Failed to obtain podman configuration: lstat /run/user/1000: no such file or directory"
	for _, printed := range []string{"", "podman version 5.6.2\n", "podman version 4.9.0\n"} {
		err := CheckVersion(printed, complaint+"\nmore\n", 1)
		if want := "`podman --version` failed with 1: " + complaint; err == nil || err.Error() != want {
			t.Errorf("printed %q: %v, want %s", printed, err, want)
		}
	}
	// One that is stopped at the time limit says nothing.
	if err := CheckVersion("", " \n", -1); err == nil || err.Error() != "`podman --version` failed with -1" {
		t.Errorf("a silent Podman: %v", err)
	}
	if err := CheckVersion("podman version 4.9.0\n", "a warning", 0); err == nil || err.Error() != "version 5 or newer is needed" {
		t.Errorf("an old Podman: %v", err)
	}
}

func TestPodmanAndItsEngineAreVersionFive(t *testing.T) {
	for text, want := range map[string]bool{
		"podman version 5.0.0\n": true, "podman version 6.1.4": true, "podman version 10.0.0": true,
		"podman version 4.9.0": false, "podman version bad": false, "docker version 27.0.1": false, "": false, "podman version 5": false,
	} {
		if err := CheckVersion(text, "", 0); (err == nil) != want {
			t.Errorf("%q: %v", text, err)
		}
	}
	engine := func(version, api, remote string) string {
		return `{"version":{"Version":` + version + `,"APIVersion":` + api + `},"host":{"serviceIsRemote":` + remote + `}}`
	}
	for text, want := range map[string]bool{
		engine(`"5.6.2"`, `"5.6.2"`, `false`):                  true,
		engine(`"5.6.2"`, `"5.6.2"`, `true`):                   true,
		engine(`"4.9.0"`, `"5.6.2"`, `false`):                  false,
		engine(`"bad"`, `"5.6.2"`, `false`):                    false,
		engine(`"5.6.2"`, `"0.1.0"`, `false`):                  true,
		engine(`"5.6.2"`, `"bad"`, `false`):                    false,
		engine(`"5.6.2"`, `"5.6.2"`, `"no"`):                   false,
		engine(`5.6`, `"5.6.2"`, `false`):                      false,
		`{}`:                                                   false,
		`{"version":{"Version":"5.6.2"}}`:                      false,
		`{"version":{"Version":"5.6.2","APIVersion":"5.6.2"}}`: false,
		``:        false,
		`[]`:      false,
		`null`:    false,
		`{} junk`: false,
	} {
		if err := CheckEngine(text); (err == nil) != want {
			t.Errorf("%s: %v", text, err)
		}
	}
}

func container(id, image, created, status string) string {
	return `[{"Id":` + id + `,"Image":` + image + `,"Created":` + created + `,"State":{"Status":` + status + `}}]`
}

func TestAContainerNamesTheImageItUses(t *testing.T) {
	image := `"sha256:` + hexA + `"`
	for _, status := range []string{"created", "initialized", "running", "stopped", "paused", "exited", "removing", "stopping"} {
		got, err := ReadContainer("def", container(`"def"`, image, `"`+old+`"`, `"`+status+`"`))
		if err != nil || got.Image != hexA {
			t.Errorf("%s: %+v, %v", status, got, err)
		}
		if want := status == "created" || status == "stopped" || status == "exited"; (len(rules.Removable([]Container{got})) == 1) != want {
			t.Errorf("%s: may be removed: %v", status, !want)
		}
	}
	for name, text := range map[string]string{
		"another container": container(`"wrong"`, image, `"`+old+`"`, `"exited"`),
		"no image":          container(`"def"`, `null`, `"`+old+`"`, `"exited"`),
		"half an image":     container(`"def"`, `"abc"`, `"`+old+`"`, `"exited"`),
		"no time":           container(`"def"`, image, `null`, `"exited"`),
		"a number as time":  container(`"def"`, image, `0`, `"exited"`),
		"an unknown state":  container(`"def"`, image, `"`+old+`"`, `"resting"`),
		"no state":          `[{"Id":"def","Image":` + image + `,"Created":"` + old + `","State":{}}]`,
		"no list":           `{"Id":"def"}`,
		"two containers":    `[{"Id":"def"},{"Id":"def"}]`,
		"none":              `[]`,
		"nothing":           ``,
	} {
		if got, err := ReadContainer("def", text); err == nil {
			t.Errorf("%s: read as %+v", name, got)
		}
	}
}

func TestAContainerGoesOnlyWhenItIsOlderThanTheRetention(t *testing.T) {
	for created, want := range map[string]bool{
		"2029-12-31T21:59:59Z":                true,
		"2029-12-31T21:59:59.999999999Z":      true,
		"2029-12-31T22:00:00Z":                false,
		"2030-01-01T06:59:59+09:00":           true,
		"2030-01-01T07:00:00.000000001+09:00": false,
		"invalid":                             false,
		"":                                    false,
		"2020-01-01":                          false,
	} {
		got, err := ReadContainer("def", container(`"def"`, `"`+hexA+`"`, `"`+created+`"`, `"exited"`))
		if err != nil {
			t.Errorf("%q hides which image is in use: %v", created, err)
		}
		if (len(rules.Removable([]Container{got})) == 1) != want {
			t.Errorf("%q: may be removed: %v", created, !want)
		}
	}
}

func TestAnImageIsInUseWhileAnyContainerNamesIt(t *testing.T) {
	containers := []Container{{ID: "a", Image: hexA}, {ID: "b", Image: hexB}}
	if !InUse(containers, hexA) || !InUse(containers, hexB) || InUse(containers[:1], hexB) || InUse(nil, hexA) {
		t.Error("the images in use")
	}
}

func image(id, created, tags string) string {
	return `[{"Id":` + id + `,"Created":` + created + `,"RepoTags":` + tags + `}]`
}

func TestAnImageGoesOnlyWhenEverythingAboutItIsKnown(t *testing.T) {
	id, created, tags := `"sha256:`+hexA+`"`, `"`+old+`"`, `["ordinary:latest"]`
	for name, c := range map[string]struct {
		text string
		want bool
	}{
		"an old image":            {image(id, created, tags), true},
		"without a tag":           {image(id, created, `[]`), true},
		"with a short ID":         {image(`"abc"`, created, tags), false},
		"another image":           {image(`"`+hexB+`"`, created, tags), false},
		"a control sign in ID":    {image(`"`+hexA+`\u0000"`, created, tags), false},
		"a line end in the ID":    {image(`"`+hexA+`\n"`, created, tags), false},
		"at the cutoff":           {image(id, `"2029-12-31T22:00:00Z"`, tags), false},
		"just before the cutoff":  {image(id, `"2029-12-31T21:59:59Z"`, tags), true},
		"with a time of no kind":  {image(id, `"invalid"`, tags), false},
		"without a time":          {image(id, `null`, tags), false},
		"without a list of tags":  {image(id, created, `null`), false},
		"with an empty tag":       {image(id, created, `[null]`), false},
		"with a number as a tag":  {image(id, created, `["ordinary:latest",3]`), false},
		"with a strange tag":      {image(id, created, `["ordinary:latest","a b"]`), false},
		"with an empty name":      {image(id, created, `[""]`), false},
		"with a keep tag":         {image(id, created, `["ordinary:latest","keep/model:latest"]`), false},
		"with a local keep tag":   {image(id, created, `["localhost/keep/model:latest"]`), false},
		"with keep inside a name": {image(id, created, `["registry.example/keep/model:latest"]`), true},
		"not in a list":           {strings.Trim(image(id, created, tags), "[]") + "", false},
		"nothing":                 {``, false},
		"two images":              {strings.TrimSuffix(image(id, created, tags), "]") + "," + strings.TrimPrefix(image(id, created, tags), "["), false},
		"with junk behind it":     {image(id, created, tags) + "x", false},
	} {
		if got, _, _ := rules.MayRemoveImage(hexA, c.text); got != c.want {
			t.Errorf("%s: may be removed: %v", name, got)
		}
	}
	if _, kept, _ := rules.MayRemoveImage(hexA, image(id, created, `["a:b","localhost/keep/model:latest"]`)); kept != "localhost/keep/model:latest" {
		t.Errorf("the tag that keeps it: %q", kept)
	}
	for prefix, tag := range map[string]string{"localhost/keep/": "keep/m:1", "registry.example/archive/": "registry.example/archive/m:1"} {
		r := Rules{Cutoff: rules.Cutoff, KeepTagPrefix: prefix}
		if got, _, _ := r.MayRemoveImage(hexA, image(id, created, `["`+tag+`"]`)); got {
			t.Errorf("the prefix %q does not keep %q", prefix, tag)
		}
	}
	for _, prefix := range []string{"", "localhost/"} {
		r := Rules{Cutoff: rules.Cutoff, KeepTagPrefix: prefix}
		if got, _, _ := r.MayRemoveImage(hexA, image(id, created, tags)); got {
			t.Errorf("the prefix %q starts every tag, so it keeps every image", prefix)
		}
	}
}

// Podman removes an image with more than one name only after the names are
// gone, so the sweep must know which names it saw.
func TestTheNamesOfAnImageComeWithTheAnswer(t *testing.T) {
	id, created := `"sha256:`+hexA+`"`, `"`+old+`"`
	ok, _, names := rules.MayRemoveImage(hexA, image(id, created, `["one:1","two:2"]`))
	if !ok || !slices.Equal(names, []string{"one:1", "two:2"}) {
		t.Errorf("may be removed %v, names %q", ok, names)
	}
	if _, _, names := rules.MayRemoveImage(hexA, image(id, created, `[]`)); len(names) != 0 {
		t.Errorf("an image without a name: %q", names)
	}
	if _, _, names := rules.MayRemoveImage(hexA, image(id, created, `["a:1","keep/m:1"]`)); len(names) != 0 {
		t.Errorf("an image that stays: %q", names)
	}
}

func TestANameThatWasNotSeenBelongsToSomebodyElse(t *testing.T) {
	for name, c := range map[string]struct {
		seen, carried []string
		want          string
	}{
		"the same names":     {[]string{"a:1", "b:2"}, []string{"a:1", "b:2"}, ""},
		"one name went":      {[]string{"a:1", "b:2"}, []string{"a:1"}, ""},
		"no name is left":    {[]string{"a:1"}, nil, ""},
		"a keep name came":   {[]string{"a:1"}, []string{"a:1", "keep/m:1"}, "keep/m:1"},
		"nothing was seen":   {nil, []string{"a:1"}, "a:1"},
		"the first one came": {[]string{"b:2"}, []string{"a:1", "b:2"}, "a:1"},
	} {
		if got := AddedName(c.seen, c.carried); got != c.want {
			t.Errorf("%s: %q", name, got)
		}
	}
}

func TestTheLastNameOfAnImageIsPartedFromTheOthers(t *testing.T) {
	for name, c := range map[string]struct{ names, others, last []string }{
		"no name":     {nil, nil, nil},
		"one name":    {[]string{"a:1"}, nil, []string{"a:1"}},
		"two names":   {[]string{"a:1", "b:2"}, []string{"a:1"}, []string{"b:2"}},
		"three names": {[]string{"a:1", "b:2", "c:3"}, []string{"a:1", "b:2"}, []string{"c:3"}},
	} {
		if others, last := LastNameApart(c.names); !slices.Equal(others, c.others) || !slices.Equal(last, c.last) {
			t.Errorf("%s: %q and %q", name, others, last)
		}
	}
}

func TestTheReasonOfPodmanIsOneBoundedLine(t *testing.T) {
	for name, c := range map[string]struct{ complaint, want string }{
		"one line":     {"Error: it is in use\n", "Error: it is in use"},
		"two lines":    {"Error: it is in use\ntime=\"...\" level=error\n", "Error: it is in use"},
		"empty":        {"", ""},
		"only spaces":  {"  \n ", ""},
		"a long line":  {strings.Repeat("x", 300), strings.Repeat("x", 200) + "..."},
		"at the bound": {strings.Repeat("x", 200), strings.Repeat("x", 200)},
	} {
		if got := Reason(c.complaint); got != c.want {
			t.Errorf("%s: %q", name, got)
		}
	}
	// Letters, not bytes: a cut in the middle of one would print as a question mark.
	if got := Reason(strings.Repeat("あ", 300)); got != strings.Repeat("あ", 200)+"..." {
		t.Errorf("a long line of letters: %q", got)
	}
}
