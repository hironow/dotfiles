import os
import re
import shutil
import subprocess
from pathlib import Path

import pytest

DOCKERFILE = Path(__file__).resolve().parents[1] / "a2a-inspector" / "Dockerfile"


def test_source_stage_checks_out_the_requested_commit(tmp_path: Path) -> None:
    """Run the source stage's command with a local upstream and a non-tip SHA."""
    shell = shutil.which("sh")
    if shell is None:
        pytest.skip("the Dockerfile's source stage uses sh")
    upstream = tmp_path / "upstream"
    upstream.mkdir()
    env = {
        **os.environ,
        "GIT_CONFIG_NOSYSTEM": "1",
        "GIT_CONFIG_GLOBAL": os.devnull,
        "GIT_TERMINAL_PROMPT": "0",
        "GIT_ALLOW_PROTOCOL": "file",
    }

    def git(*args: str, cwd: Path = upstream) -> str:
        return subprocess.run(
            ["git", *args],
            cwd=cwd,
            env=env,
            check=True,
            capture_output=True,
            text=True,
            encoding="utf-8",
            errors="replace",
            timeout=15,
        ).stdout.strip()

    git("init", "-q", "--template=")
    git("config", "user.email", "source@example.invalid")
    git("config", "user.name", "Inspector source fixture")
    marker = upstream / "marker"
    marker.write_text("requested\n", encoding="utf-8")
    git("add", "marker")
    git("commit", "-qm", "requested")
    requested = git("rev-parse", "HEAD")
    marker.write_text("later\n", encoding="utf-8")
    git("commit", "-qam", "later")

    dockerfile = DOCKERFILE.read_text(encoding="utf-8")
    stages = re.split(r"(?m)^FROM[ \t]+", dockerfile)
    (source_stage,) = [
        stage for stage in stages[1:] if re.match(r"[^\n]+ AS source\n", stage)
    ]
    instructions = [
        line for line in source_stage.splitlines() if not line.lstrip().startswith("#")
    ]
    (command,) = re.findall(
        r"(?m)^RUN[ \t]+(.+)$", "\n".join(instructions).replace("\\\n", "")
    )
    checkout = tmp_path / "checkout"
    checkout.mkdir()
    done = subprocess.run(
        [shell, "-c", command],
        cwd=checkout,
        env={
            **env,
            "A2A_INSPECTOR_REPO": upstream.as_uri(),
            "A2A_INSPECTOR_REF": requested,
        },
        capture_output=True,
        text=True,
        encoding="utf-8",
        errors="replace",
        timeout=30,
        check=False,
    )
    assert done.returncode == 0, done.stderr
    assert git("rev-parse", "HEAD", cwd=checkout / "repo") == requested
    assert (checkout / "repo" / "marker").read_text(encoding="utf-8") == "requested\n"
