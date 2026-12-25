"""The Codex home's plan (PR 3d.2): pure values, no environment or file I/O.

Codex runs a user hook only while the thread's config snapshot trusts it, and
keys that trust by the hook's position in ~/.codex/hooks.json and a hash of
its declaration. So a group whose declaration is still wanted never moves,
and agent-hook's guards (G) go beside the scripts: in an empty group with the
same matcher, or past the end of the list. A thread that does not trust G yet
still runs the scripts. docs/plan/agent-hooks-script-retirement.md says when
the scripts and the older guards may go.

Every `hooks` value here is the `hooks` member of hooks.json: event name to
a list of groups, each `{"matcher": ..., "hooks": [handlers]}`.
"""

import json
from collections.abc import Callable, Mapping, Sequence
from copy import deepcopy
from dataclasses import dataclass

import agent_hook_codex_policy as policy
from agent_hook_codex_policy import (
    Hooks,
    Merged,
    PlacementInvalid,
)
from agent_hook_plan import (
    UNCHANGED,
    FileBytes,
    HomePlan,
    ReleaseEvidence,
    settings_value,
)


@dataclass(frozen=True)
class Classes:
    """How sync's ownership rule reads a group. Each family needs at least
    one handler, so an empty group belongs to none; a group that mixes the
    two families is a user's."""

    is_script: Callable[[dict], bool]
    is_binary: Callable[[dict], bool]
    is_retired: Callable[[dict], bool]

    def owners(self, hooks: Mapping[str, Sequence[dict]]) -> policy.Owners:
        return {
            event: [
                policy.Ownership(
                    self.is_binary(group), self.is_script(group), self.is_retired(group)
                )
                for group in groups
            ]
            for event, groups in hooks.items()
        }


def codex_guards(rendered: Mapping[str, Sequence[dict]]) -> Hooks:
    return deepcopy(policy.codex_guards(rendered))


def merge(
    hooks: Mapping[str, Sequence[dict]],
    scripts: Mapping[str, Sequence[dict]],
    binary: Mapping[str, Sequence[dict]],
    classes: Classes,
) -> Merged:
    # Empty slots may be reused. Ownership by position must be read again
    # after each family has been placed, not carried over from the old file.
    source = {event: deepcopy(list(groups)) for event, groups in hooks.items()}
    before = policy.retire(source, classes.owners(source))
    old = classes.owners(before)
    middle = policy.reconcile_family(before, old, policy.SCRIPT, scripts)
    interim = classes.owners(middle)
    after = policy.reconcile_family(middle, interim, policy.BINARY, binary)
    return deepcopy(
        policy.merged(before, old, middle, interim, after, classes.owners(after))
    )


def check(
    old: Mapping[str, Sequence[dict]],
    new: Mapping[str, Sequence[dict]],
    classes: Classes,
    changed: frozenset[str],
    *wanted: Mapping[str, Sequence[dict]],
) -> None:
    policy.check(old, new, classes.owners(old), changed, *wanted)


@dataclass(frozen=True)
class CodexFacts:
    """What sync read for the Codex home. `settings`, `state`, `target`, and
    `marked` carry the names the session's checked writes compare."""

    key: str
    settings: bytes | None  # hooks.json
    state: None
    target: str | None  # the stable link's target
    marked: bool
    release: ReleaseEvidence | None
    rendered: Hooks | None  # R's hooks value
    reason: str  # why there is no release or no R
    scripts: Hooks | None  # F's hooks value; None: no scripts fragment
    shells_ok: bool
    shells_reason: str
    classes: Classes
    # keep the registered guards with another declaration beside this
    # release's, and register all of R, not its guards alone
    older_guards: bool = False
    everything: bool = False


def _stop(facts: CodexFacts, reason: str) -> HomePlan:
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


def _settings_bytes(before: bytes | None, value: dict) -> FileBytes:
    if before is not None and settings_value(before) == value:
        return UNCHANGED
    return (json.dumps(value, indent=2, ensure_ascii=False) + "\n").encode("utf-8")


def plan_codex(operation: str, facts: CodexFacts) -> HomePlan:
    registration = policy.Registration(
        facts.target,
        facts.marked,
        str(facts.release.path) if facts.release else None,
        facts.rendered,
        facts.reason,
        facts.scripts,
        facts.shells_ok,
        facts.shells_reason,
        facts.older_guards,
        facts.everything,
    )
    ready = policy.availability(operation, registration)
    if ready.stop is not None:
        return _stop(facts, ready.stop)
    assert facts.scripts is not None
    value = settings_value(facts.settings)
    hooks = value.get("hooks", {})
    existing = policy.family_groups(hooks, facts.classes.owners(hooks), policy.BINARY)
    update = policy.choose(operation, registration, ready, existing)
    merged = merge(hooks, facts.scripts, update.binary, facts.classes)
    try:
        check(
            hooks,
            merged.hooks,
            facts.classes,
            merged.changed,
            facts.scripts,
            update.binary,
        )
    except PlacementInvalid as exc:
        return _stop(facts, f"placement: {exc}")
    settings = _settings_bytes(
        facts.settings, policy.settings_with_hooks(value, merged.hooks)
    )
    return HomePlan(
        policy.final_action(registration, update, settings is UNCHANGED),
        merged.hooks if settings is not UNCHANGED else UNCHANGED,
        settings,
        UNCHANGED,
        facts.target,
        update.target,
        facts.marked,
        update.marked,
        update.reason,
    )
