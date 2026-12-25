package rules

import (
	"fmt"
	"regexp"
	"slices"
)

// doctorDockerList is where the doctor keeps the Homebrew packages it warns
// about. The Brewfile policy and the doctor must forbid the same names, or a
// machine passes one gate and fails the other.
const (
	doctorDockerList = "tools/doctor/internal/machine/machine.go"
	macBrewfile      = "dump/macbook/Brewfile"
)

// brewDocker lists blocked Homebrew names, except docker as a formula only:
// the standalone docker formula is a client, not a runtime.
func newBrewDocker() []string {
	return []string{"docker", "docker-buildx", "docker-compose", "docker-credential-helper", "docker-desktop", "orbstack"}
}

// brewfileDockerFree requires Podman and allows only the standalone Docker CLI.
func brewfileDockerFree() Rule {
	return factRule(
		"brewfile-docker-free",
		"the Mac provisions Podman, allows the standalone Docker formula, and forbids other listed Docker packages",
		[]string{doctorDockerList, macBrewfile},
		[]scriptFact{
			fact("the doctor and the Brewfile policy forbid the same packages", doctorNamesTheDockerProviders),
			// tests/unit/test_cli_release_age_policy.py
			fact("test_mac_package_manifest_provisions_podman_without_docker_providers", brewfileHasNoDockerProvider),
			// tests/unit/test_cli_tools_install.py
			fact("test_mac_homebrew_restore_does_not_reinstall_mise_jq", noMatch(macBrewfile, `(?m)^\s*brew\s*(?:\(\s*)?["']jq["']`)),
		},
	)
}

var dockerPackagesLiteral = regexp.MustCompile(`(?s)func dockerPackages\(\) \[\]string \{\s*return \[\]string\{(.*?)\}`)

var goStringLiteral = regexp.MustCompile(`"([^"]+)"`)

func doctorNamesTheDockerProviders(files map[string]string) []string {
	m := dockerPackagesLiteral.FindStringSubmatch(files[doctorDockerList])
	if m == nil {
		return []string{doctorDockerList + " lost its Docker package list (func dockerPackages() []string { return []string{...} })"}
	}
	var got []string
	for _, name := range goStringLiteral.FindAllStringSubmatch(m[1], -1) {
		got = append(got, name[1])
	}
	slices.Sort(got)
	got = slices.Compact(got)
	want := slices.Sorted(slices.Values(newBrewDocker()))
	if !slices.Equal(got, want) {
		return []string{fmt.Sprintf("the doctor's dockerPackages must be %v, not %v", want, got)}
	}
	return nil
}

func brewfileHasNoDockerProvider(files map[string]string) []string {
	brewDocker := newBrewDocker()

	brewfileEntry := regexp.MustCompile(`(?m)^(brew|cask) "([^"]+)"`)

	var packages []string
	for _, m := range brewfileEntry.FindAllStringSubmatch(files[macBrewfile], -1) {
		if m[1] == "brew" && m[2] == "docker" {
			continue
		}
		packages = append(packages, m[2])
	}
	var out []string
	if !slices.Contains(packages, "podman") {
		out = append(out, macBrewfile+" must provision podman")
	}
	for _, p := range brewDocker {
		if slices.Contains(packages, p) {
			out = append(out, macBrewfile+" must not hold the disallowed Docker package "+p)
		}
	}
	return out
}
