"""Unit tests for import-only mode.

Tests that:
1. import_only_mode runs Phase 1 (target -> dotfiles) and skips Phase 2-3.
2. The is_import_source filter is dropped when running import-only:
   ALL selected agents become import candidates.
3. In a sync, a home's copy replaces the one in dotfiles only when it is newer.
4. A symlink in what a home could give stops the run, and no edit is lost.
"""

import os
import sys
from functools import partial
from pathlib import Path

import pytest
from _committed import commit_all
from _symlinks import requires_symlinks

sys.path.insert(0, str(Path(__file__).resolve().parents[2] / "scripts"))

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
@pytest.mark.parametrize(
    ("home_is_newer_by", "winner"), [(-60, "dotfiles"), (0, "dotfiles"), (60, "home")]
)
def test_only_a_newer_home_copy_replaces_the_one_in_dotfiles(
    workspace: dict[str, Path], item: str, home_is_newer_by: int, winner: str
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

    # when
    sync_mode(workspace["dotfiles"], auto_yes=True, agents=[agent])

    # then: both sides hold the same version
    texts = {side: path.read_text(encoding="utf-8") for side, path in copies.items()}
    assert texts == {"dotfiles": f"{winner}\n", "home": f"{winner}\n"}


def _newer_edit(workspace: dict[str, Path], item: str) -> list[AgentTarget]:
    """A home that is an import source and has a newer version of a file, which
    dotfiles has committed."""
    dotfiles, home, _ = workspace.values()
    for path, text in ((dotfiles / item, "old\n"), (home / item, "edit\n")):
        path.parent.mkdir(parents=True)
        path.write_text(text, encoding="utf-8")
    os.utime(home / item, (4_000_000_000, 4_000_000_000))
    commit_all(dotfiles)
    return [AgentTarget(home, name="A", key="a", is_import_source=True)]


RUNS = {
    "sync": partial(sync_mode, auto_yes=True),
    "preview": preview_mode,
    "import": import_only_mode,
    "import preview": partial(import_only_mode, preview=True),
}


@pytest.mark.skipif(
    os.name == "nt" or os.geteuid() == 0, reason="needs POSIX, and not root"
)
@pytest.mark.parametrize("item", ["agents/rule.md", "agents/rule/agent.md"])
@pytest.mark.parametrize("mode", RUNS)
def test_a_file_that_an_import_cannot_write_over_stops_the_run(
    workspace: dict[str, Path],
    capsys: pytest.CaptureFixture[str],
    item: str,
    mode: str,
) -> None:
    agents = _newer_edit(workspace, item)
    old = workspace["dotfiles"] / item
    old.chmod(0o444)
    with pytest.raises(SystemExit) as stopped:
        RUNS[mode](workspace["dotfiles"], agents=agents)
    assert stopped.value.code == 1
    assert f"⛔ {old}: a file that cannot be written" in capsys.readouterr().out
    assert old.read_text(encoding="utf-8") == "old\n"


@requires_symlinks
@pytest.mark.parametrize("link", ["agents", "agents/kit", "agents/kit/more.md"])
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
    agents = [AgentTarget(home, name="A", key="a", is_import_source=True)]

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
