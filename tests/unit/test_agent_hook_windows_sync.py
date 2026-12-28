"""A sync of native Windows homes: homesync wires them, and Python does the
rest. homesync is in memory here (test_agent_hook_windows.FakeHomesync)."""

from __future__ import annotations

import json
import sys
from pathlib import Path

import pytest

sys.path.insert(0, str(Path(__file__).resolve().parents[2] / "scripts"))
sys.path.insert(0, str(Path(__file__).resolve().parent))

import agent_hook_retirement_list as lists
import agent_hook_sync as hooks
import sync_agents as sync
from _symlinks import requires_symlinks
from agent_hook_retirement_policy import FILES, AwaitedProcesses, Process
from agent_hook_wiring import Roots
from agent_processes import Listed
from test_agent_hook_windows import FakeHomesync, declared

COMMITTED = {"status": "committed", "message": "agent-hook: claude wired (1111)"}
STOPPED = {"status": "stopped", "message": "agent-hook: claude stopped: why"}
SCRIPT = 'bash "$CLAUDE_PROJECT_DIR/.claude/hooks/check.sh"'


def _told(action: str, *, changed: bool, release: str = "") -> dict:
    home = {"key": "claude", "action": action, "reason": "", "changed": changed}
    return {"homes": [home], "changed": changed, "release": release}


@pytest.fixture(autouse=True)
def processes(monkeypatch: pytest.MonkeyPatch) -> dict[int, str]:
    """The processes that run, as number and program: never this machine's."""
    running: dict[int, str] = {}
    monkeypatch.setattr(
        sync,
        "list_processes",
        lambda: [Listed(Process(p, "t"), (name,), None) for p, name in running.items()],
    )
    return running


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


def _env(dotfiles: Path) -> dict[str, str]:
    """agent-hook's data and state are below this home."""
    return {"USERPROFILE": str(dotfiles.parent), "HOME": str(dotfiles.parent)}


def _sync(
    checkout: tuple[Path, sync.AgentTarget],
    fake: FakeHomesync,
    *,
    override: bool = False,
) -> None:
    dotfiles, agent = checkout
    sync.sync_mode(
        dotfiles,
        auto_yes=True,
        agents=[agent],
        override=override,
        env=_env(dotfiles),
        system="Windows",
        hook_programs=fake,
    )


def _preview(
    checkout: tuple[Path, sync.AgentTarget],
    fake: FakeHomesync,
    *,
    override: bool = False,
) -> None:
    dotfiles, agent = checkout
    sync.preview_mode(
        dotfiles,
        [agent],
        override=override,
        env=_env(dotfiles),
        system="Windows",
        hook_programs=fake,
    )


class WiringHomesync(FakeHomesync):
    """It registers agent-hook in place of the scripts, as homesync does in a
    Claude home."""

    def __init__(self, told: dict | None = None) -> None:
        super().__init__(told or _told("nothing", changed=False), claude=COMMITTED)
        self.path = Path()

    def first(self, request: dict) -> dict:
        self.path = Path(request["homes"][0]["directory"]) / "settings.json"
        return self.told

    def ask(self, request: dict, limit: float) -> dict:
        if "apply" in request:
            found = json.loads(self.path.read_bytes()) if self.path.exists() else {}
            _write(self.path, {**found, "hooks": declared("claude")})
        return super().ask(request, limit)


@pytest.mark.parametrize("override", [False, True])
def test_only_an_override_deletes_what_a_wired_home_alone_has(
    checkout: tuple[Path, sync.AgentTarget],
    capsys: pytest.CaptureFixture[str],
    override: bool,
) -> None:
    _, agent = checkout
    own = agent.directory / "agents/mine.md"
    own.parent.mkdir(parents=True)
    own.write_text("mine\n", encoding="utf-8")
    for run in (_preview, _sync):
        run(checkout, WiringHomesync(), override=override)
        assert ("agents/mine.md [TARGET-ONLY → kept" in capsys.readouterr().out) != (
            override
        )
    assert own.exists() != override


def test_homesync_registers_and_sync_still_writes_the_shared_settings(
    checkout: tuple[Path, sync.AgentTarget], capsys: pytest.CaptureFixture[str]
) -> None:
    _, agent = checkout
    fake = WiringHomesync(_told("register", changed=True))
    _sync(checkout, fake)
    out = capsys.readouterr().out
    assert "settings.json [agent-hook: register]" in out
    assert COMMITTED["message"] in out
    # Python left the hooks to homesync, and wrote the env block.
    settings = json.loads((agent.directory / "settings.json").read_bytes())
    assert settings == {"env": {"A": "1"}, "hooks": declared("claude")}
    # homesync got the scripts as sync renders them for this home.
    [first, apply] = fake.asked
    assert apply == {"apply": "claude"}
    [home] = first["homes"]
    command = home["scripts"]["PreToolUse"][0]["hooks"][0]["command"]
    assert command == f'sh "{agent.directory.as_posix()}/hooks/check.sh"'


def test_a_wired_home_gets_a_change_of_the_shared_settings(
    checkout: tuple[Path, sync.AgentTarget], capsys: pytest.CaptureFixture[str]
) -> None:
    dotfiles, agent = checkout
    fake = WiringHomesync()
    _sync(checkout, fake)
    _write(dotfiles / sync.SHARED_SETTINGS_FRAGMENT, {"env": {"A": "2"}})
    capsys.readouterr()
    _preview(checkout, fake)
    assert "settings.json [SHARED MERGE]" in capsys.readouterr().out
    _sync(checkout, fake)
    settings = json.loads((agent.directory / "settings.json").read_bytes())
    assert settings["env"] == {"A": "2"}


@requires_symlinks
@pytest.mark.parametrize(
    ("name", "mine"),
    [
        ("settings.json", {"mine": 1, "hooks": declared("claude")}),
        (sync.SETTINGS_STATE_FILE, {"mine": 1}),
        (sync.SETTINGS_STATE_FILE, None),
    ],
)
def test_a_linked_settings_file_gives_way_to_the_homes_own(
    checkout: tuple[Path, sync.AgentTarget],
    tmp_path: Path,
    capsys: pytest.CaptureFixture[str],
    name: str,
    mine: dict | None,
) -> None:
    # given: a wired home, where homesync has nothing to write
    dotfiles, agent = checkout
    shared = {"env": {"A": "1"}, "retired": {"once": {"old": [True]}}}
    _write(dotfiles / sync.SHARED_SETTINGS_FRAGMENT, shared)
    agent.directory.mkdir(parents=True)
    _write(agent.directory / "settings.json", {"hooks": declared("claude")})
    away, link = tmp_path / "away.json", agent.directory / name
    if mine is not None:
        _write(away, mine)
    link.unlink(missing_ok=True)
    link.symlink_to(away)
    fake = FakeHomesync(_told("nothing", changed=False), claude=COMMITTED)
    # when
    _preview(checkout, fake)
    assert "settings.json [SHARED MERGE]" in capsys.readouterr().out
    assert link.is_symlink()
    _sync(checkout, fake)
    # then: the home has a file of its own, with what the link gave it
    assert "settings.json: shared settings merged" in capsys.readouterr().out
    assert (json.loads(away.read_bytes()) if away.exists() else None) == mine
    assert not link.is_symlink()
    assert {**json.loads(link.read_bytes()), **(mine or {})} == json.loads(
        link.read_bytes()
    )


def test_a_wired_home_loses_its_script_files_once_no_session_is_older(
    checkout: tuple[Path, sync.AgentTarget],
    processes: dict[int, str],
    capsys: pytest.CaptureFixture[str],
) -> None:
    _, agent = checkout
    fake = WiringHomesync()
    # given: a home that the scripts guard, and a session that names them
    folder = agent.directory / "hooks"
    folder.mkdir(parents=True)
    (folder / "check.sh").write_text("x\n", encoding="utf-8")
    processes[41] = "claude.exe"
    # when: agent-hook takes their place
    _sync(checkout, fake)
    # then: the files stay for that session, also in the next sync
    held = "agent-hook: claude scripts-held: waiting for processes to end: 41"
    assert held in capsys.readouterr().out
    _sync(checkout, fake)
    assert held in capsys.readouterr().out
    assert (folder / "check.sh").exists()
    # and: they go once it ended
    del processes[41]
    _preview(checkout, fake)
    assert "every script" in capsys.readouterr().out
    assert (folder / "check.sh").exists()
    _sync(checkout, fake)
    assert not (folder / "check.sh").exists()
    assert "scripts-held" not in capsys.readouterr().out


def test_a_home_that_homesync_stopped_gets_nothing_more(
    checkout: tuple[Path, sync.AgentTarget], capsys: pytest.CaptureFixture[str]
) -> None:
    _, agent = checkout
    hooks_folder = agent.directory / "hooks"
    hooks_folder.mkdir(parents=True)
    (hooks_folder / "old.sh").write_text("x\n", encoding="utf-8")
    fake = FakeHomesync(_told("register", changed=True), claude=STOPPED)
    with pytest.raises(SystemExit) as stopped:
        _sync(checkout, fake)
    assert stopped.value.code == 1
    assert STOPPED["message"] in capsys.readouterr().out
    assert (hooks_folder / "old.sh").exists()
    assert not (agent.directory / "settings.json").exists()


def test_a_home_that_homesync_stops_fails_a_run_with_nothing_else_to_do(
    checkout: tuple[Path, sync.AgentTarget],
    processes: dict[int, str],
    capsys: pytest.CaptureFixture[str],
) -> None:
    dotfiles, agent = checkout
    # given: a synced home that waits, with a list for older guards
    script = agent.directory / "hooks/check.sh"
    script.parent.mkdir(parents=True)
    script.write_text("x\n", encoding="utf-8")
    processes[41] = "claude.exe"
    _sync(checkout, WiringHomesync())
    path = Roots.from_env(_env(dotfiles)).retirement("claude")
    awaited = AwaitedProcesses(FILES, "older", frozenset({Process(41, "t")}))
    lists.write(path, awaited)
    # when: a person has to decide about the home first
    fake = FakeHomesync(_told("stop", changed=False), claude=STOPPED)
    with pytest.raises(SystemExit) as stopped:
        _sync(checkout, fake)
    # then: the run says so and fails, and the home and its list stay
    assert stopped.value.code == 1
    assert STOPPED["message"] in capsys.readouterr().out
    assert script.exists() and lists.read(path) == awaited


def test_a_run_that_cannot_begin_changes_no_home(
    checkout: tuple[Path, sync.AgentTarget], capsys: pytest.CaptureFixture[str]
) -> None:
    _, agent = checkout
    fake = FakeHomesync({"stopped": "the switch lock is held"})
    with pytest.raises(SystemExit) as stopped:
        _sync(checkout, fake)
    assert stopped.value.code == 1
    assert "the switch lock is held" in capsys.readouterr().out
    assert not agent.directory.exists()


def test_hooks_in_a_settings_layer_stop_the_run_before_homesync(
    checkout: tuple[Path, sync.AgentTarget],
) -> None:
    dotfiles, agent = checkout
    _write(
        dotfiles / ".claude/settings.shared.windows.json", {"settings": {"hooks": {}}}
    )
    fake = FakeHomesync()
    with pytest.raises(SystemExit):
        _sync(checkout, fake)
    assert fake.asked == [] and not agent.directory.exists()


@pytest.mark.parametrize(
    ("release", "line"),
    [
        ("", "agent-hook preview: verification unknown until sync"),
        ("unknown: not built yet", "agent-hook preview: unknown: not built yet"),
    ],
)
def test_a_preview_asks_homesync_and_changes_nothing(
    checkout: tuple[Path, sync.AgentTarget],
    capsys: pytest.CaptureFixture[str],
    release: str,
    line: str,
) -> None:
    _, agent = checkout
    fake = FakeHomesync(_told("register", changed=True, release=release))
    _preview(checkout, fake)
    out = capsys.readouterr().out
    assert line in out and "settings.json [agent-hook: register]" in out
    assert [asked["operation"] for asked in fake.asked] == ["preview"]
    assert not agent.directory.exists()


def _command(
    checkout: tuple[Path, sync.AgentTarget], fake: FakeHomesync, *args: str
) -> int:
    dotfiles, agent = checkout
    config = sync.hook_configuration(
        dotfiles,
        env=_env(dotfiles),
        all_agents=[agent],
        system="Windows",
        programs=fake,
    )
    operation, *targets = [arg for arg in args if arg != "--delete"]
    return hooks.run_command(config, operation, targets, delete="--delete" in args)


@pytest.mark.parametrize("operation", ["install", "uninstall"])
def test_install_and_uninstall_go_through_homesync(
    checkout: tuple[Path, sync.AgentTarget],
    capsys: pytest.CaptureFixture[str],
    operation: str,
) -> None:
    _, agent = checkout
    script = f'sh "{agent.directory.as_posix()}/hooks/check.sh"'
    agent.directory.mkdir(parents=True)
    _write(
        agent.directory / "settings.json",
        {"hooks": {"Stop": [{"hooks": [{"type": "command", "command": script}]}]}},
    )
    fake = FakeHomesync(_told(operation, changed=True), claude=COMMITTED)
    assert _command(checkout, fake, operation, "claude") == 0
    assert COMMITTED["message"] in capsys.readouterr().out
    assert [asked.get("operation", "apply") for asked in fake.asked] == [
        operation,
        "apply",
    ]
    fake = FakeHomesync(_told(operation, changed=True), claude=STOPPED)
    assert _command(checkout, fake, operation, "claude") == 1


def test_a_home_without_scripts_is_not_uninstalled(
    checkout: tuple[Path, sync.AgentTarget], capsys: pytest.CaptureFixture[str]
) -> None:
    fake = FakeHomesync(_told("unregister", changed=True), claude=COMMITTED)
    assert _command(checkout, fake, "uninstall", "claude") == 1
    assert "claude cannot be uninstalled" in capsys.readouterr().out
    assert [asked.get("operation", "apply") for asked in fake.asked] == ["uninstall"]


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
