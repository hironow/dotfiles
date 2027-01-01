"""Unit tests for import-only mode.

Tests that:
1. import_only_mode runs Phase 1 (target -> dotfiles) and skips Phase 2-3.
2. The is_import_source filter is dropped when running import-only:
   ALL selected agents become import candidates.
3. A home edit replaces the last shared content regardless of timestamps.
4. A symlink in what a home could give stops the run, and no edit is lost.
"""

import os
import shutil
import sys
from functools import partial
from pathlib import Path
from tempfile import TemporaryDirectory

import pytest
from _committed import commit_all, git
from _symlinks import requires_symlinks

sys.path.insert(0, str(Path(__file__).resolve().parents[2] / "scripts"))

import agent_hook_release as release_tools
from sync_agents import (
    AgentTarget,
    _build_import_plan,
    _SyncManifest,
    import_only_mode,
    preview_mode,
    sync_mode,
)


def _make_skill(parent: Path, name: str, content: str = "skill") -> Path:
    """Create a minimal skill directory with SKILL.md."""
    skill_dir = parent / "skills" / name
    skill_dir.mkdir(parents=True, exist_ok=True)
    (skill_dir / "SKILL.md").write_text(f"# {name}\n{content}\n", encoding="utf-8")
    return skill_dir


def _make_command(parent: Path, name: str) -> Path:
    """Create a minimal command file (skills never import — declarative model)."""
    commands_dir = parent / "commands"
    commands_dir.mkdir(parents=True, exist_ok=True)
    command = commands_dir / f"{name}.md"
    command.write_text(f"# {name}\n", encoding="utf-8")
    return command


@pytest.fixture()
def workspace(tmp_path: Path) -> dict[str, Path]:
    """Create dotfiles + two target dirs."""
    dotfiles = tmp_path / "dotfiles"
    target_a = tmp_path / "target-a"
    target_b = tmp_path / "target-b"
    dotfiles.mkdir()
    target_a.mkdir()
    target_b.mkdir()
    (dotfiles / "ROOT_AGENTS.md").write_text("# base\n", encoding="utf-8")
    return {"dotfiles": dotfiles, "target_a": target_a, "target_b": target_b}


def test_import_only_imports_from_non_import_source_agent(
    workspace: dict[str, Path],
) -> None:
    """Selected agent without is_import_source should still be imported from
    in import-only mode (the flag is dropped)."""
    # given: target-a has a unique command, but its agent has is_import_source=False
    _make_command(workspace["target_a"], "from-a")
    agent = AgentTarget(
        directory=workspace["target_a"],
        name="A",
        key="a",
        is_import_source=False,
    )
    manifest = _SyncManifest()

    # when: build import plan ignoring is_import_source flag
    plan = _build_import_plan(workspace["dotfiles"], agent, manifest)

    # then: the new command is detected as importable regardless of the flag
    importable = [a for a in plan.items if a.status == "import"]
    assert any(a.relative_path == "commands/from-a.md" for a in importable)


def test_import_only_mode_does_not_create_target_files(
    workspace: dict[str, Path],
) -> None:
    """import_only_mode runs Phase 1 only — no forward sync, no orphan removal."""
    # given: dotfiles has a skill that is NOT in target-a
    _make_skill(workspace["dotfiles"], "only-in-dotfiles")
    # given: target-a has its own unique command to import
    _make_command(workspace["target_a"], "only-in-target")

    agent = AgentTarget(
        directory=workspace["target_a"],
        name="A",
        key="a",
    )

    # when: run import-only mode
    import_only_mode(workspace["dotfiles"], agents=[agent])

    # then: target-a's unique command landed in dotfiles
    assert (workspace["dotfiles"] / "commands" / "only-in-target.md").exists()

    # then: dotfiles' unique skill was NOT pushed into target-a
    assert not (workspace["target_a"] / "skills" / "only-in-dotfiles").exists()


@pytest.mark.parametrize("item", ["agents/rule.md", "agents/rule/agent.md"])
@pytest.mark.parametrize("home_is_newer_by", [-60, 0, 60])
def test_first_divergence_keeps_both_copies_regardless_of_time(
    workspace: dict[str, Path], item: str, home_is_newer_by: int
) -> None:
    # given: the same file, or folder, with another text on each side
    copies = {
        "dotfiles": workspace["dotfiles"] / item,
        "home": workspace["target_a"] / item,
    }
    changed_at = 1_800_000_000
    for side, path in copies.items():
        path.parent.mkdir(parents=True)
        path.write_text(f"{side}\n", encoding="utf-8")
        mtime = changed_at + (home_is_newer_by if side == "home" else 0)
        os.utime(path, (mtime, mtime))
    agent = AgentTarget(workspace["target_a"], name="A", key="a", is_import_source=True)

    commit_all(workspace["dotfiles"])

    # when
    with pytest.raises(SystemExit, match="^1$"):
        sync_mode(workspace["dotfiles"], auto_yes=True, agents=[agent])

    # then: each side retains its version
    texts = {side: path.read_text(encoding="utf-8") for side, path in copies.items()}
    assert texts == {"dotfiles": "dotfiles\n", "home": "home\n"}


def _newer_edit(workspace: dict[str, Path], item: str) -> list[AgentTarget]:
    """A home that is an import source and has a newer version of a file, which
    dotfiles has committed."""
    dotfiles, home, _ = workspace.values()
    agents = [AgentTarget(home, name="A", key="a", is_import_source=True)]
    for path in (dotfiles / item, home / item):
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text("old\n", encoding="utf-8")
    import_only_mode(dotfiles, agents)
    (home / item).write_text("edit\n", encoding="utf-8")
    os.utime(home / item, (4_000_000_000, 4_000_000_000))
    commit_all(dotfiles)
    return agents


RUNS = {
    "sync": partial(sync_mode, auto_yes=True),
    "preview": preview_mode,
    "import": import_only_mode,
    "import preview": partial(import_only_mode, preview=True),
}


FILE, FOLDER = "agents/rule.md", "agents/rule/agent.md"


@pytest.mark.parametrize("mode", ["sync", "import"])
def test_failed_import_preserves_the_whole_folder(
    workspace: dict[str, Path], monkeypatch: pytest.MonkeyPatch, mode: str
) -> None:
    dotfiles = workspace["dotfiles"]
    agents = _newer_edit(workspace, FOLDER)
    notes = (dotfiles / FOLDER).with_name("notes.md")
    notes.write_bytes(b"keep me")
    commit_all(dotfiles)
    before = _texts(dotfiles)

    def full_disk(source: Path, dest: Path, **kwargs: object) -> None:
        Path(dest).mkdir(parents=True, exist_ok=True)
        (Path(dest) / "agent.md").write_bytes(b"half")
        raise OSError("disk full")

    monkeypatch.setattr(shutil, "copytree", full_disk)
    expected = SystemExit if mode == "sync" else OSError
    with pytest.raises(expected, match="^1$" if mode == "sync" else "disk full"):
        RUNS[mode](dotfiles, agents=agents)

    assert _texts(dotfiles) == before
    assert list((dotfiles / "agents").iterdir()) == [notes.parent]


def test_failed_folder_install_restores_the_previous_folder(
    workspace: dict[str, Path], monkeypatch: pytest.MonkeyPatch
) -> None:
    dotfiles = workspace["dotfiles"]
    agents = _newer_edit(workspace, FOLDER)
    target = (dotfiles / FOLDER).parent
    (dotfiles / FOLDER).chmod(0o444)
    before = _texts(dotfiles)
    replace_path = Path.replace
    refused = False

    def busy(path: Path, destination: Path) -> Path:
        nonlocal refused
        if destination == target and not refused:
            refused = True
            raise PermissionError("folder in use")
        return replace_path(path, destination)

    monkeypatch.setattr(Path, "replace", busy)
    with pytest.raises(PermissionError, match="folder in use"):
        import_only_mode(dotfiles, agents)

    assert _texts(dotfiles) == before
    assert list(target.parent.iterdir()) == [target]
    assert not (dotfiles / FOLDER).stat().st_mode & 0o200


def test_a_failed_restore_never_turns_into_a_deletion(
    workspace: dict[str, Path],
    monkeypatch: pytest.MonkeyPatch,
    capsys: pytest.CaptureFixture[str],
) -> None:
    dotfiles, home, _ = workspace.values()
    agents = [AgentTarget(home, name="A", key="a", is_import_source=True)]
    target = (dotfiles / FOLDER).parent
    target.mkdir(parents=True)
    (dotfiles / FOLDER).write_bytes(b"original")
    sync_mode(dotfiles, agents=agents, auto_yes=True)
    commit_all(dotfiles)
    (home / FOLDER).write_bytes(b"my edit")
    replace_path = Path.replace

    def busy(path: Path, destination: Path) -> Path:
        if destination == target:
            raise PermissionError("folder in use")
        return replace_path(path, destination)

    with monkeypatch.context() as fault:
        fault.setattr(Path, "replace", busy)
        with pytest.raises(SystemExit, match="^1$"):
            sync_mode(dotfiles, agents=agents, auto_yes=True)
    capsys.readouterr()
    with pytest.raises(SystemExit, match="^1$"):
        sync_mode(dotfiles, agents=agents, auto_yes=True, override=True)
    [saved] = (dotfiles / "agents").glob("*/old/rule/agent.md")
    assert saved.read_bytes() == b"original"
    assert [path for path in saved.parents[2].rglob("*") if path.is_file()] == [saved]
    assert str(saved.parent) in capsys.readouterr().out
    assert (home / FOLDER).read_bytes() == b"my edit"


def test_partial_cleanup_does_not_suggest_restoring_a_damaged_copy(
    workspace: dict[str, Path],
    monkeypatch: pytest.MonkeyPatch,
    capsys: pytest.CaptureFixture[str],
) -> None:
    dotfiles = workspace["dotfiles"]
    agents = _newer_edit(workspace, FOLDER)
    cleanup = TemporaryDirectory.cleanup

    def interrupted(work: TemporaryDirectory[str]) -> None:
        saved = Path(work.name) / "old/rule/agent.md"
        if saved.exists():
            saved.unlink()
            raise OSError("cleanup interrupted")
        cleanup(work)

    with monkeypatch.context() as fault:
        fault.setattr(TemporaryDirectory, "cleanup", interrupted)
        with pytest.raises(OSError, match="cleanup interrupted"):
            import_only_mode(dotfiles, agents)
    capsys.readouterr()
    with pytest.raises(SystemExit, match="^1$"):
        sync_mode(dotfiles, True, agents)
    out = capsys.readouterr().out
    assert "unfinished cleanup" in out and "restore it" not in out
    assert (dotfiles / FOLDER).read_text(encoding="utf-8") == "edit\n"


@pytest.mark.parametrize("item", [FILE, FOLDER])
@pytest.mark.parametrize("mode", ["sync", "import"])
def test_an_import_replaces_a_read_only_file(
    workspace: dict[str, Path], item: str, mode: str
) -> None:
    # given: what an earlier import of a read-only file left in dotfiles
    agents = _newer_edit(workspace, item)
    old = workspace["dotfiles"] / item
    old.chmod(0o444)
    RUNS[mode](workspace["dotfiles"], agents=agents)
    assert old.read_text(encoding="utf-8") == "edit\n"


@pytest.mark.parametrize("mode", ["sync", "import"])
def test_an_import_does_not_write_into_another_name_of_the_file(
    workspace: dict[str, Path], mode: str
) -> None:
    # given: a file that git does not know, with the same inode as an item
    agents = _newer_edit(workspace, FILE)
    memo = workspace["target_b"] / "memo.md"
    os.link(workspace["dotfiles"] / FILE, memo)
    RUNS[mode](workspace["dotfiles"], agents=agents)
    assert memo.read_text(encoding="utf-8") == "old\n"
    assert (workspace["dotfiles"] / FILE).read_text(encoding="utf-8") == "edit\n"


@pytest.mark.parametrize("mode", ["sync", "import"])
def test_two_different_imports_leave_the_read_only_one_and_the_newer_one_intact(
    workspace: dict[str, Path], mode: str
) -> None:
    # given: a new item in two homes, read-only in the first, newer in the second
    dotfiles, *homes = workspace.values()
    copies = [home / FILE for home in homes]
    for path, permissions, changed_at in zip(
        copies, (0o444, 0o600), (1_800_000_000, 1_800_000_060), strict=True
    ):
        path.parent.mkdir()
        path.write_text(f"{changed_at}\n", encoding="utf-8")
        path.chmod(permissions)
        os.utime(path, (changed_at, changed_at))
    agents = [
        AgentTarget(home, name=home.name, key=home.name, is_import_source=True)
        for home in homes
    ]
    before = [
        (path.read_bytes(), path.stat().st_mtime, path.stat().st_mode)
        for path in copies
    ]

    # when
    with pytest.raises(SystemExit, match="^1$"):
        RUNS[mode](dotfiles, agents=agents)
    assert not (dotfiles / FILE).exists()
    assert [
        (path.read_bytes(), path.stat().st_mtime, path.stat().st_mode)
        for path in copies
    ] == before


def _texts(root: Path) -> dict[str, str]:
    return {
        path.relative_to(root).as_posix(): path.read_text(encoding="utf-8")
        for path in root.rglob("*")
        if path.is_file() and ".git" not in path.parts
    }


@pytest.mark.parametrize("mode", RUNS)
def test_import_preserves_every_file_that_only_dotfiles_has(
    workspace: dict[str, Path],
    capsys: pytest.CaptureFixture[str],
    monkeypatch: pytest.MonkeyPatch,
    mode: str,
) -> None:
    # given: two committed files that the home's newer folder does not have
    dotfiles = workspace["dotfiles"]
    for name in ("keep.md", "deep/keep.md"):
        path = dotfiles / "agents/rule" / name
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text("keep\n", encoding="utf-8")
    agents = _newer_edit(workspace, "agents/rule/agent.md")
    # and: a hook runs the sync for another repository
    monkeypatch.setenv("GIT_DIR", str(workspace["target_b"]))
    before = _texts(dotfiles).keys()

    # when
    RUNS[mode](dotfiles, agents=agents)

    # then
    lines = [line.split() for line in capsys.readouterr().out.splitlines()]
    named = {words[2] for words in lines if "from dotfiles:" in " ".join(words)}
    assert not named and not before - _texts(dotfiles).keys()
    for name in ("keep.md", "deep/keep.md"):
        assert (dotfiles / "agents/rule" / name).read_text(encoding="utf-8") == "keep\n"
    assert (dotfiles / FOLDER).read_text(encoding="utf-8") == (
        "old\n" if "preview" in mode else "edit\n"
    )


@pytest.mark.parametrize("read_whole", [True, False])
def test_an_answer_of_git_that_was_cut_is_not_taken_for_its_whole_answer(
    workspace: dict[str, Path],
    capsys: pytest.CaptureFixture[str],
    monkeypatch: pytest.MonkeyPatch,
    read_whole: bool,
) -> None:
    # given: a committed folder with more names than one answer can hold, and a
    # limit that holds a part of them, or not even that
    dotfiles = workspace["dotfiles"]
    (dotfiles / "agents/rule").mkdir(parents=True)
    names = [f"{number:04}.md" for number in range(150)]
    for name in names:
        (dotfiles / "agents/rule" / name).write_text("old\n", encoding="utf-8")
    agents = _newer_edit(workspace, FOLDER)
    limit = 2500 if read_whole else 1000
    monkeypatch.setattr(release_tools, "OUTPUT_LIMIT", limit)

    # when
    if read_whole:
        sync_mode(dotfiles, auto_yes=True, agents=agents)
    else:
        with pytest.raises(SystemExit):
            sync_mode(dotfiles, auto_yes=True, agents=agents)

    # then: it stops only when it cannot read all, and calls no file untracked
    lines = [x for x in capsys.readouterr().out.splitlines() if "⛔" in x]
    assert len(lines) == (0 if read_whole else 1)
    assert read_whole or ("too long" in lines[0] and ".md" not in lines[0])


UNSAVED = ["edit", "staged edit", "staged file", "untracked", "ignored"]
UNSAVED += ["assume-unchanged", "skip-worktree", "no repository", "no git"]
UNSAVED += ["submodule"]  # git status does not name what is in one
UNSAVED += ["no commit"]
UNSAVED += ["broken HEAD"]  # git status fails, and git ls-files does not


@pytest.mark.parametrize(
    ("mode", "item", "what", "replaces"),
    [
        *[("sync", FOLDER, what, True) for what in UNSAVED],
        *[("sync", FILE, what, True) for what in ("edit", "untracked", "ignored")],
        *[(mode, FOLDER, "untracked", True) for mode in RUNS if mode != "sync"],
        ("sync", FOLDER, "no git", False),
    ],
)
def test_an_import_replaces_only_what_git_could_give_back(
    workspace: dict[str, Path],
    capsys: pytest.CaptureFixture[str],
    monkeypatch: pytest.MonkeyPatch,
    mode: str,
    item: str,
    what: str,
    replaces: bool,
) -> None:
    # given: dotfiles has something in the item, or as the item, that git has not
    dotfiles = workspace["dotfiles"]
    (dotfiles / ".gitignore").write_text("*.local\n", encoding="utf-8")
    agents = _newer_edit(workspace, item)
    old = dotfiles / item
    if what == "no git":
        monkeypatch.setenv("PATH", str(workspace["target_b"]))
    elif what == "broken HEAD":
        (dotfiles / ".git/HEAD").write_text(f"{'1' * 40}\n", encoding="utf-8")
    elif what.startswith("no ") or (item == FILE and what != "edit"):
        # the repository goes, and a new one never knew the item
        (dotfiles / ".git").rename(workspace["target_b"] / ".git")
        if what != "no repository":
            git(dotfiles, "init", "-q")
        if what == "ignored":
            (dotfiles / ".gitignore").write_text("rule.md\n", encoding="utf-8")
        if item == FILE:
            git(dotfiles, "add", ".gitignore")
            git(dotfiles, "commit", "-q", "-m", "test")
    elif "edit" in what or "-" in what:
        if "-" in what:
            git(dotfiles, "update-index", f"--{what}", item)
        old.write_text("mine\n", encoding="utf-8")
        # The shared version itself has not been committed. A later home
        # edit still needs the Git check, even with a matching history.
        home_item = workspace["target_a"] / item
        home_item.write_text("mine\n", encoding="utf-8")
        import_only_mode(dotfiles, agents)
        home_item.write_text("edit\n", encoding="utf-8")
    elif what == "submodule":
        link = f"160000,{'1' * 40},agents/rule/sub"
        git(dotfiles, "update-index", "--add", "--cacheinfo", link)
        git(dotfiles, "commit", "-q", "-m", "submodule")
        (dotfiles / "agents/rule/sub").mkdir()
        (dotfiles / "agents/rule/sub/own.md").write_text("mine\n", encoding="utf-8")
    else:
        name = "own.local" if what == "ignored" else "own.md"
        old.with_name(name).write_text("mine\n", encoding="utf-8")
    if what.startswith("staged"):
        git(dotfiles, "add", "-A")
    # and: an import that replaces the item, or one that leaves it alone
    if not replaces:
        (workspace["target_a"] / item).write_bytes(old.read_bytes())
    before = _texts(workspace["dotfiles"].parent)

    # when, then
    if not replaces:
        RUNS[mode](dotfiles, agents=agents)
        assert "⛔" not in capsys.readouterr().out
        return
    with pytest.raises(SystemExit) as stopped:
        RUNS[mode](dotfiles, agents=agents)
    assert stopped.value.code == 1
    [line] = [x for x in capsys.readouterr().out.splitlines() if "⛔" in x]
    assert str(dotfiles / "/".join(item.split("/")[:2])) in line and "git" in line
    assert _texts(workspace["dotfiles"].parent) == before


@requires_symlinks
@pytest.mark.parametrize(
    "link", ["agents", "agents/kit", "agents/kit/more.md", "agents/new.md"]
)
@pytest.mark.parametrize("mode", RUNS)
def test_a_symlink_stops_the_import_and_no_edit_is_lost(
    workspace: dict[str, Path],
    tmp_path: Path,
    capsys: pytest.CaptureFixture[str],
    link: str,
    mode: str,
) -> None:
    # given: the home has a newer edit, and a link on the way to it or beside it
    dotfiles, home, _ = workspace.values()
    old = dotfiles / "agents/kit/agent.md"
    old.parent.mkdir(parents=True)
    old.write_text("old\n", encoding="utf-8")
    real = home if link.endswith(".md") else tmp_path / "away"
    edit = real / "agents/kit/agent.md"
    edit.parent.mkdir(parents=True)
    edit.write_text("edit\n", encoding="utf-8")
    os.utime(edit, (4_000_000_000, 4_000_000_000))
    (home / link).parent.mkdir(parents=True, exist_ok=True)
    leads_to = tmp_path / "secret" if real == home else real / link
    (home / link).symlink_to(leads_to, target_is_directory=real != home)
    is_source = "import" not in mode  # an import alone takes from any home
    agents = [AgentTarget(home, name="A", key="a", is_import_source=is_source)]

    # when
    with pytest.raises(SystemExit) as stopped:
        RUNS[mode](dotfiles, agents=agents)

    # then
    assert stopped.value.code == 1
    assert f"{home / link}: a symlink" in capsys.readouterr().out
    assert edit.read_text(encoding="utf-8") == "edit\n"
    assert old.read_text(encoding="utf-8") == "old\n"
    assert sorted(path.name for path in dotfiles.iterdir()) == [
        "ROOT_AGENTS.md",
        "agents",
    ]
