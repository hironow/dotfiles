"""What an account home gets of the shared settings: the guards, and only what
it lacks of them."""

import sys
from copy import deepcopy
from pathlib import Path

import pytest

sys.path.insert(0, str(Path(__file__).resolve().parents[2] / "scripts"))

from account_home_policy import unguarded, with_guards

SHARED = {
    "env": {"SHARED": "1"},
    "settings": {
        "theme": "shared",
        "model": "shared",
        "permissions": {
            "defaultMode": "auto",
            "deny": ["Bash(npm:*)", "Bash(yarn:*)"],
            "allow": ["Bash(ls:*)"],
        },
        "skipAutoPermissionPrompt": True,
    },
    "retired": {"once": {"theme": ["mine"]}},
}
GUARDS = {
    "permissions": {
        "deny": ["Bash(npm:*)", "Bash(yarn:*)"],
        "defaultMode": "auto",
    },
    "skipAutoPermissionPrompt": True,
}


def test_a_home_gets_the_guards_and_nothing_else_of_the_shared_settings() -> None:
    assert with_guards({"theme": "mine"}, SHARED) == {"theme": "mine", **GUARDS}
    assert with_guards({}, SHARED) == GUARDS


def test_the_values_of_the_home_stay() -> None:
    own = {
        "env": {"OWN": "1"},
        "skipAutoPermissionPrompt": False,
        "permissions": {
            "defaultMode": "plan",
            "allow": ["Bash(cat:*)"],
            "deny": ["Bash(yarn:*)", "Read(secret)"],
        },
    }
    assert with_guards(own, SHARED) == {
        **own,
        "permissions": {
            **own["permissions"],
            "deny": ["Bash(yarn:*)", "Read(secret)", "Bash(npm:*)"],
        },
    }


def test_a_second_time_changes_nothing_and_no_input_is_written_into() -> None:
    own = {"theme": "mine", "permissions": {"deny": ["Read(secret)"]}}
    before = deepcopy((own, SHARED))
    once = with_guards(own, SHARED)
    assert (own, SHARED) == before
    assert with_guards(once, SHARED) == once
    once["permissions"]["deny"].append("later")
    assert (own, SHARED) == before


@pytest.mark.parametrize(
    "shared",
    [{}, {"settings": {}}, {"settings": {"theme": "x", "permissions": {}}}],
)
def test_without_shared_guards_the_settings_stay_as_they_are(shared: dict) -> None:
    assert with_guards({"theme": "mine"}, shared) == {"theme": "mine"}


@pytest.mark.parametrize(
    ("own", "named"),
    [
        ({"permissions": []}, "permissions must be an object"),
        ({"permissions": None}, "permissions must be an object"),
        ({"permissions": {"deny": "Bash(npm:*)"}}, "permissions.deny must be a list"),
        ({"permissions": {"deny": None}}, "permissions.deny must be a list"),
    ],
)
def test_settings_that_cannot_be_read_are_refused(own: dict, named: str) -> None:
    with pytest.raises(ValueError, match=named):
        with_guards(own, SHARED)


@pytest.mark.parametrize("action", ["register", "install", "link", "nothing"])
def test_a_home_that_runs_this_release_is_guarded(action: str) -> None:
    assert unguarded(action, "") == ""


@pytest.mark.parametrize("action", ["keep", "scripts", "stop", "uninstalled"])
def test_every_other_plan_leaves_a_home_unguarded_and_says_why(action: str) -> None:
    assert unguarded(action, "missing Go") == "missing Go"
    assert unguarded(action, "") == f"its plan is {action}"
