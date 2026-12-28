"""`just clean` removes the blocks that `just deploy` wrote, and no other line.

ADR 0022/0024/0031/0033. Found live (2026-08-20): GNU sed refused every
removal in clean.sh ("unknown command: `<'"), so `just clean` stopped half-way
on each host whose $PROFILE carries a managed block. Each test here runs the
whole script in a throw-away HOME, with a fake `uname` that picks its branch.
"""

from __future__ import annotations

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
}

pytestmark = pytest.mark.skipif(
    sys.platform == "win32",
    reason="runs both branches of clean.sh on POSIX through a fake uname",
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


def _clean(tmp_path: Path, uname: str) -> subprocess.CompletedProcess[str]:
    home = _throw_away(tmp_path / "home")
    _stub(tmp_path, "uname", f"echo {uname}\n")
    if sys.platform == "darwin":
        # Git Bash ships GNU sed; macOS's BSD sed takes `-i ''`.
        _stub(
            tmp_path,
            "sed",
            'if [ "$1" = "-i" ]; then shift; exec /usr/bin/sed -i "" "$@"; fi\n'
            'exec /usr/bin/sed "$@"\n',
        )
    return subprocess.run(
        [BASH, str(ROOT / "scripts/clean.sh")],
        capture_output=True,
        text=True,
        encoding="utf-8",
        errors="replace",
        env={
            "HOME": home.as_posix(),
            "PATH": f"{tmp_path / 'bin'}:/usr/bin:/bin",
            "DOTFILES_PS_PROFILE": (home / PROFILE).as_posix(),
        },
        check=False,
    )


def _seed(path: Path, lines: list[str], name: str) -> bytes:
    """Write the lines into `path`; returns what clean must leave there."""
    begin = f"# >>> dotfiles managed block: {name} >>>"
    path.parent.mkdir(parents=True, exist_ok=True)
    texts = [line.replace("{begin}", begin) + "\n" for line in lines]
    path.write_bytes("".join(text.removeprefix("-") for text in texts).encode())
    return "".join(text for text in texts if not text.startswith("-")).encode()


@pytest.mark.parametrize("host", HOSTS)
@pytest.mark.parametrize("case", CASES)
def test_clean_takes_only_the_managed_blocks(
    tmp_path: Path, host: str, case: str
) -> None:
    uname, blocks = HOSTS[host]
    home = tmp_path / "home"
    left = {rel: _seed(home / rel, CASES[case], name) for rel, name in blocks.items()}

    done = _clean(tmp_path, uname)

    assert done.returncode == 0, done.stderr
    assert {rel: (home / rel).read_bytes() for rel in blocks} == left
