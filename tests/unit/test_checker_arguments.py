"""A script that repairs unless it is told --check must not start on a typo.

These scripts change the agents' own files on a run without --check, so --help
and an argument they do not know have to stop them before they look at a home.
"""

from __future__ import annotations

import sys
from collections.abc import Callable
from pathlib import Path

import pytest

sys.path.insert(0, str(Path(__file__).resolve().parents[2] / "scripts"))

import codex_hooks_trust
import codex_sandbox_tools

Started = list[str]
Arrange = Callable[[pytest.MonkeyPatch, Path, Started], None]


def _codex_hooks_trust(patch: pytest.MonkeyPatch, tmp: Path, started: Started) -> None:
    def which(name: str) -> None:
        started.append(name)

    patch.setenv("CODEX_HOME", str(tmp))
    patch.setattr(codex_hooks_trust.shutil, "which", which)


def _codex_sandbox_tools(
    patch: pytest.MonkeyPatch, tmp: Path, started: Started
) -> None:
    def grant(args: list[str], **_options: object) -> None:
        started.append(args[0])

    mise = tmp / "mise"
    mise.mkdir()
    patch.setattr(codex_sandbox_tools.sys, "platform", "win32")
    patch.setenv("MISE_DATA_DIR", str(mise))
    patch.setattr(codex_sandbox_tools.Path, "home", lambda: tmp)
    patch.setattr(codex_sandbox_tools, "_acl", lambda _path: "")
    patch.setattr(codex_sandbox_tools, "_group_exists", lambda: True)
    patch.setattr(codex_sandbox_tools.subprocess, "run", grant)


SCRIPTS = [
    pytest.param(codex_hooks_trust.main, _codex_hooks_trust, id="codex_hooks_trust"),
    pytest.param(
        codex_sandbox_tools.main, _codex_sandbox_tools, id="codex_sandbox_tools"
    ),
]


def _exit_code(main: Callable[[list[str]], int], argv: list[str]) -> object:
    try:
        return main(argv)
    except SystemExit as stop:
        return stop.code


@pytest.mark.parametrize(
    ("argv", "status"),
    [
        (["--help"], 0),
        (["-h"], 0),
        (["--dry-run"], 2),
        (["--chec"], 2),
        (["check"], 2),
        (["--check", "--dry-run"], 2),
    ],
)
@pytest.mark.parametrize(("main", "arrange"), SCRIPTS)
def test_help_and_unknown_arguments_stop_before_any_work(
    main: Callable[[list[str]], int],
    arrange: Arrange,
    argv: list[str],
    status: int,
    tmp_path: Path,
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    started: Started = []
    arrange(monkeypatch, tmp_path, started)
    code = _exit_code(main, argv)
    assert started == []
    assert code == status


@pytest.mark.parametrize(("main", "arrange"), SCRIPTS)
def test_a_run_without_arguments_still_works(
    main: Callable[[list[str]], int],
    arrange: Arrange,
    tmp_path: Path,
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    started: Started = []
    arrange(monkeypatch, tmp_path, started)
    _exit_code(main, [])
    assert started != []
