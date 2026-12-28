"""Exercise the distributed evaluator entrypoint in an unrelated consumer directory."""

import os
import shutil
import subprocess
import sys
from pathlib import Path

import pytest

PLUGIN = Path(__file__).resolve().parents[2] / "plugins/autodesign"
pytestmark = pytest.mark.skipif(os.name == "nt", reason="POSIX plugin shell boundary")
CONFIG = """eval_target: 'local design/page.html'
evaluators:
  structure: {enabled: true, weight: 1}
  readability: {enabled: true, weight: 3}
  lighthouse: {enabled: false}
constraints: {structure_errors_max: 1, aeo_score_min: 85}
"""


@pytest.fixture
def consumer(tmp_path: Path) -> Path:
    scripts = tmp_path / "copied plugin/scripts"
    shutil.copytree(PLUGIN / "scripts", scripts)
    for evaluator in (scripts / "evaluators").glob("*.sh"):
        evaluator.write_text("echo unexpected >> calls; exit 99\n", encoding="utf-8")
    tools = tmp_path / "bin"
    tools.mkdir()
    for name in ("bash", "dirname", "yq"):
        program = shutil.which(name)
        assert program, f"plugin integration requires {name}"
        (tools / name).symlink_to(program)
    (tools / "python3").symlink_to(sys.executable)
    for name, output in {
        "structure": "structure_errors: 2\\nstructure_score: 60",
        "readability": "aeo_score: 80",
    }.items():
        (scripts / "evaluators" / f"{name}.sh").write_text(
            f'printf "%s:%s:%s\\n" {name} "$#" "$1" >> calls\n'
            f'printf "%b\\n" "${{METRICS_{name}:-{output}}}"\n'
            f'exit "${{EXIT_{name}:-0}}"\n',
            encoding="utf-8",
        )
    (tmp_path / "design-config.yaml").write_text(CONFIG, encoding="utf-8")
    return tmp_path


def run(
    consumer: Path, *args: str, **settings: str
) -> subprocess.CompletedProcess[str]:
    return subprocess.run(
        [
            str(consumer / "bin/bash"),
            str(consumer / "copied plugin/scripts/eval-composite.sh"),
            *args,
        ],
        cwd=consumer,
        env={"PATH": str(consumer / "bin"), "HOME": str(consumer), **settings},
        capture_output=True,
        text=True,
        encoding="utf-8",
        errors="replace",
        timeout=10,
        check=False,
    )


def test_setup_preflight_needs_no_project_config(consumer: Path) -> None:
    (consumer / "design-config.yaml").unlink()
    result = run(consumer, "--check-yq")
    assert result.returncode == 0, result.stderr
    assert not result.stdout and not (consumer / "calls").exists()


def test_inline_config_selects_weights_target_and_first_constraint(
    consumer: Path,
) -> None:
    result = run(consumer)
    assert result.returncode == 0, result.stderr
    assert result.stdout.splitlines() == [
        "structure_errors: 2",
        "structure_score: 60",
        "aeo_score: 80",
        "constraint_violated: structure_errors_max",
        "composite_score: 75.00",
    ]
    assert (consumer / "calls").read_text(encoding="utf-8").splitlines() == [
        "structure:1:local design/page.html",
        "readability:1:local design/page.html",
    ]


@pytest.mark.parametrize(
    ("score", "violated"),
    [("84.9", "aeo_score_min"), ("85", "none"), ("85.1", "none")],
)
def test_lower_bound_is_violated_only_below_it(
    consumer: Path, score: str, violated: str
) -> None:
    result = run(
        consumer,
        METRICS_structure="structure_errors: 1\\nstructure_score: 60",
        METRICS_readability=f"aeo_score: {score}",
    )
    assert result.returncode == 0, result.stderr
    assert f"constraint_violated: {violated}" in result.stdout.splitlines()


@pytest.mark.parametrize(
    "version",
    [None, "yq 3.4.1", "yq (https://github.com/mikefarah/yq/) version v3.0.0"],
)
def test_requires_mikefarah_yq_v4_before_evaluation(
    consumer: Path, version: str | None
) -> None:
    yq = consumer / "bin/yq"
    yq.unlink()
    if version:
        yq.write_text(f"#!/bin/sh\necho '{version}'\n", encoding="utf-8")
        yq.chmod(0o755)
    result = run(consumer)
    assert result.returncode != 0 and "mikefarah/yq v4" in result.stderr
    assert not result.stdout and not (consumer / "calls").exists()


@pytest.mark.parametrize(
    "config",
    [
        "bad: [",
        CONFIG.replace("eval_target:", "wrong:"),
        CONFIG.replace("lighthouse:", "unknown:"),
        CONFIG.replace("weight: 1", "weight: 0").replace("weight: 3", "weight: 0"),
        CONFIG.replace("weight: 3", "weight: -2"),
        CONFIG.replace("enabled: true", "enabled: 'true'"),
        CONFIG.replace("aeo_score_min: 85", "aeo_score_min: nope"),
    ],
)
def test_invalid_config_runs_no_evaluators(consumer: Path, config: str) -> None:
    (consumer / "bad.yaml").write_text(config, encoding="utf-8")
    result = run(consumer, "bad.yaml")
    assert result.returncode != 0 and result.stderr
    assert not result.stdout and not (consumer / "calls").exists()


@pytest.mark.parametrize(
    "override",
    [
        {"METRICS_readability": "wrong: 80"},
        {"METRICS_readability": "aeo_score: NaN"},
        {"METRICS_readability": "aeo_score: 50\\naeo_score: 100"},
        {"EXIT_readability": "17"},
    ],
)
def test_failed_evaluation_cannot_publish_a_composite(
    consumer: Path, override: dict[str, str]
) -> None:
    result = run(consumer, **override)
    assert result.returncode != 0 and result.stderr
    assert "composite_score:" not in result.stdout
