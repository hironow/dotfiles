package keyfile_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/jev/internal/keyfile"
)

func TestTheKeyInTheEnvironment(t *testing.T) {
	for name, c := range map[string]struct {
		environ map[string]string
		want    string
		found   bool
	}{
		"none":            {map[string]string{"PATH": "p"}, "", false},
		"an empty one":    {map[string]string{"TYPESAFE_API_KEY": ""}, "", false},
		"the usual name":  {map[string]string{"TYPESAFE_API_KEY": "a"}, "a", true},
		"the second name": {map[string]string{"TYPESAFE_AI_API_KEY": "b"}, "b", true},
		"both":            {map[string]string{"TYPESAFE_API_KEY": "a", "TYPESAFE_AI_API_KEY": "b"}, "a", true},
	} {
		t.Run(name, func(t *testing.T) {
			if key, found := keyfile.InEnvironment(c.environ); key != c.want || found != c.found {
				t.Errorf("InEnvironment = %q, %v, want %q, %v", key, found, c.want, c.found)
			}
		})
	}
}

func TestTheKeyFilesAreUnderTheHomeDirectory(t *testing.T) {
	if got := keyfile.Files("/home/owner"); !slices.Equal(got, []string{".config/jev/env", ".env"}) {
		t.Errorf("Files = %q", got)
	}
	if got := keyfile.Files(""); len(got) != 0 {
		t.Errorf("without a home directory %q would be read", got)
	}
}

func TestAKeyFileOthersCanReadIsRefused(t *testing.T) {
	if why, refused := keyfile.Refusal(".env", true, "linux"); refused || why != "" {
		t.Errorf("a private file was refused: %q", why)
	}
	for platform, want := range map[string]string{
		"linux":   "mode 0600",
		"darwin":  "mode 0600",
		"windows": "icacls ~/.env",
	} {
		why, refused := keyfile.Refusal(".env", false, platform)
		if !refused || !strings.Contains(why, want) || !strings.Contains(why, "~/.env must be owned by you") {
			t.Errorf("on %s: %q, %v, want it to say %q", platform, why, refused, want)
		}
	}
}

func TestWhatAPrivateKeyFileIsReportedAs(t *testing.T) {
	want := keyfile.Source{From: ".env", Private: true, Readable: true, HasLine: true}
	if got := keyfile.InFile(".env", "a"); got != want {
		t.Errorf("InFile = %+v, want %+v", got, want)
	}
	if keyfile.InFile(".env", "").HasLine {
		t.Error("a file without a key was reported as setting one")
	}
}
