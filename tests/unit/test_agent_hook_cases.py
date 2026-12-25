"""The rules of the hook wiring that Go and Python both keep.

Windows gets its wiring from Go (docs/plan/agent-hooks-windows.md, W2) and the
other systems from Python. Both sides read the same two tables in their tests,
so a rule that changes on one side only fails here or there.
"""

import json
import os
import sys
from pathlib import Path
from typing import TYPE_CHECKING, Any, cast

import pytest

ROOT = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT / "scripts"))

import agent_hook_codex_plan as codex_plan
import agent_hook_plan as claude_plan
import agent_hook_wiring as wiring
import sync_agents
from sync_agents import AgentTarget

if TYPE_CHECKING:
    import agent_hook_sync as hook_sync

INTERNAL = ROOT / "tools/agent-hooks/internal"


def _table(path: str) -> dict[str, Any]:
    return json.loads((INTERNAL / path).read_text(encoding="utf-8"))


def _agent(home: dict[str, Any]) -> AgentTarget:
    codex = home["harness"] == "codex"
    return AgentTarget(
        directory=Path(home["directory"]),
        name=home["harness"],
        key=home["harness"],
        receives_hooks=not codex,
        receives_codex_hooks=codex,
    )


# ---- whose a group is ----

OWNERS = _table("hookown/testdata/owner-cases.json")


def owner_of(home: dict[str, Any], group: dict[str, Any]) -> str:
    codex = home["harness"] == "codex"
    if sync_agents._is_retired_hook_block(group):
        return "retired"
    if not sync_agents._is_managed_hook_block(
        group, _agent(home), third_party=frozenset(home["third_party"])
    ):
        return "person"
    runs = [
        sync_agents._runs_agent_hook_release(handler, codex=codex)
        for handler in group["hooks"]
    ]
    return "agent-hook" if all(runs) else "mixed" if any(runs) else "scripts"


@pytest.mark.parametrize(
    "case", OWNERS["cases"], ids=lambda case: f"{case['home']}/{case['name']}"
)
def test_whose_a_group_is_matches_the_shared_go_table(case: dict[str, Any]) -> None:
    assert owner_of(OWNERS["homes"][case["home"]], case["group"]) == case["owner"]


# ---- what a sync, an install, or an uninstall does to one home ----

PLANS = _table("homeplan/testdata/plan-cases.json")


def hooks_of(names: dict[str, list], groups: dict[str, dict]) -> dict[str, list[dict]]:
    """The table writes a group by its name, or as itself."""
    return {
        event: [groups[g] if isinstance(g, str) else g for g in listed]
        for event, listed in names.items()
    }


def file_of(value: dict | None, groups: dict[str, dict]) -> dict | None:
    if value is None or "hooks" not in value:
        return value
    return {**value, "hooks": hooks_of(value["hooks"], groups)}


def plan_of(table: dict[str, Any], case: dict[str, Any]) -> dict[str, Any]:
    """What Python does in the case, as the table's `want` says it."""
    home = table["homes"][case["home"]]
    agent = _agent(home)
    before = file_of(case["file"], table["groups"])
    settings = None if before is None else json.dumps(before).encode()
    release = (
        claude_plan.ReleaseEvidence(Path(case["release"]), "1" * 16, "0" * 64)
        if case["release"]
        else None
    )

    def registration(name: str) -> dict | None:
        value = table["registrations"].get(name)
        return None if value is None else hooks_of(value, table["groups"])

    rendered, scripts = registration(case["rendered"]), registration(case["scripts"])
    # The plan compares link targets as str(Path) writes them on this system.
    target = str(Path(case["target"])) if case["target"] else None
    if agent.receives_codex_hooks:
        plan = codex_plan.plan_codex(
            case["operation"],
            codex_plan.CodexFacts(
                key=agent.key,
                settings=settings,
                state=None,
                target=target,
                marked=case["marked"],
                release=release,
                rendered=rendered,
                reason=case["reason"],
                scripts=scripts,
                shells_ok=not case["shell_reason"],
                shells_reason=case["shell_reason"],
                older_guards=case.get("older_guards", False),
                everything=case.get("everything", False),
                classes=sync_agents.codex_classes(agent, frozenset()),
            ),
        )
    else:
        rules = _claude_rules(agent)
        value = before or {}
        plan = claude_plan.plan_home(
            case["operation"],
            claude_plan.HomeFacts(
                key=agent.key,
                settings=settings,
                state=None,
                managed=rules.managed_from(value),
                wired=rules.wired_from(value),
                target=target,
                marked=case["marked"],
                release=release,
                rendered=None if rendered is None else {"hooks": rendered},
                scripts=None if scripts is None else {"hooks": scripts},
                hook_merge=rules.hook_merge,
                # Go changes only the hooks: Python merges the shared settings
                # afterwards, on every system.
                shared_merge=lambda settings, state: (settings, state),
                managed_from=rules.managed_from,
                reason=case["reason"],
                retired=rules.retired_from(value),
            ),
        )
    return {
        "action": plan.action,
        "reason": plan.reason,
        "file": json.loads(plan.settings) if isinstance(plan.settings, bytes) else None,
        "target": Path(plan.new_target).as_posix() if plan.new_target else "",
        "marked": plan.new_mark,
    }


def _claude_rules(agent: AgentTarget) -> "hook_sync.HomeRules":
    roots = wiring.Roots(ROOT / "data", ROOT / "state")
    return cast(
        "hook_sync.HomeRules",
        sync_agents.hook_home(ROOT, agent, roots, "Linux").read_rules(),
    )


@pytest.mark.skipif(os.name == "nt", reason="Python wires only POSIX homes")
@pytest.mark.parametrize(
    "case", PLANS["cases"], ids=lambda case: f"{case['home']}/{case['name']}"
)
def test_what_a_home_gets_matches_the_shared_go_table(case: dict[str, Any]) -> None:
    want = case["want"]
    assert plan_of(PLANS, case) == {
        **want,
        "file": file_of(want["file"], PLANS["groups"]),
    }


# ---- which journals a recovery reads ----

JOURNALS = _table("switchjournal/testdata/journal-cases.json")


@pytest.mark.skipif(os.name == "nt", reason="the table's paths are POSIX")
@pytest.mark.parametrize("case", JOURNALS["cases"], ids=lambda case: case["name"])
def test_which_journals_read_matches_the_shared_go_table(
    tmp_path: Path, case: dict[str, Any]
) -> None:
    text = case.get("text", json.dumps(case.get("document")))
    path = tmp_path / case["file"]
    path.write_text(text, encoding="utf-8")

    def read() -> wiring.Journal:
        journal = wiring.read_journal(wiring.RealDisk(), path)
        roots = wiring.Roots(Path("/d"), Path("/s"))
        return wiring.Change(roots, journal).journal

    if not case["reads"]:
        with pytest.raises(wiring.JournalUnreadable):
            read()
        return
    assert wiring._journal_document(read()) == json.loads(text)
