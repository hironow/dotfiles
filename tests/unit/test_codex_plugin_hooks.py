"""`just doctor` flags Codex plugin hooks that open a window on Windows.

Codex runs a plugin hook that has no `commandWindows` through `pwsh -Command`.
When the command is a script path, pwsh hands it to the shell, which opens the
file with its association (git-bash or an editor) and steals focus. Codex
interpreters (`node x.mjs`, `bash x.sh`) and hooks with a `commandWindows`
are fine.
"""

import json
import subprocess
import sys
from pathlib import Path

import pytest

sys.path.insert(0, str(Path(__file__).resolve().parents[2] / "scripts"))
import ai_tools_check
import codex_plugin_hooks as hooks


@pytest.mark.parametrize(
    ("command", "direct"),
    [
        ("${CLAUDE_PLUGIN_ROOT}/scripts/on-stop.sh", True),
        ('"${CLAUDE_PLUGIN_ROOT}/hooks/check-agy.sh"', True),
        ("./scripts/post_write_figma_parity_check.sh", True),
        (r"C:\tools\hook.bat", True),
        ('node "${CLAUDE_PLUGIN_ROOT}/hooks/x.mjs"', False),
        ('bash "${CLAUDE_PLUGIN_ROOT}/hooks/x.sh"', False),
        ("python3 hooks/x.py", False),
        ('powershell -NoProfile -File "x.ps1"', False),
        (r'"C:\Program Files\nodejs\node.exe" x.js', False),
        ("rtk hook codex", False),  # a command on PATH, not a file
    ],
)
def test_runs_a_file_directly(command: str, direct: bool) -> None:
    assert hooks.runs_file_directly(command) is direct


def _hook(command: str, windows: str | None = None) -> dict:
    hook = {"type": "command", "command": command}
    if windows is not None:
        hook["commandWindows"] = windows
    return {"hooks": [hook]}


def test_risky_hooks_skip_those_with_a_windows_command() -> None:
    found = hooks.risky_hooks(
        {
            "hooks": {
                "Stop": [_hook("${PLUGIN_ROOT}/a.sh")],
                "PostToolUse": [_hook("${PLUGIN_ROOT}/b.sh", "powershell -File b.ps1")],
                "SessionStart": [_hook('node "${PLUGIN_ROOT}/c.mjs"')],
            }
        }
    )
    assert found == [("Stop", "${PLUGIN_ROOT}/a.sh")]


def test_risky_hooks_read_a_bare_event_map_too() -> None:
    assert hooks.risky_hooks({"Stop": [_hook("./x.sh")]}) == [("Stop", "./x.sh")]


class FakeHome:
    """A codex home with plugin caches, and `codex plugin list --json`."""

    def __init__(self, tmp: Path, enabled: dict[str, bool]) -> None:
        self.home, self.enabled = tmp, enabled
        self.cache = tmp / "plugins" / "cache"

    def add(self, marketplace: str, name: str, hook_map: dict) -> None:
        folder = self.cache / marketplace / name / "1.0.0" / "hooks"
        folder.mkdir(parents=True)
        (folder / "hooks.json").write_text(json.dumps(hook_map), encoding="utf-8")

    def run(self, args: list[str], **_kwargs: object) -> subprocess.CompletedProcess:
        installed = [{"pluginId": k, "enabled": v} for k, v in self.enabled.items()]
        return subprocess.CompletedProcess(
            args, 0, stdout=json.dumps({"installed": installed})
        )


def _lines(fake: FakeHome) -> list[tuple[str, str, str]]:
    return hooks.check(
        fake.home, windows=True, which=lambda _n: "/bin/codex", run=fake.run
    )


def test_an_enabled_plugin_with_a_script_hook_is_a_warning(tmp_path: Path) -> None:
    fake = FakeHome(tmp_path, {"warp@mk": True})
    fake.add("mk", "warp", {"hooks": {"Stop": [_hook("${PLUGIN_ROOT}/on-stop.sh")]}})
    [(level, name, detail)] = _lines(fake)
    assert (level, name) == ("WARN", "codex-plugin-hooks")
    assert "warp@mk" in detail
    assert "Stop" in detail
    assert "just deploy" in detail


def test_a_cached_but_not_installed_or_disabled_plugin_is_not_flagged(
    tmp_path: Path,
) -> None:
    fake = FakeHome(tmp_path, {"off@mk": False})
    fake.add("mk", "off", {"hooks": {"Stop": [_hook("./x.sh")]}})
    fake.add("mk", "cached", {"hooks": {"Stop": [_hook("./y.sh")]}})
    assert [line[0] for line in _lines(fake)] == ["OK"]


def test_safe_hooks_are_ok(tmp_path: Path) -> None:
    fake = FakeHome(tmp_path, {"ok@mk": True})
    fake.add("mk", "ok", {"hooks": {"Stop": [_hook('node "${PLUGIN_ROOT}/x.mjs"')]}})
    assert [line[0] for line in _lines(fake)] == ["OK"]


def test_other_platforms_and_a_missing_codex_are_skipped(tmp_path: Path) -> None:
    fake = FakeHome(tmp_path, {"warp@mk": True})
    fake.add("mk", "warp", {"hooks": {"Stop": [_hook("./x.sh")]}})
    mac = hooks.check(
        tmp_path, windows=False, which=lambda _n: "/bin/codex", run=fake.run
    )
    none = hooks.check(tmp_path, windows=True, which=lambda _n: None, run=fake.run)
    assert [line[0] for line in mac + none] == ["INFO", "INFO"]


def test_doctor_runs_this_checker() -> None:
    assert "codex_plugin_hooks.py" in ai_tools_check.CHECKERS["codex"][1]
