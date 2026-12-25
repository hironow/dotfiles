"""A sync of native Windows homes: homesync wires them, and Python does the
rest. homesync is in memory here (test_agent_hook_windows.FakeHomesync)."""

from __future__ import annotations

import json
import sys
from pathlib import Path

import pytest

sys.path.insert(0, str(Path(__file__).resolve().parents[2] / "scripts"))
sys.path.insert(0, str(Path(__file__).resolve().parent))

import agent_hook_sync as hooks
import sync_agents as sync
from test_agent_hook_windows import FakeHomesync

COMMITTED = {"status": "committed", "message": "agent-hook: claude wired (1111)"}
STOPPED = {"status": "stopped", "message": "agent-hook: claude stopped: why"}
SCRIPT = 'bash "$CLAUDE_PROJECT_DIR/.claude/hooks/check.sh"'


def _told(action: str, *, changed: bool, release: str = "") -> dict:
    home = {"key": "claude", "action": action, "reason": "", "changed": changed}
    return {"homes": [home], "changed": changed, "release": release}


@pytest.fixture
def checkout(tmp_path: Path) -> tuple[Path, sync.AgentTarget]:
    dotfiles = tmp_path / "dotfiles"
    (dotfiles / ".claude").mkdir(parents=True)
    (dotfiles / "ROOT_AGENTS.md").write_text("base\n", encoding="utf-8")
    hook = {"type": "command", "command": SCRIPT}
    _write(
        dotfiles / sync.HOOK_SETTINGS_FRAGMENT,
        {"hooks": {"PreToolUse": [{"matcher": "Bash", "hooks": [hook]}]}},
    )
    _write(dotfiles / sync.SHARED_SETTINGS_FRAGMENT, {"env": {"A": "1"}})
    agent = sync.AgentTarget(
        tmp_path / "home/.claude",
        "Claude",
        key="claude",
        receives_hooks=True,
        main_file="AGENTS.md",
    )
    return dotfiles, agent


def _write(path: Path, value: dict) -> None:
    path.write_text(json.dumps(value), encoding="utf-8")


def _command(
    checkout: tuple[Path, sync.AgentTarget], fake: FakeHomesync, *args: str
) -> int:
    dotfiles, agent = checkout
    config = sync.hook_configuration(
        dotfiles,
        env={"USERPROFILE": str(dotfiles), "HOME": str(dotfiles)},
        all_agents=[agent],
        system="Windows",
        start=fake.start,
    )
    operation, *targets = [arg for arg in args if arg != "--delete"]
    return hooks.run_command(config, operation, targets, delete="--delete" in args)


@pytest.mark.parametrize("operation", ["install", "uninstall"])
def test_install_and_uninstall_go_through_homesync(
    checkout: tuple[Path, sync.AgentTarget],
    capsys: pytest.CaptureFixture[str],
    operation: str,
) -> None:
    fake = FakeHomesync(_told(operation, changed=True), claude=COMMITTED)
    assert _command(checkout, fake, operation, "claude") == 0
    assert COMMITTED["message"] in capsys.readouterr().out
    assert [asked.get("operation", "apply") for asked in fake.asked] == [
        operation,
        "apply",
    ]
    fake = FakeHomesync(_told(operation, changed=True), claude=STOPPED)
    assert _command(checkout, fake, operation, "claude") == 1


@pytest.mark.parametrize("delete", [[], ["--delete"]])
def test_gc_names_every_registration_and_says_whether_to_delete(
    checkout: tuple[Path, sync.AgentTarget],
    capsys: pytest.CaptureFixture[str],
    delete: list[str],
) -> None:
    _, agent = checkout
    fake = FakeHomesync({"messages": ["agent-hook gc: kept"]})
    assert _command(checkout, fake, "gc", *delete) == 0
    assert "agent-hook gc: kept" in capsys.readouterr().out
    [asked] = fake.asked
    assert asked["registrations"] == [str(agent.directory / "settings.json")]
    assert asked["delete"] is bool(delete) and asked["homes"] == []
