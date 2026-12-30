"""Native Windows for real: a sync builds homesync and a release from this
checkout and wires temporary homes, and the recipe tests what it installed."""

from __future__ import annotations

import json
import os
import shutil
import subprocess
import sys
from collections.abc import Generator
from dataclasses import dataclass
from pathlib import Path

import pytest

ROOT = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(Path(__file__).resolve().parent))
sys.path.insert(0, str(ROOT / "scripts"))

import agent_hook_retirement_list as lists
import agent_hook_sync as hooks
import agent_hook_windows as homesync
import agent_hook_wiring as wiring
import sync_agents as sync
from _agent_hooks_go import STRICT_GO, why_go_cannot_build_the_module
from _symlinks import symlinks_available
from agent_hook_codex_policy import codex_guards
from agent_hook_retirement import Answer
from agent_hook_retirement_facts import are_declared

pytestmark = [
    pytest.mark.skipif(sys.platform != "win32", reason="wires native Windows homes"),
    pytest.mark.skipif(
        not STRICT_GO and not symlinks_available(),
        reason="a home's link needs elevation or Developer Mode",
    ),
    # One worker under pytest-xdist, so the homes are wired once.
    pytest.mark.xdist_group("agent-hooks-windows-real"),
]


@dataclass(frozen=True)
class Machine:
    go: str
    env: dict[str, str]
    claude: sync.AgentTarget
    codex: sync.AgentTarget

    def run_sync(self) -> None:
        sync.sync_mode(ROOT, True, [self.claude, self.codex], env=self.env)

    def command(self, operation: str, target: str) -> int:
        config = sync.hook_configuration(
            ROOT, env=self.env, all_agents=[self.claude, self.codex]
        )
        return hooks.run_command(config, operation, [target])

    def link(self, key: str) -> str:
        return str(wiring.Roots.from_env(self.env).link(key))

    def commands(self, agent: sync.AgentTarget, registration: str) -> list[str]:
        written = json.loads((agent.directory / registration).read_bytes())
        return [
            hook["command"]
            for block in written["hooks"]["PreToolUse"]
            for hook in block["hooks"]
        ]

    def trusted(self) -> Answer:
        """What Codex answers once it trusts the guards that it registers."""
        written = json.loads((self.codex.directory / "hooks.json").read_bytes())
        ours = sync.registered_hooks(self.codex, written).groups
        return Answer(lists.guard_hash(codex_guards(ours)), runs=True)


@pytest.fixture(scope="module")
def machine(tmp_path_factory: pytest.TempPathFactory) -> Generator[Machine]:
    """A new Claude home, and a Codex home that the scripts guarded, after one
    sync, with folders of their own."""
    base = tmp_path_factory.mktemp("machine")
    go = shutil.which("go")
    why = why_go_cannot_build_the_module(go, base)
    if why or go is None:
        if STRICT_GO:
            pytest.fail(why)
        pytest.skip(why)
    env = {
        **os.environ,
        "XDG_DATA_HOME": str(base / "data"),
        "XDG_STATE_HOME": str(base / "state"),
        # XDG_DATA_HOME moves mise's tools too, and mise finds Go.
        "MISE_DATA_DIR": os.environ.get("MISE_DATA_DIR")
        or str(Path(os.environ["LOCALAPPDATA"]) / "mise"),
    }
    machine = Machine(
        go,
        env,
        sync.AgentTarget(base / ".claude", "Claude", key="claude", receives_hooks=True),
        sync.AgentTarget(
            base / ".codex", "Codex", key="codex", receives_codex_hooks=True
        ),
    )
    script = machine.codex.directory / "hooks" / "guard-codex.sh"
    script.parent.mkdir(parents=True)
    script.write_text("#!/bin/sh\nexit 2\n", encoding="utf-8")
    command = f'sh "{script.as_posix()}" block-prohibited-commands.sh'
    group = {"matcher": "Bash", "hooks": [{"type": "command", "command": command}]}
    (machine.codex.directory / "hooks.json").write_text(
        json.dumps({"hooks": {"PreToolUse": [group]}}), encoding="utf-8"
    )
    with pytest.MonkeyPatch.context() as patch:
        # Codex's own trust step asks an installed Codex. No answer here, so
        # the home keeps its scripts.
        patch.setattr(sync, "_run_codex_steps", lambda agent: None)
        patch.setattr(sync, "_ask_codex", lambda agents: None)
        # The processes of this PC are not the test's.
        patch.setattr(sync, "list_processes", list)
        # The checkout's own manifest records what the real homes were given.
        patch.setattr(sync, "MANIFEST_FILE", str(base / sync.MANIFEST_FILE))
        machine.run_sync()
        yield machine


def test_a_sync_registers_the_hook_program_and_a_second_one_finds_nothing_to_do(
    machine: Machine, capsys: pytest.CaptureFixture[str]
) -> None:
    link = machine.link("claude")
    assert set(machine.commands(machine.claude, "settings.json")) == {link}
    assert not (machine.claude.directory / "hooks").exists()
    codex = machine.commands(machine.codex, "hooks.json")
    assert sum(machine.link("codex") in command for command in codex) == 3
    machine.run_sync()
    assert "in sync" in capsys.readouterr().out


def test_a_home_registers_what_its_offer_declares(machine: Machine) -> None:
    agents = {"claude": machine.claude, "codex": machine.codex}
    offers = homesync.GO_PROGRAMS.offers(
        [sync.homesync_home(ROOT, agent, "Windows") for agent in agents.values()],
        wiring.Roots.from_env(machine.env),
        machine.env,
    )
    for key, agent in agents.items():
        offer = offers[key]
        name = "hooks.json" if key == "codex" else "settings.json"
        written = json.loads((agent.directory / name).read_bytes())
        registered = sync.registered_hooks(agent, written).groups
        assert offer.unready == ""
        assert are_declared(offer.guards, registered)


def test_the_installed_release_passes_the_hook_programs_own_tests(
    machine: Machine,
) -> None:
    if not STRICT_GO and shutil.which("just") is None:
        pytest.skip("just is not installed")
    done = subprocess.run(
        [
            "just",
            "--justfile",
            str(ROOT / "justfile"),
            "agent-hooks-test-installed",
            "claude",
            Path(machine.go).as_posix(),
        ],
        cwd=ROOT,
        env=machine.env,
        capture_output=True,
        text=True,
        encoding="utf-8",
        errors="replace",
        timeout=600,
        check=False,
    )
    assert done.returncode == 0, f"{done.stdout}\n{done.stderr}"
    assert "/agent-hooks/cmd/agent-hook" in done.stdout


def test_an_uninstall_restores_the_scripts_and_an_install_wires_again(
    machine: Machine,
) -> None:
    wired = machine.commands(machine.codex, "hooks.json")
    assert machine.command("uninstall", "x") == 0
    commands = machine.commands(machine.codex, "hooks.json")
    folder = machine.codex.directory.as_posix()
    assert commands and all(c.startswith(f'sh "{folder}/hooks/') for c in commands)
    assert machine.command("install", "x") == 0
    assert machine.commands(machine.codex, "hooks.json") == wired


def test_a_home_without_scripts_keeps_the_hook_program(machine: Machine) -> None:
    link = machine.link("claude")
    assert machine.command("uninstall", "claude") == 1
    assert set(machine.commands(machine.claude, "settings.json")) == {link}
    assert machine.command("install", "claude") == 0
    assert set(machine.commands(machine.claude, "settings.json")) == {link}


def test_a_codex_home_loses_its_scripts_once_codex_trusts_the_hook_program(
    machine: Machine,
    monkeypatch: pytest.MonkeyPatch,
    capsys: pytest.CaptureFixture[str],
) -> None:
    monkeypatch.setattr(sync, "_run_codex_steps", lambda agent: machine.trusted())
    monkeypatch.setattr(sync, "_ask_codex", lambda agents: machine.trusted())
    folder, link = machine.codex.directory / "hooks", machine.link("codex")
    # the first sync after Codex's answer lists who may still run the scripts
    machine.run_sync()
    assert "codex scripts-held: no process holds them" in capsys.readouterr().out
    # the next one takes them out of the registration
    machine.run_sync()
    commands = machine.commands(machine.codex, "hooks.json")
    assert len(commands) > 3 and all(link in command for command in commands)
    assert any(folder.iterdir())
    # and the third deletes the files
    machine.run_sync()
    assert not folder.exists() or not any(folder.iterdir())
    assert machine.commands(machine.codex, "hooks.json") == commands
