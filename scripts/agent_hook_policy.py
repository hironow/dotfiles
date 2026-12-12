"""Claude registration decisions on observed values, before either settings merge."""

from dataclasses import dataclass


@dataclass(frozen=True)
class Registration:
    key: str
    managed: dict
    wired: bool
    target: str | None
    marked: bool
    release: str | None
    rendered: dict | None
    scripts: dict | None
    reason: str
    retired: bool


@dataclass(frozen=True)
class MergePlan:
    action: str
    reason: str
    desired: dict | None
    shared: bool
    target: str | None
    marked: bool
    stop_before_decode: bool
    stop_after_decode: str


def _decision(operation: str, facts: Registration) -> tuple[str, str]:
    if operation == "uninstall":
        return (
            ("nothing", "") if facts.marked and not facts.wired else ("unregister", "")
        )
    if operation == "install":
        if facts.release is None or facts.rendered is None:
            return "stop", f"no release: {facts.reason}"
        if facts.marked:
            return "install", ""
    elif operation != "sync":
        raise ValueError(f"unknown operation: {operation}")
    if facts.marked:
        if facts.wired:
            return (
                "stop",
                f"uninstalled, yet wired; run just agent-hooks-uninstall {facts.key} or just agent-hooks-install {facts.key}",
            )
        return "uninstalled", ""
    if facts.rendered is not None and facts.release is not None:
        if facts.managed == facts.rendered.get("hooks", {}) and not facts.retired:
            return ("nothing", "") if facts.target == facts.release else ("link", "")
        return "register", ""
    if facts.wired:
        reason = facts.reason
        if facts.target is None:
            reason += f"; every hook of {facts.key} blocks until a release is ready or the home is uninstalled"
        return "keep", reason
    return "scripts", facts.reason


def registration_plan(operation: str, facts: Registration) -> MergePlan:
    action, reason = _decision(operation, facts)
    desired = (
        facts.rendered
        if action in {"register", "install"}
        else facts.scripts
        if action in {"scripts", "uninstalled", "unregister"}
        else None
    )
    problem = ""
    if action == "unregister" and facts.wired and desired is None:
        problem = "missing scripts fragment; cannot uninstall"
    target = (
        facts.release if action in {"register", "install", "link"} else facts.target
    )
    marked = action == "unregister" or (facts.marked and action != "install")
    return MergePlan(
        action,
        reason,
        desired,
        operation == "sync",
        target,
        marked,
        action == "stop" and operation == "install",
        problem,
    )


def home_changed(
    settings_written: bool,
    state_written: bool,
    old_target: str | None,
    new_target: str | None,
    old_mark: bool,
    new_mark: bool,
) -> bool:
    return (
        settings_written
        or state_written
        or old_target != new_target
        or old_mark != new_mark
    )


def hook_merge_problem(actual: dict, desired: dict) -> str:
    if actual != desired:
        return (
            "hook merge invariant: managed hooks differ from the desired registration"
        )
    return ""


def shared_merge_problem(actual: object, expected: object) -> str:
    return "shared merge invariant: hooks changed" if actual != expected else ""
