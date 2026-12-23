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
- If you run the agent-hook binary by hand, set `LOCALAPPDATA` to a temporary directory (and `XDG_STATE_HOME` under Git Bash). Each run logs where it can, and the real state directory must stay empty until the wiring.
- Report each item of part A with the commands you ran and their output pasted, and the versions: Windows build, Codex, Claude Code, pwsh and Windows PowerShell, Git for Windows, and Go. Put the results in the "Results" section of this file, by PR.

## What exists on Windows today (main, PR 3c)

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
- **What Codex 0.166.0 does on Windows, from its source** (`hooks/src/engine/command_runner.rs`, `core/src/session/mod.rs`, `shell-command/src/shell_detect.rs`). These are not yet seen on the host.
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
- The old subprocess tests pass against the installed release.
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
| **this Windows PR** | **no** | `hookrelease switch` refuses Windows (`cmd/hookrelease/switch.go:24`), and `lockReleases` is `errors.ErrUnsupported` off unix (`lock_other.go`) |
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
| **A2 PowerShell form** | Ran through `pwsh -NoProfile -Command` with a binary path holding `'`, `$`, a backtick, a space and non-ASCII (`a'$ \`日本`), quoted as render writes it (`'` doubled). Pass → exit 0, no output. Deny (exit 0 with the decision on stdout) → exactly **one** deny JSON, with the guard's own reason intact in UTF-8. Failure (exit 7) → the fallback deny JSON **and** exit 0 at the shell, so Codex sees a deny. Binary missing, and a missing path holding `[ ]` → the fallback deny JSON, exit 0, and **no other program ran**; `&` reports the error on stderr (in cp932) without setting `$LASTEXITCODE` from a program, and the `-ne 0` test still fired. Exit 0 with malformed stdout → no fallback, so **Codex fails open**; this is the known case. argv arrived as `[codex][pre][--hook][command-guard]`. |
| **A3 cmd form** | Ran as the exact command line `cmd.exe /C "<command>"`, written raw (`SysProcAttr.CmdLine`), which is what the plan says Codex writes. Every case matched the PowerShell results: pass, one deny JSON with the reason in UTF-8, the fallback on exit 7, the fallback when the binary is missing, fail-open on malformed stdout, argv intact. **A forward-slash path works in cmd** too. A path holding `%FOO%` expanded, the binary was then not found, and the fallback fired — which is why render refuses `%` and `!`. |
| **A3, a trap found on the way** | Building that command line with ordinary argv quoting (Go's `exec.Command("cmd.exe", "/C", command)`) **fails every case** with `ファイル名、ディレクトリ名、またはボリューム ラベルの構文が間違っています` or `ネットワーク パスが見つかりません`. Go escapes the inner `"` as `\"`, which cmd does not read back. This is about a Go parent, not about Codex (Rust), but it binds us: **anything of ours that runs the cmd form must write the command line raw.** |
| **A6 Claude exec form (mechanics)** | The `.exe` ran with no shell from the nasty path. Pass → 0. Block → exit 2 with the reason on stderr, in UTF-8. Failure → exit 7. Malformed stdout → exit 0. Missing binary → the process does not start (`The system cannot find the path specified`). Whether Claude's `onFailure: "block"` turns the last three into a block **needs the owner**. |
| **The stable path, three candidates** | Measured with a running `.exe` underneath (below). |

**The stable path on Windows (item B2), measured.**

| Candidate | Create without elevation | Replace in one step while the `.exe` runs | Verdict |
| --- | --- | --- | --- |
| File symlink | **yes** (Developer Mode is on here: `HKLM\…\AppModelUnlock\AllowDevelopmentWithoutDevLicense = 0x1`) | **yes.** A spare link renamed over the live one succeeded, and `Readlink` then named the new release. The link can also be deleted while the `.exe` it names runs | **chosen** |
| Junction `current\<home>` → `releases\<id>` | yes, `mklink /J`, no elevation | **no.** Renaming a spare junction over the live one is `Access is denied`. Only remove-then-create, which leaves a window with no path | fallback only |
| Versioned copy at the stable path | yes | **no.** Overwriting or deleting a running `.exe` is denied, and renaming a new one over it is denied. Only rename-aside then write, which is two steps, and the renamed-aside file cannot be deleted until the process exits | rejected |

So Windows can keep **exactly the POSIX design**: a per-home file symlink, replaced by renaming a spare link over it. The one new condition is Developer Mode.

### A. Needs the owner

Each of these needs a signed-in session, which would mean a credential in a temporary home. They were not run.

1. **A1 which shell Codex runs hooks with.** pwsh 7.6.11 is on PATH, so by Codex's source it should pick PowerShell, but that was not seen.
2. **A2, A3 through Codex's own runner**: that Codex denies on the deny JSON, fails open on malformed stdout, and what it does when a hook hangs past 10 s and past 30 s.
3. **A6 Claude Code**: that `onFailure: "block"` blocks a missing binary, a timeout and malformed output; with and without Git Bash; and whether Claude's hooks see a PowerShell tool there.
4. **A7 each hook's real level** on this host, and **A8 WSL**.

To run 1, in a terminal of your own:

```sh
# 1. a throwaway Codex home, with this machine's login reused by Codex itself
export CODEX_HOME="$(mktemp -d)/codex"
mkdir -p "$CODEX_HOME/hooks"
cp ~/.codex/auth.json "$CODEX_HOME/"          # your call: a credential in a temp home
printf '%s\n' 'Write-Output "shell=$($PSVersionTable.PSVersion) comspec=$env:ComSpec" | Out-File -Append C:\Temp\hookprobe.txt' > "$CODEX_HOME/hooks/probe.ps1"
# 2. register it, trust it in Codex's /hooks, run one tool call, then read:
cat C:/Temp/hookprobe.txt
```

Items 2, 3, 4 are the live checks of section C, and belong with the build.

## B. The design

### The rule that shapes every choice: write it in Go, not in Python

`scripts/sync_agents.py`, `agent_hook_sync.py`, `agent_hook_wiring.py` and `codex_shells.py` are all being ported to one Go CLI (`docs/plan/go-cli-migration.md`, 段階 3 の 4 つ目), and the owner decided on 2026-12-24 that **this PR and PR 5 land before that port starts**. So every line of Python written here is thrown away within weeks.

Today Windows has **no** wiring at all: `sync_agents.sync_mode` takes the `system == "Windows"` branch, never opens a session, never takes a lock, and only merges the script fragment. So putting the Windows wiring in Go adds one implementation for an OS that has none; it does not put two implementations of one job on main (ADR-0106 D3, and the same reading the disk-gc port used for its per-OS PRs).

| Work | Where it goes now | What the sync port does with it later |
| --- | --- | --- |
| The lock, the link, the journal, the per-home plan, the registration write, on Windows | **Go**, in `tools/agent-hooks` | keeps it; the port calls the same packages |
| Codex trust and the sandbox grant on Windows | **Go** | keeps it |
| Deciding which homes to wire, reading the fragments, composing settings | stays Python for now | replaced by `homesync` |
| Calling the Go wiring once per sync run | **a thin Python call** in `sync_agents.py`, about 20 lines | deleted |
| Doctor's Windows lines | Go emits the facts as JSON; `agent_hook_doctor.py` formats them | doctor's own port keeps the JSON boundary |

**So the Python written in this PR is about 20 lines plus their tests.** Everything else is Go that the port keeps.

### B1. The lock

An exclusive open, as `tools/disk-gc/internal/folders/lock_windows.go` already does on this repository's Windows hosts: `CreateFile` with `dwShareMode = 0`, `OPEN_ALWAYS`, and `ERROR_SHARING_VIOLATION` (32) read as "busy". The handle dies with the process, so a killed sync leaves no stale lock — the property `flock` gives on POSIX. Waiting and the holder record stay as they are (`switch.lock` holds the holder's JSON; wait up to 30 s, then name the holder).

- `lock_other.go`'s `errors.ErrUnsupported` goes away; `lock_windows.go` takes its place, and `hookrelease build`'s refusal is lifted.
- The holder's JSON is written through the same handle, so a reader sees it (open the lock file for read with sharing when only reporting).
- Copy the 25 lines rather than depend on `tools/disk-gc`: the two modules are separate, and a cross-module `require` would change `go.mod`, which changes **every release ID** (see B4).

### B2. The stable path: a file symlink, with a junction as the fallback

The measurement above decides it. A per-home file symlink `current\<home>\agent-hook.exe`, replaced by creating a spare link beside it and renaming the spare over the live one. That is the POSIX design unchanged, so `switch.go`, the journal's `link` component and the ownership rule need no Windows branch beyond the `.exe` suffix they already have.

- **Condition: Developer Mode.** `os.Symlink` succeeded here because `HKLM\…\AppModelUnlock\AllowDevelopmentWithoutDevLicense` is `0x1`. On a host where it is off, `os.Symlink` fails with a privilege error.
- **Fallback:** a junction `current\<home>` → `releases\<id>`, created with `CreateFile` + `FSCTL_SET_REPARSE_POINT` (no elevation, no new dependency). A junction cannot be renamed over a live one, so a switch is remove-then-create, with a short window where the path does not exist. **That window fails closed:** Claude's `onFailure: "block"` blocks a missing binary, and Codex's launcher prints the fallback deny JSON (both measured above, the Claude half still needing the owner's confirmation). The journal records the junction's target the same way, so recovery is unchanged.
- Doctor reports which of the two a home uses, and when it is the junction it names the one-line fix (turn on Developer Mode) and says why the atomic path is better.
- A running `.exe` is never replaced in either case: the release file itself is only ever created once, under its own ID.

### B3. The watchdog: a job object

`CreateJobObject`, `SetInformationJobObject` with `JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE`, and `AssignProcessToJobObject`, all through `syscall.NewLazyDLL("kernel32.dll")`. Closing the job handle at the deadline kills the whole tree, which is what the POSIX process group gives today. Doctor's own `_run` gets the same treatment when it moves to Go.

### B4. The file log, with the owner and the DACL

`GetNamedSecurityInfo` and `GetSecurityDescriptorDacl` through `syscall.NewLazyDLL("advapi32.dll")`, plus `syscall.GetCurrentProcessToken` for the user's SID. The check: the log directory's owner is this user, and its DACL holds no entry for anyone else.

**No new dependency.** `golang.org/x/sys/windows` would be the comfortable way, but `go.mod` and `go.sum` are inputs of the release ID (`cmd/hookrelease/build.go`, `inputs()`), so adding it re-IDs every release on every machine and forces a switch everywhere. The lazy-DLL route costs more code and no churn. If the dependency is wanted anyway, it belongs in its own PR, so the re-ID is a decision of its own.

### B5. `just agent-hooks-build` on native Windows

The `[windows]` recipe pastes its arguments into the line, so a path with a space or a quote splits. Make the `windows-shell` pass `"$@"`, as the `[unix]` recipe does, then delete the `[windows]` copy. That changes a contract `tests/unit/test_windows_shell_usr_bin_path.py` pins, so that test changes with it, and `tests/unit/test_agent_hooks_build_recipe.py` then runs on Windows too. Read `docs/runbook/windows-host.md` first.

### B5b. The release binary is named `agent-hook.exe`, and two rules refuse it

Found while answering review round 2 of the sync design, by reading the code, not by running it:

- `cmd/hookrelease/build.go`'s `binaryName` writes `agent-hook.exe` when the target OS is `windows`.
- `cmd/hookrelease/switch.go`'s `isRelease` (line 157) accepts a target only when `filepath.Base(target) == "agent-hook"`.
- `scripts/agent_hook_wiring.py`'s `release_target` (line 233) makes the same comparison, and its preview path builds `releases/<ID>/agent-hook` by hand (`scripts/agent_hook_sync.py`, line 103).

So on native Windows the build succeeds and the switch then refuses what it built. Nothing notices today, because Windows stays on the scripts and never reaches the switch. W1 must fix it, or the whole wiring is dead on arrival.

**Measured here first (2026-12-24, temp folder, probe binary, `winprobe/extname`)**: a PE file **without** the `.exe` suffix starts on all three routes — Go's `exec.Command` (`CreateProcess` with the exact path), `cmd /C` with a raw command line, and pwsh's `& 'path'`. Exit code 0, no output, with and without the suffix. So the suffix is not needed to run the binary, and the choice is free.

- **Choose one name for every OS: `agent-hook`.** Make `binaryName` return it on Windows too. Then `isRelease` and `release_target` are already right, the ownership rule and the rendered launchers hold one spelling, and nothing has to learn a second one. What the suffix would buy (Explorer's association, `where`, a double click) is worth nothing for a file no person starts.
- The residual risks of an extensionless PE are an antivirus or policy that keys on the suffix, and anything that resolves the name through `PATHEXT` rather than by its full path. The launchers always name the full path (measured in A2 and A3), so only the first remains; W1 states it and the Windows CI job would catch it.
- **Downstream still takes the name from the evidence, not from a constant**: the preview path in `agent_hook_sync.py` (line 103) builds `releases/<ID>/agent-hook` by hand, and the comparison harness of the sync port would do the same. Both read the path `hookrelease build` prints on stdout instead, so a later change of mind about the name cannot split them.

### B6. Sync and doctor on Windows

- Sync renders the form for the shell Codex actually uses (A1). Until A1 is confirmed, render for PowerShell, because pwsh is on PATH and Codex's source picks it; doctor names the shell it found and says when the render would not match it.
- `codex_shells.gather_shells` returns `()` on Windows today, so the Codex readiness check has nothing to say there. The Go `shellchoice` gains the Windows derivation (PowerShell when found, else `%COMSPEC%`), and probes it the same way: a token in, the same token out, nothing else.
- Doctor's Windows lines: the shell Codex would use, cmd's `AutoRun` in both hives (empty here), the stable path's kind (symlink or junction) and target, leftover journals, and the log directory's owner and DACL.
- **Anything of ours that runs the cmd form writes the command line raw** (A3's trap). That is one helper in Go, used by the probe and by doctor.

### B7. Trust, rollback, uninstall, gc

- **Trust** is unchanged in shape: Codex's app-server, `hooks/list` and `config/batchWrite`. On Windows it runs after the registration write, as on POSIX. `scripts/codex_sandbox_tools.py` already runs there and stays as it is.
- **Rollback** is the journal's restore, unchanged. The `link` restore writes a link (or re-creates the junction), the `file` restore writes `settings.json` or `hooks.json` back, and the mark is a file either way.
- **Uninstall and install** keep their shape; the only Windows difference is the link adapter.
- **gc** must skip and report a release whose `.exe` is in use. It gets that for free: deleting a running `.exe` is `Access is denied` (measured). gc catches the error, keeps the release, and prints one line naming it. It must not treat that as a failure of the run.
- A junction must never be followed when deleting: use the same reparse-point-aware walk `tools/disk-gc/internal/folders` already has.

### B8. CI

A Windows job for the Go tests of `tools/agent-hooks` (today Windows code is only vetted, in the Linux job). It runs `go test ./...` on `windows-latest` or the self-hosted Windows runner, plus the new Windows-only tests: the lock, the symlink switch under a running `.exe`, the junction fallback, the job object, the DACL check, and the raw cmd command line.

### B9. The command guard's Windows gap

2e.3 and 2e.4 are still not on main (see the state table). The gap stays held until the owner decides. The loss report names it, and nothing here depends on it.

### The PRs

Two, so that each is reviewable and each leaves main working.

| PR | Content |
| --- | --- |
| W1 | The foundations, nothing wired: the lock (B1), the stable path and `hookrelease switch` on Windows (B2), the job object (B3), the file log with owner and DACL (B4), the build recipe (B5), the release binary's name (B5b), the Windows CI job (B8). Doctor gains read-only Windows lines. No home's registration changes. |
| W2 | The wiring in Go for Claude and Codex on Windows, called from `sync_agents.py` by about 20 lines (B6); trust, install, uninstall, rollback and gc on Windows (B7); the live checks of section C. |

W1 can land and be verified without touching a single agent home, which is what makes it safe to go first.
