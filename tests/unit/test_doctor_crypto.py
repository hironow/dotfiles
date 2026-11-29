"""just doctor runs the crypto doctor and cannot pass silently when it fails."""

import re
import sys
from pathlib import Path

import pytest
from _bash_hook import run_bash

ROOT = Path(__file__).resolve().parents[2]
# doctor.sh runs `crypto-doctor.exe` under Git Bash (uname MINGW*/MSYS*/CYGWIN*),
# and run_bash picks Git Bash on native Windows, which runs a shebang script
# even when its name ends in .exe.
CRYPTO_DOCTOR_NAME = "crypto-doctor.exe" if sys.platform == "win32" else "crypto-doctor"


def _run(
    tmp_path: Path, output: str | None, rc: int = 0, body: str | None = None
) -> str:
    text = (ROOT / "scripts" / "doctor.sh").read_text(encoding="utf-8")
    helpers = re.search(r"(?ms)^log_ok\(\).*?^has\(\).*?$", text)
    block = re.search(
        r"(?ms)^# Crypto keys and post-quantum readiness:.*?(?=^# --- end crypto keys ---)",
        text,
    )
    assert helpers and block, "doctor must run the crypto doctor"
    scripts = tmp_path / "scripts"
    scripts.mkdir()
    if body is None and output is not None:
        body = (
            "printf '%s\\n' '" + output.replace("'", "'\"'\"'") + "'\n" + f"exit {rc}\n"
        )
    if body is not None:
        binary = tmp_path / "output" / "crypto-doctor" / CRYPTO_DOCTOR_NAME
        binary.parent.mkdir(parents=True)
        binary.write_text("#!/bin/sh\n" + body, encoding="utf-8", newline="\n")
        binary.chmod(0o755)
    harness = scripts / "doctor.sh"
    harness.write_text(
        helpers[0]
        + "\nok=0; warn=0; err=0; info=0\n"
        + block[0]
        + '\necho "counts $ok $warn $err"\necho "info $info"\n',
        encoding="utf-8",
        newline="\n",
    )
    result = run_bash(
        harness, cwd=tmp_path, capture_output=True, text=True, check=False
    )
    assert result.returncode == 0, result.stderr
    return result.stdout


def test_a_missing_binary_asks_for_a_build(tmp_path: Path) -> None:
    out = _run(tmp_path, None)
    assert "WARN crypto-build" in out
    assert "just crypto-doctor-build" in out
    assert "counts 0 1 0" in out


@pytest.mark.parametrize(
    ("output", "rc", "counts", "info"),
    [
        ("OK   crypto-baseline - fresh\nINFO crypto-premise - ECC", 0, "1 0 0", "1"),
        (
            "OK   crypto-baseline - fresh\nWARN crypto-ssh-key - ~/.ssh/a.pub (RSA)",
            1,
            "1 1 0",
            "0",
        ),
        ("ERR  crypto-home - no home", 2, "0 0 1", "0"),
    ],
)
def test_findings_are_counted(
    tmp_path: Path, output: str, rc: int, counts: str, info: str
) -> None:
    out = _run(tmp_path, output, rc)
    assert "counts " + counts in out
    assert "info " + info in out
    assert "WARN crypto-check" not in out


def test_a_stale_source_is_one_build_warning(tmp_path: Path) -> None:
    """crypto-doctor --source warns crypto-build (exit 1) and reports nothing else."""
    out = _run(
        tmp_path, "WARN crypto-build - stale binary: run just crypto-doctor-build", 1
    )
    assert "WARN crypto-build" in out
    assert "counts 0 1 0" in out


@pytest.mark.parametrize(
    ("output", "rc"),
    [
        ("", 0),
        ("bad protocol", 0),
        ("OK   crypto-baseline - fresh", 139),
        ("OK   crypto-baseline - fresh", 2),
        ("ERR  crypto-home - no home", 0),
        ("INFO crypto-premise - ECC", 0),
    ],
)
def test_crash_empty_or_inconsistent_results_are_unverified(
    tmp_path: Path, output: str, rc: int
) -> None:
    out = _run(tmp_path, output, rc)
    assert "WARN crypto-check" in out
    assert "counts 0 1 0" in out


# A binary from before --summary and --source rejects them with exactly this
# line and exit 2 (tools/crypto-doctor/main.go). That is a stale build, not a
# finding: doctor asks for a rebuild instead of counting an ERR (which would
# make just doctor exit 1).
OLD_BINARY = (
    'case " $* " in *" --summary "*|*" --source "*)\n'
    "  printf '%s\\n' 'ERR  crypto-arguments - usage: crypto-doctor [--home <dir>] [--json] [--probe]'\n"
    "  exit 2 ;;\n"
    "esac\n"
    "printf '%s\\n' 'OK   crypto-baseline - fresh'\n"
)


def test_an_old_binary_asks_for_a_rebuild(tmp_path: Path) -> None:
    out = _run(tmp_path, None, body=OLD_BINARY)
    assert "WARN crypto-build" in out
    assert "counts 0 1 0" in out
    assert "ERR  crypto-arguments" not in out


def test_doctor_asks_for_the_summary_with_the_source(tmp_path: Path) -> None:
    binary = (
        'case " $* " in *" --summary "*)\n'
        '  case " $* " in *" --source "*/tools/crypto-doctor" "*)\n'
        "    printf '%s\\n' 'OK   crypto-baseline - summary'\n"
        "    exit 0 ;;\n"
        "  esac ;;\n"
        "esac\n"
        "printf '%s\\n' 'OK   crypto-baseline - full'\n"
    )
    out = _run(tmp_path, None, body=binary)
    assert "OK   crypto-baseline - summary" in out
    assert "counts 1 0 0" in out
