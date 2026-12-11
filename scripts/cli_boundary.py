"""Run repo-lint's narrow import preflight before its package boundary checker.

The caller supplies an administrator-approved SHA-256, never one discovered
from the binary under inspection. The preflight is a separately built native
repo-lint executable, not a command loaded from the snapshot.
"""

from __future__ import annotations

import hashlib
import os
import shutil
import stat
import subprocess
import tempfile
from pathlib import Path


def _snapshot(source: Path, destination: Path) -> None:
    mode = source.lstat().st_mode
    if source.is_junction() or stat.S_ISLNK(mode):
        raise ValueError(f"not a snapshot input: {source}")
    if stat.S_ISDIR(mode):
        destination.mkdir(mode=0o700, parents=True)
        for entry in source.iterdir():
            # Neither VCS records nor agent state is a Go package input.
            if entry.name not in {".git", ".pi"}:
                _snapshot(entry, destination / entry.name)
    elif stat.S_ISREG(mode):
        shutil.copyfile(source, destination)
    else:
        raise ValueError(f"not a snapshot input: {source}")


def check_repo_lint(
    module: Path, preflight: Path, checker: Path, trusted_digest: str, go: Path
) -> int:
    """Return the first failed gate's status. A setup error raises before launch."""
    if not all(p.is_absolute() for p in (preflight, checker, go)):
        raise ValueError("checker, preflight and go paths must be absolute")
    with tempfile.TemporaryDirectory(prefix="repo-lint-gate-") as tmp:
        private = Path(tmp)
        root = private / "snapshot"
        captured = root / "tools" / "repo-lint"
        _snapshot(module, captured)
        binary = private / ("checker.exe" if os.name == "nt" else "checker")
        _snapshot(checker, binary)
        with binary.open("rb") as handle:
            if hashlib.file_digest(handle, "sha256").hexdigest() != trusted_digest:
                raise ValueError("core-shell checker digest mismatch")
        binary.chmod(0o700)
        env = {
            **os.environ,
            "GOENV": "off",
            "GOWORK": "off",
            "GOFLAGS": "-mod=readonly",
            "GOPROXY": "off",
            "GOTOOLCHAIN": "local",
            "GOOS": "linux",
            "GOARCH": "amd64",
        }
        pre = subprocess.run(
            [preflight, "--check-core-imports", "--root", root],
            cwd=root,
            env=env,
            check=False,
        )
        if pre.returncode != 0:
            return pre.returncode
        return subprocess.run(
            [
                binary,
                "-go",
                go,
                "-module",
                captured,
                "-core",
                "./internal/rules",
                "-core",
                "./internal/jsonc",
                "-shell",
                ".",
                "-shell",
                "./internal/load",
                "-allow-import",
                "go/version",
                "-allow-import",
                "html",
                "-decisions",
                captured / "shell-decisions.txt",
            ],
            cwd=root,
            env=env,
            check=False,
        ).returncode
