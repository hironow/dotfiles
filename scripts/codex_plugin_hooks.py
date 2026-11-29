#!/usr/bin/env python3
"""Flag Codex plugin hooks that open a window and steal focus on Windows.

Codex runs a plugin hook that has no `commandWindows` through `pwsh -Command`.
When the command is a script path (`${PLUGIN_ROOT}/scripts/on-stop.sh`), pwsh
hands it to the shell, which opens the file with its association (git-bash or
an editor) on every event. A command that starts an interpreter (`node x.mjs`,
`bash x.sh`) or a hook with a `commandWindows` does not. Only plugins Codex
has installed and enabled are checked; a cached copy does nothing.

Fix a WARN by adding the plugin to CODEX_BANNED in codex_agy_plugins.py (the
next `just deploy` removes it) or by asking the plugin's author for a
`commandWindows`.

Functional core / imperative shell: runs_file_directly() and risky_hooks() read
values; check() reads the cache and `codex plugin list --json`.

Usage: codex_plugin_hooks.py [--check]   (it never changes anything)
Prints doctor-style OK/WARN/INFO lines; exit 1 on a WARN. Windows only.
"""

import json
import re
import shutil
import subprocess
import sys
from collections.abc import Callable
from pathlib import Path

from doctor_lines import Line, failed, fmt

NAME = "codex-plugin-hooks"
INTERPRETERS = frozenset(
    {"node", "bun", "bunx", "npx", "deno", "python", "python3", "py", "uv", "bash",
     "sh", "zsh", "powershell", "pwsh", "cmd"}
)  # fmt: skip
SCRIPT_SUFFIXES = (".sh", ".bash", ".py", ".rb", ".pl")
Run = Callable[..., subprocess.CompletedProcess]
Which = Callable[[str], str | None]


# ---- Functional core ----


def _first_word(command: str) -> str:
    text = command.strip()
    if text.startswith('"'):
        return text[1:].partition('"')[0]
    return text.split(maxsplit=1)[0] if text else ""


def runs_file_directly(command: str) -> bool:
    """The command's first word is a file path, not an interpreter."""
    word = _first_word(command)
    name = re.split(r"[\\/]", word)[-1].lower()
    if name.removesuffix(".exe") in INTERPRETERS:
        return False
    is_path = bool(re.search(r"[\\/]", word)) or word.startswith("$")
    return is_path or name.endswith(SCRIPT_SUFFIXES)


def risky_hooks(hook_map: dict) -> list[tuple[str, str]]:
    """(event, command) for each hook that runs a file directly and has no
    `commandWindows`. Reads a `{"hooks": {...}}` file or a bare event map."""
    events = hook_map.get("hooks", hook_map)
    found = []
    for event, groups in events.items():
        if not isinstance(groups, list):
            continue
        for group in groups:
            for hook in group.get("hooks", []):
                command = hook.get("command")
                if (
                    command
                    and not hook.get("commandWindows")
                    and runs_file_directly(command)
                ):
                    found.append((event, command))
    return found


# ---- Imperative shell ----


def _enabled(codex: str, run: Run) -> set[str]:
    done = run(
        [codex, "plugin", "list", "--json"],
        check=True,
        capture_output=True,
        text=True,
        encoding="utf-8",
        errors="replace",
    )
    listed = json.loads(done.stdout).get("installed", [])
    return {p["pluginId"] for p in listed if p.get("enabled") is True}


def _hook_files(cache: Path) -> list[tuple[str, Path]]:
    """(plugin id, hooks file) for each cached plugin version."""
    files = [*cache.glob("*/*/*/hooks/hooks.json"), *cache.glob("*/*/*/hooks.json")]
    parts = [(path.relative_to(cache).parts, path) for path in sorted(files)]
    return [(f"{rel[1]}@{rel[0]}", path) for rel, path in parts]


def check(
    home: Path,
    *,
    windows: bool = sys.platform == "win32",
    which: Which = shutil.which,
    run: Run = subprocess.run,
) -> list[Line]:
    if not windows:
        return [("INFO", NAME, "not Windows; Codex runs these hooks through sh")]
    codex = which("codex")
    if codex is None:
        return [("INFO", NAME, "codex not on PATH; skipped")]
    enabled = _enabled(codex, run)
    lines: list[Line] = []
    seen: set[str] = set()
    for plugin_id, path in _hook_files(home / "plugins" / "cache"):
        if plugin_id not in enabled or plugin_id in seen:
            continue
        try:
            found = risky_hooks(json.loads(path.read_text(encoding="utf-8")))
        except (OSError, ValueError):
            continue
        if found:
            seen.add(plugin_id)
            events = ", ".join(sorted({event for event, _ in found}))
            detail = (
                f"{plugin_id} runs script files with no commandWindows "
                f"({events}); Codex on Windows opens them in a window. "
                "Add it to CODEX_BANNED in scripts/codex_agy_plugins.py "
                "and run `just deploy`, or ask its author for commandWindows"
            )
            lines.append(("WARN", NAME, detail))
    return lines or [("OK", NAME, "no enabled Codex plugin hook opens a window")]


def main(argv: list[str]) -> int:
    if argv not in ([], ["--check"]):
        print("usage: codex_plugin_hooks.py [--check]", file=sys.stderr)
        return 2
    lines = check(Path.home() / ".codex")
    for line in lines:
        print(fmt(line))
    return 1 if failed(lines) else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
