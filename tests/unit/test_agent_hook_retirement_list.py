"""The list a home's retirement waits for, as a file (agent_hook_retirement_list.py)."""

import json
import sys
from pathlib import Path

import pytest

sys.path.insert(0, str(Path(__file__).resolve().parents[2] / "scripts"))

import agent_hook_retirement_list as lists
from agent_hook_retirement_policy import FILES, GUARDS, AwaitedProcesses, Process
from agent_hook_wiring import Roots

AWAITED = AwaitedProcesses(
    GUARDS, "ab12", frozenset({Process(41, "b00t:777"), Process(7, "b00t:3")})
)


@pytest.fixture
def path(tmp_path: Path) -> Path:
    return Roots(tmp_path / "data", tmp_path / "state").retirement("codex")


def test_a_list_is_kept_between_two_syncs(path):
    # given: a machine without a state folder
    assert lists.read(path) is None

    # when / then: it is written, replaced, dropped, and dropped again
    lists.write(path, AWAITED)
    assert lists.read(path) == AWAITED
    later = AwaitedProcesses(FILES, "ab12", frozenset())
    lists.write(path, later)
    assert lists.read(path) == later
    lists.write(path, None)
    lists.write(path, None)
    assert lists.read(path) is None
    assert list(path.parent.iterdir()) == []


def test_each_home_has_its_own_list(tmp_path):
    roots = Roots(tmp_path / "data", tmp_path / "state")

    assert roots.retirement("codex") != roots.retirement("claude")
    # the recovery of a cut switch reads every switch-*.json there
    assert not roots.retirement("codex").match("switch-*.json")


@pytest.mark.parametrize(
    "change",
    [
        {"version": 2},
        {"stage": None},
        {"guard": 5},
        {"processes": {}},
        {"processes": [41]},
        {"processes": [{"pid": "41", "started": "b"}]},
        {"processes": [{"pid": 41}]},
    ],
)
def test_a_list_in_another_form_is_no_list(path, change):
    # given
    lists.write(path, AWAITED)
    value = json.loads(path.read_bytes())

    # when
    path.write_text(json.dumps({**value, **change}), encoding="utf-8")

    # then: the wait starts again
    assert lists.read(path) is None


@pytest.mark.parametrize("raw", [b"", b'{"version": 1', b"\xff\xfe", b"[]"])
def test_a_cut_file_is_no_list(path, raw):
    path.parent.mkdir(parents=True)
    path.write_bytes(raw)

    assert lists.read(path) is None


def test_a_list_that_cannot_be_read_is_no_list(path):
    path.mkdir(parents=True)

    assert lists.read(path) is None


def test_a_failed_write_leaves_nothing_behind(path):
    # given: a folder where the list belongs
    path.mkdir(parents=True)

    # when
    with pytest.raises(OSError):
        lists.write(path, AWAITED)

    # then
    assert list(path.parent.iterdir()) == [path]


def test_the_hash_follows_the_guards_and_not_the_order_of_their_members():
    group = {"matcher": "Bash", "hooks": [{"type": "command", "command": "g"}]}
    turned = dict(reversed(group.items()))
    changed = {**group, "matcher": "Bash|Edit"}

    assert lists.guard_hash({"PreToolUse": [group]}) == lists.guard_hash(
        {"PreToolUse": [turned]}
    )
    assert lists.guard_hash({"PreToolUse": [group]}) != lists.guard_hash(
        {"PreToolUse": [changed]}
    )
