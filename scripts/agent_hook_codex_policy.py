"""Choose Codex registrations and preserve trusted group positions."""

import re
from collections.abc import Mapping, Sequence
from dataclasses import dataclass

type Hooks = dict[str, list[dict]]

# after the name comes ` ||` in the sh form, and `;` in the PowerShell form
_GUARD = re.compile(r"--hook (files-guard|secrets-guard|command-guard)([\s;]|$)")
# G is whole when it runs each of these once
GUARDS = ("files-guard", "secrets-guard", "command-guard")
SCRIPT, BINARY = "script", "binary"


class PlacementInvalid(ValueError):
    """A merge would move or overwrite what it must keep; the home stops."""


@dataclass(frozen=True)
class Ownership:
    binary: bool
    script: bool
    retired: bool

    @property
    def family(self) -> str | None:
        if self.binary:
            return BINARY
        if self.script:
            return SCRIPT
        return None


type Owners = dict[str, list[Ownership]]


@dataclass(frozen=True)
class Merged:
    hooks: Hooks
    changed: frozenset[str]


def _handlers(group: dict) -> list:
    handlers = group.get("hooks", [])
    return handlers if isinstance(handlers, list) else []


def _emptied(group: dict) -> dict:
    return {**{k: v for k, v in group.items() if k != "hooks"}, "hooks": []}


def codex_guards(rendered: Mapping[str, Sequence[dict]]) -> Hooks:
    """G: the render's groups whose every handler runs one of agent-hook's
    three guards, in the render's order. A home that keeps its scripts gets no
    other group (rtk, the formatter) of the render."""
    guards: Hooks = {}
    for event, groups in rendered.items():
        for group in groups:
            handlers = _handlers(group)
            if handlers and len(_guards_of(group)) == len(handlers):
                guards.setdefault(event, []).append(group)
    return guards


def _command_line(handler: dict) -> str:
    """Codex runs one string, Claude Code a program with its arguments."""
    arguments = handler.get("args", [])
    return " ".join(map(str, [handler.get("command", ""), *arguments]))


def _guards_of(group: dict) -> list[str]:
    return [
        found[1]
        for handler in _handlers(group)
        if (found := _GUARD.search(_command_line(handler)))
    ]


def _guard_ids(guards: Mapping[str, Sequence[dict]]) -> list[str]:
    return [
        name
        for groups in guards.values()
        for group in groups
        for name in _guards_of(group)
    ]


def guards_problem(guards: Mapping[str, Sequence[dict]]) -> str:
    """Why these guards are not whole; "" when they are."""
    ids = _guard_ids(guards)
    if sorted(ids) == sorted(GUARDS):
        return ""
    return (
        f"render: agent-hook's guards are {', '.join(ids) or 'none'}, "
        f"not {', '.join(GUARDS)}"
    )


def older_guards(wanted: Hooks, registered: Hooks) -> Hooks:
    """The registered groups that run a guard with another declaration, by
    event: a session that started before this release trusts only those."""
    return {
        event: [
            group
            for group in groups
            if _guards_of(group) and group not in wanted.get(event, [])
        ]
        for event, groups in registered.items()
    }


def with_older_guards(wanted: Hooks, registered: Hooks) -> Hooks:
    beside = {event: list(groups) for event, groups in wanted.items()}
    for event, groups in older_guards(wanted, registered).items():
        beside.setdefault(event, []).extend(groups)
    return beside


def family_groups(
    hooks: Mapping[str, Sequence[dict]], owners: Owners, family: str
) -> Hooks:
    """The family's groups, per event, in index order."""
    found: Hooks = {}
    for event, groups in hooks.items():
        for group, owner in zip(groups, owners[event], strict=True):
            if owner.family == family:
                found.setdefault(event, []).append(group)
    return found


def _reconcile(groups: list[dict], desired: Sequence[dict], members: list[int]) -> None:
    """Make one event's groups of a family hold `desired`. A group whose
    declaration equals a desired one stays where it is, so Codex keeps
    trusting it; every other group of the family is emptied in place. Each
    desired group left over fills, with its matcher, a group of the family it
    just emptied, else any empty group (another family's after an uninstall),
    else goes past the end. Order does not matter to Codex: it runs every
    matching handler."""
    kept: set[int] = set()
    leftover: list[dict] = []
    for wanted in desired:
        index = next(
            (i for i in members if i not in kept and groups[i] == wanted), None
        )
        if index is None:
            leftover.append(wanted)
        else:
            kept.add(index)
    freed = [index for index in members if index not in kept]
    for index in freed:
        groups[index] = _emptied(groups[index])
    for wanted in leftover:

        def fits(index: int, wanted: dict = wanted) -> bool:
            group = groups[index]
            return not _handlers(group) and group.get("matcher") == wanted.get(
                "matcher"
            )

        slot = next(
            (i for i in freed if fits(i)),
            next((i for i in range(len(groups)) if fits(i)), None),
        )
        if slot is None:
            groups.append(wanted)
        else:
            groups[slot] = wanted


def retire(hooks: Hooks, owners: Owners) -> Hooks:
    return {
        event: [
            _emptied(group) if owner.retired else group
            for group, owner in zip(groups, owners[event], strict=True)
        ]
        for event, groups in hooks.items()
    }


def reconcile_family(
    hooks: Hooks, owners: Owners, family: str, desired: Mapping[str, Sequence[dict]]
) -> Hooks:
    result = {event: list(groups) for event, groups in hooks.items()}
    for event in [*hooks, *(name for name in desired if name not in hooks)]:
        wanted = desired.get(event, [])
        if event not in result and not wanted:
            continue
        members = [
            i for i, owner in enumerate(owners.get(event, [])) if owner.family == family
        ]
        _reconcile(result.setdefault(event, []), wanted, members)
    return result


def merged(
    before: Hooks,
    old: Owners,
    middle: Hooks,
    interim: Owners,
    after: Hooks,
    new: Owners,
) -> Merged:
    changed = set()
    if family_groups(before, old, SCRIPT) != family_groups(middle, interim, SCRIPT):
        changed.add(SCRIPT)
    if family_groups(middle, interim, BINARY) != family_groups(after, new, BINARY):
        changed.add(BINARY)
    return Merged(after, frozenset(changed))


def check(
    old: Mapping[str, Sequence[dict]],
    new: Mapping[str, Sequence[dict]],
    owners: Owners,
    changed: frozenset[str],
    *wanted: Mapping[str, Sequence[dict]],
) -> None:
    """Raise PlacementInvalid unless the merge kept what it must keep."""
    for event, groups in old.items():
        after = new.get(event)
        if after is None or len(after) < len(groups):
            raise PlacementInvalid(f"a group of {event} was removed")
        for index, group in enumerate(groups):
            owner = owners[event][index]
            family = owner.family
            if (
                _handlers(group)
                and family is None
                and not owner.retired
                and after[index] != group
            ):
                raise PlacementInvalid(f"user group {event}[{index}] moved or changed")
            if family is not None and family not in changed and after[index] != group:
                raise PlacementInvalid(
                    f"{family} group {event}[{index}] changed, but its family did not"
                )
        for hooks in wanted:
            declared = hooks.get(event, [])
            for group in declared:
                pairs = zip(groups, after, strict=False)
                stayed = sum(was == group == now for was, now in pairs)
                if stayed < min(groups.count(group), declared.count(group)):
                    raise PlacementInvalid(
                        f"a group of {event} that is still wanted moved"
                    )
    # A handler written where a kept one was is caught above: a group that had
    # handlers is a user's, a retired one, or a family's, and the first two
    # rules keep every user group and every unchanged family as it was.


@dataclass(frozen=True)
class Registration:
    target: str | None
    marked: bool
    release: str | None
    rendered: Hooks | None
    reason: str
    scripts: Hooks | None
    shells_ok: bool
    shells_reason: str
    older_guards: bool
    everything: bool


@dataclass(frozen=True)
class Availability:
    guards: Hooks
    missing: str
    stop: str | None = None


def availability(operation: str, facts: Registration) -> Availability:
    if operation not in {"sync", "install", "uninstall"}:
        raise ValueError(f"unknown operation: {operation}")
    if facts.scripts is None:
        return Availability({}, "", "missing scripts fragment")
    guards = {} if facts.rendered is None else codex_guards(facts.rendered)
    if facts.release is None or facts.rendered is None:
        missing = facts.reason or "no release"
    else:
        missing = guards_problem(guards)
    available = not missing
    if operation == "install" and not (available and facts.shells_ok):
        if available:
            return Availability(guards, missing, facts.shells_reason)
        return Availability(
            guards,
            missing,
            missing if missing.startswith("no release") else f"no release: {missing}",
        )
    return Availability(guards, missing)


@dataclass(frozen=True)
class Update:
    action: str
    binary: Hooks
    marked: bool
    target: str | None
    reason: str


def _wanted(facts: Registration, guards: Hooks, existing: Hooks) -> Hooks:
    """What agent-hook gets registered: the guards, and what the home asks for."""
    wanted = facts.rendered if facts.everything and facts.rendered else guards
    return with_older_guards(wanted, existing) if facts.older_guards else wanted


def choose(
    operation: str, facts: Registration, ready: Availability, existing: Hooks
) -> Update:
    if operation == "uninstall" or (facts.marked and operation != "install"):
        action, binary, mark, target = "unregister", {}, True, facts.target
    elif not ready.missing and facts.shells_ok:
        assert facts.release is not None
        action = "install" if operation == "install" else "register"
        binary = _wanted(facts, ready.guards, existing)
        mark = False if operation == "install" else facts.marked
        target = facts.release
    elif existing:
        action, binary, mark, target = (
            "keep",
            existing,
            facts.marked,
            facts.target,
        )
    else:
        action, binary, mark, target = "scripts", {}, facts.marked, facts.target
    reason = (
        (ready.missing or facts.shells_reason) if action in {"keep", "scripts"} else ""
    )
    return Update(action, binary, mark, target, reason)


def settings_with_hooks(value: dict, hooks: Hooks) -> dict:
    updated = {**value, "hooks": hooks}
    if not hooks:
        updated.pop("hooks")
    return updated


def final_action(facts: Registration, update: Update, unchanged: bool) -> str:
    if unchanged and update.action == "unregister" and facts.marked:
        return "uninstalled"
    if (
        unchanged
        and update.action in {"register", "install"}
        and update.marked == facts.marked
    ):
        return "link" if facts.target != update.target else "nothing"
    return update.action
