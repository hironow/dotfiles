package plugins_test

import (
	"slices"
	"testing"

	"github.com/hironow/dotfiles/tools/doctor/internal/machine"
	"github.com/hironow/dotfiles/tools/doctor/internal/plugins"
)

const withServers = `{"marketplaces": {"m": "o/m", "ours": "./x.json"}, "plugins": ["go@m", "go2@m", "rust@m", "plain@m", "file@m", "mine@ours"]}`

func TestTheManifestsOfTheSharedPluginsAreRead(t *testing.T) {
	got := parse(t, withServers, "/x").Manifests([]plugins.ListedMarketplace{
		{Name: "m", InstallLocation: "/home/.claude/plugins/m"},
		{Name: "ours", Path: "/x/x.json", InstallLocation: "/elsewhere"},
		{Name: "theirs", InstallLocation: "/home/.claude/plugins/theirs"},
	})
	want := []plugins.Manifest{
		{Marketplace: "m", Path: "/home/.claude/plugins/m/.claude-plugin/marketplace.json"},
		{Marketplace: "ours", Path: "/x/x.json"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("manifests = %+v, want %+v", got, want)
	}
}

func TestEachLanguageServerHasToAnswerOnThisMachine(t *testing.T) {
	declared := parse(t, withServers, "/x")
	market := plugins.Manifest{Marketplace: "m"}
	var servers plugins.Servers
	servers.Add(declared, market, []byte(`{"plugins": [
		{"name": "go2", "lspServers": {"gopls": {"command": "gopls"}}},
		{"name": "go", "lspServers": {"gopls": {"command": "gopls"}, "again": {"command": "gopls"}}},
		{"name": "plain"},
		{"name": "file", "lspServers": "./lsp.json"},
		{"name": "nobodys", "lspServers": {"x": {"command": "x"}}}]}`))
	servers.Add(declared, market, []byte(`{"plugins": [{"name": "rust", "lspServers": {"r": {"command": "rust-analyzer"}, "none": {}}}]}`))
	servers.Add(declared, market, nil)
	servers.Add(declared, market, []byte("no JSON"))
	wantTexts(t, "the servers", servers.Commands(), "gopls", "rust-analyzer")

	const unread = "cannot read the manifest of the marketplace m"
	const tail = "; provide it with mise (config/mise/config.toml)"
	wantTexts(t, "both are missing", servers.Problems(nil), unread,
		"go2@m, go@m needs `gopls` for its LSP server, but it is not on PATH"+tail,
		"rust@m needs `rust-analyzer` for its LSP server, but it is not on PATH"+tail)
	wantTexts(t, "one does not start", servers.Problems(plugins.Answers{"gopls": said("v1"), "rust-analyzer": failed("no component")}), unread,
		"rust@m needs `rust-analyzer` for its LSP server, but it does not answer `rust-analyzer --version` (exit 1: no component)"+tail)
	wantTexts(t, "both answer", servers.Problems(plugins.Answers{"gopls": said("v1"), "rust-analyzer": said("v2")}), unread)
}

func TestGoplsIsAskedInItsOwnWay(t *testing.T) {
	wantTexts(t, "gopls", plugins.VersionQuery("gopls"), "gopls", "version")
	wantTexts(t, "any other", plugins.VersionQuery("clangd"), "clangd", "--version")
}

func TestAMachineWithoutServersHasNoProblem(t *testing.T) {
	var servers plugins.Servers
	servers.Add(parse(t, withServers, "/x"), plugins.Manifest{Marketplace: "m"}, []byte(`{"plugins": []}`))
	wantTexts(t, "the servers", servers.Commands())
	wantTexts(t, "the problems", servers.Problems(map[string]machine.Answer{}))
}
