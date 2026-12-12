#!/usr/bin/env python3
"""Claude Code PreToolUse hook: let Jev choose how Agent launches run.

- A default worker (general-purpose) moves onto the worker-<effort> definition Jev picks.
- `codex:codex-rescue` gets `--model gpt-6-*` and `--effort` in front of its prompt.

Injected only into `j-cc` sessions (--settings); see docs/runbook/jev-launchers.md.
It fails open: any problem leaves the launch exactly as Claude sent it.
"""

import json
import os
import sys
from collections.abc import Callable
from pathlib import Path
from typing import TextIO

from jev_core import Decision, worker_decision, worker_request
from jev_launch import choose_codex, choose_effort, jev_key, use_utf8_stdio


def decide(
    payload: object,
    effort_of: Callable[[str], str],
    codex_of: Callable[[str], tuple[str, str]],
) -> Decision | None:
    request = worker_request(payload)
    if request is None:
        return None
    prompt = request.tool_input["prompt"]
    if request.codex:
        model, effort = codex_of(prompt)
        return worker_decision(request, effort, model)
    return worker_decision(request, effort_of(prompt))


def _log(record: dict) -> None:
    path = os.environ.get("JEV_HOOK_LOG")
    if path:
        with Path(path).open("a", encoding="utf-8") as log:
            log.write(json.dumps(record) + "\n")


def main(stdin: TextIO, stdout: TextIO) -> None:
    try:
        payload = json.load(stdin)
        key = jev_key()
        if not key:
            return
        decision = decide(
            payload,
            lambda task: choose_effort(task, key),
            lambda task: choose_codex(task, key),
        )
        if decision:
            _log(decision.record)
            json.dump(decision.output, stdout)
    except Exception:  # noqa: BLE001 - a routing helper must never break a session
        return


if __name__ == "__main__":
    use_utf8_stdio()
    main(sys.stdin, sys.stdout)
