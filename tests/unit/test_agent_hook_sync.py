"""Claude wiring through sync, in isolated homes and data/state directories."""

from __future__ import annotations

import json
import os
import shutil
import sys
from collections.abc import Callable
from copy import deepcopy
from dataclasses import replace
from functools import partial
from hashlib import sha256
from pathlib import Path

import pytest

sys.path.insert(0, str(Path(__file__).resolve().parents[2] / "scripts"))

if os.name == "nt":
    pytest.skip("transaction tests require POSIX", allow_module_level=True)

import agent_hook_plan as plan
import agent_hook_release as release
import agent_hook_retirement_list as lists
import agent_hook_sync as hooks
import agent_hook_wiring as wiring
from agent_hook_codex_plan import codex_guards
from agent_hook_retirement import Answer
from agent_hook_retirement_policy import GUARDS, AwaitedProcesses, Process
from agent_processes import Listed


@pytest.fixture(autouse=True)
def plain_fsync(monkeypatch: pytest.MonkeyPatch) -> None:
    """A full flush (F_FULLFSYNC) takes milliseconds on macOS; these tests pin
    what is written and in which order, not the flush (test_agent_hook_wiring
    tests it)."""
    monkeypatch.setattr(wiring, "flush", os.fsync)


import sync_agents as sync

ROOT = Path(__file__).resolve().parents[2]
CORPUS = [
    json.loads(line)
    for line in (ROOT / "tools/agent-hooks/internal/rendercorpus/render.jsonl")
    .read_text(encoding="utf-8")
    .splitlines()
]
CLAUDE_RENDER = next(
    case
    for case in CORPUS
    if case["case"] == "render/claude/darwin/default/stable/plain"
)
CODEX_RENDER = next(
    case for case in CORPUS if case["case"] == "render/codex/darwin/sh/stable/plain"
)
CODEX_LINK = CODEX_RENDER["args"][CODEX_RENDER["args"].index("--binary") + 1]


@pytest.fixture(autouse=True)
def isolated_environment(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    for variable, name in (
        ("HOME", "home"),
        ("XDG_STATE_HOME", "state"),
        ("XDG_DATA_HOME", "data"),
    ):
        monkeypatch.setenv(variable, str(tmp_path / name))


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


class FakeSource:
    def __init__(self, roots: wiring.Roots, *, available: bool = True) -> None:
        self.roots = roots
        self.available = available
        self.id = "1111111111111111"
        self.calls: list[str] = []
        self.harnesses: list[str] = []
        self.selftest_ok = True
        self.template_version = 1
        self.render_owned = True

    def evidence(self) -> plan.ReleaseEvidence:
        path = self.roots.data / "releases" / self.id / "agent-hook"
        path.parent.mkdir(parents=True, exist_ok=True)
        if not path.exists():
            path.write_bytes(b"#!/bin/sh\nexit 0\n")
            path.chmod(0o700)
        return plan.ReleaseEvidence(
            path.resolve(), self.id, sha256(path.read_bytes()).hexdigest()
        )

    def prepare(self, roots: wiring.Roots) -> hooks.ReleaseOffer:
        self.calls.append("prepare")
        return hooks.ReleaseOffer(
            self.evidence() if self.available else None,
            "" if self.available else "missing Go",
        )

    def preview(self, roots: wiring.Roots) -> hooks.ReleaseOffer:
        self.calls.append("preview")
        path = roots.data / "releases" / self.id / "agent-hook"
        if path.is_file():
            return hooks.ReleaseOffer(
                plan.ReleaseEvidence(
                    path.resolve(), self.id, sha256(path.read_bytes()).hexdigest()
                ),
                "verification unknown until sync",
            )
        return hooks.ReleaseOffer(None, "unknown: release is not built")

    def render(
        self,
        evidence: plan.ReleaseEvidence,
        link: Path,
        system: str,
        harness: str = "claude",
    ) -> release.Outcome:
        self.calls.append("render")
        self.harnesses.append(harness)
        if harness == "codex":
            fragment = json.loads(CODEX_RENDER["stdout"].replace(CODEX_LINK, str(link)))
        else:
            fragment = json.loads(CLAUDE_RENDER["stdout"])
        for blocks in fragment["hooks"].values():
            for block in blocks:
                for handler in block["hooks"]:
                    if harness != "codex":
                        handler["command"] = str(link)
                    if not self.render_owned:
                        handler["command"] = "unowned"
                    handler["timeout"] = 30 + self.template_version - 1
        return release.Outcome(stdout=json.dumps(fragment))

    def selftest(self, link: Path) -> release.Outcome:
        self.calls.append("selftest")
        return (
            release.Outcome()
            if self.selftest_ok
            else release.Outcome(1, reason="selftest failed")
        )


class RecordingDisk(hooks.PosixDisk):
    def __init__(self) -> None:
        self.renames: list[Path] = []
        self.before_rename: Callable[[Path], None] = lambda _: None

    def rename(self, source: Path, target: Path) -> None:
        self.before_rename(target)
        self.renames.append(target)
        super().rename(source, target)


@pytest.fixture
def workspace(
    tmp_path: Path,
) -> tuple[Path, sync.AgentTarget, wiring.Roots, FakeSource]:
    dotfiles = tmp_path / "dotfiles"
    dotfiles.mkdir()
    (dotfiles / "ROOT_AGENTS.md").write_text("base\n", encoding="utf-8")
    (dotfiles / ".claude").mkdir()
    agent = sync.AgentTarget(
        tmp_path / "home/.claude",
        "Claude",
        key="claude",
        receives_hooks=True,
        main_file="AGENTS.md",
    )
    roots = wiring.Roots.from_env(os.environ)
    return dotfiles, agent, roots, FakeSource(roots)


def open_session(
    workspace: tuple,
    *,
    operation: str = "sync",
    disk: hooks.PosixDisk | None = None,
    steps: wiring.Steps | None = None,
):
    dotfiles, agent, roots, source = workspace
    return hooks.open_session(
        operation,
        [sync.hook_home(dotfiles, agent, roots, "Darwin")],
        roots,
        source,
        sync.script_retirement(roots, [agent]),
        disk=disk or RecordingDisk(),
        steps=steps or wiring.NoSteps(),
        validate=lambda: sync.validate_hook_layers(dotfiles, [agent], "Darwin"),
    )


def test_first_wiring_then_noop_and_release_only_update(workspace: tuple) -> None:
    _, agent, roots, source = workspace
    disk = RecordingDisk()
    with open_session(workspace, disk=disk) as session:
        assert session.plans["claude"].plan.action == "register"
        assert session.apply_home("claude").status == "committed"
    settings = agent.directory / "settings.json"
    before = settings.read_bytes(), settings.stat().st_mtime_ns
    assert roots.link("claude").resolve() == source.evidence().path
    assert disk.renames.count(settings) == 1
    with open_session(workspace, disk=disk) as session:
        assert not session.changed
        assert session.apply_home("claude").status == "committed"
    assert (settings.read_bytes(), settings.stat().st_mtime_ns) == before
    source.id = "2222222222222222"
    with open_session(workspace, disk=disk) as session:
        assert session.plans["claude"].plan.action == "link"
        assert session.apply_home("claude").status == "committed"
    assert (settings.read_bytes(), settings.stat().st_mtime_ns) == before
    assert roots.link("claude").resolve().parent.name == source.id
    assert source.calls.count("prepare") == 3


def test_state_is_written_before_the_single_combined_settings_write(
    workspace: tuple,
) -> None:
    dotfiles, agent, _, _ = workspace
    (dotfiles / sync.SHARED_SETTINGS_FRAGMENT).write_text(
        json.dumps({"env": {"A": "1"}, "retired": {"once": {"missing": [False]}}}),
        encoding="utf-8",
    )
    disk = RecordingDisk()
    with open_session(workspace, disk=disk) as session:
        assert session.apply_home("claude").status == "committed"
    settings, state = (
        agent.directory / "settings.json",
        agent.directory / sync.SETTINGS_STATE_FILE,
    )
    assert disk.renames.count(settings) == 1
    assert disk.renames.index(state) < disk.renames.index(settings)
    assert json.loads(settings.read_bytes())["env"] == {"A": "1"}
    assert json.loads(state.read_bytes())["retired"] == ["once"]


def test_sync_mode_does_not_early_return_before_first_wiring(
    workspace: tuple, capsys: pytest.CaptureFixture[str]
) -> None:
    dotfiles, agent, roots, source = workspace
    agent.directory.mkdir(parents=True)
    (agent.directory / "AGENTS.md").write_text("base\n", encoding="utf-8")
    register_scripts(workspace)
    sync.sync_mode(
        dotfiles,
        auto_yes=True,
        agents=[agent],
        hook_source=source,
        env=dict(os.environ),
        system="Darwin",
    )
    assert roots.link("claude").resolve() == source.evidence().path
    assert "wired (1111111111111111)" in capsys.readouterr().out


@pytest.mark.parametrize("layer", ["shared", "os", "profile", "local", "retired"])
def test_hooks_in_any_settings_layer_stop_before_home_or_release_writes(
    workspace: tuple, layer: str
) -> None:
    dotfiles, agent, _, source = workspace
    path = {
        "shared": dotfiles / sync.SHARED_SETTINGS_FRAGMENT,
        "os": dotfiles / ".claude/settings.shared.macos.json",
        "profile": dotfiles / ".claude/settings.profiles/claude.json",
        "local": agent.directory / sync.MACHINE_LOCAL_SETTINGS,
        "retired": dotfiles / sync.SHARED_SETTINGS_FRAGMENT,
    }[layer]
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(
        json.dumps(
            {"retired": {"x": {"hooks": [{}]}}}
            if layer == "retired"
            else {"settings": {"hooks": {}}}
        ),
        encoding="utf-8",
    )
    with pytest.raises(SystemExit) as stopped:
        sync.sync_mode(
            dotfiles,
            auto_yes=True,
            agents=[agent],
            hook_source=source,
            env=dict(os.environ),
            system="Darwin",
        )
    assert stopped.value.code == 1
    assert source.calls == []
    assert not (agent.directory / "AGENTS.md").exists()
    assert not (agent.directory / "settings.json").exists()


def test_real_release_source_reports_missing_go_without_running_anything(
    tmp_path: Path,
) -> None:
    env = {**os.environ, "PATH": ""}
    source = hooks.GoReleaseSource(env)
    offer = source.prepare(wiring.Roots.from_env(env))
    assert offer.release is None and "Go" in offer.reason


def test_real_release_source_bounds_every_program_and_uses_supplied_roots(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    roots = wiring.Roots.from_env(os.environ)
    binary = roots.data / "releases/1234567890abcdef/agent-hook"
    binary.parent.mkdir(parents=True)
    binary.write_text(
        f"#!{sys.executable}\nimport json, sys\nfragment = json.loads({CLAUDE_RENDER['stdout']!r})\nif sys.argv[1] == 'render':\n for blocks in fragment['hooks'].values():\n  for block in blocks:\n   for hook in block['hooks']: hook['command'] = sys.argv[-1]\n print(json.dumps(fragment))\n",
        encoding="utf-8",
    )
    binary.chmod(0o700)
    checker_text = f"#!{sys.executable}\nimport sys\nif sys.argv[1] == 'build': print({str(binary)!r})\nelif sys.argv[1] == 'id': print('1234567890abcdef')\n"
    bin_dir = tmp_path / "bin"
    bin_dir.mkdir()
    go = bin_dir / "go"
    go.write_text(
        f"#!{sys.executable}\nfrom pathlib import Path\nimport sys\npath = Path(sys.argv[sys.argv.index('-o') + 1])\npath.write_text({checker_text!r}, encoding='utf-8')\npath.chmod(0o700)\n",
        encoding="utf-8",
    )
    go.chmod(0o700)
    env = {**os.environ, "PATH": str(bin_dir)}
    calls: list[tuple[list[str], float, dict]] = []
    original_run = release.run

    def record(args, *, timeout, **kwargs):
        calls.append((list(args), timeout, kwargs))
        return original_run(args, timeout=timeout, **kwargs)

    monkeypatch.setattr(release, "run", record)
    source = hooks.GoReleaseSource(env)
    offer = source.prepare(roots)
    assert offer.release is not None, offer.reason
    assert offer.release.path == binary.resolve()
    assert offer.release.sha256 == sha256(binary.read_bytes()).hexdigest()
    assert [timeout for _, timeout, _ in calls] == [300, 300, 30, 300]
    assert all(call[2]["env"]["HOME"] == env["HOME"] for call in calls)
    rendered = source.render(offer.release, roots.link("claude"), "Darwin")
    assert rendered.ok and source.selftest(binary).ok
    assert [call[1] for call in calls[-2:]] == [30, 30]
    assert all(call[2]["cwd"] == release.MODULE for call in calls)


def test_user_edit_after_planning_is_preserved_by_one_replan(workspace: tuple) -> None:
    _, agent, _, source = workspace
    with open_session(workspace) as session:
        agent.directory.mkdir(parents=True)
        (agent.directory / "settings.json").write_bytes(b'{"editor":"kept"}')
        assert session.apply_home("claude").status == "committed"
    assert (
        json.loads((agent.directory / "settings.json").read_bytes())["editor"] == "kept"
    )
    assert source.calls.count("prepare") == 1
    assert source.calls.count("render") == 2


def test_a_second_edit_stops_without_writing_the_home(workspace: tuple) -> None:
    _, agent, _, _ = workspace
    settings_path = agent.directory / "settings.json"

    class ChangingDisk(RecordingDisk):
        reads = 0

        def read_bytes(self, path: Path) -> bytes:
            raw = super().read_bytes(path)
            if path == settings_path:
                self.reads += 1
                if raw == b'{"editor":1}' and self.reads == 2:
                    path.write_bytes(b'{"editor":2}')
            return raw

    disk = ChangingDisk()
    with open_session(workspace, disk=disk) as session:
        agent.directory.mkdir(parents=True)
        settings_path.write_bytes(b'{"editor":1}')
        result = session.apply_home("claude")
    assert result.status == "stopped" and "changed while sync ran" in result.reason
    assert settings_path.read_bytes() == b'{"editor":2}'
    assert disk.renames == []


def configuration(workspace: tuple) -> hooks.HookConfiguration:
    dotfiles, agent, _, source = workspace
    return sync.hook_configuration(
        dotfiles,
        env=dict(os.environ),
        source=source,
        all_agents=[agent],
        system="Darwin",
    )


def register_scripts(workspace: tuple) -> None:
    """An unmigrated home still running its own script."""
    agent = workspace[1]
    script = agent.directory / "hooks/check.sh"
    script.parent.mkdir(parents=True, exist_ok=True)
    script.write_text("#!/bin/sh\nexit 0\n", encoding="utf-8")
    hook = {"type": "command", "command": f'bash "{script.as_posix()}"'}
    group = {"matcher": "Bash", "hooks": [hook]}
    path = agent.directory / (
        "hooks.json" if agent.receives_codex_hooks else "settings.json"
    )
    settings = json.loads(path.read_bytes()) if path.exists() else {}
    settings.setdefault("hooks", {}).setdefault("PreToolUse", []).append(group)
    path.write_text(json.dumps(settings), encoding="utf-8")


def test_uninstall_twice_sync_scripts_then_install_preserves_user_hooks(
    workspace: tuple,
) -> None:
    _, agent, roots, source = workspace
    register_scripts(workspace)
    path = agent.directory / "settings.json"
    current = json.loads(path.read_bytes())
    user = {
        "matcher": "Bash",
        "hooks": [{"type": "command", "command": "user-command"}],
    }
    other = {
        "matcher": "Bash",
        "hooks": [
            {
                "type": "command",
                "command": str(roots.link("work-a")),
                "args": ["claude", "pre"],
            }
        ],
    }
    direct = {
        "matcher": "Bash",
        "hooks": [
            {
                "type": "command",
                "command": str(source.evidence().path),
                "args": ["claude", "pre"],
            }
        ],
    }
    current["hooks"]["PreToolUse"].extend([user, other, direct])
    current["private-key"] = "kept"
    path.write_text(json.dumps(current), encoding="utf-8")
    config = configuration(workspace)
    source.available = False
    calls_before = source.calls.count("prepare")
    assert hooks.run_command(config, "uninstall", ["p"]) == 0
    assert roots.mark("claude").is_file()
    first = path.read_bytes(), path.stat().st_mtime_ns
    assert hooks.run_command(config, "uninstall", ["p"]) == 0
    assert (path.read_bytes(), path.stat().st_mtime_ns) == first
    assert source.calls.count("prepare") == calls_before
    with open_session(workspace) as session:
        assert session.plans["claude"].plan.action == "uninstalled"
        assert session.apply_home("claude").status == "committed"
    assert hooks.run_command(config, "install", ["p"]) == 1
    assert roots.mark("claude").is_file()
    source.available = True
    assert hooks.run_command(config, "install", ["p"]) == 0
    assert not roots.mark("claude").exists()
    after = json.loads(path.read_bytes())
    assert after["private-key"] == "kept"
    assert all(block in after["hooks"]["PreToolUse"] for block in (user, direct))
    # A block that runs another home's stable link is sync's by its one rule
    # (as doctor and the scripts' merge read it), so this home's replaces it.
    assert other not in after["hooks"]["PreToolUse"]


@pytest.mark.parametrize("name", ["g", "gemini", "no-such-target"])
def test_cli_refuses_targets_without_hook_wiring_before_taking_the_lock(
    workspace: tuple, name: str
) -> None:
    config = configuration(workspace)
    assert hooks.run_command(config, "install", [name]) != 0
    assert not config.roots.lock.exists()
    assert not config.roots.data.exists()


def test_gc_preserves_links_and_unowned_release_commands_and_args(
    workspace: tuple,
) -> None:
    _, agent, roots, source = workspace
    first = source.evidence()
    source.id = "2222222222222222"
    second = source.evidence()
    source.id = "3333333333333333"
    third = source.evidence()
    source.id = "4444444444444444"
    unused = source.evidence()
    wiring.switch_link(RecordingDisk(), roots.data, "unknown-key", first.path)
    agent.directory.mkdir(parents=True)
    registration = {
        "hooks": {
            "PreToolUse": [
                {
                    "hooks": [
                        {
                            "type": "command",
                            "command": f"'{second.path}' run",
                            "args": [str(third.path)],
                            "async": True,
                        }
                    ]
                }
            ]
        }
    }
    (agent.directory / "settings.json").write_text(
        json.dumps(registration), encoding="utf-8"
    )
    config = configuration(workspace)
    assert hooks.run_command(config, "gc", []) == 0
    assert unused.path.is_file()
    assert hooks.run_command(config, "gc", [], delete=True) == 0
    assert not unused.path.parent.exists()
    assert all(item.path.is_file() for item in (first, second, third))
    assert source.calls == []


def test_preview_uses_only_id_and_existing_releases_and_writes_nothing(
    workspace: tuple, capsys: pytest.CaptureFixture[str]
) -> None:
    dotfiles, agent, roots, source = workspace
    disk = RecordingDisk()
    sync.preview_mode(
        dotfiles,
        agents=[agent],
        hook_source=source,
        env=dict(os.environ),
        system="Darwin",
        hook_disk=disk,
    )
    assert source.calls == ["preview"]
    assert disk.renames == []
    assert not roots.lock.exists()
    assert not roots.data.exists()
    assert not agent.directory.exists()
    assert "unknown" in capsys.readouterr().out


@pytest.mark.parametrize("override", [False, True])
def test_only_an_override_deletes_what_a_wired_home_alone_has(
    workspace: tuple, capsys: pytest.CaptureFixture[str], override: bool
) -> None:
    dotfiles, agent, _, source = workspace
    own = agent.directory / "agents/mine.md"
    own.parent.mkdir(parents=True)
    own.write_text("mine\n", encoding="utf-8")
    for run in (sync.preview_mode, partial(sync.sync_mode, auto_yes=True)):
        run(
            dotfiles,
            agents=[agent],
            override=override,
            hook_source=source,
            env=dict(os.environ),
            system="Darwin",
        )
        assert ("agents/mine.md [TARGET-ONLY → kept" in capsys.readouterr().out) != (
            override
        )
    assert own.exists() != override


@pytest.mark.parametrize("name", ["settings.json", "settings.json.before-guards"])
def test_gc_keeps_a_release_named_only_by_an_account(
    workspace: tuple, name: str
) -> None:
    _, _, _, source = workspace
    source.id = "abcdeffedcba1111"
    keep = source.evidence()
    source.id = "2222222222222222"
    unused = source.evidence()
    config = configuration(workspace)
    home = Path.home() / ".claude-accounts/one"
    home.mkdir(parents=True)
    settings = home / name
    command = keep.path.parent.with_name(keep.path.parent.name.upper()) / keep.path.name
    raw = json.dumps({"command": str(command)}).encode()
    settings.write_bytes(raw)

    assert hooks.run_command(config, "gc", [], delete=True) == 0
    assert keep.path.is_file()
    assert not unused.path.parent.exists()
    assert settings.read_bytes() == raw


def test_gc_keeps_a_release_during_account_restore(workspace: tuple) -> None:
    _, _, roots, source = workspace
    keep = source.evidence()
    home = Path.home() / ".claude-accounts/one"
    settings = home / "settings.json"
    backup = home / "settings.json.before-guards"

    class RestoringDisk(RecordingDisk):
        def entries(self, path: Path) -> list[Path]:
            if path == roots.data / "current" and not home.exists():
                home.mkdir(parents=True)
                settings.write_bytes(b"{}")
                backup.write_bytes(json.dumps({"command": str(keep.path)}).encode())
            return super().entries(path)

        def read_bytes(self, path: Path) -> bytes:
            content = super().read_bytes(path)
            if path == settings:
                backup.replace(settings)
            return content

    assert (
        hooks.run_command(
            configuration(workspace), "gc", [], delete=True, disk=RestoringDisk()
        )
        == 0
    )
    assert json.loads(settings.read_bytes())["command"] == str(keep.path)
    assert keep.path.is_file()


def test_gc_rechecks_for_an_account_created_after_listing(workspace: tuple) -> None:
    _, _, roots, source = workspace
    keep = source.evidence()

    class NewAccount(RecordingDisk):
        def entries(self, path: Path) -> list[Path]:
            if path == roots.data / "current":
                home = Path.home() / ".claude-accounts/one"
                if not home.exists():
                    home.mkdir(parents=True)
                    (home / "settings.json").write_bytes(str(keep.path).encode())
            return super().entries(path)

    assert (
        hooks.run_command(
            configuration(workspace), "gc", [], delete=True, disk=NewAccount()
        )
        == 0
    )
    assert keep.path.is_file()


@pytest.mark.parametrize("where", ["root", "home", "settings", "backup"])
def test_gc_stops_before_deleting_when_an_account_is_linked(
    workspace: tuple, where: str
) -> None:
    _, _, _, source = workspace
    release = source.evidence()
    root = Path.home() / ".claude-accounts"
    home = root / "one"
    link = {
        "root": root,
        "home": home,
        "settings": home / "settings.json",
        "backup": home / "settings.json.before-guards",
    }[where]
    link.parent.mkdir(parents=True)
    link.symlink_to("missing")

    assert hooks.run_command(configuration(workspace), "gc", [], delete=True) == 1
    assert release.path.is_file()


def test_gc_rechecks_a_link_that_moves_after_listing(workspace: tuple) -> None:
    _, _, roots, source = workspace
    first = source.evidence()
    source.id = "2222222222222222"
    keep = source.evidence()
    wiring.switch_link(RecordingDisk(), roots.data, "claude", first.path)

    class MovingDisk(RecordingDisk):
        reads = 0

        def entries(self, path: Path) -> list[Path]:
            if path == roots.data / "current":
                self.reads += 1
                if self.reads == 2:
                    wiring.switch_link(RecordingDisk(), roots.data, "claude", keep.path)
            return super().entries(path)

    assert (
        hooks.run_command(
            configuration(workspace), "gc", [], delete=True, disk=MovingDisk()
        )
        == 0
    )
    assert keep.path.is_file()


def test_gc_reads_every_release_named_by_a_journal(workspace: tuple) -> None:
    _, agent, roots, source = workspace
    evidence = []
    for number in range(1, 6):
        source.id = f"{number:016x}"
        evidence.append(source.evidence())
    agent.directory.mkdir(parents=True)
    old_settings = json.dumps(
        {
            "hooks": {
                "PreToolUse": [
                    {
                        "hooks": [
                            {
                                "command": str(evidence[2].path),
                                "args": [str(evidence[3].path)],
                            }
                        ]
                    }
                ]
            }
        }
    ).encode()
    new_settings = json.dumps(
        {"hooks": {"PreToolUse": [{"hooks": [{"command": str(evidence[4].path)}]}]}}
    ).encode()
    journal = wiring.Journal(
        "claude",
        "register",
        "link",
        wiring.Release(evidence[0].path, evidence[0].id, evidence[0].sha256),
        wiring.LinkChange(
            roots.link("claude"), str(evidence[1].path), str(evidence[0].path)
        ),
        wiring.FileChange(
            agent.directory / "settings.json", old_settings, new_settings
        ),
        wiring.MarkChange(roots.mark("claude"), False, False),
    )
    wiring.write_journal(RecordingDisk(), roots.journal("claude"), journal)
    found = hooks.release_references(roots, RecordingDisk(), [])
    assert found == {item.path for item in evidence}


def test_install_with_equal_registration_moves_only_the_mark(workspace: tuple) -> None:
    _, agent, roots, _ = workspace
    with open_session(workspace) as session:
        assert session.apply_home("claude").status == "committed"
    mark = roots.mark("claude")
    mark.parent.mkdir(parents=True)
    mark.write_bytes(b"")
    settings = agent.directory / "settings.json"
    before = settings.read_bytes(), settings.stat().st_mtime_ns
    disk = RecordingDisk()
    with open_session(workspace, operation="install", disk=disk) as session:
        assert session.plans["claude"].plan.settings is plan.UNCHANGED
        assert session.apply_home("claude").status == "committed"
    assert (settings.read_bytes(), settings.stat().st_mtime_ns) == before
    assert settings not in disk.renames
    assert roots.link("claude") not in disk.renames
    assert not mark.exists()


@pytest.mark.parametrize("foreign_hooks", [False, True])
def test_a_journaled_change_abandons_without_replanning_after_file_edit(
    workspace: tuple, foreign_hooks: bool
) -> None:
    _, agent, roots, source = workspace
    foreign = b'{"hooks":{"editor":[]}}' if foreign_hooks else b'{"editor":"keep"}'

    class EditingSteps:
        def before(self, key: str, stage: str) -> None:
            if stage == "file":
                (agent.directory / "settings.json").write_bytes(foreign)

    with open_session(workspace, steps=EditingSteps()) as session:
        result = session.apply_home("claude")
    assert result.status == "abandoned"
    assert (agent.directory / "settings.json").read_bytes() == foreign
    assert source.calls.count("render") == 1
    assert roots.link("claude").is_symlink()
    assert not roots.journal("claude").exists()


@pytest.mark.parametrize("selftest_ok", [False, True])
def test_other_settings_edits_survive_verify_and_restore(
    workspace: tuple, selftest_ok: bool
) -> None:
    dotfiles, agent, roots, source = workspace
    agent.directory.mkdir(parents=True)
    settings = agent.directory / "settings.json"
    settings.write_bytes(b'{"hooks":{"user":[]},"old":1}')
    (dotfiles / sync.SHARED_SETTINGS_FRAGMENT).write_text(
        json.dumps({"env": {"NEW": "yes"}, "retired": {"once": {"absent": [True]}}}),
        encoding="utf-8",
    )
    source.selftest_ok = selftest_ok

    class EditingSteps:
        def before(self, key: str, stage: str) -> None:
            if stage == "verify":
                current = json.loads(settings.read_bytes())
                current["editor"] = "kept"
                settings.write_text(json.dumps(current), encoding="utf-8")

    with open_session(workspace, steps=EditingSteps()) as session:
        result = session.apply_home("claude")
    assert result.status == ("committed" if selftest_ok else "restored")
    current = json.loads(settings.read_bytes())
    assert current["editor"] == "kept" and current["env"] == {"NEW": "yes"}
    assert json.loads((agent.directory / sync.SETTINGS_STATE_FILE).read_bytes())[
        "retired"
    ] == ["once"]
    assert not roots.journal("claude").exists()


def test_a_hooks_edit_stops_with_the_journal_kept(workspace: tuple) -> None:
    _, agent, roots, _ = workspace

    class EditingSteps:
        def before(self, key: str, stage: str) -> None:
            if stage == "verify":
                (agent.directory / "settings.json").write_bytes(
                    b'{"hooks":{"editor":[]}}'
                )

    with open_session(workspace, steps=EditingSteps()) as session:
        result = session.apply_home("claude")
    assert result.status == "stopped" and "file.hooks" in result.reason
    assert roots.journal("claude").is_file()


def test_state_only_sync_records_absent_migrations_and_preserves_a_later_value(
    workspace: tuple,
) -> None:
    dotfiles, agent, _, _ = workspace
    with open_session(workspace) as session:
        assert session.apply_home("claude").status == "committed"
    settings = agent.directory / "settings.json"
    before = settings.read_bytes(), settings.stat().st_mtime_ns
    (dotfiles / sync.SHARED_SETTINGS_FRAGMENT).write_text(
        json.dumps({"retired": {"once": {"old": [False]}}}), encoding="utf-8"
    )
    disk = RecordingDisk()
    with open_session(workspace, disk=disk) as session:
        assert session.changed and session.plans["claude"].plan.action == "nothing"
        assert session.apply_home("claude").status == "committed"
    assert (settings.read_bytes(), settings.stat().st_mtime_ns) == before
    assert disk.renames == [agent.directory / sync.SETTINGS_STATE_FILE]
    current = json.loads(settings.read_bytes())
    current["old"] = False
    settings.write_text(json.dumps(current), encoding="utf-8")
    with open_session(workspace) as session:
        assert not session.changed
        assert session.apply_home("claude").status == "committed"
    assert json.loads(settings.read_bytes())["old"] is False


def test_keep_preserves_the_entire_file_when_no_release_is_available(
    workspace: tuple,
) -> None:
    _, agent, _, source = workspace
    with open_session(workspace) as session:
        assert session.apply_home("claude").status == "committed"
    settings = agent.directory / "settings.json"
    current = json.loads(settings.read_bytes())
    user = {
        "matcher": "Bash",
        "hooks": [{"type": "command", "command": "user-after-owned"}],
    }
    current["hooks"]["PreToolUse"].append(user)
    settings.write_text(json.dumps(current, separators=(",", ":")), encoding="utf-8")
    before = settings.read_bytes(), settings.stat().st_mtime_ns
    source.available = False
    disk = RecordingDisk()
    with open_session(workspace, disk=disk) as session:
        assert session.plans["claude"].plan.action == "keep"
        assert not session.changed
        assert session.apply_home("claude").status == "committed"
    assert (settings.read_bytes(), settings.stat().st_mtime_ns) == before
    assert disk.renames == []


def test_changed_template_registers_again_without_moving_the_link(
    workspace: tuple,
) -> None:
    _, agent, roots, source = workspace
    with open_session(workspace) as session:
        assert session.apply_home("claude").status == "committed"
    source.template_version = 2
    disk = RecordingDisk()
    with open_session(workspace, disk=disk) as session:
        assert session.plans["claude"].plan.action == "register"
        assert session.apply_home("claude").status == "committed"
    assert roots.link("claude") not in disk.renames
    assert disk.renames.count(agent.directory / "settings.json") == 1


def test_a_moved_link_is_planned_again_from_its_new_target(workspace: tuple) -> None:
    _, _, roots, source = workspace
    source.id = "2222222222222222"
    other = source.evidence()
    source.id = "1111111111111111"
    with open_session(workspace) as session:
        wiring.switch_link(RecordingDisk(), roots.data, "claude", other.path)
        result = session.apply_home("claude")
        assert session.plans["claude"].facts.target == str(other.path)
    assert result.status == "committed"
    assert roots.link("claude").resolve() == source.evidence().path
    assert source.calls.count("prepare") == 1


def test_uninstall_and_install_do_not_apply_shared_settings_or_retirements(
    workspace: tuple,
) -> None:
    dotfiles, agent, _, _ = workspace
    register_scripts(workspace)
    state = agent.directory / sync.SETTINGS_STATE_FILE
    state.write_bytes(b'{ "retired":[], "private":true }')
    settings = agent.directory / "settings.json"
    current = json.loads(settings.read_bytes())
    current.update({"env": {"PRIVATE": "yes"}, "old": False, "language": "ja"})
    settings.write_text(json.dumps(current), encoding="utf-8")
    (dotfiles / sync.SHARED_SETTINGS_FRAGMENT).write_text(
        json.dumps(
            {
                "env": {"REPLACED": "no"},
                "settings": {"language": "en"},
                "retired": {"once": {"old": [False]}},
            }
        ),
        encoding="utf-8",
    )
    before = {key: value for key, value in current.items() if key != "hooks"}
    state_before = state.read_bytes(), state.stat().st_mtime_ns
    for operation in ("uninstall", "install"):
        assert hooks.run_command(configuration(workspace), operation, ["p"]) == 0
        assert {
            key: value
            for key, value in json.loads(settings.read_bytes()).items()
            if key != "hooks"
        } == before
        assert (state.read_bytes(), state.stat().st_mtime_ns) == state_before


def test_third_party_hook_files_and_blocks_survive_the_full_cycle(
    workspace: tuple,
) -> None:
    _, agent, _, _ = workspace
    (agent.directory / "hooks").mkdir(parents=True)
    script = agent.directory / "hooks/herdr.py"
    script.write_text("# installed by herdr\n", encoding="utf-8")
    block = {
        "matcher": "Bash",
        "hooks": [{"type": "command", "command": f'python "{script}"'}],
    }
    settings = agent.directory / "settings.json"
    settings.write_text(
        json.dumps({"hooks": {"PreToolUse": [block]}}), encoding="utf-8"
    )
    register_scripts(workspace)
    for operation in ("uninstall", "install"):
        assert hooks.run_command(configuration(workspace), operation, ["p"]) == 0
        assert block in json.loads(settings.read_bytes())["hooks"]["PreToolUse"]
        assert script.read_text(encoding="utf-8") == "# installed by herdr\n"


def test_crashed_change_is_recovered_before_preparing_a_release_and_the_sessions_link_stays(
    workspace: tuple,
) -> None:
    _, agent, roots, source = workspace
    settings = agent.directory / "settings.json"
    session_command = agent.directory.parent / "session-command"

    class CrashDisk(RecordingDisk):
        def fsync_directory(self, path: Path) -> None:
            super().fsync_directory(path)
            if path == agent.directory and settings.exists():
                command = json.loads(settings.read_bytes())["hooks"]["PreToolUse"][0][
                    "hooks"
                ][0]["command"]
                session_command.write_text(command, encoding="utf-8")
                os._exit(0)

    child = os.fork()
    if child == 0:
        try:
            with open_session(workspace, disk=CrashDisk()) as session:
                session.apply_home("claude")
        finally:
            os._exit(91)
    _, status = os.waitpid(child, 0)
    assert os.waitstatus_to_exitcode(status) == 0
    assert wiring.read_journal(RecordingDisk(), roots.journal("claude")).stage == "file"
    source.available = False
    with open_session(workspace) as session:
        assert session.recovered
        assert (
            source.calls[0] == "prepare"
        )  # No selftest is needed while restoring stage=file.
    # The file the change created stays, without hooks: a restore puts back
    # the old hooks value (none) and keeps the rest.
    assert "hooks" not in json.loads(settings.read_bytes())
    command = session_command.read_text(encoding="utf-8")
    assert release.run(
        [command, "claude", "pre", "--hook", "rtk"], env=dict(os.environ), timeout=2
    ).ok
    assert roots.link("claude").is_symlink()


def test_recovery_stop_prevents_release_preparation_and_gc_deletion(
    workspace: tuple,
) -> None:
    config = configuration(workspace)
    unused = workspace[3].evidence()
    config.roots.state.mkdir(parents=True)
    journal = config.roots.journal("claude")
    journal.write_bytes(b"{")
    assert hooks.run_command(config, "gc", [], delete=True) == 1
    assert unused.path.is_file() and journal.read_bytes() == b"{"
    assert workspace[3].calls == []


def test_two_entries_use_the_same_lock_before_preparing_a_release(
    workspace: tuple,
) -> None:
    with open_session(workspace):
        child = os.fork()
        if child == 0:
            try:
                with (
                    pytest.raises(wiring.LockBusy),
                    hooks.open_session(
                        "uninstall",
                        [],
                        workspace[2],
                        workspace[3],
                        sync.script_retirement(workspace[2], []),
                        wait_limit=0.03,
                    ),
                ):
                    os._exit(92)
                os._exit(0)
            finally:
                os._exit(93)
        _, status = os.waitpid(child, 0)
    assert os.waitstatus_to_exitcode(status) == 0


def test_gc_reads_codex_registrations_independently_of_ownership(
    workspace: tuple,
) -> None:
    dotfiles, agent, _, source = workspace
    direct = source.evidence()
    codex = sync.AgentTarget(
        agent.directory.parent / ".codex",
        "Codex",
        key="codex",
        receives_codex_hooks=True,
    )
    codex.directory.mkdir(parents=True)
    (codex.directory / "hooks.json").write_text(
        json.dumps(
            {
                "hooks": {
                    "PreToolUse": [
                        {
                            "hooks": [
                                {
                                    "command": f"'{direct.path}' codex pre",
                                    "commandWindows": "user-owned",
                                }
                            ]
                        }
                    ]
                }
            }
        ),
        encoding="utf-8",
    )
    config = sync.hook_configuration(
        dotfiles,
        env=dict(os.environ),
        source=source,
        all_agents=[agent, codex],
        system="Darwin",
    )
    assert hooks.run_command(config, "gc", [], delete=True) == 0
    assert direct.path.is_file()


def test_unowned_render_falls_back_to_scripts_and_keeps_a_previously_wired_home(
    workspace: tuple,
) -> None:
    _, agent, roots, source = workspace
    source.render_owned = False
    with open_session(workspace) as session:
        assert session.plans["claude"].plan.action == "scripts"
        assert session.apply_home("claude").status == "committed"
    assert not roots.link("claude").exists()
    source.render_owned = True
    with open_session(workspace) as session:
        assert session.apply_home("claude").status == "committed"
    before = (agent.directory / "settings.json").read_bytes()
    source.render_owned = False
    with open_session(workspace) as session:
        assert session.plans["claude"].plan.action == "keep"
        assert session.apply_home("claude").status == "committed"
    assert (agent.directory / "settings.json").read_bytes() == before


def test_preview_of_an_existing_release_still_does_not_lock_or_write(
    workspace: tuple, capsys: pytest.CaptureFixture[str]
) -> None:
    dotfiles, agent, roots, source = workspace
    source.evidence()
    disk = RecordingDisk()
    sync.preview_mode(
        dotfiles,
        agents=[agent],
        hook_source=source,
        env=dict(os.environ),
        system="Darwin",
        hook_disk=disk,
    )
    assert source.calls == ["preview", "render"]
    assert not roots.lock.exists() and not agent.directory.exists()
    assert disk.renames == []
    assert "unknown" in capsys.readouterr().out


def test_cli_parser_passes_only_explicit_scratch_configuration(
    workspace: tuple,
) -> None:
    register_scripts(workspace)
    config = configuration(workspace)
    assert hooks.main(["uninstall", "p"], configure=lambda _: config) == 0
    assert config.roots.mark("claude").exists()


def test_the_real_command_entry_uninstalls_only_in_explicit_scratch_homes(
    workspace: tuple,
) -> None:
    dotfiles, _, roots, _ = workspace
    register_scripts(workspace)
    outcome = release.run(
        [
            sys.executable,
            str(ROOT / "scripts/agent_hook_sync.py"),
            "uninstall",
            "p",
            "--dotfiles",
            str(dotfiles),
        ],
        env=dict(os.environ),
        cwd=ROOT,
        timeout=5,
    )
    assert outcome.ok, outcome.reason or outcome.stderr
    assert roots.mark("claude").is_file()
    assert not roots.link("claude").exists()


def test_a_home_that_stops_lets_the_others_sync_then_the_run_fails(
    workspace: tuple, tmp_path: Path, capsys: pytest.CaptureFixture[str]
) -> None:
    dotfiles, agent, roots, source = workspace
    work = sync.AgentTarget(
        tmp_path / "home/.claude-work-a",
        "Claude work-a",
        key="work-a",
        receives_hooks=True,
        main_file="AGENTS.md",
    )
    # given work-a uninstalled, yet wired (the state that stops), and claude
    # not yet wired, listed after it
    with open_session(workspace) as session:
        assert session.apply_home("claude").status == "committed"
    wired = (agent.directory / "settings.json").read_bytes()
    work.directory.mkdir(parents=True)
    (work.directory / "settings.json").write_bytes(
        wired.replace(b"/current/claude/", b"/current/work-a/")
    )
    roots.mark("work-a").parent.mkdir(parents=True, exist_ok=True)
    roots.mark("work-a").write_bytes(b"")
    (agent.directory / "settings.json").unlink()
    # when sync runs both
    with pytest.raises(SystemExit) as exit_info:
        sync.sync_mode(
            dotfiles,
            auto_yes=True,
            agents=[work, agent],
            hook_source=source,
            env=dict(os.environ),
            system="Darwin",
        )
    # then claude is wired anyway, work-a is left as it was, and the run fails
    out = capsys.readouterr().out
    assert exit_info.value.code == 1
    assert "agent-hook: work-a stopped: uninstalled, yet wired" in out
    assert "agent-hook: claude wired (1111111111111111)" in out
    assert (agent.directory / "settings.json").is_file()
    assert (work.directory / "settings.json").read_bytes() == wired.replace(
        b"/current/claude/", b"/current/work-a/"
    )


class FailingClaudeSelftest(FakeSource):
    """A release whose selftest fails through claude's link only."""

    def selftest(self, link: Path) -> release.Outcome:
        if link == self.roots.link("claude"):
            self.calls.append("selftest")
            return release.Outcome(1, reason="selftest failed")
        return super().selftest(link)


class EditBeforeTheFileStep:
    """Another program writes claude's settings.json just before the file step."""

    def __init__(self, path: Path) -> None:
        self.path = path

    def before(self, key: str, stage: str) -> None:
        if key == "claude" and stage == "file":
            settings = json.loads(self.path.read_bytes())
            settings["editorMode"] = "vim"
            self.path.write_text(json.dumps(settings), encoding="utf-8")


@pytest.mark.parametrize("failure", ["verify fails", "settings edited"])
def test_a_home_whose_change_did_not_commit_keeps_the_scripts_it_registers(
    workspace: tuple,
    tmp_path: Path,
    capsys: pytest.CaptureFixture[str],
    failure: str,
) -> None:
    dotfiles, agent, roots, _ = workspace
    work = sync.AgentTarget(
        tmp_path / "home/.claude-work-a",
        "Claude work-a",
        key="work-a",
        receives_hooks=True,
        main_file="AGENTS.md",
    )
    register_scripts(workspace)
    settings = agent.directory / "settings.json"
    registered = json.loads(settings.read_bytes())["hooks"]
    assert "/hooks/check.sh" in json.dumps(registered)
    assert (agent.directory / "hooks/check.sh").is_file()
    # when sync wires claude and work-a, and claude's change does not commit
    source = FailingClaudeSelftest(roots)
    steps = EditBeforeTheFileStep(settings) if failure == "settings edited" else None
    with pytest.raises(SystemExit) as exit_info:
        sync.sync_mode(
            dotfiles,
            auto_yes=True,
            agents=[agent, work],
            hook_source=source if failure == "verify fails" else FakeSource(roots),
            env=dict(os.environ),
            system="Darwin",
            hook_steps=steps,
        )
    # then claude keeps today's registration and the script it names, work-a
    # is wired, and the run fails
    out = capsys.readouterr().out
    assert exit_info.value.code == 1
    assert json.loads(settings.read_bytes())["hooks"] == registered
    assert (agent.directory / "hooks/check.sh").is_file(), out
    assert "agent-hook: work-a wired (1111111111111111)" in out
    if failure == "verify fails":
        assert "agent-hook: claude restored: " in out
    else:
        assert json.loads(settings.read_bytes())["editorMode"] == "vim"
        assert "agent-hook: claude stopped: " in out


# ---- review round 1 (PR 3d.1): the independent review's findings ----


def _work_a(tmp_path: Path) -> sync.AgentTarget:
    return sync.AgentTarget(
        tmp_path / "home/.claude-work-a",
        "Claude work-a",
        key="work-a",
        receives_hooks=True,
        main_file="AGENTS.md",
    )


@pytest.mark.parametrize("broken", ["settings JSON", "a file at the link"])
def test_a_home_whose_state_cannot_be_read_stops_alone(
    workspace: tuple,
    tmp_path: Path,
    capsys: pytest.CaptureFixture[str],
    broken: str,
) -> None:
    dotfiles, agent, roots, source = workspace
    work = _work_a(tmp_path)
    # given work-a's state unreadable, listed before claude
    work.directory.mkdir(parents=True)
    if broken == "settings JSON":
        (work.directory / "settings.json").write_text("{not json", encoding="utf-8")
    else:
        roots.link("work-a").parent.mkdir(parents=True)
        roots.link("work-a").write_bytes(b"not a link")
    # when sync runs both, then work-a stops, claude is wired, and the run fails
    with pytest.raises(SystemExit) as exit_info:
        sync.sync_mode(
            dotfiles,
            auto_yes=True,
            agents=[work, agent],
            hook_source=source,
            env=dict(os.environ),
            system="Darwin",
        )
    out = capsys.readouterr().out
    assert exit_info.value.code == 1
    assert "agent-hook: work-a stopped: " in out
    assert "agent-hook: claude wired (1111111111111111)" in out


def test_a_retired_block_in_a_wired_home_is_dropped(workspace: tuple) -> None:
    _, agent, _, _ = workspace
    with open_session(workspace) as session:
        assert session.apply_home("claude").status == "committed"
    path = agent.directory / "settings.json"
    settings = json.loads(path.read_bytes())
    wired = deepcopy(settings["hooks"])
    # given rtk's own hook added back, which agent-hook's rtk hook replaces
    rtk = {
        "matcher": "Bash",
        "hooks": [{"type": "command", "command": "rtk hook claude"}],
    }
    settings["hooks"]["PreToolUse"].append(rtk)
    path.write_text(json.dumps(settings), encoding="utf-8")
    # when sync runs, then it drops that block, so rtk does not run twice
    with open_session(workspace) as session:
        assert session.plans["claude"].plan.action == "register"
        assert session.apply_home("claude").status == "committed"
    assert json.loads(path.read_bytes())["hooks"] == wired


@pytest.mark.parametrize(
    "command",
    [
        '"$HOME/.local/share/dotfiles/agent-hooks/releases/{id}/agent-hook" claude pre',
        "~/.local/share/dotfiles/agent-hooks/releases/{id}/agent-hook claude pre",
        "'dotfiles/agent-hooks/releases/{id}/agent-hook' claude pre",
        "cd ~ && .local/share/dotfiles/agent-hooks/releases/{id}/agent-hook post",
    ],
)
def test_gc_keeps_a_release_a_block_names_through_the_shell(
    workspace: tuple, command: str
) -> None:
    _, agent, _, source = workspace
    # given a user's block that names a release with $HOME, ~, or a relative path
    named = source.evidence()
    agent.directory.mkdir(parents=True)
    block = {"type": "command", "command": command.format(id=named.id)}
    (agent.directory / "settings.json").write_text(
        json.dumps({"hooks": {"PreToolUse": [{"hooks": [block]}]}}), encoding="utf-8"
    )
    # when gc deletes, then that release stays: the shell reaches it
    assert hooks.run_command(configuration(workspace), "gc", [], delete=True) == 0
    assert named.path.is_file()


def test_a_recovery_is_printed_and_is_no_nothing_to_do(
    workspace: tuple, capsys: pytest.CaptureFixture[str]
) -> None:
    dotfiles, agent, roots, source = workspace
    agent.directory.mkdir(parents=True)
    (agent.directory / "AGENTS.md").write_text("base\n", encoding="utf-8")

    class CrashAtVerify:
        def before(self, key: str, stage: str) -> None:
            if stage == "verify":
                os._exit(0)

    # given a change that crashed at verify, with every file already in place
    register_scripts(workspace)
    child = os.fork()
    if child == 0:
        try:
            with open_session(workspace, steps=CrashAtVerify()) as session:
                session.apply_home("claude")
        finally:
            os._exit(91)
    _, status = os.waitpid(child, 0)
    assert os.waitstatus_to_exitcode(status) == 0
    assert roots.journal("claude").is_file()
    capsys.readouterr()
    # when sync runs, then it says what recovery did, and does not claim that
    # nothing was to do
    sync.sync_mode(
        dotfiles,
        auto_yes=True,
        agents=[agent],
        hook_source=source,
        env=dict(os.environ),
        system="Darwin",
    )
    out = capsys.readouterr().out
    assert "agent-hook: claude recovered: committed" in out
    assert "already in sync" not in out
    assert not roots.journal("claude").exists()


@pytest.mark.parametrize("changed", ["mark", "state"])
def test_a_mark_or_state_changed_after_planning_is_planned_again(
    workspace: tuple, changed: str
) -> None:
    _, agent, roots, source = workspace
    with open_session(workspace) as session:
        assert session.apply_home("claude").status == "committed"
    first = roots.link("claude").resolve()
    # given a plan to move the link to a new release
    source.id = "2222222222222222"
    with open_session(workspace) as session:
        assert session.plans["claude"].plan.action == "link"
        planned = []
        read_plan = session.read_plan

        def counting(home: hooks.HookHome) -> hooks.PlannedHome:
            planned.append(home.key)
            return read_plan(home)

        session.read_plan = counting  # type: ignore[method-assign]
        # when another program changes the mark or the state file before the write
        if changed == "mark":
            roots.mark("claude").parent.mkdir(parents=True, exist_ok=True)
            roots.mark("claude").write_bytes(b"")
        else:
            (agent.directory / "settings.sync-state.json").write_text(
                '{"retired": ["someone-else"]}', encoding="utf-8"
            )
        result = session.apply_home("claude")
    # then the home is planned again from what is there now
    assert planned == ["claude"]
    if changed == "mark":
        # uninstalled, yet wired: it stops, and the link stays where it was
        assert result.status == "stopped"
        assert roots.link("claude").resolve() == first
    else:
        assert result.status == "committed"


def test_a_register_journals_the_mark_as_absent(workspace: tuple) -> None:
    _, _, roots, _ = workspace

    class CrashAtFile:
        def before(self, key: str, stage: str) -> None:
            if stage == "file":
                os._exit(0)

    child = os.fork()
    if child == 0:
        try:
            with open_session(workspace, steps=CrashAtFile()) as session:
                session.apply_home("claude")
        finally:
            os._exit(91)
    _, status = os.waitpid(child, 0)
    assert os.waitstatus_to_exitcode(status) == 0
    # the mark does not change in a register; its journal still names its
    # state, absent before and after, so every step checks it
    journal = wiring.read_journal(RecordingDisk(), roots.journal("claude"))
    assert journal.kind == "register"
    assert journal.mark == wiring.MarkChange(roots.mark("claude"), False, False)


@pytest.mark.parametrize(
    ("settings", "why"),
    [
        ("wired", "settings.json registers no script, so nothing would guard it"),
        (None, "settings.json registers no script, so nothing would guard it"),
        ("[]", "cannot read the home's state: settings must be a JSON object"),
        (
            '{"hooks": []}',
            "cannot read the home's state: settings.json: hooks must be an object",
        ),
    ],
    ids=["wired", "no settings", "not an object", "hooks of another shape"],
)
def test_a_home_that_no_script_would_guard_is_not_uninstalled(
    workspace: tuple,
    capsys: pytest.CaptureFixture[str],
    settings: str | None,
    why: str,
) -> None:
    _, agent, roots, _ = workspace
    path = agent.directory / "settings.json"
    if settings == "wired":
        with open_session(workspace) as session:
            assert session.apply_home("claude").status == "committed"
    elif settings is not None:
        path.parent.mkdir(parents=True)
        path.write_text(settings, encoding="utf-8")
    before = path.read_bytes() if path.exists() else None
    capsys.readouterr()
    assert hooks.run_command(configuration(workspace), "uninstall", ["p"]) == 1
    told = capsys.readouterr().out
    assert told == f"agent-hook: stopped: claude cannot be uninstalled: {why}\n"
    assert (path.read_bytes() if path.exists() else None) == before
    assert not roots.mark("claude").exists()


# ---- review round 2 (PR 3d.1) ----


@pytest.mark.parametrize(
    "command",
    [
        'cd "$XDG_DATA_HOME/dotfiles/agent-hooks" && ./releases/{id}/agent-hook claude pre',
        "cd ~/.local/share/dotfiles/agent-hooks/releases/{id} && ./agent-hook claude pre",
        "R={id}; exec ~/.local/share/dotfiles/agent-hooks/releases/$R/agent-hook",
    ],
)
def test_gc_keeps_a_release_whose_id_a_block_names_anywhere(
    workspace: tuple, command: str
) -> None:
    _, agent, _, source = workspace
    named = source.evidence()
    agent.directory.mkdir(parents=True)
    block = {"type": "command", "command": command.format(id=named.id)}
    (agent.directory / "settings.json").write_text(
        json.dumps({"hooks": {"PreToolUse": [{"hooks": [block]}]}}), encoding="utf-8"
    )
    assert hooks.run_command(configuration(workspace), "gc", [], delete=True) == 0
    assert named.path.is_file()


def test_gc_keeps_a_release_named_in_a_member_sync_does_not_read(
    workspace: tuple,
) -> None:
    _, agent, _, source = workspace
    named = source.evidence()
    agent.directory.mkdir(parents=True)
    block = {
        "type": "command",
        "command": "true",
        "commandWindows": f"C:\\data\\dotfiles\\agent-hooks\\releases\\{named.id}\\agent-hook.exe",
    }
    (agent.directory / "settings.json").write_text(
        json.dumps({"hooks": {"PreToolUse": [{"hooks": [block]}]}}), encoding="utf-8"
    )
    assert hooks.run_command(configuration(workspace), "gc", [], delete=True) == 0
    assert named.path.is_file()


@pytest.mark.parametrize(
    "settings,state",
    [
        ('{"hooks": null}', None),
        ('{"hooks": []}', None),
        ('{"hooks": {"PreToolUse": {"a": 1}}}', None),
        ('{"hooks": {"PreToolUse": null}}', None),
        ('{"hooks": {"PreToolUse": ["not a block"]}}', None),
        ('{"hooks": {"PreToolUse": [{"hooks": "not a list"}]}}', None),
        ('{"hooks": {"PreToolUse": [{"hooks": [1]}]}}', None),
        ('{"hooks": {"PreToolUse": [{"hooks": [{"command": null}]}]}}', None),
        ('{"hooks": {"PreToolUse": [{"hooks": [{"command": 1}]}]}}', None),
        ('{"hooks": {"PreToolUse": [{"hooks": [{"command": []}]}]}}', None),
        (
            '{"hooks": {"PreToolUse": [{"hooks": [{"command": "x", "args": "y"}]}]}}',
            None,
        ),
        (
            '{"hooks": {"PreToolUse": [{"hooks": [{"command": "x", "args": [1]}]}]}}',
            None,
        ),
        ("{}", '{"retired": 1}'),
        ("{}", '{"retired": [1]}'),
    ],
)
def test_a_home_whose_settings_have_another_shape_stops_alone(
    workspace: tuple,
    tmp_path: Path,
    capsys: pytest.CaptureFixture[str],
    settings: str,
    state: str | None,
) -> None:
    dotfiles, agent, _, source = workspace
    work = _work_a(tmp_path)
    work.directory.mkdir(parents=True)
    (work.directory / "settings.json").write_text(settings, encoding="utf-8")
    if state is not None:
        (work.directory / "settings.sync-state.json").write_text(
            state, encoding="utf-8"
        )
    with pytest.raises(SystemExit) as exit_info:
        sync.sync_mode(
            dotfiles,
            auto_yes=True,
            agents=[work, agent],
            hook_source=source,
            env=dict(os.environ),
            system="Darwin",
        )
    out = capsys.readouterr().out
    assert exit_info.value.code == 1
    assert "agent-hook: work-a stopped: cannot read the home's state" in out
    assert "agent-hook: claude wired (1111111111111111)" in out
    assert (work.directory / "settings.json").read_text(encoding="utf-8") == settings


def test_a_home_made_unreadable_while_sync_runs_stops_alone(
    workspace: tuple,
) -> None:
    _, agent, roots, source = workspace
    with open_session(workspace) as session:
        assert session.apply_home("claude").status == "committed"
    # given a plan to move the link, and then the home's settings.json broken
    # by another program before the write (the retry reads it again)
    source.id = "2222222222222222"
    with open_session(workspace) as session:
        assert session.plans["claude"].plan.action == "link"
        (agent.directory / "settings.json").write_text("{broken", encoding="utf-8")
        result = session.apply_home("claude")
    # then that home stops with the reason, and nothing raises out of sync
    assert result.status == "stopped"
    assert "cannot read the home's state" in result.reason
    assert roots.link("claude").resolve().parent.name == "1111111111111111"


def _escaped_first_digit(release_id: str) -> str:
    """The ID with its first character as a JSON escape, which a JSON reader
    (the harness) decodes back to the ID, and a byte search does not see."""
    return f"\\u{ord(release_id[0]):04x}" + release_id[1:]


def test_gc_keeps_a_release_a_registration_names_through_a_json_escape(
    workspace: tuple,
) -> None:
    _, agent, _, source = workspace
    source.id = "abcdef0123456789"  # \u0061, which ends in 1, not a
    named = source.evidence()
    agent.directory.mkdir(parents=True)
    path = str(named.path).replace(named.id, _escaped_first_digit(named.id))
    # written by hand, so the escape stays in the file
    (agent.directory / "settings.json").write_text(
        '{"hooks": {"PreToolUse": [{"hooks": [{"type": "command", "command": "'
        + path
        + '", "args": ["claude", "pre"]}]}]}}',
        encoding="utf-8",
    )
    assert named.id not in (agent.directory / "settings.json").read_text(
        encoding="utf-8"
    )
    assert hooks.run_command(configuration(workspace), "gc", [], delete=True) == 0
    assert named.path.is_file()


def test_gc_keeps_a_release_a_journal_names_through_a_json_escape(
    workspace: tuple,
) -> None:
    _, agent, roots, source = workspace
    source.id = "abcdef0123456789"  # \u0061, which ends in 1, not a
    named = source.evidence()
    agent.directory.mkdir(parents=True)
    path = str(named.path).replace(named.id, _escaped_first_digit(named.id))
    old = (
        '{"hooks": {"PreToolUse": [{"hooks": [{"type": "command", "command": "'
        + path
        + '"}]}]}}'
    ).encode()
    source.id = "2222222222222222"
    other = source.evidence()
    journal = wiring.Journal(
        "claude",
        "register",
        "file",
        wiring.Release(other.path, other.id, other.sha256),
        wiring.LinkChange(roots.link("claude"), None, str(other.path)),
        wiring.FileChange(agent.directory / "settings.json", old, b"{}"),
        wiring.MarkChange(roots.mark("claude"), False, False),
    )
    wiring.write_journal(RecordingDisk(), roots.journal("claude"), journal)
    found = hooks.release_references(roots, RecordingDisk(), [])
    assert named.path in found and other.path in found


# ---- the independent review's final check (PR 3d.1) ----


def test_a_stop_with_nothing_else_to_change_still_fails_the_run(
    workspace: tuple, capsys: pytest.CaptureFixture[str]
) -> None:
    dotfiles, agent, roots, source = workspace
    agent.directory.mkdir(parents=True)
    (agent.directory / "AGENTS.md").write_text("base\n", encoding="utf-8")
    sync.sync_mode(
        dotfiles,
        auto_yes=True,
        agents=[agent],
        hook_source=source,
        env=dict(os.environ),
        system="Darwin",
    )
    # given claude wired, every file in place, and then marked uninstalled by hand
    roots.mark("claude").parent.mkdir(parents=True, exist_ok=True)
    roots.mark("claude").write_bytes(b"")
    capsys.readouterr()
    # when sync runs, then it does not take "already in sync": it names the
    # stop, and the run fails
    with pytest.raises(SystemExit) as exit_info:
        sync.sync_mode(
            dotfiles,
            auto_yes=True,
            agents=[agent],
            hook_source=source,
            env=dict(os.environ),
            system="Darwin",
        )
    out = capsys.readouterr().out
    assert exit_info.value.code == 1
    assert "agent-hook: claude stopped: uninstalled, yet wired" in out
    assert "already in sync" not in out


def test_gc_refuses_a_releases_directory_that_is_a_link(
    workspace: tuple, tmp_path: Path
) -> None:
    _, agent, roots, source = workspace
    # given the releases directory moved elsewhere and linked back, and a
    # registration that names a release in it
    named = source.evidence()
    releases = roots.data / "releases"
    moved = tmp_path / "elsewhere/releases"
    moved.parent.mkdir(parents=True)
    releases.rename(moved)
    releases.symlink_to(moved)
    agent.directory.mkdir(parents=True)
    block = {"type": "command", "command": str(named.path), "args": ["claude", "pre"]}
    (agent.directory / "settings.json").write_text(
        json.dumps({"hooks": {"PreToolUse": [{"hooks": [block]}]}}), encoding="utf-8"
    )
    # when gc deletes, then it refuses that layout, and deletes nothing
    assert hooks.run_command(configuration(workspace), "gc", [], delete=True) == 1
    assert (moved / named.id / "agent-hook").is_file()


# ---- PR 3d.2, commit 2: the session seam ----


def test_go_release_source_renders_for_the_home_harness(
    monkeypatch: pytest.MonkeyPatch, tmp_path: Path
) -> None:
    calls: list[list[str]] = []

    def run(args: list[str], **_: object) -> release.Outcome:
        calls.append(list(args))
        return release.Outcome(stdout="{}")

    monkeypatch.setattr(hooks.release_tools, "run", run)
    source = hooks.GoReleaseSource({})
    evidence = plan.ReleaseEvidence(tmp_path / "agent-hook", "1" * 16, "0" * 64)
    link = tmp_path / "link"
    source.render(evidence, link, "Darwin")
    source.render(evidence, link, "Darwin", harness="codex")
    claude, codex = calls
    assert claude[claude.index("--harness") + 1] == "claude"
    assert "--shell" not in claude
    assert codex[codex.index("--harness") + 1] == "codex"
    assert codex[codex.index("--shell") + 1] == "sh"
    assert codex[-2:] == ["--binary", str(link)]


def test_a_home_names_the_files_the_session_reads(workspace: tuple) -> None:
    dotfiles, agent, roots, source = workspace
    agent.directory.mkdir(parents=True)
    (agent.directory / "settings.json").write_text('{"x": 1}\n', encoding="utf-8")
    (agent.directory / "other.json").write_text('{"y": 2}\n', encoding="utf-8")
    home = replace(
        sync.hook_home(dotfiles, agent, roots, "Darwin"),
        registration="other.json",
        state_file=None,
    )
    with hooks.open_session(
        "sync",
        [home],
        roots,
        source,
        sync.script_retirement(roots, [agent]),
        disk=RecordingDisk(),
        steps=wiring.NoSteps(),
        system="Darwin",
    ) as session:
        facts = session.plans["claude"].facts
        assert facts is not None
        assert facts.settings == b'{"y": 2}\n'
        assert facts.state is None
    assert source.harnesses == ["claude"]


# ---- the Codex home (PR 3d.2) ----


@pytest.fixture(autouse=True)
def codex_shells(monkeypatch: pytest.MonkeyPatch) -> dict:
    """Codex's shells pass unless a test says otherwise: the real check runs
    this machine's login shells."""
    state = {"result": (True, "")}
    monkeypatch.setattr(sync, "check_codex_shells", lambda system, env: state["result"])
    return state


@pytest.fixture(autouse=True)
def codex_steps(monkeypatch: pytest.MonkeyPatch) -> list[Path]:
    """The Codex steps (trust, sandbox) sync runs, recorded, not run. Codex
    gives no answer about the guards."""
    ran: list[Path] = []
    monkeypatch.setattr(
        sync, "_run_codex_steps", lambda agent: ran.append(agent.directory)
    )
    monkeypatch.setattr(sync, "_ask_codex", lambda agents: None)
    return ran


@pytest.fixture
def codex_workspace(
    workspace: tuple,
) -> tuple[Path, sync.AgentTarget, wiring.Roots, FakeSource]:
    dotfiles, claude, roots, source = workspace
    codex = sync.AgentTarget(
        claude.directory.parent / ".codex",
        "Codex",
        key="codex",
        receives_codex_hooks=True,
    )
    return dotfiles, codex, roots, source


def open_codex_session(
    codex_workspace: tuple,
    *,
    operation: str = "sync",
    disk: hooks.PosixDisk | None = None,
):
    dotfiles, codex, roots, source = codex_workspace
    return hooks.open_session(
        operation,
        [sync.codex_home(dotfiles, codex, roots, "Darwin")],
        roots,
        source,
        sync.script_retirement(roots, [codex]),
        disk=disk or RecordingDisk(),
        steps=wiring.NoSteps(),
    )


def codex_configuration(codex_workspace: tuple) -> hooks.HookConfiguration:
    dotfiles, codex, _, source = codex_workspace
    return sync.hook_configuration(
        dotfiles,
        env=dict(os.environ),
        source=source,
        all_agents=[codex],
        system="Darwin",
    )


def codex_groups(codex: sync.AgentTarget) -> list[dict]:
    return json.loads((codex.directory / "hooks.json").read_bytes())["hooks"][
        "PreToolUse"
    ]


def guard_ids(groups: list[dict]) -> list[str]:
    return [
        handler["command"].split(" --hook ", 1)[1].split()[0]
        for group in groups
        for handler in group["hooks"]
    ]


def register_codex_scripts(codex_workspace: tuple) -> None:
    register_scripts(codex_workspace)


def codex_render(codex_workspace: tuple) -> dict:
    """What agent-hook registers in the home when nothing is held back."""
    _, _, roots, source = codex_workspace
    outcome = source.render(source.evidence(), roots.link("codex"), "Darwin", "codex")
    return json.loads(outcome.stdout)["hooks"]


def test_a_new_codex_home_gets_all_of_agent_hook_and_no_script(
    codex_workspace: tuple,
) -> None:
    _, codex, _, _ = codex_workspace
    with open_codex_session(codex_workspace) as session:
        assert session.apply_home("codex").action == "register"
    written = json.loads((codex.directory / "hooks.json").read_bytes())["hooks"]
    assert written == codex_render(codex_workspace)


def test_the_codex_scripts_leave_once_the_listed_processes_ended(
    codex_workspace: tuple,
    processes: dict[int, str],
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    _, codex, roots, _ = codex_workspace
    # given: G beside the scripts, and a list of the Codex that ran then
    register_codex_scripts(codex_workspace)
    with open_codex_session(codex_workspace) as session:
        assert session.apply_home("codex").action == "register"
    wired = codex_groups(codex)
    rendered = codex_render(codex_workspace)
    guard = lists.guard_hash(codex_guards(rendered))
    path = roots.retirement("codex")
    lists.write(path, AwaitedProcesses(GUARDS, guard, frozenset({Process(41, "t")})))
    monkeypatch.setattr(sync, "_ask_codex", lambda agents: Answer(guard, runs=True))
    # when: that Codex still runs
    processes[41] = "codex"
    with open_codex_session(codex_workspace) as session:
        assert session.apply_home("codex").action == "nothing"
    assert codex_groups(codex) == wired and path.exists()
    # and when: it has ended
    del processes[41]
    with open_codex_session(codex_workspace) as session:
        assert session.apply_home("codex").action == "register"
    # then: no guard moved, the rest of agent-hook's stands where the script
    # was, and the list is used up
    groups = codex_groups(codex)
    assert groups[1:] == wired[1:]
    assert sorted(groups, key=str) == sorted(rendered["PreToolUse"], key=str)
    assert not path.exists()
    with open_codex_session(codex_workspace) as session:
        assert session.plans["codex"].plan.action == "nothing"


def script_checkout(dotfiles: Path) -> None:
    """A checkout that distributes the script its fragment names, and what
    that script runs."""
    for name in ("check.sh", "check.py"):
        (dotfiles / f"ROOT_AGENTS_hooks_{name}").write_text(
            "#!/bin/sh\nexit 0\n", encoding="utf-8"
        )


def sync_of(
    workspace: tuple, capsys: pytest.CaptureFixture[str], *, available: bool = True
) -> list[str]:
    """One whole sync, and what it said about the retirement."""
    dotfiles, agent, _, source = workspace
    source.available = available
    capsys.readouterr()
    sync.sync_mode(
        dotfiles,
        auto_yes=True,
        agents=[agent],
        hook_source=source,
        env=dict(os.environ),
        system="Darwin",
    )
    told = capsys.readouterr().out.splitlines()
    return [
        line for line in told if "scripts-held" in line or "scripts deleted" in line
    ]


def test_a_new_home_without_a_release_fails_sync(
    workspace: tuple, capsys: pytest.CaptureFixture[str]
) -> None:
    _, agent, _, _ = workspace
    with pytest.raises(SystemExit) as stopped:
        sync_of(workspace, capsys, available=False)
    assert stopped.value.code == 1
    assert "missing Go" in capsys.readouterr().out
    assert not sync._read_registered(agent).scripts


def _named(workspace: tuple) -> sync.AgentTarget:
    dotfiles, _, _, _ = workspace
    (dotfiles / "ROOT_CLAUDE.md").write_text("@AGENTS.md\n", encoding="utf-8")
    (dotfiles / "ROOT_AGENTS_docs_agents_example.md").write_text(
        "guide", encoding="utf-8"
    )
    (dotfiles / "commands").mkdir()
    (dotfiles / "commands/strict.md").write_text("not shared", encoding="utf-8")
    (dotfiles / sync.SHARED_SETTINGS_FRAGMENT).write_text(
        json.dumps(
            {
                "env": {"PRIVATE": "shared"},
                "settings": {
                    "theme": "shared",
                    "permissions": {
                        "deny": ["Bash(npm:*)"],
                        "allow": ["Bash(ls:*)"],
                        "defaultMode": "auto",
                    },
                },
            }
        ),
        encoding="utf-8",
    )
    (Path.home() / ".claude-accounts/one").mkdir(parents=True)
    return sync.account_home(sync.agent_homes.account(Path.home(), "account-one"))


@pytest.mark.parametrize(
    "before",
    [None, '{"theme":"mine","permissions":{"deny":["mine"],"defaultMode":"default"}}'],
)
def test_only_the_named_account_gets_the_guards_and_instructions(
    workspace: tuple,
    before: str | None,
) -> None:
    dotfiles, declared, roots, source = workspace
    account = _named(workspace)
    home = account.directory
    personal = home / "commands/note.md"
    personal.parent.mkdir()
    personal.write_bytes(b"keep")
    settings = home / "settings.json"
    if before is not None:
        settings.write_bytes(before.encode())
    original = {p: p.read_bytes() for p in home.rglob("*") if p.is_file()}
    with pytest.raises(SystemExit, match="^1$"):
        sync.preview_mode(dotfiles, [account], hook_source=source)
    assert {p: p.read_bytes() for p in home.rglob("*") if p.is_file()} == original
    source.evidence()
    sync.preview_mode(dotfiles, [account], hook_source=source)
    assert {p: p.read_bytes() for p in home.rglob("*") if p.is_file()} == original
    for _ in range(2):
        sync.sync_mode(dotfiles, True, [account], override=True, hook_source=source)
        actual = json.loads(settings.read_bytes())
        assert actual.pop("hooks")
        assert actual == (
            {
                "theme": "mine",
                "permissions": {
                    "deny": ["mine", "Bash(npm:*)"],
                    "defaultMode": "default",
                },
            }
            if before
            else {"permissions": {"deny": ["Bash(npm:*)"], "defaultMode": "auto"}}
        )
        assert roots.link(account.key).resolve(strict=True).is_file()
        assert str(roots.link(account.key)) in settings.read_text(encoding="utf-8")
        assert not declared.directory.exists()
        assert (
            personal.read_bytes() == b"keep"
            and not (home / "commands/strict.md").exists()
        )
        assert (home / "docs/agents/example.md").read_bytes() == b"guide"
        assert (home / "AGENTS.md").is_file() and (home / "CLAUDE.md").is_file()
        backup = home / "settings.json.before-guards"
        assert (
            (backup.read_bytes() == before.encode()) if before else not backup.exists()
        )
        if before:
            assert backup.stat().st_mode & 0o777 == 0o600
            assert backup.stat().st_nlink == 1


@pytest.mark.parametrize(
    "why", ["Windows", "unavailable", "own", "link", "bad settings"]
)
def test_an_unguarded_account_stops_every_home_before_sync(
    workspace: tuple, why: str
) -> None:
    dotfiles, declared, _, source = workspace
    account = _named(workspace)
    home = account.directory
    if why == "unavailable":
        source.available = False
    if why == "own":
        (home / "AGENTS.md").write_bytes(b"my instructions")
    if why == "link":
        (home / "settings.json").symlink_to(dotfiles / "ROOT_AGENTS.md")
    if why == "bad settings":
        (home / "settings.json").write_bytes(b"{")
    before = {p: p.read_bytes() for p in home.iterdir()}
    with pytest.raises(SystemExit, match="^1$"):
        sync.sync_mode(
            dotfiles,
            True,
            [declared, account],
            hook_source=source,
            system="Windows" if why == "Windows" else "Darwin",
        )
    assert not declared.directory.exists()
    assert {p: p.read_bytes() for p in home.iterdir()} == before


def test_a_declared_link_does_not_select_an_account(workspace: tuple) -> None:
    dotfiles, declared, _, source = workspace
    account = _named(workspace)
    declared.directory.symlink_to(account.directory, target_is_directory=True)
    with pytest.raises(SystemExit, match="^1$"):
        sync.sync_mode(dotfiles, True, [declared], hook_source=source)
    assert not list(account.directory.iterdir())


def test_an_account_cannot_replace_shared_denials_with_local_ones(
    workspace: tuple,
) -> None:
    dotfiles, _, _, source = workspace
    account = _named(workspace)
    local = account.directory / sync.MACHINE_LOCAL_SETTINGS
    local.write_bytes(b'{"settings":{"permissions":{"deny":["other"]}}}')
    sync.sync_mode(dotfiles, True, [account], hook_source=source)
    actual = json.loads((account.directory / "settings.json").read_bytes())
    assert "Bash(npm:*)" in actual["permissions"]["deny"]


@pytest.mark.parametrize("name", ["example", "later"])
def test_account_instructions_still_belong_to_their_author(
    workspace: tuple, name: str
) -> None:
    dotfiles, declared, _, source = workspace
    account = _named(workspace)
    sync.sync_mode(dotfiles, True, [account], hook_source=source)
    (dotfiles / "ROOT_AGENTS_docs_agents_example.md").write_bytes(b"updated")
    sync.sync_mode(dotfiles, True, [account], hook_source=source)
    folder = account.directory / "docs/agents"
    assert (folder / "example.md").read_bytes() == b"updated"
    (folder / f"{name}.md").write_bytes(b"personal edit")
    (dotfiles / f"ROOT_AGENTS_docs_agents_{name}.md").write_bytes(b"new guide")
    with pytest.raises(SystemExit, match="^1$"):
        sync.sync_mode(dotfiles, True, [declared, account], hook_source=source)
    assert not declared.directory.exists()
    assert (folder / f"{name}.md").read_bytes() == b"personal edit"


@pytest.mark.parametrize("preexisting", [False, True])
@pytest.mark.parametrize("multiple", [False, True])
def test_failed_account_registration_restores_all_selected_accounts(
    workspace: tuple, preexisting: bool, multiple: bool
) -> None:
    dotfiles, declared, roots, _ = workspace
    last = _named(workspace)
    accounts = [last]
    if multiple:
        (last.directory.parent / "two").mkdir()
        accounts.insert(
            0, sync.account_home(sync.agent_homes.account(Path.home(), "account-two"))
        )
    original = b'{"theme": "mine"}'
    if preexisting:
        for account in accounts:
            (account.directory / "settings.json").write_bytes(original)

    class Failure(FakeSource):
        def selftest(self, link: Path) -> release.Outcome:
            if link == roots.link(last.key):
                return release.Outcome(1, reason="selftest failed")
            return super().selftest(link)

    with pytest.raises(SystemExit, match="^1$"):
        sync.sync_mode(
            dotfiles, True, [declared, *accounts], hook_source=Failure(roots)
        )
    assert not declared.directory.exists()
    for account in accounts:
        files = {p.name: p.read_bytes() for p in account.directory.iterdir()}
        assert files == ({"settings.json": original} if preexisting else {})
        assert not roots.link(account.key).is_symlink()
    sync.sync_mode(dotfiles, True, accounts, hook_source=FakeSource(roots))
    assert all(sync._registered_account(a) for a in accounts)


@pytest.mark.parametrize("stage", ["link", "file", "verify"])
def test_only_the_named_account_can_recover_its_interrupted_registration(
    workspace: tuple, stage: str
) -> None:
    dotfiles, declared, roots, source = workspace
    account = _named(workspace)
    settings = account.directory / "settings.json"
    original = b'{"theme": "keep"}'
    settings.write_bytes(original)

    class Interrupted(BaseException):
        pass

    stop_at = stage

    class Kill:
        def before(self, key: str, stage: str) -> None:
            if stage == stop_at:
                raise Interrupted

    with pytest.raises(Interrupted):
        sync.sync_mode(dotfiles, True, [account], hook_source=source, hook_steps=Kill())
    journal = roots.journal(account.key)
    assert journal.is_file()
    before = settings.read_bytes()
    source.selftest_ok = False
    with pytest.raises(SystemExit, match="^1$"):
        sync.sync_mode(dotfiles, True, [declared], hook_source=source)
    assert journal.is_file() and settings.read_bytes() == before
    source.selftest_ok = True
    sync.sync_mode(dotfiles, True, [account], hook_source=source)
    assert not journal.exists()
    assert sync._registered_account(account)
    assert (account.directory / "settings.json.before-guards").read_bytes() == original


@pytest.mark.parametrize(
    ("original", "restore_fails"),
    [(None, False), (b'{"theme":"mine"}', False), (b'{"theme":"mine"}', True)],
)
def test_take_back_the_first_account_sync_without_losing_user_files(
    workspace: tuple, original: bytes | None, restore_fails: bool
) -> None:
    dotfiles, _, _, source = workspace
    account = _named(workspace)
    home = account.directory
    settings = home / "settings.json"
    if original:
        settings.write_bytes(original)
    personal = home / "docs/agents/personal.md"
    personal.parent.mkdir(parents=True)
    personal.write_bytes(b"my guide")
    source.evidence()
    sync.preview_mode(dotfiles, [account], hook_source=source)
    sync.sync_mode(dotfiles, True, [account], hook_source=source)
    settings.write_bytes(
        json.dumps({**json.loads(settings.read_bytes()), "later": True}).encode()
    )
    (home / "AGENTS.md").write_bytes(b"later edit")

    guarded = settings.read_bytes()
    saved = home.parent / "saved"
    saved.mkdir(mode=0o700)
    history = home / ".sync-instructions.json"
    given = json.loads(history.read_bytes())
    assert set(given) == {"AGENTS.md", "CLAUDE.md", "docs/agents/example.md"}
    if original is not None:
        shutil.copy2(settings, saved / settings.name)
    for name in [*given, history.name]:
        (saved / name).parent.mkdir(parents=True, exist_ok=True)
        (home / name).rename(saved / name)
    backup = home / "settings.json.before-guards"
    if restore_fails:
        backup.rename(saved / "unavailable")
        with pytest.raises(FileNotFoundError):
            backup.replace(settings)
        assert settings.read_bytes() == guarded
        assert (saved / settings.name).read_bytes() == guarded
        assert sync._registered_account(account)
        return
    if original is not None:
        backup.replace(settings)
    else:
        settings.rename(saved / settings.name)

    assert (settings.read_bytes() if settings.exists() else None) == original
    assert (saved / "AGENTS.md").read_bytes() == b"later edit"
    assert json.loads((saved / "settings.json").read_bytes())["later"]
    assert personal.read_bytes() == b"my guide"
    assert not sync._registered_account(account)
    assert not any((home / name).exists() for name in given)


def test_an_interrupted_account_can_retry_after_a_failed_selftest(
    workspace: tuple,
) -> None:
    dotfiles, _, roots, source = workspace
    account = _named(workspace)
    settings = account.directory / "settings.json"
    original = b'{"theme":"mine"}'
    settings.write_bytes(original)

    class Interrupted(BaseException):
        pass

    class Kill:
        def before(self, key: str, stage: str) -> None:
            if stage == "link":
                raise Interrupted

    with pytest.raises(Interrupted):
        sync.sync_mode(dotfiles, True, [account], hook_source=source, hook_steps=Kill())
    source.selftest_ok = False
    with pytest.raises(SystemExit, match="^1$"):
        sync.sync_mode(dotfiles, True, [account], hook_source=source)
    assert settings.read_bytes() == original and not roots.journal(account.key).exists()
    assert not (account.directory / "settings.json.before-guards").exists()
    source.selftest_ok = True
    sync.sync_mode(dotfiles, True, [account], hook_source=source)
    assert sync._registered_account(account)


@pytest.mark.parametrize("append_denial", ["", "my new rule", "Bash(npm:*)"])
@pytest.mark.parametrize("edit_first", [True, False])
def test_account_rollback_keeps_a_concurrent_theme_edit(
    workspace: tuple, edit_first: bool, append_denial: str
) -> None:
    dotfiles, _, roots, _ = workspace
    first = _named(workspace)
    (first.directory.parent / "two").mkdir()
    second = sync.account_home(sync.agent_homes.account(Path.home(), "account-two"))
    edited = first if edit_first else second
    path = edited.directory / "settings.json"
    path.write_bytes(
        b'{"theme":"original","permissions":{"allow":["mine"],"deny":["previous"]}}'
    )

    class Failure(FakeSource):
        def selftest(self, link: Path) -> release.Outcome:
            if link == roots.link(second.key):
                actual = json.loads(path.read_bytes())
                actual["theme"] = "my edit"
                actual["permissions"]["allow"].append("later")
                if append_denial:
                    actual["permissions"]["deny"].append(append_denial)
                path.write_bytes(json.dumps(actual).encode())
                return release.Outcome(1, reason="selftest failed")
            return super().selftest(link)

    with pytest.raises(SystemExit, match="^1$"):
        sync.sync_mode(dotfiles, True, [first, second], hook_source=Failure(roots))
    assert json.loads(path.read_bytes()) == {
        "theme": "my edit",
        "permissions": {
            "allow": ["mine", "later"],
            "deny": ["previous", append_denial] if append_denial else ["previous"],
        },
    }
    assert not any(roots.link(a.key).is_symlink() for a in (first, second))


def test_an_account_backup_that_arrives_during_preparation_is_left_alone(
    workspace: tuple,
) -> None:
    dotfiles, _, roots, _ = workspace
    account = _named(workspace)
    settings = account.directory / "settings.json"
    original = b'{"theme":"mine"}'
    settings.write_bytes(original)
    backup = settings.with_name("settings.json.before-guards")

    class OtherCopy(FakeSource):
        def prepare(self, roots: wiring.Roots) -> hooks.ReleaseOffer:
            backup.write_bytes(original)
            return super().prepare(roots)

    with pytest.raises(SystemExit, match="^1$"):
        sync.sync_mode(dotfiles, True, [account], hook_source=OtherCopy(roots))
    assert settings.read_bytes() == original and backup.read_bytes() == original
    assert not roots.link(account.key).is_symlink()


def test_a_new_codex_home_needs_no_script_fragment(
    codex_workspace: tuple,
) -> None:
    _, codex, _, _ = codex_workspace
    with open_codex_session(codex_workspace) as session:
        assert session.apply_home("codex").status == "committed"
    assert codex_groups(codex) == codex_render(codex_workspace)["PreToolUse"]


def script_files(agent: sync.AgentTarget) -> list[str]:
    return sorted(path.name for path in (agent.directory / "hooks").glob("*"))


def test_retirement_only_removes_distributed_scripts(
    workspace: tuple, processes: dict[int, str], capsys: pytest.CaptureFixture[str]
) -> None:
    dotfiles, agent, _, _ = workspace
    register_scripts(workspace)
    script_checkout(dotfiles)
    hooks = agent.directory / "hooks"
    (hooks / "personal").mkdir()
    memo = hooks / "personal/memo.md"
    memo.write_bytes(b"mine")
    (hooks / "personal.sh").write_bytes(b"mine")
    (hooks / "block-secrets.sh").write_bytes(b"old")
    (hooks / "guard-codex.sh").write_bytes(b"another harness")

    sync_of(workspace, capsys)
    sync_of(workspace, capsys)

    assert memo.read_bytes() == b"mine"
    assert (hooks / "personal.sh").read_bytes() == b"mine"
    assert (hooks / "guard-codex.sh").read_bytes() == b"another harness"
    assert not (hooks / "block-secrets.sh").exists()
    assert not (hooks / "check.sh").exists()


def test_a_claude_homes_script_files_go_after_the_sessions_that_name_them(
    workspace: tuple, processes: dict[int, str], capsys: pytest.CaptureFixture[str]
) -> None:
    dotfiles, agent, roots, _ = workspace
    register_scripts(workspace)
    script_checkout(dotfiles)
    with pytest.raises(SystemExit) as stopped:
        sync_of(workspace, capsys, available=False)
    assert stopped.value.code == 1
    assert "cannot register agent-hook" in capsys.readouterr().out
    assert sync._read_registered(workspace[1]).scripts
    placed = ["check.py", "check.sh"]
    assert script_files(agent) == placed
    installed = agent.directory / "hooks/herdr.py"
    installed.write_text("# installed by herdr\n", encoding="utf-8")
    held = "agent-hook: claude scripts-held: waiting for processes to end: 41"
    processes[41] = "claude"
    # when: agent-hook is registered, and while that session runs
    assert sync_of(workspace, capsys) == [held]
    (agent.directory / "hooks/check.py").unlink()  # a part of the set is lost
    assert sync_of(workspace, capsys) == [held]
    assert sync_of(workspace, capsys) == [held]
    # then: the whole set is there
    assert script_files(agent) == [*placed, "herdr.py"]
    # and when: the session ended, while another one started
    del processes[41]
    processes[52] = "claude"
    assert sync_of(workspace, capsys) == ["  🗑️  📁 hooks/: 2 scripts deleted"]
    # then: the scripts are gone for good, and the installer's file is not
    assert sync_of(workspace, capsys) == []
    assert script_files(agent) == ["herdr.py"]
    assert not roots.retirement("claude").exists()


def codex_says(
    codex_workspace: tuple, monkeypatch: pytest.MonkeyPatch, *, runs: bool
) -> None:
    guard = lists.guard_hash(codex_guards(codex_render(codex_workspace)))
    for name in ("_run_codex_steps", "_ask_codex"):
        monkeypatch.setattr(sync, name, lambda _: Answer(guard, runs))


def test_a_codex_home_loses_its_scripts_one_step_after_another(
    codex_workspace: tuple,
    processes: dict[int, str],
    monkeypatch: pytest.MonkeyPatch,
    capsys: pytest.CaptureFixture[str],
) -> None:
    dotfiles, codex, roots, _ = codex_workspace
    register_codex_scripts(codex_workspace)
    script_checkout(dotfiles)
    codex_says(codex_workspace, monkeypatch, runs=True)
    with pytest.raises(SystemExit) as stopped:
        sync_of(codex_workspace, capsys, available=False)
    assert stopped.value.code == 1
    assert "cannot register agent-hook" in capsys.readouterr().out
    assert sync._read_registered(codex_workspace[1]).scripts
    ready = (
        "agent-hook: codex scripts-held: no process holds them; the next sync goes on"
    )
    waits = "agent-hook: codex scripts-held: waiting for processes to end: 7"
    # when: G is added while a Codex runs, and once that one ended
    processes[7] = "codex"
    assert sync_of(codex_workspace, capsys) == [waits]
    del processes[7]
    assert sync_of(codex_workspace, capsys) == [ready]
    # then: the registration names no script, and their files are still there
    assert codex_groups(codex)[1:3] == codex_render(codex_workspace)["PreToolUse"][:2]
    assert "/hooks/" not in (codex.directory / "hooks.json").read_text(encoding="utf-8")
    assert script_files(codex) == ["check.py", "check.sh"]
    # and: they go at the next sync, and stay away
    assert sync_of(codex_workspace, capsys) == ["  🗑️  📁 hooks/: 2 scripts deleted"]
    assert sync_of(codex_workspace, capsys) == []
    assert script_files(codex) == [] and not roots.retirement("codex").exists()


def test_a_codex_home_whose_only_guards_do_not_run_fails_the_sync(
    codex_workspace: tuple,
    monkeypatch: pytest.MonkeyPatch,
    capsys: pytest.CaptureFixture[str],
) -> None:
    _, codex, _, _ = codex_workspace
    codex_says(codex_workspace, monkeypatch, runs=False)
    # when: a new home is wired, and when nothing changes any more
    for _ in range(2):
        with pytest.raises(SystemExit) as exit_info:
            sync_of(codex_workspace, capsys)
        assert exit_info.value.code == 1
        assert "codex stopped: a guard of agent-hook's does not run" in (
            capsys.readouterr().out
        )
    assert not (codex.directory / "hooks").exists()


def test_a_guard_that_someone_made_async_starts_the_wait_again(
    codex_workspace: tuple,
) -> None:
    _, codex, roots, _ = codex_workspace
    register_codex_scripts(codex_workspace)
    with open_codex_session(codex_workspace) as session:
        assert session.apply_home("codex").action == "register"
    # given: a list, and a guard that can block nothing any more
    path, hooks_json = roots.retirement("codex"), codex.directory / "hooks.json"
    guard = lists.guard_hash(codex_guards(codex_render(codex_workspace)))
    lists.write(path, AwaitedProcesses(GUARDS, guard, frozenset()))
    value = json.loads(hooks_json.read_bytes())
    edited = value["hooks"]["PreToolUse"][-1]
    edited["hooks"][0]["async"] = True
    hooks_json.write_text(json.dumps(value), encoding="utf-8")
    disk = RecordingDisk()
    listed_at_write = []
    disk.before_rename = lambda target: (
        listed_at_write.append(path.exists()) if target == hooks_json else None
    )
    # when
    with open_codex_session(codex_workspace, disk=disk) as session:
        assert session.apply_home("codex").action == "register"
    # then: the guard is back beside the scripts and the edited group, and the
    # list was gone before the registration was written
    groups = codex_groups(codex)
    assert "/hooks/" in groups[0]["hooks"][0]["command"]
    assert groups[2] == edited and guard_ids(groups[3:]) == ["command-guard"]
    assert listed_at_write == [False]


def test_a_codex_sync_adds_the_guards_beside_the_scripts(
    codex_workspace: tuple,
) -> None:
    _, codex, roots, source = codex_workspace
    register_codex_scripts(codex_workspace)
    with open_codex_session(codex_workspace) as session:
        assert session.plans["codex"].plan.action == "register"
        assert session.apply_home("codex").status == "committed"
    groups = codex_groups(codex)
    # the scripts first, then G (files-guard and secrets-guard, then
    # command-guard), through the home's stable link; no rtk until PR 5
    assert [group["matcher"] for group in groups] == [
        "Bash",
        "Write|Edit|NotebookEdit",
        "Bash",
    ]
    assert f"{codex.directory.as_posix()}/hooks/" in groups[0]["hooks"][0]["command"]
    assert guard_ids(groups[1:]) == ["files-guard", "secrets-guard", "command-guard"]
    link = roots.link("codex")
    assert all(
        handler["command"].startswith(f"'{link}' codex pre ")
        for group in groups[1:]
        for handler in group["hooks"]
    )
    assert link.resolve() == source.evidence().path
    assert source.harnesses == ["codex"]
    # and a second sync changes nothing
    before = (codex.directory / "hooks.json").read_bytes()
    with open_codex_session(codex_workspace) as session:
        assert session.plans["codex"].plan.action == "nothing"
        assert session.apply_home("codex").status == "committed"
    assert (codex.directory / "hooks.json").read_bytes() == before


def test_a_codex_sync_without_a_release_keeps_the_scripts_and_says_why(
    codex_workspace: tuple,
) -> None:
    _, codex, roots, source = codex_workspace
    register_codex_scripts(codex_workspace)
    source.available = False
    with open_codex_session(codex_workspace) as session:
        result = session.apply_home("codex")
    assert result.message == "agent-hook: codex scripts: missing Go"
    groups = codex_groups(codex)
    assert len(groups) == 1 and "/hooks/" in groups[0]["hooks"][0]["command"]
    assert not roots.link("codex").exists()


def test_codex_shells_that_cannot_run_the_launcher_keep_what_is_there(
    codex_workspace: tuple, codex_shells: dict
) -> None:
    _, codex, _, _ = codex_workspace
    register_codex_scripts(codex_workspace)
    codex_shells["result"] = (
        False,
        "session shell /bin/fish is fish, not a POSIX shell",
    )
    with open_codex_session(codex_workspace) as session:
        result = session.apply_home("codex")
    assert result.message == (
        "agent-hook: codex scripts: session shell /bin/fish is fish, not a POSIX shell"
    )
    assert len(codex_groups(codex)) == 1
    # once G is there, a sync whose shells fail keeps it
    codex_shells["result"] = (True, "")
    with open_codex_session(codex_workspace) as session:
        assert session.apply_home("codex").status == "committed"
    wired = codex_groups(codex)
    codex_shells["result"] = (False, "noisy")
    with open_codex_session(codex_workspace) as session:
        assert session.apply_home("codex").message == "agent-hook: codex kept: noisy"
    assert codex_groups(codex) == wired


def test_codex_uninstall_empties_the_guards_in_place_and_install_puts_them_back(
    codex_workspace: tuple, codex_steps: list[Path]
) -> None:
    _, codex, roots, _ = codex_workspace
    register_codex_scripts(codex_workspace)
    config = codex_configuration(codex_workspace)
    assert hooks.run_command(config, "install", ["x"]) == 0
    installed = codex_groups(codex)
    assert hooks.run_command(config, "uninstall", ["x"]) == 0
    uninstalled = codex_groups(codex)
    # each G group stays where it was, empty, so its key stays free for G
    assert uninstalled[0] == installed[0]
    assert [group["hooks"] for group in uninstalled[1:]] == [[], []]
    assert [group["matcher"] for group in uninstalled] == [
        group["matcher"] for group in installed
    ]
    assert roots.mark("codex").is_file()
    assert roots.link("codex").is_symlink()
    # a sync while uninstalled keeps it so
    with open_codex_session(codex_workspace) as session:
        assert session.plans["codex"].plan.action == "uninstalled"
    assert hooks.run_command(config, "install", ["codex"]) == 0
    assert codex_groups(codex) == installed
    assert not roots.mark("codex").exists()
    # the trust step ran after each install and uninstall
    assert codex_steps == [codex.directory] * 3


def test_a_codex_install_with_unready_shells_stops(
    codex_workspace: tuple, codex_shells: dict, capsys: pytest.CaptureFixture[str]
) -> None:
    _, codex, _, _ = codex_workspace
    codex_shells["result"] = (False, "noisy")
    assert (
        hooks.run_command(codex_configuration(codex_workspace), "install", ["x"]) == 1
    )
    assert "agent-hook: codex stopped: noisy" in capsys.readouterr().out
    assert not (codex.directory / "hooks.json").exists()


def test_syncing_only_codex_opens_the_session(
    codex_workspace: tuple, capsys: pytest.CaptureFixture[str]
) -> None:
    dotfiles, codex, roots, source = codex_workspace
    sync.sync_mode(
        dotfiles,
        auto_yes=True,
        agents=[codex],
        hook_source=source,
        env=dict(os.environ),
        system="Darwin",
    )
    assert "agent-hook: codex wired (1111111111111111)" in capsys.readouterr().out
    assert roots.lock.exists()
    assert codex_groups(codex) == codex_render(codex_workspace)["PreToolUse"]


def test_preview_prints_the_codex_plan_and_writes_nothing(
    codex_workspace: tuple, capsys: pytest.CaptureFixture[str]
) -> None:
    dotfiles, codex, roots, source = codex_workspace
    source.evidence()
    disk = RecordingDisk()
    sync.preview_mode(
        dotfiles,
        agents=[codex],
        hook_source=source,
        env=dict(os.environ),
        system="Darwin",
        hook_disk=disk,
    )
    assert "📄 hooks.json [agent-hook: register]" in capsys.readouterr().out
    assert disk.renames == []
    assert not roots.lock.exists()
    assert not codex.directory.exists()


def test_a_codex_crash_after_the_file_write_is_restored(
    codex_workspace: tuple,
) -> None:
    _, codex, roots, source = codex_workspace
    register_codex_scripts(codex_workspace)
    scripts_only = (codex.directory / "hooks.json").read_bytes()
    source.available = True
    hooks_json = codex.directory / "hooks.json"

    class CrashDisk(RecordingDisk):
        def fsync_directory(self, path: Path) -> None:
            super().fsync_directory(path)
            if path == codex.directory and hooks_json.read_bytes() != scripts_only:
                os._exit(0)

    child = os.fork()
    if child == 0:
        try:
            with open_codex_session(codex_workspace, disk=CrashDisk()) as session:
                session.apply_home("codex")
        finally:
            os._exit(91)
    _, status = os.waitpid(child, 0)
    assert os.waitstatus_to_exitcode(status) == 0
    assert wiring.read_journal(RecordingDisk(), roots.journal("codex")).stage == "file"
    source.available = False
    with open_codex_session(codex_workspace) as session:
        assert session.recovered
    # the restore puts back the hooks value it replaced: the scripts, where
    # they were
    assert json.loads(hooks_json.read_bytes()) == json.loads(scripts_only)
    assert not roots.journal("codex").exists()


def test_gc_deletes_while_codex_runs(codex_workspace: tuple) -> None:
    """Sync never removes a group that names a release, and gc keeps every
    release a home's link or a registration names, so a running Codex needs
    no refusal (PR 3d.2). gc asks for no process at all."""
    _, _, roots, source = codex_workspace
    config = codex_configuration(codex_workspace)
    assert not hasattr(config, "processes")
    # given Codex wired to one release, and an older one nothing names
    source.id = "1111111111111111"
    unused = source.evidence()
    source.id = "2222222222222222"
    assert hooks.run_command(config, "install", ["x"]) == 0
    wired = roots.link("codex").resolve()
    # when gc deletes, then only the unreferenced release goes
    assert hooks.run_command(config, "gc", [], delete=True) == 0
    assert not unused.path.exists()
    assert wired.is_file()


def test_a_codex_crash_before_the_file_write_leaves_hooks_json_as_it_was(
    codex_workspace: tuple,
) -> None:
    _, codex, roots, source = codex_workspace
    register_codex_scripts(codex_workspace)
    hooks_json = codex.directory / "hooks.json"
    scripts_only = hooks_json.read_bytes()
    source.available = True

    class CrashDisk(RecordingDisk):
        def rename(self, source: Path, target: Path) -> None:
            super().rename(source, target)
            if target == roots.link("codex"):
                os._exit(0)  # the link moved; hooks.json not yet written

    child = os.fork()
    if child == 0:
        try:
            with open_codex_session(codex_workspace, disk=CrashDisk()) as session:
                session.apply_home("codex")
        finally:
            os._exit(91)
    _, status = os.waitpid(child, 0)
    assert os.waitstatus_to_exitcode(status) == 0
    assert hooks_json.read_bytes() == scripts_only
    assert roots.journal("codex").exists()
    source.available = False
    with open_codex_session(codex_workspace) as session:
        assert session.recovered
    # the recovery ends at the old state or the new one: hooks.json is the
    # scripts as they were, and no journal is left
    assert json.loads(hooks_json.read_bytes()) == json.loads(scripts_only)
    assert not roots.journal("codex").exists()


@pytest.mark.parametrize(
    "place",
    ["hooks", "hooks/check.sh", "settings.json", sync.SETTINGS_STATE_FILE]
    + [sync.MACHINE_LOCAL_SETTINGS, "hooks.json"],
)
def test_a_link_in_a_wired_home_stops_the_run_before_agent_hook_is_asked(
    workspace: tuple,
    codex_workspace: tuple,
    capsys: pytest.CaptureFixture[str],
    place: str,
) -> None:
    if place == "hooks.json":  # Codex has it for its settings.json
        workspace = codex_workspace
    _, agent, roots, source = workspace
    link = agent.directory / place
    link.parent.mkdir(parents=True)
    link.symlink_to(agent.directory.parent / "mine")
    before = sorted(agent.directory.rglob("*"))
    with pytest.raises(SystemExit):
        sync_of(workspace, capsys)
    assert f"{link}: a symlink" in capsys.readouterr().out
    assert sorted(agent.directory.rglob("*")) == before
    assert source.calls == [] and not roots.data.exists() and not roots.state.exists()


@pytest.mark.parametrize(
    "layer",
    [
        sync.SHARED_SETTINGS_FRAGMENT,
        f"{sync.PROFILE_SETTINGS_DIR}/claude.json",
    ],
)
def test_a_link_among_the_settings_that_dotfiles_gives_stops_the_run(
    workspace: tuple, capsys: pytest.CaptureFixture[str], layer: str
) -> None:
    dotfiles, agent, roots, source = workspace
    outside = dotfiles.parent / "outside.json"
    outside.write_text("{}", encoding="utf-8")
    link = dotfiles / layer
    link.parent.mkdir(parents=True, exist_ok=True)
    link.unlink(missing_ok=True)
    link.symlink_to(outside)
    with pytest.raises(SystemExit):
        sync_of(workspace, capsys)
    assert f"{link}: a symlink" in capsys.readouterr().out
    assert source.calls == [] and not agent.directory.exists()
    assert not roots.state.exists()


@pytest.mark.parametrize("place", ["settings.json", sync.SETTINGS_STATE_FILE])
@pytest.mark.parametrize("available", [True, False], ids=["release", "scripts"])
def test_settings_that_become_a_link_after_the_check_stop_the_run(
    workspace: tuple,
    capsys: pytest.CaptureFixture[str],
    monkeypatch: pytest.MonkeyPatch,
    place: str,
    available: bool,
) -> None:
    home = workspace[1].directory
    outside, print_plan = home.parent / "outside.json", sync._print_plan
    home.mkdir(parents=True)
    outside.write_text("{}", encoding="utf-8")

    def link_first(*args, **options):
        (home / place).symlink_to(outside)
        return print_plan(*args, **options)

    monkeypatch.setattr(sync, "_print_plan", link_first)
    with pytest.raises(SystemExit):
        sync_of(workspace, capsys, available=available)
    assert f"⛔ {home / place}: a symlink" in capsys.readouterr().out
    assert outside.read_text(encoding="utf-8") == "{}"


def test_scripts_behind_a_link_are_not_deleted(workspace: tuple) -> None:
    agent, scripts = workspace[1], workspace[1].directory.parent / "scripts"
    scripts.mkdir(parents=True)
    (scripts / "mine.sh").write_text("mine\n", encoding="utf-8")
    agent.directory.mkdir()
    (agent.directory / "hooks").symlink_to(scripts)
    with pytest.raises(SystemExit):
        sync._retire_scripts(agent, auto_yes=True)
    assert (scripts / "mine.sh").exists()


def test_a_link_to_a_third_partys_hook_stops_no_run(
    workspace: tuple, capsys: pytest.CaptureFixture[str]
) -> None:
    # given: no sync ever deletes what an installer put in hooks/
    agent = workspace[1]
    script = agent.directory.parent / "herdr.py"
    link = agent.directory / "hooks/herdr.py"
    link.parent.mkdir(parents=True)
    script.write_text("# installed by herdr\n", encoding="utf-8")
    link.symlink_to(script)
    sync_of(workspace, capsys)
    assert link.is_symlink() and (agent.directory / "AGENTS.md").exists()


@pytest.mark.skipif(
    os.name == "nt" or os.geteuid() == 0, reason="only POSIX denies it, but not to root"
)
def test_settings_that_cannot_be_written_stop_the_run_before_any_change(
    workspace: tuple, capsys: pytest.CaptureFixture[str]
) -> None:
    settings = workspace[1].directory / "settings.json"
    settings.parent.mkdir(parents=True)
    settings.write_text("{}", encoding="utf-8")
    settings.chmod(0o444)
    with pytest.raises(SystemExit):
        sync_of(workspace, capsys)
    assert f"{settings}: a file that cannot be written" in capsys.readouterr().out
    assert list(settings.parent.iterdir()) == [settings]
