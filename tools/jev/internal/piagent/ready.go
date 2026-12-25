package piagent

import (
	"fmt"
	"slices"
	"strings"
)

// ExtensionSource is where the extension that takes the key sits in a checkout.
const ExtensionSource = "config/pi/extensions/jev-sonnet-fallback.ts"

// KeyAdvice is the one line a launch says when the extension at a destination
// may not have the key, and nothing when it may. Every reason has a cure of its
// own, so each says which.
func KeyAdvice(state ExtensionState, destination string, placed Placed) []string {
	const install = "`just pi-extensions-install`"
	switch state {
	case ExtensionCurrent:
		return nil
	case ExtensionStale:
		return []string{fmt.Sprintf("Jev: %s is ours but not this checkout's source; "+
			"no key for Pi. Run %s", destination, install)}
	case ExtensionElsewhere:
		return []string{fmt.Sprintf("Jev: %s links to the extension of another checkout (%s); "+
			"no key for Pi. Start j-pi with the jev that checkout built", destination, placed.LinkTarget)}
	case ExtensionMissing:
		return []string{fmt.Sprintf("Jev: %s is not installed; no key for Pi. Run %s", destination, install)}
	default:
		return []string{fmt.Sprintf("Jev: %s is not ours; no key for Pi. Move it aside, then run %s",
			destination, install)}
	}
}

// ofAnotherCheckout says whether a link points at our extension in some other
// checkout. A worktree finds the link of the main checkout like this, and that
// link is right where it is.
func ofAnotherCheckout(target string) bool {
	return strings.HasSuffix(strings.ReplaceAll(target, `\`, "/"), "/"+ExtensionSource)
}

// CodexAgents are the agent files Pi needs before a Codex worker can be used.
func CodexAgents() []string { return []string{"codex-jev.md", "codex-jev-writer.md"} }

// AgentsStart says whether every agent file starts this very program. One that
// starts another points at a program that may be gone, so the extension must
// not send a worker to it.
func AgentsStart(program string, texts []string) bool {
	return len(texts) == len(CodexAgents()) && !slices.ContainsFunc(texts, func(text string) bool {
		return !strings.Contains(text, YAMLQuoted(program))
	})
}
