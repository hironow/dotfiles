#!/usr/bin/env python3
"""The agent homes dotfiles manages, declared once.

The same list used to live in three places -- claude_homes.NAMES (the Claude
homes doctor visits), the homes skills-lock places skills in, and
sync_agents.AGENTS (the homes sync writes) -- so a new home had to be added
three times and a miss was silent. dump/harness/agent-homes.json is the one
place; each consumer takes the part it needs, in the order declared.
skills-lock (tools/doctor) reads the same file in Go.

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
import re
from dataclasses import dataclass
from pathlib import Path

DECLARATION = Path(__file__).resolve().parents[1] / "dump/harness/agent-homes.json"
KINDS = frozenset({"claude", "codex", "gemini"})

# Where a person keeps one Claude home per account, for CLAUDE_CONFIG_DIR. None
# is declared: the names of a person's accounts do not belong in a public
# repository. The person names one on the command line instead.
ACCOUNTS = ".claude-accounts"
ACCOUNT_KEY = "account-"
ACCOUNT_NAME = re.compile(f"{ACCOUNT_KEY}[a-z0-9-]+")


@dataclass(frozen=True)
class Home:
    """One declared agent home."""

    key: str  # how the CLI selects it (`just sync-agents a`)
    folder: str  # below the user's home directory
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


def account(user_home: Path, key: str) -> Home:
    """The account home that a person named: a folder that is already there.

    Raises ValueError, saying why, when the name gives no such folder.
    """
    place = user_home / ACCOUNTS
    folder = place / key.removeprefix(ACCOUNT_KEY)
    if not ACCOUNT_NAME.fullmatch(key):
        wrong = "the name of its folder may only have a-z, 0-9 and -"
    elif any(path.is_symlink() or path.is_junction() for path in (place, folder)):
        wrong = f"{folder} is a link, or in one"
    elif not folder.is_dir() or folder.name not in {p.name for p in place.iterdir()}:
        # A disk that ignores case has a folder One where it is asked for one,
        # so what counts is the name that it lists.
        wrong = f"no such folder: {folder}"
    else:
        return Home(key, f"{ACCOUNTS}/{folder.name}", "claude", skills=False)
    raise ValueError(f"{key!r} is no account home: {wrong}")


def account_settings(user_home: Path) -> tuple[Path, ...]:
    """Where every account home has its settings, for a reader that changes none.

    Raises OSError when they cannot be listed: to a clean-up, a home that it
    did not see is one whose release it may delete.
    """
    place = user_home / ACCOUNTS
    if place.is_symlink() or place.is_junction():
        raise ValueError(f"{place} is a link")
    try:
        found = tuple(place.iterdir())
    except FileNotFoundError:
        return ()
    for path in found:
        if path.is_symlink() or path.is_junction():
            raise ValueError(f"{path} is a link")
    return tuple(path / "settings.json" for path in found if not path.is_file())


def folders(kind: str) -> tuple[str, ...]:
    """The declared folders of one kind of agent."""
    return tuple(home.folder for home in declared() if home.kind == kind)
