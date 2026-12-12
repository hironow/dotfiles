package rules

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

const (
	telemetryDir     = "telemetry"
	telCompose       = telemetryDir + "/compose.yaml"
	pyprojectPath    = "pyproject.toml"
	markdownlintPath = ".markdownlint-cli2.yaml"
	precommitPath    = ".pre-commit-config.yaml"
)

func newLgtmImage() *regexp.Regexp { return pyRegexp(`^docker\.io/grafana/otel-lgtm:\d+\.\d+\.\d+$`) }

func newLoopbackPort() *regexp.Regexp { return pyRegexp(`^127\.0\.0\.1:(\d+):(\d+)$`) }

func newSeconds() *regexp.Regexp { return pyRegexp(`^\d+s$`) }

// telemetryTrackedFiles is ADR 0072's complete inventory. It also samples
// the file kinds that a root lint exclusion must not leave out.
func newTelemetryTrackedFiles() []string {
	return []string{"telemetry/.gitignore", "telemetry/README.md", telCompose}
}

func telemetryTrackedInventory() Rule {
	telemetryTrackedFiles := newTelemetryTrackedFiles()

	const id = "telemetry-tracked-inventory"
	return Rule{
		ID:     id,
		Why:    "telemetry tracks only the upstream Compose setup, README, and env ignore file (ADR 0072 D2)",
		Inputs: []Input{{Path: telemetryDir, Format: TrackedPaths, Glob: true}},
		check: func(in Inputs) []Finding {
			entries, _ := in[telemetryDir].([]string)
			tracked := slices.Sorted(slices.Values(entries))
			if !slices.Equal(tracked, telemetryTrackedFiles) {
				r := &report{rule: id, path: telemetryDir}
				r.add("Git index must contain exactly %q, found %q", telemetryTrackedFiles, tracked)
				return r.out
			}
			return nil
		},
	}
}

// excludeRegexp compiles a prek exclude, a Python regexp that prek searches
// each path with, as RE2. With the x flag, it first drops what Python's
// verbose mode ignores.
func excludeRegexp(pattern string) (*regexp.Regexp, error) {
	// leadingFlags is the inline flags at the start of a Python regexp.
	leadingFlags := regexp.MustCompile(`^\(\?([a-zA-Z]+)\)`)

	if m := leadingFlags.FindStringSubmatch(pattern); m != nil && strings.Contains(m[1], "x") {
		pattern = stripVerbose(pattern[len(m[0]):])
		if rest := strings.ReplaceAll(m[1], "x", ""); rest != "" {
			pattern = "(?" + rest + ")" + pattern
		}
	}
	return regexp.Compile(pattern)
}

// stripVerbose drops what Python's re.VERBOSE ignores: whitespace, and a #
// comment to the end of its line, outside a character class and unescaped.
// An escaped whitespace character stays, without its backslash.
func stripVerbose(p string) string {
	var b strings.Builder
	inClass, escaped, comment := false, false, false
	for _, c := range p {
		switch {
		case comment:
			comment = c != '\n'
			continue
		case escaped:
			escaped = false
			if !unicode.IsSpace(c) {
				b.WriteRune('\\')
			}
		case c == '\\':
			escaped = true
			continue
		case inClass:
			inClass = c != ']'
		case c == '[':
			inClass = true
		case c == '#':
			comment = true
			continue
		case unicode.IsSpace(c):
			continue
		}
		b.WriteRune(c)
	}
	return b.String()
}

// telemetryStack: telemetry is one upstream grafana/otel-lgtm container with
// no config of ours (ADR 0072), on loopback, on the shared network that
// tests.utils.isolation rewrites per run.
func telemetryStack() Rule {
	lgtmImage := newLgtmImage()

	loopbackPort := newLoopbackPort()

	seconds := newSeconds()

	// lgtmPorts is every port of the otel-lgtm image, sorted.
	lgtmPorts := []string{"3000", "3200", "4040", "4317", "4318", "9090"}
	const id = "telemetry-one-pinned-lgtm"
	return Rule{
		ID:     id,
		Why:    "telemetry is one pinned upstream otel-lgtm container on loopback with no config of ours (ADR 0072)",
		Inputs: []Input{{Path: telCompose, Format: YAML}},
		check: func(in Inputs) []Finding {
			r := &report{rule: id, path: telCompose}
			compose := in[telCompose]
			for _, name := range slices.Sorted(maps.Keys(services(compose))) {
				if name != "lgtm" {
					r.add("telemetry runs only lgtm; remove the service %q", name)
				}
			}
			lgtm, ok := table(compose, "services", "lgtm")
			if !ok {
				r.add("telemetry/compose.yaml has no lgtm service")
				return r.out
			}
			if image, _ := str(lgtm, "image"); !lgtmImage.MatchString(image) {
				r.add("pin the lgtm image to a released version with the full registry name, not %q", image)
			}
			// Podman may drop an image's HEALTHCHECK; the isolated run waits on health.
			if !slices.Equal(strs(lgtm, "healthcheck", "test"), []string{"CMD", "/otel-lgtm/docker/healthcheck.sh"}) {
				r.add("the lgtm healthcheck must run the upstream /otel-lgtm/docker/healthcheck.sh")
			}
			if interval, _ := str(lgtm, "healthcheck", "interval"); !seconds.MatchString(interval) {
				r.add("the lgtm healthcheck needs an interval in seconds, not %q", interval)
			}
			var published []string
			for _, p := range strs(lgtm, "ports") {
				m := loopbackPort.FindStringSubmatch(p)
				switch {
				case m == nil:
					r.add("publish lgtm on 127.0.0.1 only, as host:container: %s", p)
				case m[1] != m[2]:
					r.add("keep lgtm's port number on the host: %s", p)
				default:
					published = append(published, m[1])
				}
			}
			slices.Sort(published)
			if !slices.Equal(published, lgtmPorts) {
				r.add("publish exactly the lgtm ports %v, not %v", lgtmPorts, published)
			}
			if !slices.Equal(strs(lgtm, "volumes"), []string{"lgtm-data:/data"}) {
				r.add("lgtm mounts only lgtm-data:/data: no bind mounts, dotfiles keeps no config for the stack")
			}
			volumes, _ := table(compose, "volumes")
			if names := slices.Sorted(maps.Keys(volumes)); !slices.Equal(names, []string{"lgtm-data"}) {
				r.add("the only named volume is lgtm-data, not %v", names)
			}
			if !sharedNetwork(compose) {
				r.add("networks must be only default: {name: shared-otel-net, external: true}")
			}
			return r.out
		},
	}
}

func sharedNetwork(compose any) bool {
	networks, _ := table(compose, "networks")
	def, ok := table(networks, "default")
	return ok && len(networks) == 1 && len(def) == 2 &&
		def["name"] == "shared-otel-net" && def["external"] == true
}

// directories is every directory an update entry watches.
func directories(entry map[string]any) []string {
	out := strs(entry, "directories")
	if dir, ok := str(entry, "directory"); ok {
		out = append(out, dir)
	}
	return out
}

// telemetryDependabot: Dependabot bumps the lgtm tag after the 7-day cooldown.
func telemetryDependabot() Rule {
	const id = "telemetry-dependabot-bumps-lgtm"
	return Rule{
		ID:     id,
		Why:    "one docker-compose Dependabot entry bumps the lgtm tag in telemetry/ after the 7-day cooldown",
		Inputs: []Input{{Path: dependabotPath, Format: YAML}},
		check: func(in Inputs) []Finding {
			r := &report{rule: id, path: dependabotPath}
			var compose []map[string]any
			for _, entry := range tables(in[dependabotPath], "updates") {
				if eco, _ := str(entry, "package-ecosystem"); eco == "docker-compose" {
					compose = append(compose, entry)
				}
				if slices.Contains(directories(entry), "/telemetry/examples") {
					r.add("no entry watches /telemetry/examples")
				}
			}
			if len(compose) != 1 {
				r.add("keep exactly one docker-compose entry, not %d", len(compose))
				return r.out
			}
			if dir, _ := str(compose[0], "directory"); dir != "/telemetry" {
				r.add("the docker-compose entry watches /telemetry, not %q", dir)
			}
			if days, _ := at(compose[0], "cooldown", "default-days"); fmt.Sprint(days) != "7" {
				r.add("the docker-compose entry waits 7 days (cooldown.default-days), not %v", days)
			}
			return r.out
		},
	}
}

func telemetryPath(p string) bool {
	return p == "telemetry" || strings.HasPrefix(p, "telemetry/")
}

// rootLintCoversTelemetry: the root lint runs over telemetry/ too; no tool's
// exclude list leaves it out.
func rootLintCoversTelemetry() Rule {
	telemetryTrackedFiles := newTelemetryTrackedFiles()

	const id = "root-lint-covers-telemetry"
	return Rule{
		ID:  id,
		Why: "telemetry/ is first-party, so the root lint and format tools cover it",
		Inputs: []Input{
			{Path: justfilePath, Format: Text},
			{Path: pyprojectPath, Format: TOML},
			{Path: markdownlintPath, Format: YAML},
			{Path: precommitPath, Format: YAML},
		},
		check: func(in Inputs) []Finding {
			r := &report{rule: id}
			if text, _ := in[justfilePath].(string); strings.Contains(text, "':!telemetry'") {
				r.addAt(justfilePath, "a file list leaves telemetry out with ':!telemetry'")
			}
			if slices.ContainsFunc(strs(in[pyprojectPath], "tool", "ruff", "extend-exclude"), telemetryPath) {
				r.addAt(pyprojectPath, "[tool.ruff] extend-exclude leaves telemetry out")
			}
			if slices.ContainsFunc(strs(in[markdownlintPath], "ignores"), telemetryPath) {
				r.addAt(markdownlintPath, "ignores leaves telemetry out")
			}
			checkExclude := func(where, exclude string) {
				re, err := excludeRegexp(exclude)
				if err != nil {
					r.addAt(precommitPath, "cannot read %s as an RE2 regexp (%v); write it so that this rule can check it", where, err)
					return
				}
				if slices.ContainsFunc(telemetryTrackedFiles, re.MatchString) {
					r.addAt(precommitPath, "%s leaves telemetry/ out", where)
				}
			}
			if exclude, ok := str(in[precommitPath], "exclude"); ok {
				checkExclude("the exclude", exclude)
			}
			for _, repo := range tables(in[precommitPath], "repos") {
				for _, hook := range tables(repo, "hooks") {
					if exclude, ok := str(hook, "exclude"); ok {
						hookID, _ := str(hook, "id")
						checkExclude("the exclude of hook "+hookID, exclude)
					}
				}
			}
			return r.out
		},
	}
}
