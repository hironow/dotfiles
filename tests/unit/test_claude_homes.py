"""Which Claude homes the doctor's Python checks read, and in which order."""

import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[2] / "scripts"))

import claude_homes


def test_the_homes_in_report_order() -> None:
    assert claude_homes.NAMES == (
        ".claude",
        ".claude-work-a",
        ".claude-work-b",
        ".claude-work-c",
        ".claude-work-d",
    )


def test_only_existing_homes_are_visited(tmp_path: Path) -> None:
    for name in (".claude-work-c", ".claude"):
        (tmp_path / name).mkdir()
    (tmp_path / ".claude-work-a").write_text("not a dir", encoding="utf-8")
    assert claude_homes.existing(tmp_path) == [
        tmp_path / ".claude",
        tmp_path / ".claude-work-c",
    ]
