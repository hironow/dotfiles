"""Every gate job fails when any job it needs did not succeed.

A gate gathers the results of the jobs it `needs` and is the one required
check for them, so a gate that ignores one result lets that job fail unseen.
This runs each gate's own script, the way GitHub's bash runs it, once with
every needed job passing and once for each needed job that failed or was
skipped. The commit queue leaves out the checks that a change does not need, so
its choice runs too, on a small repository for each kind of change.
"""

from __future__ import annotations

import os
import re
import subprocess
import textwrap
from pathlib import Path

import pytest
from _bash_hook import resolve_bash

ROOT = Path(__file__).resolve().parents[2]
WORKFLOWS = sorted((ROOT / ".github/workflows").glob("*.yaml"))
NEED_RESULT = re.compile(r"\$\{\{\s*needs\.([A-Za-z0-9_-]+)\.result\s*\}\}")


def _jobs(text: str) -> dict[str, str]:
    body = text.split("\njobs:\n", 1)[1]
    parts = re.split(r"(?m)^  ([A-Za-z0-9_-]+):\n", body)
    return dict(zip(parts[1::2], parts[2::2], strict=True))


def _block(lines: list[str], start: int) -> list[str]:
    """The lines indented deeper than lines[start], up to the first that is not."""
    indent = len(lines[start]) - len(lines[start].lstrip())
    out = []
    for line in lines[start + 1 :]:
        if line.strip() and len(line) - len(line.lstrip()) <= indent:
            break
        out.append(line)
    return out


def _gate(job: str) -> tuple[list[str], str, str] | None:
    """A gate's needed jobs, its RESULTS template, and the script that reads it."""
    needs = re.search(r"(?m)^    needs: \[([^\]]*)\]$", job)
    if not needs:
        return None
    lines = job.splitlines()
    at = next(i for i, line in enumerate(lines) if re.match(r"\s+RESULTS:", line))
    value = lines[at].split("RESULTS:", 1)[1].strip()
    if value in {">-", ">", "|"}:
        value = " ".join(line.strip() for line in _block(lines, at) if line.strip())
    run = next(
        i for i in range(at, len(lines)) if re.match(r"\s+run: \|\s*$", lines[i])
    )
    script = textwrap.dedent("\n".join(_block(lines, run)))
    return [n.strip() for n in needs.group(1).split(",")], value, script


# Needs several jobs but judges none: it only reports that the run has ended. Any
# other job that needs several must read their results, or this file fails to load.
NOT_A_GATE = {("tbd-queue.yaml", "tell-end")}

GATES = [
    pytest.param(*gate, id=f"{path.name}:{name}")
    for path in WORKFLOWS
    for name, job in _jobs(path.read_text(encoding="utf-8")).items()
    if (path.name, name) not in NOT_A_GATE and (gate := _gate(job))
]


def _run(script: str, results: str, **env: str) -> int:
    # Git Bash on native Windows, never the WSL launcher in System32
    # (docs/runbook/windows-host.md); the scripts use bash builtins only.
    done = subprocess.run(
        [resolve_bash(), "--noprofile", "--norc", "-eo", "pipefail", "-c", script],
        env={**os.environ, "RESULTS": results, **env},
        capture_output=True,
        text=True,
        encoding="utf-8",
        errors="replace",
        timeout=30,
        check=False,
    )
    return done.returncode


def _results(template: str, outcome: dict[str, str]) -> str:
    return NEED_RESULT.sub(lambda m: outcome.get(m.group(1), "success"), template)


def test_there_are_gates_to_check() -> None:
    assert len(GATES) >= 4


@pytest.mark.parametrize(("needs", "template", "script"), GATES)
def test_a_gate_passes_only_when_every_needed_job_succeeded(
    needs: list[str], template: str, script: str
) -> None:
    # given every needed job succeeded, when the gate runs, then it passes
    assert _run(script, _results(template, {})) == 0
    for job in needs:
        for outcome in ("failure", "skipped", "cancelled"):
            # given one needed job did not succeed, then the gate fails
            results = _results(template, {job: outcome})
            assert _run(script, results) != 0, f"{job}={outcome} passed the gate"


QUEUE = _jobs((ROOT / ".github/workflows/tbd-queue.yaml").read_text(encoding="utf-8"))
SELECTED = "test-emulators"


def test_the_queue_accepts_a_skip_only_for_a_check_the_change_does_not_need() -> None:
    gate = _gate(QUEUE["build"])
    assert gate
    needs, template, script = gate
    skipped = _results(template, {SELECTED: "skipped"})
    # given the change does not need the check, when it is skipped, then the gate passes
    assert _run(script, skipped, NOT_NEEDED=SELECTED) == 0
    # given the change needs the check, then the same skip fails
    assert _run(script, skipped, NOT_NEEDED="") != 0
    # given the check ran after all and failed, then the gate fails
    failed = _results(template, {SELECTED: "failure"})
    assert _run(script, failed, NOT_NEEDED=SELECTED) != 0
    # given a check that every change needs, then no choice excuses its skip
    always = next(need for need in needs if need != SELECTED)
    others = _results(template, {always: "skipped"})
    assert _run(script, others, NOT_NEEDED=SELECTED) != 0


def _git(repo: Path, *args: str) -> None:
    who = ["-c", "user.name=t", "-c", "user.email=t@example.com"]
    subprocess.run(
        ["git", *who, "-c", "commit.gpgsign=false", "-c", "core.hooksPath=", *args],
        cwd=repo,
        check=True,
        capture_output=True,
        timeout=30,
    )


def _commit(repo: Path, path: str, text: str) -> None:
    (repo / path).parent.mkdir(parents=True, exist_ok=True)
    (repo / path).write_text(text, encoding="utf-8")
    _git(repo, "add", "-A")
    _git(repo, "commit", "-m", path)


def _not_needed(repo: Path) -> set[str]:
    """The checks that the queue leaves out for the change at the repository's HEAD."""
    lines = QUEUE["changed-paths"].splitlines()
    run = next(i for i, line in enumerate(lines) if re.match(r"\s+run: \|\s*$", line))
    output = repo.parent / "output"
    subprocess.run(
        [resolve_bash(), "--noprofile", "--norc", "-eo", "pipefail", "-c"]
        + [textwrap.dedent("\n".join(_block(lines, run)))],
        cwd=repo,
        env={
            **os.environ,
            "GITHUB_OUTPUT": str(output),
            "GITHUB_STEP_SUMMARY": str(repo.parent / "summary"),
        },
        check=True,
        timeout=30,
    )
    key, _, value = output.read_text(encoding="utf-8").strip().partition("=")
    assert key == "not-needed"
    return set(value.split())


@pytest.fixture
def repo(tmp_path: Path) -> Path:
    """main moved on in emulator/ after the change left it."""
    root = tmp_path / "repo"
    root.mkdir()
    _git(root, "init", "-q", "-b", "main")
    _commit(root, "emulator/kept.py", "1\n")
    _git(root, "branch", "change")
    _commit(root, "emulator/later.py", "1\n")
    _git(root, "update-ref", "refs/remotes/origin/main", "main")
    _git(root, "switch", "-q", "change")
    return root


@pytest.mark.parametrize(
    ("path", "needed"),
    [
        ("emulator/src/app.py", "test-emulators"),
        ("telemetry/compose.yaml", "test-emulators"),
        (".devcontainer/ci-bootstrap.sh", "test-emulators"),
        ("emulator/docs/guide.md", None),
        ("emulator/docs/GUIDE.MD", None),
        ("telemetry/docs/guide.md", None),
        ("telemetry/README.MD", "test-emulators"),
        ("scripts/other.ps1", None),
    ],
)
def test_the_queue_leaves_out_only_the_checks_a_change_does_not_need(
    repo: Path, path: str, needed: str | None
) -> None:
    _commit(repo, path, "1\n")
    assert _not_needed(repo) == {SELECTED} - {needed}


@pytest.mark.parametrize(
    ("first", "expected"),
    [
        ("docs/adr/0123-example.md", "decision documents only"),
        ("docs/generated/guide.md", "other or unknown"),
        ("tests/input.md", "other or unknown"),
        ("scripts/tool.go", "other or unknown"),
    ],
)
def test_decision_timing_uses_the_whole_change_without_excusing_checks(
    repo: Path, first: str, expected: str
) -> None:
    _commit(repo, first, "1\n")
    _commit(repo, "docs/adr/README.md", "2\n")
    _commit(repo, "docs/decision-queue.md", "3\n")
    assert _not_needed(repo) == {SELECTED}
    summary = (repo.parent / "summary").read_text(encoding="utf-8")
    assert summary.strip() == f"Queue inputs: {expected}"


def test_the_queue_looks_at_every_commit_of_a_change_and_at_removed_files(
    repo: Path,
) -> None:
    (repo / "emulator/kept.py").unlink()
    _git(repo, "commit", "-am", "remove")
    _commit(repo, "docs/note.md", "1\n")
    assert _not_needed(repo) == set()
