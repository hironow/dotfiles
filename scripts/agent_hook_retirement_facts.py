"""What the retirement gate reads out of a home: its registration and what this
release declares in, the gate's Home out.

Whose a registered group is, the sync's ownership rules decide before this. A
group with a member that no release writes, such as "async", is nobody's here:
such a guard counts as not registered.
"""

from dataclasses import dataclass

from agent_hook_codex_policy import Hooks, codex_guards, guards_problem, older_guards
from agent_hook_retirement_policy import CODEX, Home


@dataclass(frozen=True)
class Offer:
    """What this release would register in a home."""

    guards: Hooks
    unready: str  # why it cannot be registered; "" when it can


@dataclass(frozen=True)
class Registered:
    """What a home has."""

    groups: Hooks  # agent-hook's groups in its registration
    scripts: Hooks  # script groups already registered in the home
    files: bool  # script files are in its hooks folder


def offered(rendered: Hooks | None, reason: str) -> Offer:
    """`rendered` is agent-hook's render for the home, and `reason` why there
    is none, or why the home cannot run it."""
    if rendered is None:
        return Offer({}, reason or "no render")
    guards = codex_guards(rendered)
    return Offer(guards, reason or guards_problem(guards))


def are_declared(guards: Hooks, registered: Hooks) -> bool:
    """Is each group of the guards registered, exactly as it is offered?"""
    wanted = [(event, group) for event, groups in guards.items() for group in groups]
    return bool(wanted) and all(
        group in registered.get(event, []) for event, group in wanted
    )


def observed(
    harness: str, marked: bool, offer: Offer, guard: str, registered: Registered
) -> Home:
    """`guard` is the hash of the offered guards."""
    older = older_guards(offer.guards, registered.groups)
    return Home(
        trusts=harness == CODEX,
        marked=marked,
        unready=offer.unready,
        guard=guard,
        declared=are_declared(offer.guards, registered.groups),
        older_guards=any(older.values()),
        scripts=bool(registered.scripts),
        files=registered.files,
    )
