"""The doctor reports whether the AI check ran and counts its findings."""

from pathlib import Path

from _doctor_sandbox import run_doctor


def test_a_check_that_cannot_run_warns(tmp_path: Path) -> None:
    lines = run_doctor(tmp_path, ai="echo 'error: Failed to fetch' >&2\nexit 2")
    assert "WARN ai-tools - check did not run (exit 2): error: Failed to fetch" in lines


def test_the_checks_lines_are_counted(tmp_path: Path) -> None:
    lines = run_doctor(
        tmp_path, ai="echo 'OK   rtk - 0.50.0 via mise'\necho 'WARN jev-key - none'"
    )
    assert lines.count("OK   rtk - 0.50.0 via mise") == 1
    assert lines.count("WARN jev-key - none") == 1
    assert not any(line.startswith("WARN ai-tools") for line in lines)
