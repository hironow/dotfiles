package main

import (
	"fmt"
	"path/filepath"

	json "github.com/goccy/go-json"

	"github.com/hironow/dotfiles/tools/jev/internal/proxy"
)

// Facts is what the doctor needs to judge this machine's Jev setup. It holds
// no key: only where one came from and whether its file is safe to use.
type Facts struct {
	// KeySource is "environment", the path of the key file, or empty for none.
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
func (w World) runFacts(argv []string) int {
	if len(argv) != 1 || argv[0] != "--json" {
		fmt.Fprintln(w.Err, "usage: jev facts --json")
		return 2
	}
	_, key := w.jevKey()
	exe, found := w.Host.Look("headroom")
	record := proxy.StatePath(w.Home, w.Environ)
	port := proxy.ReadRecord(w.Proxy.ReadRecord(record))
	facts := Facts{
		KeySource:        key.Source,
		KeyPrivate:       key.Private,
		KeyReadable:      key.Readable,
		KeyLine:          key.HasLine,
		ProxyPort:        port,
		ProxyReady:       w.health(port).IsHeadroom(),
		HeadroomFound:    found,
		ExtensionReady:   w.extensionReady(),
		CodexAgentsReady: w.codexAgentsReady(),
		StatePath:        filepath.Clean(record),
	}
	if found {
		facts.ProxyCommand = proxy.Command(exe, port)
	}
	written, err := json.Marshal(facts)
	if err != nil {
		fmt.Fprintf(w.Err, "jev facts: %v\n", err)
		return 1
	}
	fmt.Fprintln(w.Out, string(written))
	return 0
}
