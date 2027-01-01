"""One declaration names the agent homes, and its consumers read it.

A list per consumer would need a new home added in several places, and a miss
would be silent. These tests run the Python consumers and compare what they hold
with what the declaration says.
"""

import json
import sys
from pathlib import Path

import pytest

ROOT = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT / "scripts"))
sys.path.insert(0, str(Path(__file__).resolve().parent))

import agent_homes
import claude_homes
import sync_agents
from _symlinks import requires_symlinks


def test_the_declaration_is_committed_and_complete():
    homes = agent_homes.declared()
    assert homes, "the declaration names no home"
    for home in homes:
        assert home.key and home.folder
        assert home.kind in {"claude", "codex", "gemini"}
        assert isinstance(home.skills, bool)
    keys = [home.key for home in homes]
    assert len(set(keys)) == len(keys), "a key is declared twice"


def test_claude_homes_names_come_from_the_declaration():
    expected = tuple(h.folder for h in agent_homes.declared() if h.kind == "claude")
    assert claude_homes.NAMES == expected


def test_sync_targets_come_from_the_declaration():
    expected = [Path.home() / h.folder for h in agent_homes.declared()]
    assert [agent.directory for agent in sync_agents.AGENTS] == expected
    assert [agent.key for agent in sync_agents.AGENTS] == [
        h.key for h in agent_homes.declared()
    ]


@pytest.mark.parametrize("name", ["one", "2-b"])
def test_an_account_home_is_the_folder_that_was_named(tmp_path, name):
    (tmp_path / ".claude-accounts" / name).mkdir(parents=True)
    home = agent_homes.account(tmp_path, f"account-{name}")
    assert home == agent_homes.Home(
        f"account-{name}", f".claude-accounts/{name}", "claude", skills=False
    )


@pytest.mark.parametrize(
    ("name", "reason"),
    [
        ("three", "no such folder"),
        ("file", "no such folder"),
        # the folder is Two, and some disks give it for this name as well
        ("two", "no such folder"),
        ("Two", "may only have"),
        ("..", "may only have"),
        ("one/inside", "may only have"),
        ("one\n", "may only have"),
        ("", "may only have"),
    ],
)
def test_a_name_that_is_no_account_home_is_refused(tmp_path, name, reason):
    place = tmp_path / ".claude-accounts"
    for folder in ("one/inside", "Two"):
        (place / folder).mkdir(parents=True)
    (place / "file").write_text("", encoding="utf-8")
    with pytest.raises(ValueError, match=reason) as refused:
        agent_homes.account(tmp_path, f"account-{name}")
    assert repr(f"account-{name}") in str(refused.value)


@pytest.mark.parametrize(("listed", "named"), [("One", "one"), ("one", "one")])
def test_a_disk_that_ignores_case_gives_only_the_folder_it_lists(
    tmp_path, monkeypatch, listed, named
):
    """A disk that ignores case answers yes for either spelling, so a test on
    one that keeps case would not reach the check. Make every disk ignore it."""
    (tmp_path / ".claude-accounts" / listed).mkdir(parents=True)
    monkeypatch.setattr(Path, "is_dir", lambda self: True)
    if listed == named:
        home = agent_homes.account(tmp_path, f"account-{named}")
        assert home.folder == f".claude-accounts/{listed}"
        return
    with pytest.raises(ValueError, match="no such folder"):
        agent_homes.account(tmp_path, f"account-{named}")


def test_without_the_place_there_is_no_account_home(tmp_path):
    with pytest.raises(ValueError, match="no such folder"):
        agent_homes.account(tmp_path, "account-one")


@requires_symlinks
@pytest.mark.parametrize("link", ["one", "gone", "."])
def test_a_link_is_no_account_home(tmp_path, link):
    elsewhere = tmp_path / "elsewhere"
    (elsewhere / "one").mkdir(parents=True)
    place = tmp_path / ".claude-accounts"
    if link == ".":
        place.symlink_to(elsewhere, target_is_directory=True)
    else:
        place.mkdir()
        (place / "one").symlink_to(elsewhere / link, target_is_directory=True)
    with pytest.raises(ValueError, match="a link"):
        agent_homes.account(tmp_path, "account-one")


def test_the_settings_of_every_account_home_are_found_for_a_reader(tmp_path):
    assert agent_homes.account_settings(tmp_path) == ()
    place = tmp_path / ".claude-accounts"
    for name in ("Two", "one", "empty"):
        (place / name).mkdir(parents=True)
    written = [place / name / "settings.json" for name in ("Two", "one")]
    for path in (*written, place / ".DS_Store"):
        path.write_text("{}", encoding="utf-8")
    found = agent_homes.account_settings(tmp_path)
    assert {path for path in found if path.exists()} == set(written)
    # a reader can ask for each of them: none is below a file
    assert all(path.parent.is_dir() for path in found)


def test_a_place_that_cannot_be_listed_is_not_an_empty_one(tmp_path):
    (tmp_path / ".claude-accounts").write_text("", encoding="utf-8")
    with pytest.raises(OSError):
        agent_homes.account_settings(tmp_path)


def test_an_unreadable_declaration_names_the_file(tmp_path):
    broken = tmp_path / "agent-homes.json"
    broken.write_text("{not json", encoding="utf-8")
    with pytest.raises(ValueError, match="agent-homes.json"):
        agent_homes.declared(broken)


@pytest.mark.parametrize(
    "payload",
    [
        {"version": 1},
        {"version": 1, "homes": {}},
        {"version": 1, "homes": [{"key": "x"}]},
        {
            "version": 1,
            "homes": [{"key": "x", "folder": ".x", "kind": "zzz", "skills": True}],
        },
    ],
)
def test_a_wrong_shape_names_the_file(tmp_path, payload):
    broken = tmp_path / "agent-homes.json"
    broken.write_text(json.dumps(payload), encoding="utf-8")
    with pytest.raises(ValueError, match="agent-homes.json"):
        agent_homes.declared(broken)
