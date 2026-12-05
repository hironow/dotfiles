"""Kernel findings are advisory: they never make the full doctor exit nonzero."""

import shlex
import sys
from pathlib import Path

import pytest
from _doctor_sandbox import run_doctor, stub


def _run(tmp_path: Path, output: str | None, rc: int = 0) -> list[str]:
    windows = sys.platform == "win32"
    receipt = tmp_path / "kernel-called"
    if output is not None:
        binary = (
            tmp_path
            / "output/kernel-doctor"
            / ("kernel-doctor.exe" if windows else "kernel-doctor")
        )
        binary.parent.mkdir(parents=True)
        stub(
            binary,
            '[ "$#" = 2 ] && [ "$1" = --source ] && [ "$2" = "$PWD/tools/kernel-doctor" ] || exit 99\n'
            ': > "$HOME/kernel-called"\n'
            f"printf '%s\\n' {shlex.quote(output)}\nexit {rc}",
        )
    lines = run_doctor(tmp_path, system="MINGW64_NT" if windows else "Linux")
    assert receipt.exists() == (output is not None)
    return [line for line in lines if " kernel-" in line]


def test_missing_checker_is_not_a_clean_scan(tmp_path: Path) -> None:
    (warning,) = _run(tmp_path, None)
    assert (
        warning.startswith("WARN kernel-build - ")
        and "just kernel-doctor-build" in warning
    )


@pytest.mark.parametrize(
    ("output", "rc"),
    [
        ("OK   kernel-scope - 6.6.159", 0),
        ("OK   kernel-a - b\nWARN kernel-c - d", 1),
        ("WARN kernel-version-x - unverified-vendor", 1),
    ],
)
def test_findings_are_counted(tmp_path: Path, output: str, rc: int) -> None:
    assert _run(tmp_path, output, rc) == output.splitlines()


@pytest.mark.parametrize(
    ("output", "rc"),
    [
        ("", 0),
        ("bad protocol", 0),
        ("OK   kernel-a - b", 139),
        ("OK   kernel-a - b", 2),
        ("WARN kernel-a - b", 0),
        ("ERR  kernel-a - b", 2),
        ("OK   kernel-a - b\nERR  kernel-c - d", 2),
    ],
)
def test_inconsistent_results_are_unverified_and_never_fatal(
    tmp_path: Path, output: str, rc: int
) -> None:
    (warning,) = _run(tmp_path, output, rc)
    assert warning.startswith("WARN kernel-check - ")


def test_an_err_never_reaches_doctors_error_count(tmp_path: Path) -> None:
    (warning,) = _run(tmp_path, "ERR  kernel-coverage - something is badly wrong", 2)
    assert warning.startswith("WARN kernel-check - ")


def test_the_coverage_caveat_is_info_not_a_warning(tmp_path: Path) -> None:
    output = "OK   kernel-scope - 6.6.159\nINFO kernel-coverage - caveat"
    assert _run(tmp_path, output) == output.splitlines()
