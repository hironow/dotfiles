"""What Codex says of agent-hook's guards, as codex_hooks_trust.py writes it for
a sync (docs/plan/agent-hooks-script-retirement.md)."""

import json
from dataclasses import dataclass
from pathlib import Path


@dataclass(frozen=True)
class Answer:
    """Whether every guard would run in a Codex that starts now."""

    guard: str  # the hash of the guards it is about
    runs: bool


def write_answer(path: Path, answer: Answer) -> None:
    value = {"guard": answer.guard, "runs": answer.runs}
    path.write_text(json.dumps(value), encoding="utf-8")


def read_answer(path: Path) -> Answer | None:
    """No answer when there is none to read, so the home stays in its step."""
    try:
        value = json.loads(path.read_text(encoding="utf-8"))
    except (OSError, ValueError):
        return None
    match value:
        case {"guard": str() as guard, "runs": bool() as runs}:
            return Answer(guard, runs)
    return None
