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


@requires_symlinks
@pytest.mark.parametrize("mode", ["--yes", "--override"])
def test_links_in_a_folder_item_give_way_and_what_they_lead_to_stays(
    tmp_path: Path,
    dotfiles: Path,
    gemini: sync.AgentTarget,
    run: Callable[..., str],
    mode: str,
) -> None:
    # given: a file and a folder of the folder item are links to somewhere else
    note = _write(tmp_path / "away/note.md", "note\n")
    _write(tmp_path / "away/folder/part.md", "mine\n")
    _write(tmp_path / "away/folder/own.md", "mine\n")
    before = _files(tmp_path / "away")
    pack = gemini.directory / "agents/pack"
    pack.mkdir(parents=True)
    (pack / "agent.md").symlink_to(note)
    (pack / "shared").symlink_to(tmp_path / "away/folder", target_is_directory=True)

    # when
    said = run("--preview", mode, "g") + run(mode, "g")

    # then
    assert _files(pack) == _files(dotfiles / "agents/pack")
    assert not (pack / "agent.md").is_symlink() and not (pack / "shared").is_symlink()
    assert _files(tmp_path / "away") == before and "own.md" not in said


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
@pytest.mark.parametrize("mode", ["--yes", "--override"])
@pytest.mark.parametrize("leads_to", ["outside", "the home", "nowhere"])
@pytest.mark.parametrize("folder", ["agents", "docs", "docs/agents"])
def test_a_home_with_a_link_for_a_folder_is_left_as_it_is(
    tmp_path: Path,
    dotfiles: Path,
    gemini: sync.AgentTarget,
    lived_in: dict[str, Path],
    run: Callable[..., str],
    capsys: pytest.CaptureFixture[str],
    folder: str,
    leads_to: str,
    mode: str,
) -> None:
    # given: files to delete, and to write, in a folder that is behind a link
    for source in SOURCES.values():
        if source.endswith(".md"):
            _write(dotfiles / source, "newer\n")
    _write(gemini.directory / "agents/pack/own.md", "mine\n")
    link = gemini.directory / folder
    place = (gemini.directory if leads_to == "the home" else tmp_path) / "away"
    link.rename(tmp_path / "lost" if leads_to == "nowhere" else place)
    link.symlink_to(place, target_is_directory=True)
    before = _files(tmp_path)

    # when
    preview = run("--preview", mode, "g")
    with pytest.raises(SystemExit) as stopped:
        run(mode, "g")
    out = capsys.readouterr().out

    # then: both say the same, and every file is as it was
    [refusal] = [line for line in preview.splitlines() if "⛔" in line]
    assert refusal in out.splitlines() and f": {folder}." in refusal
    assert _announced(preview) == {} and stopped.value.code == 1
    assert link.is_symlink() and _files(tmp_path) == before
    assert ("pack/own.md" in run("--orphans", "g")) == (folder != "agents")


@requires_symlinks
def test_a_home_left_as_it_is_holds_up_no_other_and_is_synced_without_the_link(
    tmp_path: Path, dotfiles: Path, gemini: sync.AgentTarget
) -> None:
    homes = [gemini, replace(gemini, directory=tmp_path / "other", name="Other")]
    gemini.directory.mkdir()
    (gemini.directory / "agents").symlink_to(tmp_path, target_is_directory=True)
    with pytest.raises(SystemExit):
        sync.sync_mode(dotfiles, auto_yes=True, agents=homes)
    assert _files(tmp_path / "other/agents") == _files(dotfiles / "agents")
    (gemini.directory / "agents").unlink()
    sync.sync_mode(dotfiles, auto_yes=True, agents=homes)
    assert _files(gemini.directory / "agents") == _files(dotfiles / "agents")


@requires_symlinks
def test_what_is_behind_a_link_does_not_stop_the_other_homes(
    tmp_path: Path, dotfiles: Path, gemini: sync.AgentTarget
) -> None:
    # given: behind the link, a folder has the name of a file that sync compares
    (tmp_path / "away/agents/guide.md").mkdir(parents=True)
    gemini.directory.mkdir()
    (gemini.directory / "docs").symlink_to(tmp_path / "away", target_is_directory=True)
    homes = [gemini, replace(gemini, directory=tmp_path / "other", name="Other")]

    # when
    with pytest.raises(SystemExit):
        sync.sync_mode(dotfiles, auto_yes=True, agents=homes)

    # then
    assert _files(tmp_path / "other/agents") == _files(dotfiles / "agents")


@pytest.mark.parametrize("override", [False, True], ids=["plain", "override"])
@pytest.mark.parametrize("imports", [False, True], ids=["home", "import source"])
@pytest.mark.parametrize(
    "item",
    ["GEMINI.md", "docs/agents/guide.md", "agents/reviewer.md", "agents/pack/agent.md"],
)
def test_a_folder_with_the_name_of_a_file_is_left_as_it_is(
    tmp_path: Path,
    dotfiles: Path,
    gemini: sync.AgentTarget,
    capsys: pytest.CaptureFixture[str],
    item: str,
    imports: bool,
    override: bool,
) -> None:
    # given: in the folder, a newer file with the name that a copy into it takes
    home = replace(gemini, is_import_source=imports)
    other = replace(gemini, directory=tmp_path / "other", name="Other")
    source = dotfiles / SOURCES.get(item, item)
    mine = _write(home.directory / item / source.name, "mine\n")
    os.utime(mine, (4_000_000_000, 4_000_000_000))
    before = _files(home.directory), _files(dotfiles)

    # when
    sync.preview_mode(dotfiles, [home, other], override=override)
    preview = capsys.readouterr().out
    with pytest.raises(SystemExit) as stopped:
        sync.sync_mode(dotfiles, True, [home, other], override=override)
    out = capsys.readouterr().out

    # then: both say the same, and only the other home is synced
    [refusal] = [line for line in preview.splitlines() if "⛔" in line]
    assert refusal in out.splitlines() and f": {item}." in refusal
    assert stopped.value.code == 1
    (dotfiles / sync.MANIFEST_FILE).unlink()
    assert (_files(home.directory), _files(dotfiles)) == before
    assert _files(other.directory / "agents") == _files(dotfiles / "agents")


@pytest.mark.parametrize("override", [False, True], ids=["plain", "override"])
@pytest.mark.parametrize(
    ("place", "named"),
    [
        ("agents/pack", "agents/pack"),
        ("agents", "agents"),
        ("docs", "docs"),
        ("docs/agents", "docs/agents"),
        (".", "the home itself"),
    ],
)
def test_a_file_with_the_name_of_a_folder_is_left_as_it_is(
    tmp_path: Path,
    dotfiles: Path,
    gemini: sync.AgentTarget,
    capsys: pytest.CaptureFixture[str],
    place: str,
    named: str,
    override: bool,
) -> None:
    homes = [gemini, replace(gemini, directory=tmp_path / "other", name="Other")]
    _write(gemini.directory / place, "mine\n")
    before = _files(gemini.directory)

    # when
    sync.preview_mode(dotfiles, homes, override=override)
    preview = capsys.readouterr().out
    with pytest.raises(SystemExit):
        sync.sync_mode(dotfiles, True, homes, override=override)
    out = capsys.readouterr().out

    # then: both say the same, and only the other home is synced
    assert _files(gemini.directory) == before
    assert _files(tmp_path / "other/agents") == _files(dotfiles / "agents")
    [refusal] = [line for line in preview.splitlines() if "⛔" in line]
    assert refusal in out.splitlines() and f": {named}." in refusal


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


@requires_symlinks
@pytest.mark.parametrize("mode", ["--yes", "--override"])
@pytest.mark.parametrize("folder", ["commands", "agents", "docs", "docs/agents"])
def test_nothing_behind_a_link_is_looked_at_for_deletion(
    tmp_path: Path,
    dotfiles: Path,
    gemini: sync.AgentTarget,
    run: Callable[..., str],
    folder: str,
    mode: str,
) -> None:
    # given: what dotfiles gave to the folder is retired, and it is behind a link
    _write(dotfiles / "commands/retired.md", "retired\n")
    run("--yes", "g")
    for source in (*dotfiles.glob("ROOT_AGENTS_*"), *dotfiles.glob("[ac]*/*")):
        sync._remove(source)
    link, away = gemini.directory / folder, tmp_path / "away"
    link.rename(away)
    link.symlink_to(away, target_is_directory=True)
    _write(away / "mine.md", "mine\n")
    before = _files(away)

    # when
    said = [run(*args, "g") for args in (("--preview", mode), ("--orphans",), (mode,))]

    # then
    assert _files(away) == before
    assert not [line for out in said for line in out.splitlines() if "mine.md" in line]
