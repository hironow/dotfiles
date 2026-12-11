"""Private scoring implementation of eval-composite.sh (stdin is yq's JSON)."""

from __future__ import annotations

import json
import re
import subprocess
import sys
from decimal import Decimal, DecimalException
from pathlib import Path

# In evaluation order: the score to weight and the metric to bound.
METRICS = {
    "structure": ("structure_score", "structure_errors", "structure_errors_max"),
    "readability": ("aeo_score", "aeo_score", "aeo_score_min"),
    "lighthouse": ("lighthouse_avg", "lighthouse_avg", "lighthouse_avg_min"),
    "completeness": (
        "completeness_score",
        "completeness_score",
        "completeness_score_min",
    ),
}


def number(value: object, label: str) -> Decimal:
    if not isinstance(value, Decimal) or not value.is_finite():
        raise ValueError(f"{label} must be a finite number")
    return value


def mapping(value: object, label: str) -> dict:
    if not isinstance(value, dict):
        raise TypeError(f"{label} must be a mapping")
    return value


def settings(config: dict) -> tuple[str, dict[str, Decimal], dict[str, Decimal]]:
    target = config.get("eval_target")
    if not isinstance(target, str) or not target.strip():
        raise ValueError("eval_target must be a nonempty string")
    entries = mapping(config.get("evaluators"), "evaluators")
    if unknown := entries.keys() - METRICS.keys():
        raise ValueError(f"unknown evaluator(s): {', '.join(sorted(unknown))}")
    weights = {}
    for name, raw_entry in entries.items():
        entry = mapping(raw_entry, name)
        enabled = entry.get("enabled")
        if not isinstance(enabled, bool):
            raise TypeError(f"{name}.enabled must be true or false")
        if enabled or "weight" in entry:
            weight = number(entry.get("weight"), f"{name}.weight")
            if weight < 0:
                raise ValueError(f"{name}.weight must not be negative")
            if enabled:
                weights[name] = weight
    if not any(weights.values()):
        raise ValueError("enabled evaluators must have a positive total weight")
    bounds = mapping(config.get("constraints", {}), "constraints")
    supported = {key for _, _, key in METRICS.values()}
    if unknown := bounds.keys() - supported:
        raise ValueError(f"unknown constraint(s): {', '.join(sorted(unknown))}")
    return target, weights, {key: number(value, key) for key, value in bounds.items()}


def metric(lines: list[str], key: str) -> Decimal:
    values = [
        line.split(":", 1)[1].strip() for line in lines if line.startswith(key + ":")
    ]
    if len(values) != 1 or not re.fullmatch(r"[0-9]+(?:\.[0-9]+)?", values[0]):
        raise ValueError(f"expected one numeric {key} from evaluator")
    value = Decimal(values[0])
    if key == "structure_errors":
        if value != value.to_integral_value():
            raise ValueError("structure_errors must be an integer")
    elif value > 100:
        raise ValueError(f"{key} must be in [0, 100]")
    return value


def evaluate(config: dict) -> str:
    target, weights, bounds = settings(config)
    report = []
    violated = "none"
    weighted = Decimal(0)
    for name, (score_key, measured_key, bound_key) in METRICS.items():
        if name not in weights:
            continue
        script = Path(__file__).with_name("evaluators") / f"{name}.sh"
        result = subprocess.run(
            ["bash", str(script), target],
            stdout=subprocess.PIPE,
            check=True,
            text=True,
            encoding="utf-8",
            errors="replace",
        )
        lines = result.stdout.splitlines()
        score = metric(lines, score_key)
        measured = score if measured_key == score_key else metric(lines, measured_key)
        if measured_key != score_key:
            report.append(f"{measured_key}: {measured}")
        report.append(f"{score_key}: {score}")
        bound = bounds.get(bound_key)
        if violated == "none" and bound is not None:
            outside = (
                measured > bound if bound_key.endswith("_max") else measured < bound
            )
            if outside:
                violated = bound_key
        weighted += score * weights[name]
    report.extend(
        [
            f"constraint_violated: {violated}",
            f"composite_score: {weighted / sum(weights.values()):.2f}",
        ]
    )
    return "\n".join(report)


if __name__ == "__main__":
    try:
        parsed = json.load(sys.stdin, parse_int=Decimal, parse_float=Decimal)
        print(evaluate(mapping(parsed, "design config")))
    except (
        TypeError,
        ValueError,
        OSError,
        DecimalException,
        subprocess.CalledProcessError,
    ) as error:
        sys.exit(f"ERROR: {error}")
