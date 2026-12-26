# Enforcement (hooks, pre-commit, CI)

Read this when a hook blocks an action, when you tune or add a hook, or when
you need the exact exit-code contract. AGENTS.md has the short version.

## The three layers, and why written rules are not enough

Instructions in AGENTS.md and CLAUDE.md are advisory. Rules that must hold
every time are enforced at three points:

1. **Claude Code and Codex hooks** run before tool calls. The dotfiles repo
   registers them with `just sync-agents`: one program, `agent-hook`, for both
   (`tools/agent-hooks` there).
2. **Git hooks** (hk or prek, installed per clone) only check, for
   humans and any tool that runs `git commit`: a hook never writes a file.
   They run guards against what cannot be undone (secret, forbidden-token and
   private-key scans, large files), fast checks of the staged files (syntax,
   and linters and formatters in check mode), commit-message checks, and a
   fast consistency check over a fixed set of files when one is staged. A
   hook that runs on its own (any stage but `manual`) never runs the whole
   gate, a test suite, or a whole-repository type check or heavy analysis,
   and no checking hook runs at pre-push; a hook that moves data, such as Git
   LFS's pre-push upload, is not a check (ADR 0083 and 0084 in the dotfiles repo).
   The one exception is `tbd`'s own `commit-msg` and `pre-push`, in a repository
   with `.tbd/config.yaml`: they check the commit rules and that the default
   branch is not red (ADR 0105).
3. **CI** (`.github/workflows/quality-gate.yaml`) runs `just check` plus a
   `tofu plan` drift check on every pull request that is ready for review; it
   blocks the merge where it is a required check.

Hooks cover the common cases; written rules carry the *why* and cover the long
tail.

## Hook exit-code contract (PreToolUse)

- `exit 0` → allow.
- `exit 2` → **block**. The agent receives the hook's stderr as the reason.
  Read it and change your approach. Never route around a block.
- `exit 1` → non-blocking error; the action **goes ahead**. Never use it to
  block.

## What each hook covers

One program, `agent-hook`, runs these hooks. A home that still waits for old
sessions to end also runs the scripts that it replaces. The names below are
the program's, with the script in parentheses.

- `files-guard` (`block-prohibited-files.sh`; Write|Edit): `.yml` filenames and deprecated
  Compose v1 names (`docker-compose.y{a,}ml`).
- `secrets-guard` (`block-secrets.sh`; Write|Edit): obvious secrets in file writes
  (OpenAI/Anthropic/GitHub/AWS/Slack/GitLab/Google-API-key/Tailscale shapes,
  made-up ones included, + PEM headers).
- `command-guard` (`block-prohibited-commands.sh`; Bash). Blocks:
  `pip`/`poetry`/`pipenv`; `npm`/`yarn`/`pnpm` and `corepack <pm>` (provisioning
  `corepack enable`/`prepare`/`use` stays allowed); `make`; root deletion;
  force-push to main/master; `gcloud` mutations that cause drift; and creating
  `.yml` files via Bash (redirects, `touch`/`tee`, `cp`/`mv` destinations). It
  also unwraps `rtk` (including `rtk proxy|run|err|test|summary|smart <cmd>`) so
  `rtk pnpm install` is blocked like `pnpm install`.
- `rtk` (`rtk-hook-claude.sh` / `rtk-hook-codex.sh`; Bash): wraps `rtk hook` for
  the mandatory output proxy (dotfiles ADR 0047). Fails open (`exit 0` on error).
  For Claude it strips `permissionDecision`, so rewritten commands keep the
  normal permission flow; for Codex it forwards it, because Codex reads it only
  as the carrier of the rewrite and grants no approval with it. Details:
  docs/agents/rtk.md.
- No hook formats the file you edited (dotfiles ADR-0095 turned that one off and
  says how to turn it on again). Format with the project's own recipe.

## Avoiding false positives in Bash commands

- Destructive and IaC guards scan quoted strings too, and skip only data-sink
  heredoc bodies (`cat`, `gh`, `git`, `tee`). Put long commit or PR prose that
  mentions `gcloud` or `rm` in a heredoc or file (`git commit -F`,
  `gh pr create --body-file -`) instead of `-m "…"`.
- If a guard blocks a safe command by mistake, ask the human to run it with the
  `!` prefix. Never work around the guard.

## Hook sources and repo scans

Never edit a home's hook registration (`settings.json`, `hooks.json`) or its
`hooks/` files directly: the next `just sync-agents` overwrites them. Change the
sources in the dotfiles repo (see `docs/agent-sync.md` there).

Policy files name prohibited patterns as examples. Exclude them when scanning a
repo for violations:
`git grep <pattern> -- ':(exclude)**/AGENTS.md' ':(exclude)**/CLAUDE.md'` (plus
any agent-guide directory).
