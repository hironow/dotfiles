"""`just deploy` gives zsh login shells the ~/.local/bin bash got from ~/.profile.

A zsh login shell reads ~/.zprofile and never ~/.profile, and only interactive
shells read .zshrc. On a WSL box switched to zsh, `zsh -lc 'just ...'` (how
scripts and agents run commands) no longer found tools in ~/.local/bin. deploy
appends one managed block to ~/.zprofile instead of linking the file, because
a Mac usually keeps its own lines there (brew shellenv).
"""

from __future__ import annotations

import re
import subprocess
import sys
from pathlib import Path

import pytest
from _bash_hook import resolve_bash

ROOT = Path(__file__).resolve().parents[2]
DEPLOY = (ROOT / "scripts/deploy.sh").read_text(encoding="utf-8")
BASH = resolve_bash()
MARKER = "# >>> dotfiles managed block: login PATH >>>"
OTHER = MARKER.replace("login PATH", "other")
END = "# <<< end dotfiles managed block <<<"


def _function(name: str) -> str:
    match = re.search(rf"^{name}\(\) \{{\n.*?^\}}\n", DEPLOY, re.MULTILINE | re.DOTALL)
    assert match, f"deploy.sh has no {name}()"
    return match.group(0)


def _ensure(home: Path) -> None:
    script = _function("ensure_zprofile_login_path") + "ensure_zprofile_login_path\n"
    result = subprocess.run(
        [BASH, "-c", script],
        capture_output=True,
        text=True,
        encoding="utf-8",
        errors="replace",
        env={"HOME": home.as_posix(), "PATH": "/usr/bin:/bin"},
        check=False,
    )
    assert result.returncode == 0, result.stderr


def _login_path(home: Path, path: str) -> str:
    # Source the written ~/.zprofile the way a POSIX shell would
    result = subprocess.run(
        [BASH, "-c", '. "$HOME/.zprofile"; printf %s "$PATH"'],
        capture_output=True,
        text=True,
        encoding="utf-8",
        errors="replace",
        env={"HOME": home.as_posix(), "PATH": path},
        check=False,
    )
    assert result.returncode == 0, result.stderr
    return result.stdout


def test_the_block_is_added_once_after_the_users_own_lines(tmp_path: Path) -> None:
    own = 'eval "$(/opt/homebrew/bin/brew shellenv)"\n'
    (tmp_path / ".zprofile").write_text(own, encoding="utf-8", newline="\n")

    _ensure(tmp_path)
    _ensure(tmp_path)

    text = (tmp_path / ".zprofile").read_text(encoding="utf-8")
    assert text.startswith(own)
    assert text.count(MARKER) == 1


def _bash_home(home: Path) -> str:
    """HOME as bash sees it (Git Bash maps the Windows temp dir to /tmp)."""
    return subprocess.run(
        [BASH, "-c", 'printf %s "$HOME"'],
        capture_output=True,
        text=True,
        encoding="utf-8",
        errors="replace",
        env={"HOME": home.as_posix(), "PATH": "/usr/bin:/bin"},
        check=True,
    ).stdout


def test_a_login_shell_gets_local_bin(tmp_path: Path) -> None:
    (tmp_path / ".local" / "bin").mkdir(parents=True)
    _ensure(tmp_path)

    local_bin = f"{_bash_home(tmp_path)}/.local/bin"
    assert _login_path(tmp_path, "/usr/bin:/bin").split(":")[0] == local_bin
    # already on PATH: left where it is, not duplicated
    assert _login_path(tmp_path, f"/usr/bin:{local_bin}") == f"/usr/bin:{local_bin}"


def test_no_local_bin_leaves_path_alone(tmp_path: Path) -> None:
    _ensure(tmp_path)
    assert _login_path(tmp_path, "/usr/bin:/bin") == "/usr/bin:/bin"


def _clean(home: Path) -> subprocess.CompletedProcess[str]:
    if sys.platform == "win32":
        pytest.skip("clean.sh leaves ~/.zprofile alone on native Windows")
    return subprocess.run(
        [BASH, str(ROOT / "scripts/clean.sh")],
        capture_output=True,
        text=True,
        encoding="utf-8",
        errors="replace",
        env={"HOME": home.as_posix(), "PATH": "/usr/bin:/bin"},
        check=False,
    )


@pytest.mark.parametrize("eol", ["\n", "\r\n"], ids=["lf", "crlf"])
def test_clean_removes_the_block_and_keeps_the_users_lines(
    tmp_path: Path, eol: str
) -> None:
    zprofile = tmp_path / ".zprofile"
    zprofile.write_text("export A=1\n", encoding="utf-8")
    _ensure(tmp_path)
    with zprofile.open("a", encoding="utf-8") as own:
        own.write("export B=2\n")
    text = zprofile.read_text(encoding="utf-8")
    zprofile.write_text(text, encoding="utf-8", newline=eol)

    done = _clean(tmp_path)

    assert done.returncode == 0, done.stderr
    left = eol.join(["export A=1", "", "export B=2", ""])
    assert zprofile.read_bytes() == left.encode("utf-8")
    assert "WARNING" not in done.stdout + done.stderr


@pytest.mark.parametrize("eol", ["\n", "\r\n"], ids=["lf", "crlf"])
@pytest.mark.parametrize(
    "lines",
    [
        [MARKER, "payload", "export B=2"],
        [MARKER, "payload", "export B=2", OTHER, END],
        [MARKER, "payload", END, "export B=2", MARKER, "payload", "export C=3"],
        [MARKER + OTHER, "export KEEP=1", END],
        [MARKER + END, "export KEEP=1", END],
    ],
    ids=[
        "no-end-marker",
        "another-block-first",
        "second-block-open",
        "two-begins-in-a-line",
        "begin-and-end-in-a-line",
    ],
)
def test_clean_leaves_a_block_whose_end_is_not_clear(
    tmp_path: Path, lines: list[str], eol: str
) -> None:
    # ADR-0086 D2: such a block may hold the user's own lines.
    zprofile = tmp_path / ".zprofile"
    before = eol.join(["export A=1", *lines, ""]).encode("utf-8")
    zprofile.write_bytes(before)

    done = _clean(tmp_path)

    assert zprofile.read_bytes() == before
    assert done.returncode == 0, done.stderr
    assert "WARNING: ~/.zprofile" in done.stderr
