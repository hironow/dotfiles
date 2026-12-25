"""The doctor line protocol, as a Python checker writes it.

Every checker prints `LEVEL name - detail` (LEVEL padded to four) and exits 1
on a WARN; doctor reads the lines. doctor_lines holds the format, and these pin
the exact bytes.
"""

import sys
from pathlib import Path

import pytest

sys.path.insert(0, str(Path(__file__).resolve().parents[2] / "scripts"))

import doctor_lines


@pytest.mark.parametrize(
    ("line", "text"),
    [
        (("OK", "rtk", "0.50.0 via mise"), "OK   rtk - 0.50.0 via mise"),
        (("WARN", "codex-hooks", "x - y"), "WARN codex-hooks - x - y"),
        (("ERR", "a", ""), "ERR  a - "),
        (("INFO", "ca-coverage", "scope"), "INFO ca-coverage - scope"),
    ],
)
def test_a_line_prints_as_doctor_counts_it(line: doctor_lines.Line, text: str) -> None:
    assert doctor_lines.fmt(line) == text


@pytest.mark.parametrize(
    ("levels", "failed"),
    [
        (["OK", "OK"], False),
        (["OK", "WARN"], True),
        (["ERR"], True),
        ([], False),
        # INFO is a caveat or a fact, never a failure.
        (["OK", "INFO"], False),
        (["INFO"], False),
    ],
)
def test_a_warn_or_err_is_a_failure(levels: list[str], failed: bool) -> None:
    assert doctor_lines.failed([(level, "n", "d") for level in levels]) is failed
