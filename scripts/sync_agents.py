#!/usr/bin/env python3
"""Bidirectional merge sync for agent instruction directories.

Manifest-based sync algorithm:
    Phase 1: IMPORT  - New items in import sources are copied into dotfiles.
                       Items deleted from dotfiles (tracked in manifest) are skipped.
    Phase 2: PLAN    - Diff dotfiles items against each target directory.
    Phase 3: APPLY   - Add, update, and delete. What only a home has stays,
                       except with --override.

File naming convention:
    ROOT_AGENTS.md                      -> <agent>/AGENT.md (base file)
    ROOT_AGENTS_commands_strict.md      -> <agent>/commands/strict.md
    ROOT_AGENTS_samples_formatter.py    -> <agent>/samples/formatter.py
    ROOT_AGENTS_agents_subagent/        -> <agent>/agents/subagent/

The '_' in filenames (after ROOT_AGENTS_) are converted to '/' for target path.

Public API:
    - main(): CLI entry point
    - preview_mode(): Show sync plan without applying
    - sync_mode(): Apply sync with optional auto-confirm
"""

from __future__ import annotations

import argparse
import filecmp
import hashlib
import json
import os
import platform
import re
import shutil
import stat
import sys
import unicodedata
from collections.abc import Callable, Mapping, Sequence
from contextlib import AbstractContextManager, ExitStack
from copy import deepcopy
from dataclasses import dataclass, field, replace
from functools import partial
from itertools import batched
from pathlib import Path, PureWindowsPath
from tempfile import NamedTemporaryFile, TemporaryDirectory
from typing import Literal
from uuid import uuid4

import agent_homes
import agent_hook_codex_plan as codex_plan
import agent_hook_release as release_tools
import agent_hook_sync as hook_sync
import agent_hook_windows as homesync
import agent_hook_wiring as hook_wiring
import codex_shells
from account_home_policy import unguarded, with_guards
from agent_hook_plan import settings_value
from agent_hook_retirement import Answer, ScriptRetirement, read_answer
from agent_hook_retirement_facts import Registered
from agent_processes import list_processes

# --- Configuration ---

DOTFILES_DIR = Path.home() / "dotfiles"
BASE_FILE = "ROOT_AGENTS.md"
# Claude-only overlay (imports the base via `@AGENTS.md`). Distributed as the
# main_file for claude-family agents; the base is written alongside as AGENTS.md.
OVERLAY_FILE = "ROOT_CLAUDE.md"
# Hook commands a third-party installer writes into the agent home that dotfiles
# has since replaced with a managed hook. Their commands do not point at
# <agent>/hooks/, so _is_managed_hook_block would classify them as user blocks
# and preserve them forever — next to the replacement, which is worse than
# either alone. Retired on every sync, so a reinstall/upgrade that re-adds one
# is undone rather than silently resurrecting the old behavior (ADR 0047).
# rtk's `rtk hook claude` / `rtk hook codex`, also as a later rtk may write
# them: the binary by name or by a (quoted) path, with or without .exe, plus
# arguments of its own. A user's wrapper around it does not match.
RETIRED_HOOK_COMMAND = re.compile(
    r'^(?:"[^"]*[/\\])?rtk(?:\.exe)?"?\s+hook\s+(?:claude|codex)(?:\s|$)'
)
# An agent-hook binary, by its absolute path: a home's stable link,
# <data dir>/dotfiles/agent-hooks/current/<home>/agent-hook, where <home> is
# lowercase ASCII letters, digits, and `-`. Sync writes only the stable link,
# so a handler that names a release directly is its user's, in every harness.
# On Windows the name ends in `.exe`, and nowhere else. A Windows path is
# matched after `\` -> `/`; on POSIX `\` is a filename character, so a POSIX
# path is matched as written. The renderer (`agent-hook render`) accepts
# exactly these paths, per harness (its `registration.layouts`); the corpus
# tools/agent-hooks/internal/rendercorpus/render.jsonl holds both sides to it.
_STABLE_PATH = r"/(?:[^/]+/)*dotfiles/agent-hooks/current/[a-z0-9-]+/agent-hook"
POSIX_STABLE = re.compile(_STABLE_PATH)
WINDOWS_STABLE = re.compile(r"[A-Za-z]:" + _STABLE_PATH + r"\.exe")
# The members of a hook handler the renderer writes, per harness. A handler
# with any other member is not one it wrote, and stays its author's: Codex's
# `commandWindows` changes what runs on Windows, `async` changes when it runs,
# and Codex ignores `args`.
_CLAUDE_HANDLER_MEMBERS = frozenset({"type", "command", "args", "timeout", "onFailure"})
_CODEX_HANDLER_MEMBERS = frozenset({"type", "command", "timeout"})


@dataclass(frozen=True)
class _Launcher:
    """A shell-form launcher sync renders for a release binary."""

    start: re.Pattern[str]  # the quoted program path at the start of the command
    escaped_quote: str | None  # how `'` is written inside the quotes
    windows: bool  # the path is a Windows path (else POSIX)
    expanded: tuple[str, ...]  # what the shell still expands inside the quotes


# The forms sync renders for an agent-hook binary: Codex's shell-form
# launchers, and Claude's exec form (`args` set: the command is the path
# itself, with Claude's `${...}` placeholders still substituted). Sync owns a
# hook that runs the binary in the form it renders for that harness, like the
# hooks pointing into <agent>/hooks/: reverting the agent-hook wiring and
# syncing again then replaces them instead of leaving both. Any other command,
# including one that only mentions a release path, stays the user's. A path
# holding something its harness still reads as other than the path does not
# name itself, so it never counts, and the renderer refuses to write one. The
# renderer must write only these forms (plan: docs/plan/agent-hooks-go.md).
AGENT_HOOK_LAUNCHERS = (
    # sh: '<path>', with ' written as '\''; nothing expands
    # Each form is the program exactly as the renderer writes it: at the start
    # of the command, then one ASCII space or the end. sh, bash, and zsh split
    # words on space, tab, and newline only, so any other character after the
    # quote (an NBSP, U+3000) is part of the program's name, not a separator.
    _Launcher(re.compile(r"'((?:[^']|'\\'')*)'(?= |\Z)"), "'\\''", False, ()),
    # PowerShell: & '<path>', with ' written as ''. PowerShell also ends a
    # single-quoted string at ‘ ’ ‚ ‛, and `&` resolves * ? [ ] as wildcards
    # when the literal path is missing, so another program could run.
    _Launcher(
        re.compile(r"& '((?:[^']|'')*)'(?= |\Z)"),
        "''",
        True,
        ("\u2018", "\u2019", "\u201a", "\u201b", "*", "?", "[", "]"),
    ),
    # cmd: "<path>"; %VAR% and, with delayed expansion, !VAR! still expand
    _Launcher(re.compile(r'"([^"]*)"(?= |\Z)'), None, True, ("%", "!")),
)
_CLAUDE_EXEC_EXPANDED = ("${",)
# Header line a third-party installer writes at the top of a hook file it owns
# inside <agent>/hooks/ (herdr: "# installed by herdr"). Such a file is not a
# stale dotfiles hook, and a settings block calling it is not sync's to replace:
# treating either as ours silently uninstalled the integration on every sync.
THIRD_PARTY_HOOK_HEADERS = frozenset({"# installed by herdr"})
# Shared settings fragment merged into each claude-family agent's settings.json:
# the cross-machine env block (owned wholesale) plus curated top-level keys.
SHARED_SETTINGS_FRAGMENT = ".claude/settings.shared.json"
# OS overlay fragments layered on top of the shared fragment, keyed by
# platform.system(). A missing overlay file is simply an empty layer.
OS_SETTINGS_OVERLAYS = {"Darwin": "macos", "Linux": "linux", "Windows": "windows"}
# Per-profile fragments (one per claude-family AgentTarget.key) layered on top
# of the OS overlay, capturing intentional per-profile diffs.
PROFILE_SETTINGS_DIR = ".claude/settings.profiles"
# Sync-owned record in the AGENT HOME of the `retired` migrations that home has
# evaluated, so each runs once and a value the user sets later is left alone.
SETTINGS_STATE_FILE = "settings.sync-state.json"
# Machine-local layer read from the AGENT HOME (untracked, user-owned): the
# final override so machine-specific env / permissions.allow survive the
# wholesale env ownership. NOTE: Claude Code reads settings.local.json at
# project scope only, so this file is a sync-side input, not a CC settings file.
MACHINE_LOCAL_SETTINGS = "settings.sync-local.json"

# Directories to sync directly (in addition to ROOT_AGENTS_* files).
# Skills are NOT synced: the bunx skills CLI owns the store and
# `just skills-place` puts them into every consumer home (ADR 0043).
SYNC_DIRECTORIES = ["commands", "agents"]


@dataclass
class AgentTarget:
    """Agent target configuration."""

    directory: Path
    name: str
    key: str = ""
    main_file: str | None = None
    is_import_source: bool = False
    sync_directories: list[str] | None = None
    # Hub-and-spoke distribution:
    #   overlay_main=True  -> main_file gets the OVERLAY (ROOT_CLAUDE.md) and the
    #                         base (ROOT_AGENTS.md) is written to base_secondary.
    #   overlay_main=False -> main_file gets the base directly (codex/gemini).
    # base_secondary       -> extra file that receives the base (e.g. AGENTS.md),
    #                         so a CLAUDE.md `@AGENTS.md` import resolves.
    # receives_hooks       -> hooks/* and the settings.json hook merge apply only
    #                         to claude-family agents (Claude-only mechanism).
    # receives_codex_hooks -> hooks/* (minus the Claude-only *-claude.* files,
    #                         plus *-codex.*) and the hooks.json merge for Codex.
    overlay_main: bool = False
    base_secondary: str | None = None
    receives_hooks: bool = False
    receives_codex_hooks: bool = False
    distributed_scripts: frozenset[str] = frozenset()
    own_link: Path | None = None

    def get_sync_directories(self) -> list[str]:
        """Return directories to sync for this agent."""
        return (
            self.sync_directories
            if self.sync_directories is not None
            else SYNC_DIRECTORIES
        )


# Which homes exist, and where, is declared once in
# dump/harness/agent-homes.json; what each one receives from the sync is this
# module's own knowledge and stays here, keyed by the declared key.
# The directory of a setting below is filled in from the declaration.
_FROM_DECLARATION = Path()


def _claude_settings(name: str, *, is_import_source: bool = False) -> AgentTarget:
    """What every Claude-family home receives: the overlay plus the base."""
    return AgentTarget(
        _FROM_DECLARATION,
        name,
        main_file="CLAUDE.md",
        is_import_source=is_import_source,
        overlay_main=True,
        base_secondary="AGENTS.md",
        receives_hooks=True,
    )


_AGENT_SETTINGS: dict[str, AgentTarget] = {
    "claude": _claude_settings("Claude", is_import_source=True),
    "work-a": _claude_settings("Claude(Work-A)"),
    # ~/.gemini/GEMINI.md is shared: read by Gemini CLI (sunset 2026-06-18)
    # AND Antigravity CLI (`antigravity`; older builds: `agy`), so this base
    # sync already serves both.
    # Antigravity skills/settings/mcp live under ~/.gemini/antigravity-cli/
    # and are agy-managed (plugin / import), NOT synced here -- same rationale
    # as deferring skill installs to the bunx skills CLI. See ADR 0026.
    "gemini": AgentTarget(_FROM_DECLARATION, "Gemini", main_file="GEMINI.md"),
    "codex": AgentTarget(
        _FROM_DECLARATION,
        "Codex",
        main_file="AGENTS.md",
        is_import_source=True,
        receives_codex_hooks=True,
    ),
}


def _targets() -> list[AgentTarget]:
    """Every declared home as a sync target, in the declared order."""
    targets = []
    for home in agent_homes.declared():
        settings = _AGENT_SETTINGS.get(home.key)
        if settings is None:
            raise ValueError(
                f"{agent_homes.DECLARATION}: home {home.key!r} has no sync settings"
            )
        targets.append(
            replace(settings, directory=Path.home() / home.folder, key=home.key)
        )
    return targets


AGENTS: list[AgentTarget] = _targets()


def account_home(home: agent_homes.Home) -> AgentTarget:
    return replace(
        _claude_settings(f"Claude({home.key})"),
        directory=Path.home() / home.folder,
        key=home.key,
        sync_directories=[],
        own_link=hook_wiring.Roots.from_env(os.environ).link(home.key),
    )


# Short and long aliases for selecting targets from the CLI.
# Short aliases mirror the convention used by other recipes
# (`just skills env=...`, `just clean-work-env <target>`).
_TARGET_ALIASES: dict[str, str] = {
    # claude (.claude)
    "p": "claude",
    "claude": "claude",
    # claude-work-* (.claude-work-a)
    "a": "work-a",
    "work-a": "work-a",
    # gemini (.gemini)
    "g": "gemini",
    "gemini": "gemini",
    # codex (.codex)
    "x": "codex",
    "codex": "codex",
}

# Default selection when no targets are specified.
# By design the personal claude (~/.claude) is the only target touched.
_DEFAULT_TARGETS: tuple[str, ...] = ("claude",)


def _resolve_targets(args: list[str]) -> list[str]:
    """Resolve user-supplied identifiers to canonical AgentTarget keys.

    Rules:
        - Empty args -> default selection (claude only).
        - "all" expands to every defined agent in AGENTS order.
        - Comma-separated values are split (e.g. "p,a,b").
        - Each token is matched against _TARGET_ALIASES.
        - Unknown tokens raise ValueError.
        - Order is preserved; duplicates are removed.
    """
    tokens: list[str] = []
    for raw in args:
        for piece in raw.split(","):
            piece = piece.strip()
            if piece:
                tokens.append(piece)

    if not tokens:
        return list(_DEFAULT_TARGETS)

    groups = {token: [key] for token, key in _TARGET_ALIASES.items()}
    groups["all"] = [a.key for a in AGENTS]
    groups |= {t: [t] for t in tokens if t.startswith(agent_homes.ACCOUNT_KEY)}
    resolved: dict[str, None] = {}
    for token in tokens:
        if token not in groups:
            known = ", ".join([*sorted({*_TARGET_ALIASES, "all"}), "account-<name>"])
            raise ValueError(f"unknown target '{token}'. Known: {known}")
        resolved |= dict.fromkeys(groups[token])
    return list(resolved)


def _select_agents(
    keys: list[str], agents: Sequence[AgentTarget] | None = None
) -> list[AgentTarget]:
    """Filter AGENTS by selected keys, preserving AGENTS order."""
    key_set = set(keys)
    return [a for a in (AGENTS if agents is None else agents) if a.key in key_set]


MANIFEST_FILE = ".sync-manifest.json"
MANIFEST_VERSION = 1


@dataclass
class _SyncManifest:
    """Tracks managed items per sync directory."""

    version: int = MANIFEST_VERSION
    items: dict[str, list[str]] = field(default_factory=dict)


@dataclass
class _SyncItem:
    """Item to be synced (internal use)."""

    source: Path
    relative_path: str
    is_directory: bool
    # When True, the target is written as text rendered by _render_for_agent
    # (docs/agents/ references rewritten to the agent's absolute path) instead of
    # a byte-for-byte copy. Set for the base, overlay, and spoke .md files.
    render: bool = False


@dataclass
class _SyncAction:
    """Single sync action (internal use)."""

    source: Path
    target: Path
    relative_path: str
    is_directory: bool
    status: Literal["new", "changed", "synced"]
    render: bool = False  # as in _SyncItem
    files: dict[str, Path] | None = None


@dataclass
class _DeleteAction:
    """Single deletion action (internal use)."""

    target: Path
    relative_path: str
    is_directory: bool
    reason: str = "removed"  # "removed" (manifest-tracked) or "orphan" (target-only)


@dataclass
class _SyncPlan:
    """Sync plan for a single agent (internal use)."""

    agent: AgentTarget
    items: list[_SyncAction]
    deletions: list[_DeleteAction] = field(default_factory=list)
    kept: list[_DeleteAction] = field(default_factory=list)  # only in the home


# --- Private helper functions ---


def _load_manifest(dotfiles_dir: Path) -> _SyncManifest:
    """Load manifest from disk, or initialize from current dotfiles contents."""
    manifest_path = dotfiles_dir / MANIFEST_FILE
    if manifest_path.exists():
        data = json.loads(manifest_path.read_text(encoding="utf-8"))
        return _SyncManifest(
            version=data.get("version", MANIFEST_VERSION),
            items=data.get("items", {}),
        )
    # Auto-initialize from current dotfiles contents
    items: dict[str, list[str]] = {}
    for dir_name in SYNC_DIRECTORIES:
        dir_path = dotfiles_dir / dir_name
        if not dir_path.is_dir():
            continue
        children = sorted(
            child.name for child in dir_path.iterdir() if not child.name.startswith(".")
        )
        items[dir_name] = children
    return _SyncManifest(items=items)


def _save_manifest(dotfiles_dir: Path, manifest: _SyncManifest) -> None:
    """Persist manifest to disk."""
    manifest_path = dotfiles_dir / MANIFEST_FILE
    _stop_if_changed(dotfiles_dir, manifest_path)
    data = {
        "version": manifest.version,
        "items": {k: sorted(v) for k, v in manifest.items.items()},
    }
    _put_text(manifest_path, json.dumps(data, indent=2, ensure_ascii=False) + "\n")


def _convert_path(source_name: str) -> str:
    """Convert ROOT_AGENTS_xxx_yyy.ext to xxx/yyy.ext."""
    result = source_name.removeprefix("ROOT_AGENTS_")
    result = result.replace("_", "/")
    return result


def _get_directory_items(
    dotfiles_dir: Path, directories: list[str] | None = None
) -> list[_SyncItem]:
    """Get individual items within sync directories as sync items.

    Instead of syncing entire directories (e.g. commands/), syncs each
    child item (e.g. commands/strict.md, agents/reviewer) individually. This preserves unmanaged items in the target.
    """
    sources: list[_SyncItem] = []
    for dir_name in SYNC_DIRECTORIES if directories is None else directories:
        dir_path = dotfiles_dir / dir_name
        if not dir_path.is_dir():
            continue
        for child in dir_path.iterdir():
            if child.name.startswith("."):
                continue
            if child.is_symlink():
                continue
            rel_path = f"{dir_name}/{child.name}"
            sources.append(
                _SyncItem(
                    source=child,
                    relative_path=rel_path,
                    is_directory=child.is_dir(),
                )
            )
    return sources


def _get_additional_sources(
    dotfiles_dir: Path, directories: list[str] | None = None
) -> list[_SyncItem]:
    """Get all ROOT_AGENTS_* files/directories and sync directory contents."""
    target_dirs = directories or SYNC_DIRECTORIES
    sources: list[_SyncItem] = []

    # Legacy: ROOT_AGENTS_* files and directories
    if directories is None:
        # Only include ROOT_AGENTS_* when using default directories
        for item in dotfiles_dir.iterdir():
            if item.name.startswith("ROOT_AGENTS_"):
                rel_path = _convert_path(item.name)
                sources.append(
                    _SyncItem(
                        source=item,
                        relative_path=rel_path,
                        is_directory=item.is_dir(),
                    )
                )

    # Direct directory structure (commands/, agents/)
    sources.extend(_get_directory_items(dotfiles_dir, target_dirs))

    return sorted(sources, key=lambda x: x.relative_path)


# A file that _put still writes. A killed run leaves it, and it is no content
UNFINISHED = re.compile(r"\.sync-[0-9a-f]{32}")
IMPORT_WORK = ".sync-import-"
FILE_HISTORY = ".sync-files.json"


def _digest(path: Path) -> str:
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest()


def _previous(home: Path) -> dict[str, str]:
    path = home / FILE_HISTORY
    if not path.exists():
        return {}
    try:
        values = json.loads(path.read_text(encoding="utf-8"))
        if isinstance(values, dict) and all(
            name.split("/")[0] in SYNC_DIRECTORIES
            and "/" in name
            and all(
                part not in ("", ".", "..") and PureWindowsPath(part).name == part
                for part in name.split("/")
            )
            and isinstance(value, str)
            and re.fullmatch("[0-9a-f]{64}", value)
            for name, value in values.items()
        ):
            return values
    except ValueError:
        pass
    raise ValueError(f"{path}: invalid sync history")


def _remember(
    dotfiles: Path, agents: list[AgentTarget], comparison: _Comparison
) -> None:
    """Record only files that actually match, including an unchanged initial sync."""
    for agent in agents:
        folders = agent.get_sync_directories()
        if not folders:
            continue
        home = agent.directory
        path = home / FILE_HISTORY
        _stop_if_changed(home, path, dotfiles / BASE_FILE)
        previous = _previous(home)
        matched = {
            name: digest
            for name, digest in previous.items()
            if name in comparison.conflicts
            or name.split("/")[0] not in folders
            or (home / name).exists()
            or (dotfiles / name).exists()
        }
        for item in _get_directory_items(dotfiles, folders):
            _stop_if_changed(home, home / item.relative_path, item.source)
            for source in _files_in(item.source):
                name = source.relative_to(dotfiles).as_posix()
                if name in comparison.blocked(home):
                    continue
                target = home / name
                if target.is_file() and _digest(target) == (content := _digest(source)):
                    matched[name] = content
        if matched != previous:
            _put_text(path, json.dumps(matched, indent=2, sort_keys=True) + "\n")


def _children(folder: Path) -> list[Path]:
    """What a folder holds, except what a killed run left there."""
    return sorted(x for x in folder.iterdir() if not UNFINISHED.fullmatch(x.name))


def _compare_files(source: Path, target: Path) -> bool:
    """Compare two files. Returns True if identical."""
    if not target.exists():
        return False
    return filecmp.cmp(source, target, shallow=False)


def _compare_directories(source: Path, target: Path) -> bool:
    """Compare two directories recursively. Returns True if identical."""
    if not target.exists():
        return False

    dcmp = filecmp.dircmp(source, target)

    only = [*dcmp.left_only, *dcmp.right_only]
    if not all(UNFINISHED.fullmatch(name) for name in only) or dcmp.funny_files:
        return False

    # dircmp.diff_files compares SHALLOWLY (size + mtime stat signature): a
    # same-length change whose mtime collides at the filesystem's timestamp
    # granularity is reported identical and sync silently skips the update
    # (observed on podman's virtiofs). Re-check every common file by content.
    _, mismatch, errors = filecmp.cmpfiles(
        source, target, dcmp.common_files, shallow=False
    )
    if mismatch or errors:
        return False

    for subdir in dcmp.common_dirs:
        if not _compare_directories(source / subdir, target / subdir):
            return False

    return True


def _has_all(item: Path, copy: Path) -> bool:
    """Whether the home has all that an item holds, with the same content. What
    else it has in a folder does not count."""
    if not item.is_dir():
        return _compare_files(item, copy)
    return copy.is_dir() and all(
        _has_all(child, copy / child.name) for child in _children(item)
    )


def _written_over(item: Path, copy: Path) -> list[Path]:
    """The files in a home's copy of a folder that get another content."""
    if item.is_dir():
        pairs = [(child, copy / child.name) for child in _children(item)]
        return [path for pair in pairs for path in _written_over(*pair)]
    return [copy] if copy.exists() and not _compare_files(item, copy) else []


def _only_in_copy(item: Path, copy: Path) -> list[Path]:
    """What only this copy of a folder has in it. A file that dotfiles gave a
    home once and then dropped from the folder is among them: nothing tells it
    from the user's own."""
    found: list[Path] = []
    if item.is_dir() and copy.is_dir():
        for child in _children(copy):
            twin = item / child.name
            found += _only_in_copy(twin, child) if twin.exists() else [child]
    return found


def _home_only_in_folders(
    agent: AgentTarget, items: list[_SyncItem]
) -> list[_DeleteAction]:
    """What only the home has in the folders that dotfiles gives."""
    return [
        _DeleteAction(
            target=path,
            relative_path=path.relative_to(agent.directory).as_posix(),
            is_directory=path.is_dir(),
            reason="orphan",
        )
        for item in items
        for path in _only_in_copy(item.source, agent.directory / item.relative_path)
    ]


def _build_deletion_plan(
    dotfiles_dir: Path, agent: AgentTarget, manifest: _SyncManifest
) -> list[_DeleteAction]:
    """Detect items in manifest but not in dotfiles: should be deleted from targets."""
    deletions: list[_DeleteAction] = []

    for dir_name in agent.get_sync_directories():
        manifest_items = set(manifest.items.get(dir_name, []))
        dotfiles_dir_path = dotfiles_dir / dir_name
        dotfiles_items: set[str] = set()
        if dotfiles_dir_path.is_dir():
            dotfiles_items = {
                c.name
                for c in dotfiles_dir_path.iterdir()
                if not c.name.startswith(".")
            }

        deleted_items = manifest_items - dotfiles_items

        for item_name in sorted(deleted_items):
            target_path = agent.directory / dir_name / item_name
            if target_path.exists() or target_path.is_symlink():
                deletions.append(
                    _DeleteAction(
                        target=target_path,
                        relative_path=f"{dir_name}/{item_name}",
                        is_directory=target_path.is_dir(),
                    )
                )

    return deletions


def _detect_target_only_items(
    dotfiles_dir: Path, agent: AgentTarget, manifest: _SyncManifest
) -> list[_DeleteAction]:
    """Detect items in target directories that exist only in the target.

    These are items not present in the dotfiles source and not tracked
    in the manifest (manifest-tracked deletions are handled separately
    by _build_deletion_plan).
    """
    orphans: list[_DeleteAction] = []

    for dir_name in agent.get_sync_directories():
        target_dir = agent.directory / dir_name
        source_dir = dotfiles_dir / dir_name

        if not target_dir.is_dir():
            continue

        # All source names (including symlinks — they represent valid items)
        source_names: set[str] = set()
        if source_dir.is_dir():
            for child in source_dir.iterdir():
                if not child.name.startswith("."):
                    source_names.add(child.name)

        # Manifest-tracked items (handled by _build_deletion_plan)
        manifest_items = set(manifest.items.get(dir_name, []))

        for child in sorted(target_dir.iterdir(), key=lambda p: p.name):
            if child.name.startswith("."):
                continue
            # Skip items that exist in source or are manifest-tracked
            if child.name in source_names or child.name in manifest_items:
                continue

            orphans.append(
                _DeleteAction(
                    target=child,
                    relative_path=f"{dir_name}/{child.name}",
                    is_directory=child.is_dir() and not child.is_symlink(),
                    reason="orphan",
                )
            )

    return orphans


def _detect_managed_dir_orphans(
    agent: AgentTarget, additional_sources: list[_SyncItem]
) -> list[_DeleteAction]:
    """Detect distributed spoke files no longer backed by a source.

    `docs/agents/` (synced to every agent) is fully sync-owned: a file there
    whose ROOT_AGENTS_* source was renamed or removed is an orphan to delete, so
    stale spokes do not linger. It is NOT manifest-tracked; the current source
    set is the source of truth. `hooks/` is not swept: a running session may
    still name a script there, so the scripts go together, in their own step
    (_retire_scripts).
    """
    prefix = "docs/agents/"
    expected = {
        item.relative_path[len(prefix) :].split("/", 1)[0]
        for item in additional_sources
        if item.relative_path.startswith(prefix)
    }
    target_dir = agent.directory / prefix
    if not target_dir.is_dir():
        return []
    children = sorted(target_dir.iterdir(), key=lambda p: p.name)
    folded = {name.casefold() for name in expected}
    # A name missing from the listing can still reach a guide on this disk.
    # Once its case variant accounts for it, keep no other hard link for it.
    aliases = []
    for name in expected.difference(child.name for child in children):
        path = target_dir / name
        if path.exists() and not any(
            child.name.casefold() == name.casefold() and child.samefile(path)
            for child in children
        ):
            aliases.append(path)
    return [
        _DeleteAction(
            target=child,
            relative_path=f"{prefix}{child.name}",
            is_directory=child.is_dir() and not child.is_symlink(),
            reason="orphan",
        )
        for child in children
        if not child.name.startswith(".")
        and child.name.casefold() not in folded
        and not any(
            _canonical_name(child.name) == _canonical_name(alias.name)
            and child.samefile(alias)
            for alias in aliases
        )
    ]


def _put(target: Path, write: Callable[[Path], object]) -> None:
    """Write a file beside its place, and put it there in one step. The old one
    stays whole when the write fails, may be read-only, and is never written
    into, so another name of the same file keeps its content."""
    target.parent.mkdir(parents=True, exist_ok=True)
    beside = target.with_name(f".sync-{uuid4().hex}")
    try:
        write(beside)
        if os.name == "nt" and target.exists():
            target.chmod(stat.S_IWRITE)  # Windows replaces no read-only file
        beside.replace(target)
    finally:
        beside.unlink(missing_ok=True)


def _put_text(target: Path, text: str) -> None:
    """Put a text in a file, which keeps the permissions that it has."""

    def write(beside: Path) -> None:
        replaces = target.exists()
        beside.touch(0o600 if replaces else 0o666)  # the old one can be private
        beside.write_text(text, encoding="utf-8")
        if replaces:
            shutil.copymode(target, beside)

    _put(target, write)


def _sync_file(source: Path, target: Path) -> None:
    """Copy a single file, with its times and permissions."""
    _put(target, partial(shutil.copy2, source))


def _sync_directory(source: Path, target: Path) -> None:
    """Copy what a folder holds over the home's; what only the home has stays."""
    target.mkdir(parents=True, exist_ok=True)
    for child in _children(source):
        copy = _sync_directory if child.is_dir() else _sync_file
        copy(child, target / child.name)
    shutil.copystat(source, target)


def _apply_sync_action(action: _SyncAction, agent: AgentTarget) -> None:
    """Execute one sync action.

    Rendered actions (base/overlay/spokes) are written as text with
    docs/agents/ references rewritten to the agent's absolute path; everything
    else is a byte-for-byte file or directory copy.
    """
    _stop_if_changed(agent.directory, action.target, action.source)
    if action.render:
        text = action.source.read_text(encoding="utf-8")
        rendered = _render_for_agent(text, agent)
        if agent.own_link is None:
            _put_text(action.target, rendered)
        else:
            _give_instruction(agent.directory, action, rendered)
    elif action.files is not None:
        action.target.mkdir(parents=True, exist_ok=True)
        for name, source in action.files.items():
            _sync_file(source, agent.directory / name)
    elif action.is_directory:
        _sync_directory(action.source, action.target)
    else:
        _sync_file(action.source, action.target)


def _render_for_agent(text: str, agent: AgentTarget) -> str:
    """Rewrite on-demand spoke references to the agent's absolute location.

    The base/overlay/spoke prose references playbooks as `docs/agents/X.md`
    (relative). When distributed globally, a relative path would resolve against
    the working project, not the agent's home, so it is rewritten to an absolute
    `<agent_home>/docs/agents/X.md`. Deterministic -> idempotent.
    """
    return text.replace("docs/agents/", f"{agent.directory}/docs/agents/")


def _is_spoke(relative_path: str) -> bool:
    """A spoke is a docs/agents/*.md file (its references need rendering)."""
    return relative_path.startswith("docs/agents/") and relative_path.endswith(".md")


def _wants_hook(agent: AgentTarget, relative_path: str) -> bool:
    """Whether this agent receives a distributed item.

    hooks/ goes to claude-family agents and Codex only. `*-claude.*` files
    (the Claude rtk wrapper, which strips an approval Claude would honor) are
    Claude's; `*-codex.*` files are Codex's.
    """
    if not relative_path.startswith("hooks/"):
        return True
    name = relative_path.rsplit("/", 1)[-1]
    if agent.receives_hooks:
        return "-codex." not in name
    if agent.receives_codex_hooks:
        return "-claude." not in name
    return False


def _is_third_party_hook(path: Path) -> bool:
    """A hooks/ file whose header names a third-party installer as its owner."""
    path = Path(path)  # callers may hold a PurePath stand-in (tests)
    if not path.is_file():
        return False
    try:
        with path.open(encoding="utf-8-sig", errors="replace") as f:
            head = [next(f, "") for _ in range(5)]
    except OSError:
        return False
    return any(line.strip() in THIRD_PARTY_HOOK_HEADERS for line in head)


def _is_stable_link_path(
    path: str, *, windows: bool, expanded: tuple[str, ...]
) -> bool:
    """Is this program path, as its harness runs it, a home's stable link to
    an agent-hook release?"""
    if any(token in path for token in expanded):
        return False
    if any(ord(char) < 0x20 or ord(char) == 0x7F for char in path):
        return False  # the renderer never writes a control character
    if windows:
        return WINDOWS_STABLE.fullmatch(path.replace("\\", "/")) is not None
    return POSIX_STABLE.fullmatch(path) is not None


def _has_only_rendered_members(hook: dict, *, codex: bool) -> bool:
    """Is this a command handler holding only members sync writes for this
    harness? Any other member (Codex's commandWindows, async) is its author's."""
    members = _CODEX_HANDLER_MEMBERS if codex else _CLAUDE_HANDLER_MEMBERS
    return hook.get("type") == "command" and set(hook) <= members


def _runs_agent_hook_release(hook: dict, *, codex: bool) -> bool:
    """Does this hook run an agent-hook binary through a home's stable link
    as its program, placed and quoted as sync renders it for this
    harness (Claude's exec form; Codex's AGENT_HOOK_LAUNCHERS), with no member
    the renderer never writes? What follows the program is not compared, so a
    changed template's older handlers are still owned."""
    command = hook.get("command")
    if not isinstance(command, str) or not _has_only_rendered_members(
        hook, codex=codex
    ):
        return False
    if not codex:
        if not isinstance(hook.get("args"), list):  # exec form: the path itself
            return False
        windows = re.match(r"[A-Za-z]:[\\/]", command) is not None
        return _is_stable_link_path(
            command, windows=windows, expanded=_CLAUDE_EXEC_EXPANDED
        )
    for launcher in AGENT_HOOK_LAUNCHERS:
        match = launcher.start.match(command)  # the renderer writes no padding
        if match is None:
            continue
        path = match[1]
        if launcher.escaped_quote is not None:
            path = path.replace(launcher.escaped_quote, "'")
        return _is_stable_link_path(
            path, windows=launcher.windows, expanded=launcher.expanded
        )
    return False


def _is_agent_hook_group(group: object, *, codex: bool) -> bool:
    """A hook group of agent-hook's: at least one handler, and every one runs
    agent-hook as sync renders it (_runs_agent_hook_release). A group that
    mixes it with another command is its user's."""
    handlers = group.get("hooks") if isinstance(group, dict) else None
    return (
        isinstance(handlers, list)
        and bool(handlers)
        and all(
            isinstance(handler, dict) and _runs_agent_hook_release(handler, codex=codex)
            for handler in handlers
        )
    )


def _is_managed_hook_block(
    block: dict, agent: AgentTarget, *, third_party: frozenset[str] | None = None
) -> bool:
    """A hook block sync owns: every command points at the agent's hooks dir
    or runs an agent-hook binary in the form sync renders for this harness
    (_runs_agent_hook_release).

    Commands are normalized ``\\`` -> ``/`` before matching so legacy
    Windows-rendered blocks (backslash paths) are recognized as managed and
    replaced on the next sync instead of surviving as duplicates. A command
    calling a third-party-owned hook file (see _is_third_party_hook) is the
    installer's, so a block containing one is not managed.
    """
    inner = block.get("hooks", [])
    marker = f"{agent.directory.as_posix()}/hooks/"

    def managed(hook: dict) -> bool:
        # A member sync never writes makes the handler its author's, whatever
        # its command points at (Codex's commandWindows runs another command).
        if not _has_only_rendered_members(hook, codex=agent.receives_codex_hooks):
            return False
        if _runs_agent_hook_release(hook, codex=agent.receives_codex_hooks):
            return True
        command = hook.get("command", "").replace("\\", "/")
        if agent.own_link is not None or marker not in command:
            return False
        prefix, _, suffix = command.partition(marker)
        if prefix[-1:] in {'"', "'"}:
            name = suffix.split(prefix[-1], 1)[0]
        else:
            match = re.match(r'[^"\s]+', suffix)
            name = match[0] if match else ""
        return not (
            name
            and (
                name in third_party
                if third_party is not None
                else _is_third_party_hook(agent.directory / "hooks" / name)
            )
        )

    return bool(inner) and all(managed(h) for h in inner)


def _is_script_group(
    group: object, agent: AgentTarget, third_party: frozenset[str]
) -> bool:
    """A hook group of the scripts': one sync owns, and no handler in it runs
    agent-hook."""
    handlers = group.get("hooks") if isinstance(group, dict) else None
    return (
        isinstance(group, dict)
        and isinstance(handlers, list)
        and bool(handlers)
        and all(isinstance(handler, dict) for handler in handlers)
        and _is_managed_hook_block(group, agent, third_party=third_party)
        and not any(
            _runs_agent_hook_release(handler, codex=agent.receives_codex_hooks)
            for handler in handlers
        )
    )


def _is_retired_hook_block(block: dict) -> bool:
    """A block owned by a third-party installer that dotfiles has replaced.

    Retired only when EVERY command in the block is a retired one (the same
    all() shape as _is_managed_hook_block), so a hand-written block that merely
    also calls one is the user's and is left alone rather than silently
    trimmed.
    """
    inner = block.get("hooks", [])
    return bool(inner) and all(
        RETIRED_HOOK_COMMAND.match(h.get("command", "").strip()) for h in inner
    )


def merge_hook_values(
    target: dict,
    desired: dict[str, list[dict]],
    managed: dict[str, set[int]],
    *,
    keep_scripts: bool = False,
) -> tuple[dict, bool]:
    """Compute a hook merge from values, including prior ownership decisions."""
    target = deepcopy(target)
    hooks = target.get("hooks", {})
    changed = False
    for event in set(hooks) | set(desired):
        existing = hooks.get(event, [])
        kept = [
            block
            for index, block in enumerate(existing)
            if index not in managed.get(event, set())
            and (keep_scripts or not _is_retired_hook_block(block))
        ]
        new_list = kept + deepcopy(desired.get(event, []))
        if new_list != existing:
            changed = True
        if new_list:
            hooks[event] = new_list
        else:
            hooks.pop(event, None)
    if hooks:
        target["hooks"] = hooks
    else:
        target.pop("hooks", None)
    return target, changed


def _settings_layer_paths(
    dotfiles_dir: Path, agent: AgentTarget, system: str
) -> list[Path]:
    if agent.own_link is not None:
        return [dotfiles_dir / SHARED_SETTINGS_FRAGMENT]
    os_name = OS_SETTINGS_OVERLAYS.get(system)
    return [
        dotfiles_dir / SHARED_SETTINGS_FRAGMENT,
        *(
            [dotfiles_dir / f".claude/settings.shared.{os_name}.json"]
            if os_name
            else []
        ),
        *(
            [dotfiles_dir / PROFILE_SETTINGS_DIR / f"{agent.key}.json"]
            if agent.key
            else []
        ),
        agent.directory / MACHINE_LOCAL_SETTINGS,
    ]


def validate_hook_layers(
    dotfiles_dir: Path, agents: list[AgentTarget], system: str
) -> None:
    """Refuse hooks in every settings layer before sync writes anything."""
    for agent in agents:
        if not agent.receives_hooks:
            continue
        for path in _settings_layer_paths(dotfiles_dir, agent, system):
            if not path.exists():
                continue
            layer = json.loads(path.read_text(encoding="utf-8"))
            if "hooks" in layer.get("settings", {}) or any(
                "hooks" in keys for keys in layer.get("retired", {}).values()
            ):
                raise ValueError(f"{path}: hooks in a settings layer are not allowed")


def _third_party_hooks(agent: AgentTarget) -> frozenset[str]:
    """The hook files in the agent's hooks dir that a third-party installer
    owns (_is_third_party_hook), relative to that dir."""
    if agent.own_link is not None:
        return frozenset()
    hooks_dir = agent.directory / "hooks"
    return frozenset(
        path.relative_to(hooks_dir).as_posix()
        for path in hooks_dir.rglob("*")
        if _is_third_party_hook(path)
    )


# Last distributed by 9f680cac, before the switch to agent-hook.
RETIRED_SCRIPTS = frozenset(
    {
        "block-prohibited-commands.py",
        "block-prohibited-commands.sh",
        "block-prohibited-files.sh",
        "block-secrets.sh",
        "format-after-edit.sh",
        "guard-codex.sh",
        "rtk-hook-claude.py",
        "rtk-hook-claude.sh",
        "rtk-hook-codex.py",
        "rtk-hook-codex.sh",
    }
)


def _with_scripts(dotfiles_dir: Path, agents: list[AgentTarget]) -> list[AgentTarget]:
    scripts = frozenset(
        item.relative_path.removeprefix("hooks/")
        for item in _get_additional_sources(dotfiles_dir)
        if item.relative_path.startswith("hooks/") and not item.is_directory
    )
    return [replace(agent, distributed_scripts=scripts) for agent in agents]


def hook_scripts(agent: AgentTarget) -> list[Path]:
    folder = agent.directory / "hooks"
    if agent.own_link is not None or not folder.is_dir():
        return []
    return sorted(
        path
        for path in folder.iterdir()
        if path.name in RETIRED_SCRIPTS | agent.distributed_scripts
        and _wants_hook(agent, f"hooks/{path.name}")
        and path.is_file()
        and not _is_third_party_hook(path)
    )


def registered_hooks(agent: AgentTarget, registration: dict) -> Registered:
    """What a home has of agent-hook and of the scripts, by sync's ownership
    rules."""
    third_party = _third_party_hooks(agent)
    codex = agent.receives_codex_hooks
    events = registration.get("hooks", {})
    return Registered(
        {
            event: ours
            for event, groups in events.items()
            if (ours := [g for g in groups if _is_agent_hook_group(g, codex=codex)])
        },
        {
            event: scripts
            for event, groups in events.items()
            if (
                scripts := [
                    g for g in groups if _is_script_group(g, agent, third_party)
                ]
            )
        },
        bool(hook_scripts(agent)),
    )


def hook_home(
    dotfiles_dir: Path, agent: AgentTarget, roots: hook_wiring.Roots, system: str
) -> hook_sync.HookHome:
    """Read fragments and ownership once per fresh home plan, under the lock."""

    def read_rules() -> hook_sync.HomeRules:
        validate_hook_layers(dotfiles_dir, [agent], system)
        shared = _compose_settings_fragments(dotfiles_dir, agent, system)
        third_party = _third_party_hooks(agent)

        def owned(block: dict) -> bool:
            if (
                not isinstance(block, dict)
                or not isinstance(block.get("hooks"), list)
                or not all(isinstance(h, dict) for h in block["hooks"])
            ):
                return False
            # Sync's own rule, as doctor reads it: a block that runs any
            # home's stable link is sync's, and gives way to this home's.
            return _is_managed_hook_block(block, agent, third_party=third_party)

        def managed_from(settings: dict) -> dict:
            return {
                event: kept
                for event, blocks in settings.get("hooks", {}).items()
                if (kept := [block for block in blocks if owned(block)])
            }

        def hook_merge(settings: dict, desired: dict) -> dict:
            managed = {
                event: {i for i, b in enumerate(blocks) if owned(b)}
                for event, blocks in settings.get("hooks", {}).items()
            }
            return merge_hook_values(
                settings,
                desired.get("hooks", {}),
                managed,
                keep_scripts=agent.own_link is not None,
            )[0]

        def shared_merge(settings: dict, state: dict) -> tuple[dict, dict]:
            if shared is None:
                return deepcopy(settings), deepcopy(state)
            if agent.own_link is not None:
                return with_guards(settings, shared), state
            merged, next_state, _, _ = merge_settings_values(settings, shared, state)
            return merged, next_state

        def wired_from(settings: dict) -> bool:
            return any(
                _runs_agent_hook_release(h, codex=False)
                for blocks in managed_from(settings).values()
                for block in blocks
                for h in block["hooks"]
            )

        def retired_from(settings: dict) -> bool:
            if agent.own_link is not None:
                return False
            return any(
                isinstance(block, dict) and _is_retired_hook_block(block)
                for blocks in settings.get("hooks", {}).values()
                for block in blocks
            )

        return hook_sync.HomeRules(
            hook_merge, shared_merge, managed_from, wired_from, retired_from
        )

    return hook_sync.HookHome(
        agent.key, agent.directory, read_rules, partial(registered_hooks, agent)
    )


def check_codex_shells(system: str, env: Mapping[str, str]) -> tuple[bool, str]:
    """Do both of Codex's shells run agent-hook's sh launcher cleanly? (and,
    when not, why). It runs the shells, so a home asks once."""
    reason = codex_shells.unready_reason(
        codex_shells.gather_shells(system.lower(), env)
    )
    return not reason, reason


def codex_classes(
    agent: AgentTarget, third_party: frozenset[str]
) -> codex_plan.Classes:
    """How sync's ownership rule reads a Codex group (agent_hook_codex_plan):
    agent-hook's, the scripts', or rtk's retired one."""
    return codex_plan.Classes(
        is_script=lambda group: _is_script_group(group, agent, third_party),
        is_binary=lambda group: _is_agent_hook_group(group, codex=True),
        is_retired=lambda group: (
            isinstance(group, dict) and _is_retired_hook_block(group)
        ),
    )


def codex_home(
    dotfiles_dir: Path,
    agent: AgentTarget,
    roots: hook_wiring.Roots,
    system: str,
    env: Mapping[str, str] | None = None,
) -> hook_sync.HookHome:
    """The Codex home (PR 3d.2): F and the ownership classes, read once per
    fresh plan under the lock, and the shells' check, run once per home (a
    session builds its homes anew)."""
    shells: list[tuple[bool, str]] = []

    def read_rules() -> hook_sync.CodexRules:
        if not shells:
            shells.append(
                check_codex_shells(system, os.environ if env is None else env)
            )
        ok, reason = shells[0]
        return hook_sync.CodexRules(
            codex_classes(agent, _third_party_hooks(agent)), ok, reason
        )

    return hook_sync.HookHome(
        agent.key,
        agent.directory,
        read_rules,
        partial(registered_hooks, agent),
        harness="codex",
        registration="hooks.json",
        state_file=None,
    )


def session_home(
    dotfiles_dir: Path,
    agent: AgentTarget,
    roots: hook_wiring.Roots,
    system: str,
    env: Mapping[str, str] | None = None,
) -> hook_sync.HookHome:
    """The home sync wires for this agent: a Claude home, or the Codex one."""
    if agent.receives_codex_hooks:
        return codex_home(dotfiles_dir, agent, roots, system, env)
    return hook_home(dotfiles_dir, agent, roots, system)


def homesync_home(dotfiles_dir: Path, agent: AgentTarget, system: str) -> homesync.Home:
    """The same home for homesync: F, the hook files that are not ours, and what
    it has registered."""
    return homesync.Home(
        agent.key,
        agent.directory,
        "codex" if agent.receives_codex_hooks else "claude",
        tuple(sorted(_third_party_hooks(agent))),
        partial(_read_registered, agent),
    )


def homesync_machine(
    env: Mapping[str, str], agents: list[AgentTarget], programs: homesync.Programs
) -> homesync.Machine:
    roots = hook_wiring.Roots.from_env(env)
    retirement = partial(script_retirement, roots, agents)
    return homesync.Machine(roots, env, retirement, programs)


@dataclass(frozen=True)
class HomesyncCommands:
    """The hook commands (agent_hook_sync.run_command) through homesync."""

    machine: homesync.Machine
    home: Callable[[AgentTarget], homesync.Home]
    agents: list[AgentTarget]

    def open_session(
        self, operation: str, keys: Sequence[str]
    ) -> AbstractContextManager[hook_sync.HookSession]:
        homes = [self.home(agent) for agent in self.agents if agent.key in keys]
        return homesync.open_session(operation, homes, self.machine)

    def collect_releases(self, *, delete: bool) -> None:
        registrations = [_registration_path(agent) for agent in self.agents]
        homesync.collect_releases(self.machine, registrations, delete=delete)


def _registration_path(agent: AgentTarget) -> Path:
    return agent.directory / (
        "hooks.json" if agent.receives_codex_hooks else "settings.json"
    )


def _read_registered(agent: AgentTarget) -> Registered:
    path = _registration_path(agent)
    value = settings_value(path.read_bytes() if path.exists() else None)
    hook_sync.check_shapes(value, {}, registration=path.name)
    return registered_hooks(agent, value)


def script_retirement(
    roots: hook_wiring.Roots, agents: list[AgentTarget]
) -> ScriptRetirement:
    """What one run decides of its homes' scripts (agent_hook_retirement)."""
    homes = {agent.key: agent for agent in agents}
    return ScriptRetirement(
        roots,
        lambda key: _read_registered(homes[key]),
        list_processes,
        partial(_ask_codex, agents),
    )


def _wired(agents: list[AgentTarget]) -> list[AgentTarget]:
    """The agents sync wires to agent-hook: the Claude homes and Codex."""
    return [a for a in agents if a.receives_hooks or a.receives_codex_hooks]


def hook_configuration(
    dotfiles_dir: Path | None = None,
    *,
    env: Mapping[str, str] | None = None,
    source: hook_sync.ReleaseSource | None = None,
    all_agents: list[AgentTarget] | None = None,
    system: str | None = None,
    programs: homesync.Programs = homesync.GO_PROGRAMS,
) -> hook_sync.HookConfiguration:
    """Connect the hook commands to the same targets, aliases, and value merges."""
    checkout = DOTFILES_DIR if dotfiles_dir is None else dotfiles_dir
    env = dict(os.environ if env is None else env)
    agents = AGENTS if all_agents is None else all_agents
    os_name = system or platform.system()
    roots = hook_wiring.Roots.from_env(env)

    def codex_steps() -> None:
        for agent in agents:
            if agent.receives_codex_hooks:
                _run_codex_steps(agent)

    def registrations() -> tuple[Path, ...]:
        home = Path(env.get("HOME", ""))
        if not home.is_absolute():
            raise ValueError("gc needs an absolute HOME to check account settings")
        paths = [_registration_path(agent) for agent in _wired(agents)]
        for settings in agent_homes.account_settings(home):
            # Undo renames the backup over settings. Read the source first so
            # a rename between the two reads cannot hide the restored release.
            for path in (settings.with_name("settings.json.before-guards"), settings):
                if path.is_symlink() or (path.exists() and not path.is_file()):
                    raise ValueError(f"gc cannot check {path}: expected a regular file")
                paths.append(path)
        return tuple(paths)

    through_homesync = HomesyncCommands(
        homesync_machine(env, _wired(agents), programs),
        lambda agent: homesync_home(checkout, agent, os_name),
        _wired(agents),
    )
    return hook_sync.HookConfiguration(
        roots=roots,
        homes=tuple(
            session_home(checkout, agent, roots, os_name, env)
            for agent in _wired(agents)
        ),
        registrations=registrations,
        source=hook_sync.GoReleaseSource(env) if source is None else source,
        resolve=_resolve_targets,
        validate=lambda keys: validate_hook_layers(
            checkout, [agent for agent in agents if agent.key in keys], os_name
        ),
        system=os_name,
        retirement=lambda: script_retirement(roots, _wired(agents)),
        codex_steps=codex_steps,
        homesync=through_homesync if os_name == "Windows" else None,
    )


def _compose_settings_fragments(
    dotfiles_dir: Path, agent: AgentTarget, system: str | None = None
) -> dict | None:
    """Compose the settings fragment layers into one effective desired state.

    Layers, later wins (see repo CLAUDE.md and ADR 0037):
      1. ``.claude/settings.shared.json``            all OS / all profiles
      2. ``.claude/settings.shared.<os>.json``       running OS (macos/linux/windows)
      3. ``.claude/settings.profiles/<key>.json``    per profile (AgentTarget.key)
      4. ``<agent_home>/settings.sync-local.json``   machine-local, untracked

    ``env`` composes key-wise; ``settings`` composes key-wise with a one-level
    deep-merge when both sides are dicts (so shared can own ``permissions.deny``
    while a profile owns ``permissions.defaultMode``). Missing layer files are
    empty layers. ``retired`` (migration id -> {key: [values]}) composes per id,
    key-wise. ``system`` (a ``platform.system()`` value) is injectable for
    tests. Returns the composed ``{"env": ..., "settings": ..., "retired": ...}``
    dict, or None when no fragment layer exists (merge is then a no-op).
    """
    layer_paths = _settings_layer_paths(
        dotfiles_dir, agent, system or platform.system()
    )
    layers = [
        json.loads(path.read_text(encoding="utf-8"))
        for path in layer_paths
        if path is not None and path.exists()
    ]
    if not layers:
        return None

    composed: dict = {}
    for layer in layers:
        if "env" in layer:
            composed.setdefault("env", {}).update(layer["env"])
        for key, value in layer.get("settings", {}).items():
            settings = composed.setdefault("settings", {})
            if isinstance(value, dict) and isinstance(settings.get(key), dict):
                settings[key] = {**settings[key], **value}
            else:
                settings[key] = value
        for migration, keys in layer.get("retired", {}).items():
            composed.setdefault("retired", {}).setdefault(migration, {}).update(keys)
    return composed


def _write_settings(path: Path, data: dict) -> None:
    _put_text(path, json.dumps(data, indent=2, ensure_ascii=False) + "\n")


def _retire_settings(fragment: dict, target: dict, applied: set[str]) -> list[str]:
    """Delete retired keys still holding a value the fragments wrote; return the
    migrations evaluated now. A migration runs once per home, and a key the
    composed settings still set is theirs, not retired."""
    evaluated = sorted(set(fragment.get("retired", {})) - applied)
    for migration in evaluated:
        for key, values in fragment["retired"][migration].items():
            if (
                key not in fragment.get("settings", {})
                and key in target
                and target[key] in values
            ):
                del target[key]
    return evaluated


def merge_settings_values(
    target: dict, fragment: dict, state: dict
) -> tuple[dict, dict, bool, bool]:
    """Compute shared settings and retirement state without reading or writing."""
    target, fragment, state = deepcopy((target, fragment, state))
    before = json.dumps(target, sort_keys=True, ensure_ascii=False)
    if "env" in fragment:
        target["env"] = fragment["env"]
    for key, value in fragment.get("settings", {}).items():
        target[key] = value
    applied = set(state.get("retired", []))
    evaluated = _retire_settings(fragment, target, applied)
    if evaluated:
        state["retired"] = sorted(applied | set(evaluated))
    changed = json.dumps(target, sort_keys=True, ensure_ascii=False) != before
    return target, state, changed, bool(evaluated)


def _merge_settings_fragment(
    dotfiles_dir: Path,
    agent: AgentTarget,
    dry_run: bool = False,
    system: str | None = None,
) -> bool:
    """Merge the composed settings fragments into the agent's settings.json.

    The composed ``env`` block is owned wholesale (the
    target's env is replaced, so keys dropped from the fragments are removed) --
    machine-local env therefore belongs in the agent home's
    ``settings.sync-local.json`` layer (composed last; sync never edits it).
    The composed ``settings`` object holds curated top-level keys that are
    upserted (add/update only); every other target key (enabledPlugins, hooks,
    statusLine, ...) is preserved untouched. A key the fragments stop writing
    is removed only through ``retired`` (see _retire_settings); the evaluated
    migrations are recorded in the home's settings.sync-state.json BEFORE
    settings.json is written, so a failure in between leaves the old value
    rather than a later retry over a value the user set again. Idempotent;
    dry_run=True writes nothing. Returns True if settings.json would change.
    """
    fragment = _compose_settings_fragments(dotfiles_dir, agent, system=system)
    if fragment is None:
        return False
    target_path = agent.directory / "settings.json"
    target = (
        json.loads(target_path.read_text(encoding="utf-8"))
        if target_path.exists()
        else {}
    )

    state_path = agent.directory / SETTINGS_STATE_FILE
    state = (
        json.loads(state_path.read_text(encoding="utf-8"))
        if state_path.exists()
        else {}
    )
    target, state, changed, state_changed = merge_settings_values(
        target, fragment, state
    )

    if dry_run:
        return changed
    if state_changed:
        _write_settings(state_path, state)
    if changed:
        _write_settings(target_path, target)
    return changed


def _plan_item(item: _SyncItem, agent: AgentTarget) -> _SyncAction:
    """Compare one item with the home's copy of it."""
    target = agent.directory / item.relative_path
    if item.render:
        text = _render_for_agent(item.source.read_text(encoding="utf-8"), agent)
        same = target.exists() and target.read_text(encoding="utf-8") == text
    else:
        same = _has_all(item.source, target)
    status: Literal["new", "changed", "synced"] = (
        "synced" if same else "changed" if target.exists() else "new"
    )
    return _SyncAction(
        source=item.source,
        target=target,
        relative_path=item.relative_path,
        is_directory=item.is_directory,
        status=status,
        render=item.render,
    )


def _retirement(
    hook_session: hook_sync.HookSession | None, agent: AgentTarget
) -> ScriptRetirement | None:
    """What this run decides of the agent's scripts; None when it does not."""
    if hook_session is None or agent.key not in hook_session.plans:
        return None
    return hook_session.retirement


def _forward(
    item: _SyncItem, root: Path, agent: AgentTarget, changes: _Comparison
) -> _SyncAction | None:
    top = item.relative_path
    home = agent.directory
    blocked = changes.blocked(home)
    if top in blocked:
        return None
    if (
        not item.is_directory
        or top.split("/")[0] not in SYNC_DIRECTORIES
        or item.source.parent == root
    ):
        return _plan_item(item, agent)
    target = home / top
    sources = {p.relative_to(root).as_posix(): p for p in _files_in(root / top)}
    sources.update({n: h / n for n, h in changes.imports.items() if _top(n) == top})
    copies = {
        name: source
        for name, source in sources.items()
        if name not in blocked
        and (not (home / name).exists() or _digest(source) != _digest(home / name))
    }
    if not copies and not target.exists() and any(_top(n) == top for n in blocked):
        return None
    return _SyncAction(
        item.source,
        target,
        top,
        True,
        "new" if not target.exists() else "changed" if copies else "synced",
        files=copies,
    )


def _plan_removals(
    plan: _SyncPlan,
    candidates: list[_DeleteAction],
    changes: _Comparison,
    override: bool,
) -> None:
    home = plan.agent.directory
    blocked = changes.blocked(home) | changes.imports.keys()
    removed = changes.removed.get(home, set())
    for item in candidates:
        name = item.relative_path
        if name in blocked:
            continue
        if item.is_directory and (
            item.reason == "removed"
            or any(n.startswith(name + "/") for n in blocked | removed)
        ):
            paths = _files_in(item.target)
            names = {path.relative_to(home).as_posix() for path in paths}
            if names & blocked or (not override and names - removed):
                _plan_removals(
                    plan,
                    [
                        _DeleteAction(home / n, n, False, "orphan")
                        for n in sorted(names)
                    ],
                    changes,
                    override,
                )
                continue
            if names and names <= removed:
                plan.deletions.append(item)
                continue
        if (
            name in removed
            or override
            or (item.reason == "removed" and item.is_directory)
        ):
            plan.deletions.append(item)
        else:
            plan.kept.append(item)


def _plan_agents(
    dotfiles_dir: Path,
    agents: list[AgentTarget],
    manifest: _SyncManifest,
    hook_session: hook_sync.HookSession | None,
    *,
    override: bool,
    imports: Mapping[str, _SyncItem],
    changes: _Comparison,
) -> list[_SyncPlan]:
    """What to copy into each agent's home, and what to delete there. Only an
    override deletes what the home alone has. `imports` is what dotfiles will
    hold after an import that a preview does not make, by relative path."""
    current = {
        item.relative_path: item for item in _get_additional_sources(dotfiles_dir)
    }
    additional = list({**current, **imports}.values())
    plans = []
    for agent in agents:
        retirement = _retirement(hook_session, agent)
        placed = [
            item
            for item in additional
            if not item.relative_path.startswith("hooks/")
            or retirement is None
            or retirement.places_scripts(agent.key)
        ]
        items = _items_for(dotfiles_dir, agent, placed)
        plan = _SyncPlan(
            agent,
            [
                action
                for item in items
                if (action := _forward(item, dotfiles_dir, agent, changes))
            ],
        )
        candidates = [
            *_build_deletion_plan(dotfiles_dir, agent, manifest),
            *_detect_target_only_items(dotfiles_dir, agent, manifest),
            *_home_only_in_folders(
                agent,
                [current[i.relative_path] for i in items if i.relative_path in current],
            ),
        ]
        _plan_removals(plan, candidates, changes, override)
        if agent.own_link is None:
            plan.deletions.extend(_detect_managed_dir_orphans(agent, additional))
        plans.append(plan)
    return plans


def _items_for(
    dotfiles_dir: Path, agent: AgentTarget, additional_sources: list[_SyncItem]
) -> list[_SyncItem]:
    """What dotfiles gives to an agent's home."""
    items: list[_SyncItem] = []

    # Base + overlay (skip for agents without a main_file, e.g. .agents global).
    if agent.main_file is not None:
        # claude-family: main_file <- overlay; base written alongside.
        # codex/gemini: main_file <- base directly.
        main = OVERLAY_FILE if agent.overlay_main else BASE_FILE
        items.append(_SyncItem(dotfiles_dir / main, agent.main_file, False, True))
        if agent.overlay_main and agent.base_secondary is not None:
            base = dotfiles_dir / BASE_FILE
            items.append(_SyncItem(base, agent.base_secondary, False, True))

    # Additional sources (filtered by agent's sync_directories if customized)
    for item in additional_sources:
        # Skip items outside this agent's custom sync directories
        if agent.own_link is not None:
            if item.is_directory or not _is_spoke(item.relative_path):
                continue
        elif agent.sync_directories is not None:
            item_dir = item.relative_path.split("/")[0]
            if item_dir not in agent.sync_directories:
                continue
        # hooks/ goes to claude-family agents and Codex only (see _wants_hook).
        if not _wants_hook(agent, item.relative_path):
            continue
        # Spokes (docs/agents/*.md) are rendered like the base/overlay.
        spoke = not item.is_directory and _is_spoke(item.relative_path)
        items.append(replace(item, render=spoke))

    return items


# --- What a run may touch ---

FILE, FOLDER, NOTHING = "a file", "a folder", "nothing"


def _kind(path: Path) -> str:
    """What is proven to be at a path; any other text says why sync has to stop."""
    try:
        mode = path.lstat().st_mode
    except FileNotFoundError:
        return NOTHING
    except OSError as exc:
        return f"unknown ({exc.strerror})"
    if path.is_junction():
        return "a junction"
    if stat.S_ISREG(mode):
        return FILE if os.access(path, os.R_OK) else "a file that cannot be read"
    if stat.S_ISDIR(mode):
        usable = os.access(path, os.R_OK | os.W_OK | os.X_OK)
        return FOLDER if usable else "a folder that cannot be read and written"
    return "a symlink" if stat.S_ISLNK(mode) else "a special file"


def _unlike(kind: str, needed: str) -> str:
    """Why a place is not plain; empty when it is, or when nothing is there."""
    if kind in (needed, NOTHING):
        return ""
    return f"{kind} where sync needs {needed}" if kind in (FILE, FOLDER) else kind


def _way_down(root: Path, folder: Path) -> dict[Path, str]:
    """The first folder below a root, down to this one, that is not plain."""
    way = [place for place in (folder, *folder.parents) if root in place.parents]
    for place in reversed(way):
        if reason := _unlike(_kind(place), FOLDER):
            return {place: reason}
    return {}


def _not_plain(root: Path, path: Path, like: Path | None = None) -> dict[Path, str]:
    """All that is not plain, with the reason: on the way from a root down to a
    path, the path itself, and everything in it. `like` is what dotfiles gives
    there, and tells which kind it has to be."""
    if blocked := _way_down(root, path.parent):
        return blocked
    kind = _kind(path)
    needed = kind if kind in (FILE, FOLDER) else ""
    if like is not None and like.exists():
        needed = FOLDER if like.is_dir() else FILE
    if reason := _unlike(kind, needed):
        return {path: reason}
    found: dict[Path, str] = {}
    if kind == FOLDER:
        for child in path.iterdir():
            found |= _not_plain(path, child, like and like / child.name)
    return found


def _files_in(place: Path) -> list[Path]:
    """The file at a place, or all in the folder there; the place is plain."""
    if place.is_dir():
        return [path for child in _children(place) for path in _files_in(child)]
    return [place] if place.is_file() else []


def _not_writable(place: Path) -> dict[Path, str]:
    """The files at a place that a run could not write over."""
    return {
        path: "a file that cannot be written"
        for path in _files_in(place)
        if not os.access(path, os.W_OK)
    }


# What changed since the last commit, and every file that git tracks
GIT_STATE = ("status", "--porcelain", "-z", "--untracked-files=no")
GIT_FILES = ("ls-files", "-v", "-z")


def _not_in_git(dotfiles_dir: Path, place: Path) -> str:
    """What git could not give back of a place in dotfiles, or that it does not
    say; empty only when it has all that is there. A file that is not in its
    list is untracked, ignored, or in a submodule, and a mark other than H says
    that git was told to overlook changes (assume-unchanged, skip-worktree)."""
    # A hook sets GIT_DIR and others, for a repository that may be another one
    env = {k: v for k, v in os.environ.items() if not k.startswith("GIT_")}
    git = ["git", "--no-optional-locks", "--literal-pathspecs"]
    there = [path.relative_to(dotfiles_dir).as_posix() for path in _files_in(place)]
    # Some files at a time: only the start of a long answer is kept
    questions = [[*GIT_STATE, "--", place.relative_to(dotfiles_dir).as_posix()]]
    questions += [[*GIT_FILES, "--", *some] for some in batched(there, 100)]
    answers = []
    for question in questions:
        answer = release_tools.run(
            [*git, *question], timeout=60, cwd=dotfiles_dir, env=env
        )
        if not answer.ok:
            return f"no answer: {answer.reason or answer.stderr.strip()}"
        if answer.stdout_bytes > release_tools.OUTPUT_LIMIT:
            return "its answer is too long to read whole"
        answers.append([entry for entry in answer.stdout.split("\0") if entry])
    state, *lists = answers
    watched = {entry for some in lists for entry in some}
    return ", ".join([*state, *(x for x in there if f"H {x}" not in watched)])


def _is_child_name(name: object) -> bool:
    """Whether an entry of the manifest, or a part of a path in a home, names
    one thing right in a folder, on every OS. Sync gives no hidden one."""
    return (
        isinstance(name, str)
        and name[:1] not in ("", ".")
        and PureWindowsPath(name).name == name
    )


def _dotfiles_not_plain(dotfiles_dir: Path, agents: list[AgentTarget]) -> dict:
    """All that is not plain of what dotfiles gives or takes: behind a link is
    the content of a file outside, which would reach every home."""
    if reason := _unlike(_kind(dotfiles_dir.resolve()), FOLDER):
        return {dotfiles_dir: reason}
    base, manifest_file = dotfiles_dir / BASE_FILE, dotfiles_dir / MANIFEST_FILE
    if found := _not_plain(dotfiles_dir, manifest_file, base):
        return found
    found = _not_writable(manifest_file)
    items = _load_manifest(dotfiles_dir).items
    names = [name for folder in items.values() for name in folder]
    if wrong := [repr(name) for name in names if not _is_child_name(name)]:
        found[manifest_file] = f"it names {', '.join(wrong)}, which no folder can hold"
    for folder in (dotfiles_dir / name for name in SYNC_DIRECTORIES):
        if blocked := _way_down(dotfiles_dir, folder) or _not_plain(
            dotfiles_dir, folder
        ):
            found |= blocked
            continue
        for work in folder.glob(f"{IMPORT_WORK}*"):
            if work.is_dir() and (work / "old").is_dir():
                for saved in (work / "old").iterdir():
                    target = folder / saved.name
                    if target.exists():
                        found[saved] = (
                            f"unfinished cleanup; check {target} before discarding the partial backup"
                        )
                    else:
                        found[saved] = (
                            f"unfinished import; restore it to {target} before syncing"
                        )
    layers = [
        path
        for agent in agents
        for path in _settings_layer_paths(dotfiles_dir, agent, platform.system())
        if dotfiles_dir in path.parents
    ]
    sources = [base, dotfiles_dir / OVERLAY_FILE, *dotfiles_dir.glob("ROOT_AGENTS_*")]
    for source in [*sources, *layers]:
        found |= _not_plain(dotfiles_dir, source)
    for source in dotfiles_dir.glob("ROOT_AGENTS_*"):
        place = _convert_path(source.name)
        if not all(_is_child_name(part) for part in place.split("/")):
            found[source] = f"its name leads to {place!r}, which is no place in a home"
    return found


def _destinations(items: list[_SyncItem]) -> list[tuple[str, Path]]:
    names = []
    for item in items:
        names.append((item.relative_path, item.source))
        if item.is_directory:
            names.extend(
                (
                    f"{item.relative_path}/{path.relative_to(item.source).as_posix()}",
                    path,
                )
                for path in item.source.rglob("*")
            )
    return names


def _canonical_name(name: str) -> str:
    """Canonical caseless matching, without changing the name used on disk."""
    decomposed = unicodedata.normalize("NFD", name)
    return unicodedata.normalize("NFD", decomposed.casefold())


def _name_conflicts(
    distributed: list[tuple[str, Path]], local: list[tuple[str, Path]]
) -> dict[Path, str]:
    conflicts: dict[Path, str] = {}
    # Decomposition can reorder combining marks before case folding.
    # Keep the original comparison as well.
    for key in (str.casefold, _canonical_name):
        seen: dict[str, tuple[str, Path]] = {}
        for name, path in distributed:
            previous, source = seen.setdefault(key(name), (name, path))
            if previous != name or source != path:
                conflicts[path] = f"also distributed by {source} to {previous}"
        for name, path in local:
            previous, source = seen.setdefault(key(name), (name, path))
            if previous != name:
                conflicts[path] = (
                    f"{name} differs only in case or Unicode normalization "
                    f"from {previous} at {source}"
                )
    return conflicts


def _places_not_plain(
    dotfiles_dir: Path, agents: list[AgentTarget], *, override: bool, import_only: bool
) -> dict[Path, str]:
    """All that is not plain where a run would import from, write or delete.
    What a home has beside those places is its own, and is not looked at. The
    home itself may be reached through a link."""
    if found := _dotfiles_not_plain(dotfiles_dir, agents):
        return found  # what the homes need is not known then
    manifest = _load_manifest(dotfiles_dir)
    given = _get_additional_sources(dotfiles_dir)
    sources = {item.relative_path: item.source for item in given}
    homes = []
    for agent in agents:
        home = agent.directory
        try:
            resolved = home.resolve()
            if agent.own_link is None and resolved.is_relative_to(
                (Path.home() / agent_homes.ACCOUNTS).resolve()
            ):
                found[home] = "select the account explicitly"
                continue
            kind = _kind(home.resolve(strict=True))
        except (OSError, RuntimeError):
            kind = _kind(home)  # nothing, or a link that leads nowhere
        if reason := _unlike(kind, FOLDER):
            found[home] = reason
            continue
        homes.append(agent)
        synced = agent.get_sync_directories()
        history: dict[str, str] = {}
        if synced:
            path = home / FILE_HISTORY
            if blocked := _not_plain(home, path, dotfiles_dir / BASE_FILE):
                found |= blocked
            else:
                try:
                    history = _previous(home)
                except ValueError as exc:
                    found[path] = str(exc)
        others = [] if import_only else ["docs/agents"]
        if not import_only and _wired([agent]) and agent.own_link is None:
            others.append("hooks")
        for folder in [*synced, *others]:
            if blocked := _way_down(home, home / folder):
                found |= blocked
                continue
            # What sync gave once, and all that it imports or deletes
            names = set(manifest.items.get(folder, [])) if folder in synced else set()
            names.update(
                name.split("/")[1] for name in history if name.startswith(folder + "/")
            )
            imported = import_only or agent.is_import_source
            if (home / folder).exists() and (folder in others or imported or override):
                names |= {child.name for child in (home / folder).iterdir()}
            for name in names:
                path = home / folder / name
                if name.startswith(".") or (
                    folder == "hooks" and _is_third_party_hook(path)
                ):
                    continue
                found |= _not_plain(home, path, sources.get(f"{folder}/{name}"))
        if import_only:
            continue
        found |= _items_not_plain(dotfiles_dir, agent, given)
        for path in _merged_files(agent):
            found |= _not_plain(home, path, dotfiles_dir / BASE_FILE)
            if _kind(path) == FILE:
                found |= _not_writable(path)
        if agent.receives_hooks and agent.own_link is None:
            local = home / MACHINE_LOCAL_SETTINGS
            found |= _not_plain(home, local, dotfiles_dir / BASE_FILE)
    if not found and not import_only:
        for agent in homes:
            if agent.own_link is not None:
                found |= _account_conflicts(dotfiles_dir, agent, given)
    if found:
        return found
    # What the import brings is known only when all of it is plain
    importing = [agent for agent in homes if import_only or agent.is_import_source]
    manifest_names = [
        (f"{folder}/{name}", dotfiles_dir / MANIFEST_FILE)
        for folder in SYNC_DIRECTORIES
        for name in manifest.items.get(folder, [])
    ]
    for agent in homes:
        if agent.get_sync_directories():
            manifest_names.extend(
                (name, agent.directory / FILE_HISTORY)
                for name in _previous(agent.directory)
            )
    names = manifest_names.copy()
    for agent in importing:
        names.extend(
            _destinations(
                _get_directory_items(agent.directory, agent.get_sync_directories())
            )
        )
    if conflicts := _name_conflicts(_destinations(given), names):
        return conflicts
    possible = [
        item
        for agent in importing
        if agent.get_sync_directories()
        for item in _get_directory_items(agent.directory, agent.get_sync_directories())
    ]
    distributed = list(dict(_destinations([*given, *possible])).items())
    for name, source in distributed:
        if name.split("/")[0] in SYNC_DIRECTORIES and any(
            PureWindowsPath(part).name != part for part in name.split("/")
        ):
            found[source] = "the name cannot be recorded in sync history"
    for agent in homes:
        found |= _items_not_plain(dotfiles_dir, agent, possible)
        if agent not in importing and agent.get_sync_directories():
            targets = _get_directory_items(
                agent.directory, agent.get_sync_directories()
            )
            found |= _name_conflicts(distributed, _destinations(targets))
    if found:
        return found
    changes = _compare_homes(dotfiles_dir, homes, manifest, import_only=import_only)
    brought = _brought(_plan_imports(dotfiles_dir, importing, changes))
    after = [
        item
        for item in given
        if item.source.parent == dotfiles_dir or item.relative_path not in brought
    ] + list(brought.values())
    for agent in homes:
        items = _items_for(dotfiles_dir, agent, after)
        receiving = []
        if not import_only and not agent.is_import_source:
            targets = _get_directory_items(
                agent.directory, agent.get_sync_directories()
            )
            receiving = [*manifest_names, *_destinations(targets)]
        found |= _name_conflicts(_destinations(items), receiving)
    for place in (dotfiles_dir / name for name in brought):
        if place.exists() and (lost := _not_in_git(dotfiles_dir, place)):
            found[place] = f"an import replaces it, and git cannot restore: {lost}"
    for agent in [] if import_only else homes:
        found |= _items_not_plain(dotfiles_dir, agent, list(brought.values()))
    return found


def _registered_account(agent: AgentTarget) -> bool:
    return any(
        handler["command"] == str(agent.own_link)
        for groups in _read_registered(agent).groups.values()
        for group in groups
        for handler in group["hooks"]
    )


INSTRUCTIONS = ".sync-instructions.json"


def _given_instructions(home: Path) -> dict[str, str]:
    path = home / INSTRUCTIONS
    if not os.path.lexists(path):
        return {}
    if _kind(path) != FILE:
        raise ValueError(f"{path}: expected a regular file")
    given = json.loads(path.read_bytes())
    if not isinstance(given, dict) or not all(
        isinstance(value, str) and re.fullmatch("[a-f0-9]{64}", value)
        for value in given.values()
    ):
        raise ValueError(f"{path}: invalid instruction history")
    return given


def _give_instruction(home: Path, action: _SyncAction, text: str) -> None:
    previous = _given_instructions(home)
    if action.target.exists() and previous.get(action.relative_path) != _digest(
        action.target
    ):
        raise ValueError(f"{action.target}: edited since the last sync")
    _put_text(action.target, text)
    previous[action.relative_path] = hashlib.sha256(text.encode()).hexdigest()
    _put_text(
        home / INSTRUCTIONS, json.dumps(previous, indent=2, sort_keys=True) + "\n"
    )


def _account_conflicts(
    root: Path, agent: AgentTarget, given: list[_SyncItem]
) -> dict[Path, str]:
    home = agent.directory
    try:
        agent_homes.account(Path.home(), agent.key)
        registered = _registered_account(agent)
        previous = _given_instructions(home)
    except (OSError, ValueError) as error:
        return {home: str(error)}
    found = {}
    for item in _items_for(root, agent, given):
        path = home / item.relative_path
        if path.exists() and previous.get(item.relative_path) != _digest(path):
            found[path] = "already belongs to the account"
    backup = home / "settings.json.before-guards"
    if os.path.lexists(backup) and (
        _kind(backup) != FILE
        or not registered
        and not _can_resume_account(agent, backup)
    ):
        found[backup] = "already belongs to the account"
    return found


def _can_resume_account(agent: AgentTarget, backup: Path) -> bool:
    path = hook_wiring.Roots.from_env(os.environ).journal(agent.key)
    if _kind(path) != FILE:
        return False
    journal = hook_wiring.read_journal(hook_wiring.RealDisk(), path)
    return (
        journal.file.path == _registration_path(agent)
        and journal.file.old == backup.read_bytes()
    )


def _undo_registration(
    session: hook_sync.SyncSession, agent: AgentTarget, saved: bool
) -> None:
    key = agent.key
    if session.disk.exists(session.roots.journal(key)):
        return
    prepared = session.plans[key]
    facts, plan = prepared.facts, prepared.plan
    assert facts is not None
    path = _registration_path(agent)
    new = plan.settings if isinstance(plan.settings, bytes) else facts.settings
    if new is not None:
        link = (
            hook_wiring.LinkChange(
                session.roots.link(key), plan.old_target, plan.new_target
            )
            if plan.new_target
            else None
        )
        hook_wiring.restore_account(
            session.disk, hook_wiring.FileChange(path, facts.settings, new), link
        )
    if saved:
        backup = path.with_name("settings.json.before-guards")
        if _kind(backup) == FILE and backup.read_bytes() == facts.settings:
            backup.unlink()


def _guard_accounts(
    agents: list[AgentTarget], session: hook_sync.HookSession | None, *, preview: bool
) -> None:
    accounts = [agent for agent in agents if agent.own_link is not None]
    for agent in accounts:
        plan = session.plans.get(agent.key) if session is not None else None
        reason = (
            unguarded(plan.action, plan.reason) if plan else "missing registration plan"
        )
        if reason:
            raise hook_sync.SyncStopped(f"{agent.key}: {reason}")
    if preview or not accounts:
        return
    if not isinstance(session, hook_sync.SyncSession):
        raise hook_sync.SyncStopped("accounts require a POSIX registration session")
    with ExitStack() as undo:
        for agent in accounts:
            settings = _registration_path(agent)
            backup = settings.with_name("settings.json.before-guards")
            saved = False
            if settings.exists() and not _registered_account(agent):
                original = settings.read_bytes()
                if backup.exists():
                    if (
                        agent.key not in session.recovered
                        or _kind(backup) != FILE
                        or backup.read_bytes() != original
                    ):
                        raise ValueError(f"{backup}: unrelated backup")
                else:
                    with NamedTemporaryFile(mode="wb", dir=backup.parent) as stream:
                        stream.write(original)
                        stream.flush()
                        hook_wiring.flush(stream.fileno())
                        backup.hardlink_to(stream.name)
                    session.disk.fsync_directory(backup.parent)
                saved = True
            undo.callback(_undo_registration, session, agent, saved)
            result = session.apply_home(agent.key)
            if (
                result.status != "committed"
                or not _registered_account(agent)
                or not (agent.own_link and agent.own_link.is_file())
            ):
                raise hook_sync.SyncStopped(
                    f"{agent.key}: registration failed. {result.message}"
                )
        undo.pop_all()


def _check_account_platform(agents: list[AgentTarget], system: str) -> None:
    if system == "Windows" and any(a.own_link is not None for a in agents):
        print("Account homes are not supported on native Windows.")
        sys.exit(1)


def _items_not_plain(
    dotfiles_dir: Path, agent: AgentTarget, additional: list[_SyncItem]
) -> dict[Path, str]:
    """All that is not plain where these items go in a home."""
    found: dict[Path, str] = {}
    for item in _items_for(dotfiles_dir, agent, additional):
        target = agent.directory / item.relative_path
        found |= _not_plain(agent.directory, target, item.source)
    return found


def _merged_files(agent: AgentTarget) -> list[Path]:
    """The home's own files that sync writes its part into."""
    names = ["settings.json", SETTINGS_STATE_FILE] if agent.receives_hooks else []
    if agent.receives_codex_hooks:
        names.append("hooks.json")
    return [agent.directory / name for name in names]


def _stop_unless_plain(
    dotfiles_dir: Path,
    agents: list[AgentTarget],
    *,
    override: bool = False,
    import_only: bool = False,
) -> None:
    """End a run before it changes anything, unless every place that it touches
    is a plain file or folder of the kind that dotfiles has there.

    So nothing leads a copy or a deletion out of a home, no file behind a link
    reaches dotfiles, which is public, and no home is left half written."""
    _stop_at(
        "Nothing was changed",
        _places_not_plain(
            dotfiles_dir, agents, override=override, import_only=import_only
        ),
    )


def _stop_if_changed(root: Path, place: Path, like: Path | None = None) -> None:
    """Look at a place once more right before it is written or deleted: the run
    may have waited for an answer since its check, and a link that came there
    would lead it out of the home. This narrows the gap between the look and
    the change; it does not close it."""
    _stop_at("Sync stopped halfway: a place changed", _not_plain(root, place, like))


def _stop_at(what: str, found: dict[Path, str]) -> None:
    if found:
        print(f"❌ Error: {what}. Sync touches only plain files and")
        print("   folders of the kind that dotfiles has there, and it stops at:")
        for path in sorted(found):
            print(f"  ⛔ {path}: {found[path]}")
        print("   Put them right (what a link leads to stays) and sync again.")
        sys.exit(1)


def _print_header(text: str) -> None:
    """Print a header."""
    print(f"\n{'=' * 60}")
    print(f"  {text}")
    print(f"{'=' * 60}\n")


def _print_plan(
    plans: list[_SyncPlan],
    dotfiles_dir: Path,
    verbose: bool = False,
    hook_session: hook_sync.HookSession | None = None,
    system: str | None = None,
) -> bool:
    """Print sync plan. Returns True if there are changes to apply."""
    # A recovery, or any Claude home that changes or stops, is a change.
    has_changes = bool(hook_session and hook_session.changed)

    print("📁 Source:", dotfiles_dir)
    print(f"   Base: {BASE_FILE}")

    additional = _get_additional_sources(dotfiles_dir)
    if additional:
        print("   Additional:")
        for item in additional:
            icon = "📁" if item.is_directory else "📄"
            print(f"     {icon} {item.source.name} → {item.relative_path}")

    print("\n" + "-" * 60)

    for plan in plans:
        print(f"\n📋 {plan.agent.name}: {plan.agent.directory}")

        for action in plan.items:
            icon = "📁" if action.is_directory else "📄"

            if action.status == "new":
                print(f"  🆕 {icon} {action.relative_path} [NEW]")
                has_changes = True
            elif action.status == "changed":
                print(f"  📝 {icon} {action.relative_path} [CHANGED]")
                has_changes = True
                if action.files is not None:
                    for name in action.files:
                        if (plan.agent.directory / name).exists():
                            print(f"  📝 📄 {name} [OVERWRITTEN]")
                elif action.is_directory:
                    for path in _written_over(action.source, action.target):
                        name = path.relative_to(plan.agent.directory).as_posix()
                        print(f"  📝 📄 {name} [OVERWRITTEN]")
            elif verbose:
                print(f"  ✅ {icon} {action.relative_path} [SYNCED]")

        if hook_session is not None and plan.agent.key in hook_session.plans:
            planned = hook_session.plans[plan.agent.key]
            print(
                f"  📄 {planned.registration} [agent-hook: {planned.action}]"
                + (f" {planned.reason}" if planned.reason else "")
            )

        if (
            plan.agent.receives_hooks
            and not (hook_session and hook_session.writes_shared_settings)
            and _merge_settings_fragment(
                dotfiles_dir, plan.agent, dry_run=True, system=system
            )
        ):
            print("  📝 📄 settings.json [SHARED MERGE]")
            has_changes = True

        retirement = _retirement(hook_session, plan.agent)
        if retirement is not None and retirement.deletes_scripts(plan.agent.key):
            print("  🗑️  📁 hooks/ [every script → will be removed]")
            has_changes = True

        earlier = _previous(plan.agent.directory) if plan.deletions else {}
        for deletion in plan.deletions:
            icon = "📁" if deletion.is_directory else "📄"
            if (
                deletion.is_directory
                and deletion.relative_path.split("/")[0] in SYNC_DIRECTORIES
            ):
                for path in _files_in(deletion.target):
                    name = path.relative_to(plan.agent.directory).as_posix()
                    if earlier.get(name) != _digest(path):
                        print(f"  🗑️  📄 {name} [personal file → will be removed]")
            if deletion.reason == "orphan":
                print(
                    f"  🗑️  {icon} {deletion.relative_path}"
                    " [TARGET-ONLY → will be removed]"
                )
            else:
                print(f"  🗑️  {icon} {deletion.relative_path} [DELETE]")
            has_changes = True

        for item in plan.kept:
            icon = "📁" if item.is_directory else "📄"
            print(
                f"  📌 {icon} {item.relative_path}"
                " [TARGET-ONLY → kept; sync-agents-override deletes it]"
            )

    return has_changes


def _confirm(prompt: str) -> bool:
    """Ask for confirmation."""
    try:
        response = input(f"{prompt} [y/N] ").strip().lower()
        return response in ("y", "yes")
    except (EOFError, KeyboardInterrupt):
        print()
        return False


# --- Import (target -> dotfiles) ---


@dataclass
class _Comparison:
    imports: dict[str, Path] = field(default_factory=dict)
    conflicts: set[str] = field(default_factory=set)
    kept: dict[Path, set[str]] = field(default_factory=dict)
    removed: dict[Path, set[str]] = field(default_factory=dict)

    def blocked(self, home: Path) -> set[str]:
        return self.conflicts | self.kept.get(home, set())

    def report(self) -> None:
        for home, names in self.kept.items():
            for name in sorted(names - self.conflicts):
                print(f"  📌 📄 {name} [home edit or deletion kept in {home}]")
        for name in sorted(self.conflicts):
            print(f"  ⚠️  📄 {name} [CONFLICT] (skipped in every home)")


@dataclass(frozen=True)
class _Copy:
    home: Path
    previous: str | None
    content: str | None
    imports: bool


def _compare_versions(
    result: _Comparison, name: str, repo: str | None, copies: list[_Copy], retired: bool
) -> None:
    """Compare each side to its own last match, before taking any change."""
    candidates = {}
    for copy in copies:
        old, current = copy.previous, copy.content
        if current == repo:
            continue
        if current == old:
            if repo is None:
                result.removed[copy.home].add(name)
            continue
        if repo != old:
            result.conflicts.add(name)
        elif current is None:
            result.kept[copy.home].add(name)
        elif copy.imports and not retired:
            candidates[current] = copy.home
        elif old is not None:
            result.kept[copy.home].add(name)

    if len(candidates) > 1:
        result.conflicts.add(name)
    if name in result.conflicts or not candidates:
        return
    [(content, home)] = candidates.items()
    for copy in copies:
        if copy.content not in (content, repo, copy.previous) or (
            copy.content is None and copy.previous is not None
        ):
            result.conflicts.add(name)
        elif copy.content == content:
            result.kept[copy.home].discard(name)
    if name not in result.conflicts:
        result.imports[name] = home


def _compare_homes(
    root: Path,
    agents: list[AgentTarget],
    manifest: _SyncManifest,
    *,
    import_only: bool = False,
) -> _Comparison:
    result = _Comparison()
    folders = {a.directory: a.get_sync_directories() for a in agents}
    previous = {home: _previous(home) for home in folders if folders[home]}
    sources = {a.directory for a in agents if a.is_import_source or import_only}
    managed = {item.relative_path for item in _get_directory_items(root)}
    retired = {
        f"{folder}/{name}"
        for folder in SYNC_DIRECTORIES
        for name in manifest.items.get(folder, [])
    } - managed
    retired |= {
        _top(name) for history in previous.values() for name in history
    } - managed
    incoming = {
        item.relative_path
        for home in sources
        if folders[home]
        for item in _get_directory_items(home, folders[home])
    }
    for home in previous:
        result.kept[home] = set()
        result.removed[home] = set()
    for top in sorted(managed | incoming | retired):
        folder = top.split("/")[0]
        homes = [home for home in previous if folder in folders[home]]
        names = {
            path.relative_to(base).as_posix()
            for base in [root, *homes]
            for path in _files_in(base / top)
        }
        for name in sorted(names):
            repo = _digest(root / name) if (root / name).is_file() else None
            copies = [
                _Copy(
                    home,
                    previous[home].get(name),
                    _digest(home / name) if (home / name).is_file() else None,
                    home in sources,
                )
                for home in homes
            ]
            _compare_versions(result, name, repo, copies, top in retired)
    return result


def _top(name: str) -> str:
    return "/".join(name.split("/")[:2])


@dataclass
class _ImportAction:
    source_path: Path
    dotfiles_dest: Path
    relative_path: str
    is_directory: bool
    files: dict[str, Path]
    status: Literal["import"] = "import"


@dataclass
class _ImportPlan:
    agent: AgentTarget
    items: list[_ImportAction]


def _plan_imports(
    root: Path, agents: list[AgentTarget], comparison: _Comparison
) -> list[_ImportPlan]:
    groups: dict[str, dict[str, Path]] = {}
    for name, home in comparison.imports.items():
        groups.setdefault(_top(name), {})[name] = home
    plans = {a.directory: _ImportPlan(a, []) for a in agents}
    for top, files in groups.items():
        home = next(iter(files.values()))
        plans[home].items.append(
            _ImportAction(home / top, root / top, top, top not in files, files)
        )
    return list(plans.values())


def _build_import_plan(
    dotfiles_dir: Path,
    agent: AgentTarget,
    manifest: _SyncManifest,
) -> _ImportPlan:
    comparison = _compare_homes(dotfiles_dir, [agent], manifest, import_only=True)
    return _plan_imports(dotfiles_dir, [agent], comparison)[0]


def _brought(plans: list[_ImportPlan]) -> dict[str, _SyncItem]:
    return {
        action.relative_path: _SyncItem(
            action.source_path, action.relative_path, action.is_directory
        )
        for plan in plans
        for action in plan.items
    }


def _import_folder(action: _ImportAction) -> None:
    """Prepare the entire copy beside its destination before moving the old one."""
    target = action.dotfiles_dest
    target.parent.mkdir(parents=True, exist_ok=True)
    with TemporaryDirectory(dir=target.parent, prefix=IMPORT_WORK) as stage:
        ready = Path(stage) / "ready"
        if target.exists():
            shutil.copytree(
                target,
                ready,
                ignore=lambda _, names: [*filter(UNFINISHED.fullmatch, names)],
            )
        for name, home in action.files.items():
            _stop_if_changed(home, home / name)
            _sync_file(
                home / name, ready / Path(name).relative_to(action.relative_path)
            )
        _stop_if_changed(target.parents[1], target)
        if not target.exists():
            ready.replace(target)
            return
        _replace_folder(target, ready)


def _replace_folder(target: Path, ready: Path) -> None:
    work = TemporaryDirectory(dir=target.parent, prefix=IMPORT_WORK, delete=False)
    old = Path(work.name) / "old" / target.name
    installed = False
    try:
        old.parent.mkdir()
        target.replace(old)
        try:
            ready.replace(target)
            installed = True
        except BaseException:
            old.replace(target)
            raise
    finally:
        # A second failure during recovery must leave the only old copy intact.
        if installed or not old.exists():
            work.cleanup()


def _apply_import(plan: _ImportPlan, manifest: _SyncManifest) -> bool:
    """Apply import plan: copy items to dotfiles, note them in the manifest, and
    say what stays out. Returns True if there were items to import."""
    has_imports = False
    for action in plan.items:
        if action.status != "import":
            continue

        icon = "📁" if action.is_directory else "📄"
        is_update = action.dotfiles_dest.exists()

        _stop_if_changed(plan.agent.directory, action.source_path)
        _stop_if_changed(action.dotfiles_dest.parents[1], action.dotfiles_dest)
        if action.is_directory:
            _import_folder(action)
        else:
            _sync_file(action.source_path, action.dotfiles_dest)

        verb = "Updated (home edit)" if is_update else "Imported"
        print(f"  ⬅️  {icon} {action.relative_path}: {verb}")

        dir_name, item_name = action.relative_path.split("/", 1)
        manifest.items.setdefault(dir_name, [])
        if item_name not in manifest.items[dir_name]:
            manifest.items[dir_name].append(item_name)
        has_imports = True

    return has_imports


def _print_import_plan(plan: _ImportPlan) -> bool:
    for action in plan.items:
        for name, home in action.files.items():
            print(f"  ⬅️  📄 {name} [IMPORT] <- {home / name}")
    return bool(plan.items)


# --- Public API ---


def import_only_mode(
    dotfiles_dir: Path,
    agents: list[AgentTarget] | None = None,
    preview: bool = False,
) -> None:
    """Run Phase 1 (target -> dotfiles) only; skip forward sync and deletions.

    Differs from sync_mode in two ways:
      - Phase 2-3 (dotfiles -> target, orphan removal) is NOT executed.
      - The `is_import_source` filter is dropped: every selected agent is
        treated as a candidate import source.

    Args:
        dotfiles_dir: Path to dotfiles directory.
        agents: Filtered subset of AGENTS to import from. None means default
            selection (claude only).
        preview: If True, only print the plan without applying changes.
    """
    if agents is None:
        agents = _select_agents(list(_DEFAULT_TARGETS))

    _stop_unless_plain(dotfiles_dir, agents, import_only=True)

    header = "Import Preview (Dry Run)" if preview else "Import (target -> dotfiles)"
    _print_header(header)
    print(f"🎯 Targets: {', '.join(a.key for a in agents) or '(none)'}")

    manifest = _load_manifest(dotfiles_dir)

    has_imports = False
    comparison = _compare_homes(dotfiles_dir, agents, manifest, import_only=True)
    comparison.report()
    for plan in _plan_imports(dotfiles_dir, agents, comparison):
        if not plan.items:
            continue

        print(f"\n⬅️  Import from {plan.agent.name}: {plan.agent.directory}")
        if preview:
            if _print_import_plan(plan):
                has_imports = True
        elif _apply_import(plan, manifest):
            has_imports = True

    if not preview:
        # Persist manifest with newly imported items.
        for dir_name in SYNC_DIRECTORIES:
            current = set(manifest.items.get(dir_name, []))
            manifest.items[dir_name] = sorted(current)
        _save_manifest(dotfiles_dir, manifest)
        _remember(dotfiles_dir, agents, comparison)

    if comparison.conflicts:
        sys.exit(1)
    if has_imports:
        if preview:
            print("\n💡 Run without --preview to apply imports")
        else:
            print("\n✨ Import completed!")
    else:
        print("\n✅ Nothing to import.")


def preview_mode(
    dotfiles_dir: Path,
    agents: list[AgentTarget] | None = None,
    *,
    override: bool = False,
    hook_source: hook_sync.ReleaseSource | None = None,
    env: Mapping[str, str] | None = None,
    system: str | None = None,
    hook_disk: hook_wiring.Disk | None = None,
    hook_programs: homesync.Programs = homesync.GO_PROGRAMS,
) -> None:
    """Preview existing releases and fresh settings; never take switch.lock."""
    agents = _select_agents(list(_DEFAULT_TARGETS)) if agents is None else agents
    system = system or platform.system()
    _check_account_platform(agents, system)
    _stop_unless_plain(dotfiles_dir, agents, override=override)
    agents = _with_scripts(dotfiles_dir, agents)
    wired = _wired(agents)
    if not wired:
        _preview_files(dotfiles_dir, agents, override=override, system=system)
        return

    def preview(session: hook_sync.HookSession) -> None:
        _guard_accounts(agents, session, preview=True)
        reason = session.release_reason or "verification unknown until sync"
        print(f"agent-hook preview: {reason}")
        _preview_files(
            dotfiles_dir,
            agents,
            override=override,
            hook_session=session,
            system=system,
        )

    try:
        selected_env = dict(os.environ if env is None else env)
        validate_hook_layers(dotfiles_dir, wired, system)
        if system == "Windows":
            with homesync.open_session(
                "preview",
                [homesync_home(dotfiles_dir, agent, system) for agent in wired],
                homesync_machine(selected_env, wired, hook_programs),
            ) as session:
                preview(session)
            return
        roots = hook_wiring.Roots.from_env(selected_env)
        source = (
            hook_source
            if hook_source is not None
            else hook_sync.GoReleaseSource(selected_env)
        )
        prepared = hook_sync.preview_plans(
            [
                session_home(dotfiles_dir, agent, roots, system, selected_env)
                for agent in wired
            ],
            roots,
            source,
            script_retirement(roots, wired),
            disk=hook_disk,
            system=system,
        )
        preview(prepared)
    except (hook_sync.SyncStopped, ValueError, OSError) as exc:
        print(f"❌ Error: {exc}")
        sys.exit(1)


def _preview_files(
    dotfiles_dir: Path,
    agents: list[AgentTarget] | None = None,
    *,
    override: bool = False,
    hook_session: hook_sync.HookSession | None = None,
    system: str | None = None,
) -> None:
    """Preview mode: show what would be synced without applying changes.

    Args:
        dotfiles_dir: Path to dotfiles directory containing ROOT_AGENTS files.
        agents: Filtered subset of AGENTS to operate on. None means default
            selection (claude only).
    """
    if agents is None:
        agents = _select_agents(list(_DEFAULT_TARGETS))
    _print_header("Sync Preview (Dry Run)")

    source_base = dotfiles_dir / BASE_FILE
    if not source_base.exists():
        print(f"❌ Error: Base file not found: {source_base}")
        sys.exit(1)

    print(f"🎯 Targets: {', '.join(a.key for a in agents) or '(none)'}")

    manifest = _load_manifest(dotfiles_dir)

    # Phase 1: Import preview (only from selected import sources)
    import_sources = [a for a in agents if a.is_import_source]
    comparison = _compare_homes(dotfiles_dir, agents, manifest)
    comparison.report()
    import_plans = _plan_imports(dotfiles_dir, import_sources, comparison)
    imports = _brought(import_plans)
    for import_plan in import_plans:
        if import_plan.items:
            home = import_plan.agent
            print(f"\n⬅️  Import from {home.name}: {home.directory}")
            _print_import_plan(import_plan)

    # Phase 2-3: Forward sync + deletion + orphan preview
    plans = _plan_agents(
        dotfiles_dir,
        agents,
        manifest,
        hook_session,
        override=override,
        imports=imports,
        changes=comparison,
    )

    has_changes = _print_plan(
        plans, dotfiles_dir, verbose=True, hook_session=hook_session, system=system
    )

    if comparison.conflicts:
        sys.exit(1)
    if imports or has_changes:
        print("\n💡 Run without --preview to apply changes")
    else:
        print("\n✅ All files are already in sync!")


def sync_mode(
    dotfiles_dir: Path,
    auto_yes: bool = False,
    agents: list[AgentTarget] | None = None,
    *,
    override: bool = False,
    hook_source: hook_sync.ReleaseSource | None = None,
    env: Mapping[str, str] | None = None,
    system: str | None = None,
    hook_disk: hook_wiring.Disk | None = None,
    hook_steps: hook_wiring.Steps | None = None,
    hook_programs: homesync.Programs = homesync.GO_PROGRAMS,
) -> None:
    """Hold the common lock from recovery through the manifest and Codex steps."""
    agents = _select_agents(list(_DEFAULT_TARGETS)) if agents is None else agents
    system = system or platform.system()
    _check_account_platform(agents, system)
    if not (dotfiles_dir / BASE_FILE).exists():
        print(f"❌ Error: Base file not found: {dotfiles_dir / BASE_FILE}")
        sys.exit(1)
    selected_env = dict(os.environ if env is None else env)
    try:
        _stop_unless_plain(dotfiles_dir, agents, override=override)
        agents = _with_scripts(dotfiles_dir, agents)
        wired = _wired(agents)
        if not wired:
            _sync_mode_files(
                dotfiles_dir, auto_yes, agents, override=override, system=system
            )
            return
        if system == "Windows":
            validate_hook_layers(dotfiles_dir, wired, system)
            with homesync.open_session(
                "sync",
                [homesync_home(dotfiles_dir, agent, system) for agent in wired],
                homesync_machine(selected_env, wired, hook_programs),
            ) as session:
                _sync_mode_files(
                    dotfiles_dir,
                    auto_yes,
                    agents,
                    override=override,
                    hook_session=session,
                    system=system,
                )
            return
        roots = hook_wiring.Roots.from_env(selected_env)
        source = (
            hook_source
            if hook_source is not None
            else hook_sync.GoReleaseSource(selected_env)
        )
        homes = [
            session_home(dotfiles_dir, agent, roots, system, selected_env)
            for agent in wired
        ]
        with hook_sync.open_session(
            "sync",
            homes,
            roots,
            source,
            script_retirement(roots, wired),
            disk=hook_disk,
            steps=hook_steps,
            system=system,
            validate=lambda: validate_hook_layers(dotfiles_dir, wired, system),
        ) as session:
            _sync_mode_files(
                dotfiles_dir,
                auto_yes,
                agents,
                override=override,
                hook_session=session,
                system=system,
            )
    except (hook_sync.SyncStopped, hook_wiring.LockBusy, ValueError, OSError) as exc:
        print(f"❌ Error: {exc}")
        sys.exit(1)


def _sync_mode_files(
    dotfiles_dir: Path,
    auto_yes: bool = False,
    agents: list[AgentTarget] | None = None,
    *,
    override: bool = False,
    hook_session: hook_sync.HookSession | None = None,
    system: str | None = None,
) -> None:
    """Sync mode: apply sync to selected agent directories.

    Manifest-based algorithm:
      Phase 1: IMPORT - new items in import sources -> dotfiles
      Phase 2: PLAN  - diff dotfiles vs all targets + detect deletions
      Phase 3: APPLY - dotfiles -> all targets

    Args:
        dotfiles_dir: Path to dotfiles directory containing ROOT_AGENTS files.
        auto_yes: If True, skip confirmation prompts for changed files.
        agents: Filtered subset of AGENTS to operate on. None means default
            selection (claude only).
        override: Also delete what only a home has.
    """
    if agents is None:
        agents = _select_agents(list(_DEFAULT_TARGETS))
    print("🔄 Syncing Agent Instructions...")
    print(f"🎯 Targets: {', '.join(a.key for a in agents) or '(none)'}")

    source_base = dotfiles_dir / BASE_FILE
    if not source_base.exists():
        print(f"❌ Error: Base file not found: {source_base}")
        sys.exit(1)

    manifest = _load_manifest(dotfiles_dir)

    _guard_accounts(agents, hook_session, preview=False)
    # Phase 1: Import from selected import sources into dotfiles
    import_sources = [a for a in agents if a.is_import_source]
    has_imports = False
    comparison = _compare_homes(dotfiles_dir, agents, manifest)
    comparison.report()
    for import_plan in _plan_imports(dotfiles_dir, import_sources, comparison):
        if any(a.status == "import" for a in import_plan.items):
            print(f"\n⬅️  Importing from {import_plan.agent.name}...")
        if _apply_import(import_plan, manifest):
            has_imports = True

    if has_imports:
        print()

    # Phase 2-3: Plan and apply forward sync + deletions + orphans
    plans = _plan_agents(
        dotfiles_dir,
        agents,
        manifest,
        hook_session,
        override=override,
        imports={},
        changes=replace(comparison, imports={}),
    )

    has_changes = _print_plan(
        plans, dotfiles_dir, verbose=False, hook_session=hook_session, system=system
    )

    if not has_changes and not comparison.conflicts:
        print("\n✅ All files are already in sync!")
        _save_manifest(dotfiles_dir, manifest)
        _remember(dotfiles_dir, agents, comparison)
        # Nothing to copy, but a trust or grant that failed last time retries,
        # and a home whose scripts wait for a session looks like this too
        for plan in plans:
            if (retirement := _retirement(hook_session, plan.agent)) is not None:
                retirement.begin(plan.agent.key)
        problems = _finish_homes(plans, hook_session)
        if problems:
            raise hook_sync.SyncStopped("; ".join(problems))
        return

    print()

    stopped: list[str] = []
    finished: list[_SyncPlan] = []
    for plan in plans:
        print(f"\n📋 Processing {plan.agent.name}...")

        plan.agent.directory.mkdir(parents=True, exist_ok=True)

        for action in plan.items:
            if action.status == "synced":
                continue

            icon = "📁" if action.is_directory else "📄"

            if action.status == "new":
                _apply_sync_action(action, plan.agent)
                print(f"  ✅ {icon} {action.relative_path}: Created")

            elif action.status == "changed":
                if auto_yes or _confirm(f"  Overwrite {action.relative_path}?"):
                    _apply_sync_action(action, plan.agent)
                    print(f"  ✅ {icon} {action.relative_path}: Updated")
                else:
                    print(f"  ⏭️  {icon} {action.relative_path}: Skipped")

        for path in _merged_files(plan.agent):
            _stop_if_changed(plan.agent.directory, path)
        if (
            plan.agent.own_link is None
            and hook_session is not None
            and plan.agent.key in hook_session.plans
        ):
            # A home that stops keeps its state; the other homes go on, and
            # the run exits 1 after the manifest and the Codex steps.
            result = hook_session.apply_home(plan.agent.key)
            print(f"  {result.message}")
            if result.status != "committed":
                # Nothing more of that home is written: its deletions could
                # take a script the registration it kept still runs.
                stopped.append(result.message)
                continue

        # Merge the shared settings fragment (env owned wholesale + curated
        # top-level keys; claude-family only). Sequential after the hook merge so
        # each reads the freshly written settings.json -- no lost update.
        if (
            plan.agent.receives_hooks
            and not (hook_session and hook_session.writes_shared_settings)
            and _merge_settings_fragment(dotfiles_dir, plan.agent, system=system)
        ):
            print("  ✅ 📄 settings.json: shared settings merged")

        # Apply deletions
        for deletion in plan.deletions:
            icon = "📁" if deletion.is_directory else "📄"
            if deletion.reason == "orphan":
                prompt = (
                    f"  Delete {deletion.relative_path} (target-only, not in dotfiles)?"
                )
            else:
                prompt = f"  Delete {deletion.relative_path}?"
            if auto_yes or _confirm(prompt):
                _remove(plan.agent.directory, deletion.target)
                print(f"  🗑️  {icon} {deletion.relative_path}: Deleted")
            else:
                print(f"  ⏭️  {icon} {deletion.relative_path}: Skipped")
        retirement = _retirement(hook_session, plan.agent)
        if retirement is not None and retirement.deletes_scripts(plan.agent.key):
            _retire_scripts(plan.agent, auto_yes)
        finished.append(plan)

    # Update manifest: union of current dotfiles + existing manifest
    for dir_name in SYNC_DIRECTORIES:
        dir_path = dotfiles_dir / dir_name
        current_items = set(manifest.items.get(dir_name, []))
        if dir_path.is_dir():
            dotfiles_names = {
                c.name for c in dir_path.iterdir() if not c.name.startswith(".")
            }
            current_items = current_items | dotfiles_names
        manifest.items[dir_name] = sorted(current_items)
    # Directories no longer synced (skills, before ADR 0043) drop out of the
    # manifest so nothing can ever turn them into deletions.
    for stale in [d for d in manifest.items if d not in SYNC_DIRECTORIES]:
        del manifest.items[stale]

    _save_manifest(dotfiles_dir, manifest)
    _remember(dotfiles_dir, [plan.agent for plan in finished], comparison)

    # Codex runs a hook only once it is trusted: trust the ones just synced
    # (exactly the fragment's, through Codex's app-server; best effort). A home
    # that stopped stays as it is.
    stopped += _finish_homes(finished, hook_session)
    if stopped:
        raise hook_sync.SyncStopped("; ".join(stopped))

    if comparison.conflicts:
        sys.exit(1)
    print("\n✨ Sync completed!")


def _remove(home: Path, path: Path) -> None:
    _stop_if_changed(home, path)
    if path.is_dir():
        shutil.rmtree(path)
    else:
        path.unlink()


def _retire_scripts(agent: AgentTarget, auto_yes: bool) -> None:
    """Delete the home's hook scripts, all or none: one runs the others. Its
    registration names none of them any more, and it is already written."""
    _stop_at(
        "Sync stopped halfway: a place changed",
        _way_down(agent.directory, agent.directory / "hooks"),
    )
    scripts = hook_scripts(agent)
    if auto_yes or _confirm(f"  Delete all {len(scripts)} scripts in hooks/?"):
        for path in scripts:
            _stop_if_changed(agent.directory, path)
            path.unlink()
        print(f"  🗑️  📁 hooks/: {len(scripts)} scripts deleted")
    else:
        print("  ⏭️  📁 hooks/: Skipped")


def _finish_homes(
    plans: list[_SyncPlan], hook_session: hook_sync.HookSession | None
) -> list[str]:
    """Run Codex's steps, then list the processes each home still waits for.
    What has to fail the run comes back."""
    answer = _run_codex_steps_for(plans)
    if hook_session is None:
        return []
    keys = [plan.agent.key for plan in plans if plan.agent.key in hook_session.plans]
    waits, problems = hook_session.retirement.end(keys, answer)
    for line in [*waits, *problems]:
        print(line)
    return problems


# Steps for ~/.codex after its files are synced: (script, what failed, what to
# run by hand). Each runs as a separate process: the steps import this module,
# so importing them here would create an import cycle. A step past
# CODEX_STEP_TIMEOUT is killed with its process group (its app-server too).
CODEX_STEP_TIMEOUT = 120
CODEX_TRUST = "codex_hooks_trust.py"
CODEX_STEPS = (
    (
        CODEX_TRUST,
        "Codex hooks not trusted automatically",
        "just codex-hooks-trust (or trust them in Codex's /hooks)",
    ),
    (
        "codex_sandbox_tools.py",
        "Codex's Windows sandbox not given the mise tools automatically",
        "just codex-sandbox-tools",
    ),
)


def _run_codex_steps_for(plans: list[_SyncPlan]) -> Answer | None:
    """Codex's answer about agent-hook's guards comes back (_run_codex_steps)."""
    answer = None
    for plan in plans:
        if plan.agent.receives_codex_hooks:
            print(f"\n📋 {plan.agent.name}: hook trust and sandbox")
            answer = _run_codex_steps(plan.agent)
    return answer


def _codex_step(script: str, *options: str) -> release_tools.Outcome:
    """Without the caller's CODEX_HOME: the step and Codex would work on that
    home, and answer for ~/.codex. It is left out, not set to ~/.codex, because
    Codex resolves a home that is set, and the path is part of what it trusts."""
    return release_tools.run(
        [sys.executable, str(Path(__file__).parent / script), *options],
        timeout=CODEX_STEP_TIMEOUT,
        env={name: text for name, text in os.environ.items() if name != "CODEX_HOME"},
    )


def _codex_trust(*options: str) -> tuple[release_tools.Outcome, Answer | None]:
    with TemporaryDirectory(prefix="codex-trust-") as folder:
        path = Path(folder) / "answer.json"
        outcome = _codex_step(CODEX_TRUST, *options, "--answer", str(path))
        return outcome, read_answer(path)


def _runs_codex_steps(agent: AgentTarget) -> bool:
    """The steps work on ~/.codex only (_codex_step)."""
    return agent.receives_codex_hooks and agent.directory == Path.home() / ".codex"


def _run_codex_steps(agent: AgentTarget) -> Answer | None:
    """Run CODEX_STEPS for this Codex home; never fail the sync. The answer
    says whether agent-hook's guards run now; None when Codex did not say."""
    if not _runs_codex_steps(agent):
        return None
    answer = None
    for script, failure, fallback in CODEX_STEPS:
        if script == CODEX_TRUST:
            outcome, answer = _codex_trust()
        else:
            outcome = _codex_step(script)
        for line in (outcome.stdout + outcome.stderr).splitlines():
            print(f"  {line}")
        if outcome.exit_code is None:  # it did not start, or ran out of time
            print(f"  ⚠️  {failure} ({outcome.reason}); run: {fallback}")
    return answer


def _ask_codex(agents: list[AgentTarget]) -> Answer | None:
    """The same answer, with nothing trusted and nothing told."""
    if not any(_runs_codex_steps(agent) for agent in agents):
        return None
    return _codex_trust("--check")[1]


def orphans_mode(dotfiles_dir: Path, agents: list[AgentTarget] | None = None) -> None:
    """Show target-only items across selected agent directories.

    Lists items that exist in targets but not in the dotfiles source
    or manifest. These would be removed during a full override sync.

    Args:
        dotfiles_dir: Path to dotfiles directory.
        agents: Filtered subset of AGENTS to operate on. None means default
            selection (claude only).
    """
    if agents is None:
        agents = _select_agents(list(_DEFAULT_TARGETS))
    _stop_unless_plain(dotfiles_dir, agents, override=True)
    _print_header("Target-Only Items (Orphans)")
    print(f"🎯 Targets: {', '.join(a.key for a in agents) or '(none)'}")

    manifest = _load_manifest(dotfiles_dir)
    sources = _get_additional_sources(dotfiles_dir)
    total = 0

    for agent in agents:
        orphans = _detect_target_only_items(dotfiles_dir, agent, manifest)
        orphans += _home_only_in_folders(
            agent, _items_for(dotfiles_dir, agent, sources)
        )
        if not orphans:
            continue

        print(f"📋 {agent.name}: {agent.directory}")
        for orphan in orphans:
            icon = "📁" if orphan.is_directory else "📄"
            print(f"  🗑️  {icon} {orphan.relative_path}")
            total += 1
        print()

    if total == 0:
        print("✅ No target-only items found. All targets match dotfiles.")
    else:
        print(f"Found {total} target-only item(s).")
        print("💡 'just sync-agents-override' deletes those it does not import.")


def main() -> None:
    """CLI entry point for sync-agents."""
    # Native Windows consoles default stdout/stderr to cp932, which cannot
    # encode the emoji this script prints (🔄, ⬅️, ⚠️, ...). Force UTF-8 so
    # `just sync-agents*` runs there regardless of console code page.
    for _stream in (sys.stdout, sys.stderr):
        reconfigure = getattr(_stream, "reconfigure", None)
        if reconfigure is not None:
            reconfigure(encoding="utf-8")

    parser = argparse.ArgumentParser(
        description=(
            "Sync ROOT_AGENTS files to agent instruction directories. "
            "By default ONLY ~/.claude is touched; pass targets to widen scope."
        )
    )
    parser.add_argument(
        "--preview",
        action="store_true",
        help="Preview mode: show what would be synced without making changes",
    )
    parser.add_argument(
        "--yes",
        "-y",
        action="store_true",
        help="Auto-confirm all changes (no prompts)",
    )
    parser.add_argument(
        "--orphans",
        action="store_true",
        help="Show target-only items (not in dotfiles or manifest)",
    )
    parser.add_argument(
        "--override",
        action="store_true",
        help="Sync without prompts, and also delete what only a home has",
    )
    parser.add_argument(
        "--import-only",
        action="store_true",
        help=(
            "Import only (target -> dotfiles); skip forward sync. "
            "All selected agents are treated as import sources, "
            "regardless of the is_import_source flag."
        ),
    )
    parser.add_argument(
        "--dotfiles",
        "-d",
        type=Path,
        default=DOTFILES_DIR,
        help=f"Path to dotfiles directory (default: {DOTFILES_DIR})",
    )
    parser.add_argument(
        "targets",
        nargs="*",
        help=(
            "Targets to sync. Aliases: p=claude, a=work-a, g=gemini, "
            "x=codex. Select account-<name> explicitly. 'all' excludes accounts. "
            "Default: claude (only ~/.claude is touched)."
        ),
    )

    args = parser.parse_args()

    try:
        keys = _resolve_targets(args.targets)
        accounts = [
            account_home(agent_homes.account(Path.home(), key))
            for key in keys
            if key.startswith(agent_homes.ACCOUNT_KEY)
        ]
    except (OSError, ValueError) as e:
        print(f"❌ Error: {e}")
        sys.exit(2)

    selected = _select_agents(keys, [*AGENTS, *accounts])

    if args.import_only:
        import_only_mode(args.dotfiles, agents=selected, preview=args.preview)
    elif args.orphans:
        orphans_mode(args.dotfiles, agents=selected)
    elif args.preview:
        preview_mode(args.dotfiles, agents=selected, override=args.override)
    elif args.override:
        print("⚡ Override mode: dotfiles → targets (no prompts)")
        sync_mode(args.dotfiles, auto_yes=True, agents=selected, override=True)
    else:
        sync_mode(args.dotfiles, auto_yes=args.yes, agents=selected)


if __name__ == "__main__":
    main()
