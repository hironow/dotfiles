package aitools

import (
	"fmt"
	"slices"
	"strings"

	"github.com/hironow/dotfiles/tools/doctor/internal/machine"
	"github.com/hironow/dotfiles/tools/doctor/internal/report"
)

// rtkRunSubcommands run a command the agent supplies. The command guards of
// the agents look through them; `repo-lint` keeps the three lists the same.
func rtkRunSubcommands() []string {
	return []string{"bypass", "proxy", "run", "err", "test", "summary", "smart"}
}

// rtkFilterSubcommands are the other subcommands of rtk 1.4.0, reviewed: each
// proxies a fixed tool, whose name the command guards then check like a bare
// command (`rtk npm ci` is npm), or is a verb of rtk itself.
func rtkFilterSubcommands() []string {
	return []string{
		"ast-grep", "aws", "bun", "bunx", "cargo", "cc-economics", "config", "ctest", "curl", "deno", "deps", "diff",
		"discover", "docker", "dotnet", "ecs", "env", "find", "format", "gain", "gh", "git", "glab", "go",
		"golangci-lint", "gradlew", "grep", "gt", "help", "hook", "hook-audit", "init", "jest", "json", "kubectl",
		"learn", "lint", "llm-proxy", "log", "ls", "methods", "mvn", "mvnd", "mypy", "next", "ng", "nix", "npm",
		"npx", "oc", "paratest", "pest", "php", "phpstan", "phpt", "phpunit", "pint", "pip", "pipe", "pipeline",
		"playwright", "plugins", "pnpm", "prettier", "prisma", "psql", "pytest", "rake", "read", "recall", "rewrite",
		"rg", "rspec", "rubocop", "ruff", "sbt", "session", "sqlfluff", "tasks", "telemetry", "tree", "trust", "tsc",
		"untrust", "uv", "verify", "vitest", "wc", "wget",
	}
}

// rtkGuard warns when an rtk upgrade adds a subcommand that nobody reviewed:
// the command guards would not look through one that runs its operands.
func (f Facts) rtkGuard() []machine.Finding {
	const name = "rtk-guard"
	if len(f.Rtk.Paths) == 0 {
		return nil
	}
	found := rtkSubcommands(f.RtkHelp)
	if len(found) == 0 {
		return one(report.Warn, name, "cannot read the subcommands in `rtk --help`")
	}
	reviewed := append(rtkRunSubcommands(), rtkFilterSubcommands()...)
	unknown := slices.DeleteFunc(slices.Clone(found), func(verb string) bool { return slices.Contains(reviewed, verb) })
	if len(unknown) > 0 {
		slices.Sort(unknown)
		return one(report.Warn, name, fmt.Sprintf(
			"rtk %s has subcommands nobody has reviewed for the command guards (%s): add each to RTK_RUN_SUBCOMMANDS "+
				"(ROOT_AGENTS_hooks_block-prohibited-commands.py) and its two copies in Go if it runs its operands, "+
				"else to rtkFilterSubcommands (tools/doctor/internal/aitools/rtkguard.go)",
			f.Rtk.shown(), strings.Join(unknown, ", ")))
	}
	return one(report.OK, name, fmt.Sprintf("all %d rtk subcommands are reviewed for the command guards", len(found)))
}

// rtkSubcommands are the names in the Commands section of `rtk --help`.
func rtkSubcommands(help machine.Answer) []string {
	if !help.Worked() {
		return nil
	}
	lines := machine.Lines(help.Stdout)
	start := slices.Index(lines, "Commands:")
	if start < 0 {
		return nil
	}
	var names []string
	for _, line := range lines[start+1:] {
		if strings.TrimSpace(line) == "" {
			break
		}
		// A deeper indent goes on with the description above it.
		if entry, listed := strings.CutPrefix(line, "  "); listed && !strings.HasPrefix(entry, " ") {
			names = append(names, strings.Fields(entry)[0])
		}
	}
	return names
}
