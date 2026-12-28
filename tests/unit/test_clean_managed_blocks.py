"""`just clean` removes the blocks that `just deploy` wrote, and no other line.

ADR 0022/0024/0031/0033. Found live (2026-08-20): GNU sed refused every
removal in clean.sh ("unknown command: `<'"), so `just clean` stopped half-way
on each host whose $PROFILE carries a managed block. Each test here runs the
whole script in a throw-away HOME, with a fake `uname` that picks its branch.
Native Windows needs no fake: there the tests of the line ends run, because the
sed and awk of Git Bash treat a CR in their own way.
"""

from __future__ import annotations

import os
import subprocess
import sys
from pathlib import Path

import pytest
from _bash_hook import resolve_bash

ROOT = Path(__file__).resolve().parents[2]
BASH = resolve_bash()

PROFILE = "OneDrive/ドキュメント/PowerShell/profile.ps1"
LEGACY_PROFILE = "Documents/PowerShell/Microsoft.PowerShell_profile.ps1"

# Three hosts: what `uname -s` says, and which block each file holds. One run
# of clean.sh for each, and together all six blocks that it removes.
HOSTS = {
    "windows": (
        "MINGW64_NT-10.0-26100",
        {
            PROFILE: "starship init",
            LEGACY_PROFILE: "mise activate",
            ".gitconfig": "git aliases include",
        },
    ),
    "windows-too": (
        "MINGW64_NT-10.0-26100",
        {PROFILE: "mise node corepack", LEGACY_PROFILE: "Jev launchers"},
    ),
    "unix": ("Linux", {".zprofile": "login PATH"}),
}

END = "# <<< end dotfiles managed block <<<"
OTHER = "# >>> dotfiles managed block: other >>>"

# The lines of a file; clean must delete those that start with "-". {begin} is
# the begin marker of the block that clean looks for in that file.
CASES = {
    "one-block": ["own 1", "", "-{begin}", "-payload", "-" + END, "own 2"],
    "nothing-but-the-block": ["-{begin}", "-payload", "-" + END],
    "two-blocks-of-the-name": [
        *("own 1", "-{begin}", "-payload", "-" + END),
        *("own 2", "-{begin}", "-payload", "-" + END, "own 3"),
    ],
    "another-block-right-after": [
        *("-{begin}", "-payload", "-" + END),
        *(OTHER, "payload", END, "own"),
    ],
    "another-block-right-before": [
        *("own", OTHER, "payload", END),
        *("-{begin}", "-payload", "-" + END),
    ],
    "another-block-with-no-end-before": [
        *(OTHER, "own 1", "-{begin}", "-payload", "-" + END, "own 2"),
    ],
    "an-end-marker-too-many": [
        *(END, "own 1", "-{begin}", "-payload", "-" + END, "own 2", END),
    ],
    "indented-markers": ["own 1", "-\t{begin} ", "-  payload", "-  " + END, "own 2"],
}

# Files that do not show where the block ends (ADR-0086 D2), so that a line of
# the user can be inside: clean must change nothing in them.
UNCLEAR = {
    "no-end-marker": ["own 1", "{begin}", "payload", "own 2"],
    "end-marker-only-before": ["own 1", END, "own 2", "{begin}", "payload", "own 3"],
    "two-begin-markers-in-a-row": ["{begin}", "own 1", "{begin}", "payload", END],
    "another-block-before-the-end": [
        *("{begin}", "payload", "own 1", OTHER, "payload", END, "own 2"),
    ],
    "second-block-open": [
        *("{begin}", "payload", END, "own 1", "{begin}", "payload", "own 2"),
    ],
    "begin-and-end-in-a-line": ["{begin}" + END, "own 1", END],
    "two-begins-in-a-line": ["{begin}" + OTHER, "own 1", END],
    "text-before-the-begin-marker": ["own 1 {begin}", "payload", END],
    "text-after-the-end-marker": ["{begin}", "payload", END + "own 1"],
}

# None: there is no such file.
WITHOUT_THE_BLOCK = {
    "no-file": None,
    "empty-file": [],
    "another-block": ["own", OTHER, "payload", END],
    "another-block-with-no-end": [OTHER + OTHER, "own"],
}

posix_only = pytest.mark.skipif(
    sys.platform == "win32",
    reason="picks the branch of clean.sh, or breaks a tool, with a fake on PATH",
)


def _throw_away(home: Path) -> Path:
    """`home`, unless it is, or holds, the real home: clean.sh deletes there."""
    if Path.home().resolve().is_relative_to(home.resolve()):
        raise ValueError(f"refusing to clean the real home {home}")
    return home


def test_the_real_home_is_refused() -> None:
    for home in (Path.home(), Path.home().parent):
        with pytest.raises(ValueError, match="real home"):
            _throw_away(home)


def _stub(tmp_path: Path, name: str, body: str) -> None:
    stub = tmp_path / "bin" / name
    stub.parent.mkdir(exist_ok=True)
    stub.write_text("#!/bin/sh\n" + body, encoding="utf-8", newline="\n")
    stub.chmod(0o755)


def _clean(
    tmp_path: Path, uname: str, broken: dict[str, str] | None = None
) -> subprocess.CompletedProcess[str]:
    """Run clean.sh in tmp_path/home; `broken` holds the bodies of fake tools."""
    home = _throw_away(tmp_path / "home")
    path = "/usr/bin:/bin"
    if sys.platform != "win32":
        for name, body in {"uname": f"echo {uname}\n", **(broken or {})}.items():
            _stub(tmp_path, name, body)
        path = f"{tmp_path / 'bin'}:{path}"
    # Git Bash opens a script with a drive letter only through `.`; and it, too,
    # must take the HOME that it is given.
    script = '[ "$HOME" -ef "$1" ] || exit 97; . "$0"'
    return subprocess.run(
        [BASH, "-c", script, (ROOT / "scripts/clean.sh").as_posix(), home.as_posix()],
        capture_output=True,
        text=True,
        encoding="utf-8",
        errors="replace",
        env={
            "HOME": home.as_posix(),
            "LANG": "en_US.UTF-8",
            "PATH": path,
            "DOTFILES_PS_PROFILE": (home / PROFILE).as_posix(),
        },
        check=False,
        timeout=60,
    )


def _files(home: Path) -> dict[Path, bytes]:
    return {path: path.read_bytes() for path in home.rglob("*") if path.is_file()}


def _links(home: Path) -> dict[Path, Path]:
    return {path: path.readlink() for path in home.rglob("*") if path.is_symlink()}


def _label(home: Path, path: Path) -> str:
    """How the messages of clean.sh name a file."""
    if path.suffix == ".ps1":
        return f"PowerShell $PROFILE ({path})"
    return f"~/{path.relative_to(home)}"


def _seed(
    path: Path, lines: list[str], name: str, eol: str = "\n", last: str = "\n"
) -> bytes:
    """Write the lines into `path`; returns what clean must leave there."""
    begin = f"# >>> dotfiles managed block: {name} >>>"
    path.parent.mkdir(parents=True, exist_ok=True)
    texts = [line.replace("{begin}", begin) + eol for line in lines[:-1]]
    texts += [line.replace("{begin}", begin) + last for line in lines[-1:]]
    before = "".join(text.removeprefix("-") for text in texts)
    after = "".join(text for text in texts if not text.startswith("-"))
    path.write_bytes(before.encode(errors="surrogateescape"))
    return after.encode(errors="surrogateescape")


@posix_only
@pytest.mark.parametrize("host", HOSTS)
@pytest.mark.parametrize("case", CASES)
def test_clean_takes_only_the_managed_blocks(
    tmp_path: Path, host: str, case: str
) -> None:
    uname, blocks = HOSTS[host]
    home = tmp_path / "home"
    left = {}
    for rel, name in blocks.items():
        left[home / rel] = _seed(home / rel, CASES[case], name)
        # The user may have a file of any name beside it.
        backup = home / f"{rel}.bak"
        left[backup] = b"the user's own copy"
        backup.write_bytes(left[backup])

    done = _clean(tmp_path, uname)

    assert done.returncode == 0, done.stderr
    assert _files(home) == left
    for rel in blocks:
        assert f"==> {_label(home, home / rel)}: managed blocks removed" in done.stdout


@posix_only
@pytest.mark.parametrize("host", HOSTS)
@pytest.mark.parametrize("case", UNCLEAR)
def test_clean_leaves_a_file_whose_block_has_no_clear_end(
    tmp_path: Path, host: str, case: str
) -> None:
    uname, blocks = HOSTS[host]
    home = tmp_path / "home"
    left = {
        home / rel: _seed(home / rel, UNCLEAR[case], name)
        for rel, name in blocks.items()
    }

    done = _clean(tmp_path, uname)

    assert _files(home) == left
    assert done.returncode == 0, done.stderr
    assert "removed" not in done.stdout
    for rel, name in blocks.items():
        begin = f"# >>> dotfiles managed block: {name} >>>"
        reason = f"{_label(home, home / rel)} does not show where '{begin}' ends"
        assert f"==> WARNING: {reason}" in done.stderr


@posix_only
@pytest.mark.parametrize("host", HOSTS)
@pytest.mark.parametrize("case", WITHOUT_THE_BLOCK)
def test_clean_says_nothing_about_a_file_without_the_block(
    tmp_path: Path, host: str, case: str
) -> None:
    uname, blocks = HOSTS[host]
    home = tmp_path / "home"
    home.mkdir()
    lines = WITHOUT_THE_BLOCK[case]
    left = {}
    if lines is not None:
        left = {home / r: _seed(home / r, lines, name) for r, name in blocks.items()}

    done = _clean(tmp_path, uname)

    assert done.returncode == 0, done.stderr
    assert _files(home) == left
    assert done.stderr == ""
    assert "removed" not in done.stdout


ONE_BLOCK = CASES["one-block"]


@pytest.mark.parametrize("host", HOSTS)
@pytest.mark.parametrize(
    "lines",
    [
        # The first line is Shift-JIS, which is no UTF-8.
        ["# own \udc83\\", *ONE_BLOCK],
        ["own", "-{begin}", "-payload", "-" + END],
    ],
    ids=["block-in-the-middle", "block-at-the-end"],
)
@pytest.mark.parametrize(
    ("eol", "last"),
    [("\r\n", "\r\n"), ("\n", ""), ("\r\n", "")],
    ids=["crlf", "no-final-newline", "crlf-no-final-newline"],
)
def test_clean_keeps_every_byte_of_the_users_lines(
    tmp_path: Path, host: str, lines: list[str], eol: str, last: str
) -> None:
    if sys.platform == "win32" and host == "unix":
        pytest.skip("clean.sh leaves ~/.zprofile alone on native Windows")
    uname, blocks = HOSTS[host]
    home = tmp_path / "home"
    left = {
        home / rel: _seed(home / rel, lines, name, eol, last)
        for rel, name in blocks.items()
    }

    done = _clean(tmp_path, uname)

    assert done.returncode == 0, done.stderr
    assert _files(home) == left


@posix_only
@pytest.mark.parametrize("host", HOSTS)
def test_clean_keeps_the_links_and_the_mode(tmp_path: Path, host: str) -> None:
    # given each file is a relative link to an absolute link to a private file
    uname, blocks = HOSTS[host]
    home = tmp_path / "home"
    left = {}
    for rel, name in blocks.items():
        real = home / "own dotfiles" / Path(rel).name
        absolute, relative = real.with_name(real.name + " link"), home / rel
        left[real] = _seed(real, ONE_BLOCK, name)
        real.chmod(0o640)
        relative.parent.mkdir(parents=True, exist_ok=True)
        absolute.symlink_to(real)
        relative.symlink_to(os.path.relpath(absolute, relative.parent))
        left[absolute] = left[relative] = left[real]
    links = {path: path.is_symlink() for path in left}

    done = _clean(tmp_path, uname)

    assert done.returncode == 0, done.stderr
    assert _files(home) == left
    assert {path: path.is_symlink() for path in left} == links
    assert {path.stat().st_mode & 0o777 for path in left} == {0o640}


# `$(...)` drops the newlines at the end of what it reads. For each case: the
# links from ~/.zprofile on, the file they lead to, and the file that they seem
# to lead to when a name loses its newline.
NEWLINE_LINKS = {
    "file": ({".zprofile": "config\n"}, "config\n", "config"),
    "folder": (
        {".zprofile": "folder\n/link", "folder\n/link": "config"},
        "folder\n/config",
        "folder/config",
    ),
}


@posix_only
@pytest.mark.parametrize("beside", ["a-file", "a-link-to-itself"])
@pytest.mark.parametrize("case", NEWLINE_LINKS)
def test_clean_follows_a_link_to_a_name_that_ends_in_a_newline(
    tmp_path: Path, case: str, beside: str
) -> None:
    links, real, other = NEWLINE_LINKS[case]
    home = tmp_path / "home"
    left = {home / real: _seed(home / real, ONE_BLOCK, "login PATH")}
    for link, target in links.items():
        (home / link).symlink_to(target)
        left[home / link] = left[home / real]
    lost = home / other
    if beside == "a-file":
        _seed(lost, ["other 1", *ONE_BLOCK, "other 2"], "login PATH")
        left[lost] = lost.read_bytes()
    else:
        lost.parent.mkdir(exist_ok=True)
        lost.symlink_to(lost.name)
    before = _links(home)

    done = _clean(tmp_path, "Linux")

    assert done.returncode == 0, done.stderr
    assert _files(home) == left
    assert _links(home) == before


# What can go wrong while a block is removed: a tool that fails, some after
# they wrote a part, or a file that may not be written or read.
FAILURES = {
    "readlink": {"readlink": "echo half\nexit 1\n"},
    "awk": {"awk": "echo 1,1d\nexit 2\n"},
    "mktemp": {"mktemp": "exit 1\n"},
    "cp": {"cp": "exit 1\n"},
    "sed": {"sed": "echo half\nexit 1\n"},
    "mv": {"mv": "exit 1\n"},
    "read-only": 0o444,
    "unreadable": 0o000,
}


@posix_only
@pytest.mark.parametrize("host", HOSTS)
@pytest.mark.parametrize("failure", FAILURES)
def test_a_failure_keeps_the_file_and_is_reported(
    tmp_path: Path, host: str, failure: str
) -> None:
    uname, blocks = HOSTS[host]
    home = tmp_path / "home"
    broken = FAILURES[failure]
    files = {home / rel: name for rel, name in blocks.items()}
    before = {}
    for path, name in files.items():
        _seed(path, ONE_BLOCK, name)
        if failure == "readlink":  # which runs only for a link
            path.symlink_to(path.rename(path.with_name(f"own {path.name}")).name)
        before[path] = path.read_bytes()
        if isinstance(broken, int):
            path.chmod(broken)
            if os.access(path, os.W_OK):
                pytest.skip("this user writes a read-only file (root)")
    beside = {path: sorted(path.parent.iterdir()) for path in files}
    starship = home / ".config/starship.toml"
    starship.parent.mkdir()
    starship.touch()

    done = _clean(tmp_path, uname, broken if isinstance(broken, dict) else None)

    for path in files:
        path.chmod(0o600)
    assert {path: path.read_bytes() for path in files} == before
    assert "blocks removed" not in done.stdout
    assert done.returncode == 1, done.stderr
    for path in files:
        assert f"ERROR: {_label(home, path)}" in done.stderr
    # The rest is still cleaned, and no half-written copy stays.
    assert not starship.exists()
    for path, names in beside.items():
        assert set(path.parent.iterdir()) - {home / ".config"} == set(names)


MISE, STARSHIP = (
    f"# >>> dotfiles managed block: {name} >>>"
    for name in ("mise activate", "starship init")
)


@posix_only
@pytest.mark.parametrize(
    "lines",
    [
        # Without the inner block, the outer one would seem to end after "own".
        [MISE, "payload", STARSHIP, "payload", END, "own", END],
        [STARSHIP, "payload", MISE, "payload", END, "own", END],
        [STARSHIP, "payload", END, "own 1", MISE, "payload", "own 2"],
        [MISE, "payload", "own 1", STARSHIP, "payload", END, "own 2"],
    ],
    ids=["starship-in-mise", "mise-in-starship", "mise-open-last", "mise-open-first"],
)
def test_one_unclear_block_keeps_its_file_and_the_others_are_cleaned(
    tmp_path: Path, lines: list[str]
) -> None:
    home = tmp_path / "home"
    left = {home / PROFILE: _seed(home / PROFILE, lines, "")}
    for rel, name in {
        LEGACY_PROFILE: "mise activate",
        ".gitconfig": "git aliases include",
    }.items():
        left[home / rel] = _seed(home / rel, ONE_BLOCK, name)
    starship = home / ".config/starship.toml"
    starship.parent.mkdir()
    starship.touch()

    done = _clean(tmp_path, "MINGW64_NT-10.0-26100")

    assert _files(home) == left
    assert done.returncode == 0, done.stderr
    assert done.stderr.count("==> WARNING:") == 1
    assert str(home / PROFILE) in done.stderr


# The sed of Git Bash reads text: it drops the CR before each newline, unless
# --binary says otherwise. BSD sed has no such option.
GIT_BASH_SED = """\
if [ "$1" = --binary ]; then shift; exec /usr/bin/sed "$@"; fi
/usr/bin/sed "$@" | tr -d '\\r'
"""


@posix_only
def test_the_sed_of_git_bash_keeps_the_line_ends(tmp_path: Path) -> None:
    home = tmp_path / "home"
    left = {
        home / rel: _seed(home / rel, ONE_BLOCK, name, "\r\n", "\r\n")
        for rel, name in HOSTS["windows"][1].items()
    }

    done = _clean(tmp_path, "MINGW64_NT-10.0-26100", {"sed": GIT_BASH_SED})

    assert done.returncode == 0, done.stderr
    assert _files(home) == left
