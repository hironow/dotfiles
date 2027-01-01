"""A sync leaves alone what a home's user put there (#886)."""

import json
import os
import shutil
import sys
from collections.abc import Callable
from dataclasses import replace
from functools import partial
from pathlib import Path

import pytest
from _committed import commit_all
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


@pytest.mark.parametrize(
    ("source", "folder"),
    [
        ("extra", "extra"),
        ("extra", "Extra"),
        ("α\u0345\u0301", "αΙ\u0301"),
    ],
)
def test_second_sync_keeps_the_parent_of_a_nested_guide(
    dotfiles: Path,
    gemini: sync.AgentTarget,
    run: Callable[..., str],
    source: str,
    folder: str,
) -> None:
    _write(dotfiles / f"ROOT_AGENTS_docs_agents_{source}_guide.md", "guide")
    run("--yes", "g")
    extra = gemini.directory / "docs/agents" / source
    held = extra.with_name(folder)
    if folder != extra.name:
        extra.rename(held)
    _write(held / "memo.md", "mine")

    run("--yes", "g")

    assert (extra / "guide.md").read_bytes() == b"guide"
    assert (held / "memo.md").read_bytes() == b"mine"


def test_a_retired_guide_is_removed_even_when_linked_to_a_current_guide(
    dotfiles: Path, gemini: sync.AgentTarget, run: Callable[..., str]
) -> None:
    _write(dotfiles / "ROOT_AGENTS_docs_agents_guide.md", "new")
    guides = gemini.directory / "docs/agents"
    old = guides / "old.md"
    old.hardlink_to(_write(guides / "Guide.md", "old"))

    run("--yes", "g")

    assert not old.exists()
    assert (guides / "guide.md").read_bytes() == b"new"


def test_a_guide_with_a_case_variant_keeps_no_retired_link_under_another_spelling(
    dotfiles: Path,
    gemini: sync.AgentTarget,
    run: Callable[..., str],
) -> None:
    _write(dotfiles / "ROOT_AGENTS_docs_agents_Aガ.md", "new")
    guides = gemini.directory / "docs/agents"
    current = _write(guides / "aガ.md", "old")
    retired = guides / "aカ\u3099.md"
    separate = not retired.exists()
    if separate:
        retired.hardlink_to(current)

    run("--yes", "g")

    assert (guides / "Aガ.md").read_bytes() == b"new"
    assert retired.exists() == (not separate)


def test_a_guide_changes_spelling_without_losing_its_parent_or_leaving_two_guides(
    dotfiles: Path, gemini: sync.AgentTarget, run: Callable[..., str]
) -> None:
    old = _write(dotfiles / "ROOT_AGENTS_docs_agents_カ\u3099_note.md", "old")
    run("--yes", "g")
    old.unlink()
    _write(dotfiles / "ROOT_AGENTS_docs_agents_ガ_note.md", "new")
    guides = gemini.directory / "docs/agents"
    current = guides / "ガ"
    memo = _write(current / "memo.md", "mine")

    run("--yes", "g")

    assert memo.read_bytes() == b"mine"
    assert (current / "note.md").read_bytes() == b"new"
    assert len(list(guides.glob("*/note.md"))) == 1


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


def test_history_outlives_the_checkout_manifest(
    dotfiles: Path,
    gemini: sync.AgentTarget,
    run: Callable[..., str],
    capsys: pytest.CaptureFixture[str],
) -> None:
    run("--yes", "g")
    name = "agents/reviewer.md"
    (dotfiles / sync.MANIFEST_FILE).unlink()
    (dotfiles / name).unlink()
    edit = _write(gemini.directory / name, "local")
    with pytest.raises(SystemExit, match="^1$"):
        run("--override", "g")
    assert name in capsys.readouterr().out
    assert edit.read_bytes() == b"local"


def test_history_names_stop_case_changes_after_checkout(
    dotfiles: Path,
    gemini: sync.AgentTarget,
    run: Callable[..., str],
) -> None:
    run("--yes", "g")
    (dotfiles / sync.MANIFEST_FILE).unlink()
    (dotfiles / "agents/reviewer.md").unlink()
    renamed = gemini.directory / "agents/Reviewer.md"
    (gemini.directory / "agents/reviewer.md").rename(renamed)
    renamed.write_bytes(b"my edits")
    with pytest.raises(SystemExit, match="^1$"):
        run("--override", "g")
    assert renamed.read_bytes() == b"my edits"


@pytest.mark.parametrize("already_removed", [False, True])
@pytest.mark.parametrize("version", ["reviewer\n", "changed"])
def test_a_reintroduced_file_is_distributed_again(
    dotfiles: Path,
    gemini: sync.AgentTarget,
    run: Callable[..., str],
    version: str,
    already_removed: bool,
) -> None:
    name = "agents/reviewer.md"
    run("--yes", "g")
    (dotfiles / name).unlink()
    if already_removed:
        (gemini.directory / name).unlink()
    run("--yes", "g")
    assert not (gemini.directory / name).exists()
    _write(dotfiles / name, version)
    run("--yes", "g")
    assert (gemini.directory / name).read_text(encoding="utf-8") == version


def test_a_merged_folder_keeps_the_repository_names_in_preflight(
    dotfiles: Path,
    gemini: sync.AgentTarget,
) -> None:
    one = replace(gemini, directory=dotfiles.parent / "one", is_import_source=True)
    _write(dotfiles / "agents/pack/Foo.md", "repo")
    _write(one.directory / "agents/pack/new.md", "new")
    kept = _write(gemini.directory / "agents/pack/foo.md", "mine")
    commit_all(dotfiles)
    with pytest.raises(SystemExit, match="^1$"):
        sync.sync_mode(dotfiles, True, [one, gemini], override=True)
    assert kept.read_bytes() == b"mine"
    assert not (dotfiles / "agents/pack/new.md").exists()


def test_distribution_uses_the_installed_version_of_an_import(
    dotfiles: Path,
    gemini: sync.AgentTarget,
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    source = replace(gemini, directory=dotfiles.parent / "one", is_import_source=True)
    agents = [source, gemini]
    sync.sync_mode(dotfiles, True, agents)
    commit_all(dotfiles)
    name = "agents/pack/agent.md"
    path = _write(source.directory / name, "imported")

    def confirm(prompt: str) -> bool:
        path.write_bytes(b"later edit")
        return True

    monkeypatch.setattr(sync, "_confirm", confirm)
    sync.sync_mode(dotfiles, False, agents)
    assert path.read_bytes() == b"later edit"
    assert (
        (dotfiles / name).read_bytes()
        == (gemini.directory / name).read_bytes()
        == b"imported"
    )


def test_sync_never_writes_an_unreadable_history(
    dotfiles: Path,
    gemini: sync.AgentTarget,
    run: Callable[..., str],
) -> None:
    name = r"agents/pack/a\b.md"
    _write(dotfiles / name, "contents")
    if os.name == "nt":
        run("--yes", "g")
        run("--yes", "g")
        assert (gemini.directory / name).read_bytes() == b"contents"
    else:
        with pytest.raises(SystemExit, match="^1$"):
            run("--yes", "g")
        assert not gemini.directory.exists()


@pytest.mark.parametrize("second", ["old", "edit", "other", None])
def test_plan_compares_two_importers_to_their_last_match(
    tmp_path: Path,
    second: str | None,
) -> None:
    one, two = tmp_path / "one", tmp_path / "two"
    versions = [
        sync._Copy(one, "old", "edit", True),
        sync._Copy(two, "old", second, True),
    ]
    name = "commands/review.md"
    for copies in (versions, versions[::-1]):
        plan = sync._Comparison(
            kept={one: set(), two: set()}, removed={one: set(), two: set()}
        )
        sync._compare_versions(plan, name, "old", copies, False)
        if second in ("other", None):
            assert plan.conflicts == {name} and not plan.imports
        else:
            assert not plan.conflicts and list(plan.imports) == [name]
            assert plan.imports[name] == one or second == "edit"


def test_override_merges_different_home_edits_in_one_folder(
    tmp_path: Path,
    dotfiles: Path,
    gemini: sync.AgentTarget,
    capsys: pytest.CaptureFixture[str],
) -> None:
    sources = [
        replace(gemini, directory=tmp_path / key, key=key, is_import_source=True)
        for key in ("a", "b")
    ]
    homes = [*sources, gemini]
    sync.sync_mode(dotfiles, True, homes)
    for key, agent in enumerate(sources):
        _write(agent.directory / f"agents/pack/{key}.md", f"new {key}")
    _write(dotfiles / "agents/pack/notes.md", "repo only")
    commit_all(dotfiles)
    (sources[0].directory / "agents/pack/agent.md").unlink()
    capsys.readouterr()
    sync.preview_mode(dotfiles, homes, override=True)
    preview = capsys.readouterr().out
    sync.sync_mode(dotfiles, True, homes, override=True)
    out = capsys.readouterr().out
    for root in [dotfiles, *[h.directory for h in homes]]:
        for key in (0, 1):
            assert (
                root / f"agents/pack/{key}.md"
            ).read_bytes() == f"new {key}".encode()
        assert (root / "agents/pack/notes.md").read_bytes() == b"repo only"
        assert (root / "agents/pack/agent.md").exists() == (
            root != sources[0].directory
        )
    assert "will be removed" not in preview + out


def test_only_retired_files_go_even_inside_a_removed_subfolder(
    dotfiles: Path,
    gemini: sync.AgentTarget,
    run: Callable[..., str],
) -> None:
    run("--yes", "g")
    shutil.rmtree(dotfiles / "agents/pack/shared")
    run("--yes", "g")
    assert not (gemini.directory / "agents/pack/shared/part.md").exists()


def test_a_conflict_does_not_advance_a_third_homes_history(
    tmp_path: Path,
    dotfiles: Path,
    gemini: sync.AgentTarget,
) -> None:
    other = replace(gemini, directory=tmp_path / "other", is_import_source=True)
    homes = [other, gemini]
    sync.sync_mode(dotfiles, True, homes)
    state = gemini.directory / ".sync-files.json"
    before = state.read_bytes()
    name = "agents/reviewer.md"
    for root in (dotfiles, gemini.directory):
        _write(root / name, "same")
    _write(other.directory / name, "conflict")
    with pytest.raises(SystemExit, match="^1$"):
        sync.sync_mode(dotfiles, True, homes)
    assert before == state.read_bytes()


@pytest.mark.parametrize("override", [False, True])
@pytest.mark.parametrize("conflict", ["initial", "both", "home gone", "repo gone"])
def test_conflicts_protect_just_the_file_across_all_homes(
    tmp_path: Path,
    dotfiles: Path,
    gemini: sync.AgentTarget,
    capsys: pytest.CaptureFixture[str],
    override: bool,
    conflict: str,
) -> None:
    source = replace(
        gemini, name="One", directory=tmp_path / "one", is_import_source=True
    )
    homes = [source, gemini]
    item = "agents/pack/agent.md"
    sibling = "agents/pack/shared/part.md"
    if conflict != "initial":
        sync.sync_mode(dotfiles, auto_yes=True, agents=homes)
    if conflict == "home gone":
        (source.directory / item).unlink()
    else:
        _write(source.directory / item, "mine")
    if conflict == "repo gone":
        (dotfiles / item).unlink()
    else:
        _write(dotfiles / item, "theirs")
    _write(dotfiles / sibling, "independent")
    commit_all(dotfiles)
    roots = [dotfiles, source.directory, gemini.directory]

    def versions():
        return [
            (root / item).read_bytes() if (root / item).exists() else None
            for root in roots
        ]

    before = versions()
    original = _files(tmp_path / "one")
    capsys.readouterr()
    for preview in (True, False, False):
        with pytest.raises(SystemExit, match="^1$"):
            if preview:
                sync.preview_mode(dotfiles, homes, override=override)
            else:
                sync.sync_mode(dotfiles, True, homes, override=override)
        assert any(
            item in line and "conflict" in line.lower()
            for line in capsys.readouterr().out.splitlines()
        )
        assert versions() == before
        if preview:
            assert _files(tmp_path / "one") == original
        else:
            assert all(
                (root / sibling).read_bytes() == b"independent" for root in roots
            )


@pytest.mark.parametrize("override", [False, True])
def test_each_home_keeps_its_edits_and_deletions_across_checkouts(
    tmp_path: Path,
    dotfiles: Path,
    gemini: sync.AgentTarget,
    capsys: pytest.CaptureFixture[str],
    override: bool,
) -> None:
    source = replace(gemini, directory=tmp_path / "one", is_import_source=True)
    homes = [source, gemini]
    item = "agents/pack/agent.md"
    local = "commands/mine.md"
    gone = "agents/reviewer.md"
    _write(dotfiles / local, "base")
    sync.sync_mode(dotfiles, auto_yes=True, agents=homes)
    commit_all(dotfiles)
    _write(source.directory / item, "import")
    _write(gemini.directory / local, "personal")
    (gemini.directory / gone).unlink()
    os.utime(dotfiles / item, (4_000_000_000, 4_000_000_000))
    capsys.readouterr()

    for preview in (True, False, False):
        if preview:
            sync.preview_mode(dotfiles, homes, override=override)
        else:
            sync.sync_mode(dotfiles, True, homes, override=override)
        out = capsys.readouterr().out
        for name in (local, gone):
            assert any(name in line and "kept" in line for line in out.splitlines())
        assert (gemini.directory / local).read_bytes() == b"personal"
        assert not (gemini.directory / gone).exists()
        assert (dotfiles / local).read_bytes() == b"base"
        expected = b"pack" if preview else b"import"
        assert (dotfiles / item).read_bytes().strip() == expected
        assert (gemini.directory / item).read_bytes().strip() == expected


@pytest.mark.parametrize("history", [False, True])
def test_preview_and_run_name_personal_files_in_a_retired_folder(
    dotfiles: Path,
    gemini: sync.AgentTarget,
    run: Callable[..., str],
    history: bool,
) -> None:
    run("--yes", "g")
    pack = gemini.directory / "agents/pack"
    if not history:
        (gemini.directory / ".sync-files.json").unlink(missing_ok=True)
    _write(pack / "extra/draft.md", "personal")
    shutil.rmtree(dotfiles / "agents/pack")
    before = _files(gemini.directory)
    preview = run("--preview", "--override", "g")
    assert _files(gemini.directory) == before
    out = run("--override", "g")
    assert not pack.exists()
    for message in (preview, out):
        assert "agents/pack/extra/draft.md" in message
        for name in ("agent.md", "shared/part.md"):
            assert (f"agents/pack/{name}" in message) == (not history)


@pytest.mark.parametrize(
    "value", ["{", "[]", '{"agents/a":"bad"}', '{"agents/../x":"' + "0" * 64 + '"}']
)
def test_an_unreadable_history_stops_before_changing_any_home(
    dotfiles: Path,
    gemini: sync.AgentTarget,
    tmp_path: Path,
    capsys: pytest.CaptureFixture[str],
    value: str,
) -> None:
    first = replace(gemini, directory=tmp_path / "first")
    path = _write(gemini.directory / ".sync-files.json", value)
    with pytest.raises(SystemExit, match="^1$"):
        sync.sync_mode(dotfiles, True, [first, gemini])
    assert str(path) in capsys.readouterr().out
    assert not first.directory.exists()
    assert path.read_text(encoding="utf-8") == value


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
@pytest.mark.parametrize(
    "item", ["GEMINI.md", "agents/reviewer.md", "agents/pack/agent.md"]
)
def test_a_read_only_copy_is_replaced(
    dotfiles: Path, gemini: sync.AgentTarget, run: Callable[..., str], item: str
) -> None:
    source = dotfiles / item.replace("GEMINI", "ROOT_AGENTS")
    copy = gemini.directory / item
    run("--yes", "g")
    copy.chmod(0o444)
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
    commit_all(dotfiles)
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
    with pytest.raises(SystemExit, match="^1$"):
        sync.preview_mode(dotfiles, homes, override=override)
    announced = _announced(capsys.readouterr().out)
    with pytest.raises(SystemExit, match="^1$"):
        sync.sync_mode(dotfiles, auto_yes=True, agents=homes, override=override)

    # then
    assert announced == _happened(before, items())
    assert (("Gemini", "agents/mine.md") in announced) == override
    assert not (dotfiles / "agents/new.md").exists()
    assert (gemini.directory / "agents/new.md").read_text(
        encoding="utf-8"
    ) == "another new\n"
    assert (dotfiles / "agents/reviewer.md").read_text(encoding="utf-8") == "newer\n"


@pytest.mark.parametrize("item", ["new.md", "new/agent.md"])
@pytest.mark.parametrize("newest", ["One", "Two", "neither"])
@pytest.mark.parametrize("import_only", [False, True], ids=["sync", "import only"])
def test_preview_and_import_reject_the_same_conflicting_copies(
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
    for preview in (True, False):
        with pytest.raises(SystemExit, match="^1$"):
            if import_only:
                sync.import_only_mode(dotfiles, homes, preview=preview)
            elif preview:
                sync.preview_mode(dotfiles, homes)
            else:
                sync.sync_mode(dotfiles, auto_yes=True, agents=homes)
        assert brought() == ["⚠️"]
        assert not (dotfiles / "agents" / item).exists()
        for home in homes:
            assert _files(home.directory / "agents")[item] == f"{home.name}\n"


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


def _snapshot(root: Path) -> dict[str, str]:
    """All that is below a folder, but for a repository's own files: a file's
    text, where a link leads, or the kind."""

    def held(path: Path) -> str:
        if path.is_symlink():
            return f"-> {path.readlink()}"
        if path.is_file():
            readable = os.access(path, os.R_OK)
            return path.read_text(encoding="utf-8") if readable else "unreadable"
        return "folder" if path.is_dir() else "special"

    paths = [path for path in sorted(root.rglob("*")) if ".git" not in path.parts]
    return {str(path): held(path) for path in paths}


def _spoil(place: Path, how: str, away: Path, patch: pytest.MonkeyPatch) -> str:
    """Put something that is not plain at a place; returns how sync calls it."""
    if not os.path.lexists(place):
        _write(place if place.suffix else place / "mine.md", "mine\n")
    if how == "junction":  # no real one: what a Windows machine would answer
        patch.setattr(Path, "is_junction", lambda path: path == place)
        return "a junction"
    if how == "no permission":
        place.chmod(0)
        return "a file that cannot be read" if place.suffix else "a folder that cannot"
    was_folder = place.is_dir()
    place.rename(away)
    if how == "fifo":
        # For the type checker: posix_user keeps these cases off Windows.
        assert sys.platform != "win32"
        os.mkfifo(place)
        return "a special file"
    if how == "other kind":
        _write(place if was_folder else place / place.name, "mine\n")
        kinds = ("a file", "a folder")
        return f"{kinds[not was_folder]} where sync needs {kinds[was_folder]}"
    leads_to = away if how == "symlink" else away.with_name("nowhere")
    place.symlink_to(leads_to, target_is_directory=was_folder)
    return "a symlink"


# What sync compares, looks through and writes; what it deletes, or finds beside
GIVEN = ["GEMINI.md", "agents", "agents/reviewer.md", "agents/pack"]
GIVEN += ["agents/pack/agent.md", "agents/pack/shared", "commands", "docs"]
GIVEN += ["docs/agents", "docs/agents/guide.md"]
OTHERS = ["agents/pack/own.md", "agents/retired.md", "docs/agents/retired.md"]
IMPORTED = ["agents/new.md", "agents/new/more.md", "agents/pack/agent.md"]
SOURCES = ["ROOT_AGENTS.md", "ROOT_CLAUDE.md", "ROOT_AGENTS_docs_agents_guide.md"]
SOURCES += ["agents", "agents/reviewer.md", "agents/pack/agent.md"]
SOURCES += ["agents/pack/shared", "agents/linked.md", sync.MANIFEST_FILE]
posix_user = pytest.mark.skipif(
    os.name == "nt" or os.geteuid() == 0, reason="needs POSIX, and not root"
)
CASES = [
    *[
        pytest.param(home, place, "symlink", marks=requires_symlinks)
        for home, places in (
            ("Two", GIVEN + OTHERS),
            ("One", IMPORTED),
            ("dotfiles", SOURCES),
        )
        for place in places
    ],
    *[("Two", place, "other kind") for place in GIVEN],
    *[("Two", place, "junction") for place in ("agents", "agents/pack/shared")],
    *[("One", place, "junction") for place in ("agents", "agents/new")],
    ("dotfiles", "agents", "other kind"),
    ("dotfiles", "agents/pack/shared", "junction"),
    pytest.param("dotfiles", "agents/pack/agent.md", "fifo", marks=posix_user),
    pytest.param("dotfiles", "agents/pack/shared", "no permission", marks=posix_user),
    *[
        pytest.param("Two", place, how, marks=posix_user)
        for place in ("agents", "agents/reviewer.md")
        for how in ("dangling symlink", "fifo", "no permission")
    ],
]


def _three_homes(dotfiles: Path, gemini: sync.AgentTarget) -> list[sync.AgentTarget]:
    """Three synced homes, with something to import, to write, and to delete."""
    folder = dotfiles.parent
    homes = [
        replace(gemini, directory=folder / name, name=name)
        for name in ("One", "Two", "Three")
    ]
    homes[0].is_import_source = True
    _write(dotfiles / "agents/alone.md", "alone\n")
    _write(dotfiles / "agents/retired.md", "retired\n")
    _write(dotfiles / "ROOT_AGENTS_docs_agents_retired.md", "retired\n")
    sync.sync_mode(dotfiles, auto_yes=True, agents=homes)
    (dotfiles / "agents/retired.md").unlink()
    (dotfiles / "ROOT_AGENTS_docs_agents_retired.md").unlink()
    for source in ("ROOT_AGENTS.md", "agents/reviewer.md"):
        _write(dotfiles / source, "newer\n")
    _write(folder / "One/agents/brought.md", "brought\n")
    for item in ("agents/alone.md", "agents/pack/shared/part.md"):
        edit = _write(folder / "One" / item, "edit\n")
        os.utime(edit, (4_000_000_000, 4_000_000_000))
    return homes


@pytest.mark.parametrize(("home", "place", "how"), CASES)
def test_one_place_that_is_not_plain_stops_the_run_before_any_change(
    tmp_path: Path,
    dotfiles: Path,
    gemini: sync.AgentTarget,
    monkeypatch: pytest.MonkeyPatch,
    capsys: pytest.CaptureFixture[str],
    home: str,
    place: str,
    how: str,
) -> None:
    # given: homes with much to do, and one place in one of them
    homes = _three_homes(dotfiles, gemini)
    bad = tmp_path / home / place
    reason = _spoil(bad, how, tmp_path / "away", monkeypatch)
    before = _snapshot(tmp_path)
    capsys.readouterr()

    # when
    said = []
    try:
        for run in (sync.preview_mode, partial(sync.sync_mode, auto_yes=True)):
            for override in (False, True):
                with pytest.raises(SystemExit) as stopped:
                    run(dotfiles, agents=homes, override=override)
                assert stopped.value.code == 1
                said.append(capsys.readouterr().out)
        after = _snapshot(tmp_path)
    finally:
        if how == "no permission":
            bad.chmod(0o700)  # so that pytest can delete it

    # then: every run names it, and says the same; nothing has changed anywhere
    assert after == before and said == [said[0]] * 4
    [line] = [line for line in said[0].splitlines() if "⛔" in line]
    assert f"{bad}: {reason}" in line


@requires_symlinks
@pytest.mark.parametrize(
    ("step", "place"),
    [
        *[("_apply_import", f"{at}/agents/pack") for at in ("dotfiles", "One")],
        *[
            ("_print_plan", place)
            for place in (
                "Two/GEMINI.md",
                "Two/agents",
                "Two/agents/reviewer.md",
                "Two/agents/pack/shared",
                "Two/agents/retired.md",
                "Two/docs/agents/retired.md",
                f"dotfiles/{sync.MANIFEST_FILE}",
            )
        ],
    ],
)
def test_a_place_that_changes_after_the_check_stops_the_run_before_it(
    tmp_path: Path,
    dotfiles: Path,
    gemini: sync.AgentTarget,
    monkeypatch: pytest.MonkeyPatch,
    capsys: pytest.CaptureFixture[str],
    step: str,
    place: str,
) -> None:
    # given: a step after the check, before which a link takes a place
    homes = _three_homes(dotfiles, gemini)
    commit_all(dotfiles)
    away, go_on, held = tmp_path / "away", getattr(sync, step), []

    def change_first(*args, **options):
        if not held:
            _spoil(tmp_path / place, "symlink", away, monkeypatch)
            held.append((_snapshot(away), away.is_dir() or away.read_bytes()))
        return go_on(*args, **options)

    monkeypatch.setattr(sync, step, change_first)

    # when
    with pytest.raises(SystemExit) as stopped:
        sync.sync_mode(dotfiles, auto_yes=True, agents=homes)

    # then: it names the place, and what the link leads to is as it was
    assert stopped.value.code == 1
    assert f"⛔ {tmp_path / place}: a symlink" in capsys.readouterr().out
    assert held == [(_snapshot(away), away.is_dir() or away.read_bytes())]


@pytest.mark.parametrize(
    "place",
    [
        "dotfiles/agents/alone.md",
        f"dotfiles/{sync.MANIFEST_FILE}",
        "Two/GEMINI.md",
        "Two/agents/reviewer.md",
        "Two/agents/pack/shared/part.md",
    ],
)
def test_a_write_that_fails_half_way_leaves_the_old_file_and_no_scrap(
    tmp_path: Path,
    dotfiles: Path,
    gemini: sync.AgentTarget,
    monkeypatch: pytest.MonkeyPatch,
    capsys: pytest.CaptureFixture[str],
    place: str,
) -> None:
    # given: a disk that is full while sync writes this place
    homes = _three_homes(dotfiles, gemini)
    commit_all(dotfiles)
    target = tmp_path / place
    old = target.read_text(encoding="utf-8")
    copy2, write_text = shutil.copy2, Path.write_text

    def fail_half_way(path: Path) -> None:
        write_text(path, "half", encoding="utf-8")
        raise OSError("no space left")

    def copy(source: Path, to: Path) -> object:
        full = Path(source).name == target.name and Path(to).parent == target.parent
        return fail_half_way(Path(to)) if full else copy2(source, to)

    def write(path: Path, text: str, encoding: str) -> object:
        full = path.parent == target.parent
        return (
            fail_half_way(path) if full else write_text(path, text, encoding=encoding)
        )

    monkeypatch.setattr(shutil, "copy2", copy)
    monkeypatch.setattr(Path, "write_text", write)

    # when
    with pytest.raises(SystemExit) as stopped:
        sync.sync_mode(dotfiles, auto_yes=True, agents=homes)

    # then
    assert stopped.value.code == 1 and "no space left" in capsys.readouterr().out
    assert target.read_text(encoding="utf-8") == old
    texts = _snapshot(target.parent).values()
    assert "half" not in texts and "" not in texts


def _killed_while_writing(target: Path, patch: pytest.MonkeyPatch) -> str:
    """The name of what a run leaves beside a file when it is killed there. It is
    the newest file of all."""

    def half(source: Path, beside: Path) -> None:
        os.utime(_write(beside, "half\n"), (4_100_000_000, 4_100_000_000))
        raise KeyboardInterrupt

    before = set(target.parent.iterdir())
    with patch.context() as killed:
        killed.setattr(shutil, "copy2", half)
        killed.setattr(Path, "unlink", lambda *args, **options: None)
        with pytest.raises(KeyboardInterrupt):
            sync._sync_file(target, target)
    [left] = set(target.parent.iterdir()) - before
    return left.name


@pytest.mark.parametrize("item", ["agents/pack/agent.md", "agents/pack/shared/part.md"])
def test_what_a_killed_run_left_does_not_make_an_old_copy_win(
    tmp_path: Path,
    dotfiles: Path,
    gemini: sync.AgentTarget,
    monkeypatch: pytest.MonkeyPatch,
    capsys: pytest.CaptureFixture[str],
    item: str,
) -> None:
    # given: a newer version in dotfiles, and a run that was killed while it
    # wrote into the folder of a home that is an import source
    homes = [replace(gemini, directory=tmp_path / name) for name in ("One", "Two")]
    homes[0].is_import_source = True
    sync.sync_mode(dotfiles, auto_yes=True, agents=homes)
    os.utime(_write(dotfiles / item, "newer\n"), (4_000_000_000, 4_000_000_000))
    commit_all(dotfiles)
    left = _killed_while_writing(tmp_path / "One" / item, monkeypatch)
    pack = _files(dotfiles / "agents/pack")
    capsys.readouterr()

    # when
    sync.preview_mode(dotfiles, agents=homes)
    preview = capsys.readouterr().out
    sync.sync_mode(dotfiles, auto_yes=True, agents=homes)
    out = capsys.readouterr().out

    # then: dotfiles wins in both homes, and preview and run agree
    assert (
        _files(dotfiles / "agents/pack") == pack == _files(tmp_path / "Two/agents/pack")
    )
    assert (tmp_path / "One" / item).read_text(encoding="utf-8") == "newer\n"
    assert (
        "[IMPORT]" not in preview and "Imported" not in out and "Updated (" not in out
    )
    assert left not in preview + out


@pytest.mark.parametrize("import_only", [False, True], ids=["sync", "import only"])
def test_what_a_killed_run_left_is_not_imported(
    tmp_path: Path,
    dotfiles: Path,
    gemini: sync.AgentTarget,
    monkeypatch: pytest.MonkeyPatch,
    capsys: pytest.CaptureFixture[str],
    import_only: bool,
) -> None:
    # given: two homes with the same edit and different timestamps,
    # with a file of the user's whose name is like the one of a leftover
    commit_all(dotfiles)
    homes = [
        replace(gemini, directory=tmp_path / name, is_import_source=True)
        for name in ("One", "Two")
    ]
    sync.sync_mode(dotfiles, auto_yes=True, agents=homes)
    capsys.readouterr()
    lefts = set()
    for number, home in enumerate(homes):
        pack, changed_at = home.directory / "agents/pack", 4_000_000_000 + number
        for name in ("agent.md", "shared/part.md", ".sync-notes"):
            os.utime(_write(pack / name, "1\n"), (changed_at, changed_at))
    # and: leftovers in both, in dotfiles, and in a folder that the newest lacks
    _write(tmp_path / "One/agents/pack/only/one.md", "one\n")
    for place in ("One/agents/pack/only/one.md", "One/agents/pack/agent.md"):
        lefts.add(_killed_while_writing(tmp_path / place, monkeypatch))
    for place in ("Two/agents/pack/shared/part.md", "dotfiles/agents/pack/agent.md"):
        lefts.add(_killed_while_writing(tmp_path / place, monkeypatch))
    capsys.readouterr()

    # when
    if import_only:
        sync.import_only_mode(dotfiles, homes, preview=True)
        sync.import_only_mode(dotfiles, homes)
    else:
        sync.preview_mode(dotfiles, homes)
        sync.sync_mode(dotfiles, auto_yes=True, agents=homes)

    # then: dotfiles has what the user wrote, and no more; nothing names the rest
    names = ("agent.md", "shared/part.md", ".sync-notes")
    assert _files(dotfiles / "agents/pack") == dict.fromkeys(names, "1\n") | {
        "only/one.md": "one\n"
    }
    out = capsys.readouterr().out
    assert len(lefts) == 4 and not [left for left in lefts if left in out]
    assert "[DELETE from dotfiles" not in out


def test_what_a_killed_run_left_is_neither_copied_nor_named(
    dotfiles: Path,
    gemini: sync.AgentTarget,
    run: Callable[..., str],
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    # given: a synced home that is an import source, and a leftover in the same
    # folder of both sides
    gemini.is_import_source = True
    run("--yes", "g")
    pack = _files(gemini.directory / "agents/pack")
    lefts = {
        _killed_while_writing(folder / "agents/pack/agent.md", monkeypatch)
        for folder in (dotfiles, gemini.directory)
    }
    for modes in (["--orphans"], ["--preview", "--override"], ["--override"]):
        out = run(*modes, "g")
        assert not [left for left in lefts if left in out]
        assert "conflict" not in out.lower()
        assert "--orphans" in modes or "already in sync" in out
    _write(dotfiles / "agents/pack/agent.md", "newer\n")
    run("--yes", "g")
    after = _files(gemini.directory / "agents/pack")
    kept = {name: text for name, text in after.items() if name not in lefts}
    assert kept == pack | {"agent.md": "newer\n"} and len(after) <= len(pack) + 1


@pytest.mark.parametrize(
    "name",
    ["../memo.md", "..", ".", "", ".hidden", "pack/agent.md", "/memo.md"]
    + ["C:memo.md", "pack\\agent.md"],
)
def test_a_manifest_name_that_is_no_plain_child_name_stops_every_run(
    tmp_path: Path,
    dotfiles: Path,
    gemini: sync.AgentTarget,
    capsys: pytest.CaptureFixture[str],
    name: str,
) -> None:
    sync.sync_mode(dotfiles, auto_yes=True, agents=[gemini])
    _write(gemini.directory / "memo.md", "mine\n")
    _write(gemini.directory / "agents/.hidden", "mine\n")
    manifest = dotfiles / sync.MANIFEST_FILE
    items = {"agents": ["reviewer.md", name], "commands": []}
    _write(manifest, json.dumps({"version": 1, "items": items}))
    _write(dotfiles / "agents/reviewer.md", "newer\n")
    before = _snapshot(tmp_path)
    capsys.readouterr()
    for run in (
        sync.preview_mode,
        partial(sync.sync_mode, auto_yes=True),
        sync.import_only_mode,
        sync.orphans_mode,
    ):
        with pytest.raises(SystemExit) as stopped:
            run(dotfiles, agents=[gemini])
        assert stopped.value.code == 1
        [line] = [x for x in capsys.readouterr().out.splitlines() if "⛔" in x]
        assert str(manifest) in line and repr(name) in line
    assert _snapshot(tmp_path) == before


@pytest.mark.parametrize("name", [".._memo.md", "_memo.md", "agents__memo.md", ""])
def test_an_instruction_file_whose_name_leads_out_of_a_home_stops_every_run(
    tmp_path: Path,
    dotfiles: Path,
    gemini: sync.AgentTarget,
    capsys: pytest.CaptureFixture[str],
    name: str,
) -> None:
    source = _write(dotfiles / f"ROOT_AGENTS_{name}", "newer\n")
    _write(gemini.directory.parent / "memo.md", "mine\n")
    before = _snapshot(tmp_path)
    for run in (
        sync.preview_mode,
        partial(sync.sync_mode, auto_yes=True),
        sync.import_only_mode,
        sync.orphans_mode,
    ):
        with pytest.raises(SystemExit) as stopped:
            run(dotfiles, agents=[gemini])
        assert stopped.value.code == 1
        [line] = [x for x in capsys.readouterr().out.splitlines() if "⛔" in x]
        assert f"⛔ {source}: its name leads to " in line
    assert _snapshot(tmp_path) == before


@posix_user
@pytest.mark.parametrize("no_manifest", [False, True])
def test_a_manifest_that_cannot_be_written_stops_the_run(
    dotfiles: Path,
    gemini: sync.AgentTarget,
    capsys: pytest.CaptureFixture[str],
    no_manifest: bool,
) -> None:
    place = dotfiles if no_manifest else _write(dotfiles / sync.MANIFEST_FILE, "{}")
    place.chmod(0o555 if no_manifest else 0o444)
    try:
        for run in (sync.preview_mode, partial(sync.sync_mode, auto_yes=True)):
            with pytest.raises(SystemExit) as stopped:
                run(dotfiles, agents=[gemini])
            assert stopped.value.code == 1
            assert f"⛔ {place}: " in capsys.readouterr().out
    finally:
        place.chmod(0o755)  # so that pytest can delete it
    assert not gemini.directory.exists()


@pytest.mark.parametrize(
    "mode",
    [partial(sync.sync_mode, auto_yes=True), sync.preview_mode, sync.import_only_mode],
)
@pytest.mark.parametrize("folder", ["agents", "commands/team"])
def test_case_clash_stops_before_either_home_is_imported(
    dotfiles: Path,
    gemini: sync.AgentTarget,
    capsys: pytest.CaptureFixture[str],
    mode: Callable,
    folder: str,
) -> None:
    homes = [
        replace(gemini, directory=dotfiles.parent / name, is_import_source=True)
        for name in ("One", "Two")
    ]
    first = _write(homes[0].directory / f"{folder}/Foo.md", "first")
    second = _write(homes[1].directory / f"{folder}/foo.md", "second")
    before = _snapshot(dotfiles.parent)

    with pytest.raises(SystemExit) as stopped:
        mode(dotfiles, agents=homes)

    assert stopped.value.code == 1
    out = capsys.readouterr().out
    assert str(first) in out and str(second) in out
    assert _snapshot(dotfiles.parent) == before


@pytest.mark.parametrize("mode", ["--yes", "--preview", "--override"])
def test_a_retired_name_in_another_case_stops_before_sync(
    dotfiles: Path,
    lived_in: dict[str, Path],
    run: Callable[..., str],
    capsys: pytest.CaptureFixture[str],
    mode: str,
) -> None:
    retired = lived_in["agent"]
    retired.unlink()
    held = _write(retired.with_name("Retired.md"), "mine")
    before = _snapshot(dotfiles.parent)

    with pytest.raises(SystemExit) as stopped:
        run(mode, "g")

    assert stopped.value.code == 1
    out = capsys.readouterr().out
    assert str(held) in out and "agents/retired.md" in out
    assert _snapshot(dotfiles.parent) == before


@pytest.mark.parametrize("mode", ["--yes", "--preview", "--override"])
@pytest.mark.parametrize(
    ("retired", "local"),
    [("ガ.md", "カ\u3099.md"), ("α\u0345\u0301.md", "αΙ\u0301.md")],
)
def test_a_retired_name_in_another_unicode_form_stops_before_sync(
    dotfiles: Path,
    gemini: sync.AgentTarget,
    run: Callable[..., str],
    capsys: pytest.CaptureFixture[str],
    mode: str,
    retired: str,
    local: str,
) -> None:
    manifest = {"version": 1, "items": {"agents": [retired]}}
    _write(dotfiles / sync.MANIFEST_FILE, json.dumps(manifest))
    held = _write(gemini.directory / "agents" / local, "mine")
    before = _snapshot(dotfiles.parent)

    with pytest.raises(SystemExit) as stopped:
        run(mode, "g")

    assert stopped.value.code == 1
    out = capsys.readouterr().out
    assert str(held) in out and f"agents/{retired}" in out
    assert _snapshot(dotfiles.parent) == before


def test_two_sources_for_one_command_stop_before_import(
    dotfiles: Path, gemini: sync.AgentTarget, capsys: pytest.CaptureFixture[str]
) -> None:
    legacy = _write(dotfiles / "ROOT_AGENTS_commands_strict.md", "old")
    command = _write(gemini.directory / "commands/strict.md", "new")
    gemini.is_import_source = True
    before = _snapshot(dotfiles.parent)

    with pytest.raises(SystemExit) as stopped:
        sync.sync_mode(dotfiles, auto_yes=True, agents=[gemini])

    assert stopped.value.code == 1
    out = capsys.readouterr().out
    assert str(legacy) in out and str(command) in out
    assert _snapshot(dotfiles.parent) == before


@pytest.mark.parametrize(
    ("marker", "other"),
    [
        ("ROOT_AGENTS_GEMINI.md", "ROOT_AGENTS.md"),
        ("ROOT_AGENTS_commands_team_strict.md", "commands/team/strict.md"),
    ],
)
def test_stop_at_two_distributions_including_the_base_or_an_imported_folder(
    dotfiles: Path,
    gemini: sync.AgentTarget,
    capsys: pytest.CaptureFixture[str],
    marker: str,
    other: str,
) -> None:
    source = _write(dotfiles / marker, "old")
    second = dotfiles / other
    if other.startswith("commands/"):
        gemini.is_import_source = True
        second = _write(gemini.directory / other, "new")
    before = _snapshot(dotfiles.parent)

    with pytest.raises(SystemExit):
        sync.sync_mode(dotfiles, agents=[gemini], auto_yes=True)

    out = capsys.readouterr().out
    assert str(source) in out and str(second) in out
    assert _snapshot(dotfiles.parent) == before


def test_case_clash_with_a_destination_stops_before_override(
    dotfiles: Path, gemini: sync.AgentTarget, capsys: pytest.CaptureFixture[str]
) -> None:
    home = replace(gemini, directory=dotfiles.parent / "import", is_import_source=True)
    incoming = _write(home.directory / "agents/Foo.md", "new")
    held = _write(gemini.directory / "agents/foo.md", "mine")
    before = _snapshot(dotfiles.parent)

    with pytest.raises(SystemExit):
        sync.sync_mode(dotfiles, agents=[home, gemini], override=True, auto_yes=True)

    out = capsys.readouterr().out
    assert str(incoming) in out and str(held) in out
    assert _snapshot(dotfiles.parent) == before


def test_a_guide_does_not_clash_with_an_unrelated_repository_file(
    dotfiles: Path, run: Callable[..., str], gemini: sync.AgentTarget
) -> None:
    _write(dotfiles / "docs/agents/guide.md", "repository only")
    run("--yes", "g")
    assert (gemini.directory / "docs/agents/guide.md").is_file()


def test_homes_that_clash_only_after_the_import_stop_the_run_before_it(
    tmp_path: Path,
    dotfiles: Path,
    gemini: sync.AgentTarget,
    capsys: pytest.CaptureFixture[str],
) -> None:
    # given: one home brings a folder, in an item that is newer than the one in
    # dotfiles, and another home has a file with its name
    commit_all(dotfiles)
    part = _write(tmp_path / "One/agents/pack/extra/part.md", "part\n")
    os.utime(part, (4_000_000_000, 4_000_000_000))
    clash = _write(tmp_path / "Two/agents/pack/extra", "mine\n")
    homes = [replace(gemini, directory=tmp_path / name) for name in ("One", "Two")]
    homes[0].is_import_source = True
    before = _snapshot(tmp_path)
    for run in (sync.preview_mode, partial(sync.sync_mode, auto_yes=True)):
        with pytest.raises(SystemExit) as stopped:
            run(dotfiles, agents=homes)
        assert stopped.value.code == 1
        out = capsys.readouterr().out
        assert f"⛔ {clash}: a file where sync needs a folder" in out
    assert _snapshot(tmp_path) == before


@requires_symlinks
def test_every_place_that_is_not_plain_is_named_at_once(
    tmp_path: Path,
    dotfiles: Path,
    gemini: sync.AgentTarget,
    capsys: pytest.CaptureFixture[str],
) -> None:
    homes = [replace(gemini, directory=tmp_path / name) for name in ("One", "Two")]
    links = [tmp_path / "One/GEMINI.md", tmp_path / "Two/agents/pack/agent.md"]
    links += [tmp_path / "Two/docs", tmp_path / "Two/agents/pack/shared/own.md"]
    for link in links:
        link.parent.mkdir(parents=True, exist_ok=True)
        link.symlink_to(tmp_path / "away")
    with pytest.raises(SystemExit):
        sync.sync_mode(dotfiles, auto_yes=True, agents=homes)
    out = capsys.readouterr().out
    assert [f"{link}: a symlink" in out for link in links] == [True] * 4


@requires_symlinks
def test_a_link_of_the_homes_own_stops_only_a_run_that_would_delete_it(
    tmp_path: Path, dotfiles: Path, gemini: sync.AgentTarget
) -> None:
    link = gemini.directory / "agents/mine"
    link.parent.mkdir(parents=True)
    link.symlink_to(tmp_path / "away")
    sync.preview_mode(dotfiles, agents=[gemini])
    sync.sync_mode(dotfiles, auto_yes=True, agents=[gemini])
    assert link.is_symlink() and (gemini.directory / "agents/reviewer.md").exists()
    for run in (
        partial(sync.sync_mode, auto_yes=True, override=True),
        partial(sync.preview_mode, override=True),
        sync.orphans_mode,  # lists what an override would delete
    ):
        with pytest.raises(SystemExit):
            run(dotfiles, agents=[gemini])
    assert link.is_symlink()


@requires_symlinks
@pytest.mark.parametrize("how", ["dangling symlink", "other kind"])
def test_a_home_that_is_no_folder_stops_the_run(
    tmp_path: Path,
    dotfiles: Path,
    gemini: sync.AgentTarget,
    monkeypatch: pytest.MonkeyPatch,
    how: str,
) -> None:
    other = replace(gemini, directory=tmp_path / "other")
    gemini.directory.mkdir()
    _spoil(gemini.directory, how, tmp_path / "away", monkeypatch)
    with pytest.raises(SystemExit):
        sync.sync_mode(dotfiles, auto_yes=True, agents=[other, gemini])
    assert not other.directory.exists()


def test_every_file_of_a_home_that_is_written_over_is_named_by_preview_and_run(
    gemini: sync.AgentTarget, run: Callable[..., str]
) -> None:
    # given: edits of the home's own, and agents/pack/agent.md without one
    run("--yes", "g")
    before = _files(gemini.directory)
    edited = {"GEMINI.md", "agents/reviewer.md", "docs/agents/guide.md"}
    edited |= {"agents/pack/shared/part.md"}
    for name in edited:
        _write(gemini.directory / name, "edit\n")

    # when
    outputs = run("--preview", "g"), run("--yes", "g")

    # then
    for out in outputs:
        lines = [line.split() for line in out.splitlines()]
        named = {x[2] for x in lines if x[-1:] in (["[CHANGED]"], ["[OVERWRITTEN]"])}
        protected = {name for name in edited if name.startswith("agents/")}
        assert named == edited - protected
        assert all(
            any(name in line and "kept" in line for line in out.splitlines())
            for name in protected
        )
    assert _files(gemini.directory) == before | {name: "edit\n" for name in protected}
