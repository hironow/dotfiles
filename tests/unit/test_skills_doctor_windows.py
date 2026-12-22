"""The skills doctor's own Go tests, on native Windows.

`just go-test` runs them on Linux in CI. The doctor also follows Windows
junctions and judges drive paths, and only Windows can show that this works.
"""

import shutil
import subprocess
import sys
from pathlib import Path

import pytest

MODULE = Path(__file__).resolve().parents[2] / "tools/skills-doctor"


@pytest.mark.skipif(sys.platform != "win32", reason="just go-test covers this system")
def test_the_go_tests_pass_on_windows() -> None:
    go = shutil.which("go")
    assert go, "the skills doctor's tests require Go on PATH"
    result = subprocess.run(
        [go, "test", "-short", "-count=1", "./..."],
        cwd=MODULE,
        capture_output=True,
        text=True,
        encoding="utf-8",
        errors="replace",
        check=False,
    )
    assert result.returncode == 0, result.stdout + result.stderr
