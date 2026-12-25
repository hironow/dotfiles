"""What the declaration of the skills says, and what the store holds.

`skills-lock` (tools/doctor) writes both. This is only what the doctor's
Python checks still read, until they move there too.
"""

import json
from collections.abc import Iterable
from pathlib import Path

DUMP_RELATIVE = Path("dump/harness/skill-lock.json")

FIELDS = {
    "installed_dir",
    "upstream_name",
    "lock_key",
    "source",
    "skill_path",
    "skill_folder_hash",
    "resolved_by",
}


def read_declared(dotfiles_dir: Path) -> list[str] | None:
    """The folders of the declared skills, or None when the declaration cannot
    be read as one: a missing or broken file must not end the whole doctor run."""
    try:
        raw = json.loads((dotfiles_dir / DUMP_RELATIVE).read_text(encoding="utf-8"))
        records = raw["skills"]
        if any(set(record) != FIELDS for record in records):
            return None
        return [record["installed_dir"] for record in records]
    except (OSError, ValueError, KeyError, TypeError):
        return None


def missing_from_store(declared: Iterable[str], held: Iterable[str]) -> list[str]:
    """Declared skills the store does not hold, sorted. A missing store reads
    as every declared skill missing: a fresh machine restores them all."""
    return sorted(set(declared) - set(held))


def store_dirs(home: Path) -> set[str]:
    """The skill folders the store holds. The skills CLI keeps its trash there
    under a hidden name."""
    store = home / ".agents" / "skills"
    if not store.is_dir():
        return set()
    return {
        d.name for d in store.iterdir() if d.is_dir() and not d.name.startswith(".")
    }
