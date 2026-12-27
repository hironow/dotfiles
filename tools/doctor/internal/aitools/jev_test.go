package aitools_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/doctor/internal/aitools"
	"github.com/hironow/dotfiles/tools/doctor/internal/machine"
)

// jevSays changes parts of the complete answer of jev.
func jevSays(pairs ...string) func(*aitools.Facts) {
	return func(f *aitools.Facts) { f.Jev = said(strings.NewReplacer(pairs...).Replace(jevAnswer)) }
}

func TestTheJevKeyIsJudgedWithoutShowingIt(t *testing.T) {
	const source = `"key_source": ".config/jev/env"`
	const runbook = "docs/runbook/jev-launchers.md"
	wantChanges(t, map[string]change{
		"the environment":    {jevSays(source, `"key_source": "environment"`, `"key_private": true`, `"key_private": false`), "OK   jev-key - from the environment"},
		"none":               {jevSays(source, `"key_source": ""`), "WARN jev-key - none: j-cc / j-pi start without Jev's routing (" + runbook + ")"},
		"others can read it": {jevSays(`"key_private": true`, `"key_private": false`), "WARN jev-key - ~/.config/jev/env is readable by others, so Jev ignores it (chmod 600)"},
		"no line with it":    {jevSays(`"key_line": true`, `"key_line": false`), "WARN jev-key - ~/.config/jev/env has no TYPESAFE_API_KEY= line (" + runbook + ")"},
		"an environment without it": {
			jevSays(source, `"key_source": "environment"`, `"key_line": true`, `"key_line": false`),
			"WARN jev-key - the environment has no TYPESAFE_API_KEY= line (" + runbook + ")",
		},
		"the old place": {
			jevSays(source, `"key_source": ".env"`),
			"WARN jev-key - in ~/.env, the old place: move it to ~/.config/jev/env, which Codex's Windows sandbox does not read (" + runbook + ")",
		},
	})
	facts := complete()
	facts.Host.OS = machine.Windows
	jevSays(`"key_private": true`, `"key_private": false`)(&facts)
	if got := shown(aitools.Report(facts)); !slices.Contains(got, "WARN jev-key - ~/.config/jev/env is readable by others, so Jev ignores it (icacls: no entry for other accounts)") {
		t.Errorf("on Windows it says %q", got)
	}
}

func TestWithoutAnAnswerOfJevNothingIsClaimed(t *testing.T) {
	const rest = ": run just jev-build. Until then j-cc / j-pi start without Jev's routing, and jev-key, headroom-cli and headroom-proxy are not checked"
	for problem, answer := range map[string]machine.Answer{
		"output/jev/ holds no jev": {ExitCode: 127, Stderr: "not found"},
		"output/jev/ holds a jev that gives no answer (exit 2: usage: jev facts --json)": {Found: true, ExitCode: 2, Stderr: "usage: jev facts --json\nmore"},
		"output/jev/ holds a jev whose answer cannot be read":                            said("hello"),
	} {
		facts := complete()
		facts.Jev = answer
		got := shown(aitools.Report(facts))
		if last := got[len(got)-1]; last != "WARN jev-build - "+problem+rest {
			t.Errorf("it says %s", last)
		}
		for _, finding := range aitools.Report(facts) {
			if slices.Contains([]string{"jev-key", "headroom-cli", "headroom-proxy"}, finding.Line.Name) {
				t.Errorf("%s: it claims %s", problem, finding.Line)
			}
		}
	}
}

func TestAnOldJevStillAnswers(t *testing.T) {
	wantChanges(t, map[string]change{
		"an old build": {
			jevSays(`"build_current": true`, `"build_current": false`),
			"WARN jev-build - output/jev/ is older than this checkout, so j-cc, j-pi and the worker hook run old code: just jev-build",
		},
	})
}

func TestTheProxyIsAProblemOnlyInANewShape(t *testing.T) {
	proxy := func(facts string) func(*aitools.Facts) {
		return jevSays(`"build_current": true`, `"build_current": true, "proxy_port": 4321, `+facts)
	}
	wantChanges(t, map[string]change{
		"it runs":    {proxy(`"proxy_ready": true, "proxy_answered": true, "proxy_keys": ["ready", "service"]`), "OK   headroom-proxy - 127.0.0.1:4321 running"},
		"it is gone": {proxy(`"proxy_ready": false`), "OK   headroom-proxy - 127.0.0.1:4321 recorded but not answering (JEV_HEADROOM=on j-cc starts a new one)"},
		"another shape": {
			proxy(`"proxy_answered": true, "proxy_keys": ["status", "up"]`),
			"WARN headroom-proxy - 127.0.0.1:4321 answers /health with keys status, up, not the shape j-cc expects: it would wait for it, then go direct",
		},
		"no such flag": {
			func(f *aitools.Facts) {
				f.HeadroomProxyHelp = said(strings.ReplaceAll(proxyHelp, "--port INTEGER", "--listen ADDR"))
			},
			"WARN headroom-cli - `headroom proxy --help` lacks --port: update tools/jev/internal/proxy, or j-cc goes direct",
		},
		"no help": {func(f *aitools.Facts) { f.HeadroomProxyHelp = failed("no") }, "WARN headroom-cli - cannot read `headroom proxy --help`"},
	})
}
