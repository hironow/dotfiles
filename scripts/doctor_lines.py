#!/usr/bin/env python3
"""The doctor line protocol: how a checker prints a finding.

The checkers that are still Python (agent_hook_doctor, codex_hooks_trust,
codex_sandbox_tools) print `LEVEL name - detail` lines, LEVEL padded to four
(OK, WARN, ERR, INFO). WARN means the operator should look or act on this host;
INFO is a caveat or a fact, shown but never a failure and never a pass. doctor
(tools/doctor/internal/report) reads the lines.
"""

from collections.abc import Iterable

type Line = tuple[str, str, str]  # (level, name, detail)
FAILING = ("WARN", "ERR")


def fmt(line: Line) -> str:
    level, name, detail = line
    return f"{level:<4} {name} - {detail}"


def failed(lines: Iterable[Line]) -> bool:
    return any(level in FAILING for level, _name, _detail in lines)
