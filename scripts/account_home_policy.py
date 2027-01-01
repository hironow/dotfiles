"""What an account home gets of the shared Claude settings, decided on values.

Such a home belongs to its user: a value that is there stays, and the guards
that it lacks come in. What only loosens (permissions.allow) and what is taste
or telemetry (theme, model, env) is not given.
"""

from collections.abc import Mapping

# The plans of a hook session after which a home runs this release
_RUNS_RELEASE = frozenset({"register", "install", "link", "nothing"})


class PermissionsUnreadable(ValueError):
    """The permissions have a shape that no guard can be put into."""


def _permissions(settings: Mapping) -> dict:
    found = settings.get("permissions", {})
    if not isinstance(found, dict):
        raise PermissionsUnreadable("permissions must be an object")
    if not isinstance(found.get("deny", []), list):
        raise PermissionsUnreadable("permissions.deny must be a list")
    return found


def with_guards(settings: Mapping, shared: Mapping) -> dict:
    """The settings of an account home with the guards of the composed shared
    layers. A rule that the shared list drops later stays: nothing tells it from
    the user's own."""
    given = shared.get("settings", {})
    guards, own = _permissions(given), _permissions(settings)
    denied = own.get("deny", [])
    lacking = [rule for rule in guards.get("deny", []) if rule not in denied]
    permissions = dict(own)
    if lacking:
        permissions["deny"] = [*denied, *lacking]
    if "defaultMode" in guards:
        permissions.setdefault("defaultMode", guards["defaultMode"])
    merged = dict(settings)
    if permissions:
        merged["permissions"] = permissions
    if "skipAutoPermissionPrompt" in given:
        merged.setdefault("skipAutoPermissionPrompt", given["skipAutoPermissionPrompt"])
    return merged


def unguarded(action: str, reason: str) -> str:
    """Why a run with this plan cannot give an account home the guards; empty
    when it can. No script stands in for them, and what an older run registered
    may not work any more, so without a release nobody can tell."""
    if action in _RUNS_RELEASE:
        return ""
    return reason or f"its plan is {action}"
