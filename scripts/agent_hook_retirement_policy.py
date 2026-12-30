"""When a home may lose its hook scripts: observed values in, a decision out.

A running Codex or Claude Code keeps the registration of its start, and Codex
its trust too. So a home loses what a process may still rely on in two steps,
the older guards' registration and then the script files, and each step waits
for the processes that ran when agent-hook's guards began to work.

One sync calls gate() before it writes a registration, and ending() after the
trust step. A guard that it trusts did not run until then, so the trust step
drops the list first. The rules are in
docs/plan/agent-hooks-script-retirement.md, and
glossary/Spec/script_retirement.qnt checks them.
"""

import re
from collections.abc import Sequence
from dataclasses import dataclass

# The next step of a home, and what a list waits for: the older guards leave
# the registration, then the script files go, then nothing is left to do.
GUARDS, FILES, DONE = "guards", "files", "done"

UNKNOWN = "Codex did not say whether agent-hook's guards run"

CLAUDE, CODEX = "claude", "codex"
_PROGRAM = re.compile(r"(?i)(?:^|[\\/])(claude|codex)(?:\.exe)?$")
# Claude Code's own installer names the program after its version.
_VERSION = re.compile(r"(?i)[\\/](claude)[\\/]versions[\\/][^\\/]+$")
_RUNTIME = re.compile(r"(?i)(?:^|[\\/])(?:node|nodejs|bun)(?:\.exe)?$")
# A runtime's argument that is an entry script: in the harness's package, or
# the command that a package manager made for it.
_ENTRY = re.compile(
    r"(?i)[\\/]@anthropic-ai[\\/](claude)-code[\\/]|[\\/]@openai[\\/](codex)[\\/]"
    r"|[\\/](claude|codex)(?:\.[cm]?js|\.exe)?(?=[\"'\s]|$)"
)


@dataclass(frozen=True)
class Process:
    pid: int
    started: str  # as the OS writes it: equal or not, never earlier or later


@dataclass(frozen=True)
class AwaitedProcesses:
    """The processes one step waits for, all of them to end."""

    stage: str  # GUARDS or FILES
    guard: str  # the hash of the guards they were listed for
    processes: frozenset[Process]


@dataclass(frozen=True)
class Home:
    trusts: bool  # its harness runs only the hooks it trusts (Codex)
    marked: bool  # uninstalled
    unready: str  # why agent-hook cannot be registered; "" when it can
    guard: str  # the hash of the guards this release declares
    declared: bool  # each of them is registered
    older_guards: bool  # so are guards with another declaration
    scripts: bool  # so is a script
    files: bool  # the home has script files


@dataclass(frozen=True)
class Decision:
    scripts: bool  # the scripts are registered, with their files beside them
    older_guards: bool  # older guards stay registered beside this release's
    everything: bool  # register rtk and the formatter too, not the guards alone
    deletes_files: bool
    awaited: AwaitedProcesses | None  # the list from here on
    held: str  # why a listed step waits; "" when it does not


@dataclass(frozen=True)
class Ending:
    awaited: AwaitedProcesses | None
    lists: str  # the step to list the running processes for; "" for none
    held: str  # why the next step waits without a list; "" when it does not
    problem: str  # why the sync has to fail; "" when it does not


def _next_step(home: Home) -> str:
    if home.scripts or home.older_guards:
        return GUARDS
    return FILES if home.files else DONE


def _listed(home: Home, awaited: AwaitedProcesses | None) -> bool:
    return (
        awaited is not None
        and awaited.stage == _next_step(home)
        and awaited.guard == home.guard
    )


def _guards_run(home: Home, trusted: bool | None) -> bool | None:
    """Would a process that starts now run each of agent-hook's guards?
    `trusted` is Codex's word for it, and None that there was no answer."""
    if not home.declared:
        return False
    return trusted if home.trusts else True


def needs_answers(home: Home, awaited: AwaitedProcesses | None) -> bool:
    """Does the gate turn on whether the guards run, and on who runs now? Only
    a list of this step can open it."""
    held = home.marked or home.unready or not home.declared
    return not held and _listed(home, awaited)


def _held(
    runs: bool | None,
    awaited: AwaitedProcesses,
    running: frozenset[Process] | None,
) -> str:
    if runs is None:
        return UNKNOWN
    if not runs:
        return "agent-hook's guards did not run, so the wait starts again"
    return waits_for(awaited.processes, running)


def waits_for(listed: frozenset[Process], running: frozenset[Process] | None) -> str:
    """Why a listed step waits while agent-hook's guards run; "" when it does
    not."""
    if running is None:
        return "the running processes could not be counted"
    pids = sorted(process.pid for process in listed & running)
    return "waiting for processes to end: " + ", ".join(map(str, pids)) if pids else ""


def gate(
    home: Home,
    awaited: AwaitedProcesses | None,
    trusted: bool | None,
    running: frozenset[Process] | None,
) -> Decision:
    """The gate, asked before the sync writes. `running` is None when the
    processes could not be counted. Whatever is not known holds the home where
    it is; only guards that did not run start the wait again, because a process
    that is on no list may have started without them."""
    if home.marked or home.unready:
        # An uninstall takes agent-hook's guards away, so the scripts are back.
        ours = (home.declared or home.older_guards) and not home.marked
        return Decision(home.scripts or not ours, True, False, False, awaited, "")
    listed = awaited if _listed(home, awaited) else None
    runs = _guards_run(home, trusted)
    held = "" if listed is None else _held(runs, listed, running)
    opens = listed is not None and not held
    waits = home.trusts and not (opens and _next_step(home) == GUARDS)
    scripts = home.scripts and waits
    return Decision(
        scripts,
        waits,
        not scripts,
        opens and _next_step(home) == FILES,
        None if opens or runs is False else listed,
        held,
    )


def ending(
    home: Home, awaited: AwaitedProcesses | None, trusted: bool | None
) -> Ending:
    """What a sync does last: list the running processes for the next step,
    once agent-hook's guards run. It counts them only after it asked."""
    if home.marked or home.unready:
        problem = ""
        if not home.marked and not (home.declared or home.older_guards):
            problem = f"cannot register agent-hook: {home.unready}"
        return Ending(awaited, "", "", problem)
    runs = _guards_run(home, trusted)
    step = _next_step(home)
    kept = awaited if _listed(home, awaited) else None
    if runs is None:
        return Ending(kept, "", "" if step == DONE else UNKNOWN, "")
    if not runs:
        if home.scripts or home.older_guards:
            return Ending(None, "", "agent-hook's guards do not run yet", "")
        alone = "a guard of agent-hook's does not run, and no script guards this home"
        return Ending(None, "", "", alone)
    return Ending(kept, "" if kept is not None or step == DONE else step, "", "")


def harnesses(programs: Sequence[str], command: str | None) -> frozenset[str]:
    """Which harness a process is: by what its program is called (`programs`
    holds every name the OS has for it), or, for node and bun, by an entry
    script on its command line. One whose command line cannot be read (None)
    counts as both: to wait for too much is safe."""
    named = {
        found[1].lower()
        for program in programs
        if (found := _PROGRAM.search(program) or _VERSION.search(program))
    }
    if named or not any(_RUNTIME.search(program) for program in programs):
        return frozenset(named)
    if command is None:
        return frozenset({CLAUDE, CODEX})
    return frozenset(
        name.lower()
        for found in _ENTRY.finditer(command)
        for name in found.groups()
        if name
    )
