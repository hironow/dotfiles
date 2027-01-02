"""Exercise the local endpoint checks without accessing the shared Podman stack."""

import os
import socket
import subprocess
from pathlib import Path

from _bash_hook import resolve_bash

ROOT = Path(__file__).resolve().parents[2]
PORTS = [
    "FIREBASE_UI",
    "BIGTABLE",
    "SPANNER_GRPC",
    "PGADAPTER",
    "NEO4J_HTTP",
    "ELASTICSEARCH",
    "QDRANT_REST",
    "A2A_INSPECTOR",
    "MCP_INSPECTOR",
    "MLFLOW",
    "POSTGRES",
]


def test_closed_emulator_is_reported_as_unreachable(tmp_path: Path) -> None:
    with socket.socket() as closed:
        closed.bind(("127.0.0.1", 0))
        port = str(closed.getsockname()[1])
        env = {
            key: os.environ[key] for key in ("PATH", "SystemRoot") if key in os.environ
        }
        env.update({f"{name}_PORT": port for name in PORTS})
        env["HOME"] = str(tmp_path)
        result = subprocess.run(
            [
                resolve_bash(),
                "-c",
                (
                    "podman() { :; }\nnc() { :; }\n"
                    'curl() { command curl -q --max-time 0.25 "$@"; }\n'
                    "source emulator/scripts/check-status.sh"
                ),
            ],
            cwd=ROOT,
            env=env,
            capture_output=True,
            encoding="utf-8",
            timeout=30,
            check=True,
        )
    firebase = next(
        row for row in result.stdout.splitlines() if row.startswith("Firebase UI")
    )
    assert firebase.endswith("no response")
    assert "HTTP 000" not in result.stdout
    assert "PostgreSQL" in result.stdout
