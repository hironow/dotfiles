"""The running processes that may be Claude Code or Codex, as each OS lists them.

A process is its number and its start, in the OS's own words, so a number that
is used again is another process. A listing that cannot be trusted to be whole
raises ProcessesUncounted: a home must not take a short list for the end of
the processes it waits for (docs/plan/agent-hooks-script-retirement.md).
"""

import base64
import json
import os
import re
import subprocess
import sys
from collections.abc import Callable, Iterable, Sequence
from dataclasses import dataclass
from pathlib import Path

from agent_hook_retirement_policy import Process, harnesses

LISTING_TIMEOUT = 30
# Windows is asked for these programs, and for those in the folder where Claude
# Code's installer names each after its version. It reads no other process.
WINDOWS_PROGRAMS = ("claude.exe", "codex.exe", "node.exe", "bun.exe")
WINDOWS_FOLDER = ("claude", "versions")
# `ps` writes the start as lstart: five words, in the time zone of its caller.
_PS_START = re.compile(r"\s*(\d+)\s+(\S+\s+\S+\s+\S+\s+\S+\s+\d{4})\s+(\S.*)")
_PS_COMMAND = re.compile(r"\s*(\d+)\s?(.*)")


class ProcessesUncounted(RuntimeError):
    """The OS gave no whole list of its processes."""


@dataclass(frozen=True)
class Listed:
    process: Process
    programs: tuple[str, ...]  # every name the OS has for its program
    command: str | None  # None: it cannot be read


def running(harness: str, listing: Iterable[Listed]) -> frozenset[Process]:
    return frozenset(
        seen.process
        for seen in listing
        if harness in harnesses(seen.programs, seen.command)
    )


def list_processes() -> list[Listed]:
    if sys.platform == "win32":
        return read_windows()
    if sys.platform == "darwin":
        return read_ps()
    return read_proc()


def read_proc(proc: Path = Path("/proc")) -> list[Listed]:
    """Linux. The start is a tick since boot, so the mark names the boot too."""
    try:
        boot = (proc / "sys/kernel/random/boot_id").read_text(encoding="ascii")
        entries = [entry for entry in proc.iterdir() if entry.name.isdigit()]
        found = [_read_proc_entry(entry, boot.strip()) for entry in entries]
    except OSError as exc:
        raise ProcessesUncounted(f"{proc}: {exc}") from exc
    return [seen for seen in found if seen is not None]


def _read_proc_entry(entry: Path, boot: str) -> Listed | None:
    """One process, or None when it has ended. A name may hold any character,
    so the fields start after its last closing parenthesis."""
    try:
        stat = (entry / "stat").read_text(encoding="utf-8", errors="replace")
    except (FileNotFoundError, ProcessLookupError):
        return None
    head, _, tail = stat.rpartition(") ")
    fields = tail.split()
    if fields[0] in {"Z", "X"}:
        return None
    programs = [head.partition("(")[2]]
    try:
        # Linux marks a program that an update has replaced while it runs.
        programs.append(str((entry / "exe").readlink()).removesuffix(" (deleted)"))
    except OSError:
        pass  # another user's process, or a thread of the kernel
    try:
        raw = (entry / "cmdline").read_text(encoding="utf-8", errors="replace")
    except OSError:
        raw = ""
    argv = raw.rstrip("\0").split("\0")
    if argv[0]:
        programs.append(argv[0])
    process = Process(int(entry.name), f"{boot}:{fields[19]}")
    return Listed(process, tuple(programs), " ".join(argv) or None)


def _output(argv: Sequence[str | Path], env: dict[str, str] | None = None) -> str:
    try:
        done = subprocess.run(
            argv,
            env=env,
            stdin=subprocess.DEVNULL,
            capture_output=True,
            encoding="utf-8",
            errors="replace",
            timeout=LISTING_TIMEOUT,
            check=True,
        )
    except (OSError, subprocess.SubprocessError) as exc:
        raise ProcessesUncounted(str(exc)) from exc
    return done.stdout


def _ps(columns: str) -> str:
    # One locale and one time zone, so that a start never changes its words.
    env = {"LC_ALL": "C", "TZ": "UTC0"}
    return _output(["/bin/ps", "-axww", "-o", columns], env)


def read_ps(ps: Callable[[str], str] = _ps) -> list[Listed]:
    """macOS. A path may hold spaces, so the program and the command line come
    from two listings; a process missing in the second has none to read."""
    listing = []
    for line in ps("pid=,lstart=,comm=").splitlines():
        found = _PS_START.fullmatch(line.rstrip())
        if found is None:
            raise ProcessesUncounted(f"ps: not a process: {line}")
        listing.append((int(found[1]), found[2], found[3]))
    commands = {
        int(found[1]): found[2]
        for line in ps("pid=,args=").splitlines()
        if (found := _PS_COMMAND.fullmatch(line.rstrip()))
    }
    return [
        Listed(Process(pid, started), (program,), commands.get(pid) or None)
        for pid, started, program in listing
    ]


# Base64, because Windows PowerShell writes text in the console's code page.
_WINDOWS_LISTING = """
$ErrorActionPreference = 'Stop'
$found = @(Get-CimInstance Win32_Process -Filter '{query}' | ForEach-Object {{
  @{{
    pid = $_.ProcessId
    started = [string]$_.CreationDate.ToFileTimeUtc()
    name = $_.Name
    path = $_.ExecutablePath
    command = $_.CommandLine
  }}
}})
$json = ConvertTo-Json -Compress -InputObject $found
[Convert]::ToBase64String([Text.Encoding]::UTF8.GetBytes($json))
"""


def read_windows(
    programs: Sequence[str] = WINDOWS_PROGRAMS, folder: Sequence[str] = WINDOWS_FOLDER
) -> list[Listed]:
    below = "".join(rf"\\{part}" for part in folder)  # LIKE escapes a backslash
    named = [f"Name=''{name}''" for name in programs]
    query = " OR ".join([*named, rf"ExecutablePath LIKE ''%{below}\\%''"])
    shell = Path(
        os.environ.get("SystemRoot", "C:/Windows"),
        "System32/WindowsPowerShell/v1.0/powershell.exe",
    )
    script = _WINDOWS_LISTING.format(query=query)
    answer = _output([shell, "-NoProfile", "-NonInteractive", "-Command", script])
    try:
        return [
            Listed(
                Process(seen["pid"], seen["started"]),
                tuple(name for name in (seen["name"], seen["path"]) if name),
                seen["command"],
            )
            for seen in json.loads(base64.b64decode(answer, validate=False))
        ]
    except (ValueError, KeyError, TypeError) as exc:
        raise ProcessesUncounted(f"Win32_Process: {exc}") from exc
