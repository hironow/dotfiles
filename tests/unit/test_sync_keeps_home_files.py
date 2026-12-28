"""A sync leaves alone what a home's user put there (#886)."""

import os
import sys
from collections.abc import Callable
from dataclasses import replace
from pathlib import Path

import pytest
from _symlinks import requires_symlinks

sys.path.insert(0, str(Path(__file__).resolve().parents[2] / "scripts"))

import sync_agents as sync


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
    _write(folder / "agents/pack/shared/part.md", "part\n")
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


@pytest.fixture()
def run(
    dotfiles: Path,
    gemini: sync.AgentTarget,
    monkeypatch: pytest.MonkeyPatch,
    capsys: pytest.CaptureFixture[str],
) -> Callable[..., str]:
    """The command line, for a scratch home; returns what it printed."""

    def main(*args: str) -> str:
        monkeypatch.setattr(sync, "AGENTS", [gemini])
        monkeypatch.setattr(
            sys, "argv", ["sync_agents.py", "--dotfiles", str(dotfiles), *args]
        )
        capsys.readouterr()
        sync.main()
        return capsys.readouterr().out

    return main


@pytest.fixture()
def lived_in(
    dotfiles: Path, gemini: sync.AgentTarget, run: Callable[..., str]
) -> dict[str, Path]:
    """A synced home with a file of its own, and two whose sources are gone."""
    _write(dotfiles / "agents/retired.md", "retired\n")
    _write(dotfiles / "ROOT_AGENTS_docs_agents_retired.md", "retired\n")
    run("--yes", "g")
    (dotfiles / "agents/retired.md").unlink()
    (dotfiles / "ROOT_AGENTS_docs_agents_retired.md").unlink()
    home = gemini.directory
    return {
        "own": _write(home / "agents/mine.md", "mine\n"),
        "agent": home / "agents/retired.md",
        "guide": home / "docs/agents/retired.md",
    }


def _left(files: dict[str, Path]) -> set[str]:
    return {name for name, path in files.items() if path.exists()}


def test_a_sync_deletes_only_what_dotfiles_once_gave(
    lived_in: dict[str, Path], run: Callable[..., str]
) -> None:
    assert _left(lived_in) == {"own", "agent", "guide"}
    run("--yes", "g")
    assert _left(lived_in) == {"own"}


def test_an_override_deletes_what_only_the_home_has(
    lived_in: dict[str, Path], run: Callable[..., str]
) -> None:
    run("--override", "g")
    assert _left(lived_in) == set()


def test_a_sync_without_yes_does_not_offer_to_delete_what_only_the_home_has(
    lived_in: dict[str, Path],
    run: Callable[..., str],
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    monkeypatch.setattr(sync, "_confirm", lambda prompt: True)
    run("g")
    assert _left(lived_in) == {"own"}


@pytest.mark.parametrize("mode", ["--yes", "--preview"])
def test_what_only_the_home_has_is_named_as_kept_every_time(
    lived_in: dict[str, Path], run: Callable[..., str], mode: str
) -> None:
    run("--yes", "g")
    out = run(mode, "g")
    assert [line for line in out.splitlines() if "mine.md" in line and "kept" in line]
    assert "already in sync" in out


@pytest.mark.parametrize("mode", ["--yes", "--override"])
def test_the_preview_names_the_files_that_the_sync_deletes(
    gemini: sync.AgentTarget,
    lived_in: dict[str, Path],
    run: Callable[..., str],
    mode: str,
) -> None:
    deleted = [
        line.split() for line in run("--preview", mode, "g").splitlines() if "🗑️" in line
    ]
    named = {
        name
        for name, path in lived_in.items()
        if any(
            path.relative_to(gemini.directory).as_posix() in words for words in deleted
        )
    }
    before = _left(lived_in)
    run(mode, "g")
    assert named == before - _left(lived_in)


@pytest.mark.parametrize("mode", ["--yes", "--override"])
@pytest.mark.parametrize("newer", [False, True], ids=["same folder", "newer folder"])
@pytest.mark.parametrize(
    ("own", "named"),
    [
        ("own.md", "own.md"),
        (".own", ".own"),
        ("own/note.md", "own"),
        ("shared/own.md", "shared/own.md"),
    ],
)
def test_a_folder_item_keeps_what_only_the_home_has_in_it(
    dotfiles: Path,
    gemini: sync.AgentTarget,
    run: Callable[..., str],
    own: str,
    named: str,
    newer: bool,
    mode: str,
) -> None:
    # given: a synced folder with a file of the home's own in it
    run("--yes", "g")
    pack = gemini.directory / "agents/pack"
    _write(pack / own, "mine\n")
    if newer:
        _write(dotfiles / "agents/pack/shared/part.md", "newer\n")

    def said(out: str) -> list[str]:
        return [line for line in out.splitlines() if f" agents/pack/{named} [" in line]

    # when
    listed = run("--orphans", "g")
    preview, out = run("--preview", mode, "g"), run(mode, "g")

    # then: only an override deletes it, and every mode names it
    mine = {own: "mine\n"} if mode == "--yes" else {}
    assert _files(pack) == _files(dotfiles / "agents/pack") | mine
    [line] = said(preview)
    assert said(out) == [line] and f" agents/pack/{named}\n" in listed
    assert ("kept" if mode == "--yes" else "will be removed") in line
    assert ("agents/pack [CHANGED]" in preview) == newer
    again = run("--yes", "g")
    assert "already in sync" in again and said(again) == ([line] if mine else [])


@pytest.mark.skipif(os.name == "nt", reason="Windows deletes no read-only file")
@pytest.mark.parametrize("item", ["agents/reviewer.md", "agents/pack/agent.md"])
def test_a_read_only_copy_is_replaced(
    dotfiles: Path, gemini: sync.AgentTarget, run: Callable[..., str], item: str
) -> None:
    source, copy = dotfiles / item, gemini.directory / item
    source.chmod(0o444)
    run("--yes", "g")
    source.unlink()
    _write(source, "newer\n")
    run("--yes", "g")
    assert copy.read_text(encoding="utf-8") == "newer\n"


def _announced(preview: str) -> dict[tuple[str, str], str]:
    """What a preview says will happen, by home and item; no entry: it stays."""
    outcomes, home = {}, ""
    for line in preview.splitlines():
        if line.startswith("📋 "):
            home = line.removeprefix("📋 ").split(":")[0]
        for mark, outcome in (("🗑️", "gone"), ("[NEW]", "new"), ("[CHANGED]", "other")):
            if home and mark in line:
                outcomes[home, line.split()[2]] = outcome
    return outcomes


def _happened(before: dict, after: dict) -> dict[tuple[str, str], str]:
    return {
        key: "gone" if key not in after else "new" if key not in before else "other"
        for key in before | after
        if before.get(key) != after.get(key)
    }


@pytest.mark.parametrize("override", [False, True])
def test_the_preview_announces_what_the_sync_does_after_its_import(
    tmp_path: Path,
    dotfiles: Path,
    gemini: sync.AgentTarget,
    capsys: pytest.CaptureFixture[str],
    override: bool,
) -> None:
    # given: two synced homes; one is an import source with a new file, a new
    # folder, and a newer version, and the other has files of its own
    claude = sync.AgentTarget(
        tmp_path / "claude", name="Claude", key="claude", is_import_source=True
    )
    homes = [claude, gemini]
    sync.sync_mode(dotfiles, auto_yes=True, agents=homes)
    _write(claude.directory / "agents/new.md", "new\n")
    _write(claude.directory / "agents/kit/agent.md", "kit\n")
    newer = _write(claude.directory / "agents/reviewer.md", "newer\n")
    os.utime(newer, (4_000_000_000, 4_000_000_000))
    _write(gemini.directory / "agents/new.md", "another new\n")
    _write(gemini.directory / "agents/mine.md", "mine\n")

    def items() -> dict[tuple[str, str], dict[str, str]]:
        return {
            (home.name, f"agents/{path.name}"): _files(path)
            for home in homes
            for path in (home.directory / "agents").iterdir()
        }

    # when
    before = items()
    capsys.readouterr()
    sync.preview_mode(dotfiles, homes, override=override)
    announced = _announced(capsys.readouterr().out)
    sync.sync_mode(dotfiles, auto_yes=True, agents=homes, override=override)

    # then
    assert announced == _happened(before, items())
    assert (("Gemini", "agents/mine.md") in announced) == override


@pytest.mark.parametrize("item", ["new.md", "new/agent.md"])
@pytest.mark.parametrize("newest", ["One", "Two", "neither"])
@pytest.mark.parametrize("import_only", [False, True], ids=["sync", "import only"])
def test_the_preview_takes_the_same_one_of_two_copies_as_the_import(
    tmp_path: Path,
    dotfiles: Path,
    gemini: sync.AgentTarget,
    capsys: pytest.CaptureFixture[str],
    import_only: bool,
    newest: str,
    item: str,
) -> None:
    # given: two import sources, each with its own version of a new item
    homes = [
        replace(gemini, directory=tmp_path / name, name=name, is_import_source=True)
        for name in ("One", "Two")
    ]
    for home in homes:
        mtime = 1_800_000_000 + 60 * (home.name == newest)
        os.utime(
            _write(home.directory / "agents" / item, f"{home.name}\n"), (mtime, mtime)
        )

    def brought() -> list[str]:
        """What the output says of the item, home by home: imported, or not."""
        lines = [line.split() for line in capsys.readouterr().out.splitlines()]
        return [
            words[0]
            for words in lines
            if words[:1] in (["⬅️"], ["⚠️"]) and any("agents/new" in x for x in words)
        ]

    # when
    if import_only:
        sync.import_only_mode(dotfiles, homes, preview=True)
        announced = brought()
        sync.import_only_mode(dotfiles, homes)
    else:
        sync.preview_mode(dotfiles, homes)
        announced = brought()
        sync.sync_mode(dotfiles, auto_yes=True, agents=homes)

    # then: the newest wins, and the first of two of the same age
    assert announced == brought() == ["⬅️", "⬅️" if newest == "Two" else "⚠️"]
    winner = "Two" if newest == "Two" else "One"
    assert _files(dotfiles / "agents")[item] == f"{winner}\n"


@requires_symlinks
@pytest.mark.parametrize("home", [".", "home"])
def test_a_home_may_itself_be_behind_a_link(
    tmp_path: Path, dotfiles: Path, gemini: sync.AgentTarget, home: str
) -> None:
    (tmp_path / "real").mkdir()
    (tmp_path / "via").symlink_to(tmp_path / "real", target_is_directory=True)
    agent = replace(gemini, directory=tmp_path / "via" / home)
    stale = _write(agent.directory / "docs/agents/stale.md", "stale\n")
    sync.sync_mode(dotfiles, auto_yes=True, agents=[agent])
    assert _files(agent.directory / "agents") == _files(dotfiles / "agents")
    assert not stale.exists()
