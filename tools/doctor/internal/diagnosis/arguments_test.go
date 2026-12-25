package diagnosis

import "testing"

func TestTheCommandLineSaysWhatDoctorDoes(t *testing.T) {
	t.Parallel()
	cases := []struct {
		args []string
		want Request
	}{
		{nil, Request{Root: "."}},
		{[]string{"--source", "tools/doctor", "--root=/home/x"}, Request{Source: "tools/doctor", Root: "/home/x"}},
		{[]string{"--source=", "--root", "/x"}, Request{Root: "/x"}},
		{[]string{"--only", "ai-tools"}, Request{Action: AiTools, Root: "."}},
		{[]string{"--only=ai-tools", "--root", "/x"}, Request{Action: AiTools, Root: "/x"}},
		{[]string{"npm-rogue", "--prune"}, Request{Action: NpmRogue, Root: "."}},
		{[]string{"python-retired", "--prune"}, Request{Action: PythonRetired, Root: "."}},
		{[]string{"git-bash", "--to-set"}, Request{Action: GitBash, Root: "."}},
		{[]string{"--help"}, Request{Action: Help}},
		{[]string{"--root", "/x", "-h"}, Request{Action: Help}},
	}
	for _, c := range cases {
		if got, err := ParseArguments(c.args); err != nil || got != c.want {
			t.Errorf("ParseArguments(%q) = %+v, %v; want %+v", c.args, got, err, c.want)
		}
	}
}

func TestWhatDoctorDoesNotKnowIsRefused(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{
		{"--summary"},
		{"--source"},
		{"--root", "/x", "--root"},
		{"doctor"},
		{"--help=x"},
		{"--only"},
		{"--only", "ai-tool"},
		{"--only="},
		{"--only", "help"},
		{"npm-rogue"},
		{"--prune"},
		{"mise-config", "--prune"},
		{"npm-rogue", "--prune", "x"},
		{"npm-rogue", "--force"},
		{"npm-rogue", "--to-set"},
		{"git-bash"},
		{"git-bash", "--prune"},
		{"--only", "git-bash"},
		{"npm-rogue --prune x"},
		{"x", "npm-rogue", "--prune"},
	} {
		if got, err := ParseArguments(args); err == nil || got != (Request{}) {
			t.Errorf("ParseArguments(%q) = %+v, %v; want only an error", args, got, err)
		}
	}
}
