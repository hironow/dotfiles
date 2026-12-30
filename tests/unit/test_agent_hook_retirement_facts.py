"""What the gate reads out of a home (agent_hook_retirement_facts.py)."""

import sys
from pathlib import Path

import pytest

sys.path.insert(0, str(Path(__file__).resolve().parents[2] / "scripts"))

import agent_hook_codex_policy as policy
import agent_hook_retirement_facts as facts
from agent_hook_retirement_facts import Offer, Registered
from agent_hook_retirement_policy import Home


def handler(name: str) -> dict:
    return {"type": "command", "command": f"'/d/agent-hook' codex pre --hook {name}"}


def group(*names: str, matcher: str = "Bash") -> dict:
    return {"matcher": matcher, "hooks": [handler(name) for name in names]}


WRITES = group("files-guard", "secrets-guard", matcher="Write")
COMMANDS = group("command-guard")
G = {"PreToolUse": [WRITES, COMMANDS]}
ALL = {"PreToolUse": [*G["PreToolUse"], group("rtk")], "PostToolUse": [group("format")]}
OLDER = {**COMMANDS, "matcher": "Shell"}


def test_claude_code_names_a_guard_in_the_arguments():
    # given: the form Claude Code runs without a shell
    def program(name: str) -> dict:
        return {"command": "/d/agent-hook", "args": ["claude", "pre", "--hook", name]}

    guards = {
        "PreToolUse": [
            {"matcher": "Write", "hooks": [*map(program, policy.GUARDS[:2])]},
            {"matcher": "Bash", "hooks": [program(policy.GUARDS[2])]},
        ]
    }
    rtk = {"matcher": "Bash", "hooks": [program("rtk")]}

    # when
    offer = facts.offered({"PreToolUse": [*guards["PreToolUse"], rtk]}, "")

    # then
    assert offer == Offer(guards, "")


@pytest.mark.parametrize(
    ("rendered", "reason", "offer"),
    [
        (ALL, "", Offer(G, "")),
        (None, "no release", Offer({}, "no release")),
        (None, "", Offer({}, "no render")),
        (ALL, "the shells fail", Offer(G, "the shells fail")),
        (
            {"PreToolUse": [COMMANDS]},
            "",
            Offer(
                {"PreToolUse": [COMMANDS]},
                "render: agent-hook's guards are command-guard, "
                "not files-guard, secrets-guard, command-guard",
            ),
        ),
    ],
    ids=["whole", "no release", "no reason", "not registrable", "a guard is missing"],
)
def test_an_offer_says_why_the_guards_cannot_be_registered(rendered, reason, offer):
    assert facts.offered(rendered, reason) == offer


@pytest.mark.parametrize(
    ("groups", "declared", "older"),
    [
        ({}, False, False),
        (G, True, False),
        (ALL, True, False),
        ({"PreToolUse": [COMMANDS]}, False, False),
        ({"PostToolUse": G["PreToolUse"]}, False, True),
        ({"PreToolUse": [WRITES, OLDER]}, False, True),
        ({"PreToolUse": [OLDER, WRITES, COMMANDS]}, True, True),
        ({"PreToolUse": [WRITES, {**COMMANDS, "hooks": []}]}, False, False),
    ],
    ids=[
        "nothing",
        "the guards",
        "the whole render",
        "one of the two groups",
        "another event",
        "another matcher",
        "both declarations",
        "an emptied group",
    ],
)
def test_the_guards_are_declared_when_each_group_is_registered(groups, declared, older):
    home = facts.observed(
        "codex", False, Offer(G, ""), "hash", Registered(groups, {"Stop": []}, True)
    )

    assert (home.declared, home.older_guards) == (declared, older)


def test_a_home_nothing_can_be_offered_to_has_no_declared_guard():
    # given: no render, so the registered guards cannot be compared
    home = facts.observed(
        "codex", False, Offer({}, "no release"), "hash", Registered(G, {}, True)
    )

    # then: they count as another declaration, which stays
    assert (home.declared, home.older_guards) == (False, True)


@pytest.mark.parametrize(
    ("harness", "trusts"), [("codex", True), ("claude", False)], ids=str
)
@pytest.mark.parametrize(
    ("marked", "scripts", "files"),
    [(True, False, False), (False, True, False), (False, False, True)],
)
def test_the_other_facts_pass_through(harness, trusts, marked, scripts, files):
    home = facts.observed(
        harness,
        marked,
        Offer(G, "why"),
        "hash",
        Registered(G, {"Stop": []} if scripts else {}, files),
    )

    assert home == Home(
        trusts=trusts,
        marked=marked,
        unready="why",
        guard="hash",
        declared=True,
        older_guards=False,
        scripts=scripts,
        files=files,
    )
