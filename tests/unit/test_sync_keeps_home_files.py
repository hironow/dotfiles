"""A sync leaves alone what a home's user put there (#886)."""

import sys
from pathlib import Path

import pytest
from _symlinks import requires_symlinks

sys.path.insert(0, str(Path(__file__).resolve().parents[2] / "scripts"))

import sync_agents as sync

SOURCES = {
    "GEMINI.md": "ROOT_AGENTS.md",
    "docs/agents/guide.md": "ROOT_AGENTS_docs_agents_guide.md",
    "agents/reviewer.md": "agents/reviewer.md",
    "agents/pack": "agents/pack",
}


def _write(path: Path, text: str) -> Path:
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(text, encoding="utf-8")
    return path


@pytest.fixture()
def dotfiles(tmp_path: Path) -> Path:
    folder = tmp_path / "dotfiles"
    _write(folder / "ROOT_AGENTS.md", "Read docs/agents/guide.md\n")
    _write(folder / "ROOT_AGENTS_docs_agents_guide.md", "See docs/agents/guide.md\n")
    _write(folder / "agents/reviewer.md", "reviewer\n")
    _write(folder / "agents/pack/agent.md", "pack\n")
    return folder


@pytest.fixture()
def gemini(tmp_path: Path) -> sync.AgentTarget:
    return sync.AgentTarget(
        tmp_path / "gemini", name="Gemini", key="gemini", main_file="GEMINI.md"
    )


def _files(root: Path) -> dict[str, str]:
    """Every file below a path, or the file itself, with its text."""
    paths = [root] if root.is_file() else sorted(root.rglob("*"))
    return {
        path.relative_to(root).as_posix(): path.read_text(encoding="utf-8")
        for path in paths
        if path.is_file()
    }


@requires_symlinks
@pytest.mark.parametrize("points_to", ["other text", "same text", "source", "nothing"])
@pytest.mark.parametrize("item", list(SOURCES))
def test_a_symlink_gives_way_to_a_real_copy_and_its_target_stays(
    tmp_path: Path,
    dotfiles: Path,
    gemini: sync.AgentTarget,
    item: str,
    points_to: str,
) -> None:
    # given: a synced home, where one item is then a link to somewhere else
    sync.sync_mode(dotfiles, auto_yes=True, agents=[gemini])
    copy = gemini.directory / item
    synced = _files(copy)
    linked = dotfiles / SOURCES[item] if points_to == "source" else tmp_path / "mine"
    if points_to in {"other text", "same text"}:
        for name, text in synced.items():
            _write(linked / name, text if points_to == "same text" else "my note\n")
    before = _files(linked)
    sync._remove(copy)
    copy.symlink_to(linked, target_is_directory=linked.is_dir())

    # when
    sync.sync_mode(dotfiles, auto_yes=True, agents=[gemini])

    # then
    assert not copy.is_symlink()
    assert _files(copy) == synced
    assert _files(linked) == before
    assert linked.exists() == (points_to != "nothing")
