"""Check Podman provider behavior and the uv age check's recipe coverage."""

import re
import subprocess
from pathlib import Path

import pytest
from _zsh_startup import run_zsh

ROOT = Path(__file__).resolve().parents[2]


@pytest.mark.parametrize("docker_host", [None, "unix:///operator-selected.sock"])
def test_shell_provider_preserves_engine_selection(
    tmp_path: Path, docker_host: str | None
) -> None:
    output = run_zsh(
        tmp_path,
        r"""
source "$1"
print -r -- "$PODMAN_COMPOSE_PROVIDER|${DOCKER_HOST-unset}"
""",
        docker_host=docker_host,
    )
    assert output.strip() == f"podman-compose|{docker_host or 'unset'}"


def _tracked_uv_projects() -> list[str]:
    return sorted(
        subprocess.run(
            ["git", "ls-files", "*pyproject.toml"],
            cwd=ROOT,
            capture_output=True,
            text=True,
            encoding="utf-8",
            errors="replace",
            check=True,
        ).stdout.split()
    )


def test_every_exclude_newer_check_lists_each_tracked_uv_project() -> None:
    justfile = (ROOT / "justfile").read_text(encoding="utf-8")
    calls = re.findall(r"check_uv_exclude_newer\.py ([^\n]+)", justfile)
    assert calls
    for call in calls:
        assert sorted(call.split()) == _tracked_uv_projects()
