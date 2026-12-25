"""Run the built Jev binary for the doctor's checks that are still Python."""

import os
import subprocess
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
BUILD = "just jev-build"


class JevMissing(RuntimeError):
    """The binary is not built: say how to get it, never guess its answer."""


def binary() -> Path:
    """The built Jev binary, whatever this OS calls it."""
    for name in ("jev", "jev.exe"):
        path = ROOT / "output/jev" / name
        if path.is_file():
            return path
    raise JevMissing(f"{ROOT / 'output/jev/jev'} is missing; run {BUILD}")


def run(*args: str) -> str:
    """One Jev command, its output as text. A refusal keeps Jev's own reason:
    the judgement is made once, in Go, and said once, here."""
    done = subprocess.run(
        [str(binary()), *args],
        check=False,
        capture_output=True,
        encoding="utf-8",
        errors="replace",
        env=os.environ.copy(),
    )
    if done.returncode != 0:
        raise ValueError(done.stderr.strip() or f"jev {' '.join(args)} failed")
    return done.stdout
