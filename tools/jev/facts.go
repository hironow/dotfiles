package main

import (
	"cmp"
	"fmt"

	json "github.com/goccy/go-json"

	"github.com/hironow/dotfiles/tools/jev/internal/proxy"
)

// Facts is what the doctor needs to judge this machine's Jev setup. It holds
// no key: only where one came from and whether its file is safe to use.
type Facts struct {
	// BuildCurrent says whether this binary was built from the source the
	// doctor stands in.
	BuildCurrent bool `json:"build_current"`
	// KeySource is "environment", the key file as a path under the home
	// directory, or empty for none.
	KeySource string `json:"key_source"`
	// KeyPrivate says whether only the user may read and rewrite that file.
	KeyPrivate bool `json:"key_private"`
	// KeyReadable says whether the permissions could be read at all.
	KeyReadable bool `json:"key_readable"`
	// KeyLine says whether the file sets TYPESAFE_API_KEY.
	KeyLine bool `json:"key_line"`
	// ProxyPort is the port the record points at, or 0.
	ProxyPort int `json:"proxy_port"`
	// ProxyReady says whether a headroom proxy answered there.
	ProxyReady bool `json:"proxy_ready"`
	// ProxyAnswered says whether anything at all answered /health there, and
	// ProxyKeys are the fields it answered with.
	ProxyAnswered bool     `json:"proxy_answered"`
	ProxyKeys     []string `json:"proxy_keys"`
	// ProxyCommand is how a proxy would be started, for the doctor to show.
	ProxyCommand []string `json:"proxy_command"`
	// HeadroomFound says whether headroom is installed.
	HeadroomFound bool `json:"headroom_found"`
	// ExtensionReady says whether the key may be handed to the Pi extension.
	ExtensionReady bool `json:"extension_ready"`
	// CodexAgentsReady says whether this checkout's Codex agents are in place.
	CodexAgentsReady bool `json:"codex_agents_ready"`
	// StatePath is where the proxy record lives.
	StatePath string `json:"state_path"`
}

// runFacts prints what the doctor asks for. The judgements stay with the
// doctor, so the same rule is never written twice.
func (w World) runFacts(source string) int {
	_, key := w.jevKey()
	exe, found := w.Host.Look("headroom")
	port := w.recordedProxy().Port
	health := w.Proxy.Health(port)
	facts := Facts{
		BuildCurrent:     sourceMatches(source),
		KeySource:        key.From,
		KeyPrivate:       key.Private,
		KeyReadable:      key.Readable,
		KeyLine:          key.HasLine,
		ProxyPort:        port,
		ProxyReady:       health.IsHeadroom(),
		ProxyAnswered:    health.Answered,
		ProxyKeys:        health.Keys,
		HeadroomFound:    found,
		ExtensionReady:   w.extensionReady(),
		CodexAgentsReady: w.codexAgentsReady(),
		StatePath:        w.proxyFile(proxy.RecordFile),
		// The flags are a contract the doctor checks against `headroom proxy
		// --help`, so they are reported even when headroom is not installed.
		ProxyCommand: proxy.Command(cmp.Or(exe, "headroom"), port),
	}
	written, err := json.Marshal(facts)
	if err != nil {
		fmt.Fprintf(w.Err, "jev facts: %v\n", err)
		return 1
	}
	fmt.Fprintln(w.Out, string(written))
	return 0
}
