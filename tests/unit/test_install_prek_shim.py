"""install.sh links the mise-managed hk into ~/.local/bin (step_hk_shim).

Git can launch hk outside an activated shell. Run the real installer step
against a fake Packslip installation and a controlled PATH.
"""

from __future__ import annotations

import os
import re
import subprocess
from pathlib import Path

import pytest
from _bash_hook import resolve_bash

ROOT = Path(__file__).resolve().parents[2]
INSTALL_SH = ROOT / "install.sh"
BASH = resolve_bash()

pytestmark = pytest.mark.skipif(
    os.name == "nt", reason="step_hk_shim runs on mac and linux only"
)


def _function(name: str) -> str:
    text = INSTALL_SH.read_text(encoding="utf-8")
    match = re.search(rf"^{name}\(\) \{{\n.*?^\}}\n", text, re.MULTILINE | re.DOTALL)
    assert match, f"install.sh has no {name}()"
    return match.group(0)


def _run(home: Path, path: str = "/usr/bin:/bin") -> subprocess.CompletedProcess[str]:
    script = "_skip_windows() { :; }\n" + _function("step_hk_shim")
    script += "DOTFILES_OS=linux\nstep_hk_shim\n"
    return subprocess.run(
        [BASH, "-c", script],
        capture_output=True,
        text=True,
        encoding="utf-8",
        errors="replace",
        env={"PATH": path, "HOME": str(home)},
        check=False,
    )


def _mise_hk(home: Path, version: str = "2.16.0") -> Path:
    """The layout mise writes: a version dir, and `latest` as a symlink to it."""
    installs = (
        home / ".local" / "share" / "mise" / "installs" / "packslip-github-com-jdx-hk"
    )
    binary = installs / version / "hk"
    binary.parent.mkdir(parents=True)
    binary.write_text("#!/bin/sh\necho hk\n", encoding="utf-8", newline="\n")
    binary.chmod(0o755)
    (installs / "latest").symlink_to(f"./{version}", target_is_directory=True)
    return binary


def test_links_hk_through_the_latest_symlink(tmp_path: Path) -> None:
    # given hk installed by mise, whose `latest` is a symlink
    binary = _mise_hk(tmp_path)

    # when the hk shim step runs
    result = _run(tmp_path)

    # then ~/.local/bin/hk points at that binary
    assert result.returncode == 0, result.stderr
    shim = tmp_path / ".local" / "bin" / "hk"
    assert shim.is_symlink(), result.stdout
    assert shim.resolve() == binary.resolve()


def test_shim_goes_through_latest_so_an_upgrade_follows(tmp_path: Path) -> None:
    # given hk installed by mise
    _mise_hk(tmp_path)

    # when the hk shim step runs
    _run(tmp_path)

    # then the link names latest/, not the version directory
    shim = tmp_path / ".local" / "bin" / "hk"
    assert "/packslip-github-com-jdx-hk/latest/" in str(shim.readlink())


def test_skips_without_a_link_when_hk_is_not_installed(tmp_path: Path) -> None:
    # given no hk under mise and none on PATH
    # when the hk shim step runs
    result = _run(tmp_path)

    # then it says so and creates nothing
    assert result.returncode == 0, result.stderr
    assert "hk not found under mise" in result.stdout
    assert not (tmp_path / ".local" / "bin" / "hk").exists()


def test_path_fallback_does_not_link_hk_to_itself(tmp_path: Path) -> None:
    binary = tmp_path / "tools" / "hk"
    binary.parent.mkdir()
    binary.write_text("#!/bin/sh\necho hk\n", encoding="utf-8", newline="\n")
    binary.chmod(0o755)
    shim = tmp_path / ".local" / "bin" / "hk"
    path = f"{shim.parent}:{binary.parent}:/usr/bin:/bin"

    for _ in range(2):
        result = _run(tmp_path, path)
        assert result.returncode == 0, result.stderr
        assert shim.resolve(strict=True) == binary.resolve()
