# Plan: agent-hook on native Windows (handoff to the Windows host)

This plan is for the operator, or the agent session, on the native Windows host. It collects everything agent-hook needs there before it replaces today's script hooks on native Windows: what to confirm on the real machine, what to build, and what counts as done.

- The main plan is [agent-hooks-go.md](agent-hooks-go.md). This file is its Windows part.
- The Windows PR is a prerequisite of PR 5, which removes the scripts. Until it lands, native Windows keeps today's scripts, and nothing here changes how they run.
- WSL counts as Linux: it uses the POSIX forms.

## How to work

- Follow the repository's rules (`CLAUDE.md`, the global `AGENTS.md`):
    - each change is designed first, reviewed independently (Codex, else a subagent), shown to the owner, and only then built;
    - tests come first (Red), and `just ci` passes.
- Read `docs/runbook/windows-host.md` before touching recipes or Python on Windows: which shell runs, `cygpath`, `%APPDATA%\uv`, cp932.
- If you run the agent-hook binary by hand, set `XDG_STATE_HOME` to a temporary directory. Each run logs where it can, and the real state directory must stay empty until the wiring.
- Report each item of part A with the commands you ran and their output pasted, and the versions: Windows build, Codex, Claude Code, pwsh and Windows PowerShell, Git for Windows, and Go. Put the results in the "Results" section of this file, by PR.

## What existed on Windows before W1 (main, PR 3c)

- **The binary** answers Claude's and Codex's payloads on Windows as on POSIX. Its stage watchdog kills only the direct child at the deadline (no job object yet).
- **No file log on Windows:** the standard library cannot check a file's owner and DACL.
- **Releases** (`cmd/hookrelease`, `just agent-hooks-build`):
    - `id` and `check` work.
    - `build` and `switch` are refused until this PR brings a lock and a stable path tested on Windows.
    - The release directory would be `%LOCALAPPDATA%\dotfiles\agent-hooks\releases`.
- **Rendering** (`agent-hook render`) writes the Windows forms, but only as strings. The render corpus (`tools/agent-hooks/internal/rendercorpus/render.jsonl`) holds them, and sync's ownership rule is tested against it. None has run through Claude or Codex on Windows.
    - Claude: the exec form, `{"type":"command","command":"C:\\…\\agent-hook.exe","args":["claude","pre","--hook","<id>"],"timeout":30,"onFailure":"block"}`.
    - Codex, PowerShell: `& '<path>' codex pre --hook <id>; if ($LASTEXITCODE -ne 0) { '<deny JSON>' }`.
    - Codex, cmd: `"<path>" codex pre --hook <id> || echo <deny JSON>`.
    - The deny JSON is `{"hookSpecificOutput":{"hookEventName":"PreToolUse","permissionDecision":"deny","permissionDecisionReason":"agent-hook failed"}}`.
    - rtk and the formatter use the bare command, with no fallback.
- **Paths render refuses on Windows:** `%`, `!`, and `"` in the cmd form; `‘ ’ ‚ ‛` and `* ? [ ]` in the PowerShell form (`&` resolves wildcards in a missing path: pwsh 7.6.9 on macOS ran another program); a UNC path; a missing `.exe`.
- **The recipe `just agent-hooks-build`** has a `[windows]` recipe of its own, which pastes the arguments into the line: the `windows-shell` hands a recipe no positional arguments, by its `-c` contract. `id` and a `check` path with no space or quote pass through; CI's `windows-jev` job runs `tests/unit/test_agent_hooks_build_recipe.py` on Windows. A path with a space or a quote splits there.
- **Doctor's agent-hook checker** prints no shell lines on Windows yet.
- **What Codex 0.166.0 does on Windows, from its source** (`hooks/src/engine/command_runner.rs`, `core/src/session/mod.rs`, `shell-command/src/shell_detect.rs`). These are not yet seen on the host. The installed 0.179.0 differs in one point; see "W2, the design".
    - Its session's shell on Windows is PowerShell when found, else a last fallback.
    - Hooks run with that shell's exec arguments: `-NoProfile -Command` for PowerShell, `/c` for cmd. With no session shell, they run with `%COMSPEC% /C`.
    - For cmd (the default, or any shell whose arguments hold `/c`), the command goes in as one raw argument, wrapped in one more pair of double quotes, which `/C` strips.
    - Codex fails open on anything but exit 2 with non-empty stderr, or a deny JSON.
- **The command guard reads PowerShell text with bash grammar** on Codex there. Its support cell is `degraded` on Windows (PR 2e.4, held by the owner).

## A. Confirm on the host (live)

For each item, record what you ran, what happened, and whether it matches the expectation. A mismatch is a finding: report it, and do not work around it.

1. **Which shell Codex runs hooks with:** pwsh (PowerShell 7), Windows PowerShell 5.1, or cmd through `%COMSPEC%`. Use a probe hook that writes `$PSVersionTable.PSVersion`, or `%COMSPEC%`, to a file. Record the executable and its arguments.
2. **The PowerShell form, through Codex's own runner.** Use a binary path holding a space, `&`, `(`, `)`, `'`, `$`, and non-ASCII. Cases:
    - a normal block (deny JSON, exit 0) and a pass;
    - the binary missing. Record what `$LASTEXITCODE` holds then: `&` sets nothing when the program is not found;
    - a non-zero exit;
    - exit 0 with malformed output;
    - a hang past the stage deadline (10 s), and past the registration timeout (30 s).
    - Expected: a guard blocks in every failure case except two, where Codex fails open:
        - a hang past the registration timeout;
        - exit 0 with malformed output, since the fallback runs only after a non-zero exit. This one is known (the plan's launcher section): a binary reaches a home only after the rebuild-digest check and `selftest`, and doctor checks the digest again.
    - rtk and the formatter let the call go on.
3. **The cmd form, through `cmd /C "<command>"`:** the same cases as 2.
4. **What a shell does before the command:**
    - cmd runs the `AutoRun` value under `HKCU\Software\Microsoft\Command Processor` and `HKLM\Software\Microsoft\Command Processor` first. Anything it prints, or a non-zero exit, breaks every hook, today's scripts included. This is the Windows twin of zsh's `.zshenv`. Record both values.
    - PowerShell runs with `-NoProfile`: confirm no profile output reaches the hook.
5. **Output encoding:** a block whose reason, or path, holds non-ASCII must reach Codex intact through pwsh and through cmd. Record `[Console]::OutputEncoding` and the console code page (`chcp`).
6. **Claude Code on Windows:**
    - The exec form runs the `.exe` with no shell, and `onFailure: "block"` blocks a missing binary, a timeout, and malformed output.
    - Check with and without Git Bash (the contracts note an extra default block on Windows without Git Bash).
    - Record the tools Claude's hooks see there: is there a PowerShell tool? It would be a `pending` tool, with no guard registered for it.
7. **Each hook's real level on Windows:**
    - the guards on Claude (Git Bash commands) and on Codex (PowerShell commands);
    - rtk;
    - the formatter (uv and ruff, gofmt, Windows paths).
    - The plan's matrix states only Codex's command guard as degraded on Windows. Report every other gap.
8. **WSL:** the Linux rules hold inside WSL. Codex and Claude there use the sh form and the exec form. Record any difference from Linux.

## B. Build in the Windows PR (each designed and reviewed first)

1. **A lock for `hookrelease build` on Windows:** `LockFileEx`, or an open with no sharing, retried. It must be dropped when the process dies, and tested on Windows. Then lift the refusal of `build`.
2. **The stable path on Windows:** a symlink needs Developer Mode or elevation, and a running `.exe` can neither be replaced nor deleted. Choose one, decide `switch` on Windows, and test switching while a hook runs:
    - a directory junction `current\<home>` → `releases\<id>`;
    - a tiny launcher;
    - a versioned copy.
3. **The watchdog on Windows, and doctor's calls:** put each child in a job object, so the deadline kills its descendants too. Doctor's `_run` (`scripts/agent_hook_doctor.py`) kills only the call there today.
4. **The file log on Windows:** check the owner and the DACL through handles (`golang.org/x/sys/windows` needs the dependency policy's reason, or `syscall`), test it on a Windows runner, then log on Windows.
5. **`just agent-hooks-build` on native Windows:** make each argument reach hookrelease as given, as the `[unix]` recipe does (for example a `windows-shell` that passes `"$@"`, which changes a contract `tests/unit/test_windows_shell_usr_bin_path.py` pins). Then one recipe serves both, and the quoting test in `tests/unit/test_agent_hooks_build_recipe.py` runs on Windows too.
6. **Sync and doctor on Windows:**
    - sync renders the form for the shell Codex uses (A1);
    - doctor's Windows lines name that shell, and check cmd's `AutoRun` (A4) and the found PowerShell executable.
7. **Codex trust, rollback, uninstall, and gc on Windows:** gc must skip, and report, a release whose `.exe` is in use.
8. **CI:** a Windows job for the Go tests. Today Windows code is only vetted, in the Linux job.
9. **The command guard's Windows gap** (2e.4) stays held until the owner decides. The plan records it, and the loss report names it.

## C. Done means

- The launcher failure cases of A2, A3, and A6 behave as expected on the host, and a normal block stays a block.
- Trust and rollback work, and a revert plus `just sync-agents` registers the scripts again, with no duplicate.
- The stable path switches while sessions run, and a running `.exe` is never replaced.
- Windows logs, with the owner and DACL checked.
- Live tests on the host:
    - Claude and Codex sessions block `npm --version` and a `.yml` write, and rtk rewrites `git status`;
    - each firing logs one line.
- The old subprocess tests pass against the installed release. `just agent-hooks-test-installed` is a `[unix]` recipe that spells the path of the link itself. W2 opens it on Windows, and `hookrelease` then answers where the link is, so the name stays in one place (B5b).
- `just ci` passes on the host, and PR CI is green.

## Where the whole hooks plan stands (checked 2026-12-24, against main `eb723173`)

Read from the history and the code, not from the status line.

| PR | On main | Evidence |
| --- | --- | --- |
| 0, 1, 2a, 2b, 2c, 2d, 2e, 2e.2 | yes | `504987fd`, `bb31c903`, `9b4af10b`, `0c225828`, `66b75132`, `f93b7735`, `7a6f70fd`, `c7baaa6c` and `e82e7dae` |
| 2e.3 (the command guard reads bash) | **no** | `cc3c5114` took the work in progress `cc5619c5` off main. On hold (owner, 2026-11-05) |
| 2e.4 (PowerShell grammar) | **no** | never started; the plan's item B9 holds it |
| 2f, 2g (Pi paths, shim, rtk) | yes | `d632ceec`, `159a5495`, `3a5769ec`, `184679a4` |
| 2h.1, 2h.2 (log, latency) | yes | `7949ea5e`, `43329b1d` |
| 3a, 3b, 3c, 3d.1, 3d.2 | yes | `f316d1c6`, `39ed93b6`, `0327890c`, `324ec1be`, `61f56995` |
| ADR-0095 (the formatter is not registered) | yes | `bc244452` |
| **4 (the agy plugin and the Pi shim installed)** | **no** | `config/pi/extensions/` holds only `jev-sonnet-fallback.ts` and the vendored `rtk.ts`; `install_pi_extensions.py` names neither a shim nor agent-hook; `codex_agy_plugins.py` names no agent-hook plugin |
| **this Windows PR** | W1 is merged (#846), W2a and W2b are built; the owner's live checks (section C) are open | see "W1, as it is being built", "W2a, as it was built" and "W2b, as it was built" below |
| **5 (remove the old scripts)** | **no** | `ROOT_AGENTS_hooks_*` are still distributed, and sync still renders them |

**Does PR 5 need PR 4? No.** PR 5 removes `ROOT_AGENTS_hooks_*`, which only Claude and Codex ever receive (`sync_agents._wants_hook`). agy receives no hook file from dotfiles, and Pi's only dotfiles-placed extension is the vendored `rtk.ts`, which PR 4 retires on its own account. PR 5 also adds agent-hook's rtk and formatter **for Codex**, which does not touch agy or Pi. So the order can be: **this Windows PR, then PR 5, then PR 4.**

**PR 4 collides with the Jev port, which is in flight now.** The Jev design (`docs/plan/go-cli-migration.md`, 段階 3 の 3 つ目) moves `install_pi_extensions.py` to `jev pi install` and `rtk_pi_refresh.py` to `jev pi refresh-rtk`, and keeps `config/pi/extensions/rtk.ts` in the repository. PR 4 retires that file and makes the installer place the Pi shim instead. Both cannot be written against the Python.

- **What follows:** let the Jev port land first, and write PR 4 against `tools/jev` (Go), not against `install_pi_extensions.py`. Nothing in PR 4 is urgent, and splitting one Python file between two ports in flight is the worse risk.
- The Jev port should therefore **not** be asked to drop `rtk.ts` or `refresh-rtk`: it carries them over as they are, and PR 4 removes them afterwards, in Go.
- Neither this Windows PR nor PR 5 touches `install_pi_extensions.py` or `rtk.ts`, so neither collides with Jev.

## Results

### A. Confirmed on the host, 2026-12-24

**Versions.** Windows 10.0.26300.10251 (ja-JP), pwsh 7.6.11, Windows PowerShell 5.1.26100.10248, Git for Windows 2.42.0.windows.2, Go 1.27.5 windows/amd64, codex-cli **0.179.0**, Claude Code 2.1.354.

> The plan's contracts were taken from Codex 0.166.0. The installed Codex is 0.179.0. Nothing below depends on Codex's own code, but every item marked "needs the owner" must be read against 0.179.0, not 0.166.0.

**How these were run.** A Go driver spawned every child itself, so no shell between it and the case could change the argv (`scratchpad/winprobe/`). A stand-in binary played agent-hook, with one mode per case; the real guards never ran. Temporary folders only: no agent home, no real state folder and no credential was read, written or copied. The registry was only read.

| Item | Result |
| --- | --- |
| **A4 cmd's AutoRun** | **Neither hive holds one.** `HKCU\Software\Microsoft\Command Processor` does not exist; `HKLM\...\Command Processor` holds only `CompletionChar`, `DefaultColor`, `EnableExtensions`, `InteractiveExtensionLevel`, `PathCompletionChar`, `LockBatchFilesWhenInUse`. Nothing runs before a hook, and nothing prints. |
| **A4 PowerShell profile** | `pwsh -Command '[Console]::Out.Write(''ok'')'` printed exactly `ok`, with and without `-NoProfile`. No profile output reaches a hook on this host. |
| **A5 encoding** | The console is **cp932** (`[Console]::OutputEncoding` and `InputEncoding` are both `shift_jis`, culture `ja-JP`), with stdout redirected as well. Even so, **a child's own UTF-8 bytes pass through both shells unchanged**: a deny reason holding `は禁止 ✓` arrived as valid UTF-8 through pwsh and through cmd. What the *shell itself* writes is another matter, so the launcher's fallback string must stay ASCII; the rendered one (`agent-hook failed`) is. |
| **A2 PowerShell form** | Ran through `pwsh -NoProfile -Command` with a binary path holding `'`, `$`, a backtick, a space and non-ASCII (``a'$ `日本``), quoted as render writes it (`'` doubled). Pass → exit 0, no output. Deny (exit 0 with the decision on stdout) → exactly **one** deny JSON, with the guard's own reason intact in UTF-8. Failure (exit 7) → the fallback deny JSON **and** exit 0 at the shell, so Codex sees a deny. Binary missing, and a missing path holding `[ ]` → the fallback deny JSON, exit 0, and **no other program ran**; `&` reports the error on stderr (in cp932) without setting `$LASTEXITCODE` from a program, and the `-ne 0` test still fired. Exit 0 with malformed stdout → no fallback, so **Codex fails open**; this is the known case. argv arrived as `[codex][pre][--hook][command-guard]`. |
| **A3 cmd form** | Ran as the exact command line `cmd.exe /C "<command>"`, written raw (`SysProcAttr.CmdLine`), which is what the plan says Codex writes. Every case matched the PowerShell results: pass, one deny JSON with the reason in UTF-8, the fallback on exit 7, the fallback when the binary is missing, fail-open on malformed stdout, argv intact. **A forward-slash path works in cmd** too. A path holding `%FOO%` expanded, the binary was then not found, and the fallback fired — which is why render refuses `%` and `!`. |
| **A3, a trap found on the way** | Building that command line with ordinary argv quoting (Go's `exec.Command("cmd.exe", "/C", command)`) **fails every case** with `ファイル名、ディレクトリ名、またはボリューム ラベルの構文が間違っています` or `ネットワーク パスが見つかりません`. Go escapes the inner `"` as `\"`, which cmd does not read back. This is about a Go parent, not about Codex (Rust), but it binds us: **anything of ours that runs the cmd form must write the command line raw.** |
| **A6 Claude exec form (mechanics), first run** | Through a **Go** parent, which is not Claude's starter, so this run does not stand for Claude's launcher. The `.exe` ran with no shell from the nasty path. Pass → 0. Block → exit 2 with the reason on stderr, in UTF-8. Failure → exit 7. Malformed stdout → exit 0. Missing binary → the process does not start (`The system cannot find the path specified`). |
| **A6 rerun through Bun** (2026-12-24, `winprobe/a6bun.mjs`, bun 1.5.0, stand-in binary, no session) | `child_process.spawnSync` with the hook payload on stdin, which is the shape Claude Code uses. Pass → status 0, nothing written. Block → **status 2, the reason on stderr in UTF-8** (`BLOCKED: npm は禁止 ✓` arrived intact). Failure → status 7 with its stderr. Malformed stdout → status 0 with the garbage on stdout, so it is the harness that decides. Missing binary → `status null`, `error.code = ENOENT`, which is **the same answer as an extensionless name**. Whether Claude's `onFailure: "block"` turns the last three into a block still **needs the owner**: that is a decision inside Claude Code, not a property of the child. |
| **The stable path, three candidates** | Measured with a running `.exe` underneath (below). |

**The stable path on Windows (item B2), measured.**

| Candidate | Create without elevation | Replace in one step while the `.exe` runs | Verdict |
| --- | --- | --- | --- |
| File symlink | **yes** (Developer Mode is on here: `HKLM\…\AppModelUnlock\AllowDevelopmentWithoutDevLicense = 0x1`) | **yes.** A spare link renamed over the live one succeeded, and `Readlink` then named the new release. The link can also be deleted while the `.exe` it names runs | **chosen** |
| Junction `current\<home>` → `releases\<id>` | yes, `mklink /J`, no elevation | **no.** Renaming a spare junction over the live one is `Access is denied`. Only remove-then-create, which leaves a window with no path | **rejected** (it breaks recovery and gc: B2) |
| Versioned copy at the stable path | yes | **no.** Overwriting or deleting a running `.exe` is denied, and renaming a new one over it is denied. Only rename-aside then write, which is two steps, and the renamed-aside file cannot be deleted until the process exits | rejected |

So Windows can keep **exactly the POSIX design**: a per-home file symlink, replaced by renaming a spare link over it. The one new condition is Developer Mode.

### A6 and A7, live in Claude Code, 2026-12-26

Claude Code 2.1.354, Windows build 26300, Git Bash installed, release `438f3aa18d70e0bd`. Each case is one short session (`claude -p`) in an empty folder, with the sign-in that `~/.claude` has, `--setting-sources project`, and the hooks in a file for `--settings`. So no home was changed, no credential was copied, and only the hooks under test ran.

**A6: what Claude does when a hook fails.** The only hook was a stand-in, in a folder whose name holds a space and Japanese, with a timeout of 5 s.

| The hook | With `onFailure: "block"` | Without it |
| --- | --- | --- |
| passes (exit 0, no output) | the call runs | |
| blocks (exit 2) | blocked, and the reason arrives in UTF-8 | |
| binary missing | blocked | runs |
| exit 7 | blocked | runs |
| hangs past the timeout | blocked | runs |
| `{not json}`, JSON broken inside its braces, an unknown `permissionDecision`, `continue` as a string | blocked | |
| JSON cut off before its last brace | **runs** | runs |
| plain text | **runs** | |

- Claude reads the output as JSON only when it looks like an object, with both braces. Anything else is text, and the call goes on, even with `onFailure`. Our guards do not depend on this: they block with exit 2, and a guard that dies half way has a non-zero exit.
- **Not tried: a host without Git Bash.** With a `PATH` of only the Windows and PowerShell folders, and `CLAUDE_CODE_GIT_BASH_PATH` naming a file that does not exist, Claude still found the installed one. Git was not removed for this.

**A7: each hook of agent-hook that `~/.claude` registers**, read from its `settings.json`, with the log in a scratch folder. The home's one other hook (herdr's, at the session's start) was left out. Each firing logged one line.

| Hook | Seen |
| --- | --- |
| command guard | `pip --version` blocked (`command.pip`), through the Bash tool and through Monitor, which hooks see as `Bash`; `uname -s` ran |
| rtk | `git status` rewritten (`forward`) |
| files guard | Write of a `.yml` file blocked (`file.yml`), and no file made; a `.txt` file written |
| secrets guard | a made-up token blocked (`secret.credential`) in Write, Edit and NotebookEdit |
| formatter | not registered (ADR-0095) |

**A finding: no guard sees the PowerShell tool.** With `CLAUDE_CODE_USE_POWERSHELL_TOOL=1`, `pip --version` ran through it, and nothing was logged, because the command guard is registered for `Bash` only. A session of `~/.claude` had no such tool that day, but nothing of ours had decided that:

- Claude's documentation says that the tool is on by default on Windows: always without Git Bash, and with it for claude.ai and Console accounts. That was not seen here, even in a session without a deny rule, and the reason is not known.
- It also says that a deny rule for Bash turns the tool off. Every home has five, so they should keep it off if the default reaches this host. `CLAUDE_CODE_USE_POWERSHELL_TOOL=1`, in the environment or in a settings file, or any permission rule for `PowerShell`, turns it on again beside them.
- It tells hooks that inspect shell commands to match `Bash|PowerShell`.
- The old scripts match `Bash` only, too. So removing them does not widen the gap, and steps 4 and 5 of [the removal](agent-hooks-script-retirement.md) do not wait for it.

**The owner's decision, 2026-12-26: the tool is off.** `.claude/settings.shared.json` sets `CLAUDE_CODE_USE_POWERSHELL_TOOL` to `0` for every Claude home. In live sessions that value won over a `1` in the environment that Claude was started with, and over a permission rule for `PowerShell`: the tool was gone, and Bash and Monitor stayed. The rule `claude-powershell-tool-off` of `just repo-lint` keeps the value, and keeps the other layers in Git and this repository's own `.claude/settings.json` from turning the tool on. A home's untracked `settings.sync-local.json` still can. A Windows host without Git Bash may then have no shell tool at all; `docs/runbook/windows-host.md` requires Git Bash. The other way, to register the command guard for the tool, would be `degraded` as for Codex on Windows, because the guard reads PowerShell text with bash grammar. Whoever turns the tool on again registers the guard for it first, and changes that rule.

**Codex:** see [A1 to A3, A7 and A8 in Codex](#a1-to-a3-a7-and-a8-live-in-codex-2026-12-27).

### A8, live in Claude Code inside WSL, 2026-12-26

Ubuntu 26.04 in WSL, Claude Code 2.1.354, release `c463616a94a2ced3`, the homes synced from `73de5ebd`. Each case is one short session (`claude -p`) in an empty folder, with `--setting-sources project`. The hooks came from a file for `--settings`: those of agent-hook that `~/.claude` in WSL registers, and no other. The owner signed in inside a throwaway home for this. No credential was copied, and the home was signed out and removed afterwards.

| Hook | Seen |
| --- | --- |
| command guard | `pip --version` blocked (`command.pip`); an `echo` ran |
| rtk | `git status` rewritten (`forward`) |
| files guard | Write of a `.yml` file blocked (`file.yml`), and no file made; a `.txt` file written |
| secrets guard | a made-up token blocked (`secret.credential`) in Write, and no file made |

Each firing logged one line. In three more cases the command guard was the only hook, and a stand-in took its place, in a folder whose name holds a space:

| The hook | With `onFailure: "block"` |
| --- | --- |
| answers with a deny JSON (exit 0) | blocked, and the reason arrives in UTF-8 |
| binary missing | blocked |
| exit 7 | blocked |

All nine cases went as the Linux rules say. A hang and broken output were not tried again in WSL.

**Codex:** the next section.

### A1 to A3, A7 and A8, live in Codex, 2026-12-27

The real Codex 0.179.0 (`codex exec`), on this host (release `438f3aa18d70e0bd`) and in Ubuntu 26.04 in WSL (release `c463616a94a2ced3`), with the sync of step 4 of [the removal](agent-hooks-script-retirement.md). **The model was a fake one**: a small server on 127.0.0.1 that answers with a fixed tool call. So no sign-in and no credits were needed, and no credential was read or copied. Every home was a throwaway one. The owner let an independent subagent do this in place of a check of their own. Its evidence was read again afterwards, and the cases with the names of real models were added then.

**A1: the shell.** On Windows the parent of the hook is `pwsh.exe`, and its parent is `codex.exe`, with no `cmd` between. In WSL the parent is `zsh`, the login shell of the user, and not `sh`.

**A2 and A3: what Codex does when a hook fails.** A stand-in took the place of the command guard, in a folder whose name holds a space and Japanese. Both sides gave the same answers:

| The hook | A guard, as render writes it | rtk's form |
| --- | --- | --- |
| passes (exit 0, no output) | the call runs | |
| answers with a deny JSON | blocked, and the reason arrives in UTF-8, in the error and in what the model gets | |
| exit 7 | blocked (`agent-hook failed`) | runs |
| binary missing | blocked (`agent-hook failed`) | runs |
| exit 0 with malformed output | **runs** | |
| hangs past the registered timeout | **runs** | |

The last two are the two cases where Codex was expected to fail open (item 2 of "A. Confirm on the host (live)"). A hang was tried with a timeout of 5 s on both sides, and of 25 s on Windows. A real guard ends its own stage after 10 s, and the registration allows 30 s.

**A7 and A8: each hook of agent-hook**, in a home whose old scripts the sync had removed: four hooks of agent-hook were registered, no script, and the folder `hooks/` was empty. Codex offers its tools by the name of the model. So each case ran with `gpt-5.5`, which calls a tool directly, and with `gpt-6.3-astra`, which calls it from JavaScript (code mode), as every other model in Codex's own list does. The outcome was the same for both models and on both sides, and agent-hook logged one line for each firing:

| Hook | Seen |
| --- | --- |
| command guard | `pip --version` blocked (`command.pip`); an `echo` ran |
| rtk | `git status` rewritten (`forward`) |
| files guard | `apply_patch` that adds a `.yml` file blocked (`file.yml`), and no file made; a `.txt` file made |
| secrets guard | `apply_patch` that adds a made-up token blocked (`secret.credential`), and no file made |
| formatter | not registered (ADR-0095) |

Without hooks, and with the same registration but no trust, `pip --version` ran, and no hook did.

What a guard does not see, as before:

- **A file that a shell command writes.** The files and secrets guards are registered for the editing tools only. `Set-Content pipeline.yml`, a token written by a command, and (seen in WSL) `apply_patch '…'` typed into the shell all go through. The command guard stops only the redirection forms, such as `> pipeline.yml`. The old scripts gave the same answers, so the removal does not widen this.

Not seen: a session with a signed-in account and an answer of a real model. The path from a tool call to the hook lies in Codex itself, so it should be the same there. A host without Git Bash, and the form that goes through `cmd`, were not tried.

### A. Needs the owner

No check here is left for steps 4 and 5 of the removal. These checks were thought to need a signed-in session, and were not run on 2026-12-24. All of them ran on 2026-12-26 and 2026-12-27 (above):

1. **A1 which shell Codex runs hooks with.**
2. **A2, A3 through Codex's own runner**: that Codex denies on the deny JSON, fails open on malformed stdout, and what it does when a hook hangs.
3. **A6 Claude Code**: that `onFailure: "block"` blocks a missing binary, a timeout and malformed output, and whether Claude's hooks see a PowerShell tool there. A host without Git Bash was not tried.
4. **A7 each hook's real level** on this host, and **A8 WSL**, in Claude Code and in Codex.

## B. The design

### The rule that shapes every choice: write it in Go, not in Python

`scripts/sync_agents.py`, `agent_hook_sync.py`, `agent_hook_wiring.py` and `codex_shells.py` are all being ported to one Go CLI (`docs/plan/go-cli-migration.md`, 段階 3 の 4 つ目), and the owner decided on 2026-12-24 that **this PR and PR 5 land before that port starts**. So every line of Python written here is thrown away within weeks.

Today Windows has **no** wiring at all: `sync_agents.sync_mode` takes the `system == "Windows"` branch, never opens a session, never takes a lock, and only merges the script fragment. So putting the Windows wiring in Go adds one implementation for an OS that has none; it does not put two implementations of one job on main (ADR-0106 D3, and the same reading the disk-gc port used for its per-OS PRs).

| Work | Where it goes now | What the sync port does with it later |
| --- | --- | --- |
| The lock, the link, the journal, the per-home plan, the registration write, on Windows | **Go**, in `tools/agent-hooks` | keeps it; the port calls the same packages |
| Codex trust on Windows | **Go** | keeps it |
| The sandbox grant (`scripts/codex_sandbox_tools.py`) | **untouched Python** (B7) | ported once, by the sync port, as `homesync codex sandbox-tools` |
| Deciding which homes to wire, reading the fragments, composing settings | stays Python for now | replaced by `homesync` |
| Calling the Go wiring from the sync | **a thin Python adapter** (`scripts/agent_hook_windows.py`; W2, the design) | deleted |
| Doctor's Windows lines | Go emits the facts as JSON; `agent_hook_doctor.py` formats them | doctor's own port keeps the JSON boundary |

**So the Python written in this PR is one small adapter plus its tests.** Everything else is Go that the port keeps. (The first count, 20 lines, forgot that the sync must hold the switch lock while it copies files: W2, the design.)

### B1. The lock

An exclusive open, in the shape `tools/disk-gc/internal/folders/lock_windows.go` already uses on this repository's Windows hosts: `CreateFile`, `OPEN_ALWAYS`, and `ERROR_SHARING_VIOLATION` (32) read as "busy". The handle dies with the process, so a killed sync leaves no stale lock — the property `flock` gives on POSIX. Waiting and the holder record stay as they are (`switch.lock` holds the holder's JSON; wait up to 30 s, then name the holder).

**The share mode is not `0`** (corrected after review round 1). With `dwShareMode = 0` nobody can open the file at all while it is held, so "wait 30 s, then name the holder" could never read the holder's JSON. Three distinct opens:

| Who | Access | Share mode | What it gets |
| --- | --- | --- | --- |
| The holder | `GENERIC_READ \| GENERIC_WRITE` | `FILE_SHARE_READ` | the lock, and may write its JSON |
| Another sync | `GENERIC_READ \| GENERIC_WRITE` | `FILE_SHARE_READ` | `ERROR_SHARING_VIOLATION`, because it asks for write access the holder does not share |
| A reporter (doctor, the waiting message) | `GENERIC_READ` | `FILE_SHARE_READ \| FILE_SHARE_WRITE` | the holder's JSON, and never takes the lock |

Tests, with real processes, not with fakes (W1):

- two holders at once: the second is refused;
- a reporter reads the JSON while the lock is held;
- **a reporter never makes a lock attempt fail**: with one or more readers open and no holder, a lock attempt must succeed. A sharing violation caused by a reader must never be reported as "someone holds the lock";
- a killed holder leaves the lock free at once.

Beyond that:

- `lock_other.go`'s `errors.ErrUnsupported` goes away; `lock_windows.go` takes its place, and `hookrelease build`'s refusal is lifted. `switchlock_other.go` goes too: no system other than Unix and Windows builds this module.
- **The lock file stays** (measured 2026-12-25). A first version removed it after each build. While Windows deletes a file, it answers an open of the same name with "access denied", so a waiting build failed: four goroutines that take and remove it without a pause gave 13,332 such answers in 71,000 tries, and none when the file stays. So the first build that fails leaves the empty `releases` directory and the lock file, which harm nothing.
- Copy the 25 lines rather than depend on `tools/disk-gc`: the two modules are separate, and a cross-module `require` would change `go.mod`, which changes **every release ID** (see B4).

### B2. The stable path: a file symlink, and nothing else

The measurement above decides it. A per-home file symlink `current\<home>\agent-hook.exe` (B5b), replaced by creating a spare link beside it and renaming the spare over the live one. That is the POSIX design unchanged, so `switch.go`, the journal's `link` component and the ownership rule need no Windows branch at all.

- **Condition: Developer Mode.** `os.Symlink` succeeded here because `HKLM\…\AppModelUnlock\AllowDevelopmentWithoutDevLicense` is `0x1`. On a host where it is off, `os.Symlink` fails with a privilege error.
- **No junction fallback** (decided after review round 1, 2026-12-24). A junction would put a directory where everything else expects a link to a file, and two things then break for good:
    - **Recovery.** `_guard_components` (`scripts/agent_hook_wiring.py:674-678`) compares the link's target against the old and the new release. With a junction there is no link at `current\<home>\agent-hook.exe`, so "no link" matches neither, and the home is a `_StateMismatch` from then on.
    - **gc.** `release_references` (`scripts/agent_hook_sync.py:749-758`) reads the link at `current\<home>\agent-hook.exe`, not at `current\<home>`. A junction leaves no reference, so gc would delete the release that is in use.
  A second design for a host we do not have is not worth that.
- **When a symlink cannot be made, the machine is simply not wired.** That home keeps its script registrations and its script files exactly as they are, nothing is written, `sync` exits non-zero, and doctor reports ERR with the one-line fix: **turn on Developer Mode**. Not "run the sync elevated once": every new release needs a new symlink, so the next sync would stop again. Never a silent half-state.
- **PR 5's gate counts "not wired" as closed** (see "PR 5's gate" below): a home that could not be wired keeps its scripts, so it always has one set of guards.
- A running `.exe` is never replaced: the release file itself is only ever created once, under its own ID.

#### The hole this leaves, and what catches it

After PR 5 the scripts are gone from the repository. A **new** Windows machine without Developer Mode would then have neither scripts to keep nor wiring to use, so it would run no guard at all. Three things catch it, and the PR adds all three:

1. `sync` exits non-zero and says which homes it could not wire. `just sync-agents` therefore fails, loudly.
2. Doctor reports ERR per home, with the fix.
3. `bootstrap.ps1` (at the repository root) checks `AllowDevelopmentWithoutDevLicense` **before** it deploys anything, and stops with the same one line. It reads the registry value rather than trying a symlink: run elevated, a trial symlink succeeds and the later unelevated sync fails anyway. (`tests/unit/_symlinks.py` only tries to make one, so it is not a model for this.) A machine that cannot be wired is never half-set-up.

None of the three may be downgraded to a warning.

### B3. The watchdog: a job object

`CreateJobObject`, `SetInformationJobObject` with `JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE`, and `AssignProcessToJobObject`, all through `syscall.NewLazyDLL("kernel32.dll")`. Closing the job handle at the deadline kills the whole tree, which is what the POSIX process group gives today. Doctor's own `_run` gets the same treatment when it moves to Go.

As built (`internal/launch/job_windows.go`, `machine_windows.go`):

- `Run` makes the job before it starts anything, sets `cmd.Cancel` to close the job (the default would terminate the child alone), starts the child, and assigns it. The job is closed again at the end of `Run`, so a descendant that outlives a child which exited normally goes too — the same cleanup the POSIX side does with a last signal to the group.
- **The assignment follows the start, and that window is left open on purpose.** `os/exec` gives out no handle to the child's main thread, so a suspended start cannot be resumed; a toolhelp snapshot that hunts for the thread would be more code and a worse failure (a child left suspended for good). What escapes is only what the child starts in the few microseconds before the assignment. Anything it starts afterwards is in the job already, because a job holds every descendant.
- **A child that finishes inside that window is not an error.** `AssignProcessToJobObject` then fails with access denied, so the code asks `GetExitCodeProcess` whether the process has ended and treats that as nothing to do. The PID cannot be another process by then: `os/exec` holds the child's own handle until `Wait`.
- Test (`process_tree_windows_test.go`, Windows only): the fixture is the test binary itself in two modes; the child starts a descendant that keeps appending to a file, then sleeps past the deadline. After `Run` returns the deadline, the file must stop growing. **Nothing lists this machine's processes**, and the fixture has its own brakes (a stop file and a one-minute limit) so that a Red run leaves nothing behind.

### B4. The file log, with the owner and the DACL

`GetNamedSecurityInfo` and `GetSecurityDescriptorDacl` through `syscall.NewLazyDLL("advapi32.dll")`, plus `syscall.GetCurrentProcessToken` for the user's SID. The check: the log directory's owner is this user, and its DACL holds no entry for anyone else.

**Four cases, not two** (corrected after review round 1). "No foreign entry" is not enough: a directory with a NULL DACL grants everyone full access and has no entries at all, so it would pass the naive rule. `GetSecurityDescriptorDacl` returns two booleans, and they must be read apart:

| `daclPresent` | `dacl == nil` | Meaning | Verdict |
| --- | --- | --- | --- |
| false | — | no DACL in the descriptor | **not safe** (report and refuse) |
| true | yes | **NULL DACL**: everyone has full access | **not safe** |
| true | no, zero ACEs | empty DACL: nobody has access | safe (and the log then fails to open, which is reported as itself) |
| true | no, some ACEs | entries | safe only when every entry's SID is this user or a system account on the allowed list |

**What this machine showed, and what changed because of it.** `%LOCALAPPDATA%` here grants a local group that Codex's sandbox made (`CodexSandboxUsers`) read and execute, and every directory made under it inherits that. A check that only reports and refuses would have turned the file log off on this machine for good. So the rule follows the POSIX side, which does not refuse a wide mode either — it narrows it:

- **The owner is checked and never rewritten.** A directory somebody else owns is not this user's log: that is refused, and no rewrite is tried.
- **An access list that reaches further is narrowed**, to this user, SYSTEM and the local Administrators group, with inheritance from above cut off (`PROTECTED_DACL_SECURITY_INFORMATION`). This is what `restrict` is on POSIX (`acl_other.go`, `acl_darwin.go`). The list is then read back, and only a list that now passes opens the log. The two allowed accounts already reach every file on the machine, so naming them takes nothing away.
- **Files inherit the narrowed list** from the directory they are made in, so a file is rarely wider than they are. One that is gets narrowed too, after the check that it has no second name. W1 refused such a file, and that would have ended the log of the day, or the salt for good, without a word (found in the review of #846).
- **The rewrite goes by name, the check by handle.** `ReOpenFile` refuses a directory handle (measured on this machine: access denied for `READ_CONTROL` as well as `WRITE_DAC`, with and without `FILE_FLAG_BACKUP_SEMANTICS`), so the new list is written with `SetNamedSecurityInfoW`. The check right after reads it back through the handle the sink holds, so a directory swapped under the name in between does not pass.
- **Never hand `SetNamedSecurityInfo` a null list.** It means "everyone, in full", not "nobody" — the second case of the table above. The code refuses to call it with an empty list.
- **The log and the releases have different roots.** Windows hands an access list down, so a sink that narrowed a directory above the releases would rewrite the list of every release. W1 first gave the log a directory of its own beside them. Now the log is below `.local\state` and the releases are below `.local\share`, as on POSIX (next section), so the name is `agent-hooks` in both. `TestTheSinkLeavesTheReleasesAlone` grants `*S-1-1-0` on the directory above both, opens the sink, and requires the release's list to be untouched.
- **An allowed account may also be the owner.** An elevated run creates a directory owned by the local Administrators group, not by the user. The owner check accepts this user or an account on the same allowed list the DACL uses (`ownerAllowed`), so an elevated first run does not lock the log out of every later unelevated run.

The Jev port applies the same rule to its key file. Same wording there, **copied code, not a shared module**: the modules are separate and a cross-module `require` would change `go.mod`, which re-IDs every release.

**No new dependency.** `golang.org/x/sys/windows` would be the comfortable way, but `go.mod` and `go.sum` are inputs of the release ID (`cmd/hookrelease/build.go`, `inputs()`), so adding it re-IDs every release on every machine and forces a switch everywhere. The lazy-DLL route costs more code and no churn. If the dependency is wanted anyway, it belongs in its own PR, so the re-ID is a decision of its own.

### B4b. The folders: the POSIX layout, not `%LOCALAPPDATA%`

W1 put the releases, the links, the lock and the log below `%LOCALAPPDATA%\dotfiles`. That is wrong on a machine where agents work in Claude's desktop app, and it changed before any home was wired (2026-12-25).

**What was measured on this host.** A Go program that ran in the app's shell made one folder in `%LOCALAPPDATA%` and one in `%USERPROFILE%`, and asked Windows where each file really is (`GetFinalPathNameByHandle`):

| Made in | Where it really is | A terminal outside the app sees it |
| --- | --- | --- |
| `%LOCALAPPDATA%\<new folder>` | `%LOCALAPPDATA%\Packages\Claude_…\LocalCache\Local\<new folder>` | **no** |
| `%LOCALAPPDATA%\dotfiles\<new folder>`, where a real `dotfiles` was there before | the same place | not asked; the app's own copy does not hold it |
| `%USERPROFILE%\<new folder>` | the same place | yes |

So a sync that an agent runs in the app, on a machine with no `%LOCALAPPDATA%\dotfiles` yet, would build the release and the links in the app's own copy. The registrations are in `~/.claude` and `~/.codex`, which every program reads. Each session outside the app would then start a program that is not there, and Claude's guards would block every tool call.

Asking whether the process is packaged does not help: `GetCurrentPackageFullName` answered "no package" in that same shell.

**The decision.** Windows uses the POSIX layout: `XDG_DATA_HOME`, or `%USERPROFILE%\.local\share`, for the releases and the links; `XDG_STATE_HOME`, or `%USERPROFILE%\.local\state`, for the lock, the journals and the log. The code loses its Windows branches for this, and a test keeps every OS away from the real folders in the same way. Nothing has to move on any machine: no home is wired, and `build` had worked on Windows only since #848, a few hours before.

### B5. `just agent-hooks-build` on native Windows

The `[windows]` recipe pastes its arguments into the line, so a path with a space or a quote splits. Make the `windows-shell` pass `"$@"`, as the `[unix]` recipe does, then delete the `[windows]` copy. That changes a contract `tests/unit/test_windows_shell_usr_bin_path.py` pins, so that test changes with it, and `tests/unit/test_agent_hooks_build_recipe.py` then runs on Windows too. Read `docs/runbook/windows-host.md` first.

As built:

- The `[windows]` `set shell` ends in `exec /usr/bin/sh -eu -o pipefail -c "$0" "$@"`. The Jev port brought this line to main first, with the same contract and a test of its own, so this branch keeps main's. just appends the recipe's name and then its arguments after the recipe text, exactly as it does for the POSIX shell, so `[positional-arguments]` now means the same thing on both. With no arguments `$@` is empty and `$0` is still the shell, which is the contract the guard test already pinned.
- `agent-hooks-build` is **one recipe** again, with no `[unix]`. The `[windows]` copy and its separate `--list` text are gone.
- The guard is `test_mechanism_passes_positional_arguments`: it runs the shell array with a recipe name and two arguments, and requires each to arrive whole.
- `test_a_path_with_a_space_quote_and_dollar_stays_one_argument` no longer skips on Windows, and both `--list` texts are one again.

### B5b. The release binary's name: `.exe` on Windows, spelled in one place

`cmd/hookrelease/build.go`'s `binaryName` writes `agent-hook.exe` when the target OS is `windows`, while several other places require exactly `agent-hook`. **The suffix is not handled anywhere yet**; `switch.go:25` refuses to run on Windows at all, so nothing has ever reached the mismatch. W1 must settle it, or the whole wiring is dead on arrival.

Every place the name appears today, from reading the code:

| Side | Place | What it does |
| --- | --- | --- |
| Go | `build.go:239` `binaryName` | the only producer; `:278` and `:370` already use it |
| Go | `check.go:67` | builds the name for the rebuild, with its own `+= ".exe"` branch |
| Go | `switch.go:101` | the stable link's own name, fixed to `agent-hook` |
| Go | `switch.go:157` `isRelease` | refuses any base name but `agent-hook` |
| Go | `cmd/hookrelease/testdata/link-cases.json`, `paths_test.go`, `sync_linux_test.go` | the name as test data |
| Python | `agent_hook_wiring.py:233` `release_target` | the same refusal |
| Python | `agent_hook_sync.py:101` | the preview path, hand-built |
| Python | `agent_hook_sync.py:782`, `:793`, `:802`, `:839` | gc's `release_references` and the link reader |
| Python | `agent_hook_doctor.py:511` | the message text |
| Go | `tools/doctor/internal/aitools/claude.go`, `runsRtk` | reads the registration of a home. It was `ai_tools_check.py:317`, whose `command.endswith("/agent-hook")` never matched the Windows form (backslashes and `.exe`). The port of the doctor to Go takes both spellings, with a test for each |
| just | `justfile`, `agent-hooks-test-installed` | writes `current/$key/agent-hook`. `[unix]` only, so the name is right there today; W2 replaces it (section C) |
| Go | `cmd/hooklatency/measure.go:52` | builds its own stand-in at `<root>/agent-hook`. Unreachable on Windows today: `cmd/hooklatency/main.go:36` refuses the OS. **B4 took the file log out of that refusal but left the refusal standing**, because every sample still runs through `/bin/sh` (`cmd/hooklatency/process.go:37`), which native Windows has not. The message now says that. The stand-in name is already built from `binaryName`, so nothing else moves |

**The hard reason the suffix stays: the starter.** Claude Code is a Bun program, and Bun and Node start a child through libuv, which resolves a name **by appending `.com` and `.exe`**. It does not run a file whose name has no extension. Measured here (2026-12-24, temp folder, stand-in binary, `winprobe/ab.mjs` and the lead's `extprobe/probe.mjs`), one directory, the same bytes under several names:

| What is started through `child_process.spawnSync` and `Bun.spawnSync` | Result |
| --- | --- |
| the real file `agent-hook.exe` | runs |
| the same bytes as `agent-hook-copy` (no sibling `.exe`) | **ENOENT** |
| a symlink `link.exe` → the release | runs |
| a symlink `link-noext` → the release | **ENOENT** |
| a missing path | ENOENT (the same error, so the two cannot be told apart) |

So without the suffix every guard of Claude on Windows would be "program not found", for the release file and for the stable link alike.

**Correction of my own earlier measurement.** I reported that an extensionless PE "starts on all three routes" and that the choice was free. Two things were wrong. The six runs went through Go's `exec.Command`, `cmd /C` and pwsh, which call `CreateProcess` with the exact name — they could not see the starter Claude really uses. And the one Bun run that seemed to pass only passed because a **sibling `agent-hook.exe` existed in the same directory**: libuv appended `.exe` and started that one instead. A copy under a name with no `.exe` sibling is ENOENT every time. I built the wrong decision (`be727094`) before reversing it (`2e9ff56b`).

- **Keep `.exe` on Windows**, for the release file and for the stable link. Besides the starter, the renderer refuses a Windows path without the suffix (`internal/registration/path.go:42`), the render corpus (`internal/rendercorpus/render.jsonl`, about 200 Windows cases) is written to it, and so is sync's ownership rule (`WINDOWS_STABLE`, `sync_agents.py:83`).
- **A test on Windows CI starts the rendered exec form through Bun**, once for the release file and once for the stable link, so that nobody shortens the name again. The failure it must catch looks like a missing program, which is why it has to be a test and not a comment.
- **One source per side, and nothing else.** Go: `binaryName` is the only producer; `check.go` loses its own `.exe` branch and calls it, and so do the stable link's name and `isRelease`. Python: `agent_hook_wiring.RELEASE_BINARY`, which `release_target`, `agent_hook_sync.py` and `agent_hook_doctor.py` all read. Tests hold `isRelease` to the name the build produces, and the link's name to the binary's.
- **Two ways to the path, because preview builds nothing.** A real run reads the path `hookrelease build --into` prints on stdout (`agent_hook_sync.py:87`). A preview never calls `build`, so it assembles `releases/<ID>/<RELEASE_BINARY>` from the ID that `hookrelease id` printed (`:101`) and reports "not built yet" when that file is missing. The code stays as it is; only the name comes from one place.
- **This changes no release ID.** `cmd/hookrelease` is not in `go list -deps ./cmd/agent-hook`, so the ID's inputs do not see it.
- Searched again for `"agent-hook"` and `/agent-hook` across `scripts/`, `tools/` and the `justfile`: what is left is this table's rows, the comments, and test data that the tests now rewrite for the host (`hostName` in `switch_test.go`).

### B6. Sync and doctor on Windows

- Sync renders the form for the shell Codex actually uses (A1). Until A1 is confirmed, render for PowerShell, because pwsh is on PATH and Codex's source picks it; doctor names the shell it found and says when the render would not match it.
- `codex_shells.gather_shells` returns `()` on Windows today, so the Codex readiness check has nothing to say there. The Go `shellchoice` gains the Windows derivation (PowerShell when found, else `%COMSPEC%`), and probes it the same way: a token in, the same token out, nothing else.
- Doctor's Windows lines: the shell Codex would use, cmd's `AutoRun` in both hives (empty here), the stable path (a symlink, its target, or "not wired" with the reason), leftover journals, and the log directory's owner and DACL.
- **Anything of ours that runs the cmd form writes the command line raw** (A3's trap). That is one helper in Go, used by the probe and by doctor.

### B7. Trust, rollback, uninstall, gc

- **Trust** is unchanged in shape: Codex's app-server, `hooks/list` and `config/batchWrite`. On Windows it runs after the registration write, as on POSIX. `scripts/codex_sandbox_tools.py` already runs there and **stays untouched in this PR**: the sync port owns it and ports it once, as `homesync codex sandbox-tools` (settled between the two designs, 2026-12-24). The table above says the same.
    - Known fault, not to be copied by that port: a failed `icacls` or `net localgroup` is read as an empty answer today, so `~/.env` is reported "not readable from the sandbox" and a missing group as "sandbox not set up" — false OKs both. Recorded in the sync design's list of faults; the doctor agent is sending the wording.
- **Rollback** is the journal's restore, unchanged. The `link` restore writes a link, the `file` restore writes `settings.json` or `hooks.json` back, and the mark is a file either way.
- **Uninstall and install** keep their shape; the only Windows difference is the link adapter.
- **gc** must skip and report a release whose `.exe` is in use. It gets that for free: deleting a running `.exe` is `Access is denied` (measured). gc catches the error, keeps the release, and prints one line naming it. It must not treat that as a failure of the run.
- A reparse point (a symlink or a junction someone else left) must never be followed when deleting: use the same reparse-point-aware walk `tools/disk-gc/internal/folders` already has, copied rather than depended on.

### B8. CI

A Windows job for the Go tests of `tools/agent-hooks` (today Windows code is only vetted, in the Linux job). It runs `go test ./...` on `windows-latest` or the self-hosted Windows runner, plus the new Windows-only tests: the lock, the symlink switch under a running `.exe`, the refusal to wire when a symlink cannot be made, the job object, the DACL check, the raw cmd command line, and **the rendered exec form started through Bun**, for the release file and for the stable link (B5b).

As built: the job already exists. `windows-go` in `.github/workflows/unit-test.yaml` runs `just go-test go`, which is `go test -short ./...` in every `tools/` module, so every new Windows test of this PR runs there without a new job. What it lacked was **Bun**, without which the exec-form test skips and a shortened binary name would pass CI, so `oven-sh/setup-bun` is now one of its steps. Its timeout goes from 10 to 15 minutes for the added tests.

The exec-form test (`internal/registration/exec_form_windows_test.go`):

- A copy of the test binary stands in for a release at `releases/<id>/agent-hook.exe`, with a symlink `current/claude/agent-hook.exe` to it. The test skips where a symlink is refused.
- Claude's Windows registration is rendered for the link, and the `command` and `args` out of that JSON are started **through Bun**, which is what Claude itself uses. `Bun.spawnSync` throws for a program it cannot find, and the script reports that apart from a program that ran.
- The release file is started with the same arguments. Claude's registration may name only a home's stable link, so the renderer never produces a release path; the link resolves to the release, and a release Bun cannot start would be just as dead.
- The fixture passes a mark in the child's environment, because the stand-in is this test binary and would otherwise start itself for ever.
- Checked that the test can fail: the same script against a copy with no `.exe` reports `not started ENOENT` (2026-12-25).

### B9. The command guard's Windows gap

2e.3 and 2e.4 are still not on main (see the state table). The gap stays held until the owner decides. The loss report names it, and nothing here depends on it.

### PR 5's gate, as it touches Windows

PR 5's condition is decided **per machine**, not by what is on main, so the gate lives in the sync itself and the Go sync port carries it over (`docs/plan/go-cli-migration.md`, 段階 3 の 4 つ目). What this PR has to make true:

- A Windows home that **could not be wired** (no symlink, B2) counts as a **closed** gate. Its script registrations and its script files stay untouched, so it always holds one set of guards.
- A Windows home that **is** wired reports the same facts as POSIX (whether G runs, the link's target, the mark, the journal), so the gate can be evaluated there at all.
- The gate stores a list of running processes. On Windows the mark of a process is its pid and its creation `FILETIME`, unchanged ([agent-hooks-script-retirement](agent-hooks-script-retirement.md), which holds the gate's rules).
- When any input of the gate cannot be read, the gate is closed.

### What W1 does to the release ID

An input of the release ID is the file list of `go list -deps ./cmd/agent-hook` **for the build target**, plus `go.mod` and `go.sum` (`cmd/hookrelease/build.go`, `inputs()`, with `GOOS`/`GOARCH` set from the target). So:

- A change confined to `_windows.go` files (`internal/logsink/filesink_windows.go` and a new `acl_windows.go`) re-IDs **only the Windows release**. macOS and Linux machines see the same ID as before and rebuild nothing.
- A change to a file that every target compiles (`logsink.go`, `base.go`, anything else `cmd/agent-hook` imports) re-IDs **every release on every machine**: each machine builds and switches once at its next sync, through the journal and the lock, and keeps the old release until gc.
- `cmd/hookrelease` itself, the recipes, the Python and the docs are not inputs.
- W1 keeps its changes inside `_windows.go` files wherever it can. **The PR text states which of the two happened, and what each machine sees at its next sync.** No new dependency (B4), because `go.mod` would re-ID everything.
- **As built, B4 re-IDs every release on every machine.** The file log turned out to be the same code on both sides apart from its security check, so its body moved into files with no build tag (`internal/logsink/filesink.go`, `days.go`, `salt.go`). Those are inputs for every target. Each machine therefore builds and switches once at its next sync, through the journal and the lock, and keeps the old release until gc. The alternative, a second copy of 350 lines under a `_windows.go` name to spare the re-ID, buys one build and costs two places to fix every later bug.

### The PRs

Two, so that each is reviewable and each leaves main working.

| PR | Content |
| --- | --- |
| W1 | The foundations, nothing wired: the lock (B1), the stable path and `hookrelease switch` on Windows (B2), the job object (B3), the file log with owner and DACL (B4), the build recipe (B5), the release binary's name (B5b), the Windows CI job (B8). Doctor gains read-only Windows lines. No home's registration changes. |
| W2 | The wiring in Go for Claude and Codex on Windows, called from `sync_agents.py` (B6); trust, install, uninstall, rollback and gc on Windows (B7); the live checks of section C. It lands as two changes, W2a and W2b (W2, the design). |

W1 can land and be verified without touching a single agent home, which is what makes it safe to go first.

## Review record

Round 1 of the part B design (2026-12-24, Codex through the lead). Seven findings, all adopted.

| Finding | What changed |
| --- | --- |
| 1, 2. The junction fallback breaks recovery (`_guard_components`, `agent_hook_wiring.py:674-678`) and gc (`release_references`, `agent_hook_sync.py:749-758`) | Dropped it. A symlink or nothing: a machine that cannot make one is not wired, keeps its scripts, and sync exits non-zero while doctor reports ERR. PR 5's gate counts "not wired" as closed, and `bootstrap.ps1` checks Developer Mode before deploying, so a new machine after PR 5 cannot end up with no guard in silence (B2) |
| 3. The sandbox grant was given to Go in the table and left in Python in B7 | B7 wins: `codex_sandbox_tools.py` is untouched here and ported once by the sync port. Table corrected |
| 4. The `.exe` mismatch is not handled anywhere yet, and there are more places than two | Listed every one (`build.go:239`, `check.go:67`, `switch.go:101`, `:157`, the test data; `agent_hook_wiring.py:233`, `agent_hook_sync.py:101`, `:782`, `:793`, `:802`, `:839`, `agent_hook_doctor.py:511`), corrected the sentence, and made each side derive the name from one place (B5b) |
| 5. With `dwShareMode = 0` the holder's JSON cannot be read, so "name the holder" cannot work | Three opens, each with its own access and share mode, in a table, plus the test that a reader never makes a lock attempt fail (B1) |
| 6. A NULL DACL grants everyone full access and passes a "no foreign entry" rule | Four cases told apart (no DACL, NULL, empty, entries); NULL means not safe. Same rule as the Jev port's key file, copied, not shared (B4) |
| 7. A1's paste block could not show which shell Codex used, and it copied a credential | Replaced by a Go stand-in that reports its parent and grandparent image names, registered as render writes it. The owner signs in inside the throwaway home instead of copying `auth.json`, and the block ends by removing the home |

Added in the same commit: PR 5's gate as a per-machine gate inside the sync (and the matching text in `agent-hooks-go.md` item 5), and what W1 does to the release ID.

Round 2 (2026-12-24, a fresh subagent, since Codex was out of credits). Seven findings, all adopted: the gate must not wait before G is registered; the script files of a home go as one set; the moment G was trusted must be stored; the name of the link in B2; one more place that spelled the name; how a preview finds the path; and Developer Mode as the only fix.

Round 3, the last one (2026-12-24). Four findings, all adopted:

| Finding | What changed |
| --- | --- |
| 1. G can be trusted and disabled, and then no guard runs once the scripts are gone | The gate asks whether G **runs**, and asks again in the run that empties the script registrations |
| 2. Nothing said where Codex's rtk and formatter move | In the one write that empties the script registrations (S4); the files go one stage later (S5) |
| 3. A stored time and the start time of a process drift apart when the clock is corrected | The record holds a list of running processes instead, and no time is compared |
| 4. "Nothing else spells the name" was wrong: `agent-hooks-test-installed` does | The table of B5b names it, and section C says how W2 opens the recipe on Windows |

1 to 3 are in [agent-hooks-script-retirement](agent-hooks-script-retirement.md). No round is left, so PR 5 checks the gate with a Quint model and tests.

Round 1 of the W2 design (2026-12-26, a fresh subagent, since Codex is out of credits). Three findings, two adopted:

| Finding | What changed |
| --- | --- |
| 1. The move of `releasestore` is already on main | Declined: it is W2a's own first code commit, not on main |
| 2. The shared settings are merged only when there is no session, so a session on Windows would end them | Confirmed in `sync_agents.py` (both places). W2b changes the question, with a test ("Who does what") |
| 3. Nothing says where PR 5's gate lives once Go plans the Windows homes | It stays in Python. Go registers the F and the part of the render it is given ("The plan of a home") |

Round 2 (the same day, the same subagent, only what changed): no findings.

## W2, the design

### What decides the Codex form: the source of the installed version

A1 asked which shell Codex runs a hook with. The source of the installed version, 0.179.0, answers it (read 2026-12-26, tag `rust-v0.179.0`):

- **The shell is PowerShell.** `default_user_shell` takes `CODEX_POWERSHELL_PATH` when that names a PowerShell on a drive, else `pwsh` on PATH, else `C:\Program Files\PowerShell\7\pwsh.exe`, else `powershell` on PATH, else the one in `System32`. cmd comes only when none of them is there.
- **The command gets three lines more.** 0.166 passed it as written. 0.179 passes `<command>`, then `if ($?) { exit 0 }`, `if ($LASTEXITCODE) { exit $LASTEXITCODE }` and `exit 1`.
- Codex puts each hook in a job object of its own, and ends the whole tree at the registration's timeout.

The rendered PowerShell form was run in both ways, with and without the three lines, through pwsh 7.6.11 and Windows PowerShell 5.1, with a binary path that holds `'`, `$`, `(`, `&`, spaces and Japanese:

| Case | Guard | rtk |
| --- | --- | --- |
| the real binary: a pass, a block | nothing, the guard's own deny JSON | nothing |
| the binary exits 7, or 1 | the fallback deny JSON, exit 0 | exit 7 (1 without the three lines): the call goes on |
| the binary is missing | the fallback deny JSON, exit 0 | exit 1: the call goes on |
| exit 0 with malformed output | passed on as it is, so Codex fails open (the known case) | - |

All four combinations gave the same answers. So sync renders `--shell powershell` for Codex on Windows, and nothing else. **A test keeps this**: `internal/registration` runs the rendered form through both PowerShells with the three lines added, on Windows CI. The recipe `just agent-hooks-shell-probe` that A1 promised is not built. The live check of section C shows the same thing in a signed-in session: a Codex line in the log means that Codex's shell read the form.

### Who does what

| Work | Where |
| --- | --- |
| Which homes, the scripts fragment (F), the third-party hook files, the shared settings, copying and deleting files, the manifest | Python (`sync_agents.py`), as today but for the session it talks to |
| The switch lock, recovery, the release (build, check), render, the plan of each home, the switch of its link, registration and mark, gc | Go, `cmd/homesync` in `tools/agent-hooks` |
| Codex trust, the sandbox grant | Python, unchanged but for the shell and the folders on Windows |

**Go changes only the `hooks` value of `settings.json` and `hooks.json`.** The shared settings stay with Python's `_merge_settings_fragment`, which runs after the home's hooks are in, as it does on Windows today. On POSIX both go into one write; that needs the composition of the four layers, which the sync port brings to Go later.

Today that merge runs only when there is **no** session: `_sync_mode_files` and `_print_plan` both ask `hook_session is None`. With a session on Windows it would stop without a word, and the `env` block of every Windows home would freeze. So W2b changes the question in both places to "does this session write the shared settings?". The POSIX session says yes, the Windows one says no. A home that stopped gets neither. A test on Windows syncs a wired home with a changed shared fragment, and wants the change in `settings.json` and the line in the preview.

**Only Windows uses it.** macOS and Linux keep the Python wiring until the sync port. The Go code has no Windows branch outside the adapters W1 made, and its tests run on every OS, so the port can switch the other two over without new rules.

### The session

On POSIX, one `with` block holds `switch.lock` from recovery until the manifest is written, while Python copies files, registers, and deletes. A Go program that is called once per home would drop the lock in between, and another sync could register a script that this one is about to delete. So the Go side is **one child process that lives as long as the sync** and holds the lock:

1. Python builds `cmd/homesync` into a temporary directory, with the Go that `agent_hook_release.go_environment` finds, and starts `homesync hooks session`.
2. Python writes one JSON line: the operation (`sync`, `preview`, `install`, `uninstall`, `gc`) and, for each home, its key, directory, harness, F, and the names of the third-party hook files.
3. Go takes the lock, recovers what an earlier run left, publishes the release, plans every home, and answers with one line: the messages to print, a reason when the run must stop, and each home's action, reason, and whether anything would change.
4. For each home Python writes `{"apply": "<key>"}` and gets that home's result. Go reads the home again under the lock and plans it afresh, whatever the first plan said.
5. Python closes the pipe. Go drops the lock and exits.

What holds when something breaks:

| What breaks | What happens |
| --- | --- |
| No Go, or `homesync` does not build | The run stops with the reason before anything is copied. Windows already needs Go for `doctor`, `jev` and `skills-lock` |
| The release cannot be built or checked | As on POSIX: a wired home is kept as it is, one that is not gets the scripts, and the reason is printed |
| Python dies, or the user stops it | The pipe closes, or Go gets the same Ctrl-C. Go never starts another home. A switch that was cut leaves its journal, and the next run recovers it |
| `homesync` dies | The pipe ends. The home in flight and every later one are reported as stopped, none of their files are deleted, and the run exits 1 |
| A symlink cannot be made | The link step fails, the journal restores the home, the message names Developer Mode, and the run exits 1 (B2) |
| Another program holds `settings.json` open | The rename fails, the home is restored, and the run exits 1. The next sync does it again |

`preview` takes no switch lock, recovers nothing and publishes nothing. It names the release from `id` and says "not built yet" when the file is missing, as today.

### The plan of a home, and the switch

The rules are the ones of `agent_hook_policy.py`, `agent_hook_codex_policy.py` and `agent_hook_wiring.py`, moved as they are. Nothing about them is new on Windows:

- the table register / link / nothing / keep / scripts / uninstalled / stop, and the three operations;
- Codex's groups never move: a group whose declaration is still wanted stays at its index, and G fills an empty group with the same matcher or goes past the end;
- one switch is a journal with the stages link, file, mark, verify, and it restores in the opposite order. The journal keeps **format version 1**, so the sync port can recover a journal that Python wrote on macOS, and the other way round;
- a home whose files cannot be read stops alone.

| Package | Kind | What it holds |
| --- | --- | --- |
| `internal/registrationfile` | core | `settings.json` and `hooks.json` as ordered text: read the `hooks` groups, replace them, and leave every other byte's meaning and order alone. It refuses a duplicate key, as the journal does |
| `internal/binarypath` | core | which paths a registration may name. The renderer's rule (`internal/registration/path.go`), moved, so that the renderer and the ownership rule read one rule |
| `internal/hookown` | core | whose a group is: agent-hook's, the scripts', retired, or the user's (`_is_managed_hook_block`, `_runs_agent_hook_release`, `_is_retired_hook_block`) |
| `internal/codexpolicy` | core | where Codex's groups go |
| `internal/homeplan` | core | the two tables: from what was read and the operation to what to write, and why |
| `internal/switchjournal` | core | the journal's text, the order of the stages, and what must be true before and after each |
| `internal/shellchoice` | core | which PowerShell Codex picks, from the paths that exist |
| `internal/releasecleanup` | core | which releases no link and no registration names |
| `internal/releasestore` | shell | build, id, check, the link, and the two locks: what `cmd/hookrelease` held until W2a moved it |
| `internal/homeswitch` | shell | runs one switch through a disk port, and recovers |
| `cmd/homesync` | shell | the session |

The names are the ones the sync design uses, so the port finds them (`docs/plan/go-cli-migration.md`, 段階 3 の 4 つ目). `internal/hookpolicy` is there already with another meaning, so the Claude table lives in `homeplan`.

**PR 5's gate stays in Python, on every OS.** Go never decides whether a home still has scripts: it registers the F it is given, beside or without G. Everything the gate reads is Python's already, or comes in the answer: whether G runs (`codex_hooks_trust.problems()`), the list of processes and its record, the link, the mark, and the home's action. So PR 5 writes the gate once, in the sync, and its result reaches the Windows session as the home's F (the scripts, or none) and the part of the render to register (G, or all of it). The gate decides at the start of a run, so these two come with the first line, as they do today (its Quint model showed that deciding after the trust step misses a loss of G; `apply` was to carry them until then). The deletion of the script files is Python's on every OS, as today.

**Codex is wired only when its PowerShell runs a command cleanly.** Go looks for it as Codex does, and sends a token through `-NoProfile -Command`: the same token must come back, and nothing else. When there is no PowerShell, or it answers something else, Codex keeps the scripts and the message says why. On POSIX the two shells of Codex decide this in the same way.

### The rest of the wiring

- **Install, uninstall, gc.** `agent-hooks-install`, `-uninstall` and `-gc` lose their `[unix]` and use the same session. `gc` skips a release whose `.exe` is running, says so, and does not fail (B7).
- **Trust.** `codex_hooks_trust.py` renders G with `--shell powershell` on Windows, and `Roots.from_env` finds the folders from `USERPROFILE` there, as Go does. Nothing else changes.
- **Doctor.** `agent_hook_doctor.py` renders with the same shell, so that its comparison with the registration holds. Its lines for each home (the release, the link, the mark, a leftover journal) are the POSIX ones.
- **`agent-hooks-test-installed`** loses its `[unix]`: `hookrelease link <key>` prints the link's path, and the recipe stops spelling it.
- **`bootstrap.ps1`** reads `AllowDevelopmentWithoutDevLicense` before it deploys, and stops with the one-line fix when it is off (B2).

### How it is proven

| What must hold | How |
| --- | --- |
| Go plans what Python plans | One file of cases that both sides' tests read, as `cmd/hookrelease/testdata/link-cases.json` does: ownership, both tables, Codex's positions, journals. A change on one side alone turns the other red |
| A switch cut anywhere ends in the old state or the new one, never between | A disk fake that fails, or stops for good, at its nth operation, for every n, every kind of switch, and then a recovery. The Python tests do the same today |
| Nobody else's edit is lost | The same matrix, with a person's edit between two steps |
| The real thing works on Windows | On Windows CI, and on this host first: temporary homes and folders, the real build, `sync_agents.py`, wire, sync again (nothing to do), uninstall, install, gc |
| Codex takes the registration | On this host: `codex app-server` with a temporary `CODEX_HOME` and no sign-in lists the hooks of the written `hooks.json` and trusts them |
| Claude and Codex really block | The owner's live check (section C) |

The new words go into the glossary first, as a domain of their own (`glossary/Glossary/HookWiring.lean`), with a small Quint model of one switch (`glossary/Spec/hook_switch.qnt`): a cut at any stage, and a person's edit at any moment. The model of the gate comes with PR 5.

### The two changes, and what goes live

| Change | Content | What changes on a machine |
| --- | --- | --- |
| W2a | `releasestore` and `binarypath` moved (one structural commit, before the others), the glossary's terms, the cores, `homeswitch`, `cmd/homesync`, their tests | no recipe and no script calls the new code. The move of `binarypath` gives every target a new release ID with the same behavior, so a machine that is wired builds and switches once at its next sync |
| W2b | the Python adapter, the recipes, trust, doctor, `bootstrap.ps1`, the runbook | **the next `just sync-agents` on Windows wires that machine's homes** |

After W2b has landed, the owner's order on this host is: `git pull`; `just agent-hooks-install d` (one home that is not in daily use); a session there, where `npm --version` must be blocked and `just agent-hooks-log` must show it; then `just sync-agents all` and the same check in Codex. `just agent-hooks-uninstall all` goes back to the scripts at any time, and so does a sync from a checkout before W2b.

## W2a, as it was built

What the design left open, and what W2a chose:

- **An apply plans afresh every time.** Python plans, compares, and tries twice. Go holds the lock, so it reads the home once more and carries out that plan. When a person's edit comes after that, the switch itself finds it: before the file step it stops and puts the link back.
- **A change of one part needs no journal.** The disk replaces one file or one link whole or not at all, so `switchjournal.Alone` checks that the home is still as it was planned, and does the one step. A journal is only for two parts or more.
- **A switch is over when its journal is gone.** Looking at the home once more after that could turn a finished switch into a stopped one, when that look failed. The failure matrix found this.
- **A switch whose journal could not be read back does not begin.** The next run could not recover it.

The end-to-end test on this host (temporary homes, the real build) found two spelling bugs that no unit test had shown:

| Bug | What it would have done | Fix |
| --- | --- | --- |
| The rule that finds agent-hook's guards in a render wanted a space after the guard's name. The PowerShell form has `;` there | Codex on Windows would never have been wired: "the guards are not whole" | Go and Python take both. The shared cases hold the PowerShell form now |
| The home's directory came with backslashes, and the scripts' commands spell it with `/` | The scripts' groups would have counted as the user's own, and stayed beside agent-hook | `cmd/homesync` hands the cores the `/` form |

| What was proven | How |
| --- | --- |
| Go plans what Python plans | The shared tables (119 plans, and the journals), which the Python tests read too |
| A cut or a failure anywhere ends old or new | `internal/homeswitch`: every step of every kind of switch, with a stop, a failure and a person's edit, then a recovery |
| The real build, link and registration work | `cmd/homesync`, `TestTheHomesOfARealDisk`: preview, sync, sync again, gc, uninstall, the recovery of a cut switch, install. It runs on Linux, macOS and Windows |
| PowerShell reads the rendered form | `internal/registration`, `TestPowerShellRunsTheRenderedForm`, through pwsh and Windows PowerShell |

## W2b, as it was built

What the design left open, and what W2b chose:

- **Sync asks a session, whoever it is.** `agent_hook_sync.HookSession` names what sync needs of a run: the plans, the release's reason, whether anything changes, whether it writes the shared settings, and one home's switch. The POSIX session and homesync's both answer it, so `sync_agents.py` has one path.
- **A broken conversation stays broken.** After a time limit, an answer that is no JSON, or an end, `homesync` is stopped and every later question gets the same reason. A late answer must never count as the answer to a later question.
- **The recipe asks for the link.** `agent-hooks-test-installed` worked out the link's path in the shell, a second spelling of the layout that Windows would have made a third. `hookrelease link KEY` prints the link and the ID of the release it names.
- **Python reads the scripts fragment and the names of the third-party hook files before homesync holds the lock**, because both go into the first request. POSIX reads them again under its lock. A sync from another checkout in that short time can leave a home that the next sync corrects; the registration itself is always read again under the lock.
- **`bootstrap.ps1` reads the setting first**, before it installs Podman. `just podman-install` (`-PodmanOnly`) does not ask for Developer Mode.

| What was proven | How |
| --- | --- |
| A sync, a second one, uninstall and install of real homes | `tests/unit/test_agent_hooks_windows_real.py`: temporary homes, the real build, on this host and in CI |
| The installed release passes agent-hook's own tests | the same file runs `just agent-hooks-test-installed` on it |
| Codex takes the registration | On this host, `codex app-server` with a temporary `CODEX_HOME` and no sign-in listed seven hooks of ours, trusted them, and then listed them as trusted and enabled (2026-12-26) |
| Doctor reads such a machine | On this host: a fresh release, both homes wired, no difference between the render and the registration (2026-12-26) |
| Claude really blocks | Seen in live sessions (A6 and A7, live in Claude Code, 2026-12-26) |
| Codex really blocks | Seen with the real Codex and a fake model (A1 to A3, A7 and A8, live in Codex, 2026-12-27) |

## W1, as it is being built

Done and green on this host (`go test ./cmd/hookrelease/`, plus `go vet` for linux and darwin):

| Piece | Commits | Note |
| --- | --- | --- |
| The lock helpers in one file, and one place per side for the binary's name | `a4c6053d`, `2e9ff56b` | structural, then the fix |
| The release binary's name (B5b) | `be727094`, reversed by `2e9ff56b` | `.exe` stays on Windows; everything derives it |
| The build lock on Windows (B1) | `1b8bfbfe` | `.build.lock` inside releases, holder shares read, reporter read-only; tests with a real child process |
| The switch on Windows, and the switch lock (B2) | `d88b5961` | the refusal is lifted; a test replaces the link while the binary it names is running; a machine that cannot make a symlink is not wired and says so |
| The watchdog's job object (B3) | `47f8af26` | `ExecMachine.Run` starts the child, puts it in a kill-on-close job, and closes the job at the deadline; the test lets a child start a descendant and checks that the descendant stops touching its file. A deadline that passes during the start is answered as the deadline too, not as a failed assignment |
| The file log, with the owner and the access list (B4) | `3174f7fd`, `675289ba` | the sink is one body with a per-OS security seam; Windows checks the owner and narrows a wide access list; `agent-hook log` and the four log tests of the binary now run on Windows. The second commit gives the Windows sink its own directory (`agent-hook-log`), so narrowing never reaches the releases, and accepts an allowed account as the owner. B4b later moved both to the POSIX layout |
| The build recipe (B5) | `cb9779c6` | one `agent-hooks-build` serves both OSes; the shell line that passes the arguments on is main's |
| The Windows CI job (B8) | `da9395e4` | `windows-go` gains Bun, so the exec-form test runs instead of skipping |
| Doctor's read-only Windows lines | `da9395e4` | Developer Mode, cmd's `AutoRun` in both hives, and the PowerShell found |
| `build` itself | after #846 | #846 left the refusal in the command (`main.go`), and a test that held it there, so `just agent-hooks-build` still stopped on Windows although every part behind it worked. The refusal is gone, and the build tests that skipped on Windows run there now, from the command down, in a CI job of their own (`windows-hookrelease`) |

W1's parts are all in. The boundary gate now lists every decision of the module, 17 older ones included, which the tool learned to see later. W1 touches no core that a mutation sweep covers.

**Doctor's Windows lines.** A `Windows` fact (`agent_hook_doctor.py`) holds three answers the machine gives about itself, read through `winreg` and `shutil.which`, with nothing written:

- `AllowDevelopmentWithoutDevLicense` under `AppModelUnlock`: ERR with the Developer Mode fix when it is off, or not there (Windows writes it at the switch's first use), WARN when it cannot be read. The line never offers an elevated run (B2).
- `AutoRun` under `Command Processor`, in HKCU and HKLM: a WARN naming the command, because the cmd launcher form runs through cmd and whatever it prints reaches a hook's output.
- `pwsh` or `powershell` on PATH: INFO naming it, WARN when neither is there, because the registration renders for PowerShell.

These lines do not need an agent home, so they come before the "no agent home" answer. On this machine they report Developer Mode on, no `AutoRun` in either hive (which matches part A), and pwsh 7.

Found on the way, and fixed inside W1:

- `agent_hook_release.RELEASE_FILE` was `/(?:[^/]+/)*dotfiles/agent-hooks/releases/[0-9a-f]{16}/agent-hook` and doctor `fullmatch`es a resolved path against it. On Windows that path is `C:/Users/...`, so it could never match: doctor would have reported "no release" for a healthy release. The pattern now takes the drive prefix and the OS's binary name, as `WINDOWS_STABLE` does.
