# https://just.systems

# The oldest just this file is written for (the image and CI pin 1.59.0).
set minimum-version := "1.59.0"

# A bare `just` lists the recipes (the manual's `default-list` setting).
set default-list

[unix]
set shell := ["bash", "-eu", "-o", "pipefail", "-c"]

# Native Windows: WSL's C:\Windows\System32\bash.exe shadows Git Bash for a
# bare `bash` (CreateProcess searches System32 before PATH), so plain recipes
# would misrun under WSL. `sh` is NOT in System32, so it resolves to Git Bash's
# sh — but that raw, NON-login msys sh preserves the caller's PATH order
# verbatim (it does not prepend /usr/bin), so from a fresh persisted PATH
# (Machine System32 before user Git usr\bin) the recipe's own bare `bash` /
# `find` / `sort` / `env` still resolved to the System32/WSL ones. The outer
# sh therefore prepends /usr/bin (msys-self-relative — no hardcoded Git
# install path) and execs an inner /usr/bin/sh that runs the recipe with the
# normal -c contract ($0 = shell, not the recipe text). It hands on "$@" too,
# so a `[positional-arguments]` recipe gets $0 = recipe name and its arguments
# as on Unix (without it, Windows dropped them). This is a scoped
# prepend inside the recipe shell only, not the discouraged blanket
# PowerShell PATH prepend. Ignored on non-Windows. Requires Git usr\bin on
# PATH so `sh` itself is found (see `just doctor`). Guard:
# tests/unit/test_windows_shell_usr_bin_path.py. `[windows]` on `set shell`
# is the manual's way since just 1.56 (`set windows-shell` is deprecated).
[windows]
set shell := ["sh", "-eu", "-o", "pipefail", "-c", 'PATH="/usr/bin:$PATH"; exec /usr/bin/sh -eu -o pipefail -c "$0" "$@"']

# Script recipes (`[script]`) run through script-interpreter instead of a
# `#!` line. No shell flags: each recipe keeps its own `set` line. On native
# Windows the same /usr/bin-first prelude as the shell above runs Git's bash,
# so a bare `bash` in a body is not WSL's (tests/unit/test_just_script.py).
[unix]
set script-interpreter := ["bash"]

[windows]
set script-interpreter := ["sh", "-c", 'PATH="/usr/bin:$PATH"; exec /usr/bin/bash "$0" "$@"']

# External commands. Wrapping every mise-managed tool with `mise exec --`
# at call time guarantees the mise-pinned version even from
# non-mise-activated bash sub-shells (= the shell `just` spawns under
# ADR 0023 / ADR 0025).
MARKDOWNLINT := "mise exec -- markdownlint-cli2"
# The manual gives `just --fmt` no promise of the same output across
# versions: write and check with the pinned just (config/mise/image-tools.toml).
JUST_FMT := "mise x just@1.59.0 -- just"
PDOC := "mise exec -- uv run pdoc"
UV := "mise exec -- uv"
# Project gates must not re-resolve or rewrite uv.lock on drift (ADR-0044).
UV_RUN := "mise exec -- uv run --frozen"
QUINT := "mise x npm:@informalsystems/quint@0.35.0 -- quint"
PODMAN_COMPOSE := "PODMAN_COMPOSE_PROVIDER=podman-compose podman compose --in-pod=false"
# semgrep's CLI wrapper. The interpreter is pinned to 3.14: on Python 3.15
# semgrep-core dies at startup on Linux, because semgrep derives its stack soft
# limit from an unlimited RLIMIT_STACK and 3.15 started reporting that as a huge
# positive number instead of -1 (https://github.com/semgrep/semgrep/issues/11979).
# Without the pin, uvx picks the newest Python (3.15) after a uv upgrade.
SEMGREP := "uvx --python 3.14 semgrep"
# PEP 723 scripts run outside the project; --frozen would require a script lockfile.
UV_RUN_SCRIPT := "mise exec -- uv run"
# vp runs in site/: exclude vendored bytes there and intentional Semgrep violations.
# --work-tree=.. preserves site-relative paths when a Git hook sets GIT_DIR.
JS_FILES := "'*.ts' '*.tsx' '*.js' '*.jsx' '*.mjs' '*.cjs' '*.mts' '*.cts' ':(top,exclude).semgrep/**' ':!vendor/**'"
# The gcloud components installed here, one id per line, as `dump` records them
# and `add-gcloud` compares against. A component with an update waiting is
# installed too ("Update Available"). Exact matches: `state.name:` matches
# substrings, and "Not Installed" contains "Installed".
# tests/unit/test_gcloud_installed.py runs both recipes against a stub gcloud.
GCLOUD_INSTALLED := "gcloud components list --filter='state.name=\"Installed\" OR state.name=\"Update Available\"' --format='value(id)'"

# Help: list available recipes
[group('meta')]
help:
    @just --list --unsorted

# Lint markdown files
[group('lint')]
lint-md:
    @{{ MARKDOWNLINT }} --fix "docs/**/*.md" "README.md" "!sets/**" "!input/**" "!output/**"

# Serve a Python package's API docs with pdoc
[group('site')]
pdoc port="8888" pkg=".":
    {{ PDOC }} --port {{ port }} {{ pkg }}

# ------------------------------
# Project Management
# ------------------------------

# Run meta Semgrep rules and the dedicated test-source policy.
[group('lint')]
meta-semgrep:
    {{ SEMGREP }} --config .semgrep/rules/meta/ --error .
    @links="$(find tests -type l -name '*.py' ! -name '_pwsh.py' -print)"; if [ -n "$links" ]; then \
      printf '%s\n' 'PowerShell test lint requires regular Python sources, not symbolic links under tests/.' >&2; exit 1; \
    fi
    # Explicit first-party Python includes tests and emulator despite .semgrepignore.
    git ls-files -z -- 'ROOT_AGENTS_hooks_*.py' 'scripts/*.py' 'tests/*.py' 'plugins/*.py' 'tools/rttm/*.py' 'emulator/*.py' ':!**/.semgrep/**' | xargs -0 -r {{ SEMGREP }} --config .semgrep/rules/text-encoding/ --error --metrics=off
    # Pass test files explicitly so the repo-wide .semgrepignore stays unchanged.
    find tests -type f -name '*.py' ! -name '_pwsh.py' -print0 | xargs -0 -r {{ SEMGREP }} --config .semgrep/rules/test-source/ --error --metrics=off

# Unit-test ALL semgrep rules against their co-located test fixtures
# (.semgrep/rules/**/<rule>.{py,md,...}). `semgrep --test` needs the rules dir
# passed as BOTH the config and the target.
[doc('Test: run every semgrep rule against its co-located fixtures')]
[group('test')]
[script]
semgrep-test:
    set -euo pipefail
    # semgrep's native-Windows engine mis-fires some rules (e.g.
    # python-no-mutable-default-args yields no finding on `def f(x=[])`), so
    # `semgrep --test`'s annotation matching fails there even though the rules
    # are valid and pass on Linux/WSL/CI. Skip cleanly on Windows so `just ci`
    # does not hard-fail (same uname-guard shape as deploy/clean/dump).
    case "$(uname -s)" in
      MINGW*|MSYS*|CYGWIN*)
        echo "⏭  semgrep --test skipped on native Windows (engine mis-fires rules; validated on Linux/WSL/CI)"
        exit 0
        ;;
    esac
    {{ SEMGREP }} --test --config .semgrep/rules/ .semgrep/rules/
    # The guardrails rules (ADR-0094) keep their fixtures under tests/, not
    # beside each rule, so `--test` pairs none of them: validate the rules,
    # and require their fixtures to give findings, as their own repo did.
    {{ SEMGREP }} --validate --metrics=off --config .semgrep/rules/guardrails/
    count="$({{ SEMGREP }} --metrics=off --quiet --json --config .semgrep/rules/guardrails/ .semgrep/rules/guardrails/tests/ \
      | python3 -c 'import json,sys; print(len(json.load(sys.stdin)["results"]))')"
    echo "guardrails fixture findings: $count"
    [ "$count" -gt 0 ] || { echo 'guardrails rules gave no finding on their fixtures' >&2; exit 1; }
    just agent-baseline-test

# Check the agent-baseline scaffold in a throwaway repo (called by semgrep-test,
# so CI runs it): its Semgrep rules pass their own fixtures; a normal scan finds
# the e2e mock in every path that contains `e2e` and nowhere else; `just semgrep`
# fails on a finding and passes without one; `just e2e-tests` lists e2e test
# files, untracked ones too; `just test-e2e` runs them and fails when one fails.
# `semgrep --test` alone cannot show the scope: it ignores a rule's `paths`.
[doc('Test: the agent-baseline scaffold in a throwaway repo')]
[group('test')]
[script]
agent-baseline-test:
    set -euo pipefail
    src="{{ justfile_directory() }}/templates/agent-baseline"
    {{ SEMGREP }} --test --config "$src/.semgrep/rules/" "$src/.semgrep/tests/"
    tmp="$(mktemp -d)"
    trap 'rm -rf "$tmp"' EXIT
    cp -R "$src/." "$tmp/"
    GOWORK=off GOTOOLCHAIN=local go -C "$tmp/tools/consumerpolicy" test ./...
    GOWORK=off GOTOOLCHAIN=local go -C "$tmp/tools/commitmarkers" test ./...
    GOWORK=off GOTOOLCHAIN=local go -C "$tmp/tools/draftci" test ./...
    GOWORK=off GOTOOLCHAIN=local go -C "$tmp/tools/draftci" run . ../../.github/workflows
    mkdir -p "$tmp/bin" "$tmp/tests/e2e" "$tmp/tests/unit" "$tmp/pkg"
    # The scaffold calls `semgrep` and `uv run pytest`; run both through uvx.
    printf '#!/usr/bin/env bash\nexec uvx --python 3.14 semgrep "$@"\n' > "$tmp/bin/semgrep"
    printf '#!/usr/bin/env bash\n[ "$1 $2" = "run pytest" ] || exit 64\nshift 2\nexec uvx pytest -p no:cacheprovider "$@"\n' > "$tmp/bin/uv"
    chmod +x "$tmp/bin/semgrep" "$tmp/bin/uv"
    export PATH="$tmp/bin:$PATH"
    cd "$tmp"
    fail() { printf 'agent-baseline: %s\n' "$*" >&2; exit 1; }
    bad='from unittest.mock import MagicMock\n\n\ndef test_x() -> None:\n    assert MagicMock() is not None\n'
    printf "$bad" > tests/e2e/test_old_layout.py
    printf "$bad" > pkg/test_checkout_e2e.py
    printf "$bad" > tests/unit/test_unit_mock.py
    printf 'def helper() -> int:\n    return 1\n' > tests/e2e/helpers.py
    git init -q
    git add -A
    want="$(printf '%s\n' pkg/test_checkout_e2e.py tests/e2e/test_old_layout.py)"
    got="$(semgrep scan --config .semgrep/rules/ --json --quiet --metrics=off . \
      | python3 -c 'import json,sys; print("\n".join(sorted({r["path"] for r in json.load(sys.stdin)["results"]})))')"
    [ "$got" = "$want" ] || fail "e2e rule scope is wrong; want: $want; got: $got"
    if just semgrep >/dev/null 2>&1; then fail "just semgrep passed despite a finding"; fi
    # Replace the mocks with real-looking tests: the gate must pass again.
    ok='def test_x() -> None:\n    assert 1 + 1 == 2\n'
    printf "$ok" > tests/e2e/test_old_layout.py
    printf "$ok" > pkg/test_checkout_e2e.py
    just semgrep >/dev/null 2>&1 || fail "just semgrep failed without a finding"
    # Rule fixtures do not exercise paths.exclude. The same Windows-only Go import
    # must fail in an owned package but not force changes to a tracked vendor copy.
    mkdir -p vendor/example.org/dep
    printf '//go:build windows\n\npackage example\nimport _ "encoding/json/v2"\n' > pkg/probe_windows.go
    cp pkg/probe_windows.go vendor/example.org/dep/probe_windows.go
    git add -f -- pkg/probe_windows.go vendor/example.org/dep/probe_windows.go
    if just semgrep > go-scan.log 2>&1; then fail "owned Go import was not rejected"; fi
    grep -Fq 'agentcore-go-json-import' go-scan.log || fail "wrong Go rule failure"
    printf 'package example\nimport _ "github.com/goccy/go-json/v2"\n' > pkg/probe_windows.go
    just semgrep >/dev/null 2>&1 || fail "vendor-only Go import failed the consumer gate"
    # An untracked e2e test is listed, and its failure fails test-e2e.
    printf 'def test_new() -> None:\n    assert False\n' > tests/e2e/test_new_untracked.py
    want="$(printf '%s\n' pkg/test_checkout_e2e.py tests/e2e/test_new_untracked.py tests/e2e/test_old_layout.py)"
    got="$(just e2e-tests)"
    [ "$got" = "$want" ] || fail "e2e-tests picked the wrong files; want: $want; got: $got"
    if just test-e2e >/dev/null 2>&1; then fail "test-e2e passed although an e2e test failed"; fi
    rm tests/e2e/test_new_untracked.py
    just test-e2e >/dev/null 2>&1 || fail "test-e2e failed although every e2e test passes"
    echo "✅ agent-baseline: rules, e2e scope, semgrep gate, e2e selection, and test-e2e OK"

# Full validation of rule files
[group('gate')]
validate: semgrep-test meta-semgrep

# The small checks in one job (docs/agents/ci-speed.md, "Shape"; ADR-0089):
# shellcheck over every tracked *.sh outside emulator/ (the list `just check`
# uses), actionlint over every workflow, and the semgrep rules' own tests.
# Each checker runs to the end; the recipe lists every failure, then fails.
# shellcheck, actionlint and the semgrep rule tests, every failure listed
[doc('Check: shellcheck, actionlint and semgrep rule tests, all failures listed')]
[group('gate')]
[script]
small-checks:
    set -uo pipefail
    failed=()
    echo '🔎 shellcheck (every tracked *.sh outside emulator/)'
    git ls-files -z '*.sh' ':!emulator' | xargs -0 -r shellcheck || failed+=(shellcheck)
    echo '🔎 actionlint (every workflow)'
    actionlint || failed+=(actionlint)
    echo '🔎 semgrep rules against their own fixtures'
    just semgrep-test || failed+=(semgrep-test)
    if [ "${#failed[@]}" -gt 0 ]; then
      echo "❌ small checks failed: ${failed[*]}" >&2
      exit 1
    fi
    echo '✅ small checks passed'

# The commit is the pin: `go install` takes exactly this source, and Go's
# checksum database refuses other bytes for it. Move it together with the
# core-shell-gate skill (dump/harness/skill-lock.json).
CORE_SHELL_GATE_TOOL := "github.com/hironow/skills/core-shell-gate/assets/core-shell-gate@cc17eda0258561db323460e9b3dc88d389148dce"

# The core/shell gate (docs/cli-gates.md); `just core-shell-gate check` judges the
# targets that do not pass yet too. Not `go run`: it turns the checker's exit code
# 2 (cannot judge) into 1, and the script wants the path and hash of one executable.
[doc('Check: judge the core/shell targets that have to pass, and find code outside them')]
[group('gate')]
[script]
[unix]
core-shell-gate mode="check-required":
    set -euo pipefail
    bin="$(mktemp -d)"
    trap 'rm -rf "$bin"' EXIT
    # mise sets GOBIN, so this one goes behind it.
    mise exec -- env GOWORK=off GOFLAGS= GOTOOLCHAIN=local GOBIN="$bin" go install {{ quote(CORE_SHELL_GATE_TOOL) }}
    export CORE_SHELL_GATE="$bin/core-shell-gate"
    CORE_SHELL_GATE_SHA256="$(shasum -a 256 "$CORE_SHELL_GATE" | cut -d' ' -f1)"
    export CORE_SHELL_GATE_SHA256
    {{ UV_RUN }} python scripts/cli_boundary.py {{ quote(mode) }}

# Install: setup tools via mise
[group('setup')]
install:
    # Install tools via mise (versions are managed in config/mise/config.toml)
    mise install

# Install and verify shared review/search/query/process tools from this checkout.
# Select only these tools; leave the live global config and other tools alone.
# Ordinary recipe lines use windows-shell's Git Bash PATH correction on Windows.
CLI_TOOLS_MISE := "env MISE_GLOBAL_CONFIG_FILE=" + quote(justfile_directory() / "config/mise/config.toml") + " mise -C /"
# mq publishes no Intel macOS binary; keep the other tools installable there.
CLI_TOOLS_MQ := if os() + "-" + arch() == "macos-x86_64" { "" } else { "github:harehare/mq" }

# Install the CLI tools the agent instructions use (hunk, rg, fd, sd, mq, witr, jq, yq, fq) and print their versions
[group('setup')]
cli-tools-install:
    {{ CLI_TOOLS_MISE }} install hunk ripgrep fd sd {{ CLI_TOOLS_MQ }} witr aqua:jqlang/jq aqua:mikefarah/yq aqua:wader/fq
    {{ CLI_TOOLS_MISE }} exec hunk -- hunk --version
    {{ CLI_TOOLS_MISE }} exec ripgrep -- rg --version
    {{ CLI_TOOLS_MISE }} exec fd -- fd --version
    {{ CLI_TOOLS_MISE }} exec sd -- sd --version
    if [ -n "{{ CLI_TOOLS_MQ }}" ]; then {{ CLI_TOOLS_MISE }} exec {{ CLI_TOOLS_MQ }} -- mq --version; else echo 'mq unavailable: no Intel macOS prebuilt binary; other tools remain installed.'; fi
    {{ CLI_TOOLS_MISE }} exec witr -- witr --version
    {{ CLI_TOOLS_MISE }} exec aqua:jqlang/jq -- jq --version
    {{ CLI_TOOLS_MISE }} exec aqua:mikefarah/yq -- yq --version
    {{ CLI_TOOLS_MISE }} exec aqua:wader/fq -- fq --version

# Harden: write machine-local supply-chain guards (npm min-release-age, uv
# exclude-newer, go proxy). Idempotent; not tracked.
[doc('Harden: write machine-local supply-chain guards (npm, uv, go proxy)')]
[group('setup')]
harden-env:
    bash scripts/harden_env.sh

# WSL: advise on /etc/wsl.conf. Detects WSL, checks the interop/systemd keys
# against config/wsl/wsl.conf, and prints the sudo apply + `wsl --shutdown`
# reload steps. Advisory only — /etc/wsl.conf is root-owned and its reload
# needs a Windows-side restart, so this never self-applies.
[doc('WSL: advise on /etc/wsl.conf; advisory only, never self-applies')]
[group('setup')]
[linux]
[script]
wsl-conf:
    set -euo pipefail
    if ! grep -qi microsoft /proc/sys/kernel/osrelease 2>/dev/null; then
      echo "ℹ️  Not running under WSL (kernel: $(uname -r)); nothing to do."
      exit 0
    fi
    tmpl="config/wsl/wsl.conf"
    conf="/etc/wsl.conf"
    echo "🪟 Recommended WSL settings (${tmpl}):"
    sed 's/^/    /' "${tmpl}"
    echo
    _present() { [ -f "${conf}" ] && grep -qE "$1" "${conf}"; }
    missing=0
    if _present '^[[:space:]]*appendWindowsPath[[:space:]]*=[[:space:]]*false'; then
      echo "✅ appendWindowsPath=false present in ${conf}"
    else
      echo "⚠️  ${conf} missing 'appendWindowsPath=false' ([interop])"
      missing=1
    fi
    if _present '^[[:space:]]*systemd[[:space:]]*=[[:space:]]*true'; then
      echo "✅ systemd=true present in ${conf}"
    else
      echo "⚠️  ${conf} missing 'systemd=true' ([boot])"
      missing=1
    fi
    if [ "${missing}" -eq 0 ]; then
      echo "✅ ${conf} already hardened."
      exit 0
    fi
    echo
    echo "Apply (root-owned; needs your sudo password). Add the missing keys,"
    echo "preserving any existing '[user] default=<you>' line:"
    echo "  sudoedit ${conf}"
    echo "Then reload from Windows PowerShell (a full WSL restart):"
    echo "  wsl --shutdown"

# WSL: advise on the Windows-side %USERPROFILE%\.wslconfig. Diffs the
# recommended keys (config/wsl/wslconfig) against the live file and prints
# the apply + `wsl --shutdown` reload steps. Advisory only — the reload
# stops the self-hosted runner distro (ADR 0035), so this never self-applies.
# sparseVhd / vmIdleTimeout are deliberately absent from the template; the
# template's header says why.
[doc('Advise on the Windows-side .wslconfig (preview + apply steps, never self-applies)')]
[group('setup')]
[windows]
wslconfig:
    bash scripts/wslconfig_conf.sh

# Deploy: symlink dotfiles to home and install plugins
# Windows native (MSYS/MINGW/CYGWIN) gets a cross-platform subset only
# (starship.toml + gitignore-global). zsh/sheldon/tmux/ghostty/fzf-tab
# are Unix-only and are skipped. See ADR 0018.
# Linewise wrapper (NOT a shebang recipe): shebang recipes bypass
# `set windows-shell` and resolve `env bash` to WSL's System32 bash from
# PowerShell (tests/unit/test_deploy_clean_linewise.py guards this).
[doc('Deploy: symlink dotfiles to home and install plugins')]
[group('setup')]
deploy:
    @bash scripts/deploy.sh

# GitHub's settings for the commit queue. `tbd apply-github` also turns pull
# requests and Dependabot's security updates off, lets no Dependabot branch in,
# and accepts a stale pull request; this repository decided otherwise (ADR-0105),
# so every run sets those again. Agents read the issues, so only collaborators
# open them; GitHub offers that setting through GraphQL only.
[doc('Setup: apply the GitHub settings of the commit queue (admin only; ADR-0105)')]
[group('setup')]
[script]
tbd-apply-github:
    set -euo pipefail
    repo='repos/{owner}/{repo}'
    change_ruleset() { # <name> <jq filter over the ruleset>
      local id
      id="$(gh api "$repo/rulesets" --jq ".[] | select(.name == \"$1\") | .id")"
      [ -n "$id" ] || { echo "no ruleset $1" >&2; return 1; }
      gh api "$repo/rulesets/$id" --jq "{name, target, enforcement, bypass_actors, conditions, rules} | $2" |
        gh api -X PUT "$repo/rulesets/$id" --input - --silent
    }
    bash .tbd/bin/tbd apply-github
    echo '--- ADR-0105 ---'
    gh api -X PATCH "$repo" -F has_pull_requests=true --silent
    gh api -X PUT "$repo/automated-security-fixes" --silent
    change_ruleset tbd-no-other-branches '.conditions.ref_name.exclude += ["refs/heads/dependabot/**/*"]'
    change_ruleset tbd-trunk '(.rules[] | select(.type == "required_status_checks") | .parameters.strict_required_status_checks_policy) = true'
    gh api graphql --silent -f id="$(gh api "$repo" --jq .node_id)" -f query='
      mutation($id: ID!) {
        updateRepository(input: {repositoryId: $id, issueCreationPolicy: COLLABORATORS_ONLY}) {
          clientMutationId
        }
      }'
    # `tbd apply-github` ends with 0 even when it could not make a ruleset.
    gh api "$repo/rules/branches/main" --jq '
      if any(.[]; .type == "required_status_checks"
        and .parameters.strict_required_status_checks_policy
        and any(.parameters.required_status_checks[]; .context == "tbd-verify" and .integration_id == 15368))
      then empty else error("main accepts a commit that tbd-verify did not pass") end'
    echo 'Pull requests, security updates and Dependabot branches are on. main refuses a stale pull request, and only collaborators open issues.'

# Restore declared Pi packages, install the dotfiles Pi extensions (Jev, rtk), remove retired ones.
[group('agents')]
pi-extensions-install: jev-build
    @output/jev/jev pi install

# Build the Jev launcher. `j-cc`, `j-pi`, the Claude worker hook and the Pi
# Codex agents all run this binary, so it is built before anything installs it
# into an agent home.
[doc('Build the Jev launcher into output/jev/')]
[group('agents')]
jev-build:
    @cd tools/jev && CGO_ENABLED=0 GOTOOLCHAIN=local mise exec -- go build -trimpath -o ../../output/jev/ .

# One Jev command, with the binary built first (`just jev pi egm-required-paths`).
[doc('Run one command of the Jev launcher')]
[group('agents')]
jev *args: jev-build
    @output/jev/jev {{ args }}

# CI audit (docs/agents/ci-speed.md): where each CI job's time goes, as p50/p95
# seconds over the last completed runs (every attempt) of the named workflow
# files, and per push when its last job finished and how many runner seconds it
# used. Waiting is a job's started time minus its created time, so a
# job that `needs` another is not charged for the wait. The report names the
# step it counted as running; --recipe-step "JOB=STEP" names it where the
# longest step is not the recipe, for the jobs of that name in every workflow
# read. Reads GitHub through the `gh` CLI (log in first). Without a workflow
# file it reads the commit queue, whose run holds the jobs of every check, and
# what runs on main after a land.
#   just ci-audit                            # last 150 runs of each
#   just ci-audit --runs 50 tbd-queue.yaml   # what a change waits for
# Where CI time goes, per job and per push, at p50 and p95
[doc('Where CI time goes, per job and per push, at p50 and p95')]
[group('test')]
[positional-arguments]
[script]
ci-audit *args:
    set -euo pipefail
    args=("$@")
    case "${1:-}" in -h|--help) printf '%s\n' 'usage: just ci-audit [--repo OWNER/REPO] [--runs N] [--event E] [--branch B] [--recipe-step JOB=STEP] [WORKFLOW.yaml...] (read-only)' '  --recipe-step names the running step of JOB in every workflow that has a job of that name'; exit 0 ;; esac
    named=0 steps=0 explicit_repo=0
    for a in "${args[@]}"; do
      case "$a" in *.yaml) named=1 ;; --recipe-step) steps=1 ;; --repo|--repo=*) explicit_repo=1 ;; esac
    done
    # The unit extras job runs two recipe steps: running is their span. Its name
    # is longer where the queue calls its workflow.
    # In front: Go's flag package stops at the first workflow name.
    if [ "$steps" -eq 0 ]; then
      for job in "unit extras (Python 3.14 corpora, real Go)" "unit-test / unit extras (Python 3.14 corpora, real Go)"; do
        args=(
          --recipe-step "$job=Command guard, payload, and tool-hooks corpora on Python 3.14"
          --recipe-step "$job=Agent-hook's real Go tests, with the module's Go"
          "${args[@]}"
        )
      done
    fi
    if [ "$named" -eq 0 ]; then
      args+=(tbd-queue.yaml tbd-trunk.yaml)
    fi
    if [ "$explicit_repo" -eq 0 ]; then
      repo="$(gh repo view --json nameWithOwner --jq .nameWithOwner)"
      args=(--repo "$repo" "${args[@]}")
    fi
    mise exec -- go -C tools/ci-audit run . jobs "${args[@]}"

# CI audit: prove that the shards of a split test run together ran every test once
# (docs/agents/ci-speed.md "Shards"). Pass the collected list of the whole suite
# and one JUnit report per shard; add --durations-out FILE to write the balance
# data for the next split. Fails on a missing, unexpected or doubled test, on a
# shard that ran nothing, and when the slowest shard is over 1.5 times the mean.
#   just ci-shard-check --collected all.txt --junit 1.xml --junit 2.xml --junit 3.xml
# Prove that test shards ran every collected test once
[doc('Prove that test shards ran every collected test once')]
[group('test')]
[positional-arguments]
[script]
ci-shard-check *args:
    set -eu
    case "${1:-}" in -h|--help) printf '%s\n' 'usage: just ci-shard-check --collected FILE --junit FILE [--durations-in FILE] [--durations-out FILE [--dry-run]] [--max-imbalance X]'; exit 0 ;; esac
    export DOTFILES_CLI_CWD={{ quote(invocation_directory()) }}
    mise exec -- go -C tools/ci-audit run -exec "bash ../../scripts/just_cli_cwd.sh" . shards "$@"

# Without arguments: every declared Claude plugin marketplace, EGM, Pi package
# and skill with its newest version. With a name: move that one (newest, or the
# given version) and install it here. Declared items skip the 7-day wait; new
# ones are added by hand. Commit and PR stay manual (ADR 0074).
# Show or move the versions of declared agent plugins and skills
[doc('Show or move the versions of declared agent plugins and skills')]
[group('agents')]
[positional-arguments]
[script]
agent-bump *args:
    set -eu
    case "${1:-}" in -h|--help) printf '%s\n' 'usage: just agent-bump [--root DIR] [--dry-run] [NAME [VERSION]]'; exit 0 ;; esac
    export DOTFILES_CLI_CWD={{ quote(invocation_directory()) }}
    mise exec -- go -C tools/agent-bump run -exec "bash ../../scripts/just_cli_cwd.sh" . --root {{ quote(justfile_directory()) }} "$@"

# Install the Claude Code plugins every Claude home shares
# (dump/harness/claude-plugins.json; ADR 0048, ADR 0056).
# `just deploy` already runs this. --check: report only.
[doc('Install the Claude Code plugins every Claude home shares')]
[group('agents')]
claude-plugins-install *args: doctor-build
    @output/doctor/agent-plugins claude {{ args }}

# Codex and Antigravity have no declaration of their own: this follows the Pi
# pin of EGM (Codex's marketplace at the same tag, Antigravity from the verified
# Pi bundle) and skips a CLI that is not installed. `just deploy` runs it after
# the Pi step. --check: report what Codex lacks.
# Install the plugins dotfiles gives Codex and Antigravity (EGM)
[doc('Install the plugins dotfiles gives Codex and Antigravity (EGM)')]
[group('agents')]
codex-agy-plugins-install *args: doctor-build
    @output/doctor/agent-plugins codex-agy {{ args }}

# Register headroom's MCP server (headroom_compress / _retrieve / _stats) in
# every Claude home, with its egress switches pinned on the server itself.
# Through `claude mcp add --scope user`, so Claude Code owns its own
# .claude.json. `just deploy` already runs this. --check: report only.
[doc('Register the headroom MCP server in every Claude home')]
[group('agents')]
headroom-mcp-register *args: doctor-build
    @output/doctor/agent-plugins headroom-mcp {{ args }}

# dump/harness/mcp-servers.json, through each agent's own `mcp add` (ADR 0087).
# Prints how to set up what a run cannot: a server that needs an API key, and
# in Codex one that needs a sign-in. `just deploy` already runs this.
# --check: report only.
# Register the declared MCP servers with Claude, Codex, Pi and Antigravity
[doc('Register the declared MCP servers with Claude, Codex, Pi and Antigravity')]
[group('agents')]
agent-mcp-install *args: doctor-build
    @output/doctor/agent-plugins mcp {{ args }}

# After an rtk upgrade (doctor's rtk-pi-extension WARN): re-vendor rtk's own
# Pi extension into config/pi/extensions/rtk.ts, header kept, body verbatim.
# Re-vendor config/pi/extensions/rtk.ts from the installed rtk
[doc('Re-vendor the rtk Pi extension from the installed rtk')]
[group('agents')]
rtk-pi-refresh: jev-build
    @output/jev/jev pi refresh-rtk

# CI has no mise and sets DOTFILES_BUN=bun (ADR-0079).
BUN := env("DOTFILES_BUN", "mise x -- bun")

[doc('Install the pinned JS/TS dev dependencies the gate needs')]
[group('setup')]
js-install:
    @{{ BUN }} install --frozen-lockfile --ignore-scripts

# Explicit tracked paths keep untracked directories and submodule contents out of oxlint.
JS_TRACKED := replace(JS_FILES, " ':!vendor/**'", "")

# Lint every tracked JS/TS file that is ours with oxlint: all seven categories
# are errors (.oxlintrc.json names what it ignores and why).
[doc('Lint: every tracked JS/TS file of ours with oxlint')]
[group('lint')]
js-lint: js-install
    git ls-files -z -- {{ JS_TRACKED }} | xargs -0 -r {{ BUN }}x --no-install oxlint

# Type check the files tsconfig.json includes. --no-script: a package.json
# `check` script would otherwise run instead of the type checker.
[doc('Type check the files tsconfig.json includes')]
[group('lint')]
js-typecheck: js-install
    {{ BUN }} check --no-script

# Build the Pi extensions the way Pi loads them (output is thrown away). The
# output must not name Pi's package: an extension imports it for types only.
[doc('Build the Pi extensions the way Pi loads them (output thrown away)')]
[group('setup')]
js-build:
    @tmp="$(mktemp -d)"; trap 'rm -rf "$tmp"' EXIT; {{ BUN }} build config/pi/extensions/jev-sonnet-fallback.ts config/pi/extensions/rtk.ts --target=bun --outdir="$tmp" --external '@earendil-works/pi-coding-agent' && if grep -rq '@earendil-works/' "$tmp"; then echo 'js-build: the build output imports @earendil-works/ at run time' >&2; exit 1; fi

# Run every bun:test suite. One shard and no --changed: the suite takes under a
# second. Add shards (bun test --shard, --timings) when it no longer fits the
# two-minute target.
[doc('Run every bun:test suite')]
[group('test')]
js-test: js-install
    {{ BUN }} test ./tests/unit/

# The Pi extension gate: build, then test.
[group('test')]
pi-jev-test: js-build js-test

# Live check of the Claude worker hook. Run after the Claude usage limit resets.
# Exit 0 pass, 1 fail (defect), 2 blocked (usage limit or not logged in),
# 3 partial (works, but the effort could not be confirmed).
[doc('Live check of the Claude worker hook; run after the usage limit resets')]
[group('agents')]
jev-claude-verify: jev-build
    output/jev/jev verify claude

# Live check of Jev's per-worker effort in Pi (j-pi): one print-mode session
# launches a worker; the verdict comes from pi-subagents' worker meta.
# Exit 0 pass, 1 fail, 2 blocked (no key / extension / usage limit), 3 partial.
[doc('Live check of the Jev per-worker effort in Pi')]
[group('agents')]
jev-pi-verify: jev-build
    output/jev/jev verify pi

# Live check that j-cc's session and its workers go through headroom: a
# dedicated proxy logs the requests; one print-mode session launches a worker
# (claude), the Codex worker runner runs (codex), and one session's Bash goes
# through rtk as well (rtk). Targets: claude codex rtk (default: all).
# Exit 0 pass, 1 fail, 2 blocked (no key / headroom / usage limit / no worker).
[doc('Live check that j-cc sessions and workers go through headroom')]
[group('agents')]
jev-headroom-verify *target: jev-build
    output/jev/jev verify headroom {{ target }}

# Measure what headroom's compressor does to four byte-identical payloads, via
# a real `headroom mcp serve` + headroom_compress call. Reproduces the table in
# the headroom spoke, so re-run it after a headroom bump and update that table
# if a ratio moved. Deliberately not in `just ci` (it starts a live server);
# the unit tests of tools/headroom-compress-measure pin the payloads instead.
[doc('Measure what the headroom compressor does, via a live server')]
[group('agents')]
headroom-compress-measure *executable:
    @DOTFILES_CLI_CWD={{ quote(invocation_directory()) }} mise exec -- go -C tools/headroom-compress-measure run -exec "bash ../../scripts/just_cli_cwd.sh" . {{ executable }}

# Open the savings dashboard of the headroom proxy j-cc started (plain
# `headroom dashboard` opens port 8787, where j-cc never runs it).
[doc('Open the savings dashboard of the headroom proxy j-cc started')]
[group('agents')]
headroom-dashboard: jev-build
    output/jev/jev headroom dashboard

# Sync: distribute the hub-and-spoke agent instructions to agent home dirs.
#   ROOT_AGENTS.md (base) -> codex/AGENTS.md, gemini/GEMINI.md, claude/AGENTS.md
#   ROOT_CLAUDE.md (overlay, @AGENTS.md) -> claude-family/CLAUDE.md
#   ROOT_AGENTS_docs_agents_*.md (spokes) -> <agent>/docs/agents/* (abs refs)
#   ROOT_AGENTS_hooks_*.sh + .claude/settings.hooks.json -> claude-family settings.json
#     and Codex hooks.json (rendered from the same source)
#   .claude/settings.shared.json -> claude-family settings.json (env owned
#     wholesale + curated top-level keys upserted; machine-local env -> settings.local.json)
# Default scope = .claude only. Pass targets to widen:
#   just sync-agents               -> ~/.claude only
#   just sync-agents a b           -> + ~/.claude-work-a, ~/.claude-work-b
#   just sync-agents all           -> every defined agent
# Aliases: p=claude, a/b/c/d=work-a..d, g=gemini, x=codex
# Skills are never synced here: the bunx skills CLI owns the store and
# `just skills-place` / `skills-update` fill the homes (ADR 0043).
# Prompt-free by design: non-tty prompts silently skipped CHANGED files,
# which made "sync completed" lie. Inspect with sync-agents-preview first;
# full replace incl. orphan removal is the explicit sync-agents-override.
# Sync (apply, no prompts): dotfiles → agent homes; preview first to inspect
[doc('Sync (apply, no prompts): dotfiles to agent homes; preview first')]
[group('agents')]
sync-agents *args:
    @{{ UV_RUN }} scripts/sync_agents.py --yes {{ args }}

# Scaffold: copy the agent-baseline template (per-repo enforcement: just check
# gate, check-only hk hooks, quality-gate CI, agentcore semgrep rules) into a
# target repo, then enable its git hooks (`just install-hooks` there). NOT applied to this repo (dotfiles
# uses hk + its own CI/.semgrep). See templates/agent-baseline/README-agents-setup.md.
[doc('Scaffold: copy the agent-baseline template into a target repo')]
[group('agents')]
[script]
scaffold-agent-baseline dir:
    set -euo pipefail
    src="{{ justfile_directory() }}/templates/agent-baseline"
    dest="{{ dir }}"
    [ -d "$dest" ] || { echo "❌ target dir does not exist: $dest"; exit 1; }
    echo "📦 Copying agent-baseline scaffold into $dest ..."
    cp -R "$src/." "$dest/"
    echo "✅ Scaffold copied. Next: cd '$dest' && just install-hooks"

# Sync (preview): show what would be synced without making changes
[group('agents')]
sync-agents-preview *args:
    @{{ UV_RUN }} scripts/sync_agents.py --preview {{ args }}

# Sync (override): full replace — dotfiles wins, orphans removed, no prompts
[group('agents')]
sync-agents-override *args:
    @{{ UV_RUN }} scripts/sync_agents.py --override {{ args }}

# Verify deployed agent-home instruction files have no dead file references
# (run after sync-agents; environment-dependent, so not part of `ci`)
[doc('Check: deployed agent instruction files have no dead file references')]
[group('agents')]
check-agent-refs *homes:
    @DOTFILES_CLI_CWD={{ quote(invocation_directory()) }} mise exec -- go -C tools/agent-home-refs run -exec "bash ../../scripts/just_cli_cwd.sh" . {{ homes }}

# Import only: target -> dotfiles. No forward sync, no orphan removal.
# Default scope = .claude only. Pass targets to widen (same aliases as sync-agents).
# Every selected agent becomes an import source — is_import_source flag is ignored.
#   just import-agents              -> from ~/.claude only
#   just import-agents a b          -> from ~/.claude-work-a + b
# just import-agents all          -> from every defined agent
[doc('Import only: agent home to dotfiles, no forward sync or orphan removal')]
[group('agents')]
import-agents *args:
    @{{ UV_RUN }} scripts/sync_agents.py --import-only {{ args }}

# Import only (preview): show what would be imported without writing
[group('agents')]
import-agents-preview *args:
    @{{ UV_RUN }} scripts/sync_agents.py --import-only --preview {{ args }}

# Sync the canonical check-scope hook (plugins/_shared/check-scope.sh) into
# each auto-loop plugin. The per-plugin copies are what the marketplace
# distributes; always edit the canonical, then run this.
# tests/unit/test_plugin_check_scope.py gates drift in `ci`.
[doc('Sync the canonical check-scope hook into each auto-loop plugin')]
[group('agents')]
sync-plugin-scope-hook:
    @for p in autoresearch autodesign autoreview; do \
        cp plugins/_shared/check-scope.sh "plugins/$p/hooks/scripts/check-scope.sh"; \
    done
    @echo '✅ check-scope.sh synced into autoresearch / autodesign / autoreview'

# Clean: remove deployed dotfiles (~/.zshrc, ~/.config/sheldon/plugins.toml, ~/.config/starship.toml)
# Windows native (MSYS/MINGW/CYGWIN) only removes the subset that `deploy` placed
# (starship.toml + git ignore); Unix-only artifacts are not touched. See ADR 0018.
# Linewise wrapper (NOT a shebang recipe): see deploy above / ADR 0018 guard
# in tests/unit/test_deploy_clean_linewise.py.
[doc('Clean: remove deployed dotfiles from home')]
[group('setup')]
clean:
    @bash scripts/clean.sh

# Clean cache: remove zsh-related caches (compinit, fzf, zoxide, kubectl, sheldon)
[group('setup')]
[unix]
clean-cache:
    @echo "==> Remove zsh caches..."
    rm -vrf ~/.cache/zsh/
    rm -vrf ~/.zcompdump*
    rm -vrf ~/.local/share/sheldon/
    rm -vrf ~/.local/share/fzf-tab/

# Clean all: remove both dotfiles and caches (Windows path: `just clean`, ADR 0018 subset)
[group('setup')]
[unix]
clean-all: clean clean-cache

# ------------------------------
# Disk GC — stop the host/runner disk ratchet (ADR 0035)
# ------------------------------

# Status: is the disk GC actually collecting? Shows the Windows and WSL legs
# together — timer/task/autostart state, whether the job hook is a path the
# runner will accept, and whether it was rejected in recent jobs. Read-only
# (ADR 0035). Runner hosts only, hence [windows, linux].
[doc('Is the disk GC actually collecting? Both runner legs, read-only')]
[group('runner')]
[linux]
[windows]
status: _disk-gc-build doctor-build
    @output/disk-gc/disk-gc status
    @echo '--- AI tooling (rtk / headroom / hooks) ---'
    -@output/doctor/doctor --only ai-tools

# Disk: report host cache sizes + free space. Measures only, never deletes.
[doc('Report host cache sizes + free space (measures only, never deletes)')]
[group('runner')]
disk-report: _disk-gc-build
    @output/disk-gc/disk-gc caches report

# Disk: reclaim regenerable host caches (mise stale versions, bun/uv/cargo,
# npm). Toolchains and project data are out of scope. Each leg stops before
# any deletion while its runner has a job (the caches are shared with CI).
[doc('Reclaim regenerable host caches (mise/bun/uv/cargo/npm) — skips while a runner job is executing')]
[group('runner')]
disk-gc: _disk-gc-build
    @output/disk-gc/disk-gc caches clean

# Build the disk GC, and on Windows also the Linux binary that its WSL leg
# runs. Not `go run`: that starts the program from the Go build cache, which
# disk-gc deletes, and turns every exit code into 1.
[private]
_disk-gc-build:
    @cd tools/disk-gc && CGO_ENABLED=0 GOTOOLCHAIN=local mise exec -- go build -trimpath -o ../../output/disk-gc/ .
    @if [ "{{ os() }}" = windows ]; then cd tools/disk-gc && CGO_ENABLED=0 GOTOOLCHAIN=local GOOS=linux mise exec -- go build -trimpath -o ../../output/disk-gc/disk-gc-linux . ; fi

# Disk: collect individually eligible Podman images/containers older than 2h,
# plus apt/journal data. Build/mount-cache reclamation is intentionally omitted.
# Skips itself while a job is executing. On Windows it sweeps the runner in
# the WSL distro as well, with the build of this checkout.
[doc('Collect the self-hosted runner disks now (2h retention, job-safe)')]
[group('runner')]
[linux]
[windows]
runner-gc: _disk-gc-build
    @output/disk-gc/disk-gc runner

# Disk: install the runner GC mechanism inside WSL (hourly timer +
# job-completed hook + journald cap) and, on Windows, the
# 'dotfiles-wsl-autostart' logon task that restarts the distro's systemd
# (runner + GC timer) after a reboot. Idempotent; re-run after a change of
# tools/disk-gc to copy the new build. Root-owned, so it runs via
# `wsl -u root` on Windows.
[doc('Install runner GC (timer + job hook) and the WSL logon autostart')]
[group('runner')]
[linux]
[windows]
runner-gc-install: run-hidden-build _disk-gc-build
    bash scripts/install_runner_gc.sh

# Runner: build run-hidden, the launcher dotfiles' Windows scheduled tasks
# start: the task's program runs with no console window, and its exit code
# reaches the task's last result. -H=windowsgui, because a console-subsystem
# launcher would open the very window it avoids. Elsewhere there is nothing
# to build. docs/runbook/windows-host.md.
[doc('Build run-hidden (Windows: the windowless launcher the scheduled tasks start)')]
[group('runner')]
run-hidden-build:
    @if [ "{{ os() }}" = windows ]; then cd tools/run-hidden && CGO_ENABLED=0 GOTOOLCHAIN=local mise exec -- go build -trimpath -ldflags=-H=windowsgui -o ../../output/run-hidden/run-hidden.exe . ; fi

# Runner: install/repair the native Windows runner SERVICE (LocalSystem,
# delayed-auto, failure recovery, Machine PATH onion check). Idempotent;
# re-enables a Disabled service in place. Self-elevates via UAC. No
# -NonInteractive here - it would break the UAC/console interaction.
# Root override: RUNNER_WIN_ROOT (default %USERPROFILE%ctions-runner-win).
[doc('Install/repair the native Windows runner service (UAC self-elevating)')]
[group('runner')]
[windows]
runner-svc-install:
    powershell.exe -NoProfile -ExecutionPolicy Bypass -File scripts/install_runner_svc_win.ps1

# Runner: switch the native runner to INTERACTIVE mode (logon task running
# run.cmd in the user's session). GUI e2e / user-profile jobs need this -
# a LocalSystem service runs in Session 0 where WebView2 cannot draw.
# Stops + Disables the service; UAC self-elevating; refuses mid-job.
[doc('Run the native runner interactively at logon (GUI-capable; disables the service)')]
[group('runner')]
[windows]
runner-mode-interactive: run-hidden-build
    powershell.exe -NoProfile -ExecutionPolicy Bypass -File scripts/runner_mode_win.ps1 -Mode interactive

# Runner: switch back to SERVICE mode (delayed-auto; headless boxes only -
# Session 0 cannot run GUI e2e). Removes the logon task.
[doc('Run the native runner as a service again (headless; removes the logon task)')]
[group('runner')]
[windows]
runner-mode-service:
    powershell.exe -NoProfile -ExecutionPolicy Bypass -File scripts/runner_mode_win.ps1 -Mode service

# Runner: (re)install the watchdog for the INTERACTIVE runner - a per-user
# task that re-fires the logon task every 5 min when Runner.Listener is gone
# (lived 2026-09-03: listener died silently, box offline until the next
# logon). Unelevated; `runner-mode-interactive` installs it too. ADR 0042.
[doc('Install the interactive-runner watchdog task (re-fires the logon task when the listener dies)')]
[group('runner')]
[windows]
runner-watchdog-install: run-hidden-build
    powershell.exe -NoProfile -ExecutionPolicy Bypass -File scripts/runner_watchdog_win.ps1 -Install

# Runner: restart the native Windows runner service (self-elevates via UAC;
# refuses while a job is executing - Runner.Worker guard).
[doc('Restart the native Windows runner service (job-safe, UAC self-elevating)')]
[group('runner')]
[windows]
runner-svc-restart:
    powershell.exe -NoProfile -ExecutionPolicy Bypass -File scripts/restart_runner_svc_win.ps1

# Disk: the -Force escape hatch for the zombie state (`just status` GitHub
# section): the plain restart is refused while Runner.Worker lives, which is
# exactly what a hung, cancellation-ignoring job looks like. This KILLS that
# in-flight job — use it only after deciding the job is lost anyway.
[doc('Force-restart the native Windows runner service (KILLS an in-flight job)')]
[group('runner')]
[windows]
runner-svc-restart-force:
    powershell.exe -NoProfile -ExecutionPolicy Bypass -File scripts/restart_runner_svc_win.ps1 -Force

# Disk: diagnose a WSL distro stuck on the read-only overlay fallback (ext4
# corruption) and print the exact e2fsck repair runbook. Advisory only —
# repair needs Administrator + `wsl --shutdown` (runner goes offline).
[doc('Disk: diagnose a WSL distro stuck read-only and print the repair runbook')]
[group('runner')]
[windows]
wsl-fsck:
    bash scripts/wsl_fsck.sh

# Disk: report WSL vhdx slack and print the compaction steps. Advisory only —
# compaction needs Administrator + a full `wsl --shutdown` (runner goes
# offline), so it is never self-applied. See ADR 0035.
[doc('Report WSL vhdx slack + compaction steps (advisory, never self-applied)')]
[group('runner')]
[windows]
wsl-compact:
    bash scripts/wsl_compact.sh

# Clean work env: reset a claude-work-X directory (remove synced skills/commands/agents, empty CLAUDE.md)
# Usage: just clean-work-env d
[doc('Clean: reset a claude-work-X directory (synced files and CLAUDE.md)')]
[group('agents')]
[script]
clean-work-env target:
    set -eu -o pipefail
    case "{{ target }}" in
      a) config_dir="$HOME/.claude-work-a" ;;
      b) config_dir="$HOME/.claude-work-b" ;;
      c) config_dir="$HOME/.claude-work-c" ;;
      d) config_dir="$HOME/.claude-work-d" ;;
      *) echo "ERROR: unknown target '{{ target }}'. Use: a, b, c, d"; exit 1 ;;
    esac
    if [ ! -d "$config_dir" ]; then
      echo "❌ $config_dir does not exist"
      exit 1
    fi
    echo "🧹 Cleaning $config_dir ..."
    echo "--- Emptying CLAUDE.md ---"
    : > "$config_dir/CLAUDE.md"
    echo "--- Removing skills/ ---"
    rm -rf "$config_dir/skills"
    echo "--- Removing commands/ ---"
    rm -rf "$config_dir/commands"
    echo "--- Removing agents/ ---"
    rm -rf "$config_dir/agents"
    echo "--- Removing plans/ ---"
    rm -rf "$config_dir/plans"
    echo "--- Removing session-env/ ---"
    rm -rf "$config_dir/session-env"
    echo "--- Removing shell-snapshots/ ---"
    rm -rf "$config_dir/shell-snapshots"
    echo "✅ $config_dir cleaned (plugins, projects, history preserved)"

# Dump: write per-host package manifests into dump/<host>/ (ADR 0030).
# Host alias comes from DOTFILES_HOST or dump/.host (see: just set-host).
# Mac/Linux: brew bundle + gcloud components (per-host) + gitignore-global (shared).
# Windows native (MSYS/MINGW/CYGWIN): scoop export (record-only, see ADR 0019).
[doc('Dump: write per-host package manifests into dump/<host>/')]
[group('setup')]
[script]
dump:
    set -eu -o pipefail
    host="$(bash scripts/dump_host.sh resolve-dump)"
    mkdir -p "./dump/$host"
    # Replace a record only from a listing that worked: a failed or empty one
    # (no network, no auth) keeps the previous record and fails loudly.
    # Written beside the records, then moved over them, so a failed write
    # never leaves one truncated.
    work="$(mktemp -d "./dump/$host/.dump.XXXXXX")"
    trap 'rm -rf "$work"' EXIT
    # Not `[ -s ]`: with nothing installed, Homebrew writes an empty line.
    has_text() { grep -qs '[^[:space:]]' "$1"; }
    case "$(uname -s)" in
      MINGW*|MSYS*|CYGWIN*)
        echo "==> Dump scoop manifest for host '$host' (windows subset)..."
        if ! command -v scoop >/dev/null 2>&1; then
          echo "==> scoop not on PATH; cannot dump (install scoop first)" >&2
          exit 1
        fi
        if ! command -v jq >/dev/null 2>&1; then
          echo "==> jq not on PATH; cannot normalize (install jq via scoop first)" >&2
          exit 1
        fi
        if ! scoop export | jq 'select(any(.apps[]; .Name)) | {
          buckets: [.buckets[] | {Name, Source}] | sort_by(.Name),
          apps:    [.apps[]    | {Name, Version, Source}] | sort_by(.Name)
        }' | tr -d '\r' > "$work/scoop.json" || ! has_text "$work/scoop.json"; then
          echo "==> ERROR: scoop, jq or the write failed, or scoop listed no app; dump/$host/scoop.json left as-is" >&2
          exit 1
        fi
        mv "$work/scoop.json" "./dump/$host/scoop.json"
        echo "==> Dump complete (dump/$host/scoop.json; record-only per ADR 0019)"
        exit 0
        ;;
    esac
    # Mac / Linux path. Per-host manifests under dump/$host/; gitignore-global is
    # shared config deployed to every machine, so it stays at dump/ top level.
    # brew is optional on Linux (WSL / mise-managed hosts have no Homebrew):
    # skip the Brewfile dump with a WARN instead of aborting under `set -eu`.
    # Mirrors the Windows-subset branch, which already guards scoop/jq.
    if command -v brew >/dev/null 2>&1; then
      # --no-vscode: Homebrew asks any editor on PATH (code, cursor, ...) for its
      # extensions, and a restore would install VS Code to hold them.
      if ! (cd "$work" && brew bundle dump --no-vscode) || ! has_text "$work/Brewfile"; then
        echo "==> ERROR: brew did not list its packages; dump/$host/Brewfile left as-is" >&2
        exit 1
      fi
      mv "$work/Brewfile" "./dump/$host/Brewfile"
    else
      echo "==> WARN: brew not on PATH; skipping Brewfile dump (dump/$host/Brewfile left as-is)" >&2
    fi
    cp ~/.config/git/ignore "$work/gitignore-global"
    mv "$work/gitignore-global" ./dump/gitignore-global
    if ! {{ GCLOUD_INSTALLED }} > "$work/gcloud" 2>/dev/null || ! has_text "$work/gcloud"; then
      echo "==> ERROR: gcloud did not list its components; dump/$host/gcloud left as-is" >&2
      exit 1
    fi
    if ! sort -u -o "$work/gcloud" "$work/gcloud"; then
      echo "==> ERROR: could not write the gcloud listing; dump/$host/gcloud left as-is" >&2
      exit 1
    fi
    mv "$work/gcloud" "./dump/$host/gcloud"
    echo "==> Dump complete for host '$host' (dump/$host/{Brewfile,gcloud} + shared dump/gitignore-global)"

# Provision only the native Podman 5+ CLI; never initialize or start a machine.
[group('setup')]
[unix]
podman-install:
    bash install.sh --podman-only

# Provision only the native Podman 5+ CLI; never initialize or start a machine.
[group('setup')]
[windows]
podman-install:
    powershell.exe -NoProfile -NonInteractive -ExecutionPolicy Bypass -File bootstrap.ps1 -PodmanOnly

# Setup: record this machine's dump host alias in dump/.host (untracked, ADR 0030).
[group('setup')]
set-host alias:
    bash scripts/dump_host.sh set {{ quote(alias) }}

# ------------------------------
# Tests
# ------------------------------

# Test: require a selected Podman engine; fixtures build the shared JSON graph
# freshly, then exercise actual devcontainer up/exec in a disposable snapshot.
[doc('Test: devcontainer up/exec in a disposable snapshot (needs Podman)')]
[group('test')]
[script]
test:
    set -euo pipefail
    export PODMAN_COMPOSE_PROVIDER=podman-compose
    info="$(podman info --format json)"
    socket="$(printf '%s' "$info" | {{ UV_RUN }} python -c 'import json,sys; print(json.load(sys.stdin)["host"]["remoteSocket"]["path"].removeprefix("unix://"))')"
    export DOTFILES_PODMAN_ENGINE_SOCKET="$socket"
    bash .devcontainer/require-podman-socket.sh
    {{ UV_RUN }} --group dev pytest -v -ra tests/test_just_sandbox.py tests/test_devcontainer.py tests/test_sync_agents.py

# Test (unit): fast host-side unit tests — no containers. Covers sync_agents
# helpers and the agent hook scripts (tests/unit/). Runs as part of `ci`.
# pytest-xdist runs them on every CPU (7 min serial -> under 2 min on a
# 32-thread Windows host); --dist loadgroup keeps each xdist_group on one
# worker so a module-scoped batch runs once. `-n 0` serializes when debugging.
# No .pytest_cache: workers writing it create a temporary directory in the
# checkout that a test's own pytest run could see appear and vanish.
[doc('Test (unit): fast host-side unit tests, no containers')]
[group('test')]
test-unit *args:
    @echo '🧪 Running unit tests (host, no containers)...'
    uvx --with pytest-xdist==3.8.0 --with pytest-split==0.11.0 pytest -q -ra -n auto --dist loadgroup -p no:cacheprovider {{ args }} tests/unit/
    @echo '✅ Unit tests finished.'

# Test (Windows PowerShell 5.1): the launcher of the runner GC (the hourly
# task starts it through powershell.exe) and bootstrap.ps1 on a new machine
# run on 5.1, which reads some input differently from the pwsh 7 that
# test-unit uses. Run their tests on 5.1.
[doc('Test: the GC and bootstrap scripts on Windows PowerShell 5.1')]
[group('test')]
[script]
[windows]
test-windows-powershell:
    set -euo pipefail
    identity="$(powershell.exe -NoProfile -NonInteractive -Command "'{0} {1}' -f \$PSVersionTable.PSVersion, \$PSVersionTable.PSEdition")"
    identity="${identity%$'\r'}"
    case "$identity" in
      "5.1."*" Desktop") echo "🧪 Windows PowerShell $identity" ;;
      *) echo "expected Windows PowerShell 5.1 Desktop, got '$identity'" >&2; exit 1 ;;
    esac
    export DOTFILES_TEST_PWSH=powershell.exe
    uvx pytest -q -ra tests/unit/test_runner_gc.py tests/unit/test_bootstrap_ps1.py tests/unit/test_podman_provisioning_ps1.py

# Test (install): mandatory owned-image build from a tracked-only context.
[group('test')]
test-install:
    {{ UV_RUN }} --group dev pytest -q tests/test_install.py

# Self-check: quick, safe health checks with summary
[group('doctor')]
[script]
self-check with_tests="":
    set -u
    echo '🔎 Running self-check...'
    ok=0; warn=0; err=0
    step_ok(){ printf 'OK   %s\n' "$1"; ok=$((ok+1)); }
    step_warn(){ printf 'WARN %s\n' "$1"; warn=$((warn+1)); }
    step_err(){ printf 'ERR  %s\n' "$1"; err=$((err+1)); }

    # just is callable
    if just --version >/dev/null 2>&1; then step_ok 'just available'; else step_err 'just missing'; fi

    # doctor (should return 0; prints its own summary). Build first: doctor
    # itself never compiles, and without a build it reports nothing checked.
    if just doctor-build >/dev/null 2>&1; then step_ok 'doctor build'; else step_err 'doctor build failed'; fi
    doc_out=$(just doctor 2>&1); rc=$?
    printf '%s\n' "$doc_out"
    if [ "$rc" -eq 0 ]; then step_ok 'doctor'; else step_err 'doctor failed'; fi

    # PATH duplicates (treat rc=2 as WARN)
    set +e
    dup_out=$(just validate-path-duplicates 2>&1)
    dup_rc=$?
    # strip the nested `just` wrapper error (exit 2 is by design on findings)
    dup_out=$(printf '%s\n' "$dup_out" | grep -v '^error: recipe .* failed with exit code')
    set -e
    case "$dup_rc" in
      0) step_ok 'path duplicates: none' ;;
      2) printf '%s\n' "$dup_out"; step_warn 'path duplicates: found' ;;
      *) printf '%s\n' "$dup_out"; step_warn 'path duplicates: validator error' ;;
    esac

    # Once requested, the Podman validation is required, never skipped.
    if [ -n {{ quote(with_tests) }} ]; then
      echo '🧪 Running sandbox validate tests...'
      if just test-mark validate; then step_ok 'tests: validate'; else step_err 'tests: validate failed'; fi
    fi

    echo "Self-check summary: ok=$ok warn=$warn err=$err"
    if [ "$err" -gt 0 ]; then exit 1; fi
    :

# Test (by marker): run tests filtered by -m MARKER
[group('test')]
[script]
test-mark marker="":
    set -euo pipefail
    if [ -z {{ quote(marker) }} ]; then
      echo 'Marker is empty. Usage: just test-mark install' >&2
      exit 2
    fi
    export PODMAN_COMPOSE_PROVIDER=podman-compose
    info="$(podman info --format json)"
    socket="$(printf '%s' "$info" | {{ UV_RUN }} python -c 'import json,sys; print(json.load(sys.stdin)["host"]["remoteSocket"]["path"].removeprefix("unix://"))')"
    export DOTFILES_PODMAN_ENGINE_SOCKET="$socket"
    bash .devcontainer/require-podman-socket.sh
    {{ UV_RUN }} --group dev pytest -v -ra -m {{ quote(marker) }} tests/test_just_sandbox.py tests/test_devcontainer.py

# ------------------------------
# Formatting
# ------------------------------

# fmt: writes formatting fixes in place. Tool per language:
#   - Python  : `uv run --frozen --only-group lint ruff format .`
#     (excludes live in pyproject.toml; version is the lint-group pin + lock)
#   - Markdown: `markdownlint-cli2 --fix`
#   - JS/TS   : `vp fmt` in site/ on the files in JS_FILES
# Notes:
#   - Don't pass `--exclude` to ruff: CLI replaces built-in defaults
#     (.venv, __pycache__, dist, build, ...). Excludes belong in pyproject.toml.
#   - Use `git ls-files -z | xargs -0 -r` for null-delimited, empty-safe pipes.
#   - ruff/ty versions live in [dependency-groups].lint (root/emulator/RTTM) and
# uv.lock; `just bump-tool` moves them. `--frozen` keeps sandbox == CI.
[doc('fmt: write formatting fixes in place (Python, Markdown, justfiles, JS/TS)')]
[group('gate')]
fmt:
    @echo '🔧 Python (ruff format)...'
    {{ UV_RUN }} --only-group lint ruff format .
    @just rttm-fmt
    @echo '🔧 Markdown (markdownlint-cli2 --fix)...'
    git ls-files -z '*.md' ':!emulator' | xargs -0 -r mise x -- markdownlint-cli2 --fix
    @echo '🔧 justfiles (just --fmt, the pinned just)...'
    {{ JUST_FMT }} --justfile justfile --fmt
    {{ JUST_FMT }} --justfile templates/agent-baseline/justfile --fmt
    @echo '🔧 JS/TS (vp fmt)...'
    git -C site --work-tree=.. ls-files -z {{ JS_FILES }} | xargs -0 -r mise x -- vp -C site fmt
    @echo '✅ fmt done.'

# lint: report violations (auto-fixes where possible). Tool per language:
#   - Python  : ruff check --fix
#   - Shell   : shellcheck (no auto-fix)
#   - Markdown: markdownlint-cli2 --fix
# - JS/TS   : vp lint
[doc('lint: report violations, auto-fixing where possible')]
[group('gate')]
lint:
    @echo '🔍 Python (ruff check --fix)...'
    {{ UV_RUN }} --only-group lint ruff check . --fix
    @echo '🔍 Python (ty check, ADR 0044)...'
    @{{ UV_RUN }} --group lint ty check
    @just rttm-lint rttm-typecheck
    @echo '🔍 Shell (shellcheck)...'
    git ls-files -z '*.sh' ':!emulator' | xargs -0 -r mise x -- shellcheck
    @echo '🔍 Markdown (markdownlint-cli2 --fix)...'
    git ls-files -z '*.md' ':!emulator' | xargs -0 -r mise x -- markdownlint-cli2 --fix
    @echo '🔍 JS/TS (oxlint, bun check)...'
    just js-lint
    just js-typecheck
    @echo '🔍 Pi extension (Bun build + tests; vp has no root JS workspace)...'
    just pi-jev-test
    @echo '🔍 Frozen image tool generation (one source, no drift; ADR 0060)...'
    @just mise-versions-check
    @echo '🔍 Repository policies across files (tools/repo-lint, ADR-0093)...'
    @just repo-lint
    @echo '✅ lint done.'

# check: strict gate, never writes. `just ci`, `just check-all`, and CI's
# check.yaml run it; CI runs its three parts (check-except-go, go-lint,
# go-test) as parallel jobs (ADR-0089). The Go legs run last: golangci for three
# GOOS is the slowest leg, so a cheaper leg that fails ends the run before it.
[doc('check: strict gate, never writes')]
[group('gate')]
check:
    @just check-except-go
    @echo '🔎 Go (golangci-lint per GOOS)...'
    just go-lint
    @echo '🔎 Go tests (tools/ modules)...'
    just go-test
    @echo '✅ All checks passed.'

# Every leg of `check` except the two Go legs, in the same order.
[group('lint')]
check-except-go:
    @echo '🔎 Python (ruff format --check)...'
    {{ UV_RUN }} --only-group lint ruff format --check .
    @echo '🔎 Python (ruff check, no --fix)...'
    {{ UV_RUN }} --only-group lint ruff check .
    @echo '🔎 Python (ty check per platform, ADR 0044)...'
    @just check-ty
    @just rttm-check
    @echo '🔎 Shell (shellcheck)...'
    git ls-files -z '*.sh' ':!emulator' | xargs -0 -r mise x -- shellcheck
    @echo '🔎 Markdown (markdownlint-cli2)...'
    git ls-files -z '*.md' ':!emulator' | xargs -0 -r mise x -- markdownlint-cli2
    @echo '🔎 justfiles (just --fmt --check, the pinned just)...'
    {{ JUST_FMT }} --justfile justfile --fmt --check
    {{ JUST_FMT }} --justfile templates/agent-baseline/justfile --fmt --check
    @echo '🔎 JS/TS (vp fmt --check, oxlint, bun check)...'
    git -C site --work-tree=.. ls-files -z {{ JS_FILES }} | xargs -0 -r mise x -- vp -C site fmt --check
    just js-lint
    just js-typecheck
    @echo '🔎 Pi extension (Bun build + tests; vp has no root JS workspace)...'
    just pi-jev-test
    @echo '🔎 Meta-semgrep and test-source policies...'
    @just meta-semgrep
    @echo '🔎 Workflow policies (semgrep, ADR-0093)...'
    {{ SEMGREP }} --config .semgrep/rules/workflow/ --error .github/workflows/ justfile
    @echo '🔎 mise config policies (semgrep, ADR-0093)...'
    {{ SEMGREP }} --config .semgrep/rules/mise/ --error config/mise/config.toml
    @echo '🔎 Frozen image tool generation (one source, no drift; ADR 0060)...'
    @just mise-versions-check
    @echo '🔎 Text hygiene (trailing whitespace, final newline; ADR 0085)...'
    @mise exec -- go run tools/text-hygiene/main.go
    @echo '🔎 Repository policies across files (tools/repo-lint, ADR-0093)...'
    @just repo-lint

# ty needs project imports (--group lint) and narrows sys.platform separately for each OS.
[doc('Check: ty type check of the root tooling, once per OS')]
[group('lint')]
check-ty:
    @{{ UV_RUN }} --group lint ty check --python-platform win32
    @{{ UV_RUN }} --group lint ty check --python-platform linux
    @{{ UV_RUN }} --group lint ty check --python-platform darwin

# RTTM is a separate uv project; its ty scope and dependencies must be local.
[group('lint')]
[working-directory('tools/rttm')]
rttm-fmt:
    @{{ UV_RUN }} --only-group lint ruff format .

# RTTM: ruff check and ruff format --check
[group('lint')]
[working-directory('tools/rttm')]
rttm-lint:
    @{{ UV_RUN }} --only-group lint ruff check .
    @{{ UV_RUN }} --only-group lint ruff format --check .

# RTTM: ty check
[group('lint')]
[working-directory('tools/rttm')]
rttm-typecheck:
    @{{ UV_RUN }} --group lint ty check

# RTTM: lint, type check, and the tests
[group('lint')]
rttm-check: rttm-lint rttm-typecheck
    @cd tools/rttm && MPLBACKEND=Agg {{ UV_RUN }} --group lint python -m pytest -q tests

# Go quality gate (docs/agents/go-tooling.md): golangci-lint v2, one root
# config, gofumpt-only formatters. Per module because this repo has several
# go.mod files (emulator CLIs + tools/simple-server).
# go-test: unit tests for tools/ and the stdlib-only emulator/healthcheck probe.
#
# Scope is deliberate. The emulator/*-cli modules need running emulators and a
# populated module cache, which is what `just ci-emu` is for; putting them in the
# fast gate would make `just check` depend on a running Podman engine. tools/ modules run in
# seconds and need no service (tools/agent-hooks has one dependency, go-json,
# which go fetches into the module cache on first use), so `-short` costs
# nothing here and keeps the contract for any module that later adds a long
# sweep behind it.
#
# Strict bash: just's default `sh -cu` would let a failing iteration inside the
# loop pass unnoticed.
#
# `go` is the Go command: mise's by default; CI, which installs Go with
# actions/setup-go, runs `just go-test go` (a positional argument).
[doc('Go: go test -short for every tools/ module and the health probe')]
[group('test')]
[script]
go-test go="mise x -- go":
    set -euo pipefail
    git ls-files -z 'tools/**/go.mod' 'emulator/healthcheck/go.mod' 'plugins/**/go.mod' | while IFS= read -r -d '' mod; do
      dir="$(dirname "$mod")"
      echo "🧪 go test -short $dir"
      (cd "$dir" && {{ go }} test -short ./...)
    done

# Compile the image-local TCP probe for each supported device (not runtime proof).
[group('test')]
[script]
healthcheck-build go="mise x -- go":
    set -euo pipefail
    cd emulator/healthcheck
    mkdir -p dist
    for target in linux/amd64 linux/arm64 darwin/arm64 windows/amd64; do
      os="${target%/*}"
      arch="${target#*/}"
      suffix=""
      [ "$os" != windows ] || suffix=".exe"
      CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" {{ go }} build -trimpath -o "dist/tcp-healthcheck-$os-$arch$suffix" .
    done

# tools/agent-hooks/internal/guardcorpus/command-guard.jsonl is what the Go command guard is
# tested against, and commandguard/pyword_table.go is Python's \w for it. Both follow
# Python 3.14 (Unicode 16.0). Run this after changing the Python guard or its tests
# (tests/unit/test_command_guard_corpus.py fails until you do).
# Rewrite the Go command guard's test corpus from the Python guard (the reference).
[doc('Rewrite the Go command guard test corpus from the Python guard')]
[group('test')]
command-guard-corpus:
    @{{ UV_RUN }} --python 3.14 scripts/command_guard_corpus.py

# tools/agent-hooks/internal/guardcorpus/{files,secrets}-guard.jsonl are what the Go
# file and secrets guards are tested against. Run this after changing either shell
# guard or its tests (tests/unit/test_file_guards_corpus.py fails until you do).
# Rewrite the Go file and secrets guards' test corpora by running the shell guards.
[doc('Rewrite the Go file and secrets guard corpora from the shell guards')]
[group('test')]
file-guards-corpus:
    @{{ UV_RUN }} scripts/file_guards_corpus.py

# tools/agent-hooks/internal/guardcorpus/payloads.jsonl is what the agent-hook binary is
# tested against: every payload run through every old hook script as Claude Code and
# Codex run them, with the answer the binary must give. Needs Python 3.14 and both
# basename(1) flavors (on macOS, gbasename). Run this after changing a guard, its
# tests, or guard-codex.sh (tests/unit/test_hook_payload_corpus.py fails until you do).
# Rewrite the agent-hook binary's payload corpus by running the old hook scripts.
[doc('Rewrite the agent-hook payload corpus by running the old hook scripts')]
[group('test')]
hook-payload-corpus:
    @{{ UV_RUN }} --python 3.14 scripts/hook_payload_corpus.py

# tools/agent-hooks/internal/toolhookcorpus/{rtk,formatter}.jsonl are what the agent-hook
# binary's rtk and formatter hooks are tested against: every scenario run through the
# old scripts with fake rtk, mise, uv, and gofmt programs, with what the binary must do.
# Needs Python 3.14 and bash 5. Run this after changing those scripts or their tests
# (tests/unit/test_tool_hooks_corpus.py fails until you do).
# Rewrite the agent-hook binary's rtk and formatter corpora by running the old scripts.
[doc('Rewrite the agent-hook rtk and formatter corpora from the old scripts')]
[group('test')]
tool-hooks-corpus:
    @{{ UV_RUN }} --python 3.14 scripts/tool_hooks_corpus.py

# tools/agent-hooks/internal/pipath/corpus.jsonl records Pi 1.4.0's POSIX path
# resolution. Run this after changing the path cases. Needs node and Pi 1.4.0.
# Rewrite the Go Pi path corpus by running Pi's own resolveToCwd.
[doc('Rewrite the Go Pi path corpus by running the Pi resolveToCwd')]
[group('test')]
pi-paths-corpus:
    cd tools/agent-hooks && mise x -- go run ./internal/pipath/writecorpus

# Record the vendored rtk extension with Pi 1.4.0's execCommand and fake rtk.
# Needs node, Pi 1.4.0 and /bin/sh; the header pins the extension's SHA-256.
[doc('Record the vendored rtk extension with the Pi execCommand and fake rtk')]
[group('test')]
pi-rtk-corpus:
    cd tools/agent-hooks && mise x -- go run ./internal/toolhookcorpus/writepirtk

# Record registration fragments and refusals for Go and sync's ownership tests.
[group('test')]
agent-hooks-render-corpus:
    cd tools/agent-hooks && mise x -- go run ./internal/rendercorpus/writerender

# One line per hook run; `--days N` prints the last N UTC days, not only today.
# Print the agent-hook binary's recent log lines as a table.
[doc('Print the recent agent-hook log lines as a table')]
[group('agents')]
agent-hooks-log *args:
    cd tools/agent-hooks && mise x -- go run ./cmd/agent-hook log {{ args }}

# Times today's hook scripts against the binary (p50/p95 per hook); slow (N=200 by default).
# Measure the agent-hook binary's latency against today's hook scripts.
[doc('Measure the agent-hook binary against the hook scripts (p50/p95, slow)')]
[group('agents')]
[positional-arguments]
[script]
agent-hooks-latency *args:
    set -eu
    case "${1:-}" in -h|--help) printf '%s\n' 'usage: just agent-hooks-latency [--root DIR | --project DIR] [--runs N] [--binary PATH] [--only REGEXP] [--budget DURATION] [--claude-hooks DIR] [--codex-hooks DIR]'; exit 0 ;; esac
    export DOTFILES_CLI_CWD={{ quote(invocation_directory()) }}
    mise exec -- go -C tools/agent-hooks run -exec "bash ../../scripts/just_cli_cwd.sh" ./cmd/hooklatency "$@"

# Build the agent-hook binary as a release, reproducibly, into the data directory.
# Each argument reaches hookrelease as given (positional arguments).
# Build a host release; also: id [--goos OS --goarch ARCH], check PATH, switch --home KEY [--root DIR] PATH, link KEY.
[doc('Build a host release; also: id [--goos OS --goarch ARCH], check PATH, switch --home KEY [--root DIR] PATH, link KEY.')]
[group('agents')]
[positional-arguments]
agent-hooks-build *args:
    cd tools/agent-hooks && mise x -- go run ./cmd/hookrelease "${@:-build}"

# Wire named Claude homes, or Codex (x), to the checked release.
[group('agents')]
[positional-arguments]
agent-hooks-install *targets:
    {{ UV_RUN }} scripts/agent_hook_sync.py install "$@"

# Go back to the scripts a home still registers, and keep its link for running sessions.
[group('agents')]
[positional-arguments]
agent-hooks-uninstall *targets:
    {{ UV_RUN }} scripts/agent_hook_sync.py uninstall "$@"

# List unreferenced releases; delete only with --delete.
[group('agents')]
[positional-arguments]
agent-hooks-gc *args:
    {{ UV_RUN }} scripts/agent_hook_sync.py gc "$@"

# Run agent-hook's process tests (cmd/agent-hook) against the release a home's
# link names, after `hookrelease check` passes on it. KEY is sync's target key;
# GO runs Go (tests/unit/test_agent_hooks_test_installed.py passes the module's).
# Run agent-hook's own process tests against the release a home's link names (KEY: claude, work-a, ...).
[doc('Run the agent-hook process tests against a home installed release')]
[group('agents')]
[positional-arguments]
[script]
agent-hooks-test-installed key="claude" go="mise x -- go":
    set -euo pipefail
    cd tools/agent-hooks
    # Two lines: the home's link, and the ID of the release it names.
    linked="$({{ go }} run ./cmd/hookrelease link "${1:-claude}")"
    link="${linked%%$'\n'*}"
    {{ go }} run ./cmd/hookrelease check "$link"
    "{{ just_executable() }}" --justfile "{{ justfile() }}" _agent-hooks-test-binary "$link" "${linked##*$'\n'}" "{{ go }}"

# Run cmd/agent-hook's tests against BINARY, which must say it is release ID
# (AGENT_HOOK_UNDER_TEST, AGENT_HOOK_EXPECT_RELEASE). -count=1: no cached result.
[positional-arguments]
_agent-hooks-test-binary binary id go="mise x -- go" *args:
    cd tools/agent-hooks && AGENT_HOOK_UNDER_TEST="$1" AGENT_HOOK_EXPECT_RELEASE="$2" {{ go }} test -count=1 ./cmd/agent-hook/ "${@:4}"

# Go: golangci-lint for each module and each GOOS it ships to, and the formatter's diff
[group('lint')]
[script]
go-lint:
    set -euo pipefail
    config="$PWD/.golangci.yaml"
    git ls-files -z '*go.mod' | while IFS= read -r -d '' mod; do
      dir="$(dirname "$mod")"
      # Once per OS the binaries ship to: a file behind a build tag, and code
      # only it calls, is checked only for the GOOS it builds for.
      for goos in windows linux darwin; do
        echo "🔎 golangci-lint run $dir (GOOS=$goos)"
        (cd "$dir" && GOOS="$goos" mise exec aqua:golangci/golangci-lint -- golangci-lint run --config "$config" ./...)
      done
      echo "🔎 golangci-lint fmt --diff $dir"
      (cd "$dir" && mise exec aqua:golangci/golangci-lint -- golangci-lint fmt --config "$config" --diff ./...)
    done

# Go: format every module with golangci-lint fmt
[group('lint')]
[script]
go-fmt:
    set -euo pipefail
    config="$PWD/.golangci.yaml"
    git ls-files -z '*go.mod' | while IFS= read -r -d '' mod; do
      dir="$(dirname "$mod")"
      (cd "$dir" && mise exec aqua:golangci/golangci-lint -- golangci-lint fmt --config "$config" ./...)
    done

# The image's frozen tool generation has one source
# (config/mise/image-tools.toml). This reports drift between it and the
# generated regions in the two install.sh files (the /etc/mise heredoc, the
# verified-tarball versions, the bare-Linux bootstrap pins), and refuses a
# source whose tools are not declared on the host or whose exact pins disagree.
# ADR 0006 §3 promised this check; ADR 0060/0061 record the layout. Wired into
# `lint` and `check`, plus the dedicated read-only commit hook (ADR 0085).
[doc('Check: drift between the image tool source and the install.sh regions')]
[group('lint')]
[positional-arguments]
[script]
mise-versions-check *args:
    set -eu
    case "${1:-}" in -h|--help) printf '%s\n' 'usage: just mise-versions-check [--root DIR] (read-only)'; exit 0 ;; esac
    export DOTFILES_CLI_CWD={{ quote(invocation_directory()) }}
    mise exec -- go run tools/mise-versions/main.go check "$@"

# Use --list for rule names and rationales (ADR-0093).
[doc('Lint: repository policies across files (tools/repo-lint)')]
[group('lint')]
[positional-arguments]
[script]
repo-lint *args:
    set -eu
    case "${1:-}" in -h|--help) printf '%s\n' 'usage: just repo-lint [--root DIR] [--list | --check-adr-since-main] [--yq PATH] (read-only)'; exit 0 ;; esac
    export DOTFILES_CLI_CWD={{ quote(invocation_directory()) }}
    mise exec -- go -C tools/repo-lint run -exec "bash ../../scripts/just_cli_cwd.sh" . --root {{ quote(justfile_directory()) }} "$@"

# Regenerate those regions from that one source (the single writer). Idempotent.
# A tool version bump is: edit config/mise/image-tools.toml, run this, commit.
[doc('Regenerate the install.sh tool regions from the one image tool source')]
[group('setup')]
[positional-arguments]
[script]
mise-versions-sync *args:
    set -eu
    case "${1:-}" in -h|--help) printf '%s\n' 'usage: just mise-versions-sync [--root DIR] [--dry-run]'; exit 0 ;; esac
    export DOTFILES_CLI_CWD={{ quote(invocation_directory()) }}
    mise exec -- go run tools/mise-versions/main.go sync "$@"

# Claude config lint: validate the artifacts this repo distributes with the
# OFFICIAL `claude plugin validate --strict` (marketplace + each plugin and
# the skill/agent/command/hook files they reference; skipped when the claude
# CLI is absent) plus the stdlib effective-settings checker (ADR 0037). The
# third-party claudelint is retired — operator withdrew trust in a
# single-maintainer non-Anthropic tool parsing every distributed artifact
# (ADR 0041). The GitHub `Claude Config Lint` workflow runs the same official
# validate via pinned bunx so PRs are actually gated (CI never runs `just ci`).
[doc('Lint: the distributed Claude config with the official validate --strict')]
[group('lint')]
lint-claude:
    @echo '🔎 effective settings (profiles x OS, ADR 0037; stdlib validator per ADR 0041)...'
    {{ UV_RUN }} scripts/check_effective_settings.py
    @echo '🔎 claude plugin validate --strict (official; skipped if claude absent)...'
    @# mise-wrapped per ADR 0025: a bare `claude` follows the inherited PATH,
    @# which can hold a stale/half-uninstalled copy (seen live: a locked
    @# old version failing with bun's "corrupted node_modules" remap error).
    @if mise exec -- claude --version >/dev/null 2>&1; then \
        mise exec -- claude plugin validate --strict . ; \
        for m in plugins/*/.claude-plugin/plugin.json; do mise exec -- claude plugin validate --strict "${m%/.claude-plugin/plugin.json}"; done ; \
      else echo '  (claude CLI not available via mise -- skipping official validate)'; fi

# ------------------------------
[doc('Install hk pre-commit and commit-msg hooks for this clone')]
[group('setup')]
install-hooks:
    mise exec -- hk install

[doc('Run read-only hk checks on all tracked files')]
[group('gate')]
pre-commit:
    mise exec -- hk check --all

# ------------------------------
# Confidentiality guard (this repo is PUBLIC).
#
# The forbidden-token list lives OUTSIDE the repo: tracking it would publish the
# very strings it protects. It is ~/.config/dotfiles/forbidden-tokens (mode 0600),
# the file that $DOTFILES_FORBIDDEN_TOKENS names, or, for a host without the file,
# the text in $DOTFILES_FORBIDDEN_TOKENS_TEXT.
#
# The two recipes `just ci` runs AND the two pre-commit hooks (hk.pkl) pass
# FORBIDDEN_TOKEN_GATE, which makes a missing or empty list a FAILURE rather than
# a skip: a hook that skips silently guards nothing. `--min-tokens` notices an
# entry being dropped. Raise it, here and in hk.pkl, when the list grows; lowering
# it is a decision, not a fix. A clone with no list cannot commit -- the deliberate
# price of the wall.
# ------------------------------

FORBIDDEN_TOKEN_GATE := "--require-list --min-tokens 11"

# Scan the staged diff, staged paths and unreviewable blobs (what pre-commit runs)
[group('lint')]
check-forbidden-tokens:
    DOTFILES_CLI_CWD={{ quote(justfile_directory()) }} mise exec -- go -C tools/forbidden-tokens run -exec "bash ../../scripts/just_cli_cwd.sh" . staged {{ FORBIDDEN_TOKEN_GATE }}

# What EVERY commit of <base>..HEAD adds, its file names, its message, its author
# and its committer: a later commit cannot hide a token from this. The base is
# refs/remotes/origin/main; override it with
# `just check-forbidden-tokens-branch --base REF`.
[doc('Scan what every commit of the branch adds, its message and who made it')]
[group('lint')]
check-forbidden-tokens-branch *args:
    DOTFILES_CLI_CWD={{ quote(justfile_directory()) }} mise exec -- go -C tools/forbidden-tokens run -exec "bash ../../scripts/just_cli_cwd.sh" . branch {{ FORBIDDEN_TOKEN_GATE }} {{ args }}

# The staged and branch scans read diffs, so neither can ever see a token that is
# already on the base -- this is the leg that reads the whole tracked tree.
# Scan EVERY tracked blob and pathname at HEAD (about a second on this repo)
[doc('Scan every tracked blob and pathname at HEAD')]
[group('lint')]
check-forbidden-tokens-tree *args:
    DOTFILES_CLI_CWD={{ quote(justfile_directory()) }} mise exec -- go -C tools/forbidden-tokens run -exec "bash ../../scripts/just_cli_cwd.sh" . tree {{ FORBIDDEN_TOKEN_GATE }} {{ args }}

# Scan a PR body (or any file) in full before `gh pr create --body-file`
[group('lint')]
check-pr-body file:
    DOTFILES_CLI_CWD={{ quote(invocation_directory()) }} mise exec -- go -C tools/forbidden-tokens run -exec "bash ../../scripts/just_cli_cwd.sh" . file {{ quote(file) }}

# Fast gate (no live container engine / no heavy uv): lint+format+semgrep, rule self-tests, IaC tests
[group('gate')]
ci: check lint-claude test-unit semgrep-test test-iac skills-lock-check emu-lint check-forbidden-tokens-branch check-forbidden-tokens-tree
    @echo "✅ ci (fast gate) passed"

# Full non-emulator matrix: fast gate + fresh Podman lifecycle + install verification
[group('gate')]
ci-all: ci test test-install
    @echo "✅ ci-all passed"

# Isolated emulator workflow parity: lint, four services + telemetry, all three test selections.
# Needs existing Podman + podman-compose and emulator uv dependencies; no host bootstrap.
# Retains .pi/tasks/ci-emu.*/run.json for serial recovery after interruption (tests/README.md).
[doc('Isolated emulator workflow parity: lint, services, all test selections')]
[group('gate')]
[script]
ci-emu:
    set -euo pipefail
    if [ -n "${DOTFILES_PODMAN_RUN_MANIFEST:-}" ]; then
      echo 'ci-emu refuses an inherited run manifest' >&2
      exit 1
    fi
    repo="{{ justfile_directory() }}"
    interrupted=0
    cleanup() {
      result=$?
      trap - EXIT
      if [ "$interrupted" = 0 ] && [ -n "${DOTFILES_PODMAN_RUN_MANIFEST:-}" ] && [ -f "$DOTFILES_PODMAN_RUN_MANIFEST" ]; then
        cleanup_result=0
        (
          cd "$repo/emulator" || exit
          {{ UV_RUN }} --group dev python -m tests.utils.isolation cleanup --manifest "$DOTFILES_PODMAN_RUN_MANIFEST"
        ) || cleanup_result=$?
        if [ "$cleanup_result" != 0 ]; then
          echo "Cleanup failed; retained recovery manifest: $DOTFILES_PODMAN_RUN_MANIFEST" >&2
          if [ "$result" = 0 ]; then result=$cleanup_result; fi
        fi
      fi
      exit "$result"
    }
    interrupt() {
      interrupted=1
      echo "Interrupted; wait for the creator to stop before serial recovery: ${DOTFILES_PODMAN_RUN_MANIFEST:-no manifest yet}" >&2
      exit "$1"
    }
    trap cleanup EXIT
    trap 'interrupt 130' INT
    trap 'interrupt 143' TERM
    cd "$repo"
    just emu-lint
    mkdir -p "$repo/.pi/tasks"
    run_dir="$(mktemp -d "$repo/.pi/tasks/ci-emu.XXXXXXXX")"
    export DOTFILES_PODMAN_RUN_MANIFEST="$run_dir/run.json"
    export TMPDIR="$run_dir/tmp"
    mkdir "$TMPDIR"
    export DOTFILES_E2E_REQUIRED=1
    export PODMAN_COMPOSE_PROVIDER=podman-compose
    cd "$repo/emulator"
    {{ UV_RUN }} --group dev python -m tests.utils.isolation prepare --source "$repo" --manifest "$DOTFILES_PODMAN_RUN_MANIFEST" --services firebase-emulator,spanner-emulator,pgadapter,postgres --telemetry
    {{ UV_RUN }} --group dev python -m tests.utils.isolation start --manifest "$DOTFILES_PODMAN_RUN_MANIFEST"
    {{ UV_RUN }} --group dev python -m tests.utils.isolation wait --manifest "$DOTFILES_PODMAN_RUN_MANIFEST"
    {{ UV_RUN }} --group dev pytest tests/ -v -m 'not e2e'
    {{ UV_RUN }} --group dev pytest tests/e2e -v -m e2e -ra
    {{ UV_RUN }} --group dev pytest tests/test_postgres_features.py tests/test_postgres_emulator.py -v

# CI-equivalent gate: hk hooks plus the full non-emulator suite (= pre-commit + ci-all)
[group('gate')]
check-all: pre-commit ci-all
    @echo "✅ all checks passed"

# The offline tofu suites of every stack under tofu/: mock providers, no
# backend and no credentials, so the PR CI runs them too
# (.github/workflows/iac-test.yaml). Every test file states the variables it
# depends on, so an operator's gitignored terraform.tfvars, which `tofu test`
# also loads, changes nothing.
#
# The stacks are discovered rather than listed: a new stack with a suite is
# picked up without editing this recipe, and a stack that leaves cannot strand
# a dead path here.
#
# Each stack gets a fresh TF_DATA_DIR, but providers come from a cache that
# outlives the run (opentofu/plugin-cache under an absolute $XDG_CACHE_HOME,
# else ~/.cache), so only the first run downloads them from github.com.
# OpenTofu reuses a cached provider only when it matches the hashes in the
# stack's .terraform.lock.hcl; the recipe unsets the one variable that would
# let a cached package bypass them.
[doc('Run the offline tofu test suites of every stack under tofu/')]
[group('test')]
[script]
test-iac:
    set -euo pipefail
    unset TF_PLUGIN_CACHE_MAY_BREAK_DEPENDENCY_LOCK_FILE
    # The XDG spec ignores an XDG_CACHE_HOME that is not absolute; so does this
    # recipe, since tofu reads the path after the loop cd's into each stack.
    cache_root="$HOME/.cache"
    if [[ "${XDG_CACHE_HOME:-}" == /* ]]; then
      cache_root="$XDG_CACHE_HOME"
    fi
    export TF_PLUGIN_CACHE_DIR="$cache_root/opentofu/plugin-cache"
    mkdir -p "$TF_PLUGIN_CACHE_DIR"
    for stack in $(git ls-files '*.tofutest.hcl' | xargs -r -n1 dirname | sed 's#/tests$##' | sort -u); do
      echo "🧪 tofu test $stack"
      (
        data_dir="$(mktemp -d)"
        trap 'rm -rf "$data_dir"' EXIT
        export TF_DATA_DIR="$data_dir"
        cd "$stack"
        mise x -- tofu init -backend=false -input=false >/dev/null
        mise x -- tofu test
      )
    done

[doc('Run the tailnet state guard scenarios with the installed OpenTofu')]
[group('test')]
test-tailnet-scenarios:
    DOTFILES_REQUIRE_TAILNET_SCENARIOS=1 {{ UV_RUN }} --group dev pytest -q -ra -p no:cacheprovider tests/iac/test_tailnet.py

# ------------------------------
# Add sets
# ------------------------------

# Add (all): install gcloud/brew sets
# Windows restore path is `just add-scoop` (ADR 0032).
# Add (all): restore gcloud/brew from dump/<host>/ (host optional; see add-brew).
[doc('Add (all): restore gcloud and brew from dump/<host>/')]
[group('setup')]
[unix]
add-all host="":
    just add-gcloud {{ quote(host) }}
    just add-brew {{ quote(host) }}

# Add: install Homebrew bundle from dump/<host>/Brewfile; host defaults to DOTFILES_HOST / dump/.host / lone host dir.
[group('setup')]
[script]
[unix]
add-brew host="":
    set -euo pipefail
    host="$(bash scripts/dump_host.sh resolve-restore {{ quote(host) }})"
    brewfile="./dump/$host/Brewfile"
    if [[ ! -s "$brewfile" ]]; then
        echo "❌ $brewfile is missing or empty"; exit 1
    fi
    (cd "./dump/$host" && brew bundle)

# Add: install gcloud components from dump/<host>/gcloud; host defaults to DOTFILES_HOST / dump/.host / lone host dir.
[group('setup')]
[script]
[unix]
add-gcloud host="":
    set -euo pipefail
    host="$(bash scripts/dump_host.sh resolve-restore {{ quote(host) }})"
    dump="./dump/$host/gcloud"
    if [[ ! -s "$dump" ]]; then
        echo "❌ $dump is missing or empty"; exit 1
    fi
    if ! installed=$({{ GCLOUD_INSTALLED }} 2>/dev/null | sort -u) || [[ -z "$installed" ]]; then
        echo "❌ gcloud did not list its components; nothing installed"; exit 1
    fi
    missing=$(comm -23 <(sort -u "$dump") <(echo "$installed"))
    if [[ -z "$missing" ]]; then
        echo "✅ all gcloud components in $dump are already installed"
        exit 0
    fi
    echo "📦 installing missing gcloud components:"
    echo "$missing" | sed 's/^/  - /'
    # Keep the user-managed SDK and Python venv user-owned, as update-gcloud does.
    # Existing root-owned venv recovery: docs/runbook/gcloud.md.
    gcloud components install --quiet $missing

# Add: restore scoop apps from dump/<host>/scoop.json (Windows native; idempotent).
# Symmetry with add-brew: host defaults to DOTFILES_HOST / dump/.host / lone host
# dir (ADR 0030 per-host layout). `scoop import` adds missing buckets + installs
# missing apps natively (no jq — jq is itself a recorded app). See ADR 0032
# (supersedes ADR 0019's record-only stance; `just dump` still writes the record).
[doc('Add: restore scoop apps from the host dump (Windows, idempotent)')]
[group('setup')]
[script]
[windows]
add-scoop host="":
    set -euo pipefail
    case "$(uname -s)" in
      MINGW*|MSYS*|CYGWIN*) : ;;
      *) echo "❌ add-scoop is Windows-only (scoop); on this OS use add-brew / add-gcloud"; exit 1 ;;
    esac
    host="$(bash scripts/dump_host.sh resolve-restore {{ quote(host) }})"
    manifest="./dump/$host/scoop.json"
    if [[ ! -s "$manifest" ]]; then
        echo "❌ $manifest is missing or empty (run 'just dump' on that Windows host first)"; exit 1
    fi
    command -v scoop >/dev/null 2>&1 || { echo "❌ scoop not found — install scoop first (https://scoop.sh)"; exit 1; }
    echo "📦 restoring scoop buckets + apps from $manifest (already-installed apps are skipped)..."
    scoop import "$manifest"

# ------------------------------
# Update sets
# ------------------------------

# Bring ALL submodules to upstream tips cleanly. Absorbs three failure
# classes seen in practice:
#   1. tag clobber       -> force-fetch tags up front (upstream re-tagging)
#   2. LFS/dirty abort    -> --force discards smudge/dirty noise on checkout
#   3. grandchild drift   -> -c submodule.recurse=false keeps nested submodules
#                            pinned even if a user gitconfig sets recurse=true
#                            (portable to git 2.43, the fresh-WSL baseline;
#                            --no-recurse-submodules is not), then re-pin them
#                            to each parent's SHA
# --checkout overrides `update = none`, which .gitmodules sets on every
# submodule so Dependabot's clone skips them all.
[doc('Update all submodules to upstream tips, cleanly (no garbage diff)')]
[group('setup')]
update-all-submodules:
    @echo "◆ Updating ALL submodules to upstream tips (clean)..."
    git submodule foreach --quiet 'git fetch --tags --force origin 2>/dev/null || true'
    git -c submodule.recurse=false submodule update --remote --force --checkout
    git submodule foreach --quiet 'git submodule update --init --recursive --checkout 2>/dev/null || true'
    @echo "✅ Submodules updated. Working tree status (empty = clean):"
    @git status --short

# The AWS HTTP backend has no release feed. Verify its signed archives separately.
MISE_UP := "mise up --exclude http:aws"

# Update (all): update gcloud/brew and tools (bun-only Node policy per ADR 0027)
[group('setup')]
update-all:
    just update-gcloud
    just update-brew
    @echo "◆ mise..."
    @if command -v mise >/dev/null 2>&1; then {{ MISE_UP }} && mise plugins up; else echo 'mise not found; skip'; fi
    @echo "◆ gh..."
    @if command -v gh >/dev/null 2>&1; then gh extension upgrade --all; else echo 'gh not found; skip'; fi
    @echo "◆ tldr..."
    @if command -v tldr >/dev/null 2>&1; then tldr --update; else echo 'tldr not found; skip'; fi
    @echo "◆ gitignore..."
    @if command -v git >/dev/null 2>&1 && git ignore --help >/dev/null 2>&1; then git ignore --update; else echo 'git ignore helper not found; skip'; fi
    @echo "◆ pi extensions..."
    @if command -v pi >/dev/null 2>&1; then pi update --extensions || echo 'WARN: pi update failed; on npm ETARGET run just harden-env (it lifts the 7-day quarantine for Pi packages) and retry'; else echo 'pi not found; skip'; fi

# Update (all, safe): same as update-all (kept as alias for muscle memory)
[group('setup')]
update-all-safe:
    just update-gcloud
    just update-brew
    @echo "◆ mise..."
    @if command -v mise >/dev/null 2>&1; then {{ MISE_UP }} && mise plugins up; else echo 'mise not found; skip'; fi
    @echo "◆ gh..."
    @if command -v gh >/dev/null 2>&1; then gh extension upgrade --all; else echo 'gh not found; skip'; fi
    @echo "◆ tldr..."
    @if command -v tldr >/dev/null 2>&1; then tldr --update; else echo 'tldr not found; skip'; fi
    @echo "◆ gitignore..."
    @if command -v git >/dev/null 2>&1 && git ignore --help >/dev/null 2>&1; then git ignore --update; else echo 'git ignore helper not found; skip'; fi
    @echo "◆ pi extensions..."
    @if command -v pi >/dev/null 2>&1; then pi update --extensions || echo 'WARN: pi update failed; on npm ETARGET run just harden-env (it lifts the 7-day quarantine for Pi packages) and retry'; else echo 'pi not found; skip'; fi

# Update: update and cleanup Homebrew
[group('setup')]
[script]
update-brew:
    set -euo pipefail
    # No Homebrew on native Windows — skip so `update-all` (which calls this)
    # does not abort before its guarded mise/gh/tldr tail.
    case "$(uname -s)" in MINGW*|MSYS*|CYGWIN*) echo "◆ homebrew: skipped on Windows (no brew)"; exit 0 ;; esac
    echo "◆ homebrew..."
    brew update && brew upgrade && brew cleanup

# Update: update gcloud components
[group('setup')]
[script]
update-gcloud:
    set -euo pipefail
    # No gcloud on native Windows — skip so `update-all` does not abort.
    # (Update the Cloud SDK via its official Windows installer instead.)
    case "$(uname -s)" in MINGW*|MSYS*|CYGWIN*) echo "◆ gcloud: skipped on Windows (use the official Cloud SDK installer)"; exit 0 ;; esac
    echo "◆ gcloud..."
    # ~/google-cloud-sdk is user-owned; sudo would re-chown it to root and
    # reintroduce the very permission problem that once forced sudo here.
    gcloud components update --quiet

# Repair: reset Homebrew state (rebase leftovers, inconsistencies)
[group('setup')]
[unix]
brew-repair:
    @echo '🔧 brew update-reset + doctor'
    brew update-reset
    brew update --force --quiet
    brew doctor || true

# ------------------------------
# Check sets
# ------------------------------

# Check: print PATH entries
[group('doctor')]
check-path:
    # Check PATH
    @printf '%s\n' "$PATH" | tr ':' '\n'

# Check: show local IP addresses
[group('doctor')]
[unix]
check-myip:
    # Check my ip address
    @ifconfig | sed -En "s/127.0.0.1//;s/.*inet (addr:)?(([0-9]*\.){3}[0-9]*).*/\2/p"

# Check: list the selected Podman engine's container ports
[group('doctor')]
check-podmanport:
    @ids=$(podman ps -q); \
    if [ -z "$ids" ]; then \
      echo '[]' | jq '.'; \
    else \
      echo "$ids" | xargs podman inspect | jq '.[] | {name: .Name, ports: .NetworkSettings.Ports}'; \
    fi

# Deprecated compatibility API; this alias never invokes a Docker engine.
[private]
alias check-dockerport := check-podmanport

# Check: list installed Homebrew packages
[group('doctor')]
[unix]
check-brew:
    brew list

# Check: list gcloud components
[group('doctor')]
check-gcloud:
    gcloud components list

# Check: list bun global packages
[group('doctor')]
check-bun-g:
    @if [ -f "${BUN_INSTALL:-$HOME/.bun}/install/global/package.json" ]; then bun pm ls -g; else echo 'no bun globals'; fi

# Check: list bunx packages (record-only; not auto-installed)
[group('doctor')]
check-pnpm-dlx:
    @echo "📋 bunx packages (record-only, run with: bunx <package>)"
    @grep -v '^#' dump/npm-dlx | grep -v '^$' || true

# Check: print rustc cfg
[group('doctor')]
check-rust:
    rustc --print cfg
# ------------------------------
# Validation
# ------------------------------

# Validate: detect duplicate command names in PATH (order matters)
# Structural duplicates (brew-vs-system, mise-install-vs-shim, etc.) are ignored
# by design; only user-actionable duplicates are flagged.
[doc('Validate: detect duplicate command names in PATH')]
[group('lint')]
[script]
validate-path-duplicates:
    set -euo pipefail
    echo '🔎 Validating duplicate commands in PATH...'
    # The role() classifier below only recognizes Unix structural roots
    # (/usr/bin, /opt/homebrew, ~/.local/share/mise, nix, ...); on native
    # Windows every PATH shadow would be a false positive, and globbing
    # System32/Program Files (thousands of MSYS-executable .exe/.dll) is
    # prohibitively slow — `doctor`/`self-check` hang on it. Skip cleanly there
    # (they map exit 0 to OK). Same uname-guard shape as deploy/clean/dump.
    case "$(uname -s)" in
      MINGW*|MSYS*|CYGWIN*)
        echo '⏭  skipped on native Windows (Unix-only heuristics; System32 glob too slow)'
        exit 0
        ;;
    esac
    # Allow overriding scan targets with VALIDATE_PATH; fallback to current PATH
    scan_path="${VALIDATE_PATH:-$PATH}"
    IFS=':' read -r -a dirs <<< "$scan_path"
    shopt -s nullglob
    lines=()
    i=0
    for dir in "${dirs[@]}"; do
      [[ -d "$dir" ]] || continue
      # Windows drive mounts (WSL appendWindowsPath leak): globbing System32
      # and friends over 9p takes minutes — the same "too slow" reason the
      # native-Windows guard above skips entirely. The leak itself is
      # validate-path-windows' finding, not a duplicate to enumerate here.
      case "$dir" in /mnt/[a-zA-Z]|/mnt/[a-zA-Z]/*) continue;; esac
      i=$((i+1))
      for f in "$dir"/*; do
        [[ -f "$f" && -x "$f" ]] || continue
        name="$(basename "$f")"
        # tab-delimited so executable names containing spaces (e.g. macOS
        # `bash (kiro-cli-term)` shims) are not mis-split into a bare `bash`
        lines+=("$(printf '%s\t%s\t%s' "$name" "$i" "$f")")
      done
    done
    shopt -u nullglob
    if (( ${#lines[@]} == 0 )); then
      echo "✅ No duplicate command names across PATH"
      exit 0
    fi
    # Classify each path into a role. If ALL duplicate instances for a command
    # fall into "structural" roles, the duplicate is considered acceptable
    # (e.g. brew shadowing /usr/bin, mise-install paired with mise-shim).
    printf '%s\n' "${lines[@]}" | LC_ALL=C sort -t"$(printf '\t')" -k1,1 -k2,2n | awk -F'\t' -v home="$HOME" -v venv="${VIRTUAL_ENV:-}" '
    function role(p,   r) {
      # mise layout (installs + shims)
      if (index(p, home "/.local/share/mise/installs/") == 1) return "structural"
      if (p == home "/.local/share/mise/shims" || index(p, home "/.local/share/mise/shims/") == 1) return "structural"
      # Homebrew (apple silicon) + opt/*/bin symlink farm + sbin
      if (index(p, "/opt/homebrew/bin/") == 1) return "structural"
      if (index(p, "/opt/homebrew/sbin/") == 1) return "structural"
      if (index(p, "/opt/homebrew/opt/") == 1) return "structural"
      # Homebrew cask bundle executables
      if (p ~ /^\/Applications\/[^\/]+\.app\/Contents\//) return "structural"
      # /usr/local prefix (peer of /opt/homebrew; classic local install prefix)
      if (index(p, "/usr/local/bin/") == 1) return "structural"
      if (index(p, "/usr/local/sbin/") == 1) return "structural"
      # Managed toolchain / plugin roots that intentionally shadow system/brew
      # (swiftly = Swift toolchains, orbstack = docker provider, krew = kubectl
      # plugins, google-cloud-sdk = gcloud installer dir; same rationale as mise)
      if (index(p, home "/.swiftly/bin/") == 1) return "structural"
      if (index(p, home "/.orbstack/bin/") == 1) return "structural"
      if (index(p, home "/.krew/bin/") == 1) return "structural"
      if (index(p, home "/google-cloud-sdk/bin/") == 1) return "structural"
      # Package-manager / language-SDK runtime roots (managed installs that
      # intentionally shadow brew/system: bun globals, dotnet & Android SDK,
      # vite-plus bundled node toolchain)
      if (index(p, home "/.bun/bin/") == 1) return "structural"
      if (index(p, home "/.vite-plus/bin/") == 1) return "structural"
      # vite-plus appends fallback-bin to the END of PATH on purpose, so mise
      # (earlier) wins and its bun/pnpm/yarn shims are only a last resort
      if (index(p, home "/.vite-plus/fallback-bin/") == 1) return "structural"
      if (index(p, "/usr/local/share/dotnet/") == 1) return "structural"
      if (index(p, home "/Library/Android/sdk/") == 1) return "structural"
      # grok CLI installer root (same rationale as .bun/.swiftly: a managed
      # single-tool installer dir that intentionally lives on PATH)
      if (index(p, home "/.grok/bin/") == 1) return "structural"
      # pi coding agent vendored tool bin (the fd/rg it ships for its own use;
      # prepended to the PATH of every process it spawns). Same rationale as
      # .grok/.bun: a managed single-owner dir that intentionally lives on
      # PATH. Seen live 2026-12-07: doctor run from inside a pi session
      # flagged fd/rg against mise; a clean login shell has no duplicate.
      if (index(p, home "/.pi/agent/bin/") == 1) return "structural"
      # XDG user tool bin: uv (`uv tool install`, uv-managed pythons) and pipx
      # put their managed symlink farms here, so shadows are expected/managed
      if (index(p, home "/.local/bin/") == 1) return "structural"
      # Active Python virtualenv: shadowing the base interpreter is the whole
      # point of a venv, not a duplicate to act on
      if (venv != "" && index(p, venv "/bin/") == 1) return "structural"
      # System paths (Apple default + cryptex + AppleInternal)
      if (index(p, "/usr/bin/") == 1) return "structural"
      if (index(p, "/bin/") == 1) return "structural"
      if (index(p, "/usr/sbin/") == 1) return "structural"
      if (index(p, "/sbin/") == 1) return "structural"
      if (index(p, "/System/") == 1) return "structural"
      if (index(p, "/Library/Apple/") == 1) return "structural"
      if (index(p, "/var/run/com.apple.") == 1) return "structural"
      # Nix profile layout
      if (index(p, home "/.nix-profile/bin/") == 1) return "structural"
      if (index(p, "/nix/var/nix/profiles/") == 1) return "structural"
      return "user"
    }
    {
      name=$1; idx=$2;
      path=$3;
      if (NR==1) { prev=name; n=0 }
      if (name!=prev) {
        if (n>1) { emit() }
        n=0; prev=name
      }
      n++; rec[n]=idx ":" path; pr[n]=role(path)
    }
    END{
      if (n>1) { emit() }
      if (flagged>0) {
        print "⚠️  Found " flagged " user-actionable duplicate(s) in PATH"
        if (allowed>0) print "    (" allowed " structural duplicate(s) ignored)"
        exit 2
      } else {
        if (allowed>0) print "✅ No user-actionable duplicates (" allowed " structural duplicate(s) ignored)"
        else print "✅ No duplicate command names across PATH"
      }
    }
    function emit(   i, user_count) {
      user_count=0
      for (i=1;i<=n;i++) if (pr[i]=="user") user_count++
      if (user_count==0) { allowed++; return }
      print "command: " prev
      for (i=1;i<=n;i++) {
        tag = (pr[i]=="user") ? " [user]" : ""
        print "  " rec[i] tag
      }
      flagged++
    }'

# Validate: detect Windows drive dirs (/mnt/<letter>/...) leaking into a WSL
# PATH. WSL defaults to appendWindowsPath=true, so the whole Windows PATH
# bleeds in as silent fallbacks; a single reorder then resolves a command to
# a Windows binary (which fails to exec / misbehaves under interop-off WSL).
# /mnt/wsl and other non-drive mounts are legitimate WSL internals and are
# NOT flagged. On non-WSL hosts no such entry exists, so this passes trivially
# (cross-platform safe). VALIDATE_PATH overrides the scan target (for tests).
[doc('Validate: detect Windows drive dirs leaking into a WSL PATH')]
[group('lint')]
[script]
validate-path-windows:
    set -euo pipefail
    echo '🔎 Validating PATH for Windows (/mnt) contamination...'
    scan_path="${VALIDATE_PATH:-$PATH}"
    # /mnt/<single-letter>/ = a Windows drive mount. The trailing slash keeps
    # /mnt/wsl/... (WSL-internal) from matching.
    leaked=$(printf '%s\n' "$scan_path" | tr ':' '\n' | grep -nE '^/mnt/[a-zA-Z]/' || true)
    if [[ -z "$leaked" ]]; then
      echo '✅ No Windows (/mnt/<drive>) entries in PATH'
      exit 0
    fi
    count=$(printf '%s\n' "$leaked" | wc -l | tr -d ' ')
    echo "⚠️  Found ${count} Windows path entr(ies) leaking into PATH (position:path):"
    printf '%s\n' "$leaked" | sed 's/^/    /'
    echo '    Hint: set [interop] appendWindowsPath=false in /etc/wsl.conf, then `wsl --shutdown`.'
    exit 2

# Doctor: environment diagnostics and guardrails (body: scripts/doctor.sh).
# Deliberately a linewise plain-bash wrapper, NOT a shebang recipe: on native
# Windows, shebang recipes need cygpath (absent from a stock PowerShell PATH),
# and the doctor must start in exactly that broken state to teach the fix.
[doc('Doctor: environment diagnostics and guardrails')]
[group('doctor')]
doctor:
    @bash scripts/doctor.sh

# The checks move from scripts/doctor.sh into tools/doctor one group at a
# time. Every path that runs the doctor builds first, so no machine diagnoses
# itself with a build older than its checkout.
[doc('Build doctor, skills-lock and agent-plugins (doctor never installs a compiler)')]
[group('doctor')]
doctor-build:
    @cd tools/doctor && CGO_ENABLED=0 GOTOOLCHAIN=local mise exec -- go build -trimpath -o ../../output/doctor/ ./...

# After a pull: every tool whose `*-build` line of doctor can say that it is
# older than its source. agent-hook is not one of them; the sync builds it.
[doc('Build every tool again that just doctor finds stale after a pull')]
[group('doctor')]
tools-build: doctor-build ca-doctor-build crypto-doctor-build kernel-doctor-build jev-build

# Explicit builds only: doctor itself must not install or download a compiler.
# Linewise recipes also start from PowerShell without shebang/cygpath setup.
[doc('Build the CA doctor tool (doctor never installs a compiler)')]
[group('doctor')]
ca-doctor-build:
    @cd tools/ca-doctor && CGO_ENABLED=0 GOTOOLCHAIN=local mise exec -- go build -trimpath -o ../../output/ca-doctor/ .

# Run the built CA doctor (build it first with ca-doctor-build)
[group('doctor')]
ca-doctor *args:
    @bash -c 'bin=output/ca-doctor/ca-doctor; case "$(uname -s)" in MINGW*|MSYS*|CYGWIN*) bin="$bin.exe" ;; esac; if [ ! -x "$bin" ]; then echo "WARN ca-build - run just ca-doctor-build first"; exit 1; fi; exec "$bin" --source tools/ca-doctor "$@"' -- {{ args }}

# Build the crypto doctor: it lists the RSA and ECC keys of this machine and
# what a break would do to them. It reads and never writes (crypto-doctor --help).
[doc('Build the crypto doctor (reads this machine, never writes)')]
[group('doctor')]
crypto-doctor-build:
    @cd tools/crypto-doctor && CGO_ENABLED=0 GOTOOLCHAIN=local mise exec -- go build -trimpath -o ../../output/crypto-doctor/ .

# Run the built crypto doctor (build it first with crypto-doctor-build)
[doc('Run the crypto doctor: RSA and ECC keys of this machine and what to replace them with')]
[group('doctor')]
crypto-doctor *args:
    @bash -c 'bin=output/crypto-doctor/crypto-doctor; case "$(uname -s)" in MINGW*|MSYS*|CYGWIN*) bin="$bin.exe" ;; esac; if [ ! -x "$bin" ]; then echo "WARN crypto-build - run just crypto-doctor-build first"; exit 1; fi; exec "$bin" --source tools/crypto-doctor "$@"' -- {{ args }}

# macOS: write a candidate of /private/etc/ssl/cert.pem (what Apple's LibreSSL
# clients read) without the incident's untrustedRoots, into
# output/ca-os-bundle/; no root needed. Review it, then run ca-os-bundle-apply
# with the two hashes it prints (docs/runbook/ca-doctor.md).
# Write a candidate OS CA bundle without an incident's untrusted roots
[doc('Write a candidate OS CA bundle without the untrusted roots of an incident')]
[group('doctor')]
[macos]
ca-os-bundle-candidate incident="emudhra-2026": ca-doctor-build
    @mkdir -p output/ca-os-bundle
    @rm -f output/ca-os-bundle/cert.pem
    output/ca-doctor/ca-doctor os-bundle --source tools/ca-doctor --incident {{ incident }} --in /private/etc/ssl/cert.pem --out output/ca-os-bundle/cert.pem

# macOS, sudo: replace /private/etc/ssl/cert.pem with the candidate, only if
# both hashes are the candidate run's; the old bundle is kept beside it.
# Install the candidate OS CA bundle after a backup
[doc('Install the candidate OS CA bundle after a backup (macOS, sudo)')]
[group('doctor')]
[macos]
ca-os-bundle-apply input_sha candidate_sha incident="emudhra-2026":
    sudo output/ca-doctor/ca-doctor os-bundle --source tools/ca-doctor --incident {{ incident }} --in /private/etc/ssl/cert.pem --apply --expect-sha256 {{ input_sha }} --expect-out-sha256 {{ candidate_sha }} --backup "/private/etc/ssl/cert.pem.dotfiles-backup-$(date +%Y%m%d-%H%M%S)"

# Static native binaries for each supported OS/CPU; no C toolchain required.
[group('doctor')]
ca-doctor-build-all:
    @bash -c 'set -eu; for target in linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64; do os="${target%/*}"; arch="${target#*/}"; suffix=""; if [ "$os" = windows ]; then suffix=.exe; fi; (cd tools/ca-doctor && CGO_ENABLED=0 GOTOOLCHAIN=local GOOS="$os" GOARCH="$arch" mise exec -- go build -trimpath -o "../../output/ca-doctor/ca-doctor-$os-$arch$suffix" .); done'

# Opt-in binary evidence inventory; never called implicitly by doctor.
[group('doctor')]
brotli-doctor-build:
    @cd tools/brotli-doctor && CGO_ENABLED=0 GOTOOLCHAIN=local mise exec -- go build -trimpath -o ../../output/brotli-doctor/ .

# Run the built Brotli doctor (build it first with brotli-doctor-build)
[group('doctor')]
[positional-arguments]
brotli-doctor *args:
    @bash -c 'bin=output/brotli-doctor/brotli-doctor; case "$(uname -s)" in MINGW*|MSYS*|CYGWIN*) bin="$bin.exe" ;; esac; if [ ! -x "$bin" ]; then echo "WARN brotli-build - run just brotli-doctor-build first"; exit 1; fi; exec "$bin" "$@"' -- "$@"

# Build the Brotli doctor for every OS and CPU it ships to
[group('doctor')]
brotli-doctor-build-all:
    @bash -c 'set -eu; for target in linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64; do os="${target%/*}"; arch="${target#*/}"; suffix=""; if [ "$os" = windows ]; then suffix=.exe; fi; (cd tools/brotli-doctor && CGO_ENABLED=0 GOTOOLCHAIN=local GOOS="$os" GOARCH="$arch" mise exec -- go build -trimpath -o "../../output/brotli-doctor/brotli-doctor-$os-$arch$suffix" .); done'

# Build the skills doctor: it checks the installed agent skills against reviewed
# records of attacks on published skills. It never writes (skills-doctor --help).
[doc('Build the skills doctor (reads this machine, never writes)')]
[group('doctor')]
skills-doctor-build:
    @cd tools/skills-doctor && CGO_ENABLED=0 GOTOOLCHAIN=local mise exec -- go build -trimpath -o ../../output/skills-doctor/ .

# Run the built skills doctor (build it first with skills-doctor-build). Opt-in:
# it reads every installed skill, so just doctor does not call it.
[doc('Run the skills doctor: installed skills against known attacks (--upstream, --podman, --root)')]
[group('doctor')]
[positional-arguments]
skills-doctor *args:
    @bash -c 'bin=output/skills-doctor/skills-doctor; case "$(uname -s)" in MINGW*|MSYS*|CYGWIN*) bin="$bin.exe" ;; esac; if [ ! -x "$bin" ]; then echo "WARN skills-build - run just skills-doctor-build first"; exit 1; fi; exec "$bin" --source tools/skills-doctor "$@"' -- "$@"

# Opt-in Linux kernel CVE evidence. Compares the kernel version a host
# reports against reviewed, source-cited fix floors; never a verdict, and it
# patches nothing. doctor treats its output as advisory only (ADR-0065).
[doc('Build the Linux kernel CVE evidence tool (advisory, patches nothing)')]
[group('doctor')]
kernel-doctor-build:
    @cd tools/kernel-doctor && CGO_ENABLED=0 GOTOOLCHAIN=local mise exec -- go build -trimpath -o ../../output/kernel-doctor/ .

# Run the built kernel doctor (build it first with kernel-doctor-build)
[group('doctor')]
[positional-arguments]
kernel-doctor *args:
    @bash -c 'bin=output/kernel-doctor/kernel-doctor; case "$(uname -s)" in MINGW*|MSYS*|CYGWIN*) bin="$bin.exe" ;; esac; if [ ! -x "$bin" ]; then echo "WARN kernel-build - run just kernel-doctor-build first"; exit 1; fi; exec "$bin" --source tools/kernel-doctor "$@"' -- "$@"

# Build the kernel doctor for every OS and CPU it ships to
[group('doctor')]
kernel-doctor-build-all:
    @bash -c 'set -eu; for target in linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64; do os="${target%/*}"; arch="${target#*/}"; suffix=""; if [ "$os" = windows ]; then suffix=.exe; fi; (cd tools/kernel-doctor && CGO_ENABLED=0 GOTOOLCHAIN=local GOOS="$os" GOARCH="$arch" mise exec -- go build -trimpath -o "../../output/kernel-doctor/kernel-doctor-$os-$arch$suffix" .); done'

# Prune rogue global installs of mise-managed AI CLIs (codex/claude-code/
# copilot/pi). A stray `npm install -g` — codex's built-in `codex update`
# most of all — drops the package into the active node's global each time,
# shadowing the mise npm-backend version per node version (and EPERM on
# Windows for a running exe). Removes them across every node version and
# reshims; exits 1 while a copy is still there. Linewise (no shebang) so it
# runs from PowerShell without cygpath, same as `doctor`. Idempotent.
[doc('Prune rogue global npm installs of the mise-managed AI CLIs')]
[group('setup')]
prune-rogue-npm-globals: doctor-build
    @output/doctor/doctor npm-rogue --prune

# The retired Coder stack's wrappers were symlinked into ~/.local/bin by a
# recipe that no longer exists, so nothing else will ever clean them up. Each
# now points at a deleted file: a dangling symlink that still wins PATH, so
# `cdr …` fails with a confusing "No such file or directory" rather than
# "command not found". Removes only symlinks whose target is gone, and only
# these five names, so a real binary someone put there is never touched.
# Idempotent; prints nothing to do when there is nothing.
[doc('Remove the retired Coder dangling symlinks in ~/.local/bin')]
[group('setup')]
[script]
prune-retired-cdr-symlinks:
    set -euo pipefail
    found=0
    for name in cdr cdr-header cdr-job cdr-exec cdr-project; do
      link="${HOME}/.local/bin/${name}"
      if [ -L "$link" ] && [ ! -e "$link" ]; then
        target="$(readlink "$link")"
        rm -- "$link"
        echo "✓ removed dangling symlink: $link -> $target"
        found=$((found + 1))
      elif [ -L "$link" ]; then
        echo "⚠ $link still resolves; left alone (check it by hand)"
      fi
    done
    [ "$found" -eq 0 ] && echo "nothing to prune" || true

# ADR 0044: remove the Python tools the uv + ruff + ty trio retired -- mypy /
# pyright executables (pyright as a rogue npm global), `uv tool` mypy / ruff,
# Homebrew ruff / pyright, mise ruff / ty versions the config no longer pins.
# `just doctor` lists them under `python-retired`. Linewise like the recipe above.
[doc('Remove the Python tools the uv + ruff + ty trio retired')]
[group('setup')]
prune-retired-python-tools: doctor-build
    @output/doctor/doctor python-retired --prune

# ADR 0044: move the ruff or ty pin in root/emulator/RTTM/mise at once (justfile uvx
# gates use lint-group pins + locks), re-lock all three uv projects,
# and print the hironow/skills follow-up. Dependabot ignores both tools, so this
# is the path a pin moves through. Usage: just bump-tool ruff 0.15.23 / just bump-tool ty 0.0.79
[doc('Move the ruff or ty pin everywhere and re-lock the uv projects')]
[group('setup')]
bump-tool tool version:
    @DOTFILES_CLI_CWD={{ quote(justfile_directory()) }} mise exec -- go -C tools/bump-tool run -exec "bash ../../scripts/just_cli_cwd.sh" . {{ quote(tool) }} {{ quote(version) }}

# ------------------------------
# Connect sets
# ------------------------------

# Connect: tunnel to Cloud SQL (cloud-sql-proxy v2)
[group('cloud')]
connect-gcloud-sql:
    # Requires env: GCLOUD_SQL_INSTANCE, LOCAL_SQL_PORT
    [[ -n "${GCLOUD_SQL_INSTANCE:-}" ]] || { echo 'ERROR: environment variable GCLOUD_SQL_INSTANCE not set'; exit 1; }
    [[ -n "${LOCAL_SQL_PORT:-}" ]] || { echo 'ERROR: environment variable LOCAL_SQL_PORT not set'; exit 1; }
    cloud-sql-proxy --port ${LOCAL_SQL_PORT} --private-ip ${GCLOUD_SQL_INSTANCE}

# Connect: start Azurite locally
[group('cloud')]
connect-azurite:
    azurite --silent --location .azurite --debug .azurite/debug.log

# ------------------------------
# Cloud sets
# ------------------------------

# List: gcloud configurations
[group('cloud')]
gcloud-list:
    gcloud config configurations list

# Audit a GCP project for anything that accumulates cost with no bound: an
# Artifact Registry repository with no DELETE policy or still in dry run, a
# bucket with no lifecycle (Cloud Build's default one above all), a disk or
# address nobody uses, a SQL instance that bills while STOPPED, a missing
# budget, nodes left up, a scheduler job that stopped stopping things.
#
# READ-ONLY: every probe is a `gcloud … list`, so it needs no change window.
# Fix findings through IaC, never by hand -- the next apply would undo it.
# The project (and the optional billing account) are ARGUMENTS: ids never enter
# a tracked file, and neither does the report, so redirect it somewhere local.
#   just gcp-cost-audit my-project > ~/audit.txt
#   just gcp-cost-audit my-project --billing-account 0X0X0X-0X0X0X-0X0X0X
#   just gcp-cost-audit my-project --location a-region   # the scheduler leg
# A check whose flag is missing is reported as "not verified" at WARN, never at
# OK: pass BOTH flags for a run that checks everything.
# Exit 1 when something has no bound or a check could not be verified.
# docs/agents/gcp-cost-guardrails.md.
[doc('Audit a GCP project for unbounded cost; read-only, project is an argument')]
[group('cloud')]
gcp-cost-audit project *args:
    @DOTFILES_CLI_CWD={{ quote(justfile_directory()) }} mise exec -- go -C tools/gcp-cost-audit run -exec "bash ../../scripts/just_cli_cwd.sh" . {{ quote(project) }} {{ args }}

# List: Azure accounts
[group('cloud')]
azure-list:
    az account list --output table

# Local AWS profiles: select this checkout's verified provider, even in stale shells.
# Windows retains its standalone AWS installation (the HTTP backend excludes it).
AWS_CLI := if os() == "windows" { "aws" } else { CLI_TOOLS_MISE + " exec http:aws -- aws" }

# List: AWS profiles (local configuration only)
[group('cloud')]
aws-list:
    {{ AWS_CLI }} configure list-profiles

# List: Alibaba Cloud profiles (local configuration only)
[group('cloud')]
alibaba-list:
    aliyun configure list

# List: Akamai Cloud (Linode) users (local configuration only)
[group('cloud')]
akamai-list:
    linode-cli show-users

# List: Dataform (BigQuery) tables, ELT (Extract, Load, Transform) not ETL (Extract, Transform, Load)
[group('cloud')]
elt-list:
    dataform listtables bigquery

# ------------------------------
# Version checks
# ------------------------------

# Version check: verify NVCC version (CUDA hosts only — no CUDA on macOS)
[group('doctor')]
[linux]
[windows]
check-version-nvcc expected:
    # Usage: just check-version-nvcc <EXPECTED_NVCC_VERSION>
    version=$(nvcc --version | sed -n 's/.*release \([0-9.]*\).*/\1/p' | head -n1); if [ "${version}" != "{{ expected }}" ]; then echo "ERROR: Expected NVCC version {{ expected }}, but found ${version}"; exit 1; fi

# Version check: verify PyTorch version
[group('doctor')]
check-version-torch expected:
    # Usage: just check-version-torch <EXPECTED_TORCH_VERSION>
    version=$(python3 -c "import torch; print(torch.__version__)" 2>/dev/null || true); if [ -z "${version}" ]; then echo "ERROR: PyTorch is not installed"; exit 1; elif [ "${version}" != "{{ expected }}" ]; then echo "ERROR: Expected PyTorch version {{ expected }}, but found ${version}"; exit 1; fi

# ------------------------------
# Pages site (index.html + site/, ADR-0076)
# ------------------------------

# Site: copy the browser build of @ui-sdk/web into site/vendor/ui-sdk/<version>/.
# bun installs it in a temp folder and checks the registry's integrity; min_age
# is the seven-day wait (docs/agents/web-ui.md). Writes a SHA-256 for every file
# and PROVENANCE.json, which tests/unit/test_site_vendor.py checks.
[doc('Site: vendor the browser build of the ui-sdk web package')]
[group('site')]
[script]
[unix]
site-vendor-ui-sdk version min_age="7d":
    set -euo pipefail
    version={{ quote(version) }}
    [[ "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]+)?$ ]] || { echo "not an exact version: $version" >&2; exit 2; }
    tmp="$(mktemp -d)"
    trap 'rm -rf "$tmp"' EXIT
    printf '{"private":true}\n' > "$tmp/package.json"
    (cd "$tmp" && bun add --no-env-file --exact --ignore-scripts --minimum-release-age {{ quote(min_age) }} "@ui-sdk/web@$version")
    pkg="$tmp/node_modules/@ui-sdk/web"
    [ "$(jq -r .version "$pkg/package.json")" = "$version" ] || { echo "bun installed another version" >&2; exit 1; }
    integrity="$(cd "$tmp" && bun info --no-env-file "@ui-sdk/web@$version" --json | jq -r .dist.integrity)"
    published="$(cd "$tmp" && bun info --no-env-file @ui-sdk/web time --json | jq -r --arg v "$version" '.[$v]')"
    dest="site/vendor/ui-sdk/$version"
    rm -rf site/vendor/ui-sdk
    mkdir -p "$dest"
    cp -R "$pkg/browser/." "$dest/"
    cp "$pkg/LICENSE" "$dest/LICENSE"
    jq -n --arg v "$version" --arg i "$integrity" --arg p "$published" --arg a {{ quote(min_age) }} \
      '{package: "@ui-sdk/web", version: $v, integrity: $i, published: $p, min_release_age: $a}' > "$dest/PROVENANCE.json"
    (cd "$dest" && find . -type f ! -name SHA256SUMS | LC_ALL=C sort | xargs shasum -a 256 > SHA256SUMS)
    echo "vendored @ui-sdk/web@$version into $dest"

# Site: compare the vendored copy with the registry. Installs the recorded
# version again in a temp folder (no wait: it is already adopted) and diffs it.
[doc('Site: compare the vendored ui-sdk copy with the registry')]
[group('site')]
[script]
[unix]
site-vendor-ui-sdk-check:
    set -euo pipefail
    folders=(site/vendor/ui-sdk/*/)
    [ "${#folders[@]}" -eq 1 ] || { echo "expected one vendored version" >&2; exit 1; }
    dest="${folders[0]%/}"
    version="$(jq -r .version "$dest/PROVENANCE.json")"
    tmp="$(mktemp -d)"
    trap 'rm -rf "$tmp"' EXIT
    printf '{"private":true}\n' > "$tmp/package.json"
    (cd "$tmp" && bun add --no-env-file --exact --ignore-scripts --minimum-release-age 0 "@ui-sdk/web@$version" >/dev/null)
    pkg="$tmp/node_modules/@ui-sdk/web"
    diff -r --exclude=LICENSE --exclude=PROVENANCE.json --exclude=SHA256SUMS "$pkg/browser" "$dest"
    cmp "$pkg/LICENSE" "$dest/LICENSE"
    registry="$(cd "$tmp" && bun info --no-env-file "@ui-sdk/web@$version" --json | jq -r .dist.integrity)"
    [ "$registry" = "$(jq -r .integrity "$dest/PROVENANCE.json")" ] || { echo "integrity differs from the registry" >&2; exit 1; }
    echo "OK site/vendor/ui-sdk/$version equals @ui-sdk/web@$version on the registry ($registry)"

# Site: serve the page on http://127.0.0.1:<port>/ to look at it. Copies only
# index.html and site/ into a temp folder, because the checkout also holds
# private/ (keys and certificates). Port 4173: 8080 is the Firestore emulator.
[doc('Site: serve the page on 127.0.0.1 to look at it')]
[group('site')]
[script]
[unix]
site-serve port="4173":
    set -euo pipefail
    tmp="$(mktemp -d)"
    trap 'rm -rf "$tmp"' EXIT
    git ls-files -z --cached --others --exclude-standard -- index.html site | tar --null -T - -cf - | tar -xf - -C "$tmp"
    echo "serving http://127.0.0.1:{{ port }}/ (Ctrl-C stops it)"
    cd tools/simple-server && mise exec -- go run . -host 127.0.0.1 -port {{ port }} -dir "$tmp"

# ------------------------------
# TLS checks
# ------------------------------

# Check: run local HTTPS server (Go) on port 443
# Access via https://localhost.hironow.dev/ (no port suffix required).
# Requires sudo for privileged port binding and to read the root-owned
# Let's Encrypt certificate files under private/certificates/live/.
[doc('Check: run the local HTTPS server on port 443 (needs sudo)')]
[group('doctor')]
[unix]
check-localhost-tls port="443":
    sudo go run tools/simple-server/main.go -port {{ port }} -cert ./private/certificates/live/localhost.hironow.dev/fullchain.pem -key ./private/certificates/live/localhost.hironow.dev/privkey.pem -dir ./docs

# Run Semgrep's auto config over the repository
[group('lint')]
semgrep:
    {{ UV_RUN }} semgrep --config=auto .

# ------------------------------
# Claude Code
# ------------------------------

# Skills: manage Claude Code skills via bunx
# Usage: just skills ls              (default config)
#        just env=a skills ls -g     (env: p=personal, a/b/c=work)
env := ""

# Run the bunx skills CLI, for a Claude home when env=p|a|b|c|d
[group('agents')]
[script]
skills *args:
    set -eu -o pipefail
    config_dir=""
    case "{{ env }}" in
      p) config_dir="$HOME/.claude" ;;
      a) config_dir="$HOME/.claude-work-a" ;;
      b) config_dir="$HOME/.claude-work-b" ;;
      c) config_dir="$HOME/.claude-work-c" ;;
      d) config_dir="$HOME/.claude-work-d" ;;
      "") ;;
      *) echo "ERROR: unknown env '{{ env }}'. Use: p, a, b, c, d"; exit 1 ;;
    esac
    if [ -n "$config_dir" ]; then
      CLAUDE_CONFIG_DIR="$config_dir" bunx skills {{ args }}
    else
      bunx skills {{ args }}
    fi

# Skills (ADR 0043): every skill, self-authored or third-party, is declared in
# dump/harness/skill-lock.json, lives in the bunx skills CLI store
# (~/.agents/skills) and reaches each agent home as a relative symlink placed
# by skills-lock (tools/doctor). Procedure: docs/agents/skills-maintenance.md.

# Refuses to drop a hironow/skills record silently (--allow-self-drop).
# Run after `bunx skills add/update/remove`.
# Normalize ~/.agents/.skill-lock.json into dump/harness/skill-lock.json
[doc('Normalize the CLI skill lock into dump/harness/skill-lock.json')]
[group('agents')]
dump-skills-lock *args: doctor-build
    @output/doctor/skills-lock dump {{ args }}

# Best-effort (upstream HEAD); hironow/skills installed last so ours wins a
# name collision; ends with skills-place.
[doc('Restore declared skills and set up the Rex skill and hooks when Rex is installed')]
[group('agents')]
restore-skills-lock *args: doctor-build
    @output/doctor/skills-lock restore {{ args }}

[doc('Manage the Rex skill and hooks (status, setup or remove; preview changes with --dry-run)')]
[group('agents')]
skills-rex action='status' *args: doctor-build
    @output/doctor/skills-lock rex-{{ quote(action) }} {{ args }}

# Idempotent; copies where symlinks are unavailable; a differing real
# directory is kept and reported (--force replaces it).
# Link every declared skill from the store into each agent home
[doc('Link every declared skill from the store into each agent home')]
[group('agents')]
skills-place *args: doctor-build
    @output/doctor/skills-lock place {{ args }}

# Run after a hironow/skills merge or any upstream change. `--only <name>` moves
# one declared skill and records its new hash (`just agent-bump` uses it).
# Refresh the CLI store (pinned `skills update -g -y`), then re-place the homes
[doc('Refresh the skill store, then re-place the homes')]
[group('agents')]
skills-update *args: doctor-build
    @output/doctor/skills-lock update {{ args }}

# Codex runs a hook only once it is trusted. `just sync-agents x` already runs
# this; it trusts exactly the hooks sync renders from .claude/settings.hooks.json,
# and agent-hook's guards as the home's stable link renders them.
# --check: report only.
# Trust the Codex hooks dotfiles placed (through Codex's app-server)
[doc('Trust the Codex hooks dotfiles placed')]
[group('agents')]
codex-hooks-trust *args:
    @{{ UV_RUN }} scripts/codex_hooks_trust.py {{ args }}

# Windows: Codex's sandbox reads the profile through inherited ACL entries, and
# a mise data dir that does not inherit leaves rtk and every mise tool "access
# denied" in it. `just sync-agents x` already runs this. --check: report only.
# Let Codex's Windows sandbox run the mise tools (grants it read on mise's dir)
[doc('Let the Codex Windows sandbox run the mise tools')]
[group('agents')]
codex-sandbox-tools *args:
    @{{ UV_RUN }} scripts/codex_sandbox_tools.py {{ args }}

# hironow/skills wins name collisions (ADR 0043).
# CI barrier: no third-party skill in the declaration shadows a hironow/skills name
[doc('CI barrier: no third-party skill shadows a hironow/skills name')]
[group('lint')]
skills-lock-check: doctor-build
    @output/doctor/skills-lock check

# CDP

# Start Chrome Dev with remote debugging
[group('debug')]
[macos]
start-cdp:
    @echo "Starting Chrome Dev with remote debugging on port 9222..."
    "/Applications/Google Chrome Dev.app/Contents/MacOS/Google Chrome Dev" --remote-debugging-port=9222 --user-data-dir="$HOME/chrome-dev-profile"

# Start Chrome Dev for debugging
[group('debug')]
[macos]
debug-cdp:
    @echo "Starting Chrome Dev for debugging with remote debugging on port 9222..."
    "/Applications/Google Chrome Dev.app/Contents/MacOS/Google Chrome Dev" --remote-debugging-port=9222 --user-data-dir="$HOME/chrome-debug-profile"

# ------------------------------
# DNS Tools
# ------------------------------

# DNS: lookup all records for a domain
[group('dns')]
dns-lookup domain:
    @DOTFILES_CLI_CWD={{ quote(justfile_directory()) }} mise exec -- go -C tools/dns-records run -exec "bash ../../scripts/just_cli_cwd.sh" . lookup {{ quote(domain) }}

# DNS: compare records across public DNS servers (Google, Cloudflare, Quad9)
[group('dns')]
dns-compare domain:
    @DOTFILES_CLI_CWD={{ quote(justfile_directory()) }} mise exec -- go -C tools/dns-records run -exec "bash ../../scripts/just_cli_cwd.sh" . compare {{ quote(domain) }}

# DNS: check migration readiness (compare live vs target nameserver)
[group('dns')]
dns-migrate-check domain target_ns:
    @DOTFILES_CLI_CWD={{ quote(justfile_directory()) }} mise exec -- go -C tools/dns-records run -exec "bash ../../scripts/just_cli_cwd.sh" . migration {{ quote(domain) }} {{ quote(target_ns) }}

# DNS: check propagation status across global DNS servers
[group('dns')]
dns-propagation domain:
    @DOTFILES_CLI_CWD={{ quote(justfile_directory()) }} mise exec -- go -C tools/dns-records run -exec "bash ../../scripts/just_cli_cwd.sh" . propagation {{ quote(domain) }}

# DNS: scan for subdomain takeover vulnerabilities
[group('dns')]
scan domain:
    subfinder -d {{ domain }} | httpx -silent | nuclei -tags takeover
    @echo "if you want check own subdomains, run: subfinder -d {{ domain }}"

# Check free before access network
[group('doctor')]
[unix]
check-free:
    @sudo lsof -i -P -n +c 0 | grep LISTEN | grep -vE "127.0.0.1|\[::1\]|ControlCenter|rapportd|symptomsd|launchd" | column -t

# Open docs in mo viewer (live-reload)
[group('site')]
docs-view:
    mo --clear --no-open
    mo --foreground -w 'docs/**/*.md'

# --- tofu/tailnet: the tailnet's policy file ------------------------------
#
# State in the OLD personal project's state bucket (prefix tailnet), encrypted
# by passphrase like the retired stack's; tofu/tailnet/README.md. This stack
# lives in a public repo, so it stays out of the private exe project: a bucket
# or KMS key of that project would tie the two together. The Tailscale
# credential comes from the environment only, never a variable, so it cannot
# reach state or a plan.

_TAILNET_DIR := "tofu/tailnet"

# Build the TF_ENCRYPTION HCL payload from the local passphrase: pbkdf2 +
# aes_gcm, enforced for the state and for saved plans, mirroring the static
# block in tofu/tailnet/main.tf. This is the mechanism the retired Coder stack
# used, kept here with its OWN passphrase file so nothing of this stack depended
# on that one. Generate it once with
# umask 077 && openssl rand -base64 48 > ~/.config/tofu/tailnet.passphrase
[script]
_tailnet-encryption:
    set -euo pipefail
    pass=$(cat "${HOME}/.config/tofu/tailnet.passphrase")
    cat <<EOF
    key_provider "pbkdf2" "default" {
      passphrase = "${pass}"
    }
    method "aes_gcm" "default" {
      keys = key_provider.pbkdf2.default
    }
    state {
      method   = method.aes_gcm.default
      enforced = true
    }
    plan {
      method   = method.aes_gcm.default
      enforced = true
    }
    EOF

[script]
_tailnet-tofu *args:
    set -euo pipefail
    cd "{{ justfile_directory() }}/{{ _TAILNET_DIR }}"
    TF_ENCRYPTION="$(just _tailnet-encryption)"
    export TF_ENCRYPTION
    exec mise x -- tofu {{ args }}

# Initialise the backend. Bucket and prefix are spelled out in main.tf: both
# are public values, and a partial config could start a second, empty state.
[doc('Initialise the tailnet stack backend')]
[group('tailnet')]
tailnet-init *args:
    @just _tailnet-tofu init -input=false {{ args }}

# Offline invariant tests (plan + a mock provider, no credentials, no network).
[group('tailnet')]
tailnet-test *args:
    cd {{ _TAILNET_DIR }} && mise x -- tofu test {{ args }}

# Needs a Tailscale API key (TAILSCALE_API_KEY) or an OAuth client
# (TAILSCALE_OAUTH_CLIENT_ID and _SECRET), the old personal project's ADC for
# the state bucket, and ~/.config/tofu/tailnet.passphrase.
# Plan against the live tailnet, saved for review.
[doc('Plan against the live tailnet, saved for review')]
[group('tailnet')]
[script]
tailnet-plan *args:
    set -euo pipefail
    if [ -z "${TAILSCALE_API_KEY:-}" ] && [ -z "${TAILSCALE_OAUTH_CLIENT_ID:-}" ]; then
      echo "tailnet-plan: set TAILSCALE_API_KEY, or TAILSCALE_OAUTH_CLIENT_ID and TAILSCALE_OAUTH_CLIENT_SECRET" >&2
      exit 1
    fi
    just _tailnet-tofu plan -input=false -out=tailnet.tfplan {{ args }}
    echo '📋 saved plan: {{ _TAILNET_DIR }}/tailnet.tfplan (encrypted, gitignored)'

# `--expect-changes FILE` (relative to the stack directory) holds the plan to
# a reviewed change list.
# Summarise the saved plan by address.
[doc('Summarise the saved tailnet plan by address')]
[group('tailnet')]
tailnet-plan-summary *args:
    @just _tailnet-tofu show -json tailnet.tfplan | DOTFILES_CLI_CWD={{ quote(justfile_directory() / _TAILNET_DIR) }} mise exec -- go -C tools/tofu-plan-summary run -exec "bash ../../scripts/just_cli_cwd.sh" . {{ args }}

# OPERATOR ONLY. Applies the saved plan.
[group('tailnet')]
tailnet-apply:
    @just _tailnet-tofu apply -input=false tailnet.tfplan

# ------------------------------
# Emulator (emulator/) — vendored local emulator stack
# Scripts select Podman/provider explicitly; recipes cd into emulator/.
# ------------------------------

# nobuild=yes skips image build. More: emu-up-group/-only/-full. COMPOSE_PROFILES
# is cleared so a stray shell env can't drag in heavy services.
# Start the lite profile: firebase + spanner + pgadapter + postgres (GCP core)
[doc('Start the lite profile: firebase + spanner + pgadapter + postgres')]
[group('emulator')]
emu-up nobuild='no':
    cd emulator && if [ '{{ nobuild }}' = 'yes' ]; then COMPOSE_PROFILES= bash scripts/start-services.sh --no-build; else COMPOSE_PROFILES= bash scripts/start-services.sh; fi

# Explicit alias for the lite default above.
alias emu-up-lite := emu-up

# Bypasses profile gating; consumers reuse this (e.g. runops on :9399).
# e.g. `just emu-up-only firebase-emulator` brings up only Firebase.
# Start exactly the named service(s) (+ their depends_on)
[doc('Start exactly the named services and their depends_on')]
[group('emulator')]
emu-up-only +services:
    cd emulator && COMPOSE_PROFILES= bash scripts/start-services.sh {{ services }}

# Groups: bigtable search graph vector ml inspect full.
# e.g. `just emu-up-group search` = lite + Elasticsearch.
# Start lite + a capability group
[doc('Start lite + a capability group')]
[group('emulator')]
emu-up-group group nobuild='no':
    cd emulator && if [ '{{ nobuild }}' = 'yes' ]; then COMPOSE_PROFILES='{{ group }}' bash scripts/start-services.sh --no-build; else COMPOSE_PROFILES='{{ group }}' bash scripts/start-services.sh; fi

# Start the whole heavy stack (every data service; excludes interactive *-cli).
[group('emulator')]
emu-up-full nobuild='no':
    cd emulator && if [ '{{ nobuild }}' = 'yes' ]; then COMPOSE_PROFILES=full bash scripts/start-services.sh --no-build; else COMPOSE_PROFILES=full bash scripts/start-services.sh; fi

# One-shot LITE: clean volumes -> prebuild lite images -> up lite -> wait
[group('emulator')]
[script]
emu-start:
    set -euo pipefail
    if [ -n "${DOTFILES_PODMAN_RUN_MANIFEST:-}" ] || [ "${DOTFILES_E2E_REQUIRED:-}" = 1 ]; then echo 'Use tests.utils.isolation start for isolated runs; refusing shared resources' >&2; exit 2; fi
    cd emulator
    echo '🧹 Cleaning old volumes...'
    # `down` is profile-gated: without all profiles enabled it only tears down
    # the default (lite) services, orphaning any profiled heavy containers.
    COMPOSE_PROFILES=full,cli {{ PODMAN_COMPOSE }} down -v --remove-orphans
    bash scripts/prebuild-images.sh firebase-emulator postgres
    COMPOSE_PROFILES= bash scripts/start-services.sh
    bash scripts/wait-for-services.sh --default 30 --postgres 60

# One-shot FULL: clean volumes -> prebuild heavy images -> up everything -> wait
[group('emulator')]
[script]
emu-start-full:
    set -euo pipefail
    if [ -n "${DOTFILES_PODMAN_RUN_MANIFEST:-}" ] || [ "${DOTFILES_E2E_REQUIRED:-}" = 1 ]; then echo 'Use tests.utils.isolation start for isolated runs; refusing shared resources' >&2; exit 2; fi
    cd emulator
    echo '🧹 Cleaning old volumes...'
    # `down` is profile-gated; enable all profiles so every service is removed.
    COMPOSE_PROFILES=full,cli {{ PODMAN_COMPOSE }} down -v --remove-orphans
    bash scripts/prebuild-images.sh a2a-inspector firebase-emulator mcp-inspector postgres
    COMPOSE_PROFILES=full bash scripts/start-services.sh
    bash scripts/wait-for-services.sh --default 30 --a2a 60 --mcp 60 --postgres 60

# Stop emulators (with Firebase export)
[group('emulator')]
emu-stop:
    cd emulator && bash scripts/stop-services.sh

# Show emulator status (containers + endpoints)
[group('emulator')]
emu-check:
    cd emulator && bash scripts/check-status.sh

# Wait for emulator services to be ready
[group('emulator')]
emu-wait default='30' a2a='60' mcp='60' postgres='60':
    cd emulator && bash scripts/wait-for-services.sh --default {{ default }} --a2a {{ a2a }} --mcp {{ mcp }} --postgres {{ postgres }}

# Pre-build selected emulator images
[group('emulator')]
emu-prebuild images='a2a-inspector firebase-emulator mcp-inspector postgres':
    @if [ -n "${DOTFILES_PODMAN_RUN_MANIFEST:-}" ] || [ "${DOTFILES_E2E_REQUIRED:-}" = 1 ]; then echo 'Use tests.utils.isolation start for isolated builds; refusing shared resources' >&2; exit 2; fi
    cd emulator && bash scripts/prebuild-images.sh {{ images }}

# Clean up emulator volumes (deletes all data)
# COMPOSE_PROFILES=full,cli so the profile-gated `down` removes every service
# (lite + heavy + cli), not just the default-profile ones.
[doc('Clean up emulator volumes (deletes all data)')]
[group('emulator')]
emu-clean:
    @if [ -n "${DOTFILES_PODMAN_RUN_MANIFEST:-}" ] || [ "${DOTFILES_E2E_REQUIRED:-}" = 1 ]; then echo 'Use tests.utils.isolation cleanup for isolated runs; refusing shared resources' >&2; exit 2; fi
    cd emulator && COMPOSE_PROFILES=full,cli {{ PODMAN_COMPOSE }} down -v --remove-orphans

# Check emulator port usage before starting
[group('emulator')]
[script]
emu-port-check:
    set -uo pipefail
    echo '🔍 Checking emulator port usage...'
    # Includes the cross-stack collision ports (9399/4000/4400 firebase, 4317/4318
    # OTLP) that previously went unchecked and let runops-gateway double-bind.
    for port in 9099 8080 9399 4000 4400 8086 9010 9020 55432 7474 7687 8081 6274 6277 5252 6333 6334 5433 9200 9300 4317 4318; do
      result=$(witr --port "$port" --short 2>/dev/null || true)
      [ -n "$result" ] && echo "⚠️  Port $port: $result"
    done
    echo '✅ Port check finished.'

# Verify PostgreSQL 19 basics (version, uuidv7)
[group('emulator')]
emu-pg-verify:
    cd emulator && bash scripts/verify-postgres.sh

# Check gcloud auth (the CLI login and ADC) for emulator usage; changes nothing
[group('emulator')]
emu-gcloud-auth-check:
    @DOTFILES_CLI_CWD={{ quote(invocation_directory()) }} mise exec -- go -C tools/gcloud-auth-check run -exec "bash ../../scripts/just_cli_cwd.sh" .

# Update emulator deps (uv lock --upgrade + sync)
[group('emulator')]
emu-update:
    cd emulator && {{ UV }} lock --upgrade && {{ UV }} sync

# Run emulator tests (uv/pytest, vendored self-contained)
[group('emulator')]
emu-test path='tests/' opts='-v':
    cd emulator && {{ UV_RUN }} pytest '{{ path }}' '{{ opts }}'

# Run emulator fast tests (exclude e2e)
[group('emulator')]
emu-test-fast:
    cd emulator && bash scripts/run-tests-fast.sh

# Run emulator e2e tests only
[group('emulator')]
emu-test-e2e:
    cd emulator && bash scripts/run-tests-e2e.sh

# Format emulator (ruff + golangci-lint fmt for CLIs)
[group('emulator')]
[script]
emu-fmt:
    set -euo pipefail
    eval "$(mise activate bash)"
    cd emulator
    uv run --frozen --only-group lint ruff format .
    config="$PWD/../.golangci.yaml"
    for d in pgadapter-cli neo4j-cli elasticsearch-cli qdrant-cli bigtable-cli postgres-cli; do
      [ -f "$d/go.mod" ] && (cd "$d" && mise exec aqua:golangci/golangci-lint -- golangci-lint fmt --config "$config" ./...)
    done

# Lint emulator (ruff + semgrep root rules + markdownlint, emulator-scoped)
[group('emulator')]
[script]
emu-lint:
    set -euo pipefail
    uvx pytest -q tests/unit/test_emulator_exception_handlers.py
    eval "$(mise activate bash)"
    cd emulator
    # --frozen: install from the committed lock, never rewrite it (same three
    # commands as the Test Emulators workflow step).
    echo '🔍 ruff format --check...'
    uv run --frozen --only-group lint ruff format --check .
    echo '🔍 ruff check...'
    uv run --frozen --only-group lint ruff check .
    echo '🔍 ty (ADR 0044)...'
    uv run --frozen --group lint ty check
    echo '🔍 semgrep (root .semgrep/rules/python, emulator .semgrepignore)...'
    {{ SEMGREP }} --config ../.semgrep/rules/python/ --error .
    echo '🔍 markdownlint (git-tracked only; excludes .venv etc.)...'
    git ls-files -z '*.md' | xargs -0 -r mise x -- markdownlint-cli2

# Start emulate API emulators (vercel-labs/emulate) via bunx on host (base 4100; Ctrl+C, or
# `just emu-api-stop` if backgrounded)
# Override `services=` to drop any rejected by the published CLI (see emulator/emulate/README.md)
[doc('Start the emulate API emulators via bunx on the host (base 4100)')]
[group('emulator')]
[script]
emu-api services='github,google,slack,apple,microsoft,stripe,clerk,okta,resend':
    set -euo pipefail
    command -v bunx >/dev/null 2>&1 || { echo '❌ bunx not found (need bun)'; exit 127; }
    cd emulator/emulate
    echo "▶ emulate@0.8.0 services={{ services }} base=4100 (Ctrl+C to stop)"
    bunx emulate@0.8.0 --service '{{ services }}' --port 4100 --seed emulate.config.yaml

# Stop the emulate API emulators started by `just emu-api` (the host bunx/emulate process; no
# Podman container is involved, unlike emu-stop / tel-down)
[doc('Stop the emulate API emulators started by emu-api')]
[group('emulator')]
[script]
emu-api-stop:
    set -euo pipefail
    pids="$(pgrep -f 'emulate.* --service' 2>/dev/null || true)"
    if [ -z "$pids" ]; then
      echo 'ℹ️  emulate API is not running.'
      exit 0
    fi
    echo "▶ stopping emulate API (PIDs: $(echo "$pids" | tr '\n' ' '))"
    # shellcheck disable=SC2086
    kill $pids 2>/dev/null || true
    echo '✅ emulate API stopped.'

# ------------------------------
# Telemetry (telemetry/) — one grafana/otel-lgtm container (ADR 0072)
# ------------------------------

# Start telemetry stack (detached). Ensures the shared-otel-net network exists
# (shared with the emulator stack; telemetry compose references it as external).
[doc('Start the telemetry stack (detached)')]
[group('telemetry')]
tel-up:
    @if [ -n "${DOTFILES_PODMAN_RUN_MANIFEST:-}" ] || [ "${DOTFILES_E2E_REQUIRED:-}" = 1 ]; then echo 'Use tests.utils.isolation for isolated telemetry; refusing shared resources' >&2; exit 2; fi
    @podman network inspect shared-otel-net >/dev/null 2>&1 || podman network create shared-otel-net
    cd telemetry && {{ PODMAN_COMPOSE }} up -d

# Stop telemetry stack. --remove-orphans also stops containers of an older
# telemetry/compose.yaml (the five-container stack before ADR 0072).
[doc('Stop the telemetry stack')]
[group('telemetry')]
tel-down:
    @if [ -n "${DOTFILES_PODMAN_RUN_MANIFEST:-}" ] || [ "${DOTFILES_E2E_REQUIRED:-}" = 1 ]; then echo 'Use tests.utils.isolation for isolated telemetry; refusing shared resources' >&2; exit 2; fi
    cd telemetry && {{ PODMAN_COMPOSE }} down --remove-orphans

# Show telemetry stack status
[group('telemetry')]
tel-check:
    @if [ -n "${DOTFILES_PODMAN_RUN_MANIFEST:-}" ] || [ "${DOTFILES_E2E_REQUIRED:-}" = 1 ]; then echo 'Use tests.utils.isolation for isolated telemetry; refusing shared resources' >&2; exit 2; fi
    cd telemetry && {{ PODMAN_COMPOSE }} ps

# Tail telemetry logs (optional service name)
[group('telemetry')]
tel-logs svc='':
    @if [ -n "${DOTFILES_PODMAN_RUN_MANIFEST:-}" ] || [ "${DOTFILES_E2E_REQUIRED:-}" = 1 ]; then echo 'Use tests.utils.isolation for isolated telemetry; refusing shared resources' >&2; exit 2; fi
    cd telemetry && if [ -n {{ quote(svc) }} ]; then {{ PODMAN_COMPOSE }} logs -f {{ quote(svc) }}; else {{ PODMAN_COMPOSE }} logs -f; fi

# Provable glossary: `just glossary-check`, `just glossary generate`. Optional
# (`?`), so that a copy of this file alone still loads, as many tests need it.
# If the module goes missing, `just glossary-check` fails in glossary.yaml.
mod? glossary

# The glossary's gate with the pinned Quint. `just check` leaves it out: it also
# runs in the dev container, which has no Lean. CI runs it in glossary.yaml.
# Every model check asks an Apalache server. Starting one takes longer than most
# checks, so one server serves the whole gate; without its jar, Quint starts its own.
# The help follows the language of the machine, and LC_ALL=C makes it English.
[doc('Check the provable glossary: Lean proofs, TLC, code anchors, generated documents (needs Lean and Java)')]
[group('gate')]
[script]
glossary-check:
    set -euo pipefail
    export QUINT={{ quote(QUINT) }}
    export APALACHE_PORT="${APALACHE_PORT:-8822}"
    # Quint starts a JVM for each model, and most live for seconds. The optimizing compiler takes more CPU time in them
    # than it saves.
    export JAVA_TOOL_OPTIONS="${JAVA_TOOL_OPTIONS:--XX:TieredStopAtLevel=1}"
    accepts() { (exec 3<>"/dev/tcp/127.0.0.1/$APALACHE_PORT") 2>/dev/null; }
    version="$(LC_ALL=C $QUINT verify --help | awk '/--apalache-version/ {seen=1} seen && match($0, /default: "[^"]+"/) {print substr($0, RSTART + 10, RLENGTH - 11); exit}')"
    jar="${QUINT_HOME:-$HOME/.quint}/apalache-dist-$version/apalache/lib/apalache.jar"
    if ! accepts && [ -f "$jar" ]; then
      (cd glossary && exec java -Xmx4096m -jar "$jar" server --port="$APALACHE_PORT") >/dev/null 2>&1 &
      server=$!
      trap 'kill "$server" 2>/dev/null || true' EXIT
      for _ in $(seq 60); do accepts && break; sleep 1; done
    fi
    if accepts; then
      export QUINT_APALACHE_SERVER=manage
    elif [ -z "$version" ]; then
      echo "glossary-check: no Apalache version in 'quint verify --help', so every check starts a server of its own (slower)" >&2
    elif [ ! -f "$jar" ]; then
      echo "glossary-check: no $jar yet, so every check starts a server of its own (slower); Quint fetches it in the first one" >&2
    else
      echo "glossary-check: the shared Apalache server does not answer on port $APALACHE_PORT, so every check starts its own (slower)" >&2
    fi
    just glossary check
