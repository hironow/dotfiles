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

import agent_homes
import claude_homes
import sync_agents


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
