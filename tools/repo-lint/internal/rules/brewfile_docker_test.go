package rules

import (
	"strings"
	"testing"
)

const doctorDockerFixture = `func dockerPackages() []string {
	return []string{
		"docker", "docker-buildx", "docker-compose", "docker-credential-helper",
		"docker-desktop", "orbstack",
	}
}
`

const brewfileFixture = `tap "homebrew/bundle"
brew "podman"
cask "ghostty"
`

func brewfileBase() Inputs {
	return Inputs{doctorDockerList: doctorDockerFixture, macBrewfile: brewfileFixture}
}

func TestBrewfileDockerFree(t *testing.T) {
	runCases(t, brewfileDockerFree(), brewfileBase, []ruleCase{
		{"a Docker cask", edit(macBrewfile, "cask \"ghostty\"", "cask \"docker\""), "disallowed Docker package docker"},
		{"no podman", edit(macBrewfile, "brew \"podman\"", "brew \"gh\""), "podman"},
		{
			"the doctor forbids another set",
			edit(doctorDockerList, `"orbstack",`, `"colima",`),
			"forbid the same packages",
		},
		{
			"the doctor's list is gone",
			edit(doctorDockerList, "func dockerPackages()", "func other()"),
			"lost its Docker package list",
		},
	})
}

func TestTheStandaloneDockerFormulaStaysAllowed(t *testing.T) {
	in := brewfileBase()
	in[macBrewfile] = brewfileFixture + "brew \"docker\"\n"
	if found := brewfileDockerFree().Check(in); len(found) != 0 {
		t.Errorf("the docker client formula was rejected: %v", found)
	}
}

func TestBrewfileJQUsesPythonRegex(t *testing.T) {
	for _, c := range []struct {
		text  string
		fails bool
	}{
		{"brew \"podman\"", false},
		{"# brew 'jq'", false},
		{"  brew('jq')", true},
		{"\u2003brew\n(\u001c\"jq'", true},
		{"brew 'jq-extra'", false},
	} {
		in := Inputs{doctorDockerList: doctorDockerFixture, macBrewfile: brewfileFixture + "\n" + c.text}
		found := false
		for _, f := range brewfileDockerFree().Check(in) {
			found = found || strings.Contains(f.Message, "test_mac_homebrew_restore_does_not_reinstall_mise_jq")
		}
		if found != c.fails {
			t.Errorf("%q: found %v", c.text, found)
		}
	}
}
