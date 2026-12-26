"""The Windows hook session: what Python asks homesync, and what it makes of
the answers. A child process of this test's own plays homesync."""

from __future__ import annotations

import os
import sys
import time
from collections.abc import Generator, Mapping, Sequence
from contextlib import contextmanager
from pathlib import Path

import pytest

sys.path.insert(0, str(Path(__file__).resolve().parents[2] / "scripts"))

import agent_hook_sync as hooks
import agent_hook_windows as windows
from agent_hook_retirement_facts import Offer, offered
from agent_hook_wiring import Roots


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
    """homesync in memory: it answers the first line with `told`, and each
    apply with that home's result. A home without one makes it end."""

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
            return self.told
        if request["apply"] not in self.results:
            raise hooks.SyncStopped("homesync ended with exit 1 before it answered")
        return self.results[request["apply"]]


HOME = windows.Home(
    "claude", Path("C:/h/.claude"), "claude", {"Stop": []}, ("rtk-rewrite.sh",)
)


def test_a_session_asks_for_its_homes_and_tells_what_homesync_plans(
    capsys: pytest.CaptureFixture[str],
) -> None:
    fake = FakeHomesync(
        {
            "messages": ["agent-hook: claude recovered: restored"],
            "changed": True,
            "homes": [
                {"key": "claude", "action": "keep", "reason": "why", "changed": False}
            ],
        },
        claude={"key": "claude", "status": "committed", "message": "agent-hook: ok"},
    )
    with windows.open_session("sync", [HOME], windows.Machine({}, fake)) as session:
        assert capsys.readouterr().out == "agent-hook: claude recovered: restored\n"
        assert session.changed and not session.writes_shared_settings
        planned = session.plans["claude"]
        assert (planned.registration, planned.action, planned.reason) == (
            "settings.json",
            "keep",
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
                    "scripts": {"Stop": []},
                    "third_party": ["rtk-rewrite.sh"],
                }
            ],
            "registrations": [],
            "delete": False,
        },
        {"apply": "claude"},
    ]


def test_a_run_that_homesync_stops_is_stopped_after_its_messages(
    capsys: pytest.CaptureFixture[str],
) -> None:
    fake = FakeHomesync({"messages": ["first"], "stopped": "no release: missing Go"})
    with (
        pytest.raises(hooks.SyncStopped, match="no release: missing Go"),
        windows.open_session("install", [HOME], windows.Machine({}, fake)),
    ):
        pytest.fail("the session began")
    assert capsys.readouterr().out == "first\n"


def test_a_home_is_stopped_when_homesync_has_ended() -> None:
    fake = FakeHomesync()
    with windows.open_session("sync", [HOME], windows.Machine({}, fake)) as session:
        result = session.apply_home("claude")
    assert result.status == "stopped"
    assert result.message == (
        "agent-hook: claude stopped: homesync ended with exit 1 before it answered; "
        "run sync again"
    )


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


def test_a_home_without_go_has_no_offer(tmp_path: Path) -> None:
    roots = Roots(tmp_path / "data", tmp_path / "state")
    offer = windows.GoPrograms().offers([HOME], roots, {"PATH": str(tmp_path)})
    assert offer == {"claude": Offer({}, "agent-hook: missing Go on PATH")}


def test_no_go_stops_the_run_before_it_begins(tmp_path: Path) -> None:
    with (
        pytest.raises(hooks.SyncStopped, match="homesync: missing Go on PATH"),
        windows.GoPrograms().start({"PATH": str(tmp_path)}),
    ):
        pytest.fail("it started")
