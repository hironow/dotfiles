"""Ask the Jev binary the EGM questions, so no judgement is written twice.

The EGM pin, the release deploy resolved and what a complete bundle must hold
live in Go (tools/jev/internal/piagent). The plugin installers that are still
Python call this module instead of keeping a copy of any of it.
"""

import json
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


def egm_release() -> dict[str, str]:
    """The EGM release in force: its tag, commit, where it came from
    ("deploy" or "pinned") and the bundle's path inside a Pi home."""
    return json.loads(run("pi", "egm-release", "--json"))


def deploy_egm_release() -> tuple[str, str] | None:
    """The release deploy resolved, or None when deploy resolved none."""
    release = egm_release()
    if release["from"] != "deploy":
        return None
    return release["tag"], release["commit"]


def egm_relative() -> Path:
    """Where an installed EGM bundle sits inside a Pi home."""
    return Path(egm_release()["relative"])


def verify_egm(root: Path) -> None:
    """Accept only the approved complete checkout."""
    done = subprocess.run(
        [str(binary()), "pi", "verify-egm", str(root)],
        check=False,
        capture_output=True,
        encoding="utf-8",
        errors="replace",
        env=os.environ.copy(),
    )
    if done.returncode != 0:
        raise RuntimeError(
            done.stderr.strip() or f"jev pi verify-egm failed for {root}"
        )
