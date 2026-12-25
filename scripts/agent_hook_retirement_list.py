"""The list of processes a home's retirement waits for, as a file.

One file per home in the state folder (Roots.retirement). It holds numbers and
the OS's own start values: no command line, no path, no environment.
"""

import json
from collections.abc import Mapping, Sequence
from hashlib import sha256
from pathlib import Path
from uuid import uuid4

from agent_hook_retirement_policy import AwaitedProcesses, Process
from agent_hook_wiring import STATE_MODE, flush

VERSION = 1


def guard_hash(guards: Mapping[str, Sequence[dict]]) -> str:
    """What tells one declaration of agent-hook's guards from another."""
    return sha256(json.dumps(guards, sort_keys=True).encode("utf-8")).hexdigest()


def _encode(awaited: AwaitedProcesses) -> bytes:
    processes = sorted(awaited.processes, key=lambda process: process.pid)
    value = {
        "version": VERSION,
        "stage": awaited.stage,
        "guard": awaited.guard,
        "processes": [{"pid": p.pid, "started": p.started} for p in processes],
    }
    return (json.dumps(value) + "\n").encode("utf-8")


def _process(value: object) -> Process | None:
    match value:
        case {"pid": int() as pid, "started": str() as started}:
            return Process(pid, started)
    return None


def _decode(raw: bytes) -> AwaitedProcesses | None:
    try:
        value = json.loads(raw)
    except ValueError:
        return None
    match value:
        case {
            "version": 1,
            "stage": str() as stage,
            "guard": str() as guard,
            "processes": list() as listed,
        }:
            processes = [_process(entry) for entry in listed]
            if None not in processes:
                known = frozenset(p for p in processes if p is not None)
                return AwaitedProcesses(stage, guard, known)
    return None


def read(path: Path) -> AwaitedProcesses | None:
    """The home's list. One that cannot be read, or in another form, counts as
    none: the home stays in its step, and the sync makes a new list."""
    try:
        return _decode(path.read_bytes())
    except OSError:
        return None


def write(path: Path, awaited: AwaitedProcesses | None) -> None:
    """Replace the home's list in one step; None drops it."""
    if awaited is None:
        path.unlink(missing_ok=True)
        return
    path.parent.mkdir(mode=STATE_MODE, parents=True, exist_ok=True)
    temporary = path.with_name(f".{path.name}-{uuid4().hex}")
    try:
        with temporary.open("xb") as stream:
            stream.write(_encode(awaited))
            stream.flush()
            flush(stream.fileno())
        temporary.replace(path)
    finally:
        temporary.unlink(missing_ok=True)
