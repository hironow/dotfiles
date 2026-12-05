"""The dedicated Podman Compose provider preserves the selected engine."""

from pathlib import Path

import pytest
from _zsh_startup import run_zsh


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
