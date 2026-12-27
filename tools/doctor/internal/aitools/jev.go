package aitools

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/goccy/go-json"

	"github.com/hironow/dotfiles/tools/doctor/internal/machine"
	"github.com/hironow/dotfiles/tools/doctor/internal/report"
)

const (
	// JevSource is what it is built from.
	JevSource   = "tools/jev"
	buildJev    = "just jev-build"
	jevRunbook  = "docs/runbook/jev-launchers.md"
	environment = "environment"
)

// Jev is the built jev, below the checkout.
func Jev(host machine.Host) string {
	const program = "output/jev/jev"
	if host.OS == machine.Windows {
		return program + ".exe"
	}
	return program
}

// jevFacts is the part of `jev facts --json` that these checks read. It never
// has the key itself.
type jevFacts struct {
	// Current says that jev was built from the source in this checkout.
	Current bool `json:"build_current"`
	// KeySource is "environment", or the name of a key file below the home.
	KeySource string `json:"key_source"`
	// KeyPrivate says that only the owner may read that file, and KeyLine
	// that the source has the key.
	KeyPrivate bool `json:"key_private"`
	KeyLine    bool `json:"key_line"`
	// ProxyPort is the port of the proxy that was started last, or 0.
	ProxyPort     int      `json:"proxy_port"`
	ProxyReady    bool     `json:"proxy_ready"`
	ProxyAnswered bool     `json:"proxy_answered"`
	ProxyKeys     []string `json:"proxy_keys"`
	ProxyCommand  []string `json:"proxy_command"`
}

func readJev(answer machine.Answer) (jevFacts, error) {
	if !answer.Found {
		return jevFacts{}, errors.New("output/jev/ holds no jev")
	}
	if !answer.Worked() {
		return jevFacts{}, errors.New("output/jev/ holds a jev that gives no answer (" + answer.Failure() + ")")
	}
	var facts jevFacts
	if err := json.Unmarshal([]byte(answer.Stdout), &facts); err != nil {
		return jevFacts{}, errors.New("output/jev/ holds a jev whose answer cannot be read")
	}
	return facts, nil
}

// jev is what only the built jev can say. Without its answer nothing is
// claimed about the key or the proxy: "no key" would send the owner looking
// for a key that is there (ADR-0066).
func (f Facts) jev() []machine.Finding {
	const name = "jev-build"
	facts, err := readJev(f.Jev)
	if err != nil {
		return one(report.Warn, name, err.Error()+": run "+buildJev+". Until then j-cc / j-pi start without "+
			"Jev's routing, and jev-key, headroom-cli and headroom-proxy are not checked")
	}
	build := one(report.OK, name, "built from this checkout")
	if !facts.Current {
		build = one(report.Warn, name, "output/jev/ is older than this checkout, so j-cc, j-pi and the worker hook run old code: "+buildJev)
	}
	return slices.Concat(build, f.headroomCli(facts), facts.proxy(), facts.key(f.Host))
}

// headroomCli looks for the flags with which jev starts the proxy.
func (f Facts) headroomCli(facts jevFacts) []machine.Finding {
	const name = "headroom-cli"
	if len(f.Headroom.Paths) == 0 {
		return nil
	}
	if !f.HeadroomProxyHelp.Worked() {
		return one(report.Warn, name, "cannot read `headroom proxy --help`")
	}
	flags := slices.DeleteFunc(slices.Clone(facts.ProxyCommand), func(word string) bool { return !strings.HasPrefix(word, "--") })
	missing := slices.DeleteFunc(slices.Clone(flags), func(flag string) bool { return strings.Contains(f.HeadroomProxyHelp.Stdout, flag) })
	if len(missing) > 0 {
		return one(report.Warn, name, "`headroom proxy --help` lacks "+strings.Join(missing, ", ")+
			": update tools/jev/internal/proxy, or j-cc goes direct")
	}
	return one(report.OK, name, "headroom proxy takes "+strings.Join(flags, ", "))
}

func (j jevFacts) proxy() []machine.Finding {
	const name = "headroom-proxy"
	where := fmt.Sprintf("127.0.0.1:%d", j.ProxyPort)
	switch {
	case j.ProxyPort == 0:
		return one(report.OK, name, "not running; JEV_HEADROOM=on j-cc starts one")
	case j.ProxyReady:
		return one(report.OK, name, where+" running")
	case !j.ProxyAnswered:
		return one(report.OK, name, where+" recorded but not answering (JEV_HEADROOM=on j-cc starts a new one)")
	}
	return one(report.Warn, name, where+" answers /health with keys "+strings.Join(j.ProxyKeys, ", ")+
		", not the shape j-cc expects: it would wait for it, then go direct")
}

func (j jevFacts) key(host machine.Host) []machine.Finding {
	const name = "jev-key"
	shown := "~/" + j.KeySource
	if j.KeySource == environment {
		shown = "the environment"
	}
	private := "chmod 600"
	if host.OS == machine.Windows {
		private = "icacls: no entry for other accounts"
	}
	switch {
	case j.KeySource == "":
		return one(report.Warn, name, "none: j-cc / j-pi start without Jev's routing ("+jevRunbook+")")
	case j.KeySource != environment && !j.KeyPrivate:
		return one(report.Warn, name, shown+" is readable by others, so Jev ignores it ("+private+")")
	case !j.KeyLine:
		return one(report.Warn, name, shown+" has no TYPESAFE_API_KEY= line ("+jevRunbook+")")
	case j.KeySource == ".env":
		return one(report.Warn, name, "in ~/.env, the old place: move it to ~/.config/jev/env, which Codex's Windows sandbox does not read ("+jevRunbook+")")
	}
	return one(report.OK, name, "from "+shown)
}
