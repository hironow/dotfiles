"""Which targets the core/shell gate judges, and what it reports (docs/cli-gates.md).

The checker is a stand-in here, and the checkout one of the test's own.
"""

from __future__ import annotations

import hashlib
import importlib
import subprocess
from pathlib import Path

import pytest

ROOT = Path(__file__).resolve().parents[2]


@pytest.fixture
def gate(monkeypatch, tmp_path):
    """The script with three small targets, all green."""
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
    for check in ("check_python", "check_packages", "check_repo_lint"):
        monkeypatch.setattr(gate, check, lambda *_: 0)
    return gate


def _red(capsys) -> list[str]:
    lines = capsys.readouterr().out.splitlines()
    return [line for line in lines if line.startswith("RED ")]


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
        ValueError("digest mismatch"),
        FileNotFoundError("no decision list"),
        SyntaxError("a core does not parse"),
        subprocess.CalledProcessError(1, ["go", "list"]),
    ],
    ids=lambda failure: type(failure).__name__,
)
def test_a_platform_that_cannot_be_judged_is_red_and_hides_no_other(
    gate, monkeypatch, capsys, failure
):
    def check(target, *_, platform):
        if target.module == "tools/beta" and platform == ("linux", "amd64"):
            raise failure
        return int(platform[0] == "windows")

    monkeypatch.setattr(gate, "check_packages", check)
    monkeypatch.setattr(gate, "check_repo_lint", lambda *_: 2)

    assert gate.run("check", 1) == 1

    assert _red(capsys) == [
        f"RED tools/beta linux/amd64: not judged: {failure}",
        "RED tools/beta windows/amd64: exit 1",
        "RED tools/repo-lint: exit 2",
    ]
