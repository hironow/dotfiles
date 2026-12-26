"""Codex's answer about agent-hook's guards (agent_hook_retirement.py)."""

import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT / "scripts"))

import agent_hook_retirement as retirement
from agent_hook_retirement import Answer


def test_an_answer_is_read_as_it_was_written(tmp_path: Path) -> None:
    path = tmp_path / "answer.json"
    assert retirement.read_answer(path) is None
    retirement.write_answer(path, Answer("ab12", runs=False))
    assert retirement.read_answer(path) == Answer("ab12", runs=False)
    path.write_text('{"guard": "ab12"}', encoding="utf-8")
    assert retirement.read_answer(path) is None
