"""hk.pkl's commit hooks, installed and run by real commits.

The scanner's own tests are in tools/forbidden-tokens. This one checks the
wiring: `hk install` creates both hooks, and a commit runs them on the index
and on the message. It uses synthetic tokens only.
"""

from __future__ import annotations

import os
import shutil
import stat
import subprocess
import sys
from pathlib import Path

import pytest

ROOT = Path(__file__).resolve().parents[2]
TOKEN = "zz-commit-hook-token"


def _git(repo: Path, *args: str) -> str:
    return subprocess.run(
        ["git", *args],
        cwd=repo,
        check=True,
        capture_output=True,
        text=True,
        encoding="utf-8",
        errors="replace",
    ).stdout


def _add_mise_stub(directory: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    """CI's unit tests have the pinned Go on PATH and no mise."""
    directory.mkdir()
    stub = directory / "mise"
    stub.write_text(
        '#!/bin/sh\ntest "$1 $2" = "exec --" || exit 64\nshift 2\nexec "$@"\n',
        encoding="utf-8",
        newline="\n",
    )
    stub.chmod(0o755)
    monkeypatch.setenv("PATH", f"{directory}{os.pathsep}{os.environ['PATH']}")


@pytest.mark.skipif(shutil.which("hk") is None, reason="hk not on PATH")
@pytest.mark.skipif(
    sys.platform == "win32", reason="POSIX file modes do not exist on Windows"
)
def test_installed_hooks_refuse_a_token_in_the_index_and_in_the_message(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    if shutil.which("mise") is None:
        _add_mise_stub(tmp_path / "bin", monkeypatch)
    repo = tmp_path / "repo"
    repo.mkdir()
    _git(repo, "init", "-q", "-b", "main")
    _git(repo, "config", "user.name", "test")
    _git(repo, "config", "user.email", "test@example.invalid")
    _git(repo, "config", "commit.gpgsign", "false")
    shutil.copy(ROOT / "hk.pkl", repo)
    subprocess.run(["hk", "install"], cwd=repo, check=True, capture_output=True)
    for hook in ("pre-commit", "commit-msg"):
        path = repo / ".git" / "hooks" / hook
        if path.is_file():
            assert path.stat().st_mode & stat.S_IXUSR
            command = path.read_text(encoding="utf-8")
        else:
            name = f"hk-{hook}"
            assert name in _git(repo, "hook", "list", hook).splitlines()
            assert _git(repo, "config", "--local", f"hook.{name}.event").strip() == hook
            command = _git(repo, "config", "--local", f"hook.{name}.command")
        assert "hk" in command.lower() and f"run {hook}" in command
        assert "--from-hook" in command

    # The hooks run the scanner from the repository that they guard.
    (repo / "scripts").mkdir()
    shutil.copy(ROOT / "scripts" / "just_cli_cwd.sh", repo / "scripts")
    shutil.copytree(ROOT / "tools/forbidden-tokens", repo / "tools/forbidden-tokens")
    tokens = tmp_path / "tokens"
    lines = [TOKEN, *(f"synthetic-{i}" for i in range(10))]
    tokens.write_text("\n".join(lines) + "\n", encoding="utf-8")
    tokens.chmod(0o600)
    monkeypatch.setenv("DOTFILES_FORBIDDEN_TOKENS", str(tokens))
    _git(repo, "add", "scripts", "tools", "hk.pkl")
    _git(repo, "commit", "-m", "chore: track hook inputs")

    with pytest.raises(subprocess.CalledProcessError) as rejected:
        _git(repo, "commit", "--allow-empty", "-m", TOKEN)
    assert "commit message line 1 matches a forbidden token" in rejected.value.stderr

    # The index counts, not the working tree.
    (repo / "a.txt").write_text(TOKEN + "\n", encoding="utf-8")
    _git(repo, "add", "a.txt")
    (repo / "a.txt").write_text("clean\n", encoding="utf-8")
    with pytest.raises(subprocess.CalledProcessError) as staged:
        _git(repo, "commit", "-m", "chore: clean message")
    assert "added line a.txt:1 matches a forbidden token" in staged.value.stderr
    assert _git(repo, "show", ":a.txt") == TOKEN + "\n"
    assert (repo / "a.txt").read_text(encoding="utf-8") == "clean\n"
    _git(repo, "add", "a.txt")
    _git(repo, "commit", "-m", "chore: clean message")
