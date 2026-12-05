package load

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/hironow/dotfiles/tools/repo-lint/internal/rules"
)

func (f Files) readAgentDefinitionPair(rel, markdownPath string) (rules.AgentPair, error) {
	var pair rules.AgentPair
	data, err := os.ReadFile(markdownPath) //nolint:gosec // G304: relative path from the top-level agents glob.
	if err != nil {
		return pair, fmt.Errorf("read %s: %w", rel, err)
	}
	if !utf8.Valid(data) {
		return pair, fmt.Errorf("%s: agent Markdown must be UTF-8", rel)
	}
	text := strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(string(data))
	rest, opened := strings.CutPrefix(text, "---\n")
	header, body, closed := strings.Cut("\n"+rest, "\n---\n")
	if !opened || !closed || strings.TrimSpace(header) == "" {
		return pair, fmt.Errorf("%s: expected a nonempty YAML front matter block", rel)
	}
	pair.Body = body
	pair.Header, err = f.decodeYQ(rel, rules.YAML, "-", strings.NewReader(strings.TrimPrefix(header, "\n")+"\n"))
	if err != nil {
		// A parser failure can include source text in stderr.
		return pair, fmt.Errorf("%s: could not decode agent YAML front matter with yq", rel)
	}
	pair.Twin = tomlSibling(rel)
	twinPath := filepath.Join(f.Root, filepath.FromSlash(pair.Twin))
	info, err := os.Stat(twinPath)
	if os.IsNotExist(err) || (err == nil && !info.Mode().IsRegular()) {
		return pair, nil
	}
	if err != nil {
		return pair, fmt.Errorf("stat %s: %w", pair.Twin, err)
	}
	pair.Codex, err = f.decodeYQ(pair.Twin, rules.TOML, twinPath, nil)
	if err != nil {
		return pair, fmt.Errorf("%s: could not decode agent TOML with yq", pair.Twin)
	}
	pair.HasTwin = true
	return pair, nil
}

func tomlSibling(rel string) string {
	base := path.Base(rel)
	// Match pathlib.with_suffix: leading dots are part of the filename,
	// not an extension, when there is nothing else before the suffix.
	if ext := path.Ext(base); strings.Trim(strings.TrimSuffix(base, ext), ".") != "" {
		rel = strings.TrimSuffix(rel, ext)
	}
	return rel + ".toml"
}
