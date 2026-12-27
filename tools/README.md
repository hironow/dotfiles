# tools/

Helper tools for development and testing.

- agent-home-refs: Go tool that finds dead file references in deployed agent instructions (`just check-agent-refs`)
- [brotli-doctor](../docs/runbook/brotli-doctor.md): Go tool that inspects installed CLI binaries without executing them and collects Brotli evidence (not a verdict)
- bump-tool: Go tool that moves the ruff or ty pin in every file that declares it and locks the uv projects again (`just bump-tool`)
- [ca-doctor](../docs/runbook/ca-doctor.md): Go tool that diagnoses CA config health and reviewed CA incidents
- [disk-gc](../docs/runbook/runner-disk-gc.md): Go tool that frees disk space on a machine with a GitHub Actions runner, and only while no job is running: the dev caches (`just disk-report`, `just disk-gc`), and what the runners left (`just runner-gc`, the hourly timer, and the hook after each job)
- dns-records: Go tool that shows a domain's DNS records and checks propagation or a move to other nameservers, without `dig` (`just dns-lookup`, `dns-compare`, `dns-propagation`, `dns-migrate-check`)
- doctor: Go tools that look after this machine. `doctor` reads it and says what needs attention, and removes only what the two prune recipes ask for (`just doctor`, `just prune-rogue-npm-globals`, `just prune-retired-python-tools`). `skills-lock` keeps the agent skills of every home (`just skills-restore`). `agent-plugins` keeps the plugins and MCP servers that dotfiles gives the agents (`just claude-plugins-install`, `just codex-agy-plugins-install`, `just headroom-mcp-register`, `just agent-mcp-install`)
- forbidden-tokens: Go tool that keeps the tokens of a local list out of commits, commit messages, the tree and pull request bodies (`just check-forbidden-tokens`)
- gcloud-auth-check: Go tool that says whether gcloud's two logins work and what to run if not (`just emu-gcloud-auth-check`)
- gcp-cost-audit: Go tool that reads a GCP project through `gcloud` and names what has no bound; read-only (`just gcp-cost-audit`)
- headroom-compress-measure: Go tool that measures what headroom's compressor does to four fixed payloads (`just headroom-compress-measure`)
- [jev](../docs/runbook/jev-launchers.md): Go command behind `j-cc` and `j-pi`; reads the key, asks Jev once, reuses or starts the headroom proxy when asked, launches the host, and deploys the Pi home (`just jev`, `just pi-extensions-install`, `just jev-claude-verify`)
- [kernel-doctor](../docs/runbook/kernel-doctor.md): Go tool that checks the running or reported Linux kernel version against a reviewed CVE fix floor (not a verdict)
- [mise-versions](./mise-versions/README.md): Go tool that writes `config/mise/image-tools.toml` versions into both `install.sh` files and checks for drift
- [run-hidden](../docs/runbook/windows-host.md): Windowless launcher started by Windows scheduled tasks; starts a console program without a window and returns its exit code (Go tool, ADR 0081)
- [rttm](./rttm/README.md): Python tool that converts RTTM files to ELAN (EAF) format and visualizes them
- [simple-server](./simple-server/README.md): Simple Go server for verifying localhost HTTPS
- tofu-plan-summary: Go tool that shows a saved OpenTofu plan by action and address, never by value, and holds it to a reviewed list (`just tailnet-plan-summary`)
- [tmux](./tmux/CHEATSHEET.md): tmux keybinding quick reference

## Select a repository and preview changes

Use `--root DIR` for a local checkout. For GitHub Actions data, use
`just ci-audit --repo OWNER/REPO` instead. The `just` commands below pass
relative paths from the directory where you invoked them, including paths
containing spaces. Use `-h` or `--help` for usage without a lookup.

| Command | Behavior |
| --- | --- |
| `just repo-lint --root DIR` | Check this checkout against the dotfiles rules; read-only. |
| `text-hygiene --root DIR` | Check tracked text in the selected Git root; read-only. |
| `just mise-versions-check --root DIR` | Compare generated regions; read-only. |
| `just mise-versions-sync --root DIR --dry-run` | List files sync would rewrite. |
| `just agent-bump --root DIR --dry-run NAME [VERSION]` | Preview the local declaration changes; no release lookup, installer or verification. Omit `--dry-run` only to perform the normal update. |
| `just agent-hooks-latency --root DIR` | Select the measurement project; `--project DIR` remains an alias. |
| `just ci-shard-check --collected FILE --junit FILE --durations-out FILE --dry-run` | Check the reports and report the planned output without replacing it. A failing check still fails. |

For the three read-only CLIs copied into downstream repositories, see the
[scaffold setup guide](../templates/agent-baseline/README-agents-setup.md).

Usage is documented in each directory's README or source code.
See [`../README.md`](../README.md) for the overall repository layout.
