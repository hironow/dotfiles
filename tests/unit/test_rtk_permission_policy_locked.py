"""Managed settings must not enable RTK auto-approval (ADR-0047).

Repo-lint checks raw fragments; these tests check the composed profile and OS layers.
"""

from __future__ import annotations

import json
import subprocess
import sys
from pathlib import Path

import pytest

ROOT = Path(__file__).resolve().parents[2]

sys.path.insert(0, str(ROOT / "scripts"))

from sync_agents import (
    AGENTS,
    OS_SETTINGS_OVERLAYS,
    AgentTarget,
    _compose_settings_fragments,
)

POLICY_ENV_VAR = "RTK_HOOK_PERMISSION_DECISION"


def _tracked_settings_sources(root: Path) -> list[Path]:
    out = subprocess.run(
        ["git", "ls-files", "-z", ".claude/settings*.json"],
        cwd=root,
        capture_output=True,
        text=True,
        check=True,
        encoding="utf-8",
        errors="replace",
    ).stdout
    return [root / name for name in out.split("\0") if name]


def _composed_envs(root: Path, home: Path) -> dict[str, dict]:
    """Use a nonexistent home to exclude machine-local overrides."""
    envs: dict[str, dict] = {}
    for agent in (a for a in AGENTS if a.receives_hooks):
        for system, os_name in OS_SETTINGS_OVERLAYS.items():
            probe = AgentTarget(
                directory=home / "_no-machine-layer",
                name=agent.name,
                key=agent.key,
            )
            composed = _compose_settings_fragments(root, probe, system=system)
            envs[f"{agent.key}-{os_name}"] = (composed or {}).get("env", {})
    return envs


def test_composed_env_never_sets_the_policy_variable(tmp_path: Path) -> None:
    envs = _composed_envs(ROOT, tmp_path)
    assert envs, "no claude-family profiles composed — the probe found nothing"
    offenders = {
        name: env[POLICY_ENV_VAR] for name, env in envs.items() if POLICY_ENV_VAR in env
    }
    assert offenders == {}, (
        f"{POLICY_ENV_VAR} reaches a synced settings.json (ADR 0047): {offenders}"
    )


@pytest.fixture()
def repo_copy(tmp_path: Path) -> Path:
    """Copy managed layers without reading or changing any deployed settings."""
    dest = tmp_path / "repo"
    sources = _tracked_settings_sources(ROOT)
    assert sources, "fixture found no tracked settings sources"
    for path in sources:
        target = dest / path.relative_to(ROOT)
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_bytes(path.read_bytes())
    return dest


def test_composed_check_detects_a_profile_override(
    repo_copy: Path, tmp_path: Path
) -> None:
    target = repo_copy / ".claude" / "settings.profiles" / "work-d.json"
    data = json.loads(target.read_text(encoding="utf-8"))
    data.setdefault("env", {})[POLICY_ENV_VAR] = "keep"
    target.write_text(json.dumps(data), encoding="utf-8")

    envs = _composed_envs(repo_copy, tmp_path / "home")
    offenders = [name for name, env in envs.items() if POLICY_ENV_VAR in env]
    assert offenders, "composed-env detector missed a profile-layer override"
    assert all(name.startswith("work-d-") for name in offenders)


def test_composed_check_detects_a_shared_override(
    repo_copy: Path, tmp_path: Path
) -> None:
    target = repo_copy / ".claude" / "settings.shared.json"
    data = json.loads(target.read_text(encoding="utf-8"))
    data.setdefault("env", {})[POLICY_ENV_VAR] = "keep"
    target.write_text(json.dumps(data), encoding="utf-8")

    envs = _composed_envs(repo_copy, tmp_path / "home")
    assert envs and all(POLICY_ENV_VAR in env for env in envs.values())
