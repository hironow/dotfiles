"""Unit tests for import-only mode.

Tests that:
1. import_only_mode runs Phase 1 (target -> dotfiles) and skips Phase 2-3.
2. The is_import_source filter is dropped when running import-only:
   ALL selected agents become import candidates.
3. In a sync, a home's copy replaces the one in dotfiles only when it is newer.
4. Nothing behind a symlink is imported, unless the item itself is the link.
"""

import contextlib
import os
import sys
from pathlib import Path

import pytest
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


@requires_symlinks
@pytest.mark.parametrize("mode", ["sync", "preview", "import", "import preview"])
@pytest.mark.parametrize(
    "link",
    [
        "agents",
        "agents/kit/more",
        "agents/kit/more.md",
        "agents/new/more",
        "agents/new/deep/more.md",
    ],
)
def test_nothing_behind_a_symlink_is_imported(
    workspace: dict[str, Path],
    tmp_path: Path,
    capsys: pytest.CaptureFixture[str],
    link: str,
    mode: str,
) -> None:
    # given: a newer private file behind a link; dotfiles has the folder agents/kit
    dotfiles, home, other = workspace.values()
    kit = dotfiles / "agents/kit/agent.md"
    kit.parent.mkdir(parents=True)
    kit.write_text("kit\n", encoding="utf-8")
    secret = tmp_path / "private/secret.md"
    secret.parent.mkdir()
    secret.write_text("secret\n", encoding="utf-8")
    os.utime(secret, (4_000_000_000, 4_000_000_000))
    (home / link).parent.mkdir(parents=True, exist_ok=True)
    leads_to = secret if link.endswith(".md") else secret.parent
    (home / link).symlink_to(leads_to, target_is_directory=leads_to.is_dir())
    agents = [
        AgentTarget(home, name="A", key="a", is_import_source=True),
        AgentTarget(other, name="B", key="b"),
    ]

    # when: the home with the link may stop the sync, after the import
    with contextlib.suppress(SystemExit):
        if mode == "sync":
            sync_mode(dotfiles, auto_yes=True, agents=agents)
        elif mode == "preview":
            preview_mode(dotfiles, agents=agents)
        else:
            import_only_mode(dotfiles, agents=agents, preview=mode != "import")
    out = capsys.readouterr().out

    # then: no other file has its text, and what stays out is named
    assert _copies_of(secret, tmp_path) == [secret]
    assert "secret.md" not in out and "[IMPORT]" not in out
    item = "/".join(link.split("/")[:2])
    assert [x for x in out.splitlines() if f" {item}" in x and "symlink" in x]


def _copies_of(file: Path, root: Path) -> list[Path]:
    text = file.read_text(encoding="utf-8")
    return [
        path
        for path in root.rglob("*")
        if path.is_file()
        and not path.is_symlink()
        and path.read_text(encoding="utf-8") == text
    ]


@requires_symlinks
@pytest.mark.parametrize("has_a_link", [False, True])
def test_an_item_that_is_a_symlink_is_imported_unless_it_has_one_in_it(
    workspace: dict[str, Path], tmp_path: Path, has_a_link: bool
) -> None:
    dotfiles, home, _ = workspace.values()
    kit = tmp_path / "elsewhere/kit"
    kit.mkdir(parents=True)
    (kit / "agent.md").write_text("kit\n", encoding="utf-8")
    if has_a_link:
        (kit / "more.md").symlink_to(dotfiles / "ROOT_AGENTS.md")
    (home / "agents").mkdir()
    (home / "agents/kit").symlink_to(kit, target_is_directory=True)
    import_only_mode(dotfiles, agents=[AgentTarget(home, name="A", key="a")])
    assert (dotfiles / "agents/kit/agent.md").exists() != has_a_link
