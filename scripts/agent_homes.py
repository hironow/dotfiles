#!/usr/bin/env python3
"""The agent homes dotfiles manages, declared once.

The same list used to live in three places -- claude_homes.NAMES (the Claude
homes doctor visits), skills_lock.CONSUMER_HOMES (the homes that carry skills)
and sync_agents.AGENTS (the homes sync writes) -- so a new home had to be added
three times and a miss was silent. dump/harness/agent-homes.json is the one
place; each consumer takes the part it needs, in the order declared.

Only what all three share lives there: the key, the folder under the user's
home, the kind of agent, and whether the home carries skills. Everything else
about an agent (its label, which instruction files it receives, whether it gets
hooks) is sync's own knowledge and stays in sync_agents.

The declaration is read from this repository, never from HOME, and a file that
cannot be read raises instead of degrading to an empty list: an empty list
would make sync write nothing and doctor check nothing, with no complaint.
"""

from __future__ import annotations

import json
from dataclasses import dataclass
from pathlib import Path

DECLARATION = Path(__file__).resolve().parents[1] / "dump/harness/agent-homes.json"
KINDS = frozenset({"claude", "codex", "gemini"})


@dataclass(frozen=True)
class Home:
    """One declared agent home."""

    key: str  # how the CLI selects it (`just sync-agents a`)
    folder: str  # directly under the user's home directory
    kind: str  # one of KINDS
    skills: bool  # carries <home>/skills


def _home(entry: object, path: Path, index: int) -> Home:
    where = f"{path}: homes[{index}]"
    match entry:
        case {
            "key": str() as key,
            "folder": str() as folder,
            "kind": str() as kind,
            "skills": bool() as skills,
        }:
            pass
        case _:
            raise ValueError(
                f"{where}: needs key, folder and kind as text and skills as a boolean"
            )
    if not key:
        raise ValueError(f"{where}: key must not be empty")
    if not folder.startswith("."):
        raise ValueError(f"{where}: folder must be a dot-name under the home directory")
    if kind not in KINDS:
        raise ValueError(f"{where}: kind must be one of {', '.join(sorted(KINDS))}")
    return Home(key=key, folder=folder, kind=kind, skills=skills)


def declared(path: Path = DECLARATION) -> tuple[Home, ...]:
    """Every declared home, in the declared order.

    Raises ValueError, naming the file, when it cannot be read as one.
    """
    try:
        data = json.loads(path.read_text(encoding="utf-8"))
    except OSError as error:
        raise ValueError(f"{path}: cannot be read ({error})") from error
    except ValueError as error:
        raise ValueError(f"{path}: is not JSON ({error})") from error
    homes = data.get("homes") if isinstance(data, dict) else None
    if not isinstance(homes, list) or not homes:
        raise ValueError(f"{path}: needs a non-empty `homes` array")
    declared_homes = tuple(_home(entry, path, i) for i, entry in enumerate(homes))
    keys = [home.key for home in declared_homes]
    if len(set(keys)) != len(keys):
        raise ValueError(f"{path}: a key is declared twice")
    return declared_homes


def folders(kind: str | None = None, *, skills: bool | None = None) -> tuple[str, ...]:
    """The declared folders, narrowed by kind, by carrying skills, or by both."""
    return tuple(
        home.folder
        for home in declared()
        if (kind is None or home.kind == kind)
        and (skills is None or home.skills is skills)
    )
