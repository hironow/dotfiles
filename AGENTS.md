# Working on hironow/dotfiles

This codebase is yours: what it's for and how it's built are your call, and you'll keep building on it.

These are the rules for changing the dotfiles repository itself. The global
instructions you also read are made here, so a change can alter how every agent
works. `just --list` shows the recipes, `README.md` the daily use, and
`docs/adr/` the reasons.

## The instruction sources

Edit the source in this repository, never the deployed file: the next sync
overwrites it.

| Source | Deployed as |
| --- | --- |
| `ROOT_AGENTS.md`, the base for every tool | `AGENTS.md` in each Claude and Codex home, and `~/.gemini/GEMINI.md` |
| `ROOT_CLAUDE.md`, the Claude overlay | `CLAUDE.md` in each Claude home |
| `ROOT_AGENTS_docs_agents_<name>.md`, the guides | `docs/agents/<name>.md` in each home |
| `tools/agent-hooks`, and the scripts it replaces: `ROOT_AGENTS_hooks_*` and `.claude/settings.hooks.json` | the hooks of Claude and Codex |
| `.claude/settings.shared*.json` and `.claude/settings.profiles/` | `settings.json` in each Claude home |

Read `docs/agent-sync.md` before you touch `scripts/sync_agents.py`, a `ROOT_*`
file, or `.claude/settings.*.json`.

- The sync and its preview read the main checkout (`~/dotfiles`), not the
  worktree you run them in. Preview a branch with
  `just sync-agents-preview --dotfiles .` in its worktree. Run the real sync
  from the main checkout once the change is on `main`.
- `just sync-agents` alone updates only `~/.claude`. `all` updates every declared
  home. An account requires an explicit `account-<name>`. A list of homes
  needs `p` to include `~/.claude`.
  Afterwards, find dead references with `just check-agent-refs ~/.claude ~/.codex`.
- `templates/agent-baseline/` is the scaffold for other repositories
  (`just scaffold-agent-baseline <dir>`). It does not apply to dotfiles.

### When you change an instruction

- Put each rule in one place: in the base when every task needs it, in a guide
  when some tasks do (its trigger goes into the base's table), and in this file
  when only this repository does.
- Give the rule, its reason, and the exact command. Leave out what the code,
  `just --list`, a linter, or a hook's message already says, and version numbers
  that go stale.
- Keep Claude-only text out of the base. Gemini runs no hooks, so a rule that a
  hook enforces stays in the base too.
- Write a guide's path in full, as `docs/agents/<name>.md`: the sync rewrites it
  for each home.
- When a rule changes, change every place that states it, the scaffold included.
  Record a changed decision in an ADR.
- Check with `just repo-lint`, which also holds the instruction budget, and the
  preview. Do not write a test that reads the wording (ADR-0093).

## What to run

- **While you work**, run the checker or the tests for what you changed.
  `just test-unit -k <text>` runs the unit tests whose file or test name contains
  the text. Without `-k` the recipe runs the whole suite, even when you give it a
  path.
- **At the end**, run `just ci` once: `just check`, `just test-unit`, and the
  other checks that need no container.
- **After you add or rename a recipe, or change the dev container** or what
  `deploy`, `install`, `dump`, `clean*`, `doctor`, or the agent sync does, also run
  `just test`. It needs Podman (the operator starts the machine) and builds from
  the files Git tracks, so `git add` new files first. Its container holds the
  engine socket, so it is not a sandbox that protects the host. The queue does not
  run it, so a failure that you do not find here turns `main` red.
- **After you change `glossary/`, or code that a term anchors** (`glossary/docs/generated/anchors.md`),
  also run `just glossary-check`. It needs Lean and Java, so no other gate runs it, but CI always does.
- Put a new Python test in `tests/unit/`. The files directly in `tests/` are
  container tests that recipes list by name, so no gate picks up a new one. They
  must not depend on the host.

## CI and landing

- A change reaches `main` only through the commit queue (ADR-0105). Follow the
  `trunk-based-development` skill: small commits that name an issue, an
  independent review, then `bash .tbd/bin/tbd land`.
- No pull request is merged. One from Dependabot says that an update exists: land
  its content as your own commit, then close it.
- A new check is a workflow that `.github/workflows/tbd-queue.yaml` calls.
- The dev container tests run after the land. When they fail, nothing lands until
  the change is fixed or reverted, and no bot reverts it.
- When the gate of the Unit Tests fails on imbalance, refresh
  `tests/durations/unit.json` and `unit-windows.json` from the `unit-durations`
  and `unit-windows-durations` artifacts of a run on `main`.

## Python

- At the repo root, ruff runs its default rules plus W605 and PTH on purpose. The
  canonical set of the Python guide gave 851 findings here (2026-09-08), too much
  for tooling that is mostly tests. `emulator/` uses the canonical set.
- Pass `encoding="utf-8"` whenever you read or write text, and also
  `errors="replace"` when a subprocess uses `text=True`: Japanese Windows
  defaults to cp932. The unit tests must pass on native Windows too.
- Move the ruff or ty version with `just bump-tool <tool> <version>`, which
  changes every pin together.

## Traps

- **Keep the main checkout (`~/dotfiles`) on `main`, and work in a detached
  worktree** (`git worktree add --detach private/worktrees/<name> origin/main`).
  On some machines, the owner's Mac among them, `~/.config/mise/config.toml` is
  a symlink into it, so another commit there silently changes the tools and the
  environment of the whole machine.
  `just deploy` does not repair that; checking out `main` does. `just doctor`
  reports the drift (`mise-config`).
- `.git/info/exclude` ignores `skills/`, so a new `SKILL.md` under
  `plugins/*/skills/` needs `git add -f`.
- Set up the hooks once per clone: `just install-hooks` (remove old prek hooks
  first) and `bash .tbd/bin/tbd setup`. After a partial commit, check it with
  `git show --name-only`.
- When Git says `Unable to create .git/index.lock`, the status line may have left
  a stale lock. Remove it only when no Git process is running.
- Every commit is GPG-signed. If you rewrite history, sign again
  (`git commit-tree -S`).
- npm, yarn, and pnpm are blocked for agents. The corepack and pnpm lines in the
  setup scripts only prepare the machine (ADR 0017, 0027, 0070).
- The mise npm backend must be `bun` (ADR 0036), and it ignores `npm_args`
  (ADR 0040). With `auto`, claude-code "installs" as a 500-byte stub.
- Read `docs/runbook/windows-host.md` before you touch the justfile's shell
  settings, `scripts/*.sh`, the mise config, or Python that runs on Windows.
- Read `docs/runbook/runner-disk-gc.md` before you touch `tools/disk-gc`,
  `scripts/runner_gc*`, or the recipes `runner-gc*`, `disk-gc`, and `wsl-compact`.
- Use only Microsoft's official dev container features.
- When you change an HTTP port of the local stack, or the service order of
  `just emu-api`, update `docs/portless-urls.md`.

## Records

- `docs/handover.md` and `docs/intent.md` are not in Git. They exist only in the
  main checkout, so update them there.
- A new ADR also needs a row in `docs/adr/README.md` and one in
  `docs/decision-queue.md` (ADR-0051). While it is a proposal, the record and the
  queue row give a deadline, and the row links its issue or PR. Commit it, then
  run `just repo-lint --check-adr-since-main`: CI runs that check, but `just ci`
  does not.
