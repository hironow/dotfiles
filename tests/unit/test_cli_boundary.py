"""Which targets the core/shell gate judges, and what it reports (docs/cli-gates.md).

The checker is a stand-in here, and the checkout one of the test's own.
"""

from __future__ import annotations

import hashlib
import importlib
import shutil
import subprocess
from pathlib import Path

import pytest

ROOT = Path(__file__).resolve().parents[2]
ALPHA = ("tools/alpha", "tools/alpha/internal/rules")
BETA = ("tools/beta", "tools/beta/internal/plan")
FAKE = "tools/alpha/fake"
LOOSE = "scripts/loose.py"


def _write(root: Path, *files: str, text: str = "") -> None:
    for file in files:
        (root / file).parent.mkdir(parents=True, exist_ok=True)
        (root / file).write_text(text, encoding="utf-8")


def _leave_out(gate, *paths: str) -> None:
    """The exceptions file with a line for each of these paths."""
    lines = "".join(f"{path} a reason\n" for path in paths)
    _write(gate.ROOT, gate.EXCEPTIONS, text="# The head.\n\n" + lines)


def _land(gate) -> str:
    """Make what is here main's newest commit, and HEAD."""
    names = ("user.name=none", "user.email=none", "commit.gpgSign=false")
    settings = [part for name in names for part in ("-c", name)]
    _git(gate, "add", ".")
    _git(gate, *settings, "commit", "-q", "--allow-empty", "-m", "change")
    _git(gate, "update-ref", "refs/remotes/origin/main", "HEAD")
    return _git(gate, "rev-parse", "HEAD")


def _git(gate, *args: str) -> str:
    output = subprocess.check_output(["git", *args], cwd=gate.ROOT)
    return output.decode("utf-8").strip()


@pytest.fixture
def real_gate(monkeypatch, tmp_path):
    """The script in a checkout of its own: three small targets, all green, and
    a package and a script outside them, each with a line."""
    monkeypatch.syspath_prepend(str(ROOT / "scripts"))
    gate = importlib.import_module("cli_boundary")
    tool = tmp_path / "tool"
    tool.write_bytes(b"stand-in")
    monkeypatch.setenv("CORE_SHELL_GATE", str(tool))
    monkeypatch.setenv(
        "CORE_SHELL_GATE_SHA256", hashlib.sha256(tool.read_bytes()).hexdigest()
    )
    targets = (
        gate.Target("tools/alpha", ("rules",)),
        gate.Target("tools/beta", ("plan",), every_platform=True),
        gate.REPO_LINT,
    )
    monkeypatch.setattr(gate, "TARGETS", targets)
    for check in (
        "check_python",
        "check_packages",
        "check_repo_lint",
        "unjudged_core_files",
    ):
        monkeypatch.setattr(gate, check, lambda *_, **__: 0)
    monkeypatch.setattr(gate, "PYTHON_TESTS", {"core": "core"})
    monkeypatch.setattr(gate, "PYTHON_ADAPTERS", ("adapter",))
    repo = tmp_path / "repo"
    monkeypatch.setattr(gate, "ROOT", repo)
    code = [f"{part}/code.go" for target in targets for part in target.parts]
    _write(repo, *code, f"{FAKE}/fake.go", LOOSE, *gate.python_parts())
    _leave_out(gate, FAKE, LOOSE)
    subprocess.run(["git", "init", "-q"], cwd=repo, check=True)
    return gate


@pytest.fixture
def gate(real_gate, monkeypatch):
    """The same without a history, so nothing is compared with main."""
    monkeypatch.setattr(real_gate, "new_exceptions", lambda _: [])
    return real_gate


def _red(capsys) -> list[str]:
    lines = capsys.readouterr().out.splitlines()
    return [line for line in lines if line.startswith("RED ")]


def test_a_core_file_needs_a_build_that_judges_it(tmp_path, monkeypatch):
    monkeypatch.syspath_prepend(str(ROOT / "scripts"))
    gate = importlib.import_module("cli_boundary")
    monkeypatch.setattr(gate, "ROOT", tmp_path)
    monkeypatch.setattr(gate, "check_packages", lambda *_, **__: 0)
    go = shutil.which("go")
    assert go
    _write(tmp_path, "tools/alpha/go.mod", text="module example.org/alpha\n")
    _write(
        tmp_path,
        f"{ALPHA[1]}/code.go",
        f"{ALPHA[1]}/io_windows.go",
        f"{ALPHA[1]}/io_windows_test.go",
        f"{ALPHA[1]}/example.go/README.txt",
        f"{ALPHA[0]}/shell_windows.go",
        text="package rules\n",
    )

    def check(every_platform):
        target = gate.Target(ALPHA[0], ("rules",), every_platform=every_platform)
        return gate.check_target(target, tmp_path / "checker", "", Path(go))

    (problem,) = check(False)
    assert f"{ALPHA[1]}/io_windows.go" in problem and "linux/amd64" in problem
    assert check(True) == []


def test_a_green_run_judges_every_target_on_its_platforms(gate, monkeypatch, capsys):
    judged = []
    monkeypatch.setattr(gate, "check_python", lambda *_: judged.append("scripts") or 0)
    monkeypatch.setattr(
        gate,
        "check_packages",
        lambda t, *_, platform: judged.append(f"{t.module} {platform[0]}") or 0,
    )
    monkeypatch.setattr(gate, "check_repo_lint", lambda *_: judged.append("lint") or 0)

    assert gate.run("check", 1) == 0

    beta = ["linux", "linux", "darwin", "darwin", "windows"]
    assert judged == [
        "scripts",
        "tools/alpha linux",
        *(f"tools/beta {system}" for system in beta),
        "lint",
    ]
    assert _red(capsys) == []


def test_a_run_goes_on_after_a_red_target_and_names_all_at_the_end(
    gate, monkeypatch, capsys
):
    monkeypatch.setattr(gate, "check_python", lambda *_: 1)
    monkeypatch.setattr(
        gate, "check_packages", lambda t, *_, platform: int(t.module == "tools/alpha")
    )
    monkeypatch.setattr(gate, "check_repo_lint", lambda *_: 2)

    assert gate.run("check", 1) == 1

    assert capsys.readouterr().out.splitlines()[-3:] == [
        "RED scripts: exit 1",
        "RED tools/alpha linux/amd64: exit 1",
        "RED tools/repo-lint: exit 2",
    ]


@pytest.mark.parametrize(
    "failure",
    [
        3,
        ValueError("digest mismatch"),
        FileNotFoundError("no decision list"),
        SyntaxError("a core does not parse"),
        subprocess.CalledProcessError(1, ["go", "list"]),
    ],
    ids=lambda failure: type(failure).__name__,
)
def test_a_platform_that_is_red_or_cannot_be_judged_hides_no_other(
    gate, monkeypatch, capsys, failure
):
    visited = []

    def check(target, *_, platform):
        if target.module != "tools/beta":
            return 0
        visited.append(platform)
        if platform != ("linux", "amd64"):
            return int(platform[0] == "windows")
        if isinstance(failure, int):
            return failure
        raise failure

    monkeypatch.setattr(gate, "check_packages", check)
    monkeypatch.setattr(gate, "check_repo_lint", lambda *_: 2)

    assert gate.run("check", 1) == 1

    assert visited == list(gate.EVERY_PLATFORM)
    why = f"exit {failure}" if isinstance(failure, int) else f"not judged: {failure}"
    assert _red(capsys) == [
        f"RED tools/beta linux/amd64: {why}",
        "RED tools/beta windows/amd64: exit 1",
        "RED tools/repo-lint: exit 2",
    ]


@pytest.mark.parametrize("mode", ["check-required", "check"])
def test_only_the_check_of_all_targets_judges_one_with_lines(
    gate, monkeypatch, capsys, mode
):
    judged = []

    def check(target, *_, platform):
        judged.append(target.module)
        return int(target.module == "tools/alpha")

    monkeypatch.setattr(gate, "check_packages", check)
    monkeypatch.setattr(gate, "check_python", lambda *_: 1)
    _leave_out(gate, *ALPHA, *gate.python_parts(), FAKE, LOOSE)

    assert gate.run(mode, 1) == (0 if mode == "check-required" else 1)

    left_out = {"tools/alpha", "tools/beta"} - set(judged)
    assert left_out == ({"tools/alpha"} if mode == "check-required" else set())
    lines = capsys.readouterr().out.splitlines()
    skipped = [line for line in lines if line.startswith("not required yet: ")]
    red = [line for line in lines if line.startswith("RED ")]
    if mode == "check-required":
        assert skipped == [
            "not required yet: scripts",
            "not required yet: tools/alpha",
        ]
        assert red == []
    else:
        assert skipped == []
        assert red == [
            "RED scripts: exit 1",
            "RED tools/alpha linux/amd64: exit 1",
        ]


@pytest.mark.parametrize(
    ("parts", "name"),
    [(ALPHA, "tools/alpha"), (("scripts/core.py", "scripts/adapter.py"), "scripts")],
)
def test_a_green_target_does_not_keep_its_lines(gate, capsys, parts, name):
    _leave_out(gate, FAKE, LOOSE)
    assert gate.run("check", 1) == 0
    assert _red(capsys) == []

    _leave_out(gate, *parts, FAKE, LOOSE)
    assert gate.run("check", 1) == 1
    assert _red(capsys) == [
        f"RED {name}: green, so its lines in {gate.EXCEPTIONS} are no longer needed"
    ]
    # The required check does not judge it, so it cannot say so.
    assert gate.run("check-required", 1) == 0


@pytest.mark.parametrize(
    ("files", "lines", "problem"),
    [
        pytest.param((), (), None, id="everything has its place"),
        pytest.param(("tools/new/new.go",), (), "tools/new: ", id="a new package"),
        pytest.param(("tools/new/new.go",), ("tools/new",), None, id="with a line"),
        pytest.param(("tools/new/new_test.go",), (), None, id="only tests"),
        pytest.param(
            ("templates/agent-baseline/tools/new/new.go",),
            (),
            "templates/agent-baseline/tools/new: ",
            id="a new package of the scaffold",
        ),
        pytest.param(("scripts/new.py",), (), "scripts/new.py: ", id="a new script"),
        pytest.param(("scripts/new.py",), ("scripts/new.py",), None, id="its line"),
        pytest.param(("scripts/lib/new.py",), (), None, id="not directly in it"),
        pytest.param(("tools/new/testdata/new.go",), (), None, id="a Go fixture"),
        pytest.param(
            (f"{ALPHA[1]}/testdata/deep/new.go",), (), None, id="a nested fixture"
        ),
        pytest.param(
            ("tools/testdata2/new.go",), (), "tools/testdata2: ", id="similar name"
        ),
        pytest.param(("scripts/new.go",), (), None, id="Go directly in scripts"),
        pytest.param(("scripts/lib/new.go",), (), None, id="Go below scripts"),
        pytest.param(("tools/new/new.py",), (), None, id="Python in tools"),
        pytest.param((), (ALPHA[0],), "tools/alpha: only", id="a part of a target"),
        pytest.param((), ALPHA, None, id="a whole target"),
        pytest.param((), ("tools/gone",), "tools/gone: ", id="no such path"),
        pytest.param(
            ("tools/new/new_test.go",),
            ("tools/new",),
            "tools/new: ",
            id="a line for a folder with tests only",
        ),
        pytest.param((), ("tools",), "tools: ", id="a parent folder"),
        pytest.param((), ("tools/alpha/*",), "tools/alpha/*: ", id="a wildcard"),
        pytest.param((), ("tools/alpha/...",), "tools/alpha/...: ", id="Go's own"),
        pytest.param((), (f"{FAKE}/",), f"{FAKE}/: ", id="another spelling"),
    ],
)
def test_all_code_is_in_a_target_or_in_the_file(gate, capsys, files, lines, problem):
    _write(gate.ROOT, *files)
    _leave_out(gate, FAKE, LOOSE, *lines)

    assert gate.run("check-required", 1) == (0 if problem is None else 1)

    red = _red(capsys)
    assert len(red) == (0 if problem is None else 1)
    assert problem is None or red[0].startswith(f"RED inventory: {problem}")


def test_deleted_code_needs_no_line(gate, capsys):
    subprocess.run(["git", "add", "."], cwd=gate.ROOT, check=True)
    (gate.ROOT / LOOSE).unlink()
    assert gate.run("check-required", 1) == 1
    assert _red(capsys)[0].startswith(f"RED inventory: {LOOSE}: has a line")

    _leave_out(gate, FAKE)
    assert gate.run("check-required", 1) == 0


@pytest.mark.parametrize("added", [False, True], ids=["not added", "added"])
@pytest.mark.parametrize(
    ("path", "target", "found"),
    [
        ("tools/alpha/new.go", "code.go", True),
        ("tools/alpha/new.go", "gone.go", False),
        ("scripts/new.py", "gone.py", False),
        ("tools/new", "gone", False),
        ("tools/new", "alpha", False),
    ],
    ids=["a file", "no file", "no script", "no folder", "a folder"],
)
def test_a_link_that_leads_to_no_file_is_red(gate, capsys, path, target, found, added):
    try:
        (gate.ROOT / path).symlink_to(target)
    except OSError as error:
        pytest.skip(f"symlink privilege unavailable: {error}")
    if added:
        _git(gate, "add", path)

    assert gate.run("check-required", 1) == int(not found)

    red = _red(capsys)
    assert len(red) == int(not found)
    assert found or red[0].startswith(f"RED inventory: not judged: {path}: ")

    if found:
        # A target with other Go files would still count if all links were lost.
        only = gate.ROOT / "tools/new/only.go"
        only.parent.mkdir()
        only.symlink_to(Path("../alpha/code.go"))
        if added:
            _git(gate, "add", "tools/new/only.go")
        assert gate.run("check-required", 1) == 1
        assert _red(capsys)[0].startswith("RED inventory: tools/new: in no target")
        _leave_out(gate, FAKE, LOOSE, "tools/new")
        assert gate.run("check-required", 1) == 0


def test_a_submodule_needs_no_line(gate, capsys):
    _write(gate.ROOT, "tools/other/main.go")
    entry = f"160000,{'1' * 40},tools/other"
    _git(gate, "update-index", "--add", "--cacheinfo", entry)

    assert gate.run("check-required", 1) == 0

    # The same folder without the entry is code of this repository.
    _git(gate, "update-index", "--force-remove", "tools/other")
    assert gate.run("check-required", 1) == 1
    assert _red(capsys)[0].startswith("RED inventory: tools/other: in no target")


def test_moved_code_is_told_what_to_do(gate, capsys):
    (gate.ROOT / "tools/alpha/internal/rules").rename(gate.ROOT / "tools/alpha/moved")

    assert gate.run("check-required", 1) == 1

    [line] = _red(capsys)
    assert line == (
        "RED inventory: tools/alpha/moved: in no target and not in "
        f"{gate.EXCEPTIONS}. New, moved or renamed code has to pass the gate as a "
        "part of a target, or a person changes the rule (docs/cli-gates.md)"
    )


@pytest.mark.parametrize(
    ("target", "problems"),
    [
        (("tools/beta", ("more",)), ["tools/beta: two targets", "tools/beta: judged"]),
        (("tools/beta", ("more",), (), "more/list.txt"), []),
        (
            ("tools/beta", ("more", "plan"), (), "more/list.txt"),
            [f"{BETA[1]}: judged"],
        ),
    ],
    ids=["one name", "two names", "one package"],
)
def test_no_two_targets_share_a_name_or_a_package(
    gate, monkeypatch, capsys, target, problems
):
    _write(gate.ROOT, "tools/beta/internal/more/more.go")
    monkeypatch.setattr(gate, "TARGETS", (*gate.TARGETS, gate.Target(*target)))

    assert gate.run("check-required", 1) == int(bool(problems))

    red = _red(capsys)
    assert len(red) == len(problems)
    for line, problem in zip(red, problems, strict=True):
        assert line.startswith(f"RED inventory: {problem}")


@pytest.mark.parametrize(
    ("text", "problem"),
    [
        ("# a head\n\ntools/a  its reason \r\ntools/b\tone more\n", None),
        ("tools/a\n", ":1: "),
        ("tools/b why\ntools/a  \n", ":2: "),
        ("tools/a why\n\ntools/a why not\n", ":3: "),
        (" tools/a why\n", ":1: "),
        ("=======\n", ":1: "),
    ],
    ids=["fine", "no reason", "a blank reason", "twice", "indented", "a conflict"],
)
def test_a_line_is_a_path_and_a_reason(gate, text, problem):
    if problem is None:
        read = gate.read_exceptions(text)
        assert read == {"tools/a", "tools/b"}
    else:
        with pytest.raises(ValueError, match=gate.EXCEPTIONS + problem):
            gate.read_exceptions(text)


def test_nothing_is_judged_without_a_readable_file(gate, capsys):
    _write(gate.ROOT, gate.EXCEPTIONS, text=f"{FAKE}\n")
    with pytest.raises(ValueError, match=f"{gate.EXCEPTIONS}:1: "):
        gate.run("check-required", 1)

    (gate.ROOT / gate.EXCEPTIONS).unlink()
    with pytest.raises(FileNotFoundError):
        gate.run("check-required", 1)
    assert capsys.readouterr().out == ""


def test_the_check_says_how_much_it_found_and_leaves_out(gate, capsys):
    def said() -> list[str]:
        lines = capsys.readouterr().out.splitlines()
        return lines[lines.index("inventory") + 1 :][:2]

    def share(left_out: int, found: int) -> list[str]:
        return [
            f"found {found} Go packages and Python scripts",
            f"{left_out} of {found} are not judged by a required target",
        ]

    parts = {part for target in gate.TARGETS for part in target.parts}
    count = len(parts | {FAKE, LOOSE, *gate.python_parts()})
    assert gate.run("check-required", 1) == 0
    assert said() == share(2, count)

    # A target with lines is not required, also where `check` judges it.
    _leave_out(gate, *ALPHA, *gate.python_parts(), FAKE, LOOSE)
    for mode in ("check-required", "check"):
        gate.run(mode, 1)
        assert said() == share(6, count)

    # Code without a place is judged by nobody, and tests are no code.
    _write(gate.ROOT, "tools/new/a.go", "tools/new/b.go", "tools/new/a_test.go")
    assert gate.run("check-required", 1) == 1
    assert said() == share(7, count + 1)

    # One line for a part of a target is enough: the target is not judged.
    _leave_out(gate, ALPHA[0], FAKE, LOOSE, "tools/new")
    assert gate.run("check-required", 1) == 1
    assert said() == share(5, count + 1)


@pytest.mark.parametrize("checkout", ["empty", "not a repository"])
def test_a_search_that_finds_nothing_or_fails_is_red(
    gate, monkeypatch, capsys, tmp_path, checkout
):
    monkeypatch.setattr(gate, "ROOT", tmp_path / "other")
    _leave_out(gate)
    if checkout == "empty":
        subprocess.run(["git", "init", "-q"], cwd=gate.ROOT, check=True)

    assert gate.run("check-required", 1) == 1

    why = "found no Go package" if checkout == "empty" else "Command "
    assert _red(capsys)[0].startswith(f"RED inventory: not judged: {why}")


@pytest.mark.parametrize(
    ("main", "here", "new"),
    [
        pytest.param((FAKE, LOOSE), (FAKE, LOOSE), (), id="the same lines"),
        pytest.param(
            (*ALPHA, FAKE, LOOSE), (FAKE, LOOSE), (), id="a target has to pass now"
        ),
        pytest.param(
            (FAKE, LOOSE), (*ALPHA, FAKE, LOOSE), ALPHA, id="a target is left out"
        ),
        pytest.param((FAKE, "old"), (FAKE, LOOSE), (LOOSE,), id="as many lines"),
    ],
)
def test_the_file_gets_no_line_that_main_does_not_have(
    real_gate, capsys, main, here, new
):
    _leave_out(real_gate, *main)
    _land(real_gate)
    _leave_out(real_gate, *here)

    assert real_gate.run("check-required", 1) == int(bool(new))

    red = _red(capsys)
    assert len(red) == len(new)
    for line, path in zip(red, new, strict=True):
        assert line.startswith(f"RED comparison with main: {path}: ")


def test_what_became_required_cannot_go_back(real_gate, capsys):
    _leave_out(real_gate, *ALPHA, FAKE, LOOSE)
    before = _land(real_gate)
    _leave_out(real_gate, FAKE, LOOSE)
    _land(real_gate)
    _leave_out(real_gate, *ALPHA, FAKE, LOOSE)

    assert real_gate.run("check-required", 1) == 1
    assert len(_red(capsys)) == len(ALPHA)
    # `check` compares too: it is no way around.
    assert real_gate.run("check", 1) == 1
    assert any("comparison with main" in line for line in _red(capsys))

    # A change that left main before that did not add the lines.
    _git(real_gate, "update-ref", "HEAD", before)
    assert real_gate.run("check-required", 1) == 0


@pytest.mark.parametrize(
    ("main", "why"),
    [
        ("a shallow clone", "this clone is shallow"),
        ("no origin/main", "Command "),
        ("only a tag origin/main", "Command "),
        ("no file", "Command "),
        ("a line without a reason", "scripts/core-shell-gate-exceptions.txt:1: "),
        ("no text", "'utf-8' codec"),
    ],
)
def test_a_main_that_cannot_be_compared_is_red(
    real_gate, monkeypatch, capsys, tmp_path, main, why
):
    file = real_gate.ROOT / real_gate.EXCEPTIONS
    good = file.read_bytes()
    _land(real_gate)
    assert real_gate.run("check-required", 1) == 0
    assert _red(capsys) == []

    if main == "a shallow clone":
        source = real_gate.ROOT.as_uri()
        _git(real_gate, "clone", "-q", "--depth", "1", source, str(tmp_path / "clone"))
        monkeypatch.setattr(real_gate, "ROOT", tmp_path / "clone")
    elif "origin/main" in main:
        _git(real_gate, "update-ref", "-d", "refs/remotes/origin/main")
        if "tag" in main:
            _git(real_gate, "tag", "origin/main")
    else:
        file.unlink()
        if main != "no file":
            file.write_bytes(b"tools/alpha\n" if "line" in main else b"\xff why\n")
        _land(real_gate)
        file.write_bytes(good)

    assert real_gate.run("check-required", 1) == 1

    [line] = _red(capsys)
    assert line.startswith(f"RED comparison with main: not judged: {why}")
