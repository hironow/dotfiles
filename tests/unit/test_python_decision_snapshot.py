"""Run the same isolated imports as the Python mutation runner."""

import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]


def test_python_decisions_run_without_checkout_imports(tmp_path, monkeypatch):
    monkeypatch.syspath_prepend(str(ROOT / "scripts"))
    import cli_boundary as gate

    snapshot = tmp_path / "snapshot"
    gate.stage_python(snapshot)
    assert not list(snapshot.rglob("*.pyc"))
    for name in ("conftest.py", "_checkout_guard.py"):
        assert (snapshot / "tests/unit" / name).is_file()
    subprocess.run(
        [
            sys.executable,
            "-I",
            "-B",
            "-m",
            "pytest",
            "-q",
            "-p",
            "no:cacheprovider",
            "tests/unit",
        ],
        cwd=snapshot,
        env=gate.python_env(),
        check=True,
    )
