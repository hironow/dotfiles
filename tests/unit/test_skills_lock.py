"""Unit tests for scripts/skills_lock.py: what the doctor reads of the skills."""

import json
import sys
from pathlib import Path

import pytest

ROOT = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT / "scripts"))

import skills_lock


def _record(folder: str) -> dict[str, str]:
    return {**dict.fromkeys(skills_lock.FIELDS, "x"), "installed_dir": folder}


def _declare(root: Path, text: str) -> None:
    path = root / skills_lock.DUMP_RELATIVE
    path.parent.mkdir(parents=True)
    path.write_text(text, encoding="utf-8")


def test_the_committed_declaration_is_read() -> None:
    assert skills_lock.read_declared(ROOT)


def test_read_declared_names_the_folders(tmp_path: Path) -> None:
    _declare(
        tmp_path, json.dumps({"version": 1, "skills": [_record("b"), _record("a")]})
    )
    assert skills_lock.read_declared(tmp_path) == ["b", "a"]


def test_read_declared_survives_a_missing_file(tmp_path: Path) -> None:
    assert skills_lock.read_declared(tmp_path) is None


@pytest.mark.parametrize(
    "text",
    [
        "{not json",
        "[]",
        '{"version": 1}',
        '{"skills": 1}',
        '{"skills": ["a"]}',
        json.dumps({"skills": [{"installed_dir": "a"}]}),
        json.dumps({"skills": [_record("a") | {"more": "x"}]}),
    ],
)
def test_read_declared_survives_a_declaration_that_is_none(
    tmp_path: Path, text: str
) -> None:
    # One bad file must not blind the whole ai-tools section of `just doctor`.
    _declare(tmp_path, text)
    assert skills_lock.read_declared(tmp_path) is None


def test_missing_from_store_reports_the_sorted_gap() -> None:
    declared = ["zeta", "alpha", "held"]
    assert skills_lock.missing_from_store(declared, ["held", "x"]) == ["alpha", "zeta"]
    assert skills_lock.missing_from_store(["review"], []) == ["review"]


def test_store_dirs_leaves_out_the_trash_and_files(tmp_path: Path) -> None:
    store = tmp_path / ".agents" / "skills"
    (store / "review").mkdir(parents=True)
    (store / ".trash").mkdir()
    (store / "notes.txt").write_text("x", encoding="utf-8")
    assert skills_lock.store_dirs(tmp_path) == {"review"}
    assert skills_lock.store_dirs(tmp_path / "gone") == set()
