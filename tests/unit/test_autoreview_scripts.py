"""Unit tests for the autoreview plugin's loop-control scripts.

`plugins/autoreview/scripts/next-target.sh` picks the next (category, file)
for a review iteration from review-config.yaml + review-results.tsv and
retires categories that hit a cap (iteration cap, consecutive stalls,
keep/revert oscillation). `plugins/autoreview/scripts/parse-results.py`
summarizes review-results.tsv as JSON. Both replace arithmetic the reviewer
agent used to do by hand from prose, so these tests pin the decision rules
the prose used to state (skills/review-loop/references/decision-logic.md).
"""

from __future__ import annotations

import json
import os
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path

import pytest
from _bash_hook import bash_path, run_bash

REPO = Path(__file__).resolve().parents[2]
SCRIPTS = REPO / "plugins" / "autoreview" / "scripts"
NEXT_TARGET = SCRIPTS / "next-target.sh"
PARSE_RESULTS = SCRIPTS / "parse-results.py"

HEADER = "commit\tmode\tcategory\tfile\tfindings_before\tfindings_after\tstatus\tdescription\n"

pytestmark = pytest.mark.skipif(
    shutil.which("bash") is None,
    reason="next-target.sh needs bash on PATH",
)


def _config(
    categories: list[str],
    max_iter: int = 3,
    max_stall: int = 2,
    block_style: bool = False,
) -> str:
    if block_style:
        cats = "rule_categories:\n" + "".join(f"  - {c}\n" for c in categories)
    else:
        cats = "rule_categories: [" + ", ".join(categories) + "]\n"
    return (
        "mode: scan-fix\n"
        f"{cats}"
        f"max_iterations_per_category: {max_iter}\n"
        f"max_consecutive_no_improvement: {max_stall}\n"
        "results_file: review-results.tsv\n"
    )


def _row(
    category: str,
    file: str,
    before: int,
    after: int,
    status: str,
    commit: str = "abc1234",
) -> str:
    return (
        f"{commit}\tscan-fix\t{category}\t{file}\t{before}\t{after}\t{status}\tdesc\n"
    )


def _setup(tmp_path: Path, config: str, rows: list[str] | None) -> None:
    (tmp_path / "review-config.yaml").write_text(config, encoding="utf-8")
    if rows is not None:
        (tmp_path / "review-results.tsv").write_text(
            HEADER + "".join(rows), encoding="utf-8"
        )


def _next(tmp_path: Path) -> subprocess.CompletedProcess[str]:
    return run_bash(
        NEXT_TARGET,
        cwd=tmp_path,
        capture_output=True,
        text=True,
        companions=(SCRIPTS / "resolve-guardrails.sh",),
    )


# --- next-target.sh -------------------------------------------------------


def test_reverted_fix_does_not_reduce_findings(tmp_path: Path) -> None:
    _setup(tmp_path, _config(["naming"]), [_row("naming", "a.py", 2, 0, "revert")])
    assert _next(tmp_path).stdout.startswith("naming\ta.py\t2 findings remaining")
    summary = _parse(tmp_path / "review-results.tsv")
    assert summary["net_reduction"] == 0
    assert summary["by_category"][0]["findings_end"] == 2


def test_failed_scan_preserves_last_measured_file(tmp_path: Path) -> None:
    _setup(
        tmp_path,
        _config(["naming"]),
        [
            _row("naming", "a.py", 5, 3, "keep"),
            "b\tscan-fix\tnaming\ta.py\t\t\tcrash\ttimeout\n",
        ],
    )
    decision = _next(tmp_path)
    assert decision.returncode == 0
    assert decision.stdout.startswith("naming\ta.py\t3 findings remaining")


def test_next_target_picks_category_with_most_remaining_findings(
    tmp_path: Path,
) -> None:
    _setup(
        tmp_path,
        _config(["naming", "type-safety"]),
        [
            _row("naming", "a.py", 5, 3, "keep"),
            _row("type-safety", "b.py", 8, 6, "keep"),
        ],
    )
    result = _next(tmp_path)
    assert result.returncode == 0, result.stderr
    category, file, reason = result.stdout.rstrip("\n").split("\t")
    assert (category, file) == ("type-safety", "b.py")
    assert "6 findings remaining" in reason
    assert result.stderr == ""


def test_next_target_without_results_file_starts_with_first_category(
    tmp_path: Path,
) -> None:
    _setup(tmp_path, _config(["naming", "type-safety"]), rows=None)
    result = _next(tmp_path)
    assert result.returncode == 0, result.stderr
    category, file, reason = result.stdout.rstrip("\n").split("\t")
    assert category == "naming"
    assert file == "-"
    assert "no iteration logged yet" in reason


@pytest.mark.parametrize("categories", [["naming", "security"], ["security", "naming"]])
def test_next_target_scans_an_unlogged_category_before_known_findings(
    tmp_path: Path, categories: list[str]
) -> None:
    _setup(tmp_path, _config(categories), [_row("naming", "a.py", 10, 9, "keep")])
    assert _next(tmp_path).stdout.startswith("security\t-\tno iteration logged yet")


def test_next_target_ranks_a_category_by_the_sum_over_its_files(
    tmp_path: Path,
) -> None:
    _setup(
        tmp_path,
        _config(["naming", "security"]),
        [
            _row("naming", "a.py", 4, 3, "keep"),
            _row("naming", "b.py", 4, 3, "keep"),
            _row("security", "c.py", 6, 5, "keep"),
        ],
    )
    assert _next(tmp_path).stdout.startswith("naming\ta.py\t6 findings remaining")


def test_next_target_picks_the_file_with_most_remaining_findings(
    tmp_path: Path,
) -> None:
    _setup(
        tmp_path,
        _config(["naming"], max_iter=5),
        [
            _row("naming", "a.py", 3, 2, "keep"),
            _row("naming", "b.py", 6, 5, "keep"),
            _row("naming", "c.py", 4, 3, "keep"),
        ],
    )
    assert _next(tmp_path).stdout.startswith("naming\tb.py\t10 findings remaining")


def test_next_target_retires_category_at_iteration_cap(tmp_path: Path) -> None:
    _setup(
        tmp_path,
        _config(["naming", "type-safety"], max_iter=3),
        [
            _row("naming", "a.py", 9, 8, "keep"),
            _row("naming", "a.py", 8, 7, "keep"),
            _row("naming", "a.py", 7, 6, "keep"),
            _row("type-safety", "b.py", 2, 1, "keep"),
        ],
    )
    result = _next(tmp_path)
    assert result.returncode == 0, result.stderr
    assert result.stdout.startswith("type-safety\tb.py\t")
    assert "skip: naming: reached max_iterations_per_category (3)" in result.stderr


def _next_after(
    tmp_path: Path, histories: dict[str, int], max_stall: int
) -> subprocess.CompletedProcess[str]:
    """Pick the next target. Each category is named after its statuses, oldest
    first, and has the given number of findings left. One run judges them all,
    because every run starts a shell."""
    _setup(
        tmp_path,
        _config(list(histories), max_iter=10, max_stall=max_stall),
        [
            _row(name, "a.py", left, left, status)
            for name, left in histories.items()
            for status in name.split("-")
        ],
    )
    return _next(tmp_path)


def test_next_target_reports_done_on_oscillation(tmp_path: Path) -> None:
    histories = {
        "keep-revert-keep": 1,
        "revert-keep-revert": 1,
        "keep-keep-revert-keep": 1,
    }
    result = _next_after(tmp_path, histories, max_stall=10)
    assert result.returncode == 0, result.stderr
    assert result.stdout == "DONE\tall categories are capped or skipped\n"
    assert result.stderr.splitlines() == [
        f"skip: {name}: keep/revert oscillation in the last 3 iterations"
        for name in histories
    ]


def test_next_target_goes_on_unless_the_last_three_statuses_alternate(
    tmp_path: Path,
) -> None:
    histories = {
        "keep-keep-keep": 1,
        "keep-keep-revert": 2,
        "revert-revert-keep": 3,
        # the first three alternate, the last three do not
        "keep-revert-keep-keep": 6,
        "revert-keep-revert-revert": 5,
        "revert-revert-revert": 4,
    }
    result = _next_after(tmp_path, histories, max_stall=10)
    assert result.returncode == 0, result.stderr
    assert result.stdout == (
        "keep-revert-keep-keep\ta.py\t6 findings remaining after 4 iteration(s)\n"
    )
    assert result.stderr == ""


def test_next_target_retires_category_after_consecutive_stalls(tmp_path: Path) -> None:
    result = _next_after(
        tmp_path, {"keep-revert-crash": 1, "revert-revert-revert": 1}, max_stall=2
    )
    assert result.returncode == 0, result.stderr
    assert result.stdout == "DONE\tall categories are capped or skipped\n"
    assert [line.split(" without")[0] for line in result.stderr.splitlines()] == [
        "skip: keep-revert-crash: 2 consecutive iterations",
        "skip: revert-revert-revert: 3 consecutive iterations",
    ]


def test_next_target_counts_only_the_stalls_since_the_last_keep(
    tmp_path: Path,
) -> None:
    result = _next_after(
        tmp_path, {"revert": 3, "revert-keep-keep-revert": 5}, max_stall=2
    )
    assert result.returncode == 0, result.stderr
    assert result.stdout == (
        "revert-keep-keep-revert\ta.py\t5 findings remaining after 4 iteration(s)\n"
    )
    assert result.stderr == ""


def test_next_target_skip_rows_retire_category_silently(tmp_path: Path) -> None:
    _setup(
        tmp_path,
        _config(["naming", "type-safety"], block_style=True),
        [
            _row("naming", "-", 0, 0, "skip"),
            _row("type-safety", "-", 0, 0, "skip"),
        ],
    )
    result = _next(tmp_path)
    assert result.returncode == 0, result.stderr
    assert result.stdout == "DONE\tall categories are capped or skipped\n"
    assert result.stderr == ""


def test_next_target_fails_loudly_without_config(tmp_path: Path) -> None:
    result = _next(tmp_path)
    assert result.returncode == 1
    assert "config not found" in result.stderr


# --- parse-results.py -----------------------------------------------------


def _parse(path: Path) -> dict:
    result = subprocess.run(
        [sys.executable, str(PARSE_RESULTS), str(path)],
        capture_output=True,
        text=True,
        check=True,
        encoding="utf-8",
        errors="replace",
    )
    return json.loads(result.stdout)


def test_parse_results_summarizes_counts_rate_and_reduction(tmp_path: Path) -> None:
    tsv = tmp_path / "review-results.tsv"
    tsv.write_text(
        HEADER
        + _row("naming", "a.py", 10, 7, "keep")
        + _row("naming", "a.py", 7, 7, "revert")
        + _row("type-safety", "b.py", 5, 2, "keep")
        + _row("naming", "-", 0, 0, "skip"),
        encoding="utf-8",
    )
    summary = _parse(tsv)
    assert summary["total_iterations"] == 4
    assert (
        summary["keeps"],
        summary["reverts"],
        summary["skips"],
        summary["crashes"],
    ) == (
        2,
        1,
        1,
        0,
    )
    assert summary["keep_rate"] == 50.0
    assert summary["modes"] == ["scan-fix"]
    assert summary["baseline_findings"] == 15
    assert summary["final_findings"] == 9
    assert summary["net_reduction"] == 6
    by_category = {g["category"]: g for g in summary["by_category"]}
    assert by_category["naming"]["reduction"] == 3
    assert by_category["naming"]["skips"] == 1
    assert by_category["type-safety"]["reduction"] == 3
    assert [g["file"] for g in summary["by_file"]] == ["a.py", "b.py", "-"]


def test_parse_results_counts_findings_per_category_and_file(tmp_path: Path) -> None:
    _setup(
        tmp_path,
        _config(["naming", "security"], max_iter=5),
        [
            _row("naming", "a.py", 10, 11, "revert"),
            _row("naming", "a.py", 10, 9, "keep"),
            _row("naming", "b.py", 1, 0, "keep"),
            _row("security", "a.py", 4, 3, "keep"),
        ],
    )
    summary = _parse(tmp_path / "review-results.tsv")

    def counts(group: dict) -> tuple[int, int, int]:
        return group["findings_start"], group["findings_end"], group["reduction"]

    assert (
        summary["baseline_findings"],
        summary["final_findings"],
        summary["net_reduction"],
    ) == (15, 12, 3)
    assert {g["category"]: counts(g) for g in summary["by_category"]} == {
        "naming": (11, 9, 2),
        "security": (4, 3, 1),
    }
    assert {g["file"]: counts(g) for g in summary["by_file"]} == {
        "a.py": (14, 12, 2),
        "b.py": (1, 0, 1),
    }
    # the loop control reads the same file, so both have to agree
    assert _next(tmp_path).stdout.startswith("naming\ta.py\t9 findings remaining")


def test_parse_results_reports_missing_file_as_error(tmp_path: Path) -> None:
    summary = _parse(tmp_path / "missing.tsv")
    assert "error" in summary


def test_parse_results_header_only_file_has_zero_iterations(tmp_path: Path) -> None:
    tsv = tmp_path / "review-results.tsv"
    tsv.write_text(HEADER, encoding="utf-8")
    summary = _parse(tsv)
    assert summary["total_iterations"] == 0
    assert "error" in summary


# --- resolve-guardrails.sh ------------------------------------------------

RESOLVE = SCRIPTS / "resolve-guardrails.sh"


def _git_repo(path: Path) -> Path:
    path.mkdir(parents=True, exist_ok=True)
    subprocess.run(["git", "init", "-q", str(path)], check=True)
    return path


def _same_dir(printed: str, expected: Path) -> bool:
    """Whether the script printed ``expected``. Git Bash on native Windows
    prints `pwd` as /c/..., or as /tmp/... below the user's temporary folder,
    and `git rev-parse` as C:/..., so compare in the form each one uses."""
    printed = printed.strip()
    if os.name == "nt" and printed.startswith("/tmp/"):
        printed = tempfile.gettempdir() + printed.removeprefix("/tmp")
    native = expected.resolve()
    return printed in {native.as_posix(), bash_path(native)} or (
        Path(printed).resolve() == native
    )


def test_resolve_guardrails_finds_the_rules_in_the_repository(tmp_path: Path) -> None:
    # given a repository whose rules live in .semgrep/rules/guardrails/
    repo = _git_repo(tmp_path / "repo")
    rules = repo / ".semgrep" / "rules" / "guardrails"
    (rules / "naming").mkdir(parents=True)
    # when the script runs inside it
    result = run_bash(RESOLVE, cwd=repo, capture_output=True, text=True)
    # then it prints that directory
    assert result.returncode == 0, result.stderr
    assert _same_dir(result.stdout, rules), result.stdout


def test_resolve_guardrails_falls_back_to_the_plugins_own_repository(
    tmp_path: Path,
) -> None:
    # given the plugin inside a dotfiles checkout, and a working directory
    # in another repository that has no rules
    dotfiles = tmp_path / "dotfiles"
    rules = dotfiles / ".semgrep" / "rules" / "guardrails"
    (rules / "naming").mkdir(parents=True)
    plugin = dotfiles / "plugins" / "autoreview"
    plugin.mkdir(parents=True)
    other = _git_repo(tmp_path / "other")
    # when the script runs there with the plugin root set
    result = run_bash(
        RESOLVE,
        cwd=other,
        capture_output=True,
        text=True,
        env={**os.environ, "CLAUDE_PLUGIN_ROOT": str(plugin)},
    )
    # then it prints the rules beside the plugin
    assert result.returncode == 0, result.stderr
    assert _same_dir(result.stdout, rules), result.stdout


def test_next_target_takes_every_rule_category_but_the_fixtures(
    tmp_path: Path,
) -> None:
    # given no configured categories and a rules directory with two categories
    # and the fixtures directory
    repo = _git_repo(tmp_path)
    rules = repo / ".semgrep" / "rules" / "guardrails"
    for name in ("naming", "security", "tests"):
        (rules / name).mkdir(parents=True)
    _setup(repo, _config([]), None)
    # when the next target is picked
    result = _next(repo)
    # then it comes from a rule category, never from the fixtures
    assert result.returncode == 0, result.stderr
    assert result.stdout.split("\t")[0] in {"naming", "security"}, result.stdout
