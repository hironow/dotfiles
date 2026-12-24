package status

import (
	"strings"
	"testing"
)

func TestTheScopeOfARunnerDecidesWhichListingAnswersForIt(t *testing.T) {
	for url, want := range map[string]string{
		"https://github.com/an-org":        "orgs/an-org/actions/runners",
		"https://github.com/an-org/":       "orgs/an-org/actions/runners",
		"http://github.com/an-org/a-repo":  "repos/an-org/a-repo/actions/runners",
		"https://github.com/an-org/a-repo": "repos/an-org/a-repo/actions/runners",
	} {
		if got := Endpoint(url); got != want {
			t.Errorf("%s: %q", url, got)
		}
	}
}

func TestTheServiceNameFollowsTheScopeAndTheName(t *testing.T) {
	if got, want := Unit("win box", "https://github.com/an-org/a-repo"),
		"actions.runner.an-org-a-repo.win_box.service"; got != want {
		t.Errorf("%q", got)
	}
}

func TestTheServerDecidesWhetherARunnerIsReachable(t *testing.T) {
	local := Local{Name: "win box", URL: "https://github.com/an-org", Up: true, Restart: "just runner-svc-restart"}
	for name, c := range map[string]struct {
		listing []Seen
		up      bool
		level   Level
		want    string
	}{
		"online":         {[]Seen{{"win box", "online", false}}, true, Good, "win box: online"},
		"busy":           {[]Seen{{"win box", "online", true}}, true, Good, "win box: online (busy)"},
		"a lost session": {[]Seen{{"win box", "offline", false}}, true, Broken, "a lost session"},
		"down on both ends": {
			[]Seen{{"win box", "offline", false}},
			false, Note,
			"the leg above already carries the alarm",
		},
		"deleted on the server": {
			[]Seen{{"another box", "online", false}},
			true, Broken,
			"not in the runner list of GitHub",
		},
		"nothing listed": {nil, true, Broken, "not in the runner list of GitHub"},
	} {
		t.Run(name, func(t *testing.T) {
			asked := local
			asked.Up = c.up
			got := asked.Verdict(c.listing)
			if got.Level != c.level || !strings.Contains(got.Text, c.want) {
				t.Errorf("%d %q", got.Level, got.Text)
			}
		})
	}
}

// A name carries spaces, so a part of one would read the state of a runner on
// another machine of the same organization.
func TestOnlyTheWholeNameAnswersForARunner(t *testing.T) {
	local := Local{Name: "win", URL: "https://github.com/an-org", Up: true}
	if got := local.Verdict([]Seen{{"win box", "online", false}}); got.Level != Broken {
		t.Errorf("%d %q", got.Level, got.Text)
	}
}
