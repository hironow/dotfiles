"""A WSL call that gives no answer is reported as not checked; doctor keeps going."""

from pathlib import Path

import pytest
from _doctor_sandbox import run_doctor, stub

NATIVE_WINDOWS = "MINGW64_NT-10.0-26100"
# wsl.exe exits 127 when it cannot open a session (WSAETIMEDOUT).
TIMED_OUT = "echo 'Wsl/Service/WSAETIMEDOUT'; exit 127"
NOT_CHECKED = "INFO wsl-ext4-Ubuntu - '/' not checked: wsl.exe gave no answer"


def _probe_lines(tmp_path: Path, *, listing: str, probe: str) -> list[str]:
    bin_dir = tmp_path / "bin"
    bin_dir.mkdir()
    stub(
        bin_dir / "wsl.exe",
        f'case "$*" in\n  *--running*) {listing};;\n  *) {probe};;\nesac',
    )
    lines = run_doctor(tmp_path, system=NATIVE_WINDOWS)
    return [line for line in lines if " wsl-ext4" in line]


@pytest.mark.parametrize(
    "probe",
    [
        TIMED_OUT,
        # The distro stopped between the list and the probe.
        "exit 1",
        # A probe that succeeds with no output.
        "exit 0",
    ],
)
def test_an_unanswered_probe_is_not_checked(tmp_path: Path, probe: str) -> None:
    assert _probe_lines(tmp_path, listing="echo Ubuntu", probe=probe) == [NOT_CHECKED]


def test_an_unreadable_list_is_not_checked(tmp_path: Path) -> None:
    assert _probe_lines(tmp_path, listing=TIMED_OUT, probe="exit 99") == [
        "INFO wsl-ext4 - not checked: wsl.exe could not list the running distros"
    ]


def test_no_running_distro_says_nothing(tmp_path: Path) -> None:
    assert _probe_lines(tmp_path, listing="exit 0", probe="exit 99") == []


@pytest.mark.parametrize(
    ("root", "line"),
    [
        ("ext4 rw,relatime,errors=remount-ro", "OK   wsl-ext4-Ubuntu - '/' is ext4 rw"),
        (
            "ext4 ro,relatime",
            "WARN wsl-ext4-Ubuntu - '/' is 'ext4 ro,relatime' — read-only fallback (ext4 corruption?)",
        ),
    ],
)
def test_a_readable_root_is_still_judged(tmp_path: Path, root: str, line: str) -> None:
    assert _probe_lines(tmp_path, listing="echo Ubuntu", probe=f"echo '{root}'") == [
        line
    ]
