package main

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/doctor/fake"
	"github.com/hironow/dotfiles/tools/doctor/internal/homes"
	"github.com/hironow/dotfiles/tools/doctor/internal/mcp"
	"github.com/hironow/dotfiles/tools/doctor/internal/plugins"
	"github.com/hironow/dotfiles/tools/doctor/internal/system"
)

const release = `{"tag": "v0.2.0", "commit": "abc", "from": "pinned", "relative": "git/egm"}`

// bench is a user's home and a checkout, both thrown away, with a fake for
// every agent.
type bench struct {
	t              *testing.T
	home, checkout string
	agents         *fake.Agents
	claude         *fake.ClaudeCode
	env            []string
	out            bytes.Buffer
}

func newBench(t *testing.T) *bench {
	t.Helper()
	b := &bench{t: t, home: t.TempDir(), checkout: filepath.Join(t.TempDir(), "ours"), agents: fake.NewAgents(), claude: &fake.ClaudeCode{}}
	b.file(b.checkout, homes.Declaration, `{"homes": [
		{"key": "p", "folder": ".claude", "kind": "claude", "skills": true},
		{"key": "w", "folder": ".claude-work", "kind": "claude", "skills": true},
		{"key": "o", "folder": ".codex", "kind": "codex", "skills": true}]}`)
	b.file(b.checkout, plugins.Declaration, `{
		"marketplaces": {"tools": "owner/tools#v1.0.6", "ours": "./.claude-plugin/marketplace.json", "elephant-goldfish-model": "google/elephant-goldfish-model#v0.2.0"},
		"plugins": ["one@tools", "two@ours"],
		"disabled": ["loud@tools"],
		"retired": {"2026-10-old": ["old@tools"]}}`)
	b.file(b.checkout, ".claude-plugin/marketplace.json", `{"plugins": []}`)
	b.file(b.checkout, mcp.Declaration, `{
		"servers": {"docs": {"url": "https://docs.example/mcp"}, "private": {"url": "https://private.example/mcp", "sign_in": true}},
		"guided": {"keyed": {"url": "https://keyed.example/mcp", "header": "X-Key", "env": "KEYED_KEY", "setup": "https://keyed.example/setup"}}}`)
	b.folder(".claude")
	b.claude.User, b.claude.Copies = b.home, t.TempDir()
	b.file(b.claude.Copies, "tools/.claude-plugin/marketplace.json", `{"plugins": [{"name": "one"}]}`)
	b.claude.Versions = map[string]string{"one@tools": "1.0.6"}
	b.agents.Install("claude", b.claude.Run)
	b.agents.Install("jev", fake.Says(release))
	return b
}

func (b *bench) must(err error) {
	b.t.Helper()
	if err != nil {
		b.t.Fatal(err)
	}
}

func (b *bench) file(root, name, text string) {
	b.t.Helper()
	path := filepath.Join(root, filepath.FromSlash(name))
	b.must(os.MkdirAll(filepath.Dir(path), 0o755))
	b.must(os.WriteFile(path, []byte(text), 0o644))
}

func (b *bench) folder(name string) {
	b.t.Helper()
	b.must(os.MkdirAll(filepath.Join(b.home, name), 0o755))
}

func (b *bench) get(name string) string {
	text, err := os.ReadFile(filepath.Join(b.home, filepath.FromSlash(name)))
	if err != nil {
		return ""
	}
	return string(text)
}

// tool is this command on the bench.
func (b *bench) tool() *tool {
	b.out.Reset()
	return &tool{
		files: system.Files{}, disk: system.Folders{}, agents: b.agents, out: &b.out,
		root: b.checkout, user: b.home, env: append([]string{"PATH=/bin", "CLAUDE_CONFIG_DIR=/started/from"}, b.env...),
	}
}

func (b *bench) run(line string) int {
	b.t.Helper()
	command, err := plugins.ParseArguments(strings.Fields(line))
	b.must(err)
	return b.tool().do(command)
}

// want runs a command line and compares its exit code and all it says.
func (b *bench) want(line string, exit int, says ...string) {
	b.t.Helper()
	got := b.run(line)
	said := strings.Split(strings.TrimSuffix(b.out.String(), "\n"), "\n")
	if got != exit || !slices.Equal(said, says) {
		b.t.Errorf("%s: exit %d, want %d\nit says\n  %s\nwant\n  %s", line, got, exit, strings.Join(said, "\n  "), strings.Join(says, "\n  "))
	}
}

// wantCalls compares the changes that were asked for: the runs so far without
// those that only read.
func (b *bench) wantCalls(want ...string) {
	b.t.Helper()
	var got []string
	for _, call := range b.agents.Calls() {
		reads := []string{" list", " configure ", " egm-release ", " rev-parse ", " version", " --version"}
		if !slices.ContainsFunc(reads, func(word string) bool { return strings.Contains(call.String(), word) }) {
			got = append(got, call.String())
		}
	}
	if !slices.Equal(got, want) {
		b.t.Errorf("the changes are\n  %s\nwant\n  %s", strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
}

func TestACommandLineNobodyCanReadStartsNothing(t *testing.T) {
	var out bytes.Buffer
	if exit := run([]string{"claude", "--chek"}, &out); exit != 2 || out.String() != "ERR  agent-plugins-arguments - unknown argument \"--chek\"\n" {
		t.Errorf("exit %d: %s", exit, out.String())
	}
	out.Reset()
	if exit := run([]string{"--help"}, &out); exit != 0 || !strings.HasPrefix(out.String(), "agent-plugins -- ") {
		t.Errorf("exit %d: %s", exit, out.String())
	}
}

func TestARehearsalIsPointedAtItsOwnHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("AGENT_PLUGINS_HOME", home)
	t.Setenv("CODEX_HOME", "/real/.codex")
	rehearsal, err := thisMachine(".", nil)
	if err != nil {
		t.Fatal(err)
	}
	if rehearsal.user != home || homes.Value(rehearsal.env, "HOME") != home || homes.Value(rehearsal.env, "CODEX_HOME") != "" {
		t.Errorf("a rehearsal has the home %s and the environment %q", rehearsal.user, rehearsal.env)
	}
	if !filepath.IsAbs(rehearsal.root) {
		t.Errorf("the checkout is %s", rehearsal.root)
	}
	t.Chdir(home)
	t.Setenv("AGENT_PLUGINS_HOME", "elsewhere")
	if relative, err := thisMachine(".", nil); err != nil || !filepath.IsAbs(relative.user) || homes.Value(relative.env, "HOME") != relative.user {
		t.Errorf("a child, which runs in another folder, gets the home %s (%v)", relative.user, err)
	}
	t.Setenv("AGENT_PLUGINS_HOME", "")
	real, err := thisMachine(".", nil)
	if user, _ := os.UserHomeDir(); err != nil || real.user != user || homes.Value(real.env, "CODEX_HOME") != "/real/.codex" {
		t.Errorf("a real run has the home %s (%v)", real.user, err)
	}
}
