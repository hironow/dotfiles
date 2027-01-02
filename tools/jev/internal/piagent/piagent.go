package piagent

import (
	"sort"
	"strings"

	json "github.com/goccy/go-json"
)

// RetiredPackages are the packages dotfiles no longer installs. They are
// removed from any settings that still declare them, bare or pinned.
//
// @ollama/pi-web-search is replaced by pi-web-access: both register a web
// search tool and Pi refuses to load the second (ADR 0099). remote-pi declares
// the host-provided packages in dependencies instead of peerDependencies, so
// npm vendors old copies that extensions then resolve instead of the host's
// (ADR 0059). pi-memory was retired by the owner; retirement removes the
// package only, and never its data. pi-observational-memory was retired
// because npm:pi-blackhole includes observational memory and refuses to load
// next to it.
func RetiredPackages() []string {
	return []string{
		"npm:@ollama/pi-web-search",
		"npm:remote-pi",
		"npm:pi-memory",
		"npm:pi-observational-memory",
		"npm:pi-goal-x",
	}
}

// TelemetryOff is Pi's own metrics, off on every machine (ADR 0058): the
// anonymous install report and the opt-in analytics share nothing.
func TelemetryOff() map[string]bool {
	return map[string]bool{"enableInstallTelemetry": false, "enableAnalytics": false}
}

// NpmName is the npm package a Pi source names, without its pin, or an empty
// string for a source that is not an npm package. The version follows the `@`
// after the scope, so splitting on the first `@` would break a scoped name.
func NpmName(source string) string {
	spec, ok := strings.CutPrefix(source, "npm:")
	if !ok {
		return ""
	}
	scope := ""
	if rest, scoped := strings.CutPrefix(spec, "@"); scoped {
		scope, spec = "@", rest
	}
	name, _, _ := strings.Cut(spec, "@")
	return scope + name
}

// ReplacedSources are the configured sources a newly declared source replaces:
// the same npm package under another pin, or another tag of the EGM package.
func ReplacedSources(source string, configured []string, oldEGM []string, egmSource string) []string {
	if source == egmSource {
		return oldEGM
	}
	name := NpmName(source)
	if name == "" {
		return nil
	}
	var replaced []string
	for _, other := range configured {
		if other != source && NpmName(other) == name {
			replaced = append(replaced, other)
		}
	}
	sort.Strings(replaced)
	return replaced
}

// OldEGM are the configured EGM sources that are not the one we install.
func OldEGM(configured []string, egmSource string) []string {
	var old []string
	for _, source := range configured {
		if strings.HasPrefix(source, EGMPackage+"@") && source != egmSource {
			old = append(old, source)
		}
	}
	sort.Strings(old)
	return old
}

// RetiredConfigured are the retired declarations a settings file still holds,
// bare or pinned to a version.
func RetiredConfigured(configured []string) []string {
	var found []string
	for _, retired := range RetiredPackages() {
		for _, name := range configured {
			if name == retired || strings.HasPrefix(name, retired+"@") {
				found = append(found, retired)
				break
			}
		}
	}
	return found
}

// ConfiguredSources reads the sources a settings file declares. An entry is
// either the source itself or an object with a source field.
func ConfiguredSources(settings map[string]any) []string {
	items, ok := settings["packages"].([]any)
	if !ok {
		return nil
	}
	sources := make([]string, 0, len(items))
	for _, item := range items {
		switch typed := item.(type) {
		case string:
			sources = append(sources, typed)
		case map[string]any:
			if source, ok := typed["source"].(string); ok {
				sources = append(sources, source)
			}
		}
	}
	return sources
}

// TelemetryEdits are the telemetry keys to write; none when they are already off.
func TelemetryEdits(settings map[string]any) map[string]bool {
	edits := map[string]bool{}
	for key, want := range TelemetryOff() {
		if set, ok := settings[key].(bool); !ok || set != want {
			edits[key] = want
		}
	}
	return edits
}

// Manifest reads the declared sources, with the EGM pin replaced by the tag in
// force for this run.
func Manifest(data []byte, egmSource string) ([]string, error) {
	var declared []string
	if err := json.Unmarshal(data, &declared); err != nil {
		return nil, err
	}
	sources := make([]string, 0, len(declared))
	for _, source := range declared {
		if source == EGMSource {
			source = egmSource
		}
		sources = append(sources, source)
	}
	return sources, nil
}

// Placed is what sits at an extension's destination. The zero value is nothing.
type Placed struct {
	// Link says the destination is a symlink, LinkToSource whether it points
	// at our own source, and LinkTarget where it points.
	Link         bool
	LinkToSource bool
	LinkTarget   string
	// File says the destination is a regular file, and Text holds its content.
	File bool
	Text string
}

// Action is what to do with one extension's destination.
type Action string

// What a destination can ask for.
const (
	// Keep: our symlink is already there.
	Keep Action = "keep"
	// Place: nothing is there.
	Place Action = "place"
	// Refresh: a copy we placed, recognised by its first line.
	Refresh Action = "refresh"
	// TakeOver: exactly what the upstream tool itself wrote.
	TakeOver Action = "take-over"
	// Refuse: anyone else's file. It is never replaced.
	Refuse Action = "refuse"
)

// Placement decides what to do with one extension's destination.
func Placement(sourceText string, placed Placed, symlinks bool) Action {
	if placed.Link {
		if placed.LinkToSource {
			return Keep
		}
		return Refuse
	}
	if !placed.File {
		return Place
	}
	if !symlinks && startsWithLine(placed.Text, firstLine(sourceText)) {
		return Refresh
	}
	if body, vendored := VendoredBody(sourceText); vendored && placed.Text == body {
		return TakeOver
	}
	return Refuse
}

// Current says whether what sits at a destination is the source we ship right
// now: our own link, or a copy that is byte for byte the source. The marker
// alone is not enough, because a copy that keeps the marker and changes the
// rest would then pass.
func Current(sourceText string, placed Placed) bool {
	if placed.Link {
		return placed.LinkToSource
	}
	return placed.File && placed.Text == sourceText
}

// ExtensionState is what sits at the extension's destination, as far as a
// launch can tell. Only Current receives the key.
type ExtensionState string

// What a launch finds at the extension's destination.
const (
	// ExtensionCurrent: our link, or the source byte for byte.
	ExtensionCurrent ExtensionState = "current"
	// ExtensionStale: ours by its first line, but not the source we ship now.
	// Our own copy from before a `git pull`, and a copy someone edited under
	// our marker, look the same here; neither gets the key.
	ExtensionStale ExtensionState = "stale"
	// ExtensionElsewhere: a link to this extension in another checkout.
	ExtensionElsewhere ExtensionState = "elsewhere"
	// ExtensionForeign: a file, or a link, that is not ours at all.
	ExtensionForeign ExtensionState = "foreign"
	// ExtensionMissing: nothing is there.
	ExtensionMissing ExtensionState = "missing"
)

// ExtensionKeyState decides whether the key may be handed over, and when it may
// not, which of the reasons it is. The reasons differ in what cures them,
// so a launch can say one useful line instead of going quiet.
func ExtensionKeyState(sourceText string, placed Placed) ExtensionState {
	if Current(sourceText, placed) {
		return ExtensionCurrent
	}
	if placed.Link && ofAnotherCheckout(placed.LinkTarget) {
		return ExtensionElsewhere
	}
	if placed.Link {
		return ExtensionForeign
	}
	if !placed.File {
		return ExtensionMissing
	}
	if startsWithLine(placed.Text, firstLine(sourceText)) {
		return ExtensionStale
	}
	return ExtensionForeign
}

// RetiredExtension says whether a leftover extension, one no current source
// names, is ours: a link to the source of that name, or a copy whose first line
// is our marker for that name. A copy of ours under another name is the
// person's file.
func RetiredExtension(placed Placed, name string) bool {
	if placed.Link {
		return placed.LinkToSource
	}
	return firstLine(placed.Text) == ExtensionMarker+name
}

// VendoredBody is what the upstream tool itself writes: a vendored file below
// its header. The second result says whether the source is vendored at all.
func VendoredBody(text string) (string, bool) {
	_, body, found := strings.Cut(text, VendoredSentinel)
	return body, found
}

// DropExtendedLengthPrefix reads a link's stored target as the path it was
// created with. On Windows the target comes back in the NT form, `\\?\D:\...`
// or `\\?\UNC\server\...`, and the path follows the prefix.
func DropExtendedLengthPrefix(stored string) string {
	if rest, ok := strings.CutPrefix(stored, `\\?\UNC\`); ok {
		return `\\` + rest
	}
	if rest, ok := strings.CutPrefix(stored, `\\?\`); ok {
		return rest
	}
	return stored
}

// YAMLQuoted is the inside of a double-quoted YAML scalar for this value.
func YAMLQuoted(value string) string {
	quoted, err := json.Marshal(value)
	if err != nil { // A string always encodes.
		return value
	}
	return string(quoted[1 : len(quoted)-1])
}

// RenderAgent fills one agent template in with this program's own path and
// the subcommand that runs a worker, so the same agents work on every OS
// without a shell or a fixed home.
func RenderAgent(template, program, command, marker string) string {
	text := strings.ReplaceAll(template, "@JEV@", YAMLQuoted(program))
	text = strings.ReplaceAll(text, "@COMMAND@", YAMLQuoted(command))
	return strings.TrimRight(text, " \t\r\n") + "\n\n" + marker + "\n"
}

// AgentMarkerFor is the marker an agent of this name carries.
func AgentMarkerFor(name string) string {
	if name == "egm-reviewer" {
		return EGMAgentMarker
	}
	return AgentMarker
}

func firstLine(text string) string {
	line, _, _ := strings.Cut(text, "\n")
	return strings.TrimSuffix(line, "\r")
}

// startsWithLine says whether text opens with exactly this line, ended the
// Unix way or the Windows way: a copy written on Windows, or made from a
// checkout with core.autocrlf, ends its lines with CRLF.
func startsWithLine(text, line string) bool {
	rest, found := strings.CutPrefix(text, line)
	return found && (strings.HasPrefix(rest, "\n") || strings.HasPrefix(rest, "\r\n"))
}
