"""Git ignore behavior for local telemetry credentials."""

from __future__ import annotations

import subprocess
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]


def test_env_files_next_to_the_compose_file_stay_untracked() -> None:
    # podman-compose reads telemetry/.env; upstream puts OTLP auth headers there.
    result = subprocess.run(
        ["git", "check-ignore", "telemetry/.env", "telemetry/.env.local"],
        cwd=ROOT,
        capture_output=True,
        text=True,
        encoding="utf-8",
        errors="replace",
        check=False,
    )
    assert result.stdout.split() == ["telemetry/.env", "telemetry/.env.local"]
