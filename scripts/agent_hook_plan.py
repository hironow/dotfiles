"""Decode Claude settings and perform the merges requested by agent_hook_policy."""

import json
from collections.abc import Callable
from copy import deepcopy
from dataclasses import dataclass
from enum import Enum
from pathlib import Path

import agent_hook_policy as policy


class _Unchanged(Enum):
    VALUE = "unchanged"


class _Absent(Enum):
    HOOKS = "absent hooks"


UNCHANGED = _Unchanged.VALUE
ABSENT_HOOKS = _Absent.HOOKS
FileBytes = bytes | None | _Unchanged


@dataclass(frozen=True)
class ReleaseEvidence:
    path: Path
    id: str
    sha256: str


@dataclass(frozen=True)
class HomeFacts:
    key: str
    settings: bytes | None
    state: bytes | None
    managed: dict
    wired: bool
    target: str | None
    marked: bool
    release: ReleaseEvidence | None
    rendered: dict | None
    scripts: dict | None
    hook_merge: Callable[[dict, dict], dict]
    shared_merge: Callable[[dict, dict], tuple[dict, dict]]
    managed_from: Callable[[dict], dict]
    reason: str = ""
    # S holds a retired block (rtk's own hook, which agent-hook's replaces):
    # the hook merge drops it, so an equal registration still registers.
    retired: bool = False


@dataclass(frozen=True)
class HomePlan:
    action: str
    hooks: object
    settings: FileBytes
    state: FileBytes
    old_target: str | None
    new_target: str | None
    old_mark: bool
    new_mark: bool
    reason: str = ""

    @property
    def changed(self) -> bool:
        return policy.home_changed(
            self.settings is not UNCHANGED,
            self.state is not UNCHANGED,
            self.old_target,
            self.new_target,
            self.old_mark,
            self.new_mark,
        )


class PlanInvalid(ValueError):
    pass


def settings_value(raw: bytes | None) -> dict:
    value = {} if raw is None else json.loads(raw.decode("utf-8"))
    if not isinstance(value, dict):
        raise PlanInvalid("settings must be a JSON object")
    return value


def _bytes_if_changed(before: bytes | None, after: dict) -> FileBytes:
    if settings_value(before) == after:
        return UNCHANGED
    return (json.dumps(after, indent=2, ensure_ascii=False) + "\n").encode("utf-8")


def _stopped(facts: HomeFacts, reason: str) -> HomePlan:
    return HomePlan(
        "stop",
        UNCHANGED,
        UNCHANGED,
        UNCHANGED,
        facts.target,
        facts.target,
        facts.marked,
        facts.marked,
        reason,
    )


def plan_home(operation: str, facts: HomeFacts) -> HomePlan:
    """Apply the sync/install/uninstall tables and check the hook invariants."""
    request = policy.registration_plan(
        operation,
        policy.Registration(
            facts.key,
            facts.managed,
            facts.wired,
            facts.target,
            facts.marked,
            str(facts.release.path) if facts.release is not None else None,
            facts.rendered,
            facts.scripts,
            facts.reason,
            facts.retired,
        ),
    )
    if request.stop_before_decode:
        return _stopped(facts, request.reason)
    settings = settings_value(facts.settings)
    state = settings_value(facts.state)
    if request.stop_after_decode:
        return _stopped(facts, request.stop_after_decode)
    original_hooks = deepcopy(settings.get("hooks", ABSENT_HOOKS))
    desired = request.desired
    hook_part: object = UNCHANGED
    if desired is not None:
        settings = facts.hook_merge(deepcopy(settings), deepcopy(desired))
        hook_part = deepcopy(settings.get("hooks", ABSENT_HOOKS))
        problem = policy.hook_merge_problem(
            facts.managed_from(settings), facts.managed_from(desired)
        )
        if problem:
            return _stopped(facts, problem)
    expected_hooks = original_hooks if hook_part is UNCHANGED else hook_part
    if request.shared:
        settings, state = facts.shared_merge(deepcopy(settings), deepcopy(state))
    problem = policy.shared_merge_problem(
        settings.get("hooks", ABSENT_HOOKS), expected_hooks
    )
    if problem:
        return _stopped(facts, problem)
    return HomePlan(
        request.action,
        hook_part,
        _bytes_if_changed(facts.settings, settings),
        _bytes_if_changed(facts.state, state) if request.shared else UNCHANGED,
        facts.target,
        request.target,
        facts.marked,
        request.marked,
        request.reason,
    )
