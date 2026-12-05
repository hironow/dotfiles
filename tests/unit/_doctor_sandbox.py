"""Run the unchanged doctor entrypoint against tools and a home under tmp_path."""

import os
import shutil
import subprocess
from collections import Counter
from pathlib import Path

from _bash_hook import resolve_bash

SCRIPTS = Path(__file__).resolve().parents[2] / "scripts"


def stub(path: Path, body: str) -> None:
    path.write_text(f"#!/bin/sh\n{body}\n", encoding="utf-8", newline="\n")
    path.chmod(0o755)


def run_doctor(
    root: Path,
    *,
    system: str = "Linux",
    release: str = "generic",
    ai: str = "echo 'OK   fixture-ai'",
    display: str = "",
) -> list[str]:
    scripts = root / "scripts"
    scripts.mkdir()
    for name in ("doctor.sh", "ps_profile_lib.sh"):
        shutil.copyfile(SCRIPTS / name, scripts / name)
    bin_dir = root / "bin"
    bin_dir.mkdir(exist_ok=True)
    # Pin these to system utilities inside the POSIX shell (Git Bash on Windows).
    for name in ("dirname", "grep", "head", "tail", "tr", "cut", "cmp"):
        stub(bin_dir / name, f'exec /usr/bin/{name} "$@"')
    for name in ("git", "podman-compose", "just", "gcloud"):
        stub(bin_dir / name, "exit 0")
    # Do not run the two unrelated checker scripts via the nested bash command.
    stub(bin_dir / "bash", "exit 0")
    stub(
        bin_dir / "uname",
        'case "$1" in -s) echo "$FIXTURE_OS";; -r) echo "$FIXTURE_RELEASE";; *) exit 1;; esac',
    )
    stub(
        bin_dir / "podman",
        'case "$1" in --version) echo "podman version 5.0";; info) echo 5.0;; *) exit 1;; esac',
    )
    stub(
        bin_dir / "uv",
        'case "$*" in\n'
        '  --version) echo "uv fixture";;\n'
        '  "run --frozen scripts/agent_hook_doctor.py") echo "OK   fixture-hooks";;\n'
        '  "run --frozen scripts/ollama_host.py --check") exit 3;;\n'
        '  "run --frozen scripts/ai_tools_check.py")\n' + ai + "\n;;\n"
        '  *) echo "unexpected fixture uv arguments" >&2; exit 2;;\nesac',
    )
    if system.startswith("MINGW"):
        # Never consult the host registry, profiles, or Windows path mappings.
        stub(bin_dir / "powershell.exe", "exit 0")
        stub(bin_dir / "cygpath", 'echo "$HOME/path"')
        stub(bin_dir / "realpath", 'echo "$HOME/path"')
    env = {k: os.environ[k] for k in ("SystemRoot", "TMP", "TEMP") if k in os.environ}
    result = subprocess.run(
        [
            resolve_bash(),
            "--noprofile",
            "--norc",
            "-c",
            (
                'export HOME="$PWD" PATH="$PWD/bin" SHELL=/bin/bash '
                'DOTFILES_PS_PROFILE="$PWD/profile" XDG_RUNTIME_DIR="$PWD"; '
                "source scripts/doctor.sh"
            ),
        ],
        cwd=root,
        check=False,
        env={
            **env,
            "FIXTURE_OS": system,
            "FIXTURE_RELEASE": release,
            "WAYLAND_DISPLAY": display,
        },
        capture_output=True,
        encoding="utf-8",
        errors="replace",
        timeout=60,
    )
    assert result.returncode == 0, result.stdout + result.stderr
    assert not result.stderr, result.stderr
    lines = result.stdout.splitlines()
    counts = Counter(line.split(" ", 1)[0] for line in lines)
    # Independently account for every emitted finding. A checker that prints a
    # line but forgets to increment (or increments the wrong counter) must fail.
    assert lines[-1] == "Doctor summary: " + " ".join(
        f"{level.lower()}={counts[level]}" for level in ("OK", "WARN", "ERR", "INFO")
    )
    return lines
