"""Run the results parsers of autoresearch and autodesign on a consumer's TSV."""

from __future__ import annotations

import json
import subprocess
import sys
from pathlib import Path

import pytest

PLUGINS = Path(__file__).resolve().parents[2] / "plugins"

# Kept values lie on both sides of the baseline and the best one is not the
# last. The most extreme values were not kept.
EXPERIMENTS = """commit\tmetric\tstatus\tdescription
a\t50\tkeep\tbaseline
b\t40\tkeep\tsmaller
c\t80\tkeep\tlarger
d\t60\tkeep\tbetween
e\t10\tdiscard\tlowest
f\t95\tcrash\thighest
"""
DESIGNS = """commit\tcomposite_score\tstatus\tconstraint\taxis\tdescription
a\t50\tkeep\tnone\tbaseline\tbaseline
b\t40\tkeep\tnone\tlayout\tsmaller
c\t80\tkeep\tnone\tcolor\tlarger
d\t60\tkeep\tnone\tcolor\tbetween
e\t10\tdiscard\tnone\tlayout\tlowest
f\t95\tconstraint_fail\taeo_score_min\tcolor\thighest
"""


def parse(tmp_path: Path, plugin: str, tsv: str, *direction: str) -> dict:
    results = tmp_path / "results.tsv"
    results.write_text(tsv, encoding="utf-8")
    script = PLUGINS / plugin / "scripts/parse-results.py"
    result = subprocess.run(
        [sys.executable, str(script), str(results), *direction],
        capture_output=True,
        check=True,
        text=True,
        encoding="utf-8",
        errors="replace",
    )
    return json.loads(result.stdout)


@pytest.mark.parametrize(
    ("direction", "best", "absolute", "relative"),
    [((), 40, 10, 20), (("lower",), 40, 10, 20), (("higher",), 80, 30, 60)],
)
def test_best_experiment_follows_the_metric_direction(
    tmp_path: Path,
    direction: tuple[str, ...],
    best: float,
    absolute: float,
    relative: float,
) -> None:
    summary = parse(tmp_path, "autoresearch", EXPERIMENTS, *direction)
    assert summary["best_metric"] == best
    assert summary["absolute_improvement"] == absolute
    assert summary["relative_improvement"] == relative


@pytest.mark.parametrize(
    ("direction", "best", "absolute", "relative"),
    [((), 80, 30, 60), (("higher",), 80, 30, 60), (("lower",), 40, 10, 20)],
)
def test_best_design_follows_the_metric_direction(
    tmp_path: Path,
    direction: tuple[str, ...],
    best: float,
    absolute: float,
    relative: float,
) -> None:
    summary = parse(tmp_path, "autodesign", DESIGNS, *direction)
    assert summary["best_score"] == best
    assert summary["absolute_improvement"] == absolute
    assert summary["relative_improvement"] == relative


def test_each_design_axis_reports_its_highest_kept_score(tmp_path: Path) -> None:
    axes = parse(tmp_path, "autodesign", DESIGNS, "higher")["axis_breakdown"]
    assert {axis: stats["best_delta"] for axis, stats in axes.items()} == {
        "layout": -10,
        "color": 30,
    }
