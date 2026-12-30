"""The Windows hook session: what Python asks homesync, and what it makes of
the answers. A child process of this test's own plays homesync."""

from __future__ import annotations

import os
import sys
import time
from collections.abc import Generator, Mapping, Sequence
from contextlib import contextmanager
from dataclasses import dataclass, field, replace
from pathlib import Path

import pytest

sys.path.insert(0, str(Path(__file__).resolve().parents[2] / "scripts"))

import agent_hook_retirement_list as lists
import agent_hook_sync as hooks
import agent_hook_windows as windows
from agent_hook_retirement import Answer, ScriptRetirement
from agent_hook_retirement_facts import Offer, Registered, offered
from agent_hook_retirement_policy import FILES, GUARDS, AwaitedProcesses, Process
from agent_hook_wiring import Roots
from agent_processes import Listed


def declared(harness: str) -> dict:
    """The guards that agent-hook declares in a home."""
    link = f"C:/d/dotfiles/agent-hooks/current/{harness}/agent-hook.exe"
    names = "files-guard", "secrets-guard", "command-guard"
    handlers = [
        {"type": "command", "command": link, "args": [harness, "pre", "--hook", name]}
        for name in names
    ]
    return {"PreToolUse": [{"matcher": "Bash", "hooks": handlers}]}


class FakeHomesync:
    """homesync in memory: it answers the first line of a run with `told`, and
    each apply with that home's result. A home without one makes it end."""

    def __init__(self, told: dict | None = None, **results: dict) -> None:
        self.told = {
            "messages": [],
            "stopped": "",
            "release": "",
            "changed": False,
            "homes": [],
            **(told or {}),
        }
        self.results = results
        self.asked: list[dict] = []
        self.closed = False
        self.unready = ""  # why agent-hook has no render

    def offers(
        self, homes: Sequence[windows.Home], roots: Roots, env: Mapping[str, str]
    ) -> dict[str, Offer]:
        rendered = {home.key: declared(home.harness) for home in homes}
        return {
            key: offered(None if self.unready else hooks, self.unready)
            for key, hooks in rendered.items()
        }

    @contextmanager
    def start(self, env: Mapping[str, str]) -> Generator[FakeHomesync]:
        yield self
        self.closed = True

    def ask(self, request: dict, limit: float) -> dict:
        self.asked.append(request)
        if "apply" not in request:
            return self.first(request)
        if request["apply"] not in self.results:
            raise hooks.SyncStopped("homesync ended with exit 1 before it answered")
        return self.results[request["apply"]]

    def first(self, request: dict) -> dict:
        """The answer to a run's first line."""
        return self.told

    @property
    def runs(self) -> list[dict]:
        """What each run asked for its first home."""
        return [asked["homes"][0] for asked in self.asked if "homes" in asked]


SCRIPTS = {"Stop": []}
BARE = Registered({}, scripts={}, files=False)
HOME = windows.Home(
    "claude",
    Path("C:/h/.claude"),
    "claude",
    ("rtk-rewrite.sh",),
    lambda: BARE,
)


@dataclass
class Host:
    """One PC: what its homes have, which processes run, what Codex says."""

    roots: Roots
    homesync: FakeHomesync = field(default_factory=FakeHomesync)
    running: frozenset[Process] = frozenset()
    trusts: bool = True

    def run(self) -> windows.Machine:
        guard = lists.guard_hash(offered(declared("codex"), "").guards)

        def read_home(key: str) -> Registered:
            assert key == "codex"
            return BARE

        def retirement() -> ScriptRetirement:
            return ScriptRetirement(
                self.roots,
                read_home,
                lambda: [Listed(p, ("codex",), None) for p in self.running],
                lambda: Answer(guard, self.trusts),
            )

        return windows.Machine(self.roots, {}, retirement, self.homesync)

    def waits_for(self, stage: str, *pids: int) -> None:
        """An earlier sync listed these for the Codex home's next step."""
        guard = lists.guard_hash(offered(declared("codex"), "").guards)
        listed = frozenset(Process(pid, "t") for pid in pids)
        awaited = AwaitedProcesses(stage, guard, listed)
        lists.write(self.roots.retirement("codex"), awaited)


@pytest.fixture
def host(tmp_path: Path) -> Host:
    return Host(Roots(tmp_path / "data", tmp_path / "state"))


def test_a_session_asks_for_its_homes_and_tells_what_homesync_plans(
    host: Host, capsys: pytest.CaptureFixture[str]
) -> None:
    fake = host.homesync = FakeHomesync(
        {
            "messages": ["agent-hook: claude recovered: restored"],
            "changed": True,
            "homes": [
                {"key": "claude", "action": "link", "reason": "why", "changed": False}
            ],
        },
        claude={"key": "claude", "status": "committed", "message": "agent-hook: ok"},
    )
    with windows.open_session("sync", [HOME], host.run()) as session:
        assert capsys.readouterr().out == "agent-hook: claude recovered: restored\n"
        assert session.changed and not session.writes_shared_settings
        planned = session.plans["claude"]
        assert (planned.registration, planned.action, planned.reason) == (
            "settings.json",
            "link",
            "why",
        )
        result = session.apply_home("claude")
        assert (result.status, result.message) == ("committed", "agent-hook: ok")
        assert not fake.closed
    assert fake.closed
    assert fake.asked == [
        {
            "operation": "sync",
            "homes": [
                {
                    "key": "claude",
                    "directory": str(HOME.directory),
                    "harness": "claude",
                    "scripts": {},
                    "third_party": ["rtk-rewrite.sh"],
                    "older_guards": False,
                    "everything": True,
                }
            ],
            "registrations": [],
            "delete": False,
        },
        {"apply": "claude"},
    ]


def test_a_run_that_homesync_stops_is_stopped_after_its_messages(
    host: Host, capsys: pytest.CaptureFixture[str]
) -> None:
    host.homesync = FakeHomesync(
        {"messages": ["first"], "stopped": "no release: missing Go"}
    )
    with (
        pytest.raises(hooks.SyncStopped, match="no release: missing Go"),
        windows.open_session("install", [HOME], host.run()),
    ):
        pytest.fail("the session began")
    assert capsys.readouterr().out == "first\n"


def test_a_home_is_stopped_when_homesync_has_ended(host: Host) -> None:
    host.homesync = FakeHomesync(planned("claude", "register"))
    with windows.open_session("sync", [HOME], host.run()) as session:
        result = session.apply_home("claude")
    assert result.status == "stopped"
    assert result.message == (
        "agent-hook: claude stopped: homesync ended with exit 1 before it answered; "
        "run sync again"
    )


def planned(key: str, action: str, reason: str = "") -> dict:
    home = {"key": key, "action": action, "reason": reason, "changed": True}
    return {"homes": [home], "changed": True}


OURS = Registered(declared("codex"), scripts=SCRIPTS, files=True)
KEPT = {"scripts": SCRIPTS, "older_guards": True, "everything": False}
DROPPED = {"scripts": {}, "older_guards": False, "everything": True}
NEW = {"scripts": {}, "older_guards": True, "everything": True}  # it has none


def codex_home(*registered: Registered) -> windows.Home:
    """A Codex home that has these, one after the other, each time it is read."""
    left = list(registered)
    return windows.Home(
        "codex",
        Path("C:/h/.codex"),
        "codex",
        (),
        lambda: left.pop(0) if len(left) > 1 else left[0],
    )


def asked(home: dict) -> dict:
    return {name: home[name] for name in KEPT}


def test_a_codex_home_keeps_its_scripts_while_a_listed_process_runs(
    host: Host,
) -> None:
    host.homesync = FakeHomesync(planned("codex", "nothing"))
    host.waits_for(GUARDS, 41)
    host.running = frozenset({Process(41, "t")})
    with windows.open_session("sync", [codex_home(OURS)], host.run()) as session:
        assert session.retirement.places_scripts("codex")
    assert [asked(home) for home in host.homesync.runs] == [KEPT]


def test_a_codex_home_loses_its_scripts_when_every_listed_process_ended(
    host: Host,
) -> None:
    ok = {"status": "committed", "message": "wired"}
    host.homesync = FakeHomesync(planned("codex", "register"), codex=ok)
    host.waits_for(GUARDS, 41)
    with windows.open_session("sync", [codex_home(OURS)], host.run()) as session:
        # the files stay for the processes that this registration started with
        assert not session.retirement.deletes_scripts("codex")
        assert host.roots.retirement("codex").exists()
        assert session.apply_home("codex").status == "committed"
        # the list is used up before homesync writes
        assert not host.roots.retirement("codex").exists()
    assert [asked(home) for home in host.homesync.runs] == [DROPPED]


def test_a_new_home_that_homesync_cannot_wire_reports_the_failure(
    host: Host,
) -> None:
    # given: a new home, which agent-hook alone would guard
    why = "Codex's shell cannot run agent-hook"
    host.homesync = FakeHomesync(planned("codex", "scripts", why))
    with windows.open_session("sync", [codex_home(BARE)], host.run()) as session:
        _, problems = session.retirement.end(["codex"], None)
        assert any(why in problem for problem in problems)
        assert session.plans["codex"].reason == why
    assert [asked(home) for home in host.homesync.runs] == [
        NEW,
        {**KEPT, "scripts": {}},
    ]


def test_a_home_that_changed_before_the_lock_is_decided_again(host: Host) -> None:
    host.homesync = FakeHomesync(planned("codex", "register"))
    home = codex_home(BARE, OURS)
    with windows.open_session("sync", [home], host.run()) as session:
        assert session.retirement.places_scripts("codex")
    assert [asked(home) for home in host.homesync.runs] == [NEW, KEPT]


def test_a_home_that_never_holds_still_stops_the_run(host: Host) -> None:
    host.homesync = FakeHomesync(planned("codex", "register"))
    home = codex_home(BARE, OURS, BARE, OURS)
    with (
        pytest.raises(hooks.SyncStopped, match="a home changed while sync ran"),
        windows.open_session("sync", [home], host.run()),
    ):
        pytest.fail("the session began")
    assert len(host.homesync.runs) == 2


def test_a_registration_that_changed_after_the_decision_is_not_written(
    host: Host,
) -> None:
    host.homesync = FakeHomesync(planned("codex", "register"))
    host.waits_for(FILES, 41)
    alone = replace(OURS, scripts={})
    home = codex_home(alone, alone, replace(alone, scripts=SCRIPTS))
    with windows.open_session("sync", [home], host.run()) as session:
        result = session.apply_home("codex")
    assert (result.status, result.message) == (
        "stopped",
        "agent-hook: codex stopped: hooks.json changed while sync ran; run sync again",
    )
    assert "apply" not in host.homesync.asked[-1]
    assert host.roots.retirement("codex").exists()


def test_a_home_that_cannot_be_read_stops_alone(host: Host) -> None:
    def unreadable() -> Registered:
        raise ValueError("hooks.json is not JSON")

    codex = replace(codex_home(OURS), registered=unreadable)
    told = [
        *planned("claude", "nothing")["homes"],
        *planned("codex", "nothing")["homes"],
    ]
    ok = {"status": "committed", "message": "unchanged"}
    host.homesync = FakeHomesync({"homes": told}, claude=ok)
    with windows.open_session("sync", [HOME, codex], host.run()) as session:
        assert session.changed
        assert session.plans["codex"].action == "stop"
        assert session.apply_home("claude").status == "committed"
        stopped = session.apply_home("codex")
    assert (stopped.status, stopped.message) == (
        "stopped",
        (
            "agent-hook: codex stopped: cannot read the home's state: "
            "hooks.json is not JSON"
        ),
    )
    assert {"apply": "codex"} not in host.homesync.asked


def test_a_release_whose_guards_are_unknown_is_not_registered(host: Host) -> None:
    host.homesync = FakeHomesync(planned("codex", "register"))
    host.homesync.unready = "render: exits 2"
    with (
        pytest.raises(hooks.SyncStopped, match="codex: render: exits 2"),
        windows.open_session("sync", [codex_home(OURS)], host.run()),
    ):
        pytest.fail("the session began")


def test_an_uninstall_gives_every_home_its_scripts(host: Host) -> None:
    ok = {"status": "committed", "message": "uninstalled"}
    host.homesync = FakeHomesync(planned("codex", "unregister"), codex=ok)
    host.waits_for(GUARDS, 41)
    with windows.open_session("uninstall", [codex_home(OURS)], host.run()) as session:
        assert session.apply_home("codex").status == "committed"
    assert [asked(home) for home in host.homesync.runs] == [KEPT]


def _child(tmp_path: Path, body: str) -> list[str]:
    script = tmp_path / "child.py"
    script.write_text("import json, sys, time\n" + body, encoding="utf-8")
    return [sys.executable, str(script)]


ANSWERS = """
for line in sys.stdin:
    asked = json.loads(line)
    print(json.dumps({"got": asked}), flush=True)
open("closed", "w").close()
"""


def test_a_child_answers_line_by_line_until_its_input_closes(tmp_path: Path) -> None:
    argv = _child(tmp_path, ANSWERS)
    with windows.talk(argv, cwd=tmp_path, env=os.environ) as child:
        assert child.ask({"a": "日本語"}, 30) == {"got": {"a": "日本語"}}
        assert child.ask({"b": 2}, 30) == {"got": {"b": 2}}
        assert not (tmp_path / "closed").exists()
    assert (tmp_path / "closed").exists()


@pytest.mark.parametrize(
    ("body", "why"),
    [
        ("sys.stdin.readline(); sys.exit(3)", "ended with exit 3 before it answered"),
        ("print('no json', flush=True); time.sleep(60)", "answered no JSON object"),
        ("print('[]', flush=True); time.sleep(60)", "answered no JSON object"),
    ],
    ids=["ended", "not json", "not an object"],
)
def test_a_child_that_breaks_stays_broken(tmp_path: Path, body: str, why: str) -> None:
    with windows.talk(_child(tmp_path, body), cwd=tmp_path, env=os.environ) as child:
        for _ in range(2):
            with pytest.raises(hooks.SyncStopped, match=why):
                child.ask({}, 30)


def test_a_child_that_does_not_answer_is_not_waited_for(tmp_path: Path) -> None:
    argv = _child(tmp_path, "time.sleep(60)")
    began = time.monotonic()
    with windows.talk(argv, cwd=tmp_path, env=os.environ) as child:
        with pytest.raises(hooks.SyncStopped, match="no answer within 0.5 s"):
            child.ask({}, 0.5)
        with pytest.raises(hooks.SyncStopped, match="no answer within 0.5 s"):
            child.ask({}, 30)
    assert time.monotonic() - began < 20


def test_a_child_that_only_closes_its_output_is_named_so(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    monkeypatch.setattr(windows, "END_TIMEOUT", 0.2)
    argv = _child(tmp_path, "import os; os.close(1); time.sleep(60)")
    if sys.platform == "win32":
        # A venv's python.exe starts this one, and holds the output open.
        argv[0] = str(Path(sys.base_prefix) / "python.exe")
    with (
        windows.talk(argv, cwd=tmp_path, env=os.environ) as child,
        pytest.raises(hooks.SyncStopped, match="closed its output before it answered"),
    ):
        child.ask({}, 30)


def test_a_home_without_go_has_no_offer(host: Host, tmp_path: Path) -> None:
    offer = windows.GoPrograms().offers([HOME], host.roots, {"PATH": str(tmp_path)})
    assert offer == {"claude": Offer({}, "agent-hook: missing Go on PATH")}


def test_no_go_stops_the_run_before_it_begins(tmp_path: Path) -> None:
    with (
        pytest.raises(hooks.SyncStopped, match="homesync: missing Go on PATH"),
        windows.GoPrograms().start({"PATH": str(tmp_path)}),
    ):
        pytest.fail("it started")
